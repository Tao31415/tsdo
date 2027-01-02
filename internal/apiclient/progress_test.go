package apiclient

import (
	"encoding/json"
	"strings"
	"testing"
	"tsdo/internal/i18n"
	"tsdo/internal/model"
)

func TestProgressDelayLabels(t *testing.T) {
	prev := i18n.Current()
	defer i18n.Init(string(prev))
	in := PeerStatus{Online: true, Delays: []model.SyncDelay{
		{Direction: "pull", Source: "history", From: 9007199254740993, To: 9007199254740994, Reason: "clock_skew"},
		{Direction: "push", Source: "next", From: 1, To: 3, Reason: "pending"},
		{Direction: "push", Source: "other", From: 1, To: 2, Reason: "size"},
		{Direction: "pull", Reason: "metadata"},
	}}
	b, err := json.Marshal(in)
	var out PeerStatus
	if err != nil || json.Unmarshal(b, &out) != nil || !strings.Contains(string(b), `"from":"9007199254740993"`) {
		t.Fatal("lossy delay status")
	}
	for _, lang := range []string{"en", "zh"} {
		i18n.Init(lang)
		lines := out.DelayLines()
		if len(lines) != 4 || !strings.Contains(lines[0], "history 9007199254740993–9007199254740994") || !strings.Contains(lines[0], map[string]string{"en": "five minutes", "zh": "五分钟"}[lang]) || !strings.Contains(lines[1], map[string]string{"en": "Sync incomplete", "zh": "同步未补齐"}[lang]) || !strings.Contains(lines[2], "8 MiB") || !strings.Contains(lines[3], "8 MiB") {
			t.Fatal("missing localized delay or incorrect range")
		}
	}
}
