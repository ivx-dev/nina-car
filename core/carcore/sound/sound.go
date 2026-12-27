// Package sound is her microphone and her voice in the car. Both are PipeWire's own programs (pw-record, pw-play) as
// children of her process: so they are in her unit, by which ivx-audiod knows whose sound it is. A playing stream is
// muted there until its owner has the turn, so her voice asks for it first (focus.go); the music goes down meanwhile.
//
// The car has no echo canceller of its own. While she speaks, and a moment after, the microphone gives her silence, or
// she would hear herself and answer. So she cannot be interrupted by voice (Config.Duplex lifts it, for headphones).
// With the ReSpeaker array's two channels (Config.Channels, Speech, Ref: its processed speech and what it plays) the
// reference says when her sound is at the speaker: shut only then, open the moment it is gone, and the person's voice
// over hers passes (reference.go). The times below are for a microphone with no reference.
//
// How long after: her dialogue says when the last piece of a reply has come (Her.HomeVoiceOver), and the player's
// stream says when the last sound of it has played; her microphone opens a tail after that (Config.Tail). Until her
// dialogue has said so, a reply may go on: a pause inside her answer keeps her microphone shut as long as a piece may
// still follow (idle), then the tail. Measured in an image without the word (ivx, 25 December 2026): her microphone
// opened 1.1 to 1.5 s after her last sound, and a person who answered sooner lost the beginning of the sentence.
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
	// idle: this long without a piece of her voice, and a reply whose end her dialogue has not told is over (the
	// pieces come at most 250 ms early)
	idle = 700 * time.Millisecond
	// tail: the microphone stays silent this long after her voice (the room, and the sound card's buffers), where
	// Config.Tail says nothing else. Not measured with a real speaker in a cabin yet.
	tail = 400 * time.Millisecond
	// still: a piece of her voice with no sample over this (of 32767) is silence: the pause before her first word, the
	// half second that ends each reply. Nothing of it comes back through her microphone.
	still = 64
)

// Her: what of her dialogue this needs (dialogue.Dialogue: the device's own microphone and speaker, through its
// application). The switches are the person's, in her preferences.
type Her interface {
	HomeMic(on bool)
	HomeFrame(pcm []byte)
	HomeVoice(sink func([]byte))
	// HomeVoiceOver: over is called when the last piece of a reply has gone to HomeVoice's sink
	HomeVoiceOver(over func())
	// HomeMissedStart: what her microphone hears now began before it could hear (mute.go: missed_start)
	HomeMissedStart()
}

type Config struct {
	Her      Her
	Switches func() (mic, voice bool)
	Record   []string // writes s16le 16 kHz to its stdout: mono, or Channels interleaved
	// Channels: of Record's frames (0, 1: mono); Speech: the channel she hears; Ref: the echo reference's channel, by
	// which her microphone is shut while her sound plays (reference.go). Ref is read only with two channels or more.
	Channels, Speech, Ref int
	Play                  []string // plays s16le mono 24 kHz from its stdin
	Focus                 string   // ivx-audiod's socket; empty: no turn is asked for
	Duplex                bool
	// Tail: her microphone stays silent this long after the last sound of her voice has played; 0: 400 ms
	Tail time.Duration
	// Capture: her microphone reaches her only while the audio service has granted her a route (capture.go). Heard:
	// what is so, at each change: whether she hears, and why not (nil: her log's row only).
	Capture bool
	Heard   func(hearing bool, why string)
	// Closed: why her microphone is never opened, whatever the person switches; Heard is told it while the switch is
	// on. "": it is not closed.
	Closed string
	Level  func() float64 // dB over her voice as recorded (Carries); nil: as recorded
	Log    func(kind string, data map[string]any)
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
	// quiet: until when the microphone is silent for her own voice (Unix nanoseconds)
	quiet atomic.Int64
	tail  time.Duration
}

