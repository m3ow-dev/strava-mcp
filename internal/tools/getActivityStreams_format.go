package tools

import (
	"math"
	"strconv"

	"github.com/m3ow-dev/strava-mcp/internal/format"
	"github.com/m3ow-dev/strava-mcp/internal/jsonx"
	"github.com/m3ow-dev/strava-mcp/internal/strava"
)

// The TypeScript implementation exported its stream helpers for unit tests;
// they are plain functions here for the same reason.

// streamNumbers returns the numeric values of a stream's data.
func streamNumbers(data []any) []float64 {
	out := make([]float64, 0, len(data))
	for _, v := range data {
		switch n := v.(type) {
		case float64:
			out = append(out, n)
		case int:
			out = append(out, float64(n))
		}
	}
	return out
}

// formatStreamDataCompact returns the data untouched: compact output is the
// raw arrays.
func formatStreamDataCompact(_ string, data []any) []any { return data }

// formatStreamDataVerbose turns raw values into objects with human-readable
// fields, the format of the very first versions of the server.
func formatStreamDataVerbose(streamType string, data []any) []any {
	out := make([]any, 0, len(data))
	for _, v := range data {
		switch streamType {
		case "latlng":
			pair, ok := v.([]any)
			if !ok || len(pair) < 2 {
				continue
			}
			out = append(out, verboseLatLng{Latitude: roundTo(pair[0], 6), Longitude: roundTo(pair[1], 6)})
		case "time":
			seconds, _ := v.(float64)
			out = append(out, verboseTime{SecondsFromStart: seconds, Formatted: format.Clock(seconds)})
		case "distance":
			meters, _ := v.(float64)
			out = append(out, verboseDistance{Meters: meters, Kilometers: fixedNumber(meters/1000, 2)})
		case "velocity_smooth":
			mps, _ := v.(float64)
			out = append(out, verboseVelocity{MetersPerSecond: mps, KilometersPerHour: fixedNumber(mps*3.6, 1)})
		case "grade_smooth":
			g, _ := v.(float64)
			out = append(out, fixedNumber(g, 1))
		default:
			// heartrate, cadence, watts, temp, moving (and anything unknown)
			// pass through unchanged.
			out = append(out, v)
		}
	}
	return out
}

// fixedNumber is Number(x.toFixed(n)): rounded, then parsed back to a double.
func fixedNumber(x float64, n int) float64 {
	v, err := strconv.ParseFloat(format.Fixed(x, n), 64)
	if err != nil {
		return x
	}
	return v
}

func roundTo(v any, n int) float64 {
	f, _ := v.(float64)
	return fixedNumber(f, n)
}

type verboseLatLng struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

type verboseTime struct {
	SecondsFromStart float64 `json:"seconds_from_start"`
	Formatted        string  `json:"formatted"`
}

type verboseDistance struct {
	Meters     float64 `json:"meters"`
	Kilometers float64 `json:"kilometers"`
}

type verboseVelocity struct {
	MetersPerSecond   float64 `json:"meters_per_second"`
	KilometersPerHour float64 `json:"kilometers_per_hour"`
}

// sliceData is Array.prototype.slice(start, end) with the same clamping.
func sliceData(data []any, start, end int) []any {
	n := len(data)
	clamp := func(i int) int {
		if i < 0 {
			return 0
		}
		if i > n {
			return n
		}
		return i
	}
	start, end = clamp(start), clamp(end)
	if start >= end {
		return []any{}
	}
	return data[start:end]
}

// downsampleStream reduces a stream to at most maxPoints values, keeping the
// first and last point and, for numeric streams, local peaks and valleys that
// differ from their neighbourhood by more than 10%.
func downsampleStream(s *strava.Stream, maxPoints int) []any {
	data := s.Data
	if len(data) <= maxPoints {
		return data
	}
	if maxPoints < 0 {
		maxPoints = 0
	}
	step := float64(len(data)-1) / float64(maxPoints-1) // +Inf when maxPoints == 1

	if s.Type != "latlng" && s.Type != "moving" {
		nums := streamNumbers(data)
		indices := []int{0}
		contains := func(i int) bool {
			for _, x := range indices {
				if x == i {
					return true
				}
			}
			return false
		}
		for i := 1; i < maxPoints-1; i++ {
			target := int(format.Round(float64(i) * step))
			indices = append(indices, target)

			// Look at a window around the target for the local extreme.
			const window = 3
			start, end := max(1, target-window), min(len(nums)-2, target+window)
			maxIdx, minIdx := target, target
			for j := start; j <= end; j++ {
				if nums[j] > nums[maxIdx] {
					maxIdx = j
				}
				if nums[j] < nums[minIdx] {
					minIdx = j
				}
			}
			targetVal := nums[target]
			if maxIdx != target && math.Abs(nums[maxIdx]-targetVal) > targetVal*0.1 && !contains(maxIdx) {
				indices = append(indices, maxIdx)
			}
			if minIdx != target && math.Abs(nums[minIdx]-targetVal) > targetVal*0.1 && !contains(minIdx) {
				indices = append(indices, minIdx)
			}
		}
		indices = append(indices, len(data)-1)
		sorted := append([]int(nil), indices...)
		for i := 1; i < len(sorted); i++ { // insertion sort keeps the order stable
			for j := i; j > 0 && sorted[j] < sorted[j-1]; j-- {
				sorted[j], sorted[j-1] = sorted[j-1], sorted[j]
			}
		}
		unique := sorted[:0:0]
		for _, idx := range sorted {
			if len(unique) == 0 || unique[len(unique)-1] != idx {
				unique = append(unique, idx)
			}
		}
		if len(unique) > maxPoints {
			unique = unique[:maxPoints]
		}
		out := make([]any, 0, len(unique))
		for _, idx := range unique {
			out = append(out, data[idx])
		}
		return out
	}

	// latlng and moving are sampled uniformly.
	out := []any{data[0]}
	for i := 1; i < maxPoints-1; i++ {
		idx := int(format.Round(float64(i) * step))
		if idx >= 0 && idx < len(data) {
			out = append(out, data[idx])
		}
	}
	out = append(out, data[len(data)-1])
	return out
}

