// Package astro works out where the sun is and how much of the moon is lit.
package astro

import (
	"math"
	"time"
)

const (
	rad = math.Pi / 180

	// The sun's edge touches the horizon with its center this far below it.
	horizon = -0.833

	synodic = 29.530588853
)

var (
	epoch   = time.Date(2000, 1, 1, 12, 0, 0, 0, time.UTC)
	newMoon = time.Date(2000, 1, 6, 18, 14, 0, 0, time.UTC)
)

// Altitude is the sun's height above the horizon in degrees, negative below it.
func Altitude(at time.Time, lat, lon float64) float64 {
	d := at.Sub(epoch).Hours() / 24
	g := (357.529 + 0.98560028*d) * rad
	q := 280.459 + 0.98564736*d
	l := (q + 1.915*math.Sin(g) + 0.020*math.Sin(2*g)) * rad
	e := (23.439 - 0.00000036*d) * rad
	ra := math.Atan2(math.Cos(e)*math.Sin(l), math.Cos(l))
	dec := math.Asin(math.Sin(e) * math.Sin(l))
	sidereal := (18.697374558+24.06570982441908*d)*15 + lon
	hour := sidereal*rad - ra
	return math.Asin(math.Sin(lat*rad)*math.Sin(dec)+
		math.Cos(lat*rad)*math.Cos(dec)*math.Cos(hour)) / rad
}

// Crossing is a sunrise, or a sunset when Rise is false.
type Crossing struct {
	At   time.Time
	Rise bool
}

// Crossings lists the sunrises and sunsets from one time to another.
func Crossings(from, to time.Time, lat, lon float64) []Crossing {
	const step = 10 * time.Minute
	up := func(t time.Time) bool { return Altitude(t, lat, lon) > horizon }
	var out []Crossing
	was := up(from)
	for t := from.Add(step); !t.After(to); t = t.Add(step) {
		now := up(t)
		if now == was {
			continue
		}
		lo, hi := t.Add(-step), t
		for hi.Sub(lo) > time.Second {
			mid := lo.Add(hi.Sub(lo) / 2)
			if up(mid) == was {
				lo = mid
			} else {
				hi = mid
			}
		}
		out = append(out, Crossing{At: hi, Rise: now})
		was = now
	}
	return out
}

// Moon is how far the moon is through its cycle: 0 new, 0.5 full, toward 1 waning.
func Moon(at time.Time) float64 {
	p := math.Mod(at.Sub(newMoon).Hours()/24/synodic, 1)
	if p < 0 {
		p++
	}
	return p
}
