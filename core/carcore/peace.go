package carcore

import (
	"context"
	"sync"
	"time"

	"github.com/nina-ai-dev/nina-car/core/carcore/carstate"
	"github.com/nina-ai-dev/nina-car/core/carcore/port"
)

// peace.go: LEFT IN PEACE (Volume III, V03-C04-S01: "directions and trouble with the car, and no conversation"). Somebody asks her in
// words not to talk to them. She answers what she is asked, and brings up nothing by herself but what can't wait. It is her
// do-not-disturb (nina-core core/dnd.go), asked in words: her rules hold back a plain word and let harm through, and guidance has a
// voice of its own. It is for this trip, or the minutes they named, and is over when they say so.
//
// One quiet for the whole car. Whose word it was needs to be known before one person can be left in peace while she talks to another
// of her own accord (ontology/policy/listener has the rules; nothing in this car tells who speaks yet). Whoever speaks to
// her meanwhile is answered.

const peaceTool = "leave_in_peace"

type peace struct {
	core func(on bool) error // core.DNDAsked
	car  func() string
	know func(line string)
	log  func(kind string, data map[string]any)
	now  func() time.Time

	mu     sync.Mutex
	on     bool
	from   time.Time
	until  time.Time // zero: the trip
	parked time.Time
}

const peaceWords = "They asked to be left in peace. Until they talk to you, say nothing: no remark, no offer, no question of your own. When you are asked something, answer just " +
	"that, in one sentence, with no question back. What can't wait (danger, trouble with the car) is still said. " +
	"When they say you may talk again, call " + peaceTool + " with on false: only that ends it."

func (p *peace) set(on bool, d time.Duration, why string) error {
	if err := p.core(on); err != nil {
		return err
	}
	p.mu.Lock()
	if on && !p.on {
		p.from = p.now()
	}
	p.on, p.until, p.parked = on, time.Time{}, time.Time{}
	if on && d > 0 {
		p.until = p.now().Add(d)
	}
	p.mu.Unlock()
	if on {
		p.know(peaceWords)
	} else {
		p.know("")
	}
	p.log("peace", map[string]any{"on": on, "minutes": int(d / time.Minute), "why": why})
	return nil
}

func (p *peace) call(_ context.Context, args map[string]any) (string, string) {
	on, given := args["on"].(bool)
	if !given {
		return "refused", "Not done: say `on` true to leave them in peace, false to end it."
	}
	var d time.Duration
	switch v := args["minutes"].(type) {
	case float64:
		d = time.Duration(v * float64(time.Minute))
	case int:
		d = time.Duration(v) * time.Minute
	}
	if d < 0 || d > 24*time.Hour {
		return "refused", "Not done: that is no time you can keep. Ask how long."
	}
	p.mu.Lock()
	was := p.on
	p.mu.Unlock()
	if !on && !was {
		return "ok", "You were not asked to be quiet: there is nothing to end. If they want your do-not-disturb off, it is in your settings."
	}
	if err := p.set(on, d, "asked"); err != nil {
		return "failed", "Not done: it could not be kept. Say so."
	}
	if on {
		return "ok", "Done. Say one short word, no more (\"All right.\"), and then nothing until they talk to you."
	}
	return "ok", "Done: you may talk again. Say so in a few words."
}

// since: when they asked for it; zero: she may talk.
func (p *peace) since() time.Time {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.on {
		return time.Time{}
	}
	return p.from
}

// beat: the minutes are over, or the trip is.
func (p *peace) beat() {
	p.mu.Lock()
	if !p.on {
		p.mu.Unlock()
		return
	}
	now, why := p.now(), ""
	switch {
	case p.car() != carstate.Parked:
		p.parked = time.Time{}
	case p.parked.IsZero():
		p.parked = now
	case now.Sub(p.parked) >= tripOver:
		why = "trip over"
	}
	if !p.until.IsZero() && !now.Before(p.until) {
		why = "time over"
	}
	p.mu.Unlock()
	if why != "" {
		if err := p.set(false, 0, why); err != nil {
			p.log("peace", map[string]any{"on": true, "why": why, "err": err.Error()}) // tried again at the next beat
		}
	}
}

func (p *peace) run(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			p.beat()
		}
	}
}

func (p *peace) tool() port.VoiceTool {
	return port.VoiceTool{Name: peaceTool, Read: true,
		Description: "The person wants you to leave them in peace (\"leave me alone\", \"no conversation please\", \"be quiet for a while\"), or takes it back (\"you can talk again\"). " +
			"From then on you bring up nothing by yourself on this trip but what can't wait; you still answer when asked. Not to stop one answer, and not for what plays.",
		Parameters: map[string]any{"type": "object", "properties": map[string]any{
			"on":      map[string]any{"type": "boolean", "description": "true: leave them in peace; false: it is over"},
			"minutes": map[string]any{"type": "integer", "description": "only if they said how long"}},
			"required": []string{"on"}},
		Call: p.call}
}
