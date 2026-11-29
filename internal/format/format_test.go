package format

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"testing"
	"time"
)

func TestFixed(t *testing.T) {
	tests := []struct {
		x    float64
		n    int
		want string
	}{
		{12345.678, 2, "12345.68"},
		{0.125, 2, "0.13"},   // exact tie rounds away from zero (JS), not to even
		{-0.125, 2, "-0.13"}, // ... and symmetrically for negatives
		{2.675, 2, "2.67"},   // 2.675 is really 2.67499999999999982
		{1.005, 2, "1.00"},   // 1.005 is really 1.00499999999999989
		{-0.001, 2, "-0.00"}, // sign kept like JS
		{0, 2, "0.00"},
		{42, 0, "42"},
		{5.2, 1, "5.2"},
		{5.25, 1, "5.3"},
		{51.5, 6, "51.500000"},
		{1e21, 2, "1e+21"},
	}
	for _, tc := range tests {
		if got := Fixed(tc.x, tc.n); got != tc.want {
			t.Errorf("Fixed(%v, %d) = %q, want %q", tc.x, tc.n, got, tc.want)
		}
	}
}

// goldenHash is the SHA-256 of fn(0)..fn(200000) joined with newlines.
func goldenHash(t *testing.T, name, want string, fn func(i int) string) {
	t.Helper()
	h := sha256.New()
	for i := 0; i <= 200000; i++ {
		if i > 0 {
			fmt.Fprint(h, "\n")
		}
		fmt.Fprint(h, fn(i))
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		t.Errorf("%s: output differs from JavaScript (sha256 %s, want %s)", name, got, want)
	}
}

// The hashes below were produced by running the same expressions in Node.js
// (v8), so the helpers are pinned to real JavaScript behaviour over 200k
// inputs each, including exact-tie cases where strconv rounds differently.
func TestFixedMatchesJavaScript(t *testing.T) {
	goldenHash(t, "toFixed(2) metres/1000",
		"5e5f467409fc2a30f5e363ad1bc30690e391a163b00c58d52d025452ff7d91f7",
		func(i int) string { return Fixed(float64(i)/1000, 2) })
	goldenHash(t, "toFixed(2) miles",
		"c90e28a259099b93a921dcc5aac9a6c405486df98e52e03838037f23d52d3d17",
		func(i int) string { return Fixed(float64(i)*0.000621371, 2) })
	goldenHash(t, "toFixed(1) km/h",
		"8101e33e479fa611e2761a2e989740446508bb694320d597ca4f82a381d8e009",
		func(i int) string { return Fixed(float64(i)*0.1*3.6, 1) })
	goldenHash(t, "toFixed(1) cadence/hours",
		"1596fa57fb6f0d799c54ff44c2883bda0a199fcb9e52169d66373b2d42bda9fd",
		func(i int) string { return Fixed(float64(i)*0.01, 1) })
	goldenHash(t, "toFixed(2) km/h",
		"1d64175aaa3316d512e0a7c8286ef5b06b2825de8bd011efcf8a3b02aa5a0189",
		func(i int) string { return Fixed(float64(i)*0.01*3.6, 2) })
	goldenHash(t, "toFixed(0) elevation",
		"206f295d81981048b94669ef58867ad9f7b2b1fcc416f960236e4df82b5b8021",
		func(i int) string { return Fixed(float64(i)*0.1, 0) })
}

func TestNumberMatchesJavaScript(t *testing.T) {
	goldenHash(t, "String(metres/1000)",
		"5fd3bbb1634281d9298766dad45a5ec2961669720d6982d0192fc8de7d49545e",
		func(i int) string { return Number(float64(i) / 1000) })
	goldenHash(t, "String(i*0.1)",
		"dca30e775beee91020d77e416170a856da4246b4edf80a7ab2ee5cef3e620ed7",
		func(i int) string { return Number(float64(i) * 0.1) })
	goldenHash(t, "String(Math.PI*i)",
		"eafb735e020b2b452ed7ef3fb9cf6819544ece5bd9d6497373fff61666a98652",
		func(i int) string { return Number(math.Pi * float64(i)) })
	goldenHash(t, "String(i*1e-8) (exponential notation)",
		"66e4ec06b30c7c6c63b2faceeddf3e98935ac7494286f9fccd001683bc36f422",
		func(i int) string { return Number(float64(i) * 1e-8) })
	goldenHash(t, "String(Number(x.toFixed(1)))",
		"6c76fa9d5f3f5cbb294a211d42f4d8585b3c16de8d7e927dc102c25c58449e0c",
		func(i int) string {
			v, _ := strconv.ParseFloat(Fixed(float64(i)*0.1*3.6, 1), 64)
			return Number(v)
		})
	goldenHash(t, "String(Number((m/1000).toFixed(2)))",
		"4f66684e100fa1929eeb22caa9f05ca8d973415425112808a38c0c4fc43c658c",
		func(i int) string {
			v, _ := strconv.ParseFloat(Fixed(float64(i)/1000, 2), 64)
			return Number(v)
		})
}

