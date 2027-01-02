package carcore

import (
	"context"
	"strings"
	"testing"
	"time"
)

// A task has already set a timer before its online reading stalls.
// A lost link and a return can wake the reader, never replay the deed.
func TestNetworkChangeInAMultiStepTask(t *testing.T) {
	b := newBookLoop(t, "")
	b.drive(func() {
		for _, back := range []bool{false, true} {
			changes := b.c.net.Changed()
			waiting, down := make(chan struct{}), make(chan struct{})
			read := scriptRead("route_status", func() (string, string) {
				close(waiting)
				select {
				case <-changes:
				case <-time.After(5 * time.Second):
					return "failed", "missing disconnect"
				}
				if !back {
					return "failed", "link unavailable"
				}
				close(down)
				select {
				case <-changes:
					return "ok", "service restored"
				case <-time.After(5 * time.Second):
					return "failed", "missing return"
				}
			})
			read.Read = true
			b.c.K.Tasks.AddTool(read)
			want := "Timer set. The link is unavailable."
			if back {
				want = "Timer set. Service restored."
			}
			if !b.begin("Set a break timer and check the service.", taskTimer("SET"), taskUse("route_status", nil), onTranscript(func(s string) scriptStep {
				if strings.Contains(s, "service restored") {
					return taskSay("Timer set. Service restored.")
				}
				if strings.Contains(s, "link unavailable") {
					return taskSay("Timer set. The link is unavailable.")
				}
				return taskSay("No reading.")
			})) || !b.reached(waiting) {
				return
			}
			before := len(b.c.K.Timers.Items())
			b.c.net.tell()
			if back {
				if !b.reached(down) {
					return
				}
				b.c.net.tell()
			}
			got := b.note()
			trace := b.check("done", "home_timers", "route_status")
			if got != want || before != 1 || len(b.c.K.Timers.Items()) != 1 || countStep(trace, "task home_timers") != 1 {
				t.Fatalf("return %v: %q, timers %d, trace %v", back, got, before, trace)
			}
			b.c.K.Tasks.RemoveTool("route_status")
			if out := b.c.K.Call(context.Background(), "home_timers", map[string]any{"intent": "CANCEL", "number": b.c.K.Timers.Items()[0].Number}); out.Status != "done" {
				t.Fatal(out)
			}
		}
	})
}
