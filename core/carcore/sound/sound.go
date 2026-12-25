// Package sound is her microphone and her voice in the car. Both are PipeWire's own programs (pw-record, pw-play) as
// children of her process: so they are in her unit, by which ivx-audiod knows whose sound it is. A playing stream is
// muted there until its owner has the turn, so her voice asks for it first (focus.go); the music goes down meanwhile.
//
// The car has no echo canceller yet. While she speaks, and a moment after, the microphone gives her silence, or she
// would hear herself and answer. So she cannot be interrupted by voice (Config.Duplex lifts it, for headphones).
package sound

import (
	"context"
	"io"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"
)

const (
	micRate   = 16000
	voiceRate = 24000
	frame     = micRate / 50 * 2 // 20 ms, s16
	// lead: silence before her first word. Her stream is born muted, also when the turn is hers already, and it takes a
	// moment until it is not.
	lead = 250 * time.Millisecond
	// patience: how long she waits for her turn before she speaks unheard
	patience = time.Second
	// idle: this long without a piece of her voice, and the reply is over (the pieces come at most 250 ms early)
	idle = 700 * time.Millisecond
	// tail: the microphone stays silent this long after her voice (the room, and the sound card's buffers)
	tail = 400 * time.Millisecond
)

// Her: what of her dialogue this needs (dialogue.Dialogue: the device's own microphone and speaker, through its
// application). The switches are the person's, in her preferences.
type Her interface {
	HomeMic(on bool)
	HomeFrame(pcm []byte)
	HomeVoice(sink func([]byte))
}

type Config struct {
	Her      Her
	Switches func() (mic, voice bool)
	Record   []string // writes s16le mono 16 kHz to its stdout
	Play     []string // plays s16le mono 24 kHz from its stdin
	Focus    string   // ivx-audiod's socket; empty: no turn is asked for
	Duplex   bool
	// Capture: her microphone reaches her only while the audio service has granted her a route (capture.go). Heard:
	// what is so, at each change: whether she hears, and why not (nil: her log's row only).
	Capture bool
	Heard   func(hearing bool, why string)
	Level   func() float64 // dB over her voice as recorded (Carries); nil: as recorded
	Log     func(kind string, data map[string]any)
}

// PipeWire's programs, as the image has them.
func PipeWire() (record, play []string) {
	return []string{"pw-record", "--raw", "--rate=16000", "--channels=1", "--format=s16", "--latency=20ms", "--media-role=Communication", "-"},
		[]string{"pw-play", "--raw", "--rate=24000", "--channels=1", "--format=s16", "--latency=40ms", "--media-role=Assistant", "-"}
}

type Sound struct {
	c     Config
	turn  *turn
	ears  *ears
	voice *voice
	// spoke: until when the microphone is silent for her own voice (Unix nanoseconds)
	quiet atomic.Int64
}

func New(c Config) *Sound {
	s := &Sound{c: c}
	if c.Focus != "" {
		s.turn = &turn{path: c.Focus, log: c.Log, wake: make(chan struct{}, 1)}
	}
	if c.Capture {
		s.ears = &ears{log: c.Log, told: c.Heard, none: s.turn == nil, wake: func() {}}
		if t := s.turn; t != nil {
			t.ears = s.ears
			s.ears.wake = func() {
				select {
				case t.wake <- struct{}{}:
				default:
				}
			}
		}
	}
	return s
}

// Activated: the person has turned to her (a tap on her, her key), as a trusted input says it. A microphone that was
// taken from her (a call, the car's mute, the device) is asked for again. Without Capture: nothing.
func (s *Sound) Activated() {
	if s.ears != nil {
		s.ears.activated()
	}
}

// micOn: the person's switch for her microphone; her leave to hear follows it.
func (s *Sound) micOn() bool {
	on, _ := s.c.Switches()
	if s.ears != nil {
		s.ears.switched(on)
	}
	return on
}

// Run until ctx ends. Neither a missing program nor a missing sound card ends it: it tries again, and says so once.
func (s *Sound) Run(ctx context.Context) {
	var all sync.WaitGroup
	defer all.Wait()
	s.voice = &voice{s: s, ctx: ctx}
	if s.turn != nil {
		all.Go(func() { s.turn.run(ctx) })
	}
	all.Go(func() { s.mic(ctx) })
	voiced := false
	for t := time.NewTicker(200 * time.Millisecond); ; {
		if _, v := s.c.Switches(); v != voiced {
			if voiced = v; v {
				s.c.Her.HomeVoice(s.voice.take)
			} else {
				s.c.Her.HomeVoice(nil)
				s.voice.take(nil)
			}
		}
		select {
		case <-ctx.Done():
			t.Stop()
			s.voice.take(nil)
			return
		case <-t.C:
		}
	}
}

