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
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"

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
	return &Link{conn: conn, token: token, now: time.Now, heard: map[string]heard{}}, nil
}

// Close ends the link.
func (l *Link) Close() error { return l.conn.Close() }

func (l *Link) ctx(ctx context.Context) context.Context {
	if l.token == "" {
		return ctx
	}
	return metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+l.token)
}

// Listen subscribes to paths and keeps what is heard until ctx ends or the stream breaks (its error then). Each
// value heard is also handed to each, when it is not nil.
func (l *Link) Listen(ctx context.Context, paths []string, each func(path string, v *kuksa.Value)) error {
	desc := &grpc.StreamDesc{StreamName: "Subscribe", ServerStreams: true}
	s, err := l.conn.NewStream(l.ctx(ctx), desc, "/kuksa.val.v2.VAL/Subscribe")
	if err != nil {
		return err
	}
	if err := s.SendMsg(&kuksa.SubscribeRequest{SignalPaths: paths}); err != nil {
		return err
	}
	if err := s.CloseSend(); err != nil {
		return err
	}
	for {
		var r kuksa.SubscribeResponse
		if err := s.RecvMsg(&r); err != nil {
			return err
		}
		at := l.now()
		for path, dp := range r.GetEntries() {
			v := dp.GetValue()
			if v == nil || v.GetTypedValue() == nil { // a path with no value yet
				continue
			}
			l.mu.Lock()
			l.heard[path] = heard{v: v, at: at}
			l.mu.Unlock()
			if each != nil {
				each(path, v)
			}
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
