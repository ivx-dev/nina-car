package carcore

// Her port to the plugins with real processes: Theia's supervisor, the test plugin's C++ node (port/testdata/web-radio)
// and her core as the car runs it (the car's real image and director), all three in a network of their own.
//
//	PORT_SUPERVISOR=… PORT_PLUGIN=… CAR_PERSONALITY=… go test ./carcore -run PortLive
//
// The two programs are built from Theia (port/testdata/web-radio/README.md). Without them the test is skipped, and says so.

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	nlog "github.com/nina-ai-dev/nina-core/log"
)

func TestMain(m *testing.M) {
	if dir := os.Getenv("PORT_NINA"); dir != "" {
		if err := portNina(dir); err != nil {
			fmt.Fprintln(os.Stderr, "her core:", err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	if os.Getenv("ORT_LIB") == "" { // the runtime is looked for once in a process, by whichever car is first in it
		if lib, err := ortLib(); err == nil {
			os.Setenv("ORT_LIB", lib)
		}
	}
	os.Exit(m.Run())
}

// portNina is her core as the supervisor's child. What her voice would call comes over a socket: the same functions.
func portNina(dir string) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	car, err := Open(ctx, Options{Home: filepath.Join(dir, "home"), Grpc: "unix:" + filepath.Join(dir, "core.sock"),
		Rules: []string{filepath.Join(dir, "rules")}, Plugins: []string{filepath.Join(dir, "plugins")},
		// no wait for what became of a sent deed: these tests follow a deed on the wire, taken ("sent") and then
		// settled by the plugin's event; with the car's default wait the same deed is answered "done" at once
		SentWait: -1})
	if err != nil {
		return err
	}
	at := filepath.Join(dir, "ask.sock")
	os.Remove(at)
	l, err := net.Listen("unix", at)
	if err != nil {
		return err
	}
	tools := voiceTools(nil, car.K, nil, car.port)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				var q struct {
					Tool string
					Args map[string]any
				}
				if json.NewDecoder(c).Decode(&q) != nil {
					return
				}
				if q.Tool == "log" {
					var rows []string
					car.Log.Read(ctx, 0, func(e nlog.Event) error {
						if strings.HasPrefix(e.Kind, "plugin_") || strings.HasPrefix(e.Kind, "package-") {
							rows = append(rows, e.Kind+" "+string(e.Data))
						}
						return nil
					}, "sys", "ontology")
					json.NewEncoder(c).Encode(map[string]any{"rows": rows})
					return
				}
				f := tools.Funcs[q.Tool]
				if f == nil { // of a plugin that came later: her voice has it from AddTools, as the same function
					f = func(ctx context.Context, args map[string]any) map[string]any {
						st, text := car.port.Call(ctx, q.Tool, args)
						return map[string]any{"status": st, "text": text}
					}
				}
				json.NewEncoder(c).Encode(f(ctx, q.Args))
			}()
		}
	}()
	return car.Run(ctx)
}

type rig struct {
	t    *testing.T
	dir  string
	sup  *exec.Cmd
	last []string // her log as last read
}