// mic: her microphone runs only while the person has it switched on: off, nothing is recorded.
func (s *Sound) mic(ctx context.Context) {
	defer s.c.Her.HomeMic(false)
	said := ""
	for ctx.Err() == nil {
		if !s.micOn() {
			wait(ctx, 200*time.Millisecond)
			continue
		}
		err := s.record(ctx)
		s.c.Her.HomeMic(false)
		if ctx.Err() != nil || err == nil {
			continue
		}
		if err.Error() != said {
			said = err.Error()
			s.c.Log("sound_mic", map[string]any{"error": said})
		}
		wait(ctx, 2*time.Second)
	}
}

func (s *Sound) record(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(ctx, s.c.Record[0], s.c.Record[1:]...)
	cmd.WaitDelay = time.Second
	out, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		cancel()
		return err
	}
	defer cmd.Wait()
	defer cancel()
	silence, buf := make([]byte, frame), make([]byte, frame)
	shown := false  // her status says her microphone is on
	var under muted // what the microphone had while it was kept silent for her
	for first := true; ; first = false {
		if _, err := io.ReadFull(out, buf); err != nil {
			return err
		}
		if !s.micOn() {
			return nil
		}
		if first {
			s.c.Log("sound_mic", map[string]any{"on": true})
		}
		// without her leave to hear nothing of it reaches her, and her status says her microphone is off
		hearing := s.ears == nil || s.ears.hears()
		if hearing != shown {
			shown = hearing
			s.c.Her.HomeMic(hearing)
		}
		if !hearing {
			continue
		}
		if !s.c.Duplex && time.Now().UnixNano() < s.quiet.Load() {
			under.took(buf)
			s.c.Her.HomeFrame(silence)
		} else {
			if row, ok := under.opened(); ok {
				s.c.Log("sound_mute", row) // what the silence held, in numbers (mute.go)
			}
			s.c.Her.HomeFrame(buf)
		}
	}
}

// voice plays her replies, one player for each: it ends with the reply, so that nothing of hers is on the graph while
// she is silent.
type voice struct {
	s    *Sound
	ctx  context.Context
	mu   sync.Mutex
	play *player
	loud loudness
}

type player struct {
	cancel context.CancelFunc
	pieces chan []byte
	over   *time.Timer
}

// take: a piece of her voice as it is to be heard, or nil: what is held of it is dropped (she was cut).
func (v *voice) take(pcm []byte) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if pcm == nil {
		if v.play != nil {
			v.play.over.Stop()
			v.play.cancel()
			v.end()
		}
		return
	}
	if v.ctx.Err() != nil {
		return
	}
	if v.play == nil {
		p := &player{pieces: make(chan []byte, 256)}
		ctx, cancel := context.WithCancel(v.ctx)
		p.cancel = cancel
		p.over = time.AfterFunc(idle, func() {
			v.mu.Lock()
			defer v.mu.Unlock()
			if v.play == p {
				v.end() // the player plays what it has, and ends by itself
			}
		})
		v.play = p
		if v.s.turn != nil {
			v.s.turn.want(true)
		}
		p.pieces <- make([]byte, int(lead/time.Millisecond)*voiceRate/1000*2)
		go v.s.run(ctx, cancel, p.pieces)
	}
	v.play.over.Reset(idle)
	v.s.quiet.Store(time.Now().Add(idle + tail).UnixNano())
	level := 0.0
	if v.s.c.Level != nil {
		level = v.s.c.Level()
	}
	select {
	case v.play.pieces <- v.loud.apply(pcm, level):
	default: // the player does not take it: her voice is lost, her dialogue is not held up
	}
}

func (v *voice) end() {
	close(v.play.pieces)
	v.play = nil
	if v.s.turn != nil {
		v.s.turn.want(false)
	}
}

func (s *Sound) run(ctx context.Context, cancel func(), pieces <-chan []byte) {
	defer cancel()
	cmd := exec.CommandContext(ctx, s.c.Play[0], s.c.Play[1:]...)
	cmd.WaitDelay = time.Second
	in, err := cmd.StdinPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		s.c.Log("sound_voice", map[string]any{"error": err.Error()})
		for range pieces { // until this reply is over
		}
		return
	}
	if s.turn != nil && err == nil && !s.turn.await(ctx, patience) && ctx.Err() == nil {
		s.c.Log("sound_turn", map[string]any{"late": patience.String()})
	}
	for p := range pieces {
		if _, werr := in.Write(p); werr != nil && err == nil && ctx.Err() == nil {
			err = werr
		}
	}
	in.Close()
	if werr := cmd.Wait(); err == nil && ctx.Err() == nil {
		err = werr
	}
	if err != nil {
		s.c.Log("sound_voice", map[string]any{"error": err.Error()})
	}
}

func wait(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}
