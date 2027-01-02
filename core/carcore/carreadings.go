package carcore

// What her world reads of the car (s-c1be9513 step C, B.2): the table of her rules' package (readings.File, under
// their ontology) names the paths, the fold makes her world's events of what changed, and her world keeps them
// (cabinworld). Her core reads the levels through the table's carriers and the rest each question (core.Config's
// Carriers and HostReadings). No table in the package: none of it, and her log says so (readings_none).

import (
	"context"
	"sync"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"

	"github.com/nina-ai-dev/nina-car/core/carcore/readings"
	"github.com/nina-ai-dev/nina-car/core/carcore/vss"
)

// takeReadings puts an event of the fold into her world, and tells her rules the edges it owes them: the readings that
// moved with it, once (cabinworld Moved). Her log has why one was not taken, never what it said.
func takeReadings(apply func(sw.Event) (sw.Out, error), moved func() []string, tell func(...string) ([]string, error), log func(string, map[string]any)) func(sw.Event) {
	return func(ev sw.Event) {
		if _, err := apply(ev); err != nil {
			log("reading_refused", map[string]any{"of": ev.ID, "err": err.Error()})
			return
		}
		if edges := moved(); len(edges) > 0 {
			if _, err := tell(edges...); err != nil {
				log("reading_untold", map[string]any{"of": ev.ID, "edges": len(edges), "err": err.Error()})
			}
		}
	}
}

// hearReadings reads the table's paths from the Databroker until ctx ends, again after each break, and puts what
// changed into her world (APPLY). A broker that cannot be reached is every path disconnected: her world says the
// qualities are silent, never what they were. Her log has whether she hears, how many paths, and why not: never a
// value, and never the broker's words (they may name where it is).
//
// A broker refuses a subscription whole for one path it does not know or her token may not read. So a refused one is
// asked again in two halves, until the path that is refused stands alone: that one has no value (why: denied, or this
// car has no such signal), the others are heard. Without it a table that grew by a path would leave her deaf to all of
// it in a car whose token is older than her rules, and in every car that lacks one signal.
// FOLD is made by the caller at her start (its Heard is what her context is told of the car: carsays.go).
func hearReadings(ctx context.Context, to vss.To, t *readings.Table, fold *readings.Fold, apply func(sw.Event), log func(kind string, data map[string]any)) {
	paths := t.Paths()
	var one sync.Mutex // what a reading changed is in her world before the next is taken, whichever stream it came on
	each := func(path string, r vss.Reading) {
		one.Lock()
		defer one.Unlock()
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
	hear(ctx, link.Readings, paths, each, log)
}

// readingsAgain: how long after a break a subscription is asked for again; refusedAgain: after a refusal of one path
// (a token is laid anew, a signal is added: neither while somebody waits for it). (Variables for her tests alone.)
var readingsAgain, refusedAgain = 2 * time.Second, time.Minute

// hear keeps one subscription of PATHS until ctx ends, or two of its halves from a refusal on.
func hear(ctx context.Context, subscribe func(context.Context, []string, func(string, vss.Reading)) error, paths []string,
	each func(string, vss.Reading), log func(kind string, data map[string]any)) {
	for ctx.Err() == nil {
		log("readings_link", map[string]any{"asks": true, "paths": len(paths)})
		err := subscribe(ctx, paths, func(p string, r vss.Reading) { // at its end every path is told absent, with why
			if len(paths) > 1 && (r.Absent == vss.Denied || r.Absent == vss.UnknownPath) {
				return // one of them, not each: asked again below
			}
			each(p, r)
		})
		if ctx.Err() != nil {
			return
		}
		why, again := "ended", readingsAgain
		if err != nil {
			why = status.Code(err).String() // never its words: they may name the broker
		}
		row := map[string]any{"hears": false, "paths": len(paths), "why": why}
		switch status.Code(err) {
		case codes.PermissionDenied, codes.Unauthenticated, codes.NotFound, codes.InvalidArgument:
			if len(paths) > 1 {
				log("readings_link", row)
				var halves sync.WaitGroup
				for _, h := range [][]string{paths[:len(paths)/2], paths[len(paths)/2:]} {
					halves.Add(1)
					go func() { defer halves.Done(); hear(ctx, subscribe, h, each, log) }()
				}
				halves.Wait()
				return
			}
			row["path"], again = paths[0], refusedAgain
		}
		log("readings_link", row)
		select {
		case <-ctx.Done():
		case <-time.After(again):
		}
	}
}
