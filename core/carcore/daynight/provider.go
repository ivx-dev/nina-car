package daynight

import (
	"context"
	"time"
)

// Every: how often the provider publishes. Again and again, not only at a change: whoever listens takes a value only
// when it was published while it listened, for five seconds (ivx-hmi vehicle/README, the link's rule).
const Every = 2 * time.Second

// AreaEvery: how often the observer's area is asked (a cell of a tenth of a degree: it does not change faster); AreaAgain:
// how often while it has none (it may start after this program).
const (
	AreaEvery = time.Minute
	AreaAgain = 10 * time.Second
)

// Sources: what the provider reads and where it publishes. Area says Place{} when it knows of none. No exact place: that is
// the navigation's alone.
type Sources struct {
	Area    func(ctx context.Context) Place // the Vehicle Observer's area cell, asked
	Publish func(ctx context.Context, m Mode) error
	Changed func(m Mode)    // a change of day and night, to be logged; never a position
	Failed  func(err error) // a publish that failed (the Databroker away): logged, and tried again at the next tick
	Now     func() time.Time
}

// Run publishes DayNightMode every Every until ctx ends: from the last area known (asked every AreaEvery, or
// AreaAgain), and night before any.
func Run(ctx context.Context, s Sources, tick <-chan time.Time) {
	var j Judge
	var area Place
	var asked time.Time
	var wait time.Duration
	last := j.Now()
	for {
		now := s.Now()
		if asked.IsZero() || now.Sub(asked) >= wait {
			asked, wait = now, AreaAgain
			if a := s.Area(ctx); a.Valid() { // else the last one stands: the car is not far from there, and the sun goes on
				area, wait = a, AreaEvery
			}
		}
		m, _ := j.Next(now, Place{}, area)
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
