// Package daynight says whether it is day or night where the car is: the value of VSS
// Vehicle.Cabin.Infotainment.HMI.DayNightMode (ivx-docs IVX-HMI-DAY v0.1 §4), which the System UI follows when the
// person's setting is Auto. It reads nothing and writes nothing: its provider (cmd/nina-car-daynight) hands it a
// position and the time and publishes what it says.
//
// The sun is computed, no server is asked: NOAA's formula of the sun's position (equation of time and declination by
// Spencer's series), good to a minute or two, more than the hysteresis needs. Day is the sun's upper rim above the
// horizon with refraction, an elevation above -0.833°.
//
// Where the car is comes in order: a fix of the car's own (Vehicle.CurrentLocation), else the Vehicle Observer's area
// cell (the place the weather service is given, for its sunrise and sunset), else nothing: the last value is held, and
// before any value it is night, so the System UI's Auto starts dark as it does by itself (revisor's ruling, 27 December
// 2026). A position is never logged, nor the cell: only a change of day and night is.
package daynight

import (
	"math"
	"time"
)

// Mode is DayNightMode's value, VSS's own words.
type Mode string

const (
	Day   Mode = "DAY"
	Night Mode = "NIGHT"
)

// Horizon: the elevation at which the sun's upper rim meets the horizon, refraction included (degrees).
const Horizon = -0.833

// Hold: how long the sun must stay on its new side before the mode follows it (IVX-HMI-DAY §2: "a few minutes of
// hysteresis around each change"). A position that wobbles across the line, or a fix lost and found, changes nothing
// meanwhile.
const Hold = 10 * time.Minute

// Elevation: the sun's elevation in degrees at latitude lat and longitude lon (degrees, east and north positive) at t.
func Elevation(lat, lon float64, t time.Time) float64 {
	u := t.UTC()
	hour := float64(u.Hour()) + float64(u.Minute())/60 + float64(u.Second())/3600
	g := 2 * math.Pi / daysIn(u.Year()) * (float64(u.YearDay()-1) + (hour-12)/24)
	eqtime := 229.18 * (0.000075 + 0.001868*math.Cos(g) - 0.032077*math.Sin(g) - 0.014615*math.Cos(2*g) - 0.040849*math.Sin(2*g))
	decl := 0.006918 - 0.399912*math.Cos(g) + 0.070257*math.Sin(g) - 0.006758*math.Cos(2*g) + 0.000907*math.Sin(2*g) -
		0.002697*math.Cos(3*g) + 0.00148*math.Sin(3*g)
	solar := hour*60 + eqtime + 4*lon // true solar time, minutes
	ha := (solar/4 - 180) * math.Pi / 180
	phi := lat * math.Pi / 180
	cz := math.Sin(phi)*math.Sin(decl) + math.Cos(phi)*math.Cos(decl)*math.Cos(ha)
	return 90 - math.Acos(math.Max(-1, math.Min(1, cz)))*180/math.Pi
}

func daysIn(year int) float64 {
	if time.Date(year, 12, 31, 0, 0, 0, 0, time.UTC).YearDay() == 366 {
		return 366
	}
	return 365
}

// Of: the mode the sun alone says, with no hysteresis.
func Of(lat, lon float64, t time.Time) Mode {
	if Elevation(lat, lon, t) > Horizon {
		return Day
	}
	return Night
}

// Place: a position in degrees; Known false: there is none.
type Place struct {
	Lat, Lon float64
	Known    bool
}

// Valid: a position that can be one (a source's zeros or nonsense are none).
func (p Place) Valid() bool {
	return p.Known && p.Lat >= -90 && p.Lat <= 90 && p.Lon >= -180 && p.Lon <= 180 && !math.IsNaN(p.Lat) && !math.IsNaN(p.Lon)
}

// Judge keeps the mode with its hysteresis. The zero value starts at night with no value heard.
type Judge struct {
	mode    Mode      // "" until a value: Now says night
	pending Mode      // the side the sun has gone to and since when ("" none)
	since   time.Time
	// Hold: 0 is the package's Hold
	Hold time.Duration
}

// Now: the mode as it stands (night before any value).
func (j *Judge) Now() Mode {
	if j.mode == "" {
		return Night
	}
	return j.mode
}

// Next: the mode at t from the car's fix, else the observer's area; changed when it differs from the last one given.
// With neither, the mode stands as it is.
func (j *Judge) Next(t time.Time, fix, area Place) (Mode, bool) {
	var at Place
	switch {
	case fix.Valid():
		at = fix
	case area.Valid():
		at = area
	default:
		j.pending = ""
		return j.Now(), false
	}
	sun := Of(at.Lat, at.Lon, t)
	if j.mode == "" { // the first value is taken at once: there is nothing to flap from
		j.mode, j.pending = sun, ""
		return j.mode, sun != Night
	}
	if sun == j.mode {
		j.pending = ""
		return j.mode, false
	}
	hold := j.Hold
	if hold == 0 {
		hold = Hold
	}
	if j.pending != sun {
		j.pending, j.since = sun, t
	}
	if t.Sub(j.since) < hold {
		return j.mode, false
	}
	j.mode, j.pending = sun, ""
	return j.mode, true
}
