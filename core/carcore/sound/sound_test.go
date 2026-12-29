package sound

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

type her struct {
	mu     sync.Mutex
	mic    bool
	frames [][]byte
	sink   func([]byte)
	over   func()
	missed int // HomeMissedStart, counted
}

func (h *her) HomeMissedStart() { h.mu.Lock(); h.missed++; h.mu.Unlock() }

func (h *her) HomeVoiceOver(f func()) { h.mu.Lock(); h.over = f; h.mu.Unlock() }

func (h *her) HomeMic(on bool)          { h.mu.Lock(); h.mic = on; h.mu.Unlock() }
func (h *her) HomeVoice(f func([]byte)) { h.mu.Lock(); h.sink = f; h.mu.Unlock() }
func (h *her) HomeFrame(b []byte) {
	h.mu.Lock()
	h.frames = append(h.frames, slices.Clone(b))
	h.mu.Unlock()
}
func (h *her) hears() (mic bool, sound bool, voice func([]byte)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if n := len(h.frames); n > 0 {
		sound = !bytes.Equal(h.frames[n-1], make([]byte, frame))
	}
	return h.mic, sound, h.sink
}

func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatal("not in 5 s: " + what)
}

// audiod speaks ivx-audiod's port as its README says it, for one client.
type audiod struct {
	mu      sync.Mutex
	got     []string
	l       *net.UnixListener
	no      string // RegisterStream's answer
	conn    net.Conn
	slow    time.Duration // before the turn is given
	granted time.Time
	// her microphone's leave (capture_test.go)
	capNo    string // RequestCapture's refusal; "": a route
	capQuiet bool   // RequestCapture is not answered at all
	capLate  bool   // answered with a route, and no grant follows by itself
	route    int    // the newest route given
	// what plays, for EndMedia (endmedia_test.go); conns: how many connections she made
	playing, conns, lease int
	endNo                 string // EndMedia's refusal; "": answered
}

func (a *audiod) seen() string { a.mu.Lock(); defer a.mu.Unlock(); return strings.Join(a.got, " ") }

func serve(t *testing.T, no string) *audiod {
	path := filepath.Join(t.TempDir(), "a.sock")
	l, err := net.ListenUnix("unixpacket", &net.UnixAddr{Name: path, Net: "unixpacket"})
	if err != nil {
		t.Fatal(err)
	}
	a := &audiod{l: l, no: no}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			// as ivx-audiod's port: one connection of a caller; a second throws out the first, and its leases with it
			// (Port::accept "replaced", clientGone)
			a.mu.Lock()
			if a.conn != nil {
				a.conn.Close()
			}
			a.conn = c
			a.conns++
			a.mu.Unlock()
			go a.talk(c)
		}
	}()
	return a
}

func (a *audiod) talk(c net.Conn) {
	fmt.Fprint(c, `{"event": "Hello", "version": 1, "epoch": "4151182346071785", "client": "nina"}`)
	for buf := make([]byte, 4096); ; {
		n, err := c.Read(buf)
		if err != nil || n == 0 {
			break
		}
		var p packet
		json.Unmarshal(buf[:n], &p)
		a.mu.Lock()
		a.got = append(a.got, strings.TrimRight(fmt.Sprintf("%s:%s%d", p.Op, p.Mode, p.Lease+p.Route), "0"))
		quiet, no, late := a.capQuiet, a.capNo, a.capLate
		a.mu.Unlock()
		answer := map[string]any{"id": p.ID, "reason": "None"}
		if p.Op == "RequestCapture" {
			if quiet {
				continue
			}
			if p.Stream != "nina" || p.Purpose != "Wake" {
				no = "InvalidValue"
			}
			if no != "" {
				answer["reason"] = no
			} else {
				a.mu.Lock()
				a.route++
				answer["route"], answer["state"] = a.route, "Opening"
				a.mu.Unlock()
			}
		}
		if p.Op == "RegisterStream" {
			answer["reason"] = a.no
		}
		if p.Op == "EndMedia" {
			a.mu.Lock()
			if a.endNo != "" {
				answer["reason"] = a.endNo
			} else {
				answer["ended"], a.playing = a.playing, 0
			}
			a.mu.Unlock()
		}
		a.mu.Lock()
		if p.Op == "RequestFocus" {
			if p.Stream != "nina" || p.For != 15000 {
				answer["reason"] = "InvalidValue"
			}
			a.lease++
			answer["lease"], answer["state"] = a.lease, "Pending"
		}
		lease := a.lease
		a.mu.Unlock()
		b, _ := json.Marshal(answer)
		c.Write(b)
		if p.Op == "RequestCapture" && no == "" && !late {
			a.capture("Granted", "None")
		}
		if p.Op == "ReleaseCapture" {
			fmt.Fprintf(c, `{"event": "CaptureStateChanged", "route": %d, "state": "Ended", "reason": "Released"}`, p.Route)
		}
		if p.Op == "RequestFocus" {
			if a.slow > 0 {
				time.Sleep(a.slow)
			}
			a.mu.Lock()
			a.granted = time.Now()
			a.mu.Unlock()
			fmt.Fprintf(c, `{"event": "FocusStateChanged", "revision": 41, "lease": %d, "stream": "nina", "state": "Active", "notice": "Granted", "reason": "None", "resume": false}`, lease)
		}
	}
}

