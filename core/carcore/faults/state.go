package faults

import (
	"encoding/json"
	"fmt"
)

// What a report means for the drive and when it is told, in the contract's words, the gravest last.
var (
	drives  = []string{"on", "unknown", "carefully", "stop"}
	weights = []string{"note", "parked", "now"}
)

// The diagnostics plugin's words (system.diagnostics, as its messages come here: port.Agent.StateOf). What it does not
// know of a code is taken on the side to err on: whether to drive on is the contract's `unknown`, and when to tell it is
// "when the car stands" (the plugin lists such a one before a mere note, "it may be anything").
var (
	driveOf = map[string]string{"DIAG_DRIVE_ON": "on", "DIAG_DRIVE_CAREFULLY": "carefully", "DIAG_STOP_SAFELY": "stop"}
	whenOf  = map[string]string{"DIAG_NOTE": "note", "DIAG_WHEN_PARKED": "parked", "DIAG_NOW": "now"}
)

const (
	notHeard  = "DIAG_NOT_HEARD"
	thisUnit  = "DIAG_THIS_UNIT" // the screen's own software: never a fault of the car
	stored    = "DIAG_STORED"    // over, and only remembered
	lastHeard = "DIAG_LAST_HEARD"
)

// Fault is one code the plugin reports now.
type Fault struct {
	Code, Title    string
	Origin, System string
	Weight, Drive  string // the contract's words
	Last           bool   // it was so when it was last heard, and nobody can say now
}

// State is the plugin's state as far as it is read here.
type State struct {
	Faults []Fault
	silent map[string]bool // by origin: that source is not heard
	short  bool            // it has more than it lists: what is not on the list may still be there
}

// Decode reads the plugin's state. The system is its field `part` (DiagnosticsFault field 12, string, at most 24
// bytes), read by its name through the plugin's own messages; a plugin that has no such field yet, or a word the
// contract does not have: the contract's unknown.
func Decode(b []byte, c *Contract) (*State, error) {
	var m struct {
		Car        string
		CarSignals string `json:"car_signals"`
		More       uint32
		Fault      []struct{ Code, Origin, Status, Title, Weight, Drive, Part string }
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("the state of the car's faults: %w", err)
	}
	unheard := func(s string) bool { return s == "" || s == notHeard }
	s := &State{short: m.More > 0, silent: map[string]bool{"DIAG_CAR": unheard(m.Car), "DIAG_SIGNAL": unheard(m.CarSignals)}}
	for _, f := range m.Fault {
		if f.Origin == thisUnit || f.Status == stored || f.Code == "" {
			continue
		}
		one := Fault{Code: f.Code, Title: f.Title, Origin: f.Origin, System: c.System(f.Part), Drive: driveOf[f.Drive], Weight: whenOf[f.Weight],
			Last: f.Status == lastHeard}
		if one.Drive == "" {
			one.Drive = "unknown"
		}
		if one.Weight == "" {
			one.Weight = "parked"
		}
		s.Faults = append(s.Faults, one)
	}
	return s, nil
}
