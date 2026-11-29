// Package format provides the small text and number formatting helpers shared
// by the Strava tools.
//
// The helpers reproduce the JavaScript formatting the original TypeScript
// server relied on (Number.prototype.toFixed, Math.round, template strings),
// so that tool output is unchanged by the Go port.
package format

import (
	"fmt"
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	localDateTimeRE = regexp.MustCompile(`(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})`)
	localDateRE     = regexp.MustCompile(`(\d{4})-(\d{2})-(\d{2})`)
)

// Fixed formats x with exactly n digits after the decimal point, following the
// ECMAScript Number.prototype.toFixed algorithm: the result is the n-digit
// decimal closest to the exact value of the double, and an exact tie rounds
// away from zero (JavaScript picks the "larger n").
func Fixed(x float64, n int) string {
	if math.IsNaN(x) {
		return "NaN"
	}
	if math.IsInf(x, 1) {
		return "Infinity"
	}
	if math.IsInf(x, -1) {
		return "-Infinity"
	}
	if math.Abs(x) >= 1e21 {
		return Number(x)
	}
	sign := ""
	if x < 0 {
		sign, x = "-", -x
	}

	// x*10^n as an exact fraction, so rounding sees the true binary value.
	scaled := new(big.Rat).SetFloat64(x)
	pow := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil)
	scaled.Mul(scaled, new(big.Rat).SetInt(pow))
	num, den := scaled.Num(), scaled.Denom()
	q, rem := new(big.Int).QuoRem(num, den, new(big.Int))
	if new(big.Int).Lsh(rem, 1).Cmp(den) >= 0 {
		q.Add(q, big.NewInt(1))
	}

	digits := q.String()
	if n == 0 {
		return sign + digits
	}
	if len(digits) <= n {
		return sign + "0." + strings.Repeat("0", n-len(digits)) + digits
	}
	return sign + digits[:len(digits)-n] + "." + digits[len(digits)-n:]
}

// Number formats x the way JavaScript's Number::toString does: the shortest
// decimal that round-trips, written positionally for magnitudes in
// [1e-6, 1e21) and in exponential notation outside that range.
func Number(x float64) string {
	switch {
	case math.IsNaN(x):
		return "NaN"
	case math.IsInf(x, 1):
		return "Infinity"
	case math.IsInf(x, -1):
		return "-Infinity"
	}
	if x == 0 {
		return "0"
	}
	abs := math.Abs(x)
	if abs >= 1e-6 && abs < 1e21 {
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	s := strconv.FormatFloat(x, 'e', -1, 64)
	// JavaScript writes the exponent without a leading zero: 1.5e-7, not 1.5e-07.
	if i := strings.IndexByte(s, 'e'); i >= 0 {
		mantissa, exp := s[:i], s[i+1:]
		sign := ""
		if exp[0] == '+' || exp[0] == '-' {
			sign, exp = exp[:1], exp[1:]
		}
		exp = strings.TrimLeft(exp, "0")
		if exp == "" {
			exp = "0"
		}
		s = mantissa + "e" + sign + exp
	}
	return s
}

// Round rounds x like JavaScript's Math.round: halfway values round towards
// positive infinity (-2.5 becomes -2), unlike math.Round.
func Round(x float64) float64 {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return x
	}
	r := math.Floor(x)
	if x-r >= 0.5 {
		r++
	}
	return r
}

// Rounded is `${Math.round(x)}`: Round rendered without a trailing ".0".
func Rounded(x float64) string {
	return Number(Round(x))
}

// Duration formats a number of seconds as H:MM:SS, or MM:SS when under an
// hour. Negative durations render as "N/A".
func Duration(seconds int64) string {
	if seconds < 0 {
		return "N/A"
	}
	h, m, s := seconds/3600, seconds%3600/60, seconds%60
	if h > 0 {
		return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

// Clock formats a number of seconds since the epoch as the wall-clock time
// HH:MM:SS, the equivalent of new Date(seconds * 1000).toISOString().substr(11, 8).
func Clock(seconds float64) string {
	ms := int64(seconds * 1000) // Date() truncates towards zero
	return time.UnixMilli(ms).UTC().Format("15:04:05")
}

// LocalDateTime formats the local ISO 8601 timestamp Strava reports (for
// example "2026-03-22T13:48:39") as "MM/DD/YYYY, HH:MM" without reinterpreting
// it in the server's timezone. Unrecognised input is returned unchanged.
func LocalDateTime(iso string) string {
	m := localDateTimeRE.FindStringSubmatch(iso)
	if m == nil {
		return iso
	}
	return fmt.Sprintf("%s/%s/%s, %s:%s", m[2], m[3], m[1], m[4], m[5])
}

// LocalDate formats the date part of an ISO 8601 timestamp as "MM/DD/YYYY".
// Unrecognised input is returned unchanged.
func LocalDate(iso string) string {
	m := localDateRE.FindStringSubmatch(iso)
	if m == nil {
		return iso
	}
	return fmt.Sprintf("%s/%s/%s", m[2], m[3], m[1])
}

// LocaleDateIn formats an ISO 8601 timestamp as "M/D/YYYY" in the given
// timezone, matching new Date(iso).toLocaleDateString() on an en-US system.
// Unparseable input renders as "N/A".
func LocaleDateIn(iso string, loc *time.Location) string {
	t, err := time.Parse(time.RFC3339Nano, iso)
	if err != nil {
		return "N/A"
	}
	y, m, d := t.In(loc).Date()
	return fmt.Sprintf("%d/%d/%d", m, d, y)
}

// YesNo renders a boolean as "Yes" or "No".
func YesNo(b bool) string {
	if b {
		return "Yes"
	}
	return "No"
}

// JoinNonEmpty joins the non-empty elements with sep (Array.filter(Boolean).join(sep)).
func JoinNonEmpty(elems []string, sep string) string {
	kept := elems[:0]
	for _, e := range elems {
		if e != "" {
			kept = append(kept, e)
		}
	}
	return strings.Join(kept, sep)
}
