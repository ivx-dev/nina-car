package carcore

// What her world reads of the car (s-c1be9513 step C, B.2): the table of her rules' package (readings.File, under
// their ontology) names the paths, the fold makes her world's events of what changed, and her world keeps them
// (cabinworld). Her core reads the levels through the table's carriers and the rest each question (core.Config's
// Carriers and HostReadings). No table in the package: none of it, and her log says so (readings_none).

import (
	"context"
	"time"

	"google.golang.org/grpc/status"

	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"

	"github.com/nina-ai-dev/nina-car/core/carcore/readings"
	"github.com/nina-ai-dev/nina-car/core/carcore/vss"
)

// hearReadings reads the table's paths from the Databroker until ctx ends, again after each break, and puts what
// changed into her world (APPLY). A broker that cannot be reached is every path disconnected: her world says the
// qualities are silent, never what they were. Her log has whether she hears, how many paths, and why not: never a
// value, and never the broker's words (they may name where it is).
// FOLD is made by the caller at her start (its Heard is what her context is told of the car: carsays.go).
func hearReadings(ctx context.Context, to vss.To, t *readings.Table, fold *readings.Fold, apply func(sw.Event), log func(kind string, data map[string]any)) {
	paths := t.Paths()
	each := func(path string, r vss.Reading) {
		for _, ev := range fold.Take(path, r) {
			apply(ev)
		}
	}
	silent := func() {
		for _, p := range paths {
			each(p, vss.Reading{Absent: vss.Disconnected, Heard: time.Now()})
		}
	}
	link, err := vss.Dial(to)
	if err != nil {
		log("readings_link", map[string]any{"hears": false, "paths": len(paths), "why": status.Code(err).String()})
		silent()
		return
	}
	defer link.Close()
	for ctx.Err() == nil {
		log("readings_link", map[string]any{"asks": true, "paths": len(paths)})
		err := link.Readings(ctx, paths, each) // at its end every path is told absent, with why
		if ctx.Err() != nil {
			return
		}
		why := "ended"
		if err != nil {
			why = status.Code(err).String() // never its words: they may name the broker
		}
		log("readings_link", map[string]any{"hears": false, "paths": len(paths), "why": why})
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
		}
	}
}
