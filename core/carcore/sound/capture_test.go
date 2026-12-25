package sound

import (
	"fmt"
	"net"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// HER MICROPHONE BEHIND THE AUDIO SERVICE'S LEAVE (capture.go; ivx-hmi audio/Capture.h, IVX-AUD 9; ivx-controller's
// ruling on s-fd30baf8, 25 December 2026: "the request, the silence, the state with its why, behind the switch,
// against a stand-in of the service, with its tests; after the service starts anew she asks again"; "-audio-capture,
// OFF in every image … 'deaf and saying so' when the service does not answer is the right side").
//
// The service is a stand-in (sound_test.go's audiod, with the capture's packets as capture.go names them): no real
// ivx-audiod has them yet, and no real microphone is cut here.

// capture: the stand-in tells her of her newest route.
func (a *audiod) capture(state, reason string) {
	a.mu.Lock()
	c, route := a.conn, a.route
	a.mu.Unlock()
	a.captureOf(c, route, state, reason)
}

func (a *audiod) captureOf(c net.Conn, route int, state, reason string) {
	fmt.Fprintf(c, `{"event": "CaptureStateChanged", "revision": 7, "stream": "nina", "route": %d, "state": %q, "reason": %q}`, route, state, reason)
}

func (a *audiod) set(f func(a *audiod)) { a.mu.Lock(); f(a); a.mu.Unlock() }

// asked: how often she asked for her microphone.
func (a *audiod) asked() int { return strings.Count(a.seen(), "RequestCapture") }

func (h *her) n() int { h.mu.Lock(); defer h.mu.Unlock(); return len(h.frames) }

// short: the two waits of capture.go, short for a test.
func short(t *testing.T) {
	a, m := answerIn, onceMore
	answerIn, onceMore = 250*time.Millisecond, 300*time.Millisecond
	t.Cleanup(func() { answerIn, onceMore = a, m })
}

// behind: her sound with the switch on, at a stand-in of the service.
func behind(t *testing.T, change func(a *audiod)) (*audiod, *run) {
	short(t)
	a := serve(t, "None")
	if change != nil {
		change(a)
	}
	return a, start(t, func(c *Config) { c.Focus, c.Capture = a.l.Addr().String(), true })
}

func hearing(t *testing.T, r *run, what string) {
	t.Helper()
	until(t, what+": she hears", func() bool { mic, sound, _ := r.h.hears(); return mic && sound })
}

// deaf: nothing of the microphone reaches her for 300 ms, and her status's microphone is off.
func deaf(t *testing.T, r *run, what string) {
	t.Helper()
	n := r.h.n()
	time.Sleep(300 * time.Millisecond)
	if mic, _, _ := r.h.hears(); mic || r.h.n() != n {
		t.Fatalf("%s: her status's microphone on %v, %d frames reached her in 300 ms", what, mic, r.h.n()-n)
	}
}

func logged(t *testing.T, r *run, what, row string) {
	t.Helper()
	until(t, what+": her log has "+row+"; it has\n"+r.said(), func() bool { return strings.Contains(r.said(), "sound_capture "+row) })
}

// THE SWITCH IS OFF: exactly as before. Nobody is asked, and she hears.
func TestWithoutAudioCaptureNobodyIsAskedForHerMicrophone(t *testing.T) {
	a := serve(t, "None")
	r := start(t, func(c *Config) { c.Focus = a.l.Addr().String() })
	hearing(t, r, "the switch off")
	time.Sleep(300 * time.Millisecond)
	if a.asked() != 0 || strings.Contains(r.said(), "sound_capture") {
		t.Fatalf("with the switch off the service saw %q, her log\n%s", a.seen(), r.said())
	}
}

// THE REQUEST AND THE SILENCE. She asks for one route, as "nina", for Wake (anything else the stand-in refuses).
// The answer is a route that is being opened: until the service says Granted nothing of the microphone reaches her
// dialogue and her status says her microphone is off. Granted: she hears, and her log says so.
func TestNothingOfTheMicrophoneReachesHerBeforeTheGrant(t *testing.T) {
	a, r := behind(t, func(a *audiod) { a.capLate = true })
	until(t, "asked", func() bool { return a.asked() == 1 })
	answerIn = time.Minute // (this case is not about the second)
	deaf(t, r, "a route answered, not granted")
	logged(t, r, "asked", `{"hearing":false,"why":"Asked"}`)
	a.capture("Granted", "None")
	hearing(t, r, "granted")
	logged(t, r, "granted", `{"hearing":true,"why":""}`)
	if a.asked() != 1 {
		t.Errorf("she asked %d times", a.asked())
	}
}

// TAKEN FROM HER: by a call, by the car's mute, with the device. She is deaf within a frame, her log has the reason,
// and she does NOT ask again by herself (AUD-T16 to T18: "neither assistant regains capture without fresh
// activation"). A fresh turning to her asks again: Activated (a tap, her key), or the person switching her
// microphone off and on.
func TestTakenFromHerSheIsDeafAndWaitsForAFreshTurning(t *testing.T) {
	for _, reason := range []string{"TakenByCall", "TakenByMute", "DeviceGone"} {
		for _, fresh := range []string{"activated", "switched"} {
			t.Run(reason+"/"+fresh, func(t *testing.T) {
				a, r := behind(t, nil)
				hearing(t, r, "granted")
				a.capture("Ended", reason)
				time.Sleep(60 * time.Millisecond) // three frames: the one under way, and the service's packet
				deaf(t, r, "60 ms after "+reason)
				logged(t, r, reason, `{"hearing":false,"why":"`+reason+`"}`)
				time.Sleep(2 * onceMore)
				if a.asked() != 1 {
					t.Fatalf("after %s she asked again by herself: %s", reason, a.seen())
				}
				if fresh == "activated" {
					r.s.Activated()
				} else {
					r.set(false, true)
					logged(t, r, "switched off", `{"hearing":false,"why":"Off"}`)
					r.set(true, true)
				}
				until(t, "asked again after a fresh turning to her", func() bool { return a.asked() == 2 })
				hearing(t, r, "granted again")
			})
		}
	}
}

// WHAT ONLY FAILED IS ASKED ONCE MORE, by herself, after a moment: a route that did not open or broke (Failed), a
// service that is not ready yet (NotReady). Deaf meanwhile, with the reason.
func TestWhatOnlyFailedIsAskedOnceMore(t *testing.T) {
	a, r := behind(t, nil)
	hearing(t, r, "granted")
	a.capture("Ended", "Failed")
	logged(t, r, "failed", `{"hearing":false,"why":"Failed"}`)
	until(t, "asked once more after Failed", func() bool { return a.asked() == 2 })
	hearing(t, r, "granted again")

	a, r = behind(t, func(a *audiod) { a.capNo = "NotReady" })
	logged(t, r, "not ready", `{"hearing":false,"why":"NotReady"}`)
	deaf(t, r, "the service not ready")
	a.set(func(a *audiod) { a.capNo = "" })
	hearing(t, r, "asked once more, and granted")
}

// REFUSED for a reason that asking again does not mend (the car is muted, there is no device, a call is on, she is
// not allowed): deaf with that reason, no route to release, and no asking again until a fresh turning to her.
func TestRefusedSheIsDeafAndDoesNotAskOn(t *testing.T) {
	for _, reason := range []string{"Muted", "NoDevice", "InCall", "NotAllowed", "NotActivated"} {
		t.Run(reason, func(t *testing.T) {
			a, r := behind(t, func(a *audiod) { a.capNo = reason })
			logged(t, r, reason, `{"hearing":false,"why":"`+reason+`"}`)
			deaf(t, r, "refused: "+reason)
			time.Sleep(2 * onceMore)
			if a.asked() != 1 || strings.Contains(a.seen(), "ReleaseCapture") {
				t.Fatalf("refused (%s) she went on: %s", reason, a.seen())
			}
			a.set(func(a *audiod) { a.capNo = "" })
			r.s.Activated()
			hearing(t, r, "after a fresh turning to her")
		})
	}
}

// NO ANSWER IN A SECOND: SHE IS DEAF AND SAYS SO (her voice speaks unheard after a second without its turn; for a
// microphone the safe side is the other one). She does not ask over and over. A grant that comes later still counts.
func TestWithNoAnswerSheIsDeafAndSaysSo(t *testing.T) {
	a, r := behind(t, func(a *audiod) { a.capQuiet = true })
	logged(t, r, "no answer at all", `{"hearing":false,"why":"NoAnswer"}`)
	deaf(t, r, "no answer at all")
	time.Sleep(2 * onceMore)
	if a.asked() != 1 {
		t.Fatalf("not answered, she asked %d times", a.asked())
	}
	if n := strings.Count(r.said(), "NoAnswer"); n != 1 {
		t.Errorf("said %d times:\n%s", n, r.said())
	}

	a, r = behind(t, func(a *audiod) { a.capLate = true })
	logged(t, r, "a route and no grant", `{"hearing":false,"why":"NoAnswer"}`)
	deaf(t, r, "a route and no grant")
	a.capture("Granted", "None")
	hearing(t, r, "the grant came late")
}

// THE SERVICE GONE: SHE IS DEAF AT ONCE, AND WHEN IT IS BACK SHE ASKS AGAIN (AUD-T24 to T26's finding: a grant does
// not come back by itself with the service).
func TestTheServiceGoneSheIsDeafAndAsksAgainWhenItIsBack(t *testing.T) {
	a, r := behind(t, nil)
	hearing(t, r, "granted")
	a.mu.Lock()
	a.conn.Close()
	a.mu.Unlock()
	time.Sleep(60 * time.Millisecond)
	deaf(t, r, "60 ms after the service's end")
	logged(t, r, "the service gone", `{"hearing":false,"why":"ServiceAway"}`)
	until(t, "asked again when the service is back", func() bool { return a.asked() == 2 })
	hearing(t, r, "granted again")
}

// THE PERSON SWITCHES HER MICROPHONE OFF: her route is given back to the service. On again: she asks anew.
func TestSwitchedOffHerRouteIsGivenBack(t *testing.T) {
	a, r := behind(t, nil)
	hearing(t, r, "granted")
	r.set(false, true)
	until(t, "her route released; the service saw "+a.seen(), func() bool { return strings.Contains(a.seen(), "ReleaseCapture:1") })
	logged(t, r, "switched off", `{"hearing":false,"why":"Off"}`)
	deaf(t, r, "switched off")
	r.set(true, true)
	until(t, "asked anew", func() bool { return a.asked() == 2 })
	hearing(t, r, "granted again")
}

// THE SWITCH ON AND NO SERVICE NAMED (no -audio-port): there is nobody to grant it: deaf, and saying so.
func TestWithNoServiceNamedSheIsDeaf(t *testing.T) {
	short(t)
	r := start(t, func(c *Config) { c.Capture = true })
	logged(t, r, "no service named", `{"hearing":false,"why":"NoService"}`)
	deaf(t, r, "no service named")
}

// GRANTED, SHE IS STILL SILENT TO HERSELF: while she speaks, and a moment after, her microphone gives her silence as
// before (no echo canceller); her status's microphone stays on. What is so is told to who asks for it (Heard).
func TestGrantedHerMicrophoneIsStillSilentWhileSheSpeaks(t *testing.T) {
	short(t)
	a := serve(t, "None")
	var (
		mu   sync.Mutex
		told []string
	)
	r := start(t, func(c *Config) {
		c.Focus, c.Capture = a.l.Addr().String(), true
		c.Heard = func(hearing bool, why string) { mu.Lock(); told = append(told, fmt.Sprint(hearing, why)); mu.Unlock() }
	})
	hearing(t, r, "granted")
	_, _, say := r.h.hears()
	say([]byte("x"))
	time.Sleep(200 * time.Millisecond)
	if mic, sound, _ := r.h.hears(); !mic || sound {
		t.Errorf("while she speaks: her status's microphone on %v, the microphone's sound reaches her %v", mic, sound)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(told) == 0 || told[len(told)-1] != "true" {
		t.Errorf("told: %v", told)
	}
}

// AN AUDIO SERVICE WITHOUT THIS PIECE (every image today: ivx-hmi audiod/Port.cpp answers an operation it does not
// know with InvalidValue): that is a refusal like any other: deaf, with the word in her log, and no asking on. A
// word she has never heard of likewise, and an answer with neither a route nor a reason.
func TestARefusalSheDoesNotKnowIsDeaf(t *testing.T) {
	for _, reason := range []string{"InvalidValue", "SomethingNew"} {
		t.Run(reason, func(t *testing.T) {
			a, r := behind(t, func(a *audiod) { a.capNo = reason })
			logged(t, r, reason, `{"hearing":false,"why":"`+reason+`"}`)
			deaf(t, r, "refused: "+reason)
			time.Sleep(2 * onceMore)
			if a.asked() != 1 {
				t.Fatalf("refused (%s) she asked %d times", reason, a.asked())
			}
		})
	}
}

// AN EVENT OF A ROUTE THAT IS NOT HER NEWEST IS NOT HERS: the route before may end after she asked anew (the
// service's maker), and a grant of another route opens nothing.
func TestAnEventOfAnotherRouteChangesNothing(t *testing.T) {
	a, r := behind(t, func(a *audiod) { a.capLate = true })
	until(t, "asked", func() bool { return a.asked() == 1 })
	answerIn = time.Minute
	a.mu.Lock()
	c, route := a.conn, a.route
	a.mu.Unlock()
	a.captureOf(c, route+5, "Granted", "None")
	deaf(t, r, "a grant of another route")
	a.captureOf(c, route, "Granted", "None")
	hearing(t, r, "her route granted")
	a.captureOf(c, route-1, "Ended", "TakenByCall")
	a.captureOf(c, route+5, "Ended", "Failed")
	time.Sleep(100 * time.Millisecond)
	hearing(t, r, "after the end of routes that are not hers")
	if strings.Contains(r.said(), "TakenByCall") || a.asked() != 1 {
		t.Errorf("an event of another route was taken: asked %d, her log\n%s", a.asked(), r.said())
	}
}

func (a *audiod) turnedTo(stream string) {
	a.mu.Lock()
	c := a.conn
	a.mu.Unlock()
	fmt.Fprintf(c, `{"event": "AssistantActivated", "stream": %q}`, stream)
}

// THE SERVICE'S WORD THAT THE PERSON TURNED TO HER LIFTS WHAT HELD HER MICROPHONE (ivx-hmi c55c804: the System UI
// tells the service, the service tells her: {event: "AssistantActivated", stream: "nina"}). Taken by a call, by the
// mute or with the device, or refused NotActivated at her start (the service keeps it across her restarts): she is
// deaf and does not ask; told that she was turned to, she asks again and hears. CONTROLS: told of ANOTHER stream
// she does not ask; told while she hears, she does not ask a second time.
func TestToldThatThePersonTurnedToHerSheAsksAgain(t *testing.T) {
	for _, reason := range []string{"TakenByCall", "TakenByMute", "DeviceGone"} {
		t.Run(reason, func(t *testing.T) {
			a, r := behind(t, nil)
			hearing(t, r, "granted")
			a.capture("Ended", reason)
			logged(t, r, reason, `{"hearing":false,"why":"`+reason+`"}`)
			a.turnedTo("radio")
			time.Sleep(300 * time.Millisecond)
			if a.asked() != 1 {
				t.Fatalf("CONTROL: told that the radio was turned to, she asked again: %s", a.seen())
			}
			deaf(t, r, "after another stream's word")
			a.turnedTo("nina")
			until(t, "asked again after the service's word", func() bool { return a.asked() == 2 })
			hearing(t, r, "granted again")
			logged(t, r, "the turning to her", `{"held":"`+reason+`","turned_to":true}`)
			a.turnedTo("nina")
			time.Sleep(300 * time.Millisecond)
			if a.asked() != 2 {
				t.Fatalf("CONTROL: told again while she hears, she asked again: %s", a.seen())
			}
			hearing(t, r, "after a second word while she hears")
		})
	}
	t.Run("NotActivated at her start", func(t *testing.T) {
		a, r := behind(t, func(a *audiod) { a.capNo = "NotActivated" })
		logged(t, r, "refused at her start", `{"hearing":false,"why":"NotActivated"}`)
		deaf(t, r, "refused NotActivated")
		time.Sleep(2 * onceMore)
		if a.asked() != 1 {
			t.Fatalf("refused NotActivated she asked %d times by herself", a.asked())
		}
		a.set(func(a *audiod) { a.capNo = "" })
		a.turnedTo("nina")
		until(t, "asked again after the service's word", func() bool { return a.asked() == 2 })
		hearing(t, r, "granted after the turning to her")
	})
}

// SHE ASKS FOR HER MICROPHONE ONLY AFTER HER STREAM IS REGISTERED (before it the service refuses UnknownStream,
// ivx-hmi c55c804): the registration first, its answer, then the request.
func TestHerMicrophoneIsAskedForAfterHerStreamIsRegistered(t *testing.T) {
	a, r := behind(t, nil)
	hearing(t, r, "granted")
	seen := a.seen()
	if reg, cap := strings.Index(seen, "RegisterStream"), strings.Index(seen, "RequestCapture"); reg < 0 || cap < reg {
		t.Errorf("the service saw: %s; want RegisterStream before RequestCapture", seen)
	}
	refused, r2 := behind(t, func(a *audiod) { a.no = "InvalidValue" })
	time.Sleep(400 * time.Millisecond)
	if refused.asked() != 0 {
		t.Errorf("her stream's registration refused, and she asked for her microphone: %s", refused.seen())
	}
	deaf(t, r2, "her stream not registered")
}

// THE PERSON'S SWITCH AND A GRANT THAT CROSSES IT (found by a suite run under load, 25 December 2026: told
// [true, false Asked], and she stayed deaf with a route granted). Her switch is read in one goroutine and the
// service is heard in another: the service's loop asks as soon as she is to, and its grant can come before the
// switch has said 'Asked'. What is so, and what was told last, must then be the grant: 'Asked' is before it.
func TestTheSwitchAndAGrantThatCrossesIt(t *testing.T) {
	for i := range 20000 {
		var (
			mu   sync.Mutex
			told []string
		)
		e := &ears{log: func(string, map[string]any) {}, wake: func() {},
			told: func(hearing bool, why string) { mu.Lock(); told = append(told, fmt.Sprint(hearing, why)); mu.Unlock() }}
		granted := make(chan struct{})
		go func() { // the service's loop: she is to ask, it asks, the grant comes
			for !e.wanted() {
				runtime.Gosched()
			}
			e.is(true, "")
			close(granted)
		}()
		e.switched(true)
		<-granted
		mu.Lock()
		last := told[len(told)-1]
		mu.Unlock()
		if !e.hears() || last != "true" {
			t.Fatalf("round %d: granted, she hears %v and was told %v", i, e.hears(), told)
		}
	}
}
