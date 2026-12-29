package daynight

// The provider's loop with played sources: it publishes at every tick, night before any value; a change is said once;
// the area is asked again soon while there is none, then once a minute, and the last one stands; a failed publish is said and tried again.

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type played struct {
	mu        sync.Mutex
	now       time.Time
	area      Place
	areaAsked int
	published []Mode
	changed   []Mode
	failed    int
	fail      bool
	round     chan struct{} // the loop is at its Publish: what it reads of the clock and the area in this round is read
}

func (p *played) sources() Sources {
	return Sources{
		Area: func(context.Context) Place { p.mu.Lock(); defer p.mu.Unlock(); p.areaAsked++; return p.area },
		Publish: func(_ context.Context, m Mode) error {
			defer func() { p.round <- struct{}{} }()
			p.mu.Lock()
			defer p.mu.Unlock()
			if p.fail {
				return errors.New("away")
			}
			p.published = append(p.published, m)
			return nil
		},
		Changed: func(m Mode) { p.mu.Lock(); defer p.mu.Unlock(); p.changed = append(p.changed, m) },
		Failed:  func(error) { p.mu.Lock(); defer p.mu.Unlock(); p.failed++ },
		Now:     func() time.Time { p.mu.Lock(); defer p.mu.Unlock(); return p.now },
	}
}

// rounded: the loop's round is over; a loop that does not publish in it is wrong.
func (p *played) rounded() {
	select {
	case <-p.round:
	case <-time.After(5 * time.Second):
		panic("the loop did not publish in this round")
	}
}

// run: n ticks, each step() before it, Every apart.
func run(p *played, n int, step func(i int)) {
	ctx, cancel := context.WithCancel(context.Background())
	tick := make(chan time.Time)
	done := make(chan struct{})
	p.round = make(chan struct{}, n)
	go func() { Run(ctx, p.sources(), tick); close(done) }()
	p.rounded()
	for i := 1; i < n; i++ {
		p.mu.Lock()
		p.now = p.now.Add(Every)
		p.mu.Unlock()
		if step != nil {
			step(i)
		}
		tick <- p.now
		p.rounded()
	}
	cancel()
	<-done
}

func TestProviderPublishesEveryTickNightFirst(t *testing.T) {
	p := &played{now: utc(2026, 12, 21, 12, 0)}
	run(p, 5, nil)
	if len(p.published) != 5 {
		t.Fatalf("%d published in 5 ticks, want one each", len(p.published))
	}
	for _, m := range p.published {
		if m != Night {
			t.Fatalf("with nothing known it published %s, want NIGHT", m)
		}
	}
	if len(p.changed) != 0 {
		t.Fatalf("changes said with nothing known: %v", p.changed)
	}
}

func TestProviderSaysAChangeOnce(t *testing.T) {
	p := &played{now: utc(2026, 12, 21, 12, 0), area: paris}
	run(p, 6, nil)
	if len(p.changed) != 1 || p.changed[0] != Day {
		t.Fatalf("changes %v, want one: DAY", p.changed)
	}
	if p.published[len(p.published)-1] != Day {
		t.Fatalf("published %v", p.published)
	}
}

func TestProviderAsksTheAreaSoonThenOnceAMinute(t *testing.T) {
	p := &played{now: utc(2026, 12, 21, 12, 0)}
	run(p, 20, func(i int) { // 40 s; the observer has an area from the 12th second on
		if i == 6 {
			p.mu.Lock()
			p.area = paris
			p.mu.Unlock()
		}
	})
	if p.areaAsked != 3 { // at 0, 10 and 20 s, and then a minute not
		t.Fatalf("the area asked %d times in 40 s, want 3", p.areaAsked)
	}
	if len(p.changed) != 1 || p.changed[0] != Day {
		t.Fatalf("changes %v, want one: DAY", p.changed)
	}
}

func TestProviderKeepsTheLastArea(t *testing.T) {
	p := &played{now: utc(2026, 12, 21, 12, 0), area: paris}
	run(p, 60, func(i int) {
		p.mu.Lock()
		defer p.mu.Unlock()
		if i == 2 { // the observer goes away at noon, and it is evening
			p.area, p.now = Place{}, utc(2026, 12, 21, 20, 0)
		}
		if i > 2 {
			p.now = p.now.Add(time.Minute)
		}
	})
	if last := p.published[len(p.published)-1]; last != Night {
		t.Fatalf("in the evening without the observer it published %s", last)
	}
}

func TestProviderTriesAgainAfterAFailure(t *testing.T) {
	p := &played{now: utc(2026, 12, 21, 12, 0), fail: true}
	run(p, 4, func(i int) {
		if i == 2 {
			p.mu.Lock()
			p.fail = false
			p.mu.Unlock()
		}
	})
	if p.failed != 2 || len(p.published) != 2 {
		t.Fatalf("%d failures and %d published, want 2 and 2", p.failed, len(p.published))
	}
}
