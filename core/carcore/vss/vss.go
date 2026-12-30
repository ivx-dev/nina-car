// Package vss is a small client of the KUKSA Databroker (its API kuksa.val.v2, the messages in kuksa/, made by
// protoc-gen-go from ivx-hmi vehicle/link/proto and committed, as port/msgs is: the image builds Go with no network).
// It does two things: it subscribes to paths and keeps what was heard, and it publishes a provider's value. The two
// calls are written here on the connection itself; no generated client is needed for two.
//
// Who is connected is told by the environment, as every IVX part with signals is (ivx-hmi vehicle/README.md):
// IVX_VEHICLE_BROKER host:port; IVX_VEHICLE_BROKER_CA and _NAME, the certificate's file and the name in it (without a
// file it is in the clear, for tests); IVX_VEHICLE_BROKER_TOKEN, the file of the token, which reads its own paths and
// nothing else. The token is read from its file and sent in the call's metadata; it is never logged.
//
// A value is one only while it is fresh: it was published while we listened, within Fresh (the link's rule,
// s-e069938d). A provider therefore publishes again and again.
package vss

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	kuksa "github.com/nina-ai-dev/nina-car/core/carcore/vss/kuksa"
)

// Fresh: how long a heard value counts (the link's five seconds).
const Fresh = 5 * time.Second

// To: whom to connect to, and as whom.
type To struct {
	Address   string // host:port
	CA, Name  string // the certificate's file and the name in it; no file: in the clear
	TokenFile string // the token's file; none: no token
}

// FromEnv: To from the environment; false when IVX_VEHICLE_BROKER is not set (no Databroker in this car).
func FromEnv() (To, bool) {
	to := To{Address: os.Getenv("IVX_VEHICLE_BROKER"), CA: os.Getenv("IVX_VEHICLE_BROKER_CA"),
		Name: os.Getenv("IVX_VEHICLE_BROKER_NAME"), TokenFile: os.Getenv("IVX_VEHICLE_BROKER_TOKEN")}
	return to, to.Address != ""
}

// Link: a connection to the Databroker and what was heard on it.
type Link struct {
	conn  *grpc.ClientConn
	token string
	now   func() time.Time
	// staleEvery: how often a path heard before is looked at for staleness while a stream is open (Readings)
	staleEvery time.Duration

	mu    sync.Mutex
	heard map[string]heard
}

type heard struct {
	v  *kuksa.Value
	at time.Time
}

// Dial: a link to `to`. The connection is made when it is first used.
func Dial(to To) (*Link, error) {
	creds := insecure.NewCredentials()
	if to.CA != "" {
		pem, err := os.ReadFile(to.CA)
		if err != nil {
			return nil, fmt.Errorf("the Databroker's certificate: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, errors.New("the Databroker's certificate holds none")
		}
		creds = credentials.NewTLS(&tls.Config{RootCAs: pool, ServerName: to.Name, MinVersion: tls.VersionTLS12})
	}
	token := ""
	if to.TokenFile != "" {
		b, err := os.ReadFile(to.TokenFile)
		if err != nil {
			return nil, errors.New("the Databroker's token cannot be read from its file")
		}
		token = strings.TrimSpace(string(b))
	}
	conn, err := grpc.NewClient(to.Address, grpc.WithTransportCredentials(creds))
	if err != nil {
		return nil, err
	}
	return &Link{conn: conn, token: token, now: time.Now, staleEvery: time.Second, heard: map[string]heard{}}, nil
}

// Close ends the link.
func (l *Link) Close() error { return l.conn.Close() }

func (l *Link) ctx(ctx context.Context) context.Context {
	if l.token == "" {
		return ctx
	}
	return metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+l.token)
}

// Reading: what the link says of one path at one moment (s-c1be9513 step C, B.1). A value with when it was taken (the
// datapoint's own time; its arrival when it has none) and when it was heard; or, with no value, why there is none
// (Absent): the absence is a reading too. Her world orders readings by Taken, never by Heard.
type Reading struct {
	Value  *kuksa.Value // nil when Absent
	Taken  time.Time
	Heard  time.Time
	Absent string // "": a value; else one of the reasons below
}

// Why a path has no value. Her rules see three of them (the port folds them): unsensed (UnknownPath: this car has no
// such sensor), stale (Stale, NoValue), silent (Denied, Disconnected).
const (
	NoValue      = "no_value"     // the broker has the path and no value of it yet
	Stale        = "stale"        // heard, and nothing again within Fresh
	Denied       = "denied"       // the token may not read it
	UnknownPath  = "unknown_path" // the broker has no such path
	Disconnected = "disconnected" // the stream broke, or could not be opened
)

