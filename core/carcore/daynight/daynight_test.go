package daynight

// The cases of IVX-HMI-DAY v0.1 §6, "Auto": a winter and a summer day at a middle latitude, a northern position at
// midsummer and at midwinter, the day line crossed, the hysteresis near sunset, and no fix. Their controls:
// daynight_controls.py (each breaks one place, and its case must fail).

import (
	"testing"
	"time"
)

var paris = Place{Lat: 48.8566, Lon: 2.3522, Known: true}

func utc(y int, m time.Month, d, h, min int) time.Time {
	return time.Date(y, m, d, h, min, 0, 0, time.UTC)
}

// crossing: the first minute from `from` at which the sun alone says `to`, scanning a day.
func crossing(t *testing.T, p Place, from time.Time, to Mode) time.Time {
	t.Helper()
	for m := 0; m < 24*60; m++ {
		at := from.Add(time.Duration(m) * time.Minute)
		if Of(p.Lat, p.Lon, at) == to {
			return at
		}
	}
	t.Fatalf("no %s within a day of %s", to, from)
	return time.Time{}
}

func near(t *testing.T, what string, got, want time.Time) {
	t.Helper()
	if d := got.Sub(want); d < -3*time.Minute || d > 3*time.Minute {
		t.Errorf("%s at %s UTC, want %s ±3 min", what, got.Format("15:04"), want.Format("15:04"))
	}
}

// A winter day in Paris: sunrise 07:43, sunset 15:56 UTC on 21 December (the almanac's 08:43 and 16:56 CET).
func TestWinterDay(t *testing.T) {
	near(t, "winter sunrise", crossing(t, paris, utc(2026, 12, 21, 4, 0), Day), utc(2026, 12, 21, 7, 43))
	near(t, "winter sunset", crossing(t, paris, utc(2026, 12, 21, 12, 0), Night), utc(2026, 12, 21, 15, 56))
	if Of(paris.Lat, paris.Lon, utc(2026, 12, 21, 12, 0)) != Day || Of(paris.Lat, paris.Lon, utc(2026, 12, 21, 21, 0)) != Night {
		t.Error("a winter noon is not day, or its evening not night")
	}
}

// A summer day in Paris: sunrise 03:47, sunset 19:58 UTC on 21 June (05:47 and 21:58 CEST).
func TestSummerDay(t *testing.T) {
	near(t, "summer sunrise", crossing(t, paris, utc(2026, 6, 21, 1, 0), Day), utc(2026, 6, 21, 3, 47))
	near(t, "summer sunset", crossing(t, paris, utc(2026, 6, 21, 12, 0), Night), utc(2026, 6, 21, 19, 58))
}

// North of the Arctic circle (Tromsø, 69.65° N): day all through midsummer's day, night all through midwinter's.
func TestNorthMidsummerAndMidwinter(t *testing.T) {
	north := Place{Lat: 69.65, Lon: 18.96, Known: true}
	for m := 0; m < 24*60; m += 10 {
		if got := Of(north.Lat, north.Lon, utc(2026, 6, 21, 0, 0).Add(time.Duration(m)*time.Minute)); got != Day {
			t.Fatalf("midsummer at %d min: %s, want DAY all day", m, got)
		}
		if got := Of(north.Lat, north.Lon, utc(2026, 12, 21, 0, 0).Add(time.Duration(m)*time.Minute)); got != Night {
			t.Fatalf("midwinter at %d min: %s, want NIGHT all day", m, got)
		}
	}
}