// startRig has the supervisor start both, the plugin first or she first.
func startRig(t *testing.T, ninaFirst bool, env map[string]string) *rig {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "port") // a socket's path is short
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{t: t, dir: dir}
	home := filepath.Join(dir, "home")
	os.MkdirAll(filepath.Dir(ConfigPath(home)), 0o700)
	cfg := strings.Replace(string(defaultConfig), "  mind: gemini-3.1-flash-live-preview", "  mind: openai:fake\n  mind_url: http://127.0.0.1:9/v1", 1)
	os.WriteFile(ConfigPath(home), []byte(cfg), 0o600)
	os.MkdirAll(filepath.Join(dir, "rules"), 0o755)
	os.MkdirAll(filepath.Join(dir, "plugins"), 0o755)
	os.Rename(shipped(t, true), filepath.Join(dir, "rules", "personality"))
	if out, err := exec.Command("cp", "-r", "port/testdata/web-radio", filepath.Join(dir, "plugins/")).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	self, _ := os.Executable()
	worker := func(name, node, typ, inst, bin string, env map[string]string) map[string]any {
		return map[string]any{"name": name, "type": "worker", "restart": "permanent", "shutdown": 3000, "start_cmd": []string{bin}, "env": env,
			"nodes": []any{map[string]any{"name": node, "reporting": true, "tipc_type": typ, "tipc_instance": inst}}}
	}
	children := []any{worker("web_radio", "web_radio_plugin", "0xD0495301", "1", os.Getenv("PORT_PLUGIN"), env),
		worker("nina_car_core", "nina_agent", "0xD0495305", "0", self, map[string]string{"PORT_NINA": dir})}
	if ninaFirst {
		children[0], children[1] = children[1], children[0]
	}
	m, _ := json.Marshal(map[string]any{"name": "root", "machine": "m", "strategy": "one_for_one", "max_restarts": 30, "max_seconds": 5, "children": children})
	os.WriteFile(filepath.Join(dir, "executor.json"), m, 0o600)
	out, _ := os.Create(filepath.Join(dir, "sup.log"))
	r.sup = exec.Command(os.Getenv("PORT_SUPERVISOR"))
	r.sup.Env = append(os.Environ(), "THEIA_SUPERVISOR_MANIFEST="+filepath.Join(dir, "executor.json"), "THEIA_INSTALL_DIR="+dir, "THEIA_ROOT_DIR="+dir)
	r.sup.Dir, r.sup.Stdout, r.sup.Stderr = dir, out, out
	if err := r.sup.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		r.sup.Process.Signal(syscall.SIGTERM)
		done := make(chan error, 1)
		go func() { done <- r.sup.Wait() }()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			r.sup.Process.Kill()
			t.Error("the supervisor did not end")
		}
		if t.Failed() {
			t.Logf("her log:\n%s", strings.Join(r.last, "\n"))
			b, _ := os.ReadFile(filepath.Join(dir, "sup.log"))
			t.Logf("the processes' log:\n%s", b[max(0, len(b)-6000):])
		}
		os.RemoveAll(dir)
	})
	return r
}