// calculateOptimalChunkSize picks how many points fit in a ~50KB message,
// given the number of streams and the output format.
func calculateOptimalChunkSize(totalPoints, numStreamTypes int, outputFormat string) int {
	const targetSizeKB = 50
	bytesPerPoint := 25
	maxChunkSize := 2000
	if outputFormat != "compact" {
		bytesPerPoint = 120
		maxChunkSize = 1000
	}
	bytesPerPoint *= numStreamTypes
	const overhead = 500
	targetBytes := float64(targetSizeKB * 1024)
	estimated := math.Floor((targetBytes - overhead) / float64(bytesPerPoint))
	const minChunkSize = 50
	return int(math.Max(minChunkSize, math.Min(float64(maxChunkSize), estimated)))
}

// normalizedPower estimates the weighted average power of a ride: the fourth
// root of the mean of the fourth powers of its 30-sample moving averages.
func normalizedPower(power []float64) float64 {
	const windowSize = 30
	if len(power) < windowSize {
		return 0
	}
	var sum float64
	count := 0
	for i := windowSize - 1; i < len(power); i++ {
		var window float64
		for _, p := range power[i-windowSize+1 : i+1] {
			window += p
		}
		avg := window / windowSize
		sum += avg * avg * avg * avg
		count++
	}
	return format.Round(math.Pow(sum/float64(count), 0.25))
}

// streamStats summarises every stream (min/max/avg where meaningful). It is
// computed on the original data, before any downsampling.
func streamStats(streams []strava.Stream) *statsBuilder {
	stats := newStatsBuilder()
	for i := range streams {
		s := &streams[i]
		stats.begin(s.Type, len(s.Data), s.Resolution, s.SeriesType)
		nums := streamNumbers(s.Data)
		if len(nums) == 0 {
			continue
		}
		switch s.Type {
		case "heartrate":
			stats.add("max", maxOf(nums)).add("min", minOf(nums)).add("avg", format.Round(sumOf(nums)/float64(len(nums))))
		case "watts":
			stats.add("max", maxOf(nums)).add("avg", format.Round(sumOf(nums)/float64(len(nums)))).add("normalized_power", normalizedPower(nums))
		case "velocity_smooth":
			stats.add("max_kph", format.Round(maxOf(nums)*3.6*10)/10).
				add("avg_kph", format.Round(sumOf(nums)/float64(len(nums))*3.6*10)/10)
		}
	}
	return stats
}

func maxOf(v []float64) float64 {
	m := math.Inf(-1)
	for _, x := range v {
		m = math.Max(m, x)
	}
	return m
}

func minOf(v []float64) float64 {
	m := math.Inf(1)
	for _, x := range v {
		m = math.Min(m, x)
	}
	return m
}

func sumOf(v []float64) float64 {
	var s float64
	for _, x := range v {
		s += x
	}
	return s
}

// statsBuilder builds the per-stream statistics object, keyed by stream type
// in the order the streams were returned.
type statsBuilder struct {
	obj     *jsonx.Object
	current *jsonx.Object
}

func newStatsBuilder() *statsBuilder {
	return &statsBuilder{obj: jsonx.NewObject(), current: jsonx.NewObject()}
}

func (b *statsBuilder) begin(streamType string, totalPoints int, resolution, seriesType string) *statsBuilder {
	b.current = jsonx.NewObject()
	b.current.Set("total_points", totalPoints)
	b.current.Set("resolution", resolution)
	b.current.Set("series_type", seriesType)
	b.obj.Set(streamType, b.current)
	return b
}

func (b *statsBuilder) add(key string, value any) *statsBuilder {
	b.current.Set(key, value)
	return b
}

// build returns the statistics object.
func (b *statsBuilder) build() *jsonx.Object { return b.obj }
