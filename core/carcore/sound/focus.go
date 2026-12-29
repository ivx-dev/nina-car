package sound

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"sync"
	"time"
)

// turn is her turn to be heard, on ivx-audiod's port (ivx-hmi audiod/README.md, version 1): one JSON object a packet.
// The connection is the client: when it closes, her turn is gone. The kernel says who she is (her unit), not she.
type turn struct {
	path string
	log  func(kind string, data map[string]any)
	wake chan struct{}
	mu   sync.Mutex
	on   bool
	hers chan struct{} // closed while she may be heard; nil: nobody waited yet
	ears *ears         // her leave to hear, asked on the same connection (capture.go); nil: not asked for
	ends chan endAsk   // EndMedia asked of the service, on this connection (endMedia); made on the first ask
}

// endAsk: one EndMedia, answered on reply (buffered: the connection's loop never waits for the asker).
type endAsk struct{ reply chan endAnswer }

type endAnswer struct {
	n   int
	err error
}

const (
	hersInTheTable = "nina"           // the system part she speaks as
	longest        = 15 * time.Second // of a turn that lets the music go on, quieter
	again          = 10 * time.Second // a longer reply asks once more before that
)

func (t *turn) want(on bool) {
	t.mu.Lock()
	t.on = on
	t.mu.Unlock()
	select {
	case t.wake <- struct{}{}:
	default:
	}
}

// has: she may be heard now, or not.
func (t *turn) has(on bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.hers == nil {
		t.hers = make(chan struct{})
	}
	select {
	case <-t.hers:
		if !on {
			t.hers = make(chan struct{})
		}
	default:
		if on {
			close(t.hers)
		}
	}
}

// await waits until she may be heard, at most d: then she speaks all the same, because the text of her reply is on her
// panel and her dialogue counts it as said.
func (t *turn) await(ctx context.Context, d time.Duration) bool {
	t.mu.Lock()
	if t.hers == nil {
		t.hers = make(chan struct{})
	}
	hers := t.hers
	t.mu.Unlock()
	select {
	case <-hers:
		return true
	case <-ctx.Done():
	case <-time.After(d):
	}
	return false
}

func (t *turn) wanted() bool { t.mu.Lock(); defer t.mu.Unlock(); return t.on }

type packet struct {
	ID     int    `json:"id,omitempty"`
	Op     string `json:"op,omitempty"`
	Stream string `json:"stream,omitempty"`
	Mode   string `json:"mode,omitempty"`
	For    int64  `json:"durationMs,omitempty"`
	Lease  uint64 `json:"lease,omitempty"`
	// her microphone's (capture.go)
	Purpose string `json:"purpose,omitempty"`
	Route   uint64 `json:"route,omitempty"`
	Event   string `json:"event,omitempty"`
	Reason  string `json:"reason,omitempty"`
	State   string `json:"state,omitempty"`
	Notice  string `json:"notice,omitempty"`
	Ended   int    `json:"ended,omitempty"` // EndMedia's answer: how many ended
}

// endsIn: where EndMedia is asked of her connection.
func (t *turn) endsIn() chan endAsk {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.ends == nil {
		t.ends = make(chan endAsk, 4)
	}
	return t.ends
}

// endMedia asks the service to end what the media role plays (ivx-hmi audiod/README.md, EndMedia) on the connection
// of her turns, never on one beside it: the service keeps one connection of hers, and a second throws out the first,
// her voice's lease and her microphone's route with it. While that connection is down the ask waits for it to be back
// (run connects again), at most until ctx ends. How many ended: 0, nothing played.
func (t *turn) endMedia(ctx context.Context) (int, error) {
	ask := endAsk{reply: make(chan endAnswer, 1)}
	select {
	case t.endsIn() <- ask:
	case <-ctx.Done():
		return 0, ctx.Err()
	}
	select {
	case a := <-ask.reply:
		return a.n, a.err
	case <-ctx.Done():
		return 0, ctx.Err()
	}
}

