package carcore

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	nlog "github.com/nina-ai-dev/nina-core/log"

	ivx "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/ivx_plugin"
	nr "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/nina_narration"
)

// The newest steps are told once for the rows of one moment (a call is several rows of her trace): not for a row of
// another stream, not when her log's new rows made no step, not when the state is the one told; and when nobody could
// be told, her log says so.
func TestTheNarrationIsToldOnceForAMoment(t *testing.T) {
	old := narrationSettle
	narrationSettle = 40 * time.Millisecond
	defer func() { narrationSettle = old }()
	events := make(chan nlog.Event)
	told := make(chan *nr.NarrationState, 8)
	logged := make(chan map[string]any, 8)
	reads := make(chan bool, 8) // what the next read finds
	var nreads atomic.Int32     // how often her log was read
	var rev uint64
	var fail error
	news := func() *nr.NarrationState {
		rev++
		return &nr.NarrationState{Stamp: &ivx.PluginStamp{Revision: rev}, Steps: []*nr.NarrationStep{{Number: rev}}}
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		followNarration(ctx, events, func(nlog.Event) {}, func() bool { nreads.Add(1); return <-reads }, news,
			func(st *nr.NarrationState) error { told <- st; return fail },
			func(kind string, d map[string]any) {
				if kind == "plugin_served_told" {
					logged <- d
				}
			})
	}()
	none := func(what string) {
		t.Helper()
		select {
		case st := <-told:
			t.Fatalf("%s: told %v", what, st)
		case <-time.After(150 * time.Millisecond):
		}
	}
	events <- nlog.Event{Stream: "sys", Kind: "plugin_call"}
	none("a row of another stream")
	if n := nreads.Load(); n != 0 {
		t.Errorf("a row of another stream: her log was read %d times, want not at all", n)
	}
	reads <- true
	for i := 0; i < 4; i++ { // four rows of one call
		events <- nlog.Event{Stream: "ontology", Kind: "fired"}
	}
	select {
	case st := <-told:
		if d := <-logged; st.Stamp.Revision != 1 || d["revision"] != uint64(1) || d["steps"] != 1 || d["error"] != nil {
			t.Errorf("four rows of one moment: told %v, her log has %v", st, d)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("four rows of one moment: nothing told")
	}
	none("four rows of one moment, a second time")
	if n := nreads.Load(); n != 1 {
		t.Errorf("four rows of one moment: her log was read %d times, want once", n)
	}
	reads <- false
	events <- nlog.Event{Stream: "ontology", Kind: "crossing"}
	none("rows that made no step")
	fail = fmt.Errorf("group not watched")
	reads <- true
	events <- nlog.Event{Stream: "ontology", Kind: "package-call"}
	select {
	case <-told:
	case <-time.After(2 * time.Second):
		t.Fatal("a step: nothing told")
	}
	if d := <-logged; d["error"] != "group not watched" || d["revision"] != uint64(2) {
		t.Errorf("nobody could be told: her log has %v", d)
	}
	cancel()
	<-done
}

// The word of the card's messages at Attach is of its own files: another card's is another word.
func TestEachServedCardHasItsModelsWord(t *testing.T) {
	a := servedModel(ivx.File_system_ivx_plugin_ivx_plugin_proto, nr.File_system_nina_narration_nina_narration_proto)
	if len(a) != 16 || a == timersModel() || a != servedModel(ivx.File_system_ivx_plugin_ivx_plugin_proto, nr.File_system_nina_narration_nina_narration_proto) {
		t.Errorf("the narration's word %q, the timers' %q", a, timersModel())
	}
}
