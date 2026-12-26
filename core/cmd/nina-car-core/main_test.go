//go:build grpc && linux

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	panelv1 "github.com/nina-ai-dev/fsttm-live/api/panel/v1"
)

// bin: nina-car-core built once for these tests (as the image builds it: -tags grpc,nosherpa)
var bin string

func TestMain(m *testing.M) {
	d, err := os.MkdirTemp("", "ncc-bin")
	if err != nil {
		panic(err)
	}
	bin = filepath.Join(d, "nina-car-core")
	if out, err := exec.Command("go", "build", "-tags", "grpc,nosherpa", "-o", bin, ".").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build: %v\n%s", err, out)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(d)
	os.Exit(code)
}

func fakeMind(t *testing.T) string {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{
			"message": map[string]any{"role": "assistant", "content": "ok"}, "finish_reason": "stop"}}})
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/v1/chat/completions"
}

func home(t *testing.T, mindURL, plugins string) string {
	h := t.TempDir()
	p := filepath.Join(h, ".config", "nina-car", "dialogue.yaml")
	os.MkdirAll(filepath.Dir(p), 0o700)
	os.WriteFile(p, []byte("models:\n  mind: openai:fake\n  mind_url: "+mindURL+"\naudio:\n  device: none\n  ref: -1\n"+
		"dialog:\n  wake:\n    mode: cloud\n"+plugins), 0o600)
	return h
}

func sock(t *testing.T) string {
	d, _ := os.MkdirTemp("/tmp", "ncc")
	t.Cleanup(func() { os.RemoveAll(d) })
	return filepath.Join(d, "core.sock")
}

// listening: the TCP ports the process pid listens on (its socket fds matched with /proc/net/tcp{,6}'s LISTEN rows)
func listening(t *testing.T, pid int) []string {
	inodes := map[string]bool{}
	fds, _ := os.ReadDir(fmt.Sprintf("/proc/%d/fd", pid))
	for _, fd := range fds {
		l, err := os.Readlink(fmt.Sprintf("/proc/%d/fd/%s", pid, fd.Name()))
		if err == nil && strings.HasPrefix(l, "socket:[") {
			inodes[strings.TrimSuffix(strings.TrimPrefix(l, "socket:["), "]")] = true
		}
	}
	var out []string
	for _, f := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(bytes.NewReader(b))
		sc.Scan() // the header
		for sc.Scan() {
			x := strings.Fields(sc.Text())
			if len(x) > 9 && x[3] == "0A" && inodes[x[9]] { // 0A: LISTEN
				out = append(out, x[1])
			}
		}
	}
	return out
}

// The car core as a process: her panel's socket is her only door. No TCP port listens (her panel's HTTP is not there),
// and it ends on SIGTERM.
func TestTheCarCoreListensOnNoTCPPort(t *testing.T) {
	s := sock(t)
	cmd := exec.Command(bin, "-home", home(t, fakeMind(t), ""), "-grpc", "unix:"+s)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	deadline := time.Now().Add(15 * time.Second)
	for {
		if _, err := os.Stat(s); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no socket in 15 s: %s", stderr.String())
		}
		time.Sleep(50 * time.Millisecond)
	}
	time.Sleep(500 * time.Millisecond) // anything else she would open, opened by now
	if l := listening(t, cmd.Process.Pid); len(l) > 0 {
		t.Fatalf("the car core listens on TCP %v: her panel's socket is her only door", l)
	}
	cmd.Process.Signal(os.Interrupt)
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("she did not end in 10 s on SIGINT")
	}
}

// CONTROL for the listener check: a config whose web plugin would serve HTTP is still gRPC alone (carcore sets it), so
// the check's own soundness is shown on a process that does listen: this test itself, through its fake mind.
func TestTheListenerCheckSeesAListener(t *testing.T) {
	fakeMind(t)
	if len(listening(t, os.Getpid())) == 0 {
		t.Fatal("the check sees no listener in a process that has one (its fake mind)")
	}
}

// A plugin the car core does not carry (gpio: a board's lines), named in her config, is refused at her start, said.
func TestAPluginTheCarDoesNotCarryIsRefused(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-home", home(t, fakeMind(t), "plugins:\n  gpio:\n    enabled: false\n"), "-grpc", "unix:"+sock(t))
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatal("she started with gpio in her config")
	}
	if !strings.Contains(string(out), "no such plugin") || !strings.Contains(string(out), "gpio") {
		t.Fatalf("refused without saying why: %s", out)
	}
}

// Her panel cannot listen on its socket (a path longer than a socket's address holds): she ends, non-zero, saying
// why, rather than run on unreachable (the platform's unit restarts her or fails visibly).
func TestASocketSheCannotListenOnEndsHer(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	long := filepath.Join(t.TempDir(), strings.Repeat("x", 120), "core.sock")
	os.MkdirAll(filepath.Dir(long), 0o700)
	cmd := exec.CommandContext(ctx, bin, "-home", home(t, fakeMind(t), ""), "-grpc", "unix:"+long)
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatal("she ran on with no panel (killed after 30 s)")
	}
	if err == nil {
		t.Fatalf("she ended with 0: %s", out)
	}
	if !strings.Contains(string(out), "her panel") {
		t.Fatalf("ended without saying why: %s", out)
	}
}

