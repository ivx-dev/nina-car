package daynight

// The provider's loop with played sources: it publishes at every tick, night before any value; a change is said once;
// the area is asked only without a fix, and not at every tick; a failed publish is said and tried again.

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
	fix, area Place
	areaAsked int
	published []Mode
	changed   []Mode
	failed    int
	fail      bool
}

func (p *played) sources() Sources {
	return Sources{
		Fix:  func() Place { p.mu.Lock(); defer p.mu.Unlock(); return p.fix },
		Area: func(context.Context) Place { p.mu.Lock(); defer p.mu.Unlock(); p.areaAsked++; return p.area },
		Publish: func(_ context.Context, m Mode) error {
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

// run: n ticks, each step() before it, Every apart.
func run(p *played, n int, step func(i int)) {
	ctx, cancel := context.WithCancel(context.Background())
	tick := make(chan time.Time)
	done := make(chan struct{})
	go func() { Run(ctx, p.sources(), tick); close(done) }()
	for i := 1; i < n; i++ {
		p.mu.Lock()
		p.now = p.now.Add(Every)
		p.mu.Unlock()
		if step != nil {
			step(i)
		}
		tick <- p.now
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
	p := &played{now: utc(2026, 12, 21, 12, 0), fix: paris}
	run(p, 6, nil)
	if len(p.changed) != 1 || p.changed[0] != Day {
		t.Fatalf("changes %v, want one: DAY", p.changed)
	}
	if p.published[len(p.published)-1] != Day {
		t.Fatalf("published %v", p.published)
	}
}

func TestProviderAsksTheAreaOnlyWithoutAFix(t *testing.T) {
	p := &played{now: utc(2026, 12, 21, 12, 0), fix: paris, area: paris}
	run(p, 10, nil)
	if p.areaAsked != 0 {
		t.Fatalf("the area asked %d times with a fix", p.areaAsked)
	}
	q := &played{now: utc(2026, 12, 21, 12, 0), area: paris}
	run(q, 10, nil) // 20 s
	if q.areaAsked != 1 {
		t.Fatalf("the area asked %d times in 20 s without a fix, want once a minute", q.areaAsked)
	}
	if q.published[len(q.published)-1] != Day {
		t.Fatalf("without a fix the area's noon published %v", q.published)
	}
	r := &played{now: utc(2026, 12, 21, 12, 0), fix: paris, area: paris}
	run(r, 4, func(i int) {
		if i == 2 { // the fix is lost: the area is asked at once
			r.mu.Lock()
			r.fix = Place{}
			r.mu.Unlock()
		}
	})
	if r.areaAsked != 1 {
		t.Fatalf("the area asked %d times after the fix was lost, want at once", r.areaAsked)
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
