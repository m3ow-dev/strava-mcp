package tools

import (
	"fmt"
	"time"

	"github.com/m3ow-dev/strava-mcp/internal/format"
	"github.com/m3ow-dev/strava-mcp/internal/strava"
)

// The TypeScript tools each carried private copies of these formatters; they
// live here once. Outputs are identical.

// km formats a distance in metres as kilometres with two decimals.
func km(meters float64) string { return format.Fixed(meters/1000, 2) + " km" }

// elevation formats an elevation in metres as a rounded integer.
func elevation(meters float64) string { return format.Rounded(meters) + " m" }

// elevationPtr is elevation for an optional value, "N/A" when absent.
func elevationPtr(meters *float64) string {
	if meters == nil {
		return "N/A"
	}
	return elevation(*meters)
}

// speed formats a speed in metres per second as km/h with one decimal.
func speed(mps float64) string { return format.Fixed(mps*3.6, 1) + " km/h" }

// pace formats a running pace (min:sec per km) from a speed in metres per second.
func pace(mps float64) string {
	if mps <= 0 {
		return "N/A"
	}
	minutesPerKm := 1000 / (mps * 60)
	minutes := int64(minutesPerKm)
	seconds := int64(format.Round((minutesPerKm - float64(minutes)) * 60))
	if seconds == 60 { // 59.5s rounds up: carry into the minutes, never print "x:60"
		minutes, seconds = minutes+1, 0
	}
	return fmt.Sprintf("%d:%02d /km", minutes, seconds)
}

// units are the athlete's preferred measurement units.
type units struct {
	feet bool
}

func (u units) distanceFactor() float64 {
	if u.feet {
		return 0.000621371
	}
	return 0.001
}

func (u units) distanceName() string {
	if u.feet {
		return "mi"
	}
	return "km"
}

func (u units) elevationFactor() float64 {
	if u.feet {
		return 3.28084
	}
	return 1
}

func (u units) elevationName() string {
	if u.feet {
		return "ft"
	}
	return "m"
}

// distance formats metres in the athlete's preferred unit.
func (u units) distance(meters float64) string {
	return format.Fixed(meters*u.distanceFactor(), 2) + " " + u.distanceName()
}

func athleteUnits(a *strava.Athlete) units { return units{feet: a.PrefersFeet()} }

// location joins the non-empty parts of a location, "N/A" when all are empty.
func location(parts ...string) string {
	return orNA(format.JoinNonEmpty(parts, ", "))
}

// localeDateOrNA is format.LocaleDateIn, with an empty timestamp shown as
// "N/A" instead of being parsed.
func localeDateOrNA(iso string, loc *time.Location) string {
	if iso == "" {
		return "N/A"
	}
	return format.LocaleDateIn(iso, loc)
}