type run struct {
	s     *Sound
	h     *her
	voice bool
	mic   bool
	mu    sync.Mutex
	logs  []string
	out   string
}

func (r *run) said() string { r.mu.Lock(); defer r.mu.Unlock(); return strings.Join(r.logs, "\n") }
func (r *run) set(mic, voice bool) {
	r.mu.Lock()
	r.mic, r.voice = mic, voice
	r.mu.Unlock()
}

func start(t *testing.T, change func(*Config)) *run {
	r := &run{h: &her{}, mic: true, voice: true, out: filepath.Join(t.TempDir(), "played")}
	c := Config{Her: r.h, Switches: func() (bool, bool) { r.mu.Lock(); defer r.mu.Unlock(); return r.mic, r.voice },
		Record: []string{"sh", "-c", `while :; do printf 'ab%.0s' $(seq 320); sleep 0.02; done`},
		Play:   []string{"sh", "-c", "cat >> " + r.out + "; echo end >> " + r.out},
		Log: func(kind string, d map[string]any) {
			b, _ := json.Marshal(d)
			r.mu.Lock()
			r.logs = append(r.logs, kind+" "+string(b))
			r.mu.Unlock()
		}}
	if change != nil {
		change(&c)
	}
	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan struct{})
	r.s = New(c)
	go func() { r.s.Run(ctx); close(ended) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-ended:
		case <-time.After(3 * time.Second):
			t.Error("it does not end")
		}
	})
	return r
}

func (r *run) played() string {
	b, _ := os.ReadFile(r.out)
	return strings.ReplaceAll(string(b), "\x00", "")
}

func TestAReplyIsHeardInHerTurnAndTheMicrophoneIsSilent(t *testing.T) {
	a := serve(t, "None")
	r := start(t, func(c *Config) { c.Focus = a.l.Addr().String() })
	until(t, "she hears", func() bool { mic, sound, v := r.h.hears(); return mic && sound && v != nil })
	until(t, "registered", func() bool { return a.seen() == "RegisterStream:" })
	_, _, say := r.h.hears()
	say([]byte("one"))
	say([]byte("two"))
	until(t, "her turn asked for", func() bool { return strings.HasSuffix(a.seen(), "RequestFocus:GAIN_TRANSIENT_MAY_DUCK") })
	until(t, "the microphone silent", func() bool { _, sound, _ := r.h.hears(); return !sound })
	until(t, "all of it played, the player gone", func() bool { return r.played() == "onetwoend\n" })
	until(t, "her turn given back", func() bool { return strings.HasSuffix(a.seen(), "ReleaseFocus:1") })
	until(t, "she hears again", func() bool { _, sound, _ := r.h.hears(); return sound })
	raw, _ := os.ReadFile(r.out)
	if i := bytes.Index(raw, []byte("one")); i != 12000 { // 250 ms of 24 kHz s16
		t.Error("the lead is", i, "bytes")
	}
	say([]byte("again"))
	until(t, "a second reply", func() bool {
		return r.played() == "onetwoend\nagainend\n" && strings.HasSuffix(a.seen(), "ReleaseFocus:2")
	})
}

func TestHerFirstWordWaitsForTheTurn(t *testing.T) {
	a := serve(t, "None")
	a.slow = 500 * time.Millisecond
	r := start(t, func(c *Config) { c.Focus = a.l.Addr().String() })
	until(t, "ready", func() bool { _, _, v := r.h.hears(); return v != nil && a.seen() == "RegisterStream:" })
	_, _, say := r.h.hears()
	for turn := range 2 { // the second reply waits anew: the turn was given back
		say([]byte("word"))
		until(t, "played", func() bool { return strings.Count(r.played(), "word") == turn+1 })
		a.mu.Lock()
		if a.granted.IsZero() {
			t.Error("before the turn, reply", turn)
		}
		a.granted = time.Time{}
		a.mu.Unlock()
		until(t, "over", func() bool { return strings.Count(a.seen(), "ReleaseFocus") == turn+1 })
	}
	if strings.Contains(r.said(), "late") {
		t.Error(r.said())
	}
	a.slow = 3 * time.Second // she is not held up for good
	say([]byte("word"))
	until(t, "played", func() bool { return strings.Count(r.played(), "word") == 3 && strings.Contains(r.said(), "late") })
}

