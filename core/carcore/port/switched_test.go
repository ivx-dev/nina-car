package port

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	theia "github.com/perotheia/theia/go"

	nina "github.com/nina-ai-dev/nina-core/core"

	core "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/ivi_core"
	ivx "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/ivx_plugin"
)

// aPair: an agent with two plugins, and what her context was told.
func aPair(t *testing.T) (a *Agent, known func() map[string]string, told *int) {
	t.Helper()
	var mu sync.Mutex
	lines := map[string]string{}
	told = new(int)
	a = &Agent{work: make(chan func(), 16), offDue: make(chan struct{}, 1), plugins: map[uint32]*plugin{}, byTool: map[string]*plugin{}, loud: map[string]bool{},
		cfg: Config{Core: &nina.Core{}, Know: func(key, line string) { mu.Lock(); defer mu.Unlock(); lines[key] = line }, Switched: func() { mu.Lock(); defer mu.Unlock(); *told++ }}}
	a.cfg.Log = func(string, map[string]any) {}
	for id, name := range map[uint32]string{6: "radio", 8: "weather"} {
		p := &plugin{a: a, inst: Installed{ID: id, Name: name, Title: "The " + name}, pack: &Pack{Prompt: "## " + name, Tools: []*Tool{{Name: name + "_do"}}}}
		a.plugins[id], a.order, a.byTool[name+"_do"] = p, append(a.order, id), p
	}
	return a, func() map[string]string {
		mu.Lock()
		defer mu.Unlock()
		out := map[string]string{}
		for k, v := range lines {
			out[k] = v
		}
		return out
	}, told
}

func (a *Agent) allDone() {
	for {
		select {
		case f := <-a.work:
			f()
		default:
			return
		}
	}
}

// A plugin that is switched off is not there for her: no tool, nothing in her prompt, and a call is told so; switched
// on again all of it is back. The other plugin stays as it was.
func TestAPluginSwitchedOffIsNotHers(t *testing.T) {
	a, known, told := aPair(t)
	call := func(tool string) string { _, text, _ := a.call(context.Background(), tool, nil); return text }
	if !a.Offers("radio_do") || !strings.Contains(a.Prompt(), "## radio") || !strings.Contains(call("radio_do"), "not running") {
		t.Fatal("CONTROL: on, it is hers")
	}
	a.switched([]string{"radio", "persona-ada"})
	a.allDone()
	if a.Offers("radio_do") || !a.Offers("weather_do") || !a.Offers("home_timers") {
		t.Error("the tools offered are not those of what is on")
	}
	if p := a.Prompt(); strings.Contains(p, "radio") || !strings.Contains(p, "## weather") {
		t.Errorf("her prompt: %q", p)
	}
	if text := call("radio_do"); !strings.Contains(text, "The radio is switched off") || strings.Contains(text, "come back by itself") {
		t.Errorf("a call: %q", text)
	}
	if !a.Off("radio") || !a.Off("persona-ada") || a.Off("weather") {
		t.Error("Off says another thing than she was told")
	}
	if line := known()["plugin radio"]; !strings.Contains(line, "switched off") || *told != 1 {
		t.Errorf("her context: %q, told %d", line, *told)
	}
	// its process goes afterwards: that is no news
	a.mu.Lock()
	a.unload(a.plugins[6])
	a.mu.Unlock()
	a.allDone()
	if line := known()["plugin radio"]; !strings.Contains(line, "switched off") {
		t.Errorf("after its process went: %q", line)
	}
	a.switched([]string{"persona-ada", "radio"}) // the same
	a.allDone()
	if *told != 1 {
		t.Error("the same set was told again")
	}
	a.switched(nil)
	a.allDone()
	if !a.Offers("radio_do") || !strings.Contains(a.Prompt(), "## radio") || strings.Contains(known()["plugin radio"], "switched off") || *told != 2 {
		t.Errorf("on again: %q %q %d", a.Prompt(), known()["plugin radio"], *told)
	}
	a.switched([]string{"radio", "weather"})
	if p := a.Prompt(); p != "" {
		t.Errorf("none is on, and her prompt has %q", p)
	}
}

// She asks IVI Core which are off: when it appears after her, when it gave no answer, and when its own plugin says that
// something changed.
func TestSheAsksIVICoreWhatIsOff(t *testing.T) {
	needTipc(t)
	base := 17300 + uint32(os.Getpid()%500)*20
	a, _ := herProcess(t, base)
	a.offDue = make(chan struct{}, 1)
	a.byTool["radio_do"] = &plugin{a: a, inst: Installed{ID: 6, Name: "radio", Title: "The radio"}, pack: &Pack{}}
	a.serve()
	run(t, a.proc, a.node)
	is := func(off bool, when string) {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); a.Off("radio") != off || a.Offers("radio_do") == off; time.Sleep(10 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("%s: off is %v", when, a.Off("radio"))
			}
		}
	}
	is(false, "no IVI Core")

	var mu sync.Mutex
	state, silent, asked := "off", 1, 0
	set := func(s string) { mu.Lock(); defer mu.Unlock(); state = s }
	p := theia.NewProcess("core")
	n := p.Node("core_port", theia.Addr{Type: coreType, Instance: base})
	theia.OnCall(n, func(*core.CarPluginsNow) (*core.CarPlugins, error) {
		mu.Lock()
		defer mu.Unlock()
		if asked++; asked <= silent {
			return nil, errNotYet // no answer
		}
		return &core.CarPlugins{Plugins: []*core.CarPlugin{{Name: "weather", State: "ready"}, {Name: "radio", State: state}}}, nil
	})
	run(t, p, n)
	is(true, "IVI Core came, and answered the second time")
	set("ready")
	time.Sleep(1500 * time.Millisecond)
	if !a.Off("radio") {
		t.Error("she asked though nobody said that anything changed")
	}
	her := theia.NewRef("nina_agent", a.node.Addr())
	defer her.Close()
	if err := her.Cast(context.Background(), &ivx.PluginChanged{Plugin: screenID}); err != nil {
		t.Fatal(err)
	}
	is(false, "it changed")
}
