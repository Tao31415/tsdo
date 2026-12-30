package group

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tailscale/tailcat"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
)

func testEndpoint() string {
	ci := tailcat.ConnInfo{ServerPublic: tailcat.NodePublic{NodePublic: key.NewNode().Public()}, PresharedKey: tailcat.NewPresharedKey(),
		Region: []*tailcfg.DERPRegion{{RegionID: 1, Nodes: []*tailcfg.DERPNode{{HostName: "127.0.0.1"}}}}}
	return string(ci.Addr())
}

func testReplica(t *testing.T, node string, now *time.Time) *Store {
	t.Helper()
	s := NewWithClock(t.TempDir(), node, func() time.Time { return *now })
	if err := s.SetSyncInfo(SyncInfo{testEndpoint(), testEndpoint(), 8421}); err != nil {
		t.Fatal(err)
	}
	return s
}

func pairingFixture(t *testing.T, now *time.Time) (*Store, *Store, string, string) {
	t.Helper()
	a, b := testReplica(t, "admin", now), testReplica(t, "applicant", now)
	if _, err := a.Create(); err != nil {
		t.Fatal(err)
	}
	return a, b, "tailcat:" + testEndpoint(), key.NewNode().Public().UntypedHexString()
}

func TestNearbyBindingAndDeadline(t *testing.T) {
	for _, test := range []string{"expiry", "expired-after-approval", "wrong-code", "cancel", "reject", "concurrent"} {
		t.Run(test, func(t *testing.T) {
			now := time.Now().UTC()
			a, b, issuer, peer := pairingFixture(t, &now)
			before := a.Status()
			id := nonce()
			closed, err := a.OpenWindow(id, issuer, before)
			if err != nil {
				t.Fatal(err)
			}
			attempt, _, err := b.StartNearby(id, peer)
			if err != nil {
				t.Fatal(err)
			}
			challenge, err := a.RequestWindow(id, peer, attempt.Commitment())
			if err != nil || challenge.ExpiresAt != now.Add(5*time.Minute) {
				t.Fatal("deadline", err)
			}
			if err = b.ShowCode(attempt, challenge); err != nil {
				t.Fatal(err)
			}
			rid := challenge.Request
			digest := attempt.Digest()
			other := key.NewNode().Public().UntypedHexString()
			if _, _, err := a.CheckWindow(id, rid, other, digest, false); err == nil {
				t.Fatal("wrong tunnel")
			}
			if _, _, err := a.CheckWindow(id, rid, peer, other, false); err == nil {
				t.Fatal("wrong application")
			}
			if _, _, err := a.CheckWindow(id, nonce(), peer, digest, true); err == nil {
				t.Fatal("stale cancellation")
			}
			if a.Status().Nearby.Code != "" {
				t.Fatal("invalid reveal accepted")
			}
			grant, changed, err := a.CheckWindow(id, rid, peer, digest, false)
			if grant != nil || !changed || err != nil {
				t.Fatal("disclosed proposal before approval")
			}
			code := a.Status().Nearby.Code
			if code == "" || code != b.Status().Nearby.Code || b.Status().State != Independent || b.Status().PendingJoin != "" {
				t.Fatal("invalid comparison")
			}
			if _, err := a.RedeemWindow(id, rid, attempt.Request()); err == nil {
				t.Fatal("premature approval")
			}
			if err := a.ApproveWindow(id, nonce(), code, true); err == nil {
				t.Fatal("stale approval")
			}
			now = now.Add(WindowTTL - time.Nanosecond)
			switch test {
			case "wrong-code":
				if !errors.Is(a.ApproveWindow(id, rid, "wrong", true), ErrCode) {
					t.Fatal("mismatch accepted")
				}
			case "reject":
				if !errors.Is(a.ApproveWindow(id, rid, code, false), ErrCode) {
					t.Fatal("no explicit approval")
				}
			case "cancel":
				if err := a.CancelWindow(id, rid); err != nil {
					t.Fatal(err)
				}
			case "expiry":
				now = now.Add(time.Nanosecond)
				if err := a.ApproveWindow(id, rid, code, true); err == nil {
					t.Fatal("approval at deadline")
				}
			default:
				if err := a.ApproveWindow(id, rid, code, true); err != nil {
					t.Fatal(err)
				}
				if grant, _, err := a.CheckWindow(id, rid, other, digest, false); grant != nil || err == nil {
					t.Fatal("proposal sent to another tunnel")
				}
				grant, _, err = a.CheckWindow(id, rid, peer, digest, false)
				if grant == nil || err != nil {
					t.Fatal("no proposal")
				}
				if err := b.PrepareNearby(attempt, *grant); err != nil {
					t.Fatal(err)
				}
				req := attempt.Request()
				pub, _, _ := ed25519.GenerateKey(rand.Reader)
				req.MemberID = hex.EncodeToString(pub)
				if _, err := a.RedeemWindow(id, rid, req); err == nil {
					t.Fatal("application replaced")
				}
				if test == "expired-after-approval" {
					now = now.Add(time.Nanosecond)
					break
				}
				var count atomic.Int32
				var wg sync.WaitGroup
				for range 8 {
					wg.Go(func() {
						if _, err := a.RedeemWindow(id, rid, attempt.Request()); err == nil {
							count.Add(1)
						}
					})
				}
				wg.Wait()
				if count.Load() != 1 || a.Status().Version != 2 || a.Status().Nearby != nil {
					t.Fatal("redemption not atomic")
				}
				return
			}
			if _, err := a.RedeemWindow(id, rid, attempt.Request()); err == nil || !reflect.DeepEqual(a.Status(), before) {
				t.Fatal("closed window admitted a member")
			}
			select {
			case <-closed:
			default:
				t.Fatal("listener not retired")
			}
			if len(a.invites) != 0 {
				t.Fatal("created ordinary invitation")
			}
		})
	}
}