// run keeps the connection, so that a reply waits for one answer and not for three. Without the service she speaks and
// is not heard: that is said in her log once, and it is tried again.
func (t *turn) run(ctx context.Context) {
	said := ""
	for ctx.Err() == nil {
		err := t.session(ctx, func() { said = "" })
		if t.ears != nil {
			t.ears.connected(false) // deaf at once; when it is back she asks again
		}
		if ctx.Err() != nil {
			return
		}
		if err.Error() != said {
			said = err.Error()
			t.log("sound_turn", map[string]any{"error": said})
		}
		wait(ctx, 2*time.Second)
	}
}

func (t *turn) session(ctx context.Context, ready func()) error {
	c, err := net.DialTimeout("unixpacket", t.path, time.Second)
	if err != nil {
		return err
	}
	defer c.Close()
	defer t.has(false)
	in, bad := make(chan packet), make(chan error, 1)
	done := make(chan struct{})
	defer close(done)
	go func() {
		buf := make([]byte, 64<<10)
		for {
			n, err := c.Read(buf)
			if err == nil && n == 0 {
				err = errors.New("the audio service closed the connection")
			}
			var p packet
			if err == nil {
				err = json.Unmarshal(buf[:n], &p)
			}
			if err != nil {
				bad <- err
				return
			}
			select {
			case in <- p:
			case <-done:
				return
			}
		}
	}()
	id := 0
	send := func(p packet) error {
		id++
		p.ID = id
		b, _ := json.Marshal(p)
		c.SetWriteDeadline(time.Now().Add(time.Second))
		_, err := c.Write(b)
		return err
	}
	ending := map[int]chan endAnswer{} // EndMedia asked on this connection, by its id
	defer func() {
		for _, r := range ending {
			r <- endAnswer{err: errors.New("the connection to the audio service ended before its answer")}
		}
	}()
	ends := t.endsIn()
	var (
		registered bool
		register   int    // the registration's id
		asked      int    // the id of the request under way, 0: none
		lease      uint64 // the newest she was given
		renew      <-chan time.Time
	)
	ask := func() error {
		renew = time.After(again)
		err := send(packet{Op: "RequestFocus", Stream: hersInTheTable, Mode: "GAIN_TRANSIENT_MAY_DUCK", For: longest.Milliseconds()})
		asked = id
		return err
	}
	// her microphone's leave (capture.go)
	var (
		e      = t.ears
		asking int              // the id of her request for it under way, 0: none
		route  uint64           // the route she was answered with: being opened, or open
		due    <-chan time.Time // an answer and a grant are due
		more   <-chan time.Time // what only failed is asked once more
	)
	hear := func() error {
		due, more = time.After(answerIn), nil
		err := send(packet{Op: "RequestCapture", Stream: hersInTheTable, Purpose: "Wake"})
		asking = id
		return err
	}
	lost := func(reason string) {
		route, due = 0, nil
		if e.lost(reason) {
			more = time.After(onceMore)
		}
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-bad:
			return err
		case p := <-in:
			err = nil
			switch {
			case p.Event == "Hello":
				err = send(packet{Op: "RegisterStream", Stream: hersInTheTable})
				register = id
			case p.ID != 0 && p.ID == register:
				if p.Reason != "None" {
					return errors.New("the audio service does not take her voice: " + p.Reason)
				}
				registered = true
				ready()
				if t.wanted() {
					err = ask()
				}
				if e != nil && err == nil {
					if e.connected(true); e.wanted() {
						e.is(false, "Asked")
						err = hear()
					}
				}
			case p.ID != 0 && ending[p.ID] != nil:
				r := ending[p.ID]
				delete(ending, p.ID)
				switch p.Reason {
				case "None":
					r <- endAnswer{n: p.Ended}
				case "InvalidValue": // a service without it
					r <- endAnswer{err: ErrNoEndMedia}
				default:
					r <- endAnswer{err: errors.New("the audio service refused: " + p.Reason)}
				}
			case e != nil && p.ID != 0 && p.ID == asking:
				asking = 0
				if p.Reason != "None" || p.Route == 0 {
					// every refusal is deaf, a word she does not know too: an audio service without this piece (every
					// image today) answers InvalidValue, and that is neither a grant nor a service gone
					if p.Reason == "" || p.Reason == "None" {
						p.Reason = "NoRoute"
					}
					lost(p.Reason)
					break
				}
				if route = p.Route; !e.wanted() { // switched off before the answer
					err = send(packet{Op: "ReleaseCapture", Route: route})
					route, due = 0, nil
				}
			case e != nil && p.Event == "CaptureStateChanged" && p.State == "Granted" && p.Route != 0 && p.Route == route:
				due = nil
				e.is(true, "")
			case e != nil && p.Event == "CaptureStateChanged" && p.State == "Ended" && p.Route != 0 && p.Route == route:
				if p.Reason == "Released" { // her own release, answered
					route, due = 0, nil
					break
				}
				lost(p.Reason)
			case p.Event == "CaptureStateChanged": // of a route that is not her newest: the one before may end after she asked anew
			case e != nil && p.Event == "AssistantActivated":
				// The person turned to her, as the System UI told the service and the service tells her on her own
				// connection (ivx-hmi c55c804): what took her microphone holds no longer, and she asks again. Told of
				// another stream: not hers.
				if p.Stream == hersInTheTable {
					e.activated()
				}
			case p.ID != 0 && p.ID == asked:
				asked = 0
				if p.Reason != "None" {
					t.log("sound_turn", map[string]any{"refused": p.Reason})
					break
				}
				if lease = p.Lease; !t.wanted() { // she had ended before the answer
					err = send(packet{Op: "ReleaseFocus", Lease: lease})
					lease = 0
				}
			case p.Event == "FocusStateChanged" && p.State == "Active" && (p.Lease == lease || asked != 0):
				t.has(true)
			case p.Event == "Refused" || p.Reason == "Refused":
				return errors.New("the audio service does not know her unit")
			case p.Event == "FocusStateChanged" && p.Lease == lease && lease != 0 && asked == 0 && (p.State == "Revoked" || p.State == "Denied"):
				t.has(false)
				lease = 0 // (while she asks once more, the one before it ends as superseded)
				t.log("sound_turn", map[string]any{"lost": p.Reason})
			}
			if err != nil {
				return err
			}
		case <-due:
			due = nil
			e.is(false, "NoAnswer") // a grant that comes later still counts
		case <-more:
			if more = nil; e.wanted() && route == 0 && asking == 0 {
				if err := hear(); err != nil {
					return err
				}
			}
		case <-t.wake:
			if !registered {
				break
			}
			if e != nil {
				switch {
				case e.wanted() && route == 0 && asking == 0 && more == nil:
					if err := hear(); err != nil {
						return err
					}
				case !e.wanted() && route != 0:
					err := send(packet{Op: "ReleaseCapture", Route: route})
					route, due = 0, nil
					e.is(false, "Released") // (her word for it is what switched it off, or what holds it)
					if err != nil {
						return err
					}
				}
			}
			if t.wanted() && lease == 0 && asked == 0 {
				if err := ask(); err != nil {
					return err
				}
			} else if !t.wanted() {
				renew = nil
				t.has(false)
				if lease != 0 {
					if err := send(packet{Op: "ReleaseFocus", Lease: lease}); err != nil {
						return err
					}
					lease = 0
				}
			}
		case a := <-whenRegistered(registered, ends):
			if err := send(packet{Op: "EndMedia"}); err != nil {
				select { // not sent: it waits for the connection made again
				case ends <- a:
				default:
					a.reply <- endAnswer{err: err}
				}
				return err
			}
			ending[id] = a.reply
		case <-renew:
			if renew = nil; t.wanted() {
				if err := ask(); err != nil {
					return err
				}
			}
		}
	}
}

// whenRegistered: c once the service has taken her voice on this connection; before that none (an ask waits).
func whenRegistered(registered bool, c chan endAsk) chan endAsk {
	if !registered {
		return nil
	}
	return c
}
