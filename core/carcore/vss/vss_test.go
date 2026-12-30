package vss

// The client against a Databroker played in this process (the two calls it makes, over an in-memory connection): what
// is published goes to its path with the token, what is heard is kept while fresh and is gone after, and no token is
// sent where there is none. Its controls: vss_controls.py.

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/types/known/timestamppb"

	kuksa "github.com/nina-ai-dev/nina-car/core/carcore/vss/kuksa"
)

// broker: the Databroker as the test plays it. It records what was published and with which authorization, and
// sends each subscriber the entries it is given.
type broker struct {
	mu        sync.Mutex
	published []*kuksa.PublishValueRequest
	auth      []string
	paths     []string
	send      chan map[string]*kuksa.Datapoint
	end       chan error // the stream ends with it
}

func (b *broker) handle(_ any, s grpc.ServerStream) error {
	method, _ := grpc.MethodFromServerStream(s)
	md, _ := metadata.FromIncomingContext(s.Context())
	b.mu.Lock()
	b.auth = append(b.auth, md.Get("authorization")...)
	b.mu.Unlock()
	switch method {
	case "/kuksa.val.v2.VAL/PublishValue":
		var r kuksa.PublishValueRequest
		if err := s.RecvMsg(&r); err != nil {
			return err
		}
		b.mu.Lock()
		b.published = append(b.published, &r)
		b.mu.Unlock()
		return s.SendMsg(&kuksa.PublishValueResponse{})
	case "/kuksa.val.v2.VAL/Subscribe":
		var r kuksa.SubscribeRequest
		if err := s.RecvMsg(&r); err != nil {
			return err
		}
		b.mu.Lock()
		b.paths = r.GetSignalPaths()
		b.mu.Unlock()
		for {
			select {
			case <-s.Context().Done():
				return nil
			case err := <-b.end:
				return err
			case e := <-b.send:
				if err := s.SendMsg(&kuksa.SubscribeResponse{Entries: e}); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func serve(t *testing.T, token string) (*Link, *broker) {
	t.Helper()
	b := &broker{send: make(chan map[string]*kuksa.Datapoint, 4), end: make(chan error, 1)}
	lis := bufconn.Listen(1 << 16)
	srv := grpc.NewServer(grpc.UnknownServiceHandler(b.handle))
	go srv.Serve(lis)
	t.Cleanup(srv.Stop)
	to := To{Address: "passthrough:///databroker"}
	if token != "" {
		to.TokenFile = filepath.Join(t.TempDir(), "token")
		if err := os.WriteFile(to.TokenFile, []byte(token+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	l, err := Dial(to)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := grpc.NewClient(to.Address, grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return lis.Dial() }))
	if err != nil {
		t.Fatal(err)
	}
	l.conn.Close()
	l.conn = conn
	t.Cleanup(func() { l.Close() })
	return l, b
}

func TestPublishGoesToItsPathWithTheToken(t *testing.T) {
	l, b := serve(t, "tok-123")
	if err := l.PublishString(context.Background(), "Vehicle.Cabin.Infotainment.HMI.DayNightMode", "NIGHT"); err != nil {
		t.Fatal(err)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.published) != 1 {
		t.Fatalf("%d published, want 1", len(b.published))
	}
	p := b.published[0]
	if p.GetSignalId().GetPath() != "Vehicle.Cabin.Infotainment.HMI.DayNightMode" || p.GetDataPoint().GetValue().GetString_() != "NIGHT" {
		t.Fatalf("published %v", p)
	}
	if len(b.auth) != 1 || b.auth[0] != "Bearer tok-123" {
		t.Fatalf("authorization %q, want the token from its file", b.auth)
	}
}

func TestNoTokenSendsNone(t *testing.T) {
	l, b := serve(t, "")
	if err := l.PublishString(context.Background(), "A.B", "x"); err != nil {
		t.Fatal(err)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.auth) != 0 {
		t.Fatalf("authorization %q sent with no token", b.auth)
	}
}

func TestHeardWhileFreshThenGone(t *testing.T) {
	l, b := serve(t, "tok")
	clock := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	l.now = func() time.Time { mu.Lock(); defer mu.Unlock(); return clock }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	got := make(chan string, 4)
	go l.Listen(ctx, []string{"Vehicle.CurrentLocation.Latitude", "Vehicle.Cabin.Infotainment.HMI.DayNightMode"},
		func(path string, _ *kuksa.Value) { got <- path })
	b.send <- map[string]*kuksa.Datapoint{
		"Vehicle.CurrentLocation.Latitude":            {Value: &kuksa.Value{TypedValue: &kuksa.Value_Double{Double: 60.17}}},
		"Vehicle.Cabin.Infotainment.HMI.DayNightMode": {Value: &kuksa.Value{TypedValue: &kuksa.Value_String_{String_: "DAY"}}},
		"Vehicle.CurrentLocation.Longitude":           {}, // a path with no value yet
	}
	for i := 0; i < 2; i++ {
		select {
		case <-got:
		case <-time.After(2 * time.Second):
			t.Fatal("nothing heard")
		}
	}
	select { // the path with no value is not handed on
	case p := <-got:
		t.Fatalf("%s handed on with no value", p)
	case <-time.After(100 * time.Millisecond):
	}
	b.mu.Lock()
	paths := b.paths
	b.mu.Unlock()
	if len(paths) != 2 {
		t.Fatalf("subscribed to %v", paths)
	}
	if v, ok := l.Double("Vehicle.CurrentLocation.Latitude"); !ok || v != 60.17 {
		t.Fatalf("latitude %v %v, want 60.17", v, ok)
	}
	if v, ok := l.String("Vehicle.Cabin.Infotainment.HMI.DayNightMode"); !ok || v != "DAY" {
		t.Fatalf("DayNightMode %q %v, want DAY", v, ok)
	}
	if _, ok := l.Double("Vehicle.CurrentLocation.Longitude"); ok {
		t.Fatal("a path with no value is taken as one")
	}
	mu.Lock()
	clock = clock.Add(Fresh + time.Second)
	mu.Unlock()
	if _, ok := l.String("Vehicle.Cabin.Infotainment.HMI.DayNightMode"); ok {
		t.Fatal("a value older than Fresh is still taken")
	}
}

// EVERY READING OF A PATH, A VALUE OR WHY THERE IS NONE (s-c1be9513 step C, B.1). A value comes with the time it was
// taken (the datapoint's own) and the time it was heard; a path with no value is NoValue; one heard and silent past
// Fresh is Stale, once, and a value again ends it; when the stream ends, every path is Denied, UnknownPath or
// Disconnected by the broker's code. CONTROLs: a datapoint with no time of its own is taken when heard; Listen hands
// on values alone, as before.
func TestEveryReadingOfAPathAValueOrWhyThereIsNone(t *testing.T) {
	const temp, hum = "Vehicle.Cabin.HVAC.AmbientAirTemperature", "Vehicle.Cabin.HVAC.AmbientAirHumidity"
	for _, c := range []struct {
		code codes.Code
		why  string
	}{{codes.PermissionDenied, Denied}, {codes.NotFound, UnknownPath}, {codes.Unavailable, Disconnected}} {
		t.Run(c.why, func(t *testing.T) {
			l, b := serve(t, "tok")
			l.staleEvery = 20 * time.Millisecond
			clock := time.Date(2026, 12, 30, 21, 0, 0, 0, time.UTC)
			var mu sync.Mutex
			l.now = func() time.Time { mu.Lock(); defer mu.Unlock(); return clock }
			got := make(chan [2]any, 16)
			ended := make(chan error, 1)
			go func() {
				ended <- l.Readings(context.Background(), []string{temp, hum}, func(path string, r Reading) { got <- [2]any{path, r} })
			}()
			next := func(what string) (string, Reading) {
				t.Helper()
				select {
				case x := <-got:
					return x[0].(string), x[1].(Reading)
				case <-time.After(2 * time.Second):
					t.Fatalf("%s: nothing told", what)
				}
				return "", Reading{}
			}
			taken := clock.Add(-3 * time.Second)
			b.send <- map[string]*kuksa.Datapoint{temp: {Value: &kuksa.Value{TypedValue: &kuksa.Value_Float{Float: 21.5}}, Timestamp: timestamppb.New(taken)}}
			if p, r := next("a value"); p != temp || r.Absent != "" || !r.Taken.Equal(taken) || !r.Heard.Equal(clock) || r.Value.GetFloat() != 21.5 {
				t.Fatalf("a value: %s %+v", p, r)
			}
			b.send <- map[string]*kuksa.Datapoint{hum: {}}
			if p, r := next("no value"); p != hum || r.Absent != NoValue || r.Value != nil {
				t.Fatalf("no value: %s %+v", p, r)
			}
			b.send <- map[string]*kuksa.Datapoint{temp: {Value: &kuksa.Value{TypedValue: &kuksa.Value_Float{Float: 21.0}}}}
			if p, r := next("CONTROL: a value with no time of its own"); p != temp || !r.Taken.Equal(clock) {
				t.Fatalf("CONTROL: no time of its own: %s %+v", p, r)
			}
			mu.Lock()
			clock = clock.Add(Fresh + time.Second)
			mu.Unlock()
			if p, r := next("stale"); p != temp || r.Absent != Stale {
				t.Fatalf("stale: %s %+v", p, r)
			}
			select { // told once
			case x := <-got:
				t.Fatalf("told again: %v", x)
			case <-time.After(150 * time.Millisecond):
			}
			b.send <- map[string]*kuksa.Datapoint{temp: {Value: &kuksa.Value{TypedValue: &kuksa.Value_Float{Float: 20.5}}}}
			if p, r := next("heard again"); p != temp || r.Absent != "" {
				t.Fatalf("heard again: %s %+v", p, r)
			}
			b.end <- status.Error(c.code, "the broker's own")
			seen := map[string]string{}
			for i := 0; i < 2; i++ {
				p, r := next("the stream ended")
				seen[p] = r.Absent
			}
			if seen[temp] != c.why || seen[hum] != c.why {
				t.Fatalf("the stream ended with %v: %v", c.code, seen)
			}
			if err := <-ended; status.Code(err) != c.code {
				t.Fatalf("Readings ended with %v", err)
			}
		})
	}
	// CONTROL: Listen hands on values alone
	l, b := serve(t, "tok")
	vals := make(chan string, 4)
	over := make(chan struct{})
	go func() {
		defer close(over)
		l.Listen(context.Background(), []string{temp, hum}, func(path string, _ *kuksa.Value) { vals <- path })
	}()
	defer func() { <-over }() // it ends with its stream, before the test does
	b.send <- map[string]*kuksa.Datapoint{hum: {}, temp: {Value: &kuksa.Value{TypedValue: &kuksa.Value_Float{Float: 21.5}}}}
	if p := <-vals; p != temp {
		t.Fatalf("Listen: %s", p)
	}
	b.end <- status.Error(codes.Unavailable, "gone")
	select {
	case p := <-vals:
		t.Fatalf("Listen handed on %s with no value", p)
	case <-time.After(200 * time.Millisecond):
	}
}

func TestFromEnv(t *testing.T) {
	t.Setenv("IVX_VEHICLE_BROKER", "")
	if _, ok := FromEnv(); ok {
		t.Fatal("no broker in the environment, yet one is taken")
	}
	t.Setenv("IVX_VEHICLE_BROKER", "192.0.2.10:55555")
	t.Setenv("IVX_VEHICLE_BROKER_TOKEN", "/run/x/token")
	to, ok := FromEnv()
	if !ok || to.Address != "192.0.2.10:55555" || to.TokenFile != "/run/x/token" {
		t.Fatalf("%+v %v", to, ok)
	}
}
