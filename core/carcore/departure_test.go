package carcore

import (
	"strings"
	"testing"
	"time"
)

// Both sources change at departure. The state may also disappear with the door still open.
func TestAnOpenDoorAtDepartureAndThroughUnknown(t *testing.T) {
	rules, home := faultRules(t), startHome(t)
	for run := range 2 {
		stateRun(t, rules, home, func(cb *cabinRun) {
			notes := cb.notes()
			calm(cb, true)
			cb.parked("PARKED", "parked")
			cb.all(rearDoors, "IsOpen", false)
			cb.quiet()
			check := func(want int) {
				t.Helper()
				cb.quiet()
				got := notes(2 * time.Second)
				if len(got) != want || want == 1 && (!strings.HasPrefix(got[0], "urgent: ") || !strings.Contains(got[0], "door")) {
					t.Errorf("run %d: %v, want %d urgent door notes", run, got, want)
				}
			}
			if run == 0 {
				cb.sm.say("DRIVING")
				cb.all(rearDoors, "IsOpen", true)
			} else {
				cb.parked("UNKNOWN", "state_unknown")
				cb.all(rearDoors, "IsOpen", true)
				check(0)
			}
			cb.parked("DRIVING", "driving")
			check(1)
			cb.parked("UNKNOWN", "state_unknown")
			check(0)
			cb.parked("DRIVING", "driving")
			check(0)
		})
	}
}

// A silent source cannot clear a report. A source that actually reports it gone can.
func TestAFaultEndsBeforeItsFirstCalmWord(t *testing.T) {
	rules := faultRules(t)
	for _, silent := range []bool{false, true} {
		for _, restart := range []bool{false, true} {
			home, at := startHome(t), time.Unix(1_800_000_000, 0)
			lamp := carFault("L1", "Lamp out", "lamps", "DIAG_DRIVE_ON", "DIAG_WHEN_PARKED")
			finish := func(r *faultsRun) {
				r.road(true)
				if silent {
					r.st = nil
				} else {
					r.reports()
				}
				r.pass(r.gone())
				r.road(false)
				r.reports()
				if silent {
					r.reports(lamp)
				}
				r.car("PARKED", "parked")
				if silent {
					r.pass(0, "Lamp out")
				} else {
					r.pass(0)
				}
				r.pass(time.Minute)
			}
			startFaults(t, rules, home, at, true, func(r *faultsRun) {
				r.road(true)
				r.reports(lamp)
				r.pass(r.stood())
				if !restart {
					finish(r)
				}
			})
			if restart {
				startFaults(t, rules, home, at.Add(time.Minute), true, finish)
			}
		}
	}
}