func TestRoundMatchesJavaScript(t *testing.T) {
	goldenHash(t, "String(Math.round(i*0.01))",
		"530d40f8bc93510c75affc2704f9ad668c8ded936b720ed6594bf0345334cd50",
		func(i int) string { return Rounded(float64(i) * 0.01) })
	goldenHash(t, "String(Math.round(i*0.1*3.6*10)/10)",
		"6c76fa9d5f3f5cbb294a211d42f4d8585b3c16de8d7e927dc102c25c58449e0c",
		func(i int) string { return Number(Round(float64(i)*0.1*3.6*10) / 10) })
	goldenHash(t, "String(Math.round(i*0.25-25000)) (negatives)",
		"f104842545f42a124c05c535550d4ee9dac728d06ac36ab1b64fbb9c75c3202d",
		func(i int) string { return Rounded(float64(i)*0.25 - 25000) })
}

func TestNumber(t *testing.T) {
	tests := []struct {
		x    float64
		want string
	}{
		{0, "0"}, {200, "200"}, {2.5, "2.5"}, {1e21, "1e+21"}, {1.5e21, "1.5e+21"},
		{1e-7, "1e-7"}, {1.5e-7, "1.5e-7"}, {1e-6, "0.000001"}, {-0.1, "-0.1"},
	}
	for _, tc := range tests {
		if got := Number(tc.x); got != tc.want {
			t.Errorf("Number(%v) = %q, want %q", tc.x, got, tc.want)
		}
	}
}

func TestRound(t *testing.T) {
	if Round(-2.5) != -2 || Round(2.5) != 3 || Round(0.49999999999999994) != 0 {
		t.Errorf("Round must round halfway values towards +Infinity like Math.round")
	}
	if math.Round(-2.5) == Round(-2.5) {
		t.Errorf("Round(-2.5) should differ from math.Round, which rounds away from zero")
	}
}

func TestDuration(t *testing.T) {
	tests := []struct {
		secs int64
		want string
	}{
		{0, "00:00"}, {59, "00:59"}, {60, "01:00"}, {3661, "01:01:01"}, {7325, "02:02:05"}, {-1, "N/A"},
	}
	for _, tc := range tests {
		if got := Duration(tc.secs); got != tc.want {
			t.Errorf("Duration(%d) = %q, want %q", tc.secs, got, tc.want)
		}
	}
}

func TestClock(t *testing.T) {
	if got := Clock(0); got != "00:00:00" {
		t.Errorf("Clock(0) = %q", got)
	}
	if got := Clock(3661); got != "01:01:01" {
		t.Errorf("Clock(3661) = %q", got)
	}
	// Beyond 24h the clock wraps, exactly like toISOString().substr(11, 8) does.
	if got := Clock(90061); got != "01:01:01" {
		t.Errorf("Clock(90061) = %q", got)
	}
}

func TestLocalDates(t *testing.T) {
	if got := LocalDateTime("2026-03-22T13:48:39Z"); got != "03/22/2026, 13:48" {
		t.Errorf("LocalDateTime = %q", got)
	}
	if got := LocalDate("2026-03-22T13:48:39Z"); got != "03/22/2026" {
		t.Errorf("LocalDate = %q", got)
	}
	if got := LocalDate("yesterday"); got != "yesterday" {
		t.Errorf("unrecognised input should be returned unchanged, got %q", got)
	}
}

func TestLocaleDateIn(t *testing.T) {
	utc := time.UTC
	if got := LocaleDateIn("2024-12-03T20:02:12Z", utc); got != "12/3/2024" {
		t.Errorf("LocaleDateIn should not zero-pad (en-US style), got %q", got)
	}
	if got := LocaleDateIn("2024-01-05T12:00:00Z", utc); got != "1/5/2024" {
		t.Errorf("single-digit month and day, got %q", got)
	}
	// 02:00Z is still the previous evening west of Greenwich.
	eastern := time.FixedZone("UTC-5", -5*3600)
	if got := LocaleDateIn("2024-12-03T02:00:00Z", eastern); got != "12/2/2024" {
		t.Errorf("date must follow the location, got %q", got)
	}
	if got := LocaleDateIn("nope", utc); got != "N/A" {
		t.Errorf("unparseable input = %q", got)
	}
}

func TestJoinNonEmpty(t *testing.T) {
	if got := JoinNonEmpty([]string{"Boulder", "", "CO", "US"}, ", "); got != "Boulder, CO, US" {
		t.Errorf("JoinNonEmpty = %q", got)
	}
	if got := JoinNonEmpty([]string{"", ""}, ", "); got != "" {
		t.Errorf("JoinNonEmpty of empties = %q", got)
	}
}
