//go:build grpc

package carcore

import (
	"context"
	"strings"
	"testing"
)

// EVERY WHY HAS ITS WORDS (micwords.go): each refusal of the audio service (ivx-hmi audio/Capture.h, Refusal: the
// list is copied here, and a name added there and not here still gets the general sentence) and each why of her own
// (sound/capture.go). She says nothing when she hears, when the person switched her microphone off, in the second
// in which she has just asked, and for her own release; for everything else a whole sentence in the first person that
// says that she cannot hear, that she is not listening, or that she is trying again.
func TestEveryWhySheIsDeafHasItsWords(t *testing.T) {
	theirs := []string{"UnknownApp", "NotAllowed", "Muted", "NoDevice", "InCall", "NoCall", "InUse", "NotActivated", "NotReady",
		"TakenByCall", "TakenByMute", "DeviceGone", "OwnerGone", "Released", "Failed"}
	hers := []string{"Off", "NoService", "ServiceAway", "Asked", "NoAnswer", "NoRoute", noWakeWord}
	silent := map[string]bool{"Off": true, "Asked": true, "Released": true}
	for _, why := range append(theirs, append(hers, "InvalidValue", "SomethingNew", "")...) {
		w := deafWords(false, why)
		if silent[why] {
			if w != "" {
				t.Errorf("%s: nothing is to be said, and she says %q", why, w)
			}
			continue
		}
		if w == "" || !strings.HasSuffix(w, ".") || !(strings.Contains(w, "can't hear you") || strings.Contains(w, "listen") || strings.Contains(w, "trying again")) {
			t.Errorf("%s: her words %q", why, w)
		}
		if deafWords(true, why) != "" {
			t.Errorf("%s: she hears, and says %q", why, deafWords(true, why))
		}
	}
	for _, why := range []string{"NoCall", "OwnerGone", "NoRoute", "InvalidValue", "SomethingNew", ""} { // none of them is hers to meet, or to word
		if w := deafWords(false, why); w != micUnknown {
			t.Errorf("%s: %q, not the general sentence", why, w)
		}
	}
	for why, w := range micWords { // neither a tap nor her name reaches her in any of these states
		if l := strings.ToLower(w); strings.Contains(l, "tap") || strings.Contains(l, "my name") {
			t.Errorf("%s: %q asks for what does not mend it", why, w)
		}
	}
	for why, want := range map[string]string{"TakenByCall": "A call is on, so I am not listening.", "InCall": "A call is on, so I am not listening.",
		"TakenByMute": "The car's microphone was muted, so I stopped listening.", "NotActivated": "I am not listening."} { // the owner's
		if w := deafWords(false, why); w != want {
			t.Errorf("%s: %q, want %q", why, w, want)
		}
	}
}

// HER STATUS SAYS IT, AND STOPS SAYING IT: what her ears tell of her microphone (sound.Config.Heard) is her status's
// "deaf" on her panel's wire, in her words; hearing again, or switched off, it is gone. CONTROL: a car where nothing
// is told of it (every car today: -audio-capture off): the field is empty.
func TestHerStatusSaysWhySheIsDeaf(t *testing.T) {
	car, c := started(t, startHome(t), socket(t))
	deaf := func() string {
		t.Helper()
		st, err := c.GetState(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return st.GetStatus().GetDeaf()
	}
	if w := deaf(); w != "" {
		t.Fatalf("CONTROL: nothing was told of her microphone, and her status says %q", w)
	}
	car.heard(false, "TakenByCall")
	if w := deaf(); w != "A call is on, so I am not listening." {
		t.Fatalf("taken for a call: her status says %q", w)
	}
	car.heard(false, "InvalidValue")
	if w := deaf(); w != micUnknown {
		t.Fatalf("a refusal she has no words for: her status says %q", w)
	}
	car.heard(true, "")
	if w := deaf(); w != "" {
		t.Fatalf("she hears again, and her status says %q", w)
	}
	car.heard(false, "Muted")
	car.heard(false, "Off")
	if w := deaf(); w != "" {
		t.Fatalf("switched off by the person, and her status says %q", w)
	}
}
