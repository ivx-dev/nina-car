package sound

import (
	"sync"
	"time"
)

// ears: her leave to hear the cabin, asked of ivx-audiod (ivx-hmi audio/Capture.h, IVX-AUD 9: who may hear the
// cabin's microphone, and what for). Behind Config.Capture (the car core's -audio-capture, off in every image): off,
// her microphone is as it was, PipeWire's recorder fed to her dialogue and nobody asked.
//
// On, nothing of the microphone reaches her dialogue unless the service has GRANTED her a route, and her status says
// her microphone is off for as long: what is so, not what was asked for. The request is one more on the connection
// her voice's turn has (focus.go); its names are hers to propose until the service has them (s-fd30baf8, 25 December
// 2026):
//
//	ask     {id, op: "RequestCapture", stream: "nina", purpose: "Wake"}
//	answer  {id, reason: "None", route: N, state: "Opening"}: the route is being opened, it is not open; or
//	        {id, reason: <Refusal>}
//	event   {event: "CaptureStateChanged", revision, stream, route: N, state: "Granted"}
//	event   {event: "CaptureStateChanged", revision, stream, route: N, state: "Ended", reason: <Refusal>}
//	release {id, op: "ReleaseCapture", route: N}
//
// (ivx-plugin, the service's maker, took the names and added: the answer's state is "Opening", never "Granted"; an
// event of a route that is not her newest is ignored, the one before may end after she asked anew; every refusal she
// does not know is deaf, with the word in her log: an ivx-audiod without this piece answers InvalidValue. Who says
// that the person turned to her is the System UI, by an operation of its own, not she; the service then tells her
// on this connection:
//
//	event   {event: "AssistantActivated", stream: "nina"}
//
// and she asks again (activated). The service keeps what took her microphone across her restarts and its own: started
// anew after a call or a mute she is refused NotActivated until that event. A request before her stream is
// registered is refused UnknownStream: she asks only after the registration's answer. ivx-hmi c55c804, audiod/README.md
// "Who may hear the microphone".)
//
// One purpose, Wake: her standing stream hears whether her name is said, and the words after her name are heard on
// the same open route (ivx-controller's ruling: a second route is not built).
//
// THE SAFE SIDE IS DEAF. Her voice, when its turn does not come in a second, speaks all the same (her words are on
// her panel); her microphone, when its grant does not come in a second, stays shut, and says so. The service away:
// deaf at once, and when it is back she asks again: a grant does not come back by itself. Taken from her by a call,
// by the person's mute or with the device (and refused for a reason of that kind): she does NOT ask again by
// herself: only a fresh turning to her does (the service's AssistantActivated; the person switches her microphone
// on; Activated). What only failed
// (the route did not open in time, the service is not ready) is asked once more after a moment.
//
// Every change of what is so is a row in her log (sound_capture {hearing, why}) and is told (Config.Heard). The why
// is the service's own word for it (a Refusal's name), or one of hers:
//
//	Off          the person has her microphone switched off
//	NoService    no audio service is named (no -audio-port)
//	ServiceAway  the audio service does not answer the door, or has closed it
//	Asked        asked just now: the second for an answer is not over
//	NoAnswer     asked, and neither an answer nor a grant within a second
//	NoRoute      answered with neither a route nor a reason
type ears struct {
	log  func(kind string, data map[string]any)
	told func(hearing bool, why string)
	wake func() // the connection's loop looks again
	none bool   // no service is named
	away bool   // the connection to the service failed or ended, and none stands since (under mu)

	mu      sync.Mutex
	want    bool   // the person's switch
	held    string // what took it, or refused it: she waits for a fresh turning to her
	hearing bool
	why     string
	said    bool // a state was told before
}

var (
	answerIn = time.Second     // an answer and a grant are due in this time
	onceMore = 2 * time.Second // what only failed is asked again after this
)

// switched: the person's switch for her microphone, as it is now. Turned on, it is a fresh turning to her.
func (e *ears) switched(on bool) {
	e.mu.Lock()
	if e.want == on && e.said {
		e.mu.Unlock()
		return
	}
	e.want = on
	if on {
		e.held = ""
	}
	// why she does not hear before an answer: she asks (at her start too, in the moment before the connection
	// stands: nothing has failed yet), or there is nobody to ask. Said before mu is given back: the service's loop
	// asks as soon as she is to, and its grant is after this.
	switch {
	case !on:
		e.set(false, "Off")
	case e.none:
		e.set(false, "NoService")
	case e.away:
		e.set(false, "ServiceAway")
	default:
		e.set(false, "Asked")
	}
	e.mu.Unlock()
	e.wake()
}

// connected: the service has taken her registration (she asks now, if she is to), or the connection is over: deaf at
// once, and when it is back she asks again.
func (e *ears) connected(on bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.away = !on
	if !on {
		e.set(false, "ServiceAway")
	}
}

// activated: the person has turned to her (a tap, her key): what took her microphone holds no longer.
func (e *ears) activated() {
	e.mu.Lock()
	had := e.held
	e.held = ""
	e.mu.Unlock()
	if had != "" {
		e.log("sound_capture", map[string]any{"turned_to": true, "held": had})
		e.wake()
	}
}

// wanted: she is to ask.
func (e *ears) wanted() bool { e.mu.Lock(); defer e.mu.Unlock(); return e.want && e.held == "" }

func (e *ears) hears() bool { e.mu.Lock(); defer e.mu.Unlock(); return e.hearing }

// lost: not granted, or granted no longer, for this reason: whether it is asked once more by itself.
func (e *ears) lost(reason string) (again bool) {
	switch reason {
	case "NotReady", "Failed":
		e.is(false, reason)
		return true
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.held = reason
	e.set(false, reason)
	return false
}

// is: what is so now.
func (e *ears) is(hearing bool, why string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.set(hearing, why)
}

// set: what is so now, under mu. Switched off, it is off whatever was granted; taken from her, the why is what took
// it. A change is logged and told before mu is given back: her switch is read in one goroutine and the service is
// heard in another, and what was told last must be what is so (neither the log nor Heard comes back here).
func (e *ears) set(hearing bool, why string) {
	switch {
	case !e.want:
		hearing, why = false, "Off"
	case hearing:
		why = ""
	case e.held != "":
		why = e.held
	}
	if e.said && e.hearing == hearing && e.why == why {
		return
	}
	e.said, e.hearing, e.why = true, hearing, why
	e.log("sound_capture", map[string]any{"hearing": hearing, "why": why})
	if e.told != nil {
		e.told(hearing, why)
	}
}
