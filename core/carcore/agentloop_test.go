package carcore

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nina-ai-dev/nina-car/core/carcore/port"
	"github.com/nina-ai-dev/nina-core/tasks"
	"github.com/sky-valley/pi/ai"
	"github.com/sky-valley/pi/ai/providers"
)

// A task's list in a car: her core's own tools as her voice has them there, a plugin's deeds only where the car names
// it for a task, and every plugin's reads. The cabin's openings (windows, roof) are not on it, nor music, habits or
// home_read; a reminder by an occasion is refused as it is to her voice. CONTROL: the climate's deeds are on it.
func TestATasksListInACarHasNoBodyDeed(t *testing.T) {
	call := func(context.Context, map[string]any) (string, string) { return "done", "" }
	base := []tasks.Tool{
		{Name: "home_cabin_management", Domain: "cabin_management", Call: call},
		{Name: "home_hvac", Domain: "hvac", Call: call},
		{Name: "home_timers", Domain: "timers", Call: call},
		{Name: "home_music", Domain: "music", Call: call},
		{Name: "home_read", Call: call},
	}
	plugins := []port.VoiceTool{{Name: "cabin_now", Read: true, Call: call}, {Name: "cabin_open", Call: call}}
	refuse := func(t tasks.Tool) func(context.Context, map[string]any) (string, string) {
		if t.Name == "home_timers" {
			return func(context.Context, map[string]any) (string, string) {
				return "refused", "In the car I can remind you at a time."
			}
		}
		return t.Call
	}
	got := taskTools(base, map[string]bool{"cabin_management": true, "hvac": true}, plugins, refuse)
	var names []string
	for _, x := range got {
		names = append(names, x.Name)
	}
	if !slices.Equal(names, []string{"home_hvac", "home_timers", "cabin_now"}) {
		t.Fatalf("a task's list: %v", names)
	}
	for _, x := range got {
		if x.Name == "home_timers" {
			if st, _ := x.Call(context.Background(), map[string]any{"intent": "REMIND"}); st != "refused" {
				t.Errorf("a reminder by an occasion for a task: %s", st)
			}
		}
		if x.Name == "cabin_now" && !x.Bound {
			t.Error("a plugin's read is not bound")
		}
	}
	for name := range forATask { // the classes a task may never move have no plugin named for it
		for _, body := range []string{"cabin", "door", "window", "roof", "lock", "boot", "trunk", "flap", "charg", "driv"} {
			if strings.Contains(name, body) {
				t.Errorf("forATask names %s", name)
			}
		}
	}
}

// HER TASKS IN A CAR, with the car's real rules and a stand-in model named in her config: her core has a task runner,
// a task's call goes through her dialogue gate as a task's (its claim in her log, by task), and a deed on its list
// that her rules refuse by a condition (cancel a timer when none is set: timers' cancel_unset) comes back to the task
// as refused. Its answer "Done." is asked again against that (nothing done) and the answer that stands says it was
// not done. CONTROLs: the same car with tasks: off has no runner; a task with no call says nothing of the gate.
func TestHerTasksInACarGoThroughHerGateAndARefusalComesBack(t *testing.T) {
	p := providers.RegisterFauxProvider(providers.RegisterFauxProviderOptions{Provider: "faux_car_tasks"})
	t.Cleanup(p.Unregister)
	m := p.GetModel()
	ai.RegisterModel(m)
	tc := func(name string, args map[string]any) providers.FauxResponseStep {
		return providers.FauxStatic(providers.FauxAssistantMessage(ai.ContentList{providers.FauxToolCall(name, args)}, ai.StopToolUse))
	}
	say := func(text string) providers.FauxResponseStep {
		return providers.FauxStatic(providers.FauxAssistantMessage(ai.ContentList{providers.FauxText(text)}, ai.StopStop))
	}
	p.SetResponses([]providers.FauxResponseStep{
		tc("home_timers", map[string]any{"intent": "CANCEL", "number": 1.0}),
		say("Done, the timer is cancelled."),
		say("Not done: there was no timer to cancel."),
	})
	home := startHome(t)
	key := filepath.Join(t.TempDir(), "tasks.key")
	os.WriteFile(key, []byte("faux"), 0o600)
	b, _ := os.ReadFile(ConfigPath(home))
	cfg := strings.Replace(string(b), "tasks:", "tasks:\n  enabled: true\n  provider: "+string(m.Provider)+"\n  model: "+m.ID+"\n  key: "+key+"\n  fallback: []\n  escalate: true\nold_tasks:", 1)
	if err := os.WriteFile(ConfigPath(home), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	var result string
	runningCar(t, home, []string{shipped(t, true)}, func(c *Car) {
		if c.K.Tasks == nil {
			t.Fatal("tasks: enabled, and her core has no task runner")
		}
		task := c.K.Tasks.Delegate("cancel my timer", "important")
		select {
		case <-task.Done:
		case <-time.After(30 * time.Second):
			t.Fatal("the task did not end")
		}
		result = task.Result
	})
	if strings.Contains(result, "Done") || !strings.Contains(result, "Not done") {
		t.Errorf("the answer that stands: %q", result)
	}
	claims := rows(t, home, "gate", "claim")
	byTask := 0
	for _, r := range claims {
		if strings.Contains(r, `"by":"task"`) && strings.Contains(r, "home_timers") {
			byTask++
		}
	}
	if byTask != 1 {
		t.Errorf("the task's call in her gate: %d of %v", byTask, claims)
	}
	var refused, accounted bool
	for _, r := range rows(t, home, "task", "tool") {
		refused = refused || strings.Contains(r, "home_timers") && strings.Contains(r, `"result":"refused:`)
	}
	accounted = len(rows(t, home, "task", "accounted")) == 1
	if !refused || !accounted {
		t.Errorf("refused to the task %v (%v), asked again %v", refused, rows(t, home, "task", "tool"), accounted)
	}
	if on := rows(t, home, "sys", "tasks_on"); len(on) != 1 || !strings.Contains(on[0], `"escalate":true`) {
		t.Errorf("her log of her tasks: %v", on)
	}
	// CONTROL: tasks off (as shipped): no runner
	off := startHome(t)
	runningCar(t, off, []string{shipped(t, true)}, func(c *Car) {
		if c.K.Tasks != nil {
			t.Error("tasks off, and her core has a task runner")
		}
	})
	if on := rows(t, off, "sys", "tasks_on"); len(on) != 0 {
		t.Errorf("tasks off: %v", on)
	}
}
