package carcore

import (
	"context"
	"encoding/json"
	"testing"

	nlog "github.com/nina-ai-dev/nina-core/log"
)

// keptRows: her log's rows of what her rules keep (stream ontology, kind kept), their data.
func keptRows(t *testing.T, c *Car) []map[string]any {
	t.Helper()
	var rows []map[string]any
	c.Log.Read(context.Background(), 0, func(e nlog.Event) error {
		if e.Kind == "kept" {
			d := map[string]any{}
			json.Unmarshal(e.Data, &d)
			rows = append(rows, d)
		}
		return nil
	}, "ontology")
	return rows
}

// The owner, 2 January 2027: rules.keep on in the car. With -rules-keep her core keeps what her rules keep between two
// questions, on the car's own composition, and at the next start puts it back from her event log; without it, nothing
// is kept, as before (the car's case in TestHowFarHerRulesRunOn).
func TestACarWithRulesKeepKeepsWhatHerRulesKeepOverARestart(t *testing.T) {
	home, rules := startHome(t), []string{shipped(t, true)}
	runningWith(t, Options{Home: home, Rules: rules, RulesKeep: true}, func(c *Car) {
		if !c.K.Cfg.RulesKeep {
			t.Fatal("-rules-keep did not reach her core")
		}
		rows := keptRows(t, c)
		if len(rows) != 1 || rows[0]["outcome"] != nil {
			t.Fatalf("her first start's rows of what she keeps: %v, want one, not started anew", rows)
		}
		if _, restored := rows[0]["kept"]; restored {
			t.Fatalf("a first start put back something kept: %v", rows[0])
		}
	})
	runningWith(t, Options{Home: home, Rules: rules, RulesKeep: true}, func(c *Car) {
		rows := keptRows(t, c)
		if len(rows) != 2 {
			t.Fatalf("after a restart, her log's rows of what she keeps: %v, want two", rows)
		}
		last := rows[1]
		if _, restored := last["kept"]; !restored || last["outcome"] != nil {
			t.Fatalf("the restart did not put back what her rules kept: %v", last)
		}
	})
	// CONTROL: the switch off, on another home: nothing is kept, nothing written
	runningWith(t, Options{Home: startHome(t), Rules: rules}, func(c *Car) {
		if c.K.Cfg.RulesKeep || len(keptRows(t, c)) != 0 {
			t.Fatalf("without -rules-keep her core keeps: %v %v", c.K.Cfg.RulesKeep, keptRows(t, c))
		}
	})
}