func New(c Config) *Sound {
	s := &Sound{c: c, tail: tail}
	if c.Tail > 0 {
		s.tail = c.Tail
	}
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
				s.c.Her.HomeVoiceOver(s.voice.over)
				s.c.Her.HomeVoice(s.voice.take)
			} else {
				s.c.Her.HomeVoiceOver(nil)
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
	if s.c.Closed != "" {
		s.closed(ctx)
		return
	}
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

// closed: nothing is recorded, ever; while the person has her microphone switched on she says why she does not hear.
func (s *Sound) closed(ctx context.Context) {
	for was := false; ctx.Err() == nil; wait(ctx, 200*time.Millisecond) {
		on, _ := s.c.Switches()
		if on == was {
			continue
		}
		was = on
		why := "Off"
		if on {
			why = s.c.Closed
			s.c.Log("sound_mic", map[string]any{"closed": why})
		}
		if s.c.Heard != nil {
			s.c.Heard(false, why)
		}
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
	n, ref := s.c.Channels, -1
	if n < 1 {
		n = 1
	}
	if n > 1 {
		ref = s.c.Ref
	}
	silence, buf, raw := make([]byte, frame), make([]byte, frame), make([]byte, frame*n)
	var by gate     // her microphone by the reference channel (reference.go)
	shown := false  // her status says her microphone is on
	var under muted // what the microphone had while it was kept silent for her
	for first := true; ; first = false {
		if _, err := io.ReadFull(out, raw); err != nil {
			return err
		}
		refRMS := split(raw, buf, n, s.c.Speech, ref)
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
		// shut while her own voice may come back (the times after her last piece); in that window, where there is a
		// reference, only while her sound is at the speaker and the person does not speak over it
		pass, shut := [][]byte{buf}, !s.c.Duplex && time.Now().UnixNano() < s.quiet.Load()
		if ref >= 0 && !s.c.Duplex {
			pass, shut = by.frame(buf, refRMS, shut)
		}
		if shut {
			under.took(buf)
			s.c.Her.HomeFrame(silence)
		} else {
			if row, ok := under.opened(); ok {
				if row["missed_start"] == true { // before the first frame she hears of it
					s.c.Her.HomeMissedStart()
				}
				s.c.Log("sound_mute", row) // what the silence held, in numbers (mute.go)
			}
			for _, f := range pass {
				s.c.Her.HomeFrame(f)
			}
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
	// Where this reply is, under mu. taken, written: the pieces handed to the player, and those it has; complete: her
	// dialogue has said that none follows. played: until when what the player has plays: its stream runs on, so a
	// piece plays after the one before it, or from now after a gap. sounded: the same for the last piece that was not
	// silence (zero: none yet).
	mu              sync.Mutex
	taken, written  int
	complete        bool
	played, sounded time.Time
}

// put: a piece for the player; false: it does not take it.
func (p *player) put(pcm []byte) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	select {
	case p.pieces <- pcm:
		p.taken++
		return true
	default:
		return false
	}
}

// silent: nothing in the piece that could come back through her microphone.
func silent(pcm []byte) bool {
	for i := 0; i+1 < len(pcm); i += 2 {
		if v := int16(uint16(pcm[i]) | uint16(pcm[i+1])<<8); v > still || v < -still {
			return false
		}
	}
	return true
}

// wrote: the player has a piece.
func (s *Sound) wrote(p *player, pcm []byte) {
	now := time.Now()
	p.mu.Lock()
	defer p.mu.Unlock()
	p.written++
	if p.played.Before(now) {
		p.played = now
	}
	p.played = p.played.Add(time.Duration(len(pcm)/2) * time.Second / voiceRate)
	if !silent(pcm) {
		p.sounded = p.played
	}
	s.settle(p)
}

// settle: until when her microphone is silent for this reply, under p.mu. Her dialogue has said that the reply is
// complete, and the player has all of it: a tail after the last of her sound has played, and no longer. Before that
// the reply may go on: what take says stands (a piece came: idle, and a tail), and her microphone never opens before
// the sound the player has is played and a tail has passed (a player that had to wait for its turn plays late).
func (s *Sound) settle(p *player) {
	if p.sounded.IsZero() {
		return
	}
	until := p.sounded.Add(s.tail).UnixNano()
	if p.complete && p.written == p.taken {
		s.quiet.Store(until)
		return
	}
	s.atLeast(until)
}

// atLeast: her microphone is silent until then, or longer.
func (s *Sound) atLeast(until int64) {
	for {
		was := s.quiet.Load()
		if until <= was || s.quiet.CompareAndSwap(was, until) {
			return
		}
	}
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
		p.put(make([]byte, int(lead/time.Millisecond)*voiceRate/1000*2))
		go v.s.run(ctx, cancel, p)
	}
	p := v.play
	p.over.Reset(idle)
	p.mu.Lock()
	p.complete = false // a piece after her dialogue's word: the reply went on (it was paused, and plays its rest)
	p.mu.Unlock()
	v.s.atLeast(time.Now().Add(idle + v.s.tail).UnixNano())
	level := 0.0
	if v.s.c.Level != nil {
		level = v.s.c.Level()
	}
	p.put(v.loud.apply(pcm, level)) // not taken: her voice is lost, her dialogue is not held up
}

// over: her dialogue says that the last piece of the reply has come (Her.HomeVoiceOver): nothing of it follows.
func (v *voice) over() {
	v.mu.Lock()
	p := v.play
	v.mu.Unlock()
	if p == nil { // its player has ended already (the pieces stopped for longer than idle): as take left it
		return
	}
	p.mu.Lock()
	p.complete = true
	v.s.settle(p)
	p.mu.Unlock()
}

func (v *voice) end() {
	close(v.play.pieces)
	v.play = nil
	if v.s.turn != nil {
		v.s.turn.want(false)
	}
}

func (s *Sound) run(ctx context.Context, cancel func(), p *player) {
	defer cancel()
	pieces := p.pieces
	cmd := exec.CommandContext(ctx, s.c.Play[0], s.c.Play[1:]...)
	cmd.WaitDelay = time.Second
	in, err := cmd.StdinPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		s.c.Log("sound_voice", map[string]any{"error": err.Error()})
		for b := range pieces { // until this reply is over
			s.wrote(p, b[:0]) // nothing of it plays
		}
		return
	}
	if s.turn != nil && err == nil && !s.turn.await(ctx, patience) && ctx.Err() == nil {
		s.c.Log("sound_turn", map[string]any{"late": patience.String()})
	}
	for b := range pieces {
		if _, werr := in.Write(b); werr != nil && err == nil && ctx.Err() == nil {
			err = werr
		}
		s.wrote(p, b)
	}
	in.Close()
	if werr := cmd.Wait(); err == nil && ctx.Err() == nil {
		err = werr
	}
	if err != nil {
		s.c.Log("sound_voice", map[string]any{"error": err.Error()})
	} else if ctx.Err() == nil {
		s.c.Log("sound_voice", p.ended(time.Now(), s.quiet.Load()))
	}
}

// ended: her log's row of a reply that played to its end. told: her dialogue said that it was complete. open_ms: how
// long after the last sound of it had played her microphone opens. player_ms: how long after the end of what it was
// given the player ended, as this counts it: a player that began late, or holds sound longer than counted, shows here,
// and that much of the tail is not there.
func (p *player) ended(now time.Time, quiet int64) map[string]any {
	p.mu.Lock()
	defer p.mu.Unlock()
	row := map[string]any{"told": p.complete, "player_ms": now.Sub(p.played).Milliseconds()}
	if !p.sounded.IsZero() {
		row["open_ms"] = (quiet - p.sounded.UnixNano()) / int64(time.Millisecond)
	}
	return row
}

func wait(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}
