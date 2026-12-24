package port

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	theia "github.com/perotheia/theia/go"
	"golang.org/x/sys/unix"

	ivx "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/ivx_plugin"
)

// needTipc: the nodes of these tests are real ones. Without the kernel's TIPC there is nothing to bind.
func needTipc(t *testing.T) {
	t.Helper()
	fd, err := unix.Socket(unix.AF_TIPC, unix.SOCK_RDM, 0)
	if err != nil {
		t.Skipf("no TIPC here (modprobe tipc): %v", err)
	}
	unix.Close(fd)
}

// herProcess: an agent whose node is at an instance nobody else has on this machine, as in a second stack.
func herProcess(t *testing.T, base uint32) (a *Agent, logged func() []string) {
	t.Helper()
	var mu sync.Mutex
	var lines []string
	a = &Agent{work: make(chan func(), 16), plugins: map[uint32]*plugin{}, served: map[uint32]*served{},
		byTool: map[string]*plugin{}, loud: map[string]bool{},
		cfg: Config{Plugins: []string{"testdata"}, Log: func(kind string, d map[string]any) {
			mu.Lock()
			defer mu.Unlock()
			line := kind
			for _, k := range []string{"plugin", "core", "why"} {
				if v, ok := d[k]; ok {
					line += " " + k + "=" + strings.TrimSpace(strings.ReplaceAll(toText(v), "\n", " "))
				}
			}
			lines = append(lines, line)
		}}}
	a.proc = theia.NewProcess("probe")
	a.node = a.proc.Node("nina_agent", theia.Addr{Type: ninaType, Instance: base})
	return a, func() []string { mu.Lock(); defer mu.Unlock(); return append([]string(nil), lines...) }
}

