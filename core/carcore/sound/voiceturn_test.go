package sound

import (
	"context"
	"strings"
	"testing"
)

// Her own dialogue plays her voice (-audio): the turn alone is asked on the service's port, nothing of a microphone.
func TestHerVoiceTurnAloneIsAskedAndGivenBack(t *testing.T) {
	a := serve(t, "None")
	v := NewVoiceTurn(a.l.Addr().String(), func(string, map[string]any) {})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go v.Run(ctx)
	until(t, "registered", func() bool { return a.seen() == "RegisterStream:" })
	if v.Has() {
		t.Fatal("the turn before it was wanted")
	}
	v.Want(true)
	until(t, "her turn asked for and given", func() bool {
		return strings.HasSuffix(a.seen(), "RequestFocus:GAIN_TRANSIENT_MAY_DUCK") && v.Has()
	})
	v.Want(false)
	until(t, "her turn given back", func() bool { return strings.HasSuffix(a.seen(), "ReleaseFocus:1") && !v.Has() })
	if strings.Contains(a.seen(), "Capture") {
		t.Error("her microphone was asked for:", a.seen())
	}
	v.Want(true)
	until(t, "asked again", func() bool { return strings.HasSuffix(a.seen(), "RequestFocus:GAIN_TRANSIENT_MAY_DUCK") && v.Has() })
}
