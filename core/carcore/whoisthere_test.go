package carcore

import (
	"context"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/nina-ai-dev/nina-core/dialoguegate"
	nlog "github.com/nina-ai-dev/nina-core/log"

	"github.com/nina-ai-dev/nina-car/core/carcore/cabin"
)

// WHO IS THERE REACHES HER RULES AND NO LOG: two seats taken are company, and every other case is not known, one person
// alone too; the one who speaks has a known seat at the wheel, and no other. What her rules conclude shows that they were
// told. CONTROL: the same question with what is not known concludes the other thing.
func TestWhoIsThereReachesHerRulesAndNoLog(t *testing.T) {
	stateRun(t, shipped(t, true), startHome(t), func(cb *cabinRun) {
		if cb.c.K.Cfg.TurnReadings == nil {
			t.Fatal("her core is told nothing of who is there")
		}
		var now atomic.Pointer[cabin.Look]
		at := func(l cabin.Look) { now.Store(&l) }
		tells := whoIsThere(cb.c.turn.set, func() cabin.Look { return *now.Load() }, false)
		lone := whoIsThere(cb.c.turn.set, func() cabin.Look { return *now.Load() }, true)
		for name, c := range map[string]struct {
			l    cabin.Look
			want string
		}{
			"two taken":                    {look(true, cabin.Taken, cabin.Empty, cabin.Taken), "with_others"},
			"two taken, one not known":     {look(true, cabin.Taken, cabin.NotKnown, cabin.Taken), "with_others"},
			"one taken, the others empty":  {driverIn, "company_unknown"},
			"nothing seen on any seat":     {allEmpty, "company_unknown"},
			"no answer":                    {silent, "company_unknown"},
			"two taken, and no answer now": {look(false, cabin.Taken, cabin.Empty, cabin.Taken), "company_unknown"},
		} {
			at(c.l)
			got := tells(dialoguegate.FromUnknown, false)
			if !slices.Contains(got, "company(statement,"+c.want+")") || len(got) != len(slices.Compact(slices.Clone(got))) || strings.Contains(strings.Join(got, " "), "alone") {
				t.Errorf("%s: %q, want %s", name, got, c.want)
			}
			if strings.Contains(strings.Join(got, " "), "asker_seat") {
				t.Errorf("%s: nobody asks, and %q", name, got)
			}
		}
		at(driverIn)
		for name, c := range map[string]struct {
			got  []string
			want string
		}{
			"the wheel":                        {tells(dialoguegate.FromWheel, true), "asker_seat(named)"},
			"elsewhere":                        {tells(dialoguegate.FromElsewhere, true), "asker_seat(unnamed)"},
			"unknown":                          {tells(dialoguegate.FromUnknown, true), "asker_seat(unnamed)"},
			"unknown, and one seat says where": {lone(dialoguegate.FromUnknown, true), "asker_seat(named)"},
		} {
			if !slices.Contains(c.got, c.want) {
				t.Errorf("%s: %q, want %s", name, c.got, c.want)
			}
		}

		cb.c.K.Cfg.TurnReadings = tells
		calm(cb, true)
		for _, c := range []struct {
			l    cabin.Look
			says bool
		}{{driverIn, false}, {look(true, cabin.Taken, cabin.Taken, cabin.Empty), true}} {
			at(c.l)
			cb.asks(dialoguegate.FromWheel, "word_promised(statement,aside_allowed)")
			got := cb.asks(dialoguegate.FromWheel, "later_met(tell,statement,at_place)", "private_way(tell,statement)")
			if slices.Contains(got, "confidence_says(statement,use_earpiece)") != c.says {
				t.Errorf("a word in private, company %v: %q", c.says, got)
			}
		}
		for from, want := range map[string]string{dialoguegate.FromWheel: "at_asker(heating)", dialoguegate.FromUnknown: "ask_where(heating)"} {
			if got := cb.asks(from, "meant_here(heating)", "there(heating,here)"); !slices.Contains(got, want) {
				t.Errorf("here, said from %s: %q, want %s", from, got, want)
			}
		}
		n := 0
		_ = cb.c.K.Log.Read(context.Background(), 0, func(e nlog.Event) error {
			n++
			if s := string(e.Data); strings.Contains(s, "company(") || strings.Contains(s, "asker_seat") {
				t.Errorf("her log (%s %s): %.200s", e.Stream, e.Kind, s)
			}
			return nil
		})
		if n < 20 {
			t.Errorf("CONTROL: %d rows were looked at", n)
		}
	})
}
