package sound

import "context"

// VoiceTurn is her voice's turn on ivx-audiod's port alone, for a dialogue that plays her voice through its own device
// (her core's -audio): no microphone and no playing here. The service keeps her stream muted until her unit has the
// turn (ivx-hmi audiod/README.md), so it is wanted while she speaks or is about to; the music goes down meanwhile.
type VoiceTurn struct{ t *turn }

// NewVoiceTurn: on the service's socket path; log takes what the service refused or why it cannot be reached.
func NewVoiceTurn(path string, log func(kind string, data map[string]any)) *VoiceTurn {
	return &VoiceTurn{t: &turn{path: path, log: log, wake: make(chan struct{}, 1)}}
}

// Run keeps the connection until ctx ends, and connects again when it is lost.
func (v *VoiceTurn) Run(ctx context.Context) { v.t.run(ctx) }

// Want: her voice wants the turn now, or gives it back.
func (v *VoiceTurn) Want(on bool) { v.t.want(on) }

// Has: the service has given her the turn.
func (v *VoiceTurn) Has() bool {
	v.t.mu.Lock()
	defer v.t.mu.Unlock()
	if v.t.hers == nil {
		return false
	}
	select {
	case <-v.t.hers:
		return true
	default:
		return false
	}
}
