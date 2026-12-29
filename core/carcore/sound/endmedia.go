package sound

import (
	"context"
	"errors"
	"time"
)

// ErrNoEndMedia: the audio service does not know EndMedia (an image older than ivx-hmi's audiod with it).
var ErrNoEndMedia = errors.New("the audio service cannot end what plays")

// errNoTurn: she has no connection to the audio service (no -audio-port).
var errNoTurn = errors.New("no connection to the audio service")

// EndMedia asks ivx-audiod to end what the media role plays, for good (ivx-hmi audiod/README.md, EndMedia: the radio
// stops, a film pauses until a person plays it again; a call, guidance and her own voice are untouched), on the
// connection of her turns. How many ended: 0, nothing played.
func (s *Sound) EndMedia(ctx context.Context) (int, error) {
	if s == nil || s.turn == nil {
		return 0, errNoTurn
	}
	return s.turn.endMedia(ctx)
}

// EndMedia: as Sound's, on the connection of her voice's turns (-audio).
func (v *VoiceTurn) EndMedia(ctx context.Context) (int, error) {
	if v == nil || v.t == nil {
		return 0, errNoTurn
	}
	return v.t.endMedia(ctx)
}

// EndWait: how long a stop waits for its answer, her connection's making again included (run tries again after 2 s).
const EndWait = 5 * time.Second