// Listen subscribes to paths and keeps what is heard until ctx ends or the stream breaks (its error then). Each
// value heard is also handed to each, when it is not nil.
func (l *Link) Listen(ctx context.Context, paths []string, each func(path string, v *kuksa.Value)) error {
	return l.Readings(ctx, paths, func(path string, r Reading) {
		if r.Absent == "" && each != nil {
			each(path, r.Value)
		}
	})
}

// Readings subscribes to paths as Listen does and hands each every reading: a value as it comes, a path with no
// value as NoValue, one heard before and silent for longer than Fresh as Stale (once, until it is heard again), and
// when the stream ends with an error every path as Denied, UnknownPath or Disconnected by the broker's code. Nothing
// is said of a path whose reason is the same as the last one told. It ends when ctx ends or the stream breaks.
func (l *Link) Readings(ctx context.Context, paths []string, each func(path string, r Reading)) error {
	var tellMu sync.Mutex
	last := map[string]string{} // path → the reason last told ("": a value)
	tell := func(path string, r Reading) {
		tellMu.Lock()
		defer tellMu.Unlock()
		if r.Absent != "" && last[path] == r.Absent {
			return
		}
		last[path] = r.Absent
		if each != nil {
			each(path, r)
		}
	}
	gone := func(err error) error {
		why := Disconnected
		switch status.Code(err) {
		case codes.PermissionDenied, codes.Unauthenticated:
			why = Denied
		case codes.NotFound:
			why = UnknownPath
		}
		if ctx.Err() == nil {
			at := l.now()
			for _, p := range paths {
				tell(p, Reading{Heard: at, Taken: at, Absent: why})
			}
		}
		return err
	}
	sctx, stop := context.WithCancel(ctx)
	defer stop()
	desc := &grpc.StreamDesc{StreamName: "Subscribe", ServerStreams: true}
	s, err := l.conn.NewStream(l.ctx(sctx), desc, "/kuksa.val.v2.VAL/Subscribe")
	if err != nil {
		return gone(err)
	}
	if err := s.SendMsg(&kuksa.SubscribeRequest{SignalPaths: paths}); err != nil {
		return gone(err)
	}
	if err := s.CloseSend(); err != nil {
		return gone(err)
	}
	go func() { // a path heard before and silent past Fresh: stale
		tick := time.NewTicker(l.staleEvery)
		defer tick.Stop()
		for {
			select {
			case <-sctx.Done():
				return
			case <-tick.C:
			}
			now := l.now()
			l.mu.Lock()
			var old []string
			for _, p := range paths {
				if h, ok := l.heard[p]; ok && now.Sub(h.at) > Fresh {
					old = append(old, p)
				}
			}
			l.mu.Unlock()
			for _, p := range old {
				tell(p, Reading{Heard: now, Taken: now, Absent: Stale})
			}
		}
	}()
	for {
		var r kuksa.SubscribeResponse
		if err := s.RecvMsg(&r); err != nil {
			return gone(err)
		}
		at := l.now()
		for path, dp := range r.GetEntries() {
			v := dp.GetValue()
			if v == nil || v.GetTypedValue() == nil { // a path with no value yet
				tell(path, Reading{Heard: at, Taken: at, Absent: NoValue})
				continue
			}
			taken := at
			if ts := dp.GetTimestamp(); ts != nil && ts.IsValid() {
				taken = ts.AsTime()
			}
			l.mu.Lock()
			l.heard[path] = heard{v: v, at: at}
			l.mu.Unlock()
			tell(path, Reading{Value: v, Taken: taken, Heard: at})
		}
	}
}

// Value: what was last heard of path, while it is fresh; nil else.
func (l *Link) Value(path string) *kuksa.Value {
	l.mu.Lock()
	defer l.mu.Unlock()
	h, ok := l.heard[path]
	if !ok || l.now().Sub(h.at) > Fresh {
		return nil
	}
	return h.v
}

// Double: path's value as a number, while it is fresh.
func (l *Link) Double(path string) (float64, bool) {
	switch v := l.Value(path).GetTypedValue().(type) {
	case *kuksa.Value_Double:
		return v.Double, true
	case *kuksa.Value_Float:
		return float64(v.Float), true
	}
	return 0, false
}

// String: path's value as a string, while it is fresh.
func (l *Link) String(path string) (string, bool) {
	if v, ok := l.Value(path).GetTypedValue().(*kuksa.Value_String_); ok {
		return v.String_, true
	}
	return "", false
}

// PublishString publishes a provider's string value of path.
func (l *Link) PublishString(ctx context.Context, path, value string) error {
	req := &kuksa.PublishValueRequest{
		SignalId:  &kuksa.SignalID{Signal: &kuksa.SignalID_Path{Path: path}},
		DataPoint: &kuksa.Datapoint{Value: &kuksa.Value{TypedValue: &kuksa.Value_String_{String_: value}}},
	}
	return l.conn.Invoke(l.ctx(ctx), "/kuksa.val.v2.VAL/PublishValue", req, &kuksa.PublishValueResponse{})
}
