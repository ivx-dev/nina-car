package carcore

import (
	"context"
	"encoding/json"
	"os"
	"sync"
	"testing"
	"time"

	theia "github.com/perotheia/theia/go"
	ucmpb "github.com/perotheia/theia/go/msgs/system/services/ucm"
	"golang.org/x/sys/unix"
)

// The car's software from her settings page (software.go, IVX-PLT-UPD v0.1): the page's /api/software is answered by
// her, from a stand-in of Theia's UCM ON THE WIRE (a real node at UcmImageIf's type, at an instance of this test's own),
// in her panel's JSON. Its controls: software_controls.py (each breaks one place, and its case must fail).

// ucmStandIn: what UCM says, and what it was asked.
type ucmStandIn struct {
	mu      sync.Mutex
	status  *ucmpb.ImageStatus
	reply   *ucmpb.UcmReply
	asked   []string
	release string
}

func (u *ucmStandIn) heard(what string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.asked = append(u.asked, what)
}

func (u *ucmStandIn) all() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]string(nil), u.asked...)
}

// standInUCM: a node at UcmImageIf's type; with `up` false, nobody is there. Its address, and the asker that reaches it.
func standInUCM(t *testing.T, u *ucmStandIn, up bool) imageAsker {
	t.Helper()
	fd, err := unix.Socket(unix.AF_TIPC, unix.SOCK_RDM, 0)
	if err != nil {
		t.Skipf("no TIPC here (modprobe tipc): %v", err)
	}
	unix.Close(fd)
	at := theia.Addr{Type: ucmType, Instance: 9700 + uint32(os.Getpid()%400)*20}
	ask := ucmAt{theia.NewRef("ucm_daemon", at)}
	if !up {
		return ask
	}
	p := theia.NewProcess("ucm_standin")
	n := p.Node("ucm_daemon", at)
	theia.OnCall(n, func(*ucmpb.ImageRequest) (*ucmpb.ImageStatus, error) {
		u.heard("image")
		u.mu.Lock()
		defer u.mu.Unlock()
		return u.status, nil
	})
	theia.OnCall(n, func(*ucmpb.CheckRequest) (*ucmpb.UcmReply, error) {
		u.heard("check")
		u.mu.Lock()
		defer u.mu.Unlock()
		return u.reply, nil
	})
	theia.OnCall(n, func(m *ucmpb.InstallRequest) (*ucmpb.UcmReply, error) {
		u.heard("install")
		u.mu.Lock()
		defer u.mu.Unlock()
		u.release = m.GetRelease()
		return u.reply, nil
	})
	started := make(chan bool)
	n.OnInit(func() error { close(started); return nil })
	done := make(chan int, 1)
	go func() { done <- p.Run() }()
	select {
	case <-started:
	case <-time.After(10 * time.Second):
		t.Fatal("the stand-in UCM did not start")
	}
	t.Cleanup(func() { p.Stop(); <-done })
	return ask
}

// pageWith: her settings page with this UCM and this word on parked; her panel is never asked here.
func pageWith(t *testing.T, ucm imageAsker, parked func() (bool, bool)) *settingsPage {
	return &settingsPage{ucm: ucm, parked: parked, log: func(string, map[string]any) {},
		call: func(context.Context, string, string, []byte) (int, []byte, error) {
			t.Error("her panel was asked of the car's software")
			return 500, nil, nil
		}}
}

func askPage(t *testing.T, p *settingsPage, body string) (uint32, map[string]any) {
	t.Helper()
	status, out := p.answer(context.Background(), "/api/software", []byte(body))
	var got map[string]any
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("no JSON: %s", out)
	}
	return status, got
}

var (
	parkedYes     = func() (bool, bool) { return true, true }
	parkedNo      = func() (bool, bool) { return false, true }
	parkedUnknown = func() (bool, bool) { return false, false }
)

// The state as UCM gives it, every field, the step as its word; and whether the car stands, as she knows it.
func TestSoftwareState(t *testing.T) {
	u := &ucmStandIn{status: &ucmpb.ImageStatus{Valid: 1, Runs: "ivx-1.4.0", Offered: "ivx-1.5.0", Step: ucmpb.ImageStep_ImageStep_IMG_OFFERED,
		CheckedAt: 1798360000, At: 1798360005}}
	p := pageWith(t, standInUCM(t, u, true), parkedYes)
	status, got := askPage(t, p, `{"do":"state"}`)
	want := map[string]any{"valid": true, "runs": "ivx-1.4.0", "offered": "ivx-1.5.0", "step": "offered", "reason": "",
		"checked_at": float64(1798360000), "at": float64(1798360005), "parked": true}
	if status != 200 || len(got) != len(want) {
		t.Fatalf("the state: %d %v", status, got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %v, want %v", k, got[k], v)
		}
	}
	for step, word := range map[ucmpb.ImageStep]string{ucmpb.ImageStep_ImageStep_IMG_UP_TO_DATE: "up_to_date",
		ucmpb.ImageStep_ImageStep_IMG_NO_SERVER: "no_server", ucmpb.ImageStep_ImageStep_IMG_INSTALLING: "installing"} {
		u.mu.Lock()
		u.status = &ucmpb.ImageStatus{Valid: 1, Step: step, Reason: "as UCM says it"}
		u.mu.Unlock()
		if _, got := askPage(t, p, `{"do":"state"}`); got["step"] != word || got["reason"] != "as UCM says it" {
			t.Errorf("%v: %v", step, got)
		}
	}
}

