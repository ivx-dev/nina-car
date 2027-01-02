package voicefrom

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	theia "github.com/perotheia/theia/go"
	"golang.org/x/sys/unix"

	hf "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/heard_from"
)

func TestOneDirectionOrNone(t *testing.T) {
	for what, c := range map[string]struct {
		in   []float64
		want float64
		ok   bool
	}{
		"nothing was heard":               {nil, 0, false},
		"one reading":                     {[]float64{320}, 0, false},
		"two that agree":                  {[]float64{320, 330}, 325, true},
		"two that do not":                 {[]float64{320, 40}, 0, false},
		"all agree":                       {[]float64{318, 320, 322, 320}, 320, true},
		"through 0":                       {[]float64{350, 0, 10}, 0, true},
		"one of three is elsewhere":       {[]float64{320, 320, 90}, 0, false},
		"one of four is elsewhere":        {[]float64{90, 320, 320, 320}, 320, true},
		"two of eight are elsewhere":      {[]float64{90, 320, 320, 320, 200, 320, 320, 320}, 320, true},
		"three of eight are elsewhere":    {[]float64{90, 320, 320, 320, 200, 320, 320, 90}, 0, false},
		"half a turn apart, half each":    {[]float64{10, 190, 10, 190}, 0, false},
		"a voice that goes round":         {[]float64{0, 30, 60, 90, 120, 150}, 0, false},
		"scattered over the whole circle": {[]float64{5, 77, 140, 211, 290, 333}, 0, false},
	} {
		got, ok := One(c.in)
		if ok != c.ok || ok && (math.Abs(math.Remainder(got-c.want, 360)) > 1e-6 || got < 0 || got >= 360) {
			t.Errorf("%s: %v %v, want %v %v", what, got, ok, c.want, c.ok)
		}
	}
}

func at(before, deg uint32) *hf.HeardReading { return &hf.HeardReading{BeforeMs: before, Degrees: deg} }

// The question has the utterance's own time on the clock both processes have; readings outside it and what is no angle do
// not count; nobody there, or no reading (no array, a gap): none. What is told for her log has no direction.
func TestAnUtteranceIsAskedForByItsTime(t *testing.T) {
	var begins, ends uint64
	var say *hf.HeardAnswer
	var told []string
	a := &Asker{Ask: func(_ context.Context, b, e uint64) (*hf.HeardAnswer, error) {
		begins, ends = b, e
		if say == nil {
			return nil, errors.New("no route to host")
		}
		return say, nil
	}, Changed: func(answers, standIn bool) { told = append(told, fmt.Sprint(answers, standIn)) }}
	for _, c := range []struct {
		what string
		say  *hf.HeardAnswer
		want float64
		ok   bool
	}{
		{"nobody answers", nil, 0, false},
		{"no array", &hf.HeardAnswer{}, 0, false},
		{"it agrees", &hf.HeardAnswer{Readings: []*hf.HeardReading{at(900, 318), at(500, 322)}}, 320, true},
		{"before it began", &hf.HeardAnswer{Readings: []*hf.HeardReading{at(5000, 320), at(4000, 320)}}, 0, false},
		{"no angle", &hf.HeardAnswer{Readings: []*hf.HeardReading{at(900, 360), at(500, 400)}}, 0, false},
		{"a stand-in", &hf.HeardAnswer{StandIn: true, Readings: []*hf.HeardReading{at(900, 40), at(500, 40)}}, 40, true},
		{"nobody any more", nil, 0, false},
	} {
		say = c.say
		end := time.Now().Add(-200 * time.Millisecond)
		got, ok := a.Direction(context.Background(), end.Add(-time.Second), end)
		if ok != c.ok || ok && math.Abs(got-c.want) > 1e-6 {
			t.Errorf("%s: %v %v, want %v %v", c.what, got, ok, c.want, c.ok)
		}
		var now unix.Timespec
		unix.ClockGettime(unix.CLOCK_MONOTONIC, &now)
		if ms := uint64(now.Nano() / 1e6); ends-begins < 999 || ends-begins > 1001 || ms-ends < 199 || ms-ends > 2000 {
			t.Errorf("%s: asked for %d to %d at %d", c.what, begins, ends, ms)
		}
	}
	if got := strings.Join(told, " | "); got != "false false | true false | true true | false false" {
		t.Errorf("told %q", got)
	}
}

// With a real node at the audio service's address: asked and answered on the wire. With nobody there, or one that does
// not answer, the question ends in its 100 ms.
func TestTheAudioServiceIsAskedOnTheWire(t *testing.T) {
	fd, err := unix.Socket(unix.AF_TIPC, unix.SOCK_RDM, 0)
	if err != nil {
		t.Skipf("no TIPC here (modprobe tipc): %v", err)
	}
	unix.Close(fd)
	base := 19100 + uint32(os.Getpid()%400)*20
	a := &Asker{Ask: askAt(theia.NewRef("seat_port", theia.Addr{Type: seatPortType, Instance: base}))}
	ask := func() (float64, bool, time.Duration) {
		began := time.Now()
		deg, ok := a.Direction(context.Background(), began.Add(-8*time.Second), began)
		return deg, ok, time.Since(began)
	}
	if deg, ok, took := ask(); ok || took > 5*wait {
		t.Fatalf("nobody at its address: %v %v after %v", deg, ok, took)
	}
	p := theia.NewProcess("audio_standin")
	n := p.Node("seat_port", theia.Addr{Type: seatPortType, Instance: base})
	theia.OnCall(n, func(q *hf.HeardFrom) (*hf.HeardAnswer, error) {
		if q.GetEnds()-q.GetBegins() != 8000 {
			return nil, fmt.Errorf("asked for %d to %d", q.GetBegins(), q.GetEnds())
		}
		out := &hf.HeardAnswer{}
		for i := range uint32(32) { // as many as the message takes
			out.Readings = append(out.Readings, at(8000-250*i, 319+i%3))
		}
		return out, nil
	})
	up, done := make(chan bool), make(chan int, 1)
	n.OnInit(func() error { close(up); return nil })
	go func() { done <- p.Run() }()
	select {
	case <-up:
	case <-time.After(10 * time.Second):
		t.Fatal("the stand-in did not start")
	}
	defer func() { p.Stop(); <-done }()
	for until := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		deg, ok, _ := ask()
		if ok && math.Abs(deg-320) < 1 {
			return
		}
		if time.Now().After(until) {
			t.Fatalf("asked on the wire: %v %v", deg, ok)
		}
	}
}
