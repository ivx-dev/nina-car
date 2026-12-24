package carworld

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/metis-lang-dev/metis-runtime/pkg/ontolink"
	core "github.com/nina-ai-dev/nina-core/core"
)

// Load loads one judging package from its built folder (host.yaml with judges:, image/) into her core, and answers
// its readings from her own process: of the atoms it declares, those that hold in one snapshot of the car's world. It has no plugin and no delegate: nothing of it runs but its rules.
//
// It is refused, by name, when it judges nothing, and when it declares an atom her host cannot tell. A judge refused
// shuts its classes (her core's rule): no deed of them is done until one is loaded.
//
// Her log has nothing of a seat from it: its readings are discreet (her core logs that they were answered), and the
// row of her own (car_readings) has the car's state, the sources and how old their answers are.
//
// sum: the checksum the package must have. "": its own, which is a test build's only (carcore's BenchJudges).
func Load(k *core.Core, w *World, logf func(kind string, data map[string]any), dir, sum string) (name string, err error) {
	var image struct {
		Name string `json:"name"`
	}
	raw, err := os.ReadFile(filepath.Join(dir, "image", "image.json"))
	if err == nil {
		err = json.Unmarshal(raw, &image)
	}
	if err != nil || image.Name == "" {
		return "", fmt.Errorf("%s: no built package of rules (image/image.json): %v", dir, err)
	}
	name = image.Name
	pkg := ontolink.Package{Name: name, Dir: dir, Image: filepath.Join(dir, "image"), SHA256: sum}
	if sum == "" {
		if pkg.SHA256, err = ontolink.Digest(pkg); err != nil {
			return name, fmt.Errorf("%s: %w", name, err)
		}
	}
	var sets map[string][][]string
	return name, k.LoadPackage(core.PluginPackage{Plugin: name, Pkg: pkg, Discreet: true,
		Check: func(b *ontolink.Bridge) error {
			if j, _ := core.ReadJudges(dir); j == nil {
				return fmt.Errorf("it judges nothing (no judges: in its host.yaml)")
			}
			if b.Readings == nil {
				return fmt.Errorf("it asks nothing of the car's world (no readings: in its host.yaml)")
			}
			sets = map[string][][]string{}
			for _, verb := range append(slices.Collect(maps.Keys(b.Readings.Verbs)), slices.Collect(maps.Keys(b.Readings.Families))...) {
				for _, atom := range b.Readings.Asked(verb) {
					if !Tells(atom) {
						return fmt.Errorf("%s reads '%s', which her host cannot tell of the car", verb, atom)
					}
				}
				sets[verb] = [][]string{b.Readings.Asked(verb)}
			}
			return nil
		},
		Read: func(_ context.Context, _ string, args map[string]any) (string, error) {
			verb, _ := args["verb"].(string)
			frame, _ := args["frame"].(map[string]any)
			s := w.Snapshot(frame)
			logf("car_readings", map[string]any{"judge": name, "verb": verb, "car": s.Car.State, "car_source": s.Car.Source,
				"car_age_ms": s.Car.Age.Milliseconds(), "cabin_source": s.Cabin.Source, "cabin_answers": s.Cabin.Answers,
				"cabin_age_ms": s.Cabin.Age.Milliseconds()})
			out, err := json.Marshal(map[string]any{"atoms": s.Answer(sets[verb])})
			return string(out), err
		}})
}