// The day line: a car just west of it and one just east are under the same sun, at every hour; its local noon
// (00:00 UTC) is day on the equator, its midnight (12:00 UTC) night.
func TestDayLine(t *testing.T) {
	for h := 0; h < 24; h++ {
		at := utc(2026, 3, 20, h, 0)
		if e, w := Elevation(10, 179.95, at), Elevation(10, -179.95, at); e-w > 0.2 || w-e > 0.2 {
			t.Fatalf("at %02d:00 UTC the sun is %.2f° east of the line and %.2f° west of it", h, e, w)
		}
	}
	if Of(0, 179.95, utc(2026, 3, 20, 0, 0)) != Day || Of(0, -179.95, utc(2026, 3, 20, 0, 0)) != Day {
		t.Error("local noon at the day line is not day")
	}
	if Of(0, 179.95, utc(2026, 3, 20, 12, 0)) != Night || Of(0, -179.95, utc(2026, 3, 20, 12, 0)) != Night {
		t.Error("local midnight at the day line is not night")
	}
}

// Near sunset the mode changes once, Hold after the sun has gone, never before; a position that wobbles across the
// line meanwhile changes nothing.
func TestHysteresisNearSunset(t *testing.T) {
	var j Judge
	sunset := crossing(t, paris, utc(2026, 12, 21, 12, 0), Night)
	changes := 0
	var at time.Time
	for m := -30; m <= 30; m++ {
		now := sunset.Add(time.Duration(m) * time.Minute)
		if _, changed := j.Next(now, paris, Place{}); changed {
			changes++
			at = now
		}
	}
	if changes != 2 { // the first value (day) at once, then night
		t.Fatalf("%d changes around sunset, want the first value and one change", changes)
	}
	if d := at.Sub(sunset); d < Hold || d > Hold+time.Minute {
		t.Errorf("night came %s after sunset, want %s", d, Hold)
	}

	// a fix that wobbles across the line every minute: west of it the sun is still up, east of it already down
	var w Judge
	east, west := Place{Lat: paris.Lat, Lon: paris.Lon + 1.5, Known: true}, Place{Lat: paris.Lat, Lon: paris.Lon - 1.5, Known: true}
	now := crossing(t, east, utc(2026, 12, 21, 12, 0), Night)
	if Of(west.Lat, west.Lon, now.Add(8*time.Minute)) != Day {
		t.Fatal("the test's two places do not straddle the line")
	}
	for m := -4; m < 0; m++ { // day, settled, in the west
		w.Next(now.Add(time.Duration(m)*time.Minute), west, Place{})
	}
	for m := 0; m < 2*int(Hold/time.Minute); m++ { // two minutes east (night), one west (day): never Hold on the night side
		p := east
		if m%3 == 2 {
			p = west
		}
		if mode, changed := w.Next(now.Add(time.Duration(m)*time.Minute), p, Place{}); changed || mode != Day {
			t.Fatalf("a wobbling fix changed the mode at minute %d: %s", m, mode)
		}
	}
}

// No fix: the observer's area is used; neither: the mode is held; before any value it is night.
func TestNoFix(t *testing.T) {
	var j Judge
	if j.Now() != Night {
		t.Fatalf("before any value: %s, want NIGHT", j.Now())
	}
	noon := utc(2026, 12, 21, 12, 0)
	if mode, _ := j.Next(noon, Place{}, Place{}); mode != Night {
		t.Fatalf("with no fix and no area before any value: %s, want NIGHT", mode)
	}
	if mode, changed := j.Next(noon, Place{}, paris); mode != Day || !changed {
		t.Fatalf("no fix, the area at noon: %s (changed %v), want DAY from the area", mode, changed)
	}
	if mode, changed := j.Next(utc(2026, 12, 21, 23, 0), Place{}, Place{}); mode != Day || changed {
		t.Fatalf("neither at night: %s (changed %v), want the last value held", mode, changed)
	}
	if mode, _ := j.Next(noon, Place{Lat: 0, Lon: 0}, Place{}); mode != Day {
		t.Fatalf("a fix not known is taken: %s", mode)
	}
	if (Place{Lat: 91, Lon: 0, Known: true}).Valid() || (Place{Lat: 0, Lon: 181, Known: true}).Valid() {
		t.Error("an impossible position is taken")
	}
}
