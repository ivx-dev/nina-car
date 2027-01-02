package carcore

import (
	"strings"
	"testing"
)

// A grave word doesn't free the talk that is still waiting for a calm road.
func TestAWarningWaitsForItsOwnWeight(t *testing.T) {
	for _, end := range []string{"calm", "over", "restart"} {
		t.Run(end, func(t *testing.T) {
			f, said := faultUnit(t)
			f.concluded("fault_says(sail,first_warning,on) word_waits(talk)")
			f.concluded("fault_says(rudder,worse,stop) word_goes(grave)")
			if len(*said) != 1 || !strings.HasPrefix((*said)[0], "urgent faults rudder:") {
				t.Fatalf("while busy: %v", *said)
			}
			*said = nil
			switch end {
			case "over":
				f.concluded("fault_closed(sail)")
			case "restart":
				f, said = faultUnit(t)
			}
			f.concluded("word_back(question)")
			if len(*said) > 0 {
				t.Fatal(*said)
			}
			f.concluded("word_back(talk)")
			f.concluded("word_back(talk)")
			if end == "calm" {
				if len(*said) != 1 || !strings.HasPrefix((*said)[0], "important+asleep faults sail:") {
					t.Error(*said)
				}
			} else if len(*said) > 0 {
				t.Error(*said)
			}
		})
	}
}
