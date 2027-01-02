// Package faults is what the car reports as wrong with its systems, as her rules are told it: one open report for a
// system, whatever number of codes stands behind it, and only what changed.
//
// What may be told, over which systems and after which spans is the contract's (interfaces/car/car_faults.yaml of her
// ontology's repository), read as it is and never copied into code: no system is named here, and neither span is.
// A source's own word for a system that the contract does not have is the contract's `unknown`.
//
// World (world.go) turns the diagnostics plugin's state (state.go) into the contract's atoms. What stands open is her
// semantic world's (cabinworld keeps the events), so a start of her process is no new report and no new drive. Its
// log has systems and codes: never the vehicle's identification, a place or a sensor's value, of which nothing is read.
package faults

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// File is the contract's name beside her ontology in her rules' package (domains/).
const File = "contracts/" + Name + ".yaml"

// Name is the contract's own.
const Name = "car_faults"

// Source is the same file in the repository of her ontology (nina-narratives).
const Source = "interfaces/car/car_faults.yaml"

// Contract is what the host's half needs of the file.
type Contract struct {
	Family         []string // the systems, in the contract's order
	Unknown        string   // the one for a word that is none of them
	Stands, Absent time.Duration
}

// told: the atoms this package tells, each with the number of its arguments: the contract gives every one of them.
var told = map[string]int{"fault_came": 3, "fault_back": 1, "fault_worse": 2, "fault_cleared": 1, "fault_silent": 1, "fault_check": 1}

var (
	word = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	pred = regexp.MustCompile(`([a-z_]+)\(([^)]*)\)`)
)

// Read reads the contract at PATH and refuses one that her host cannot keep to.
func Read(path string) (*Contract, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f struct {
		Ports struct {
			Report struct {
				Gives   string   `yaml:"gives"`
				Family  []string `yaml:"family"`
				Unknown string   `yaml:"unknown"`
			} `yaml:"fault_report"`
		} `yaml:"ports"`
		Spans struct {
			Stands float64 `yaml:"stands_s"`
			Absent float64 `yaml:"absent_s"`
		} `yaml:"spans"`
	}
	if err := yaml.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	r := f.Ports.Report
	var why []string
	for _, s := range r.Family {
		if !word.MatchString(s) {
			why = append(why, fmt.Sprintf("the system %q is no word", s))
		}
	}
	if !slices.Contains(r.Family, r.Unknown) {
		why = append(why, fmt.Sprintf("its unknown %q is none of its family", r.Unknown))
	}
	if f.Spans.Stands <= 0 || f.Spans.Absent <= 0 {
		why = append(why, "spans.stands_s and spans.absent_s: both, in seconds")
	}
	gives := map[string]int{}
	for _, m := range pred.FindAllStringSubmatch(r.Gives, -1) {
		gives[m[1]] = len(strings.Split(m[2], ","))
	}
	for p, n := range told {
		if gives[p] != n {
			why = append(why, fmt.Sprintf("it does not give %s with %d arguments", p, n))
		}
	}
	if len(why) > 0 {
		slices.Sort(why)
		return nil, fmt.Errorf("%s: %s", path, strings.Join(why, "; "))
	}
	seconds := func(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }
	return &Contract{Family: r.Family, Unknown: r.Unknown, Stands: seconds(f.Spans.Stands), Absent: seconds(f.Spans.Absent)}, nil
}

// System: a source's word as a system of the contract.
func (c *Contract) System(s string) string {
	if slices.Contains(c.Family, s) {
		return s
	}
	return c.Unknown
}
