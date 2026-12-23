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
	Event  string `json:"event,omitempty"`
	Reason string `json:"reason,omitempty"`
	State  string `json:"state,omitempty"`
	Notice string `json:"notice,omitempty"`
}

// run keeps the connection, so that a reply waits for one answer and not for three. Without the service she speaks and
// is not heard: that is said in her log once, and it is tried again.
func (t *turn) run(ctx context.Context) {
	said := ""
	for ctx.Err() == nil {
		err := t.session(ctx, func() { said = "" })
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
		case <-t.wake:
			if !registered {
				break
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
		case <-renew:
			if renew = nil; t.wanted() {
				if err := ask(); err != nil {
					return err
				}
			}
		}
	}
}
