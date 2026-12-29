package netx_test

import (
	"encoding/json"
	"strings"
	"testing"

	"tsdo/internal/model"
	"tsdo/internal/testrelay"
)

func TestOriginInfoRefreshesAfterPersistentTailcatStarts(t *testing.T) {
	relay := testrelay.New(t)
	r := newReplica(t, relay)
	if _, err := r.CreateGroup(); err != nil {
		t.Fatal(err)
	}
	if _, err := r.net.Pairing(t.Context()); err != nil {
		t.Fatal(err)
	}
	info := r.core.NodeInfo()
	if info.Hostname != "test-device" || info.Account != "" || info.Platform == "" || info.Username == "" {
		t.Fatalf("local identity snapshot = %+v", info)
	}
	if info.SyncIP == "" || info.VerifyIP == "" || info.SyncIP == info.VerifyIP {
		t.Fatalf("persistent tunnel addresses = (%q, %q)", info.SyncIP, info.VerifyIP)
	}
	nodes, err := r.GetNodes()
	if err != nil || nodes.Self.SyncIP != info.SyncIP || nodes.Self.VerifyIP != info.VerifyIP {
		t.Fatalf("/nodes lost classified addresses: err=%v view=%+v", err, nodes.Self)
	}
	op, err := r.core.Mutate(model.KindTodoCreate, "origin-check", map[string]any{"title": "origin"})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(op)
	if strings.Contains(string(raw), "tailcat:") || strings.Contains(string(raw), "sync_addr") || strings.Contains(string(raw), "verify_addr") {
		t.Fatalf("operation leaked a connection string: %s", raw)
	}
}
