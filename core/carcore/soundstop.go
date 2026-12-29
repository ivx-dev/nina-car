package carcore

import (
	"context"
	"errors"

	"github.com/nina-ai-dev/nina-car/core/carcore/port"
	"github.com/nina-ai-dev/nina-car/core/carcore/sound"
)

// soundStopName: her tool that stops whatever plays in the car, any player's (#36, the owner, 29 Dec: "stop video" over a
// film, and she had only the radio's own stop).
const soundStopName = "sound_stop"

// Her words, as the tool answers her.
const (
	soundStopped   = "Done: what was playing has stopped (a film is paused; the person plays it again by hand or by asking). Say so in a few words."
	soundNothing   = "Nothing was playing: there was nothing to stop. Say so in a few words."
	soundCannot    = "Not done: this car's audio service cannot stop what plays yet. Say so; for the radio use its own stop."
	soundUnreached = "Not done: the car's audio service did not answer. Say that it could not be stopped just now."
)

// errNoTurn: the car has no connection of hers to the audio service (neither its sound nor her voice's turn).
var errNoTurn = errors.New("no connection of hers to the audio service")

// soundStop: the tool. end asks ivx-audiod's EndMedia on the connection of her turns (sound.Sound's or
// sound.VoiceTurn's, never one beside it): what the media role plays ends for good. A call, navigation's guidance and
// her own voice are not touched: they are not of that role. It waits sound.EndWait at most.
func soundStop(end func(ctx context.Context) (int, error), log func(string, map[string]any)) port.VoiceTool {
	return port.VoiceTool{Name: soundStopName,
		Description: "Stop whatever plays in the car: the radio, a video, music, any player. It does not touch a phone call, " +
			"navigation's guidance or your own voice. Use it when the person asks you to stop, pause or silence what is " +
			"playing (stop the music, stop the video, stop it, quiet), or says only stop while something plays.",
		Parameters: map[string]any{"type": "object", "properties": map[string]any{}},
		Call: func(ctx context.Context, _ map[string]any) (string, string) {
			ctx, cancel := context.WithTimeout(ctx, sound.EndWait)
			defer cancel()
			n, err := end(ctx)
			if log != nil {
				data := map[string]any{"ended": n}
				if err != nil {
					data["error"] = err.Error()
				}
				log("sound_stop", data)
			}
			switch {
			case errors.Is(err, sound.ErrNoEndMedia):
				return "failed", soundCannot
			case err != nil:
				return "failed", soundUnreached
			case n == 0:
				return "done", soundNothing
			}
			return "done", soundStopped
		},
	}
}
