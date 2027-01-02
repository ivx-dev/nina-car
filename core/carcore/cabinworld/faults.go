package cabinworld

// What the car reports as wrong with its systems (package faults), kept as the car's own variables beside its readings:
// which reports are open and what each means for the drive, and whether a drive is under way. So a start of her process
// brings them back from her world's snapshot and log, and neither a report nor a drive begins anew with it. The log has a
// system and a code (Source.Ref), and nothing else of the car.

import (
	"fmt"
	"slices"
	"strings"

	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"

	"github.com/nina-ai-dev/nina-car/core/carcore/faults"
)

const (
	faultVar  = "fault:"        // + the system: what it means for the drive, or over (cleared on this drive)
	silentVar = "fault_silent:" // + the system: its source is not heard
	driveVar  = "drive"
	none      = "none" // neither open nor cleared on this drive
)

// fault: an event of package faults. The world's lock is held.
func (d *Domain) fault(ev sw.Event) error {
	set := func(name string, values []string, v string, src sw.Source) error {
		if !slices.Contains(values, v) {
			return fmt.Errorf("cabin: %s %s: %q is none of %s", ev.Kind, ev.Var, v, strings.Join(values, ", "))
		}
		if d.W.Var(Car, name) == nil {
			d.W.Declare(Car, name, sw.VCat, values, nil)
		}
		d.W.SetCat(Car, name, sw.Belief{v: 1}, src, ev.At)
		return nil
	}
	switch {
	case ev.ID == faults.OfDrive:
		return set(driveVar, []string{faults.On, faults.Over}, ev.Value, sw.Source{Kind: "sensor"})
	case ev.ID == faults.OfReport && ev.Var != "":
		origin, _ := ev.Attrs["origin"].(string)
		silent, _ := ev.Attrs["silent"].(bool)
		v := ev.Value
		if v == "" {
			v = none
		}
		if err := set(faultVar+ev.Var, append(faults.Values(), none), v, sw.Source{Kind: "sensor", Who: origin, Ref: ev.Ref}); err != nil {
			return err
		}
		return set(silentVar+ev.Var, []string{"yes", "no"}, map[bool]string{true: "yes", false: "no"}[silent], sw.Source{Kind: "sensor"})
	}
	return fmt.Errorf("cabin: a %s of %q", ev.Kind, ev.ID)
}

// Faults: the reports that are open or were cleared on this drive, and whether a drive is under way (faults.New).
func (d *Domain) Faults() (kept []faults.Kept, drive string) {
	d.W.Lock()
	defer d.W.Unlock()
	e := d.W.Entries[Car]
	if e == nil {
		return nil, ""
	}
	for _, name := range sorted(e.Vars) {
		v := e.Vars[name]
		top, _ := v.Top()
		if name == driveVar {
			drive = top
		}
		if s, is := strings.CutPrefix(name, faultVar); is && top != none {
			k := faults.Kept{System: s, Drive: top, Code: v.Src.Ref, Origin: v.Src.Who}
			if q := e.Vars[silentVar+s]; q != nil {
				w, _ := q.Top()
				k.Silent = w == "yes"
			}
			kept = append(kept, k)
		}
	}
	return kept, drive
}