func TestCutSheIsSilentAtOnce(t *testing.T) {
	a := serve(t, "None")
	r := start(t, func(c *Config) { c.Focus = a.l.Addr().String() })
	until(t, "ready", func() bool { _, _, v := r.h.hears(); return v != nil && a.seen() == "RegisterStream:" })
	_, _, say := r.h.hears()
	say([]byte("a long story"))
	until(t, "it plays", func() bool { return r.played() != "" && strings.Contains(a.seen(), "RequestFocus") })
	began := time.Now()
	say(nil)
	until(t, "the turn back", func() bool { return strings.HasSuffix(a.seen(), "ReleaseFocus:1") })
	if d := time.Since(began); d > 300*time.Millisecond {
		t.Error("after", d)
	}
	time.Sleep(100 * time.Millisecond)
	if strings.Contains(r.played(), "end") {
		t.Error("the player was let finish")
	}
	say(nil) // nothing plays: nothing happens
}

func TestTheSwitchesArePeoples(t *testing.T) {
	r := start(t, nil)
	until(t, "on", func() bool { mic, _, v := r.h.hears(); return mic && v != nil })
	r.set(false, false)
	until(t, "off", func() bool { mic, _, v := r.h.hears(); return !mic && v == nil })
	r.h.mu.Lock()
	n := len(r.h.frames)
	r.h.mu.Unlock()
	time.Sleep(300 * time.Millisecond)
	r.h.mu.Lock()
	if len(r.h.frames) != n {
		t.Error("it records on")
	}
	r.h.mu.Unlock()
	r.set(true, true)
	until(t, "on again", func() bool { mic, _, v := r.h.hears(); return mic && v != nil })
}

func TestWithHeadphonesSheHearsWhileSheSpeaks(t *testing.T) {
	r := start(t, func(c *Config) { c.Duplex = true })
	until(t, "on", func() bool { _, sound, v := r.h.hears(); return sound && v != nil })
	_, _, say := r.h.hears()
	say([]byte("x"))
	time.Sleep(200 * time.Millisecond)
	if _, sound, _ := r.h.hears(); !sound {
		t.Error("deaf")
	}
}

func TestWhatIsMissingIsSaidOnce(t *testing.T) {
	a := serve(t, "UnknownStream")
	r := start(t, func(c *Config) {
		c.Focus = a.l.Addr().String()
		c.Record, c.Play = []string{"/no/such/recorder"}, []string{"/no/such/player"}
	})
	until(t, "said", func() bool {
		return strings.Contains(r.said(), "recorder") && strings.Contains(r.said(), "does not take her voice: UnknownStream")
	})
	_, _, say := r.h.hears()
	for range 600 { // more than is held: she is not held up
		say([]byte("x"))
	}
	until(t, "said", func() bool { return strings.Contains(r.said(), "/no/such/player") })
	time.Sleep(2500 * time.Millisecond) // both were tried again
	if n := strings.Count(r.said(), "recorder"); n != 1 || strings.Count(r.said(), "UnknownStream") != 1 {
		t.Error(r.said())
	}
	if strings.Count(a.seen(), "RegisterStream") < 2 {
		t.Error("not tried again")
	}
}

func TestTheServiceComesBackWhileSheSpeaks(t *testing.T) {
	a := serve(t, "None")
	r := start(t, func(c *Config) { c.Focus = a.l.Addr().String() })
	until(t, "ready", func() bool { _, _, v := r.h.hears(); return v != nil && a.seen() == "RegisterStream:" })
	_, _, say := r.h.hears()
	go func() {
		for range 40 {
			say([]byte("x"))
			time.Sleep(100 * time.Millisecond)
		}
	}()
	until(t, "asked", func() bool { return strings.Contains(a.seen(), "RequestFocus") })
	a.mu.Lock()
	a.conn.Close()
	a.mu.Unlock()
	until(t, "asked again", func() bool { return strings.Count(a.seen(), "RequestFocus") == 2 })
}
