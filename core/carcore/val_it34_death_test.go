//go:build grpc

package carcore

// DOES A NOTICE OF HERS OUTLIVE ITS NOTE WHEN HER CORE DIES? ivx-controller's question (s-fd30baf8, 25 December
// 2026), after a run of nina-core's tests ended in the Metis runtime's C code: "in a car her core would die of this
// and be started again by its unit: after such an end, is the next start whole … anything else lost?" and then
// "kill her after step 2, start, look at the list: does a notice outlive its note."
//
// VAL-IT34's rig (val_it34_live_test.go): ivx-hmi's real notices node in a network of its own. Here her core is a
// PROCESS of its own (this test binary once more, as her), so that it can be killed as the kernel kills: SIGKILL, no
// word of farewell. Her first life tells three notes: one of the machine (public, half an hour), a question of hers
// (private, two minutes), and one of six seconds' life. She is killed. Her second life starts on the same home.
//
// The answers are logged, each with its number; what is asserted is what her design says and what the notices' own
// README says (a notice ends by its life, by the notices' clock):
//
//	A. her death takes nothing from the list: the notices keep what she told;
//	B. her next start tells nothing again; it TAKES BACK her earlier life's QUESTION (the question, and the deed
//	   that waited for its answer, ended with her core) and leaves every other notice to its life;
//	C. a notice ends at its own life's end, by the notices' clock, with her dead or alive again;
//	D. a note of the same key in a later life REPLACES the notice of her first: one, with the new words;
//	E. CONTROL: a question that her new life asks at its very start, under the key of the one her earlier life left
//	   listed, is listed with the new life's words and STAYS: the taking back is of the earlier life's only.
//
// So a notice does outlive HER, never its own life; a question does not outlive her next start. (The first run of
// this, 25 December 2026, before B's taking back was built: the question stayed listed for its two minutes, with
// nobody holding it. ivx-controller ruled the taking back on s-fd30baf8.)

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	theia "github.com/perotheia/theia/go"

	"github.com/nina-ai-dev/nina-core/core"

	npb "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/notices"
)

// herLife: this process is her core, on the home and with the rules it was given, until it is killed. It tells the
// notes of VAL_HER_SAYS ("say|key|words", "ask|key|words", "brief|key|words": the last has six seconds' life),
// and then writes the file VAL_HER_READY.
func herLife(t *testing.T) {
	standIn(t, "PARKED")
	d, err := os.MkdirTemp("/tmp", "val")
	if err != nil {
		t.Fatal(err)
	}
	car, err := Open(context.Background(), Options{Home: os.Getenv("VAL_HER_HOME"), Rules: []string{os.Getenv("VAL_HER_RULES")},
		Grpc: "unix:" + filepath.Join(d, "core.sock"), Notices: true})
	if err != nil {
		t.Fatal(err)
	}
	car.K.View.Within = 50 * time.Millisecond
	car.told.Retry = 400 * time.Millisecond
	go car.Run(context.Background())
	for _, s := range strings.Split(os.Getenv("VAL_HER_SAYS"), ";") {
		switch p := strings.Split(s, "|"); p[0] {
		case "say":
			car.K.View.SayKey("machine", "urgent", p[1], "For you: "+p[2], p[2])
		case "ask":
			car.K.View.SayKey("security", "important+ask", "ask:"+p[1], "Before it goes, ask the person.", p[2])
		case "brief":
			car.told.Told(core.UnsaidNote{ID: p[1], Key: p[1], Domain: "machine", Level: "info", Words: p[2], At: car.K.Cfg.Now(), LastsMs: 6000})
		}
	}
	time.Sleep(time.Second) // her notes' time before her mind is asked for, and a turn of her publisher
	os.WriteFile(os.Getenv("VAL_HER_READY"), []byte("ready"), 0o600)
	select {}
}

