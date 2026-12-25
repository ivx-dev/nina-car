//go:build grpc

package carcore

// VAL-IT34, HER PART OF IT, ON THE HOST WITH THE REAL NOTICES NODE (IVX-VAL, Integration and Validation Strategy v0.2):
//
//	"VAL-IT34 | Fail a settings write during profile switch and expire a deferred notice | Last committed value
//	 remains, zero cross-profile publication or expired notices | V1,V2,V4 · INF-T14/15, SEC-T05"
//
// and ivx-controller's order of it (s-fd30baf8, 25 December 2026): "with your -notices on (off in every image), one
// recorded run on the host: an unsaid note reaches Notices, a setting changed on the settings page is the one her
// core then uses, and the two do not disturb each other."
//
// Three real things in a network of their own: ivx-hmi's notices node (plugins/notices, its own process, on its
// TIPC address), her core as a car runs it, with the car's shipped rules and the notices on, and her settings page's
// answers at her pages' door. What her core USES of the setting is read where her rules read it: the cabin's world.
//
//	CAR_PERSONALITY=… NOTICES_NODE=…/notices NOTICES_CONFIG=…/plugins/notices/config/notices.json go test -tags grpc,nosherpa ./carcore -run VAL_IT34 -v
//
// The node is built from ivx-hmi (scripts/bazel build @notices//apps/NoticesPlugin/main:notices). Without it the
// test is skipped, and says so.
//
// NOT HERE, and said in the row: the settings page reaches her by her pages' door (a desktop's), not by IVI Core and
// Theia as in a car; the profile is switched by the notices' own operation (its stand-in's), not by the profile node
// (ivx-hmi plugins/profile, behind IVX_PROFILES), and her settings are the car's one account's: they do not follow
// a profile; nothing shows or says a notice; the deferred note that expires is handed to her real publisher as her
// core hands one, with a life of two seconds (her core's own notes live two minutes and half an hour).

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	theia "github.com/perotheia/theia/go"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"

	"github.com/nina-ai-dev/nina-core/core"

	"github.com/nina-ai-dev/nina-car/core/carcore/notices"
	np "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/nina_page"
	npb "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/notices"
)