func toText(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

// run starts a process and gives what stops it.
func run(t *testing.T, p *theia.Process, first *theia.Node) (stop func()) {
	t.Helper()
	up := make(chan bool)
	first.OnInit(func() error { close(up); return nil })
	done := make(chan int, 1)
	go func() { done <- p.Run() }()
	select {
	case <-up:
	case rc := <-done:
		t.Fatalf("the process did not start: %d", rc)
	case <-time.After(10 * time.Second):
		t.Fatal("the process did not start in 10 s")
	}
	var once sync.Once
	stop = func() { once.Do(func() { p.Stop(); <-done }) }
	t.Cleanup(stop)
	return stop
}

// iviCore: a node at IVI Core's address that takes Attach.
func iviCore(t *testing.T, base uint32, answer ivx.PluginReason, got chan<- *ivx.PluginAttach) (stop func()) {
	t.Helper()
	p := theia.NewProcess("core")
	n := p.Node("core_port", theia.Addr{Type: coreType, Instance: base})
	theia.OnCall(n, func(m *ivx.PluginAttach) (*ivx.PluginAttached, error) {
		got <- m
		return &ivx.PluginAttached{Reason: answer}, nil
	})
	return run(t, p, n)
}

func wait[T any](t *testing.T, c <-chan T, d time.Duration, what string) T {
	t.Helper()
	select {
	case v := <-c:
		return v
	case <-time.After(d):
		t.Fatalf("%s: nothing in %v", what, d)
		panic("")
	}
}

// One of her own cards is a plugin to IVI Core: its node is at the plugins' address in her process, answers its own
// calls, and says Attach to IVI Core each time IVI Core is there: when it comes after her, and when it comes again.
func TestHerOwnCardIsAPluginToIVICore(t *testing.T) {
	needTipc(t)
	base := 7300 + uint32(os.Getpid()%500)*20
	a, logged := herProcess(t, base)
	node := a.Serve(Served{ID: 12, Name: "timers", Version: "0.1.0", Model: "00aa"})
	theia.OnCall(node, func(m *ivx.PluginChanged) (*ivx.PluginChanged, error) { // any operation of its own
		return &ivx.PluginChanged{Plugin: m.Plugin + 1}, nil
	})
	run(t, a.proc, a.node)
	if got, want := node.Addr(), (theia.Addr{Type: pluginType, Instance: base + 12}); got != want {
		t.Fatalf("its node is at %v, want %v", got, want)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ref := theia.NewRef("timers", node.Addr())
	defer ref.Close()
	rep, err := theia.Call[*ivx.PluginChanged](ctx, ref, &ivx.PluginChanged{Plugin: 41})
	if err != nil || rep.Plugin != 42 {
		t.Fatalf("its own operation: %v %v", rep, err)
	}

	got := make(chan *ivx.PluginAttach, 8)
	stop := iviCore(t, base, ivx.PluginReason_PluginReason_PLUGIN_OK, got) // IVI Core comes after her
	m := wait(t, got, 5*time.Second, "Attach to an IVI Core that came after her")
	if m.Plugin != 12 || m.Name != "timers" || m.Version != "0.1.0" || m.Model != "00aa" || m.Start == "" || m.Start != a.Start(12) {
		t.Fatalf("Attach says %v; her start is %q", m, a.Start(12))
	}
	select {
	case again := <-got:
		t.Fatalf("answered, and said again: %v", again)
	case <-time.After(1500 * time.Millisecond):
	}
	stop()
	iviCore(t, base, ivx.PluginReason_PluginReason_PLUGIN_OK, got) // and comes again: another process of it
	if again := wait(t, got, 5*time.Second, "Attach to an IVI Core that came again"); again.Start != m.Start {
		t.Fatalf("another start, %q after %q: she did not start again", again.Start, m.Start)
	}

	// to her own port it is no plugin: its address is not one "the record does not have"
	a.seen(node.Addr(), true)
	a.seen(theia.Addr{Type: pluginType, Instance: base + 13}, true) // CONTROL: one that is nobody's is said
	var unknown, ok int
	for end := time.Now().Add(3 * time.Second); ; time.Sleep(20 * time.Millisecond) { // her line follows the answer
		unknown, ok = 0, 0
		for _, l := range logged() {
			if strings.HasPrefix(l, "plugin_unknown") {
				unknown++
			}
			if l == "plugin_served plugin=timers core=ok" {
				ok++
			}
		}
		if ok >= 2 || time.Now().After(end) {
			break
		}
	}
	if unknown != 1 || ok != 2 {
		t.Errorf("%d unknown (want 1, the control), %d times attached (want 2):\n%s", unknown, ok, strings.Join(logged(), "\n"))
	}
}

// IVI Core's no is asked again, but not at once, and said once.
func TestIVICoreRefusesHerCard(t *testing.T) {
	needTipc(t)
	base := 7300 + uint32(os.Getpid()%500)*20 + 10
	a, logged := herProcess(t, base)
	a.Serve(Served{ID: 12, Name: "timers", Version: "0.1.0"})
	run(t, a.proc, a.node)
	got := make(chan *ivx.PluginAttach, 8)
	iviCore(t, base, ivx.PluginReason_PluginReason_PLUGIN_NO_SUCH, got)
	wait(t, got, 5*time.Second, "Attach")
	select {
	case <-got:
		t.Fatal("asked again within 3 s of a no")
	case <-time.After(3 * time.Second):
	}
	wait(t, got, 4*time.Second, "Attach again after a no")
	time.Sleep(300 * time.Millisecond) // her line, if she writes one, follows the answer
	var said int
	for _, l := range logged() {
		if strings.HasPrefix(l, "plugin_served") {
			said++
			if !strings.HasSuffix(l, "NO_SUCH") {
				t.Errorf("said: %s", l)
			}
		}
	}
	if said != 1 {
		t.Errorf("said %d times, want once:\n%s", said, strings.Join(logged(), "\n"))
	}
}

// Nobody attaches to her as one of her own cards, not even where a folder of that id is installed with something for
// her: the id is hers.
func TestNobodyAttachesAsHerOwnCard(t *testing.T) {
	a, _ := herProcess(t, 7299)
	found, _ := ReadRecord([]string{"testdata"})
	p, err := a.know(found[0])
	if err != nil {
		t.Fatal(err)
	}
	p.up = true
	// CONTROL: not refused. Its load is asked for and no worker here decides it, so she gives no answer yet
	if r, err := a.attach(attachOf(p, "1")); r != nil || err == nil || len(a.work) != 1 {
		t.Fatalf("the control: %v %v, %d loads asked for", r, err, len(a.work))
	}
	a.served[p.inst.ID] = &served{Served: Served{ID: p.inst.ID, Name: "timers"}}
	if r, err := a.attach(attachOf(p, "2")); err != nil || r.Reason != ivx.PluginReason_PluginReason_PLUGIN_NO_SUCH || forAPerson(r.Why) != "" || !strings.Contains(r.Why, "timers") {
		t.Errorf("an Attach under her own card's id: %v %v", r, err)
	}
}

// What a served card tells goes to a group that Theia's supervisor keeps. Without the supervisor nothing can be told:
// her log says so once, she asks again, and the node answers its reads all the same.
func TestWithoutTheSupervisorACardIsReadAndNotTold(t *testing.T) {
	needTipc(t)
	wait0, again0 := tellsWait, tellsAgain
	tellsWait, tellsAgain = 150*time.Millisecond, 150*time.Millisecond
	t.Cleanup(func() { tellsWait, tellsAgain = wait0, again0 })
	base := 7300 + uint32(os.Getpid()%500)*20 + 400000
	a, logged := herProcess(t, base)
	node := a.Serve(Served{ID: 12, Name: "timers", Version: "0.1.0", Model: "00aa"})
	theia.OnCall(node, func(m *ivx.PluginChanged) (*ivx.PluginChanged, error) {
		return &ivx.PluginChanged{Plugin: m.Plugin + 1}, nil
	})
	Tells[*ivx.PluginStamp](a, node)
	ran := make(chan struct{})
	a.Go("beside", func(ctx context.Context) error { close(ran); <-ctx.Done(); return nil })
	run(t, a.proc, a.node)
	wait(t, ran, 5*time.Second, "what runs beside her nodes")

	time.Sleep(1200 * time.Millisecond) // several rounds of asking
	said := 0
	for _, l := range logged() {
		if strings.HasPrefix(l, "plugin_served_tells plugin=timers") {
			said++
			if !strings.Contains(l, "supervisor") {
				t.Errorf("her log does not say whom she waits for: %q", l)
			}
		}
	}
	if said != 1 {
		t.Errorf("said %d times that nothing is told yet, want once: %v", said, logged())
	}
	// the group has no member she knows of: a state told meanwhile goes to nobody, and that is no failure of hers
	if err := node.Broadcast(&ivx.PluginStamp{Start: "s", Revision: 1}); err != nil {
		t.Errorf("a state told meanwhile: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ref := theia.NewRef("timers", node.Addr())
	defer ref.Close()
	if rep, err := theia.Call[*ivx.PluginChanged](ctx, ref, &ivx.PluginChanged{Plugin: 1}); err != nil || rep.Plugin != 2 {
		t.Errorf("its read meanwhile: %v %v", rep, err)
	}
}

// A card of her own is served where the car has it installed: a folder of its name whose plugin.yaml has its id and
// says served_by: nina. Not with another id, another name in the file, or without that line; and a name of an earlier
// root is that root's, as for every plugin.
func TestACardIsServedWhereItIsInstalled(t *testing.T) {
	put := func(root, name, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name, "plugin.yaml"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	good := "id: 15\nname: narration\nversion: 0.1.0\nserved_by: nina\n"
	for _, c := range []struct {
		name, first, second string
		want                bool
	}{
		{"installed", good, "", true},
		{"in the second root only", "", good, true},
		{"nowhere", "", "", false},
		{"another id", "id: 14\nname: narration\nserved_by: nina\n", "", false},
		{"another name in its file", "id: 15\nname: timers\nserved_by: nina\n", "", false},
		{"no word of who serves it", "id: 15\nname: narration\n", "", false},
		{"served by another", "id: 15\nname: narration\nserved_by: itself\n", "", false},
		{"not YAML", "id: [15\n", "", false},
		{"the earlier root's is not hers, the later one's is", "id: 15\nname: narration\n", good, false},
	} {
		a, b := t.TempDir(), t.TempDir()
		if c.first != "" {
			put(a, "narration", c.first)
		}
		if c.second != "" {
			put(b, "narration", c.second)
		}
		if got := Serves([]string{a, b}, "narration", 15); got != c.want {
			t.Errorf("%s: served %v, want %v", c.name, got, c.want)
		}
	}
}