func TestVAL_IT34ANoticeAfterHerDeath(t *testing.T) {
	if os.Getenv("VAL_HER_HOME") != "" {
		herLife(t)
		return
	}
	if !insideNoticesNet(t) {
		return
	}
	r := &valRun{t: t, rule: shipped(t, true), home: homeWithNoKey(t),
		ref: theia.Peer("notices", theia.Addr{Type: 0xd0495301, Instance: 19})}
	r.startNode()
	defer func() { r.stopNode() }()
	lives := 0
	life := func(says string) *exec.Cmd {
		t.Helper()
		lives++
		ready := filepath.Join(r.home, fmt.Sprintf("ready-%d", lives))
		c := exec.Command("/proc/self/exe", "-test.run=^"+t.Name()+"$", "-test.timeout=150s")
		c.Env = append(os.Environ(), "VAL_HER_HOME="+r.home, "VAL_HER_RULES="+r.rule, "VAL_HER_SAYS="+says, "VAL_HER_READY="+ready)
		out, _ := os.OpenFile(filepath.Join(r.home, fmt.Sprintf("her-life-%d.log", lives)), os.O_CREATE|os.O_WRONLY, 0o600)
		c.Stdout, c.Stderr = out, out
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Process.Kill(); c.Wait() })
		for end := time.Now().Add(60 * time.Second); ; time.Sleep(50 * time.Millisecond) {
			if _, err := os.Stat(ready); err == nil {
				return c
			} else if time.Now().After(end) {
				b, _ := os.ReadFile(out.Name())
				t.Fatalf("her life %d did not come up in 60 s:\n%s", lives, b)
			}
		}
	}
	words := func(m map[string]*npb.Notice, has string) (string, bool) {
		for _, n := range m {
			if strings.Contains(n.GetWords(), has) {
				return n.GetWords(), true
			}
		}
		return "", false
	}

	first := life("say|hot|The machine I run on is too hot.;ask|door|May I open the door?;brief|brief|Gone in six seconds.")
	told := time.Now()
	before := r.until("the three notes of her first life", func(m map[string]*npb.Notice) bool { return len(m) == 3 })
	t.Logf("her first life told %d: %v", len(before), ids(before))

	// A. SIGKILL: no farewell.
	if err := first.Process.Signal(syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	first.Wait()
	killed := time.Now()
	time.Sleep(500 * time.Millisecond)
	after, _ := r.hers()
	if len(after) != 3 {
		t.Errorf("A: her death changed the list: %v, before %v", ids(after), ids(before))
	}
	t.Logf("A: half a second after her death (SIGKILL) the notices list %d of hers: %v", len(after), ids(after))

	// B. her next start, on the same home, with nothing to tell.
	life("")
	started := time.Now()
	time.Sleep(1200 * time.Millisecond) // three turns of her publisher
	now, _ := r.hers()
	_, hot := words(now, "too hot")
	_, door := words(now, "open the door")
	if !hot || door {
		t.Errorf("B: after her next start the notices list of hers %v: the machine's note there %v (it is to stay), her earlier life's question there %v (it is to be gone)", ids(now), hot, door)
	}
	t.Logf("B: %v after her next start (%v after her death) the notices list %d of hers: the machine's note %v, her earlier life's question %v: her start told nothing again, took back the question and left the note",
		time.Since(started).Round(100*time.Millisecond), time.Since(killed).Round(100*time.Millisecond), len(now), hot, door)

	// C. the note of six seconds ends by the notices' clock, though she who told it is dead and her next life never
	// knew it.
	var gone time.Duration
	for end := told.Add(20 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		m, _ := r.hers()
		if _, there := words(m, "six seconds"); !there {
			gone = time.Since(told)
			break
		} else if time.Now().After(end) {
			t.Fatalf("C: the note of six seconds' life is still listed 20 s after it was told: %v", ids(m))
		}
	}
	// (told about a second before her first life said it was up, where this clock starts)
	if gone < 4*time.Second || gone > 8*time.Second {
		t.Errorf("C: the note of six seconds' life left the list %v after her first life was up (it was told a second before)", gone.Round(100*time.Millisecond))
	}
	t.Logf("C: the note of six seconds' life left the list %v after her first life was up (it was told a second before), by the notices' own clock; its teller was killed %v after she was up",
		gone.Round(100*time.Millisecond), killed.Sub(told).Round(100*time.Millisecond))
	m, _ := r.hers()
	for _, n := range m {
		t.Logf("   still listed: %q, private %v, a life of %d s from when it was told", n.GetWords(),
			n.GetSensitivity() != npb.NoticeSensitivity_NoticeSensitivity_NOTICE_PUBLIC, n.GetLastsMs()/1000)
	}

	// D. a third life tells the machine's note anew, in other words: the notice of her first life is replaced. (It
	// asks a question too, for E.)
	third := life("say|hot|The machine I run on has cooled.;ask|door|May I open the door, the third time?")
	m = r.until("the machine's note and the question of her third life", func(m map[string]*npb.Notice) bool {
		_, cooled := words(m, "has cooled")
		_, asked := words(m, "the third time")
		return cooled && asked
	})
	if _, old := words(m, "too hot"); old || len(m) != 2 {
		t.Errorf("D: a note of the same key in a later life did not replace the notice of her first: %v", ids(m))
	}
	t.Logf("D: a note of the same key in a later life replaced the notice of her first: the notices list %d of hers: %v", len(m), ids(m))

	// E. CONTROL. Her third life is killed with its question listed. Her fourth asks under the same key at its very
	// start: the list has the fourth's words, one question, and it is still there after three turns of her publisher.
	third.Process.Signal(syscall.SIGKILL)
	third.Wait()
	life("ask|door|May I open the door, the fourth time?")
	m = r.until("the question of her fourth life", func(m map[string]*npb.Notice) bool {
		_, there := words(m, "the fourth time")
		return there
	})
	time.Sleep(1500 * time.Millisecond)
	m, _ = r.hers()
	_, mine := words(m, "the fourth time")
	_, earlier := words(m, "the third time")
	_, cooled := words(m, "has cooled")
	if !mine || earlier || !cooled || len(m) != 2 {
		t.Errorf("E: her fourth life's question there %v (it is to stay), her third life's there %v (it is to be gone), the machine's note there %v (it is to stay): %v", mine, earlier, cooled, ids(m))
	}
	t.Logf("E: 1.5 s after her fourth life asked under the same key: its question listed %v, her third life's %v, the machine's note %v: the notices list %d of hers: %v", mine, earlier, cooled, len(m), ids(m))
}