func (r *rig) ask(tool string, args map[string]any) (map[string]any, error) {
	c, err := net.Dial("unix", filepath.Join(r.dir, "ask.sock"))
	if err != nil {
		return nil, err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	json.NewEncoder(c).Encode(map[string]any{"Tool": tool, "Args": args})
	var a map[string]any
	return a, json.NewDecoder(bufio.NewReader(c)).Decode(&a)
}

// does is a call that must be answered: its status and its text.
func (r *rig) does(tool string, args map[string]any) (string, string) {
	r.t.Helper()
	a, err := r.ask(tool, args)
	if err != nil {
		r.t.Fatalf("%s: %v", tool, err)
	}
	return fmt.Sprint(a["status"]), fmt.Sprint(a["text"])
}

func (r *rig) play(station string) (string, string) {
	return r.does("radio_play", map[string]any{"station": station})
}

// rows of her log that have all these words.
func (r *rig) rows(words ...string) (out []string) {
	a, err := r.ask("log", nil)
	if err != nil {
		return nil
	}
	all, _ := a["rows"].([]any)
	r.last = nil
	for _, x := range all {
		s := fmt.Sprint(x)
		r.last = append(r.last, s)
		if has(s, words...) {
			out = append(out, s)
		}
	}
	return out
}

func has(s string, words ...string) bool {
	for _, w := range words {
		if !strings.Contains(s, w) {
			return false
		}
	}
	return true
}

// called is how often the plugin's own process says it was called so.
func (r *rig) called(what string) int {
	b, _ := os.ReadFile(filepath.Join(r.dir, "sup.log"))
	return strings.Count(string(b), "called: "+what)
}

func (r *rig) until(what string, within time.Duration, f func() bool) time.Duration {
	r.t.Helper()
	for began := time.Now(); time.Since(began) < within; time.Sleep(10 * time.Millisecond) {
		if f() {
			return time.Since(began)
		}
	}
	r.t.Fatalf("not within %v: %s", within, what)
	return 0
}

// ready waits until the plugin's rules are loaded for the n-th time in her log.
func (r *rig) ready(n int) {
	r.t.Helper()
	r.until(fmt.Sprintf("loaded %d times", n), 20*time.Second, func() bool { return len(r.rows("plugin_loaded")) >= n })
}

func (r *rig) settled(n int, status string) time.Duration {
	r.t.Helper()
	return r.until(fmt.Sprintf("deed %d settled as %s", n, status), 8*time.Second, func() bool {
		all := r.rows("package-carry-later")
		return len(all) >= n && strings.Contains(all[n-1], `"status":"`+status+`"`)
	})
}

// kill ends a child of the supervisor as a crash does.
func (r *rig) kill(env string) {
	r.t.Helper()
	kids, _ := os.ReadFile(fmt.Sprintf("/proc/%d/task/%d/children", r.sup.Process.Pid, r.sup.Process.Pid))
	tasks, _ := filepath.Glob(fmt.Sprintf("/proc/%d/task/*/children", r.sup.Process.Pid))
	for _, f := range tasks {
		b, _ := os.ReadFile(f)
		kids = append(append(kids, ' '), b...)
	}
	for _, k := range strings.Fields(string(kids)) {
		exe, _ := os.Readlink("/proc/" + k + "/exe")
		if filepath.Base(exe) == filepath.Base(env) {
			var pid int
			fmt.Sscan(k, &pid)
			syscall.Kill(pid, syscall.SIGKILL)
			return
		}
	}
	r.t.Fatalf("no child runs %s", env)
}

// insidePort runs the test once more in a user and network namespace of its own (no root, and its addresses meet no
// other stack's), and is true there.
func insidePort(t *testing.T) bool {
	t.Helper()
	if os.Getenv("PORT_INSIDE") != "" {
		return true
	}
	for _, v := range []string{"PORT_SUPERVISOR", "PORT_PLUGIN", "CAR_PERSONALITY"} {
		if os.Getenv(v) == "" {
			t.Skip(v + " is not set: nothing of the wire is tested")
		}
	}
	t.Parallel()
	c := exec.Command("/proc/self/exe", "-test.run=^"+t.Name()+"$", "-test.v")
	c.Env = append(os.Environ(), "PORT_INSIDE=1")
	c.SysProcAttr = &syscall.SysProcAttr{Cloneflags: syscall.CLONE_NEWUSER | syscall.CLONE_NEWNET,
		UidMappings: []syscall.SysProcIDMap{{ContainerID: os.Getuid(), HostID: os.Getuid(), Size: 1}},
		GidMappings: []syscall.SysProcIDMap{{ContainerID: os.Getgid(), HostID: os.Getgid(), Size: 1}}}
	out, err := c.CombinedOutput()
	t.Logf("%s", out)
	if err != nil || !strings.Contains(string(out), "--- PASS: "+t.Name()) {
		t.Fatalf("inside: %v", err)
	}
	return false
}

// Asked, judged, called, and what became of it.
func TestPortLiveDeeds(t *testing.T) {
	if !insidePort(t) {
		return
	}
	r := startRig(t, false, nil)
	r.ready(1)

	// a read asks nobody
	if st, text := r.does("radio_stations", nil); st != "ok" || !strings.Contains(text, "Radio Paradise") {
		t.Fatalf("stations: %s %q", st, text)
	}
	// its own rules refuse: no call
	if st, text := r.does("radio_stop", nil); st != "refused" || r.called("stop") != 0 {
		t.Fatalf("stop with nothing playing: %s %q, called %d", st, text, r.called("stop"))
	}
	// it does not fit: nobody is asked, no call
	if st, text := r.play(""); st != "error" || r.called("play") != 0 || len(r.rows("package-call", "RADIO_PLAY")) != 0 {
		t.Fatalf("no station: %s %q", st, text)
	}
	// played: sent, then confirmed by the event
	// The answer she is given names the station as the radio has it, its id and its name: what she then says of it
	// she takes from there, not from her own plan (claudia's count on s-9421bfa0: once in twenty her words named
	// another station than her call had started).
	if st, text := r.play("Radio Paradise"); st != "sent" || !strings.Contains(text, "RADIO_STARTING") ||
		!strings.Contains(text, `"station":"paradise"`) || !strings.Contains(text, `"name":"Radio Paradise"`) {
		t.Fatalf("play: %s %q", st, text)
	}
	if took := r.settled(1, "confirmed"); took > 1500*time.Millisecond {
		t.Errorf("settled after %v: not by the event", took)
	}
	if n := len(r.rows("package-call", "RADIO_PLAY", `"role"`)); n != 1 || r.called("play Radio Paradise") != 1 {
		t.Errorf("asked %d times, called %d times", n, r.called("play Radio Paradise"))
	}
	// CONTROL of the refusal: now it sounds, and stop is called
	if st, text := r.does("radio_stop", nil); st != "done" || r.called("stop") != 1 {
		t.Errorf("stop: %s %q, called %d", st, text, r.called("stop"))
	}
	// the plugin's own no
	if st, text := r.play("BBC Radio 4"); st != "failed" || !strings.Contains(text, "RADIO_NO_SUCH_STATION") {
		t.Errorf("no such station: %s %q", st, text)
	}
	// no sound: failed, and said aloud once
	r.play("Silent FM")
	r.settled(2, "failed")
	r.until("said aloud", time.Second, func() bool { return len(r.rows("plugin_say", "RADIO_STATION_NO_SOUND", "Silent FM")) == 1 })
	// the event is lost: the state call settles it when its time is over
	r.play("Untold FM")
	if took := r.settled(3, "confirmed"); took < 2500*time.Millisecond {
		t.Errorf("settled after %v with no event", took)
	}
	// CONTROL: a state that never comes
	r.play("Never FM")
	if took := r.settled(4, "unknown"); took < 2500*time.Millisecond || len(r.rows("package-carry-later", "still under way")) != 1 {
		t.Errorf("settled after %v", took)
	}
	// slower than she waits: not known, and its own event settles it
	if st, text := r.play("Slow FM"); st != "unknown" {
		t.Errorf("slow: %s %q", st, text)
	}
	r.settled(5, "confirmed")
	if n := len(r.rows("plugin_say")); n != 1 {
		t.Errorf("said aloud %d times", n)
	}
	if n := r.called("play Slow FM"); n != 1 {
		t.Errorf("slow: called %d times", n)
	}
}

// The plugin dies during a call, and while a deed is only sent. Then her own process dies while it plays.
func TestPortLiveCrashes(t *testing.T) {
	if !insidePort(t) {
		return
	}
	r := startRig(t, false, map[string]string{"WEB_RADIO_PLAYS": "paradise"})
	r.ready(1)
	plugin := os.Getenv("PORT_PLUGIN")

	type answer struct {
		st, text string
		at       time.Time
	}
	got := make(chan answer, 1)
	go func() {
		a, _ := r.ask("radio_play", map[string]any{"station": "slow"})
		got <- answer{fmt.Sprint(a["status"]), fmt.Sprint(a["text"]), time.Now()}
	}()
	time.Sleep(300 * time.Millisecond)
	killed := time.Now()
	r.kill(plugin)
	a := <-got
	if d := a.at.Sub(killed); a.st != "unknown" || d > 400*time.Millisecond {
		t.Errorf("killed during the call: %s %q after %v", a.st, a.text, d)
	}
	if st, text := r.play("paradise"); st != "refused" || !strings.Contains(text, "not running") {
		t.Errorf("while it is away: %s %q", st, text)
	}
	r.ready(2) // the plugin after Nina
	time.Sleep(500 * time.Millisecond)
	if n := r.called("play"); n != 0 {
		t.Errorf("the call was made again (%d)", n)
	}
	if n := len(r.rows("package-unloaded")); n != 1 {
		t.Errorf("its rules were taken away %d times", n)
	}

	// only sent, and it dies: never known
	if st, text := r.play("Never FM"); st != "sent" {
		t.Fatalf("%s %q", st, text)
	}
	r.kill(plugin)
	r.settled(1, "unknown")
	r.ready(3)
	if st, _ := r.play("paradise"); st != "sent" { // CONTROL: it serves again
		t.Errorf("after two crashes: %s", st)
	}
	r.settled(2, "confirmed")

	// she dies while it plays: it plays on, attaches to the new one, and can still be stopped
	self, _ := os.Executable()
	before := len(r.rows("plugin_loaded"))
	r.kill(self)
	r.until("she is gone", 5*time.Second, func() bool { _, err := net.Dial("unix", filepath.Join(r.dir, "ask.sock")); return err != nil })
	r.ready(before + 1) // Nina after the plugin
	if st, text := r.does("radio_now", nil); st != "ok" || !strings.Contains(text, "RADIO_PLAYING") {
		t.Errorf("after her restart: %s %q", st, text)
	}
	if st, text := r.does("radio_stop", nil); st != "done" {
		t.Errorf("stop after her restart: %s %q", st, text)
	}
}

// She is there first.
func TestPortLiveSheIsFirst(t *testing.T) {
	if !insidePort(t) {
		return
	}
	r := startRig(t, true, nil)
	r.ready(1)
	if st, _ := r.play("paradise"); st != "sent" {
		t.Error(st)
	}
	r.settled(1, "confirmed")
}

// A node that speaks other messages than the installed file says is not used.
func TestPortLiveAnotherModel(t *testing.T) {
	if !insidePort(t) {
		return
	}
	r := startRig(t, false, map[string]string{"WEB_RADIO_MODEL_SAID": "0123456789abcdef"})
	r.until("refused", 20*time.Second, func() bool { return len(r.rows("plugin_attach", "OTHER_MODEL")) > 0 })
	time.Sleep(500 * time.Millisecond)
	if st, text := r.play("paradise"); st != "refused" || r.called("play") != 0 || len(r.rows("plugin_loaded")) != 0 {
		t.Errorf("%s %q", st, text)
	}
}

// A plugin is installed while she runs, and started: its tools and rules are hers without a restart of hers. Before
// it is installed its node is told that no such plugin is there, and nothing of it is used.
func TestPortLiveInstalledLater(t *testing.T) {
	if !insidePort(t) {
		return
	}
	r := startRig(t, false, nil)
	// taken away before she can have read it: her core opens its rules first, which takes longer than this
	was, away := filepath.Join(r.dir, "plugins", "web-radio"), filepath.Join(r.dir, "web-radio")
	if err := os.Rename(was, away); err != nil {
		t.Fatal(err)
	}
	r.until("told that it is not installed", 20*time.Second, func() bool { return len(r.rows("plugin_attach", "NO_SUCH")) > 0 })
	if st, _ := r.play("paradise"); st != "refused" || len(r.rows("plugin_loaded")) != 0 {
		t.Fatalf("not installed: %s", st)
	}
	if err := os.Rename(away, was); err != nil {
		t.Fatal(err)
	}
	r.kill(os.Getenv("PORT_PLUGIN")) // the installer has it started; here it is started again
	r.ready(1)
	if st, text := r.play("paradise"); st != "sent" {
		t.Errorf("%s %q", st, text)
	}
	r.settled(1, "confirmed")
	if n := len(r.rows("plugin_tools")); n != 0 {
		t.Errorf("her voice did not take its tools: %v", r.rows("plugin_tools"))
	}
}
