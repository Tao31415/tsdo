package opstore

import (
	"maps"
	"testing"
	"tsdo/internal/model"
)

func TestPrefixesAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	open := func() *Log {
		t.Helper()
		l, err := Open(dir, false)
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	l := open()
	one := model.Op{Node: "legacy", Seq: 1, Kind: model.KindTodoCreate, Target: "item", Fields: map[string]any{"priority": 1}}
	if err := l.Append(one); err != nil {
		t.Fatal(err)
	}
	first := l.Prefixes(l.Vector())
	if len(first) != 1 || first["legacy"] == "" {
		t.Fatal("missing prefix")
	}
	one.Seq = 2
	if err := l.Append(one); err != nil {
		t.Fatal(err)
	}
	second := l.Prefixes(l.Vector())
	if maps.Equal(first, second) {
		t.Fatal("prefix did not advance")
	}
	replayed := open()
	if !maps.Equal(first, replayed.Prefixes(model.VectorClock{"legacy": 1})) || !maps.Equal(second, replayed.Prefixes(replayed.Vector())) {
		t.Fatal("log replay changed the digest")
	}
	if len(replayed.Prefixes(model.VectorClock{"legacy": 3, "unknown": 1})) != 0 {
		t.Fatal("invented a digest for missing history")
	}
}