// Parked passed along: false as false; no word of hers, nothing said of it.
func TestSoftwareParkedPassedAlong(t *testing.T) {
	u := &ucmStandIn{status: &ucmpb.ImageStatus{Valid: 1, Step: ucmpb.ImageStep_ImageStep_IMG_OFFERED, Offered: "ivx-1.5.0"}}
	ucm := standInUCM(t, u, true)
	if _, got := askPage(t, pageWith(t, ucm, parkedNo), `{"do":"state"}`); got["parked"] != false {
		t.Errorf("not parked: %v", got)
	}
	if _, got := askPage(t, pageWith(t, ucm, parkedUnknown), `{"do":"state"}`); got["parked"] != nil {
		t.Errorf("no word on parked, and it was said: %v", got)
	}
}

// Check is UCM's Check, and its answer as it is.
func TestSoftwareCheck(t *testing.T) {
	u := &ucmStandIn{reply: &ucmpb.UcmReply{Accepted: 1}}
	p := pageWith(t, standInUCM(t, u, true), parkedYes)
	status, got := askPage(t, p, `{"do":"check"}`)
	if status != 200 || got["accepted"] != true || got["reason"] != "" {
		t.Fatalf("check: %d %v", status, got)
	}
	if a := u.all(); len(a) != 1 || a[0] != "check" {
		t.Errorf("UCM was asked %v, want one check", a)
	}
}

// Install is UCM's Install of the release the card names, and nothing else.
func TestSoftwareInstallAccepted(t *testing.T) {
	u := &ucmStandIn{reply: &ucmpb.UcmReply{Accepted: 1}}
	p := pageWith(t, standInUCM(t, u, true), parkedYes)
	if status, got := askPage(t, p, `{"do":"install","release":"ivx-1.5.0"}`); status != 200 || got["accepted"] != true {
		t.Fatalf("install: %d %v", status, got)
	}
	if a := u.all(); len(a) != 1 || a[0] != "install" || u.release != "ivx-1.5.0" {
		t.Errorf("UCM was asked %v of %q, want one install of ivx-1.5.0", a, u.release)
	}
}

// UCM refuses: its reason goes to the card as it is, and she reads nothing into it (not parked is UCM's judgement too).
func TestSoftwareInstallRefused(t *testing.T) {
	u := &ucmStandIn{reply: &ucmpb.UcmReply{Accepted: 0, Reason: "the car is not parked"}}
	p := pageWith(t, standInUCM(t, u, true), parkedYes)
	if status, got := askPage(t, p, `{"do":"install","release":"ivx-1.5.0"}`); status != 200 || got["accepted"] != false || got["reason"] != "the car is not parked" {
		t.Fatalf("a refusal: %d %v", status, got)
	}
	u.reply = &ucmpb.UcmReply{Reason: "not the release offered"}
	if _, got := askPage(t, p, `{"do":"install","release":"ivx-9.9.9"}`); got["accepted"] != false || got["reason"] != "not the release offered" {
		t.Fatalf("another release: %v", got)
	}
}

// UCM silent: the card is told so, in her panel's form, within the wait; and a question that is none is refused here.
func TestSoftwareUcmSilent(t *testing.T) {
	p := pageWith(t, standInUCM(t, &ucmStandIn{}, false), parkedYes)
	for _, body := range []string{`{"do":"state"}`, `{"do":"check"}`, `{"do":"install","release":"ivx-1.5.0"}`} {
		began := time.Now()
		status, got := askPage(t, p, body)
		if status != 503 || got["error"] != "the update service does not answer" || time.Since(began) > ucmWait+2*time.Second {
			t.Errorf("%s, nobody there: %d %v after %v", body, status, got, time.Since(began))
		}
	}
	if status, got := askPage(t, p, `{"do":"anything"}`); status != 400 || got["error"] == nil {
		t.Errorf("no such question: %d %v", status, got)
	}
}

// The path is the car's own: answered by her from UCM, never sent to her panel (pageWith fails the test if it is).
func TestSoftwareIsTheCarsOwnPath(t *testing.T) {
	u := &ucmStandIn{status: &ucmpb.ImageStatus{Valid: 1, Step: ucmpb.ImageStep_ImageStep_IMG_DONE, Runs: "ivx-1.5.0"}}
	p := pageWith(t, standInUCM(t, u, true), parkedYes)
	if status, got := askPage(t, p, `{"do":"state"}`); status != 200 || got["step"] != "done" || got["runs"] != "ivx-1.5.0" {
		t.Fatalf("the car's path: %d %v", status, got)
	}
}