// insideNoticesNet runs the test once more in a user and network namespace of its own, and is true there.
func insideNoticesNet(t *testing.T) bool {
	t.Helper()
	if os.Getenv("VAL_INSIDE") != "" {
		return true
	}
	for _, v := range []string{"NOTICES_NODE", "NOTICES_CONFIG"} {
		if os.Getenv(v) == "" {
			t.Skip(v + " is not set: the real notices node is not here, nothing of VAL-IT34 is run")
		}
	}
	c := exec.Command("/proc/self/exe", "-test.run=^"+t.Name()+"$", "-test.v", "-test.timeout=170s")
	c.Env = append(os.Environ(), "VAL_INSIDE=1")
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

// valRun: the three of the run.
type valRun struct {
	t    *testing.T
	node *exec.Cmd
	ref  *theia.Ref
	home string
	rule string // the car's shipped rules: with them she has the cabin's world, where her rules read quiet
	car  *Car
	end  func()
	door *grpc.ClientConn
	// answer: what the page was answered the last time it set do not disturb
	answer string
	// began: when her core was started the last time
	began time.Time
}

// startNode starts ivx-hmi's notices node and waits until it answers.
func (r *valRun) startNode() {
	r.t.Helper()
	r.node = exec.Command(os.Getenv("NOTICES_NODE"))
	r.node.Env = append(os.Environ(), "THEIA_CONFIG="+os.Getenv("NOTICES_CONFIG"))
	out, _ := os.OpenFile(filepath.Join(r.home, "notices-node.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	r.node.Stdout, r.node.Stderr = out, out
	if err := r.node.Start(); err != nil {
		r.t.Fatal(err)
	}
	for end := time.Now().Add(15 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		if _, err := r.state(); err == nil {
			return
		} else if time.Now().After(end) {
			r.t.Fatalf("the notices node does not answer: %v", err)
		}
	}
}

func (r *valRun) stopNode() {
	r.node.Process.Kill()
	r.node.Wait()
}

// state: what the notices list now, asked as the presenter would.
func (r *valRun) state() (*npb.NoticesState, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	return theia.Call[*npb.NoticesState](ctx, r.ref, &npb.NoticesNow{})
}

// hers: her notices listed now, by id, and the profile the notices have.
func (r *valRun) hers() (map[string]*npb.Notice, string) {
	r.t.Helper()
	st, err := r.state()
	if err != nil {
		r.t.Fatalf("the notices do not answer: %v", err)
	}
	out := map[string]*npb.Notice{}
	for _, n := range st.GetNotices() {
		if n.GetProducer() == notices.Producer {
			if out[n.GetId()] != nil {
				r.t.Errorf("the notices list %q twice", n.GetId())
			}
			out[n.GetId()] = n
		}
	}
	return out, st.GetProfile()
}

// until waits for what the notices list of hers.
func (r *valRun) until(what string, ok func(map[string]*npb.Notice) bool) map[string]*npb.Notice {
	r.t.Helper()
	var got map[string]*npb.Notice
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if got, _ = r.hers(); ok(got) {
			return got
		}
	}
	r.t.Fatalf("%s: the notices list of hers %v", what, ids(got))
	return nil
}

func ids(m map[string]*npb.Notice) (out []string) {
	for id, n := range m {
		out = append(out, id+"="+n.GetWords()+"/"+n.GetProfile())
	}
	return out
}

// profile switches the notices' profile, by the notices' own operation.
func (r *valRun) profile(to string) {
	r.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := theia.Call[*npb.NoticesAnswer](ctx, r.ref, &npb.NoticeProfile{Profile: to}); err != nil {
		r.t.Fatalf("the notices' profile to %q: %v", to, err)
	}
	if _, now := r.hers(); now != to {
		r.t.Fatalf("the notices' profile is %q, not %q", now, to)
	}
}

// startHer starts her core on the run's home, the notices on, her pages' door open.
func (r *valRun) startHer() {
	r.t.Helper()
	d, err := os.MkdirTemp("/tmp", "val")
	if err != nil {
		r.t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	car, err := Open(ctx, Options{Home: r.home, Rules: []string{r.rule}, Grpc: "unix:" + filepath.Join(d, "core.sock"), Notices: true, Pages: "unix:" + filepath.Join(d, "pages.sock")})
	if err != nil {
		cancel()
		r.t.Fatal(err)
	}
	car.K.View.Within = 50 * time.Millisecond // a note's time before her mind is asked for
	car.told.Retry = 400 * time.Millisecond   // while the notices do not answer
	done := make(chan error, 1)
	go func() { done <- car.Run(ctx) }()
	conn, err := grpc.NewClient("unix:"+filepath.Join(d, "pages.sock"), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		cancel()
		r.t.Fatal(err)
	}
	r.car, r.door, r.began = car, conn, time.Now()
	r.end = func() {
		conn.Close()
		cancel()
		select {
		case <-done:
		case <-time.After(15 * time.Second):
			r.t.Error("her core did not end in 15 s")
		}
		os.RemoveAll(d)
	}
}

// page is a call of her settings page at her pages' door: its status and its answer.
func (r *valRun) page(path, body string) (int, string) {
	r.t.Helper()
	ctx, cancel := context.WithTimeout(metadata.AppendToOutgoingContext(context.Background(), "plugin", fmt.Sprint(settingsPageID)), 20*time.Second)
	defer cancel()
	var out np.PageAnswer
	if err := r.door.Invoke(ctx, "/"+doorService+"/Call", &np.PageCall{Path: path, Body: []byte(body)}, &out, grpc.WaitForReady(true)); err != nil {
		r.t.Fatalf("her settings page %s %s: %v", path, body, err)
	}
	return int(out.Status), string(out.Body)
}

// dnd: do not disturb as her settings page reads it from her (waited for after a start: her page's state has her
// settings a moment after her panel is there).
func (r *valRun) dnd() bool {
	r.t.Helper()
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		status, body := r.page("/api/state", "")
		var st struct {
			Facts struct {
				Settings struct {
					DND *struct{ On bool } `json:"dnd"`
				}
			}
		}
		if status == 200 && json.Unmarshal([]byte(body), &st) == nil && st.Facts.Settings.DND != nil {
			return st.Facts.Settings.DND.On
		}
		if time.Now().After(end) {
			r.t.Fatalf("her settings page's state has no do not disturb: %d %s", status, body)
		}
	}
}

// dndIs waits for her settings page's state to say so.
func (r *valRun) dndIs(want bool) bool {
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if r.dnd() == want {
			return true
		}
	}
	return false
}

// quiet: what her core USES: the quiet her rules read from her world (her switch asks it there).
func (r *valRun) quiet() bool {
	if r.car.K.World == nil {
		r.t.Fatal("this car has no world: her rules are not here")
	}
	p, known := r.car.K.World.Dom.(interface{ Quiet() (float64, bool) }).Quiet()
	return known && p >= 0.5
}

// quietIs waits for her world's quiet to be so.
func (r *valRun) quietIs(want bool) bool {
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if r.quiet() == want {
			return true
		}
	}
	return false
}

