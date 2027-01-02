package carcore

import (
	"testing"
	"testing/synctest"
	"time"
)

// The busy answer belongs to this attempt. Even a late yes cannot prime the next run.
func TestAStepOutwaitsTheRules(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, blocked := range []bool{false, true} {
			calls := 0
			r := &routineSteps{tell: func(a ...string) ([]string, error) {
				calls++
				if blocked {
					time.Sleep(stepAsk + time.Second)
					return []string{"step_fits(carried_out,heating)"}, nil
				}
				return nil, nil
			}}
			at := time.Now()
			if got := r.fits(stepDone, "no", "heating"); got != stepUntold || time.Since(at) != stepAsk {
				t.Fatalf("busy: %q after %v", got, time.Since(at))
			}
			time.Sleep(2 * time.Second)
			synctest.Wait()
			if calls == 0 {
				t.Fatal("no question")
			}
			r.tell = func(...string) ([]string, error) { return []string{"step_barred(carried_out,heating)"}, nil }
			if got := r.fits(stepDone, "no", "heating"); got != "no" {
				t.Fatalf("late approval: %q", got)
			}
			fresh := &routineSteps{tell: func(...string) ([]string, error) { return []string{"step_fits(carried_out,heating)"}, nil }}
			if got := fresh.fits(stepDone, "no", "heating"); got != "" {
				t.Fatal(got)
			}
		}
	})
}
