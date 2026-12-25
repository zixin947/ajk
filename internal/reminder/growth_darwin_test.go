package reminder

import (
	"github.com/zixin947/ajk/internal/appdir"
	"github.com/zixin947/ajk/internal/testenv"
	"github.com/zixin947/ajk/internal/trend"
	"testing"
	"time"
)

func TestAgentCooldown(t *testing.T) {
	testenv.Home(t)
	p, e := appdir.Resolve()
	if e != nil {
		t.Fatal(e)
	}
	cfg, e := p.ReadConfig()
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	sent := []string{}
	emit := func(g trend.AgentGrowth) bool { sent = append(sent, g.Agent); return true }
	a := trend.AgentGrowth{Agent: "codex", Net: 6 << 30, Spike: true, StorageKind: "log"}
	b := a
	b.Agent = "cursor"
	small := a
	small.Spike = false
	NotifyGrowth(p, now, []trend.AgentGrowth{small}, emit)
	NotifyGrowth(p, now, []trend.AgentGrowth{a}, func(trend.AgentGrowth) bool { return false })
	NotifyGrowth(p, now, []trend.AgentGrowth{a, a}, emit)
	NotifyGrowth(p, now.Add(71*time.Hour), []trend.AgentGrowth{a, b}, emit)
	NotifyGrowth(p, now.Add(72*time.Hour), []trend.AgentGrowth{a, b}, emit)
	cfg.Preferences.Reminder.Enabled = false
	if e = p.SaveConfig(cfg); e != nil {
		t.Fatal(e)
	}
	NotifyGrowth(p, now.Add(180*time.Hour), []trend.AgentGrowth{a, b}, emit)
	if len(sent) != 3 || sent[0] != "codex" || sent[1] != "cursor" || sent[2] != "codex" {
		t.Fatal(sent)
	}
}
