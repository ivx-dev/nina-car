package sound

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func endIn(t *testing.T, end func(context.Context) (int, error)) (int, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), endWait)
	defer cancel()
	return end(ctx)
}

// She stops a film while her own voice holds its turn: EndMedia goes over the connection of her turns, the one the
// service keeps of hers (a second would throw it out, her voice's lease with it), and is answered how many ended; an
// older service says it cannot, a refusal is no success. Her turn is hers all along, on one connection.
func TestEndMediaGoesOverHerTurnsConnection(t *testing.T) {
	a := serve(t, "None")
	v := NewVoiceTurn(a.l.Addr().String(), func(string, map[string]any) {})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go v.Run(ctx)
	v.Want(true)
	until(t, "her turn given", v.Has)
	a.set(func(a *audiod) { a.playing = 1 })
	if n, err := endIn(t, v.EndMedia); err != nil || n != 1 {
		t.Fatalf("a film playing: %d, %v", n, err)
	}
	time.Sleep(100 * time.Millisecond)
	if !v.Has() || a.connections() != 1 || strings.Count(a.seen(), "RegisterStream") != 1 {
		t.Fatalf("her turn lost to the stop: has %v, %d connections, %s", v.Has(), a.connections(), a.seen())
	}
	if n, err := endIn(t, v.EndMedia); err != nil || n != 0 {
		t.Fatalf("nothing playing: %d, %v", n, err)
	}
	a.set(func(a *audiod) { a.endNo = "InvalidValue" })
	if _, err := endIn(t, v.EndMedia); !errors.Is(err, ErrNoEndMedia) {
		t.Fatalf("an older service: %v", err)
	}
	a.set(func(a *audiod) { a.endNo = "Denied" })
	if _, err := endIn(t, v.EndMedia); err == nil {
		t.Fatal("a refusal taken for a success")
	}
	if !v.Has() || a.connections() != 1 {
		t.Fatalf("after the stops: has %v, %d connections", v.Has(), a.connections())
	}
}

// With her microphone's route open, a stop leaves it open: she still hears, and asked for it once, on one connection.
func TestEndMediaLeavesHerMicrophone(t *testing.T) {
	a, r := behind(t, nil)
	hearing(t, r, "granted")
	a.set(func(a *audiod) { a.playing = 1 })
	if n, err := endIn(t, r.s.EndMedia); err != nil || n != 1 {
		t.Fatalf("a film playing: %d, %v", n, err)
	}
	time.Sleep(300 * time.Millisecond)
	hearing(t, r, "after the stop")
	if a.connections() != 1 || a.asked() != 1 {
		t.Fatalf("her microphone lost to the stop: %d connections, asked %d times: %s", a.connections(), a.asked(), a.seen())
	}
}

// Her connection gone (the service restarted), a stop waits for it to be back and goes over the new one; without any
// connection to the service at all, none is made for it.
func TestEndMediaWaitsForHerConnection(t *testing.T) {
	a := serve(t, "None")
	v := NewVoiceTurn(a.l.Addr().String(), func(string, map[string]any) {})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go v.Run(ctx)
	until(t, "registered", func() bool { return a.seen() == "RegisterStream:" })
	a.mu.Lock()
	a.conn.Close()
	a.playing = 1
	a.mu.Unlock()
	if n, err := endIn(t, v.EndMedia); err != nil || n != 1 {
		t.Fatalf("over the connection made again: %d, %v", n, err)
	}
	if a.connections() != 2 {
		t.Fatalf("%d connections: one, and the one made again", a.connections())
	}
	if _, err := endIn(t, New(Config{}).EndMedia); !errors.Is(err, errNoTurn) {
		t.Fatalf("no connection: %v", err)
	}
}

func (a *audiod) connections() int { a.mu.Lock(); defer a.mu.Unlock(); return a.conns }

const endWait = EndWait
