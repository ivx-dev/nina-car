package carcore

// HER WORDS FOR WHY SHE DOES NOT HEAR, ALL IN THIS ONE PLACE. With -audio-capture (off in every image) her
// microphone reaches her only while the car's audio service has granted her a route (sound/capture.go); whenever it
// has not, though the person has her microphone switched on, her status says why in these words (her panel's Status
// field "deaf"; nothing draws it yet). The owner has agreed to them, 25 December 2026 (s-fd30baf8): nobody words one
// elsewhere.
//
// The key is the why of sound_capture in her log: the audio service's own word (ivx-hmi audio/Capture.h, Refusal),
// or one of hers (sound/capture.go). No sentence says "Tap me" before a tap on her is told to the audio service as a
// turning to her (ivx-hmi's, not built yet). None says "Say my name" either: in every one of these states no sound
// reaches her, her name neither.

const (
	micCall    = "A call is on, so I am not listening."
	micUnknown = "The car has not given me its microphone, so I can't hear you."
)

var micWords = map[string]string{
	// taken from her while she was listening
	"TakenByCall": micCall,
	"TakenByMute": "The car's microphone was muted, so I stopped listening.",
	"DeviceGone":  "The car's microphone is gone, so I can't hear you.",
	// she cannot hear her name by herself, so her microphone stays closed (wake.go)
	noWakeWord: "My wake word does not work in this car, so I am not listening.",
	// refused when she asked
	"InCall":       micCall,
	"Muted":        "The car's microphone is muted, so I can't hear you.",
	"NoDevice":     "The car has no microphone I can use, so I can't hear you.",
	"InUse":        "The car's microphone is in use, so I can't hear you.",
	"NotActivated": "I am not listening.",
	"NotAllowed":   "The car does not let me use its microphone, so I can't hear you.",
	"UnknownApp":   "The car does not let me use its microphone, so I can't hear you.",
	// what she asks for once more by herself
	"NotReady": "The car's microphone is not ready for me yet. I am trying again.",
	"Failed":   "The car's microphone did not open for me. I am trying again.",
	// nobody to ask, or no answer
	"NoAnswer":    "The car's sound system does not answer, so I can't hear you.",
	"ServiceAway": "The car's sound system does not answer, so I can't hear you.",
	"NoService":   "The car's sound system does not answer, so I can't hear you.",
	// nothing to say: the person switched her microphone off; she has asked just now; her own release
	"Off":      "",
	"Asked":    "",
	"Released": "",
}

// deafWords: her words for why she does not hear; "" when she does, and when there is nothing to say. A why she has
// no words for (a refusal the audio service has and she has never heard of; today's ivx-audiod, which does not know
// the request: InvalidValue) gets the general sentence, never silence: she is deaf, and a person is told.
func deafWords(hearing bool, why string) string {
	if hearing {
		return ""
	}
	if w, ok := micWords[why]; ok {
		return w
	}
	return micUnknown
}

// heard: what is so of her microphone, from her ears (sound.Config.Heard): her status says why she does not hear.
func (c *Car) heard(hearing bool, why string) { c.D.Deaf(deafWords(hearing, why)) }
