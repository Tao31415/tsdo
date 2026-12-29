package discovery

import (
	"bytes"
	"context"
	"net"
	"slices"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

func testEntry(key byte) Entry {
	e := Entry{Region: 1}
	e.Server[0] = key
	e.Disco[0] = 42
	return e
}

func TestDiscoveryWire(t *testing.T) {
	e := testEntry(1)
	wire := announcement(e, 15)
	var msg dnsmessage.Message
	if msg.Unpack(wire) != nil || !msg.Response || !msg.Authoritative || len(msg.Answers) != 1 || len(msg.Additionals) != 2 || len(msg.Questions)+len(msg.Authorities) != 0 {
		t.Fatal("expected only PTR, SRV and TXT")
	}
	ptr := msg.Answers[0].Body.(*dnsmessage.PTRResource)
	srv := msg.Additionals[0].Body.(*dnsmessage.SRVResource)
	txt := msg.Additionals[1].Body.(*dnsmessage.TXTResource)
	if ptr.PTR.String() != label(e.Server)+"._tsdo-pair._tcp.local." || srv.Target.String() != label(e.Disco)+".local." || srv.Port != 8423 || !slices.Equal(txt.TXT, []string{"v=1", "r=1"}) || bytes.Contains(wire, []byte("tailcat:")) {
		t.Fatal("unexpected discovery data")
	}
	if got, live, ok := decode(wire); !ok || !live || got != e {
		t.Fatal("invalid live record")
	}
	if got, live, ok := decode(announcement(e, 0)); !ok || live || got != e {
		t.Fatal("invalid goodbye")
	}
	for _, bad := range [][]string{{"v=2", "r=1"}, {"v=1", "r=0"}, {"v=1", "r=-1"}, {"v=1", "r=65536"}, {"v=1", "r=1", "extra=field"}} {
		txt.TXT = bad
		malformed, _ := msg.Pack()
		if _, _, ok := decode(malformed); ok {
			t.Fatal("accepted unsupported entry")
		}
	}
	for i := range wire {
		if _, _, ok := decode(wire[:i]); ok {
			t.Fatal("accepted truncated message")
		}
	}
}

func TestDiscoveryLoopback(t *testing.T) {
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagLoopback == 0 {
			continue
		}
		d := &MDNS{Interface: i.Name}
		a, b := testEntry(1), testEntry(2)
		shut, err := d.Publish(a)
		if err != nil {
			t.Skip("loopback multicast unavailable")
		}
		defer shut()
		other, err := d.Publish(b)
		if err != nil {
			t.Fatal(err)
		}
		defer other()
		scan := func(want ...Entry) {
			t.Helper()
			ctx, cancel := context.WithTimeout(t.Context(), 750*time.Millisecond)
			defer cancel()
			found, err := d.Browse(ctx)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range []Entry{a, b} {
				if slices.Contains(found, e) != slices.Contains(want, e) {
					t.Fatalf("wanted %d windows, found %d", len(want), len(found))
				}
			}
		}
		scan(a, b)
		shut()
		scan(b)
		other()
		scan()
		return
	}
	t.Skip("no loopback interface")
}