// Her view runs as another user: with -panel-group her group may open the socket, also after a core that was killed left
// one; without it nobody but she may.
func TestHerPanelForHerGroup(t *testing.T) {
	s := sock(t)
	run := func(want os.FileMode, args ...string) {
		t.Helper()
		cmd := exec.Command(bin, append([]string{"-home", home(t, fakeMind(t), ""), "-grpc", "unix:" + s}, args...)...)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		defer cmd.Wait()
		defer cmd.Process.Kill() // the socket stays
		var got os.FileMode
		for end := time.Now().Add(15 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
			if c, err := net.Dial("unix", s); err == nil {
				c.Close()
				time.Sleep(200 * time.Millisecond)
				fi, _ := os.Stat(s)
				if got = fi.Mode().Perm(); got == want {
					return
				}
			}
		}
		t.Fatalf("%v: %v, not %v", args, got, want)
	}
	run(0o660, "-panel-group")
	run(0o660, "-panel-group")
	run(0o600)
}

// goModule: where a module of this build is on this machine, fetched when it is not there.
func goModule(t *testing.T, mod string) string {
	t.Helper()
	out, err := exec.Command("go", "mod", "download", "-json", mod).Output()
	var m struct{ Dir string }
	if err != nil || json.Unmarshal(out, &m) != nil || m.Dir == "" {
		t.Fatalf("%s: %v %s", mod, err, out)
	}
	return m.Dir
}

// With -sound her microphone is recorded once the person has switched it on, by pw-record, and not before.
func TestHerMicrophoneIsThePersons(t *testing.T) {
	d, s := t.TempDir(), sock(t)
	os.WriteFile(filepath.Join(d, "pw-record"), []byte("#!/bin/sh\necho \"$@\" >> "+d+"/ran\nexec cat /dev/zero\n"), 0o755)
	cmd := exec.Command(bin, "-home", home(t, fakeMind(t), "prefs:\n  mic: false\n"), "-grpc", "unix:"+s, "-sound", "-wake", filepath.Join(goModule(t, "github.com/nina-ai-dev/fsttm-live"), "models", "oww"))
	arch := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[runtime.GOARCH]
	cmd.Env = append(os.Environ(), "PATH="+d+":"+os.Getenv("PATH"), "ORT_LIB="+filepath.Join(goModule(t, "github.com/k2-fsa/sherpa-onnx-go-linux"), "lib", arch+"-unknown-linux-gnu", "libonnxruntime.so"))
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Wait()
	defer cmd.Process.Signal(os.Interrupt)
	cc, err := grpc.NewClient("unix:"+s, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer cc.Close()
	mic := func(word string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		defer cancel()
		if _, err := panelv1.NewPanelClient(cc).Do(ctx, &panelv1.Action{Action: "mic", Arg: word}, grpc.WaitForReady(true)); err != nil {
			t.Fatal(err)
		}
	}
	mic("off") // she answers: she runs
	time.Sleep(700 * time.Millisecond)
	if b, err := os.ReadFile(d + "/ran"); err == nil {
		t.Fatalf("recorded with the microphone off: %s", b)
	}
	mic("on")
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if b, _ := os.ReadFile(d + "/ran"); strings.Contains(string(b), "--rate=16000") {
			return
		}
		if time.Now().After(end) {
			t.Fatal("no recording in 5 s")
		}
	}
}

// KILLED HARD, SHE STARTS AGAIN ON THE SAME HOME; AND A STOP IS QUICK (ivx-controller, 25 December 2026, with Run's
// wait at its end: "a kill -9 of her core (the update's step, a crash) must still leave a log the next start opens",
// and "her unit's stop in a car must not get slower than its stop timeout allows": her unit sets no TimeoutStopSec,
// so systemd's 90 s). She runs, is killed with SIGKILL twice in a row, and each next start on that home listens on
// her panel's socket; then SIGTERM: she has ended within 5 s (Run waits 3 s at most for what it started), with 0.
func TestKilledHardSheStartsAgainOnTheSameHomeAndAStopIsQuick(t *testing.T) {
	h, s := home(t, fakeMind(t), ""), sock(t)
	start := func() *exec.Cmd {
		t.Helper()
		os.Remove(s)
		cmd := exec.Command(bin, "-home", h, "-grpc", "unix:"+s)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		for end := time.Now().Add(20 * time.Second); ; time.Sleep(50 * time.Millisecond) {
			if c, err := net.Dial("unix", s); err == nil {
				c.Close()
				return cmd
			}
			if time.Now().After(end) {
				cmd.Process.Kill()
				cmd.Wait()
				t.Fatal("she does not listen on her panel's socket in 20 s")
			}
		}
	}
	for i := 0; i < 2; i++ {
		cmd := start()
		time.Sleep(1500 * time.Millisecond) // a beat of hers, in the middle of her writing
		cmd.Process.Kill()
		cmd.Wait()
	}
	cmd := start() // the third start, after two hard ends: her log opens
	time.Sleep(1500 * time.Millisecond)
	began := time.Now()
	cmd.Process.Signal(syscall.SIGTERM)
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	select {
	case err := <-ended:
		t.Logf("a stop took %s", time.Since(began).Round(time.Millisecond))
		if err != nil {
			t.Errorf("her end at a stop: %v", err)
		}
	case <-time.After(5 * time.Second):
		cmd.Process.Kill()
		t.Fatal("she had not ended 5 s after SIGTERM")
	}
}
