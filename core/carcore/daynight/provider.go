package daynight

import (
	"context"
	"time"
)

// Every: how often the provider publishes. Again and again, not only at a change: whoever listens takes a value only
// when it was published while it listened, for five seconds (ivx-hmi vehicle/README, the link's rule).
const Every = 2 * time.Second

// AreaEvery: how often the observer's area is asked while there is no fix (the area is a cell of a tenth of a degree;
// it does not change faster).
const AreaEvery = time.Minute

// Sources: what the provider reads and where it publishes. Fix and Area say Place{} when they know of none.
type Sources struct {
	Fix     func() Place                    // the car's own fix, while it is fresh
	Area    func(ctx context.Context) Place // the Vehicle Observer's area cell, asked
	Publish func(ctx context.Context, m Mode) error
	Changed func(m Mode)    // a change of day and night, to be logged; never a position
	Failed  func(err error) // a publish that failed (the Databroker away): logged, and tried again at the next tick
	Now     func() time.Time
}

// Run publishes DayNightMode every Every until ctx ends: from the fix, else the area (asked at most every
// AreaEvery), else the last value, and night before any.
func Run(ctx context.Context, s Sources, tick <-chan time.Time) {
	var j Judge
	var area Place
	var asked time.Time
	last := j.Now()
	for {
		now := s.Now()
		fix := s.Fix()
		if !fix.Valid() && (asked.IsZero() || now.Sub(asked) >= AreaEvery) {
			area, asked = s.Area(ctx), now
		}
		m, _ := j.Next(now, fix, area)
		if m != last {
			last = m
			s.Changed(m)
		}
		if err := s.Publish(ctx, m); err != nil {
			s.Failed(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick:
		}
	}
}
