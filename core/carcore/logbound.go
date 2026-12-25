package carcore

import (
	"context"
	"time"
)

// Her log's bound in a car (nina-core BoundLog). Nothing took a row of her log away but the world's stream: in a car
// that is used, her history (which rules fired, what a tool answered, what was said) grows by some 100 to 200 MB a
// year on a partition that is not large. So at her start and once a day the rows of her history older than LogAge or
// beyond the newest LogRows go. Her state (her settings, what she holds, her cognition) is never bounded: her log
// refuses it. The file is not rewritten (no vacuum in a car): the pages freed take the rows that come.
//
// LogAge is also how long a car keeps what was asked of her and what she answered (her dialog's rows).
const (
	LogAge        = 30 * 24 * time.Hour
	LogRows       = 200_000
	LogBoundEvery = 24 * time.Hour
)

// logBounds: the bound's numbers from her options: 0 is the car's default, a negative one switches that bound off.
func (o Options) logBounds() (age time.Duration, most int64) {
	age, most = o.LogAge, o.LogRows
	if age == 0 {
		age = LogAge
	}
	if most == 0 {
		most = LogRows
	}
	return max(age, 0), max(most, 0)
}

// boundLog bounds her log's history once and says so in her log: sys/log_bound {deleted, older_than_h, most, took_ms}
// and, when it failed, the error's words. With both bounds switched off it does nothing and writes nothing.
func (c *Car) boundLog() {
	age, most := c.opts.logBounds()
	if age == 0 && most == 0 {
		return
	}
	began := time.Now()
	n, err := c.K.BoundLog(age, most)
	row := map[string]any{"deleted": n, "older_than_h": age.Hours(), "most": most, "took_ms": time.Since(began).Milliseconds()}
	if err != nil {
		row["error"] = err.Error()
	}
	c.Log.Append(c.K.Cfg.Now(), "sys", "log_bound", "", "", row, 1)
}

// keepLogBounded: at her start, and then every Options.LogBoundEvery (0: once a day), until ctx ends.
func (c *Car) keepLogBounded(ctx context.Context) {
	every := c.opts.LogBoundEvery
	if every <= 0 {
		every = LogBoundEvery
	}
	c.boundLog()
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			c.boundLog()
		}
	}
}