func (r *valRun) setDND(on bool) int {
	r.t.Helper()
	arg := "off"
	if on {
		arg = "on"
	}
	status, body := r.page("/api/do", `{"action":"dnd","arg":"`+arg+`"}`)
	r.answer = body
	return status
}

func TestVAL_IT34NoticesAndSettingsTogether(t *testing.T) {
	if !insideNoticesNet(t) {
		return
	}
	standIn(t, "PARKED")
	r := &valRun{t: t, rule: shipped(t, true), home: homeWithNoKey(t), // no key in this car: her mind is not reached, her notes are not said
		ref: theia.Peer("notices", theia.Addr{Type: 0xd0495301, Instance: 19})}
	r.startNode()
	defer func() { r.stopNode() }()
	_, first := r.hers() // the profile the notices have at their start
	r.startHer()
	ended := false
	defer func() {
		if !ended {
			r.end()
		}
	}()
	// a step's verdict is its own: PASS only when nothing of the step failed
	failed := 0
	fail := func(format string, a ...any) {
		t.Helper()
		failed++
		t.Errorf(format, a...)
	}
	pass := func(step, format string, a ...any) {
		t.Helper()
		if failed == 0 {
			t.Log("PASS " + step + ": " + fmt.Sprintf(format, a...))
		} else {
			t.Log("FAIL " + step)
		}
		failed = 0
	}
	say := func(key, words string) { // a note of the machine she runs on: public, half an hour's life
		r.car.K.View.SayKey("machine", "urgent", key, "For you: "+words, words)
	}
	ask := func(key, words string) { // a question of hers: private, as long as it is open
		r.car.K.View.SayKey("security", "important+ask", "ask:"+key, "Before it goes, ask the person.", words)
	}

	// 1. AN UNSAID NOTE REACHES THE NOTICES: the real node lists it, hers, with its words for the person.
	say("hot", "The machine I run on is too hot.")
	got := r.until("her note", func(m map[string]*npb.Notice) bool { return len(m) == 1 })
	for _, n := range got {
		if n.GetWords() != "The machine I run on is too hot." || n.GetProfile() != first || first == "" || n.GetLastsMs() == 0 ||
			n.GetSensitivity() != npb.NoticeSensitivity_NoticeSensitivity_NOTICE_PUBLIC || n.GetLevel() != npb.NoticeLevel_NoticeLevel_NOTICE_URGENT {
			fail("1: her note at the notices: %v", n)
		}
	}
	pass("1", "an unsaid note of hers is listed by the real notices node, with its words, public, urgent, the notices' profile")

	// 2. A SETTING CHANGED ON THE SETTINGS PAGE IS THE ONE HER CORE THEN USES (and after her next start: step 7).
	if r.dnd() || r.quiet() {
		t.Fatalf("2: before anything was set: do not disturb on her page %v, the quiet her rules read %v", r.dnd(), r.quiet())
	}
	if status := r.setDND(true); status != 200 || !r.dnd() || !r.quietIs(true) || len(inLog(r.car, "settings", "set")) != 1 {
		t.Fatalf("2: the page set do not disturb: %d, her page's state %v, the quiet her rules read %v, her log's rows %v", status, r.dnd(), r.quiet(), inLog(r.car, "settings", "set"))
	}
	pass("2", "do not disturb set on her settings page: her page's state has it, her rules read quiet from her world, one row in her log")

	// 3. THE TWO DO NOT DISTURB EACH OTHER: six rounds, in each a setting changed on the page and a note of a key of
	// its own, at the same moment. Every note is listed once, do not disturb is the last one set, her log has a row
	// for each setting and each note told, and none lost.
	const rounds = 6
	for i := 0; i < rounds; i++ {
		on := i%2 == 1
		done := make(chan int, 1)
		go func() { done <- r.setDND(on) }()
		say(fmt.Sprintf("round%d", i), fmt.Sprintf("Round %d of the run.", i))
		if status := <-done; status != 200 {
			t.Fatalf("3: round %d: the page's setting was answered %d", i, status)
		}
		if r.dnd() != on || !r.quietIs(on) {
			t.Fatalf("3: round %d: after it was set %v do not disturb is %v on the page and the quiet her rules read is %v", i, on, r.dnd(), r.quiet())
		}
	}
	got = r.until("the rounds' notes", func(m map[string]*npb.Notice) bool { return len(m) == rounds+1 })
	for i := 0; i < rounds; i++ {
		found := false
		for _, n := range got {
			found = found || n.GetWords() == fmt.Sprintf("Round %d of the run.", i)
		}
		if !found {
			fail("3: round %d's note is not at the notices: %v", i, ids(got))
		}
	}
	if sets, told, lost := inLog(r.car, "settings", "set"), inLog(r.car, "sys", "notice_told"), inLog(r.car, "sys", "notice_lost"); len(sets) != rounds+1 || len(told) != rounds+1 || len(lost) != 0 {
		fail("3: her log: %d settings set, %d notices told, %d lost; want %d, %d, 0", len(sets), len(told), len(lost), rounds+1, rounds+1)
	}
	if r.dnd() != true { // the last round set it on
		fail("3: do not disturb is not the last one set")
	}
	pass("3", "%d rounds of a setting and a note at one moment: every note listed once, every setting kept, nothing lost", rounds)

	// 4. ZERO CROSS-PROFILE PUBLICATION: a question of hers is private. With the notices at another profile it is
	// not listed, and a note she has then is that profile's; back at the first, what was private there is gone and
	// the other profile's note is not listed.
	ask("7", "May I send the note to Ana?")
	r.until("her question", func(m map[string]*npb.Notice) bool { return m["security/ask:7"] != nil })
	r.profile("other")
	if m, _ := r.hers(); len(m) != 0 {
		fail("4: at another profile the notices list of hers: %v", ids(m))
	}
	ask("8", "May I read the message aloud?")
	m := r.until("her question at the other profile", func(m map[string]*npb.Notice) bool { return len(m) == 1 })
	if n := m["security/ask:8"]; n == nil || n.GetProfile() != "other" || n.GetSensitivity() != npb.NoticeSensitivity_NoticeSensitivity_NOTICE_PRIVATE {
		fail("4: her question at the other profile: %v", ids(m))
	}
	r.profile(first)
	m, _ = r.hers()
	if m["security/ask:7"] != nil || m["security/ask:8"] != nil || len(m) != rounds+1 { // the public ones of the first profile are listed again
		fail("4: back at the first profile the notices list of hers: %v (want the %d public ones alone)", ids(m), rounds+1)
	}
	pass("4", "a private note is listed at its own profile alone, and is gone when its profile is left")

	// 5. A DEFERRED NOTICE THAT EXPIRES IS NEVER PUBLISHED. The notices are away. A note of two seconds' life is
	// handed to her publisher, and one of her core's own (half an hour's life). The short one's life ends before the
	// notices are back: her log says it was lost. The notices come back, empty: the long one is told then, the
	// short one never.
	r.stopNode()
	r.car.told.Told(core.UnsaidNote{ID: "brief", Key: "brief", Domain: "machine", Level: "info", Words: "Gone in two seconds.", At: r.car.K.Cfg.Now(), LastsMs: 2000})
	say("waits", "This one waits for the notices.")
	waitRows(t, "5: her log's row of the note whose life ended", 1, func() []map[string]any { return inLog(r.car, "sys", "notice_lost") })
	if lost := inLog(r.car, "sys", "notice_lost"); len(lost) != 1 || !strings.Contains(fmt.Sprint(lost[0]["why"]), "its life was over") {
		fail("5: her log's rows of notes lost: %v", lost)
	}
	r.startNode()
	m = r.until("the note that waited", func(m map[string]*npb.Notice) bool { return len(m) == 1 })
	for _, n := range m {
		if n.GetWords() != "This one waits for the notices." {
			fail("5: after the notices came back they list of hers: %v", ids(m))
		}
	}
	time.Sleep(3 * r.car.told.Retry)
	if m, _ = r.hers(); len(m) != 1 {
		fail("5: the note whose life was over reached the notices: %v", ids(m))
	}
	pass("5", "with the notices away a note waits; the one whose life ended is lost and said so, never published; the other is told when they are back")

	// 6. A SETTINGS WRITE THAT FAILS: LAST COMMITTED VALUE REMAINS. Her settings are kept in her log; another writer
	// holds her log's file (as a backup or a second program would), so her row cannot be written. The page sets do
	// not disturb off: the answer must not be 200, and do not disturb stays on, now and after her next start.
	// (Her core reads her settings from her log once more five seconds after her start, nina-core core.go SetVoice:
	// this step begins after that, or that reading would put the committed value back by itself. Before nina-core
	// e7e0bbd the write that failed was answered 200, stayed in her mind and went into the next setting's row.)
	time.Sleep(time.Until(r.began.Add(8 * time.Second)))
	lock, err := sql.Open("sqlite", "file:"+LogPath(r.home)+"?_pragma=busy_timeout(200)")
	if err != nil {
		t.Fatal(err)
	}
	conn, err := lock.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(context.Background(), "BEGIN IMMEDIATE"); err != nil {
		t.Fatalf("6: her log's file could not be held: %v", err)
	}
	rowsBefore := len(inLog(r.car, "settings", "set"))
	began := time.Now()
	status := r.setDND(false)
	took := time.Since(began)
	conn.ExecContext(context.Background(), "ROLLBACK")
	conn.Close()
	lock.Close()
	time.Sleep(500 * time.Millisecond)
	page, uses, rowsAfter := r.dnd(), r.quiet(), len(inLog(r.car, "settings", "set"))
	t.Logf("6: with her log's file held the page set do not disturb OFF: answered %d %s after %v; then her page's state says %v, the quiet her rules read is %v, her log's rows of settings %d before and %d after (the last committed: on)",
		status, r.answer, took.Round(100*time.Millisecond), page, uses, rowsBefore, rowsAfter)
	if rowsAfter != rowsBefore {
		t.Fatalf("6: the write did not fail: the control of this step does not hold (%d rows, then %d)", rowsBefore, rowsAfter)
	}
	if status == 200 || !strings.Contains(r.answer, "could not be saved") || !page || !uses {
		fail("6: AGAINST VAL-IT34 ('Last committed value remains'): the write of her setting failed (no row in her log): the page was answered %d %s (want an error that says it could not be saved), her page's state then said %v and her rules read quiet %v (the last committed: on, true)", status, r.answer, page, uses)
	}
	pass("6", "a settings write that fails is refused to the page in words (%d %s); her page's state and the quiet her rules read are the last committed", status, r.answer)

	// 6b. THE FAILED WRITE DOES NOT COME IN WITH THE NEXT ONE. Her log's file is free again; the page changes ANOTHER
	// setting (her do-not-disturb times, to none). Its row must still say do not disturb on, her page too, and her
	// rules still read quiet: the write that was refused is not kept anywhere.
	status2, body2 := r.page("/api/do", `{"action":"dnd_spans","arg":"[]"}`)
	time.Sleep(500 * time.Millisecond)
	rows := inLog(r.car, "settings", "set")
	row, page2, uses2 := rows[len(rows)-1]["dnd"], r.dnd(), r.quiet()
	t.Logf("6b: then the page set her do-not-disturb times to none: answered %d %s; her log's newest row of settings says do not disturb %v (%d rows), her page's state %v, her rules read quiet %v",
		status2, body2, row, len(rows), page2, uses2)
	if status2 != 200 || len(rows) != rowsBefore+1 {
		fail("6b: the next setting was not taken: %d, %d rows after %d", status2, len(rows), rowsBefore)
	}
	if row != true || !page2 || !uses2 {
		fail("6b: AGAINST VAL-IT34 ('Last committed value remains'): the write that was refused came in with the next setting: her log's row says do not disturb %v, her page %v, her rules read quiet %v (the last committed: on)", row, page2, uses2)
	}
	pass("6b", "the refused write is not kept: the next setting's row, her page and her rules have the last committed value")

	// 7. AFTER HER NEXT START on the same home: the setting is the one her log has last, on her page and where her
	// rules read it, and the notices still list what they did: her start publishes nothing again.
	before, _ := r.hers()
	r.end()
	ended = true
	r.startHer()
	ended = false
	want := row == true
	// THE FIRST ANSWER her page gets after the start already has it: nobody who opens her settings right after a start
	// sees another switch. (Before nina-core ba06252 her settings were read five seconds after her start: the first
	// answer said off, the right one came after 5.2 s.)
	restarted := r.dnd() == want
	pageAfter := time.Since(r.began)
	restartedUses := r.quietIs(want)
	t.Logf("7: after her start the first answer of her page's state says %v (%v after the start); her rules read quiet %v", r.dnd(), pageAfter.Round(100*time.Millisecond), r.quiet())
	time.Sleep(2 * r.car.told.Retry)
	now, _ := r.hers()
	if !restarted || !restartedUses {
		fail("7: after her next start do not disturb is not what her log has last (%v): her page's first answer had it %v, the quiet her rules read %v", want, restarted, restartedUses)
	}
	if len(now) != len(before) {
		fail("7: her start changed what the notices list of hers: %v, before %v", ids(now), ids(before))
	}
	pass("7", "after her next start do not disturb is what her log has last (%v) in her page's first answer and where her rules read it; the notices list the same %d of hers", want, len(now))
}
