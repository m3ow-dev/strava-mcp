package strava

import "github.com/r-huijts/strava-mcp/internal/jsonx"

// Meta is the {id, resource_state} summary Strava embeds for the athlete and
// activity an object belongs to.
type Meta struct {
	ID            jsonx.Int `json:"id"`
	ResourceState jsonx.Int `json:"resource_state"`
}

// Gear is a bike or shoe, as attached to an athlete or an activity.
type Gear struct {
	ID                string    `json:"id"`
	Name              string    `json:"name"`
	Primary           bool      `json:"primary,omitempty"`
	ResourceState     jsonx.Int `json:"resource_state,omitempty"`
	Distance          *float64  `json:"distance,omitempty"`
	ConvertedDistance *float64  `json:"converted_distance,omitempty"`
}

// Athlete is the detailed athlete returned by GET /athlete.
type Athlete struct {
	ID                    jsonx.Int `json:"id"`
	ResourceState         jsonx.Int `json:"resource_state"`
	Username              *string   `json:"username"`
	FirstName             string    `json:"firstname"`
	LastName              string    `json:"lastname"`
	City                  *string   `json:"city"`
	State                 *string   `json:"state"`
	Country               *string   `json:"country"`
	Sex                   *string   `json:"sex"`
	Premium               bool      `json:"premium"`
	Summit                bool      `json:"summit"`
	CreatedAt             string    `json:"created_at"`
	UpdatedAt             string    `json:"updated_at"`
	ProfileMedium         string    `json:"profile_medium"`
	Profile               string    `json:"profile"`
	Weight                *float64  `json:"weight"`
	MeasurementPreference *string   `json:"measurement_preference"`
	Bikes                 []Gear    `json:"bikes"`
	Shoes                 []Gear    `json:"shoes"`
}

// Name returns "Firstname Lastname".
func (a *Athlete) Name() string {
	return a.FirstName + " " + a.LastName
}

// PrefersFeet reports whether the athlete's Strava profile uses imperial units.
func (a *Athlete) PrefersFeet() bool {
	return a.MeasurementPreference != nil && *a.MeasurementPreference == "feet"
}

// ActivityTotal aggregates one activity type over a period.
type ActivityTotal struct {
	Count            jsonx.Int  `json:"count"`
	Distance         float64    `json:"distance"`
	MovingTime       jsonx.Int  `json:"moving_time"`
	ElapsedTime      jsonx.Int  `json:"elapsed_time"`
	ElevationGain    float64    `json:"elevation_gain"`
	AchievementCount *jsonx.Int `json:"achievement_count,omitempty"`
}

// Stats is the response of GET /athletes/{id}/stats.
type Stats struct {
	BiggestRideDistance       *float64      `json:"biggest_ride_distance"`
	BiggestClimbElevationGain *float64      `json:"biggest_climb_elevation_gain"`
	RecentRideTotals          ActivityTotal `json:"recent_ride_totals"`
	RecentRunTotals           ActivityTotal `json:"recent_run_totals"`
	RecentSwimTotals          ActivityTotal `json:"recent_swim_totals"`
	YtdRideTotals             ActivityTotal `json:"ytd_ride_totals"`
	YtdRunTotals              ActivityTotal `json:"ytd_run_totals"`
	YtdSwimTotals             ActivityTotal `json:"ytd_swim_totals"`
	AllRideTotals             ActivityTotal `json:"all_ride_totals"`
	AllRunTotals              ActivityTotal `json:"all_run_totals"`
	AllSwimTotals             ActivityTotal `json:"all_swim_totals"`
}

// Totals returns the totals for a period ("recent", "ytd" or "all") and an
// activity type ("ride", "run" or "swim").
func (s *Stats) Totals(period, activityType string) ActivityTotal {
	switch period + "_" + activityType {
	case "recent_ride":
		return s.RecentRideTotals
	case "recent_run":
		return s.RecentRunTotals
	case "recent_swim":
		return s.RecentSwimTotals
	case "ytd_ride":
		return s.YtdRideTotals
	case "ytd_run":
		return s.YtdRunTotals
	case "ytd_swim":
		return s.YtdSwimTotals
	case "all_ride":
		return s.AllRideTotals
	case "all_run":
		return s.AllRunTotals
	case "all_swim":
		return s.AllSwimTotals
	}
	return ActivityTotal{}
}

// Club is a club the athlete is a member of.
type Club struct {
	ID          jsonx.Int `json:"id"`
	Name        string    `json:"name"`
	SportType   string    `json:"sport_type"`
	City        string    `json:"city"`
	State       string    `json:"state"`
	Country     string    `json:"country"`
	Private     bool      `json:"private"`
	MemberCount jsonx.Int `json:"member_count"`
	URL         *string   `json:"url"`
}

// Activity is a summary activity as listed by GET /athlete/activities.
type Activity struct {
	ID         jsonx.Int `json:"id"`
	Name       string    `json:"name"`
	Distance   float64   `json:"distance"`
	StartDate  string    `json:"start_date"`
	Type       string    `json:"type"`
	SportType  string    `json:"sport_type"`
	MovingTime jsonx.Int `json:"moving_time"`
}

// DetailedActivity is the response of GET /activities/{id}.
type DetailedActivity struct {
	ID                 jsonx.Int  `json:"id"`
	Name               string     `json:"name"`
	Distance           *float64   `json:"distance"`
	MovingTime         *jsonx.Int `json:"moving_time"`
	ElapsedTime        jsonx.Int  `json:"elapsed_time"`
	TotalElevationGain *float64   `json:"total_elevation_gain"`
	Type               string     `json:"type"`
	SportType          string     `json:"sport_type"`
	StartDateLocal     string     `json:"start_date_local"`
	AverageSpeed       *float64   `json:"average_speed"`
	MaxSpeed           *float64   `json:"max_speed"`
	AverageCadence     *float64   `json:"average_cadence"`
	AverageWatts       *float64   `json:"average_watts"`
	AverageHeartrate   *float64   `json:"average_heartrate"`
	MaxHeartrate       *float64   `json:"max_heartrate"`
	Calories           *float64   `json:"calories"`
	Description        *string    `json:"description"`
	Gear               *Gear      `json:"gear"`
	PerceivedExertion  *float64   `json:"perceived_exertion"`
	SufferScore        *float64   `json:"suffer_score"`
}

// Segment is a summary segment.
type Segment struct {
	ID            jsonx.Int  `json:"id"`
	Name          string     `json:"name"`
	ActivityType  string     `json:"activity_type"`
	Distance      float64    `json:"distance"`
	AverageGrade  float64    `json:"average_grade"`
	MaximumGrade  float64    `json:"maximum_grade"`
	ElevationHigh *float64   `json:"elevation_high"`
	ElevationLow  *float64   `json:"elevation_low"`
	ClimbCategory *jsonx.Int `json:"climb_category"`
	City          *string    `json:"city"`
	State         *string    `json:"state"`
	Country       *string    `json:"country"`
	Private       bool       `json:"private"`
	Starred       bool       `json:"starred"`
}

// DetailedSegment is the response of GET /segments/{id}.
type DetailedSegment struct {
	Segment
	CreatedAt          string    `json:"created_at"`
	TotalElevationGain *float64  `json:"total_elevation_gain"`
	EffortCount        jsonx.Int `json:"effort_count"`
	AthleteCount       jsonx.Int `json:"athlete_count"`
	StarCount          jsonx.Int `json:"star_count"`
}

// ExplorerSegment is a segment as returned by GET /segments/explore.
type ExplorerSegment struct {
	ID                jsonx.Int `json:"id"`
	Name              string    `json:"name"`
	ClimbCategory     jsonx.Int `json:"climb_category"`
	ClimbCategoryDesc string    `json:"climb_category_desc"`
	AvgGrade          float64   `json:"avg_grade"`
	ElevDifference    float64   `json:"elev_difference"`
	Distance          float64   `json:"distance"`
	Starred           bool      `json:"starred"`
}

// ExplorerResponse is the response of GET /segments/explore.
type ExplorerResponse struct {
	Segments []ExplorerSegment `json:"segments"`
}

// SegmentEffort is a detailed segment effort.
type SegmentEffort struct {
	ID               jsonx.Int  `json:"id"`
	Activity         Meta       `json:"activity"`
	Athlete          Meta       `json:"athlete"`
	Segment          Segment    `json:"segment"`
	Name             string     `json:"name"`
	ElapsedTime      jsonx.Int  `json:"elapsed_time"`
	MovingTime       jsonx.Int  `json:"moving_time"`
	StartDateLocal   string     `json:"start_date_local"`
	Distance         float64    `json:"distance"`
	AverageCadence   *float64   `json:"average_cadence"`
	AverageWatts     *float64   `json:"average_watts"`
	AverageHeartrate *float64   `json:"average_heartrate"`
	MaxHeartrate     *float64   `json:"max_heartrate"`
	KOMRank          *jsonx.Int `json:"kom_rank"`
	PRRank           *jsonx.Int `json:"pr_rank"`
	Hidden           bool       `json:"hidden"`
}

// Route is a route created by the athlete.
type Route struct {
	ID            jsonx.Int `json:"id"`
	Name          string    `json:"name"`
	Description   *string   `json:"description"`
	Distance      float64   `json:"distance"`
	ElevationGain *float64  `json:"elevation_gain"`
	Type          jsonx.Int `json:"type"`
	CreatedAt     string    `json:"created_at"`
	Segments      []Segment `json:"segments"`
}

// Stream is one time series of an activity.
type Stream struct {
	Type         string `json:"type"`
	Data         []any  `json:"data"`
	SeriesType   string `json:"series_type"`
	OriginalSize int    `json:"original_size"`
	Resolution   string `json:"resolution"`
}

// Lap is one lap of an activity.
type Lap struct {
	ID                 jsonx.Int `json:"id"`
	Name               string    `json:"name"`
	ElapsedTime        jsonx.Int `json:"elapsed_time"`
	MovingTime         jsonx.Int `json:"moving_time"`
	Distance           float64   `json:"distance"`
	TotalElevationGain *float64  `json:"total_elevation_gain"`
	AverageSpeed       *float64  `json:"average_speed"`
	MaxSpeed           *float64  `json:"max_speed"`
	AverageCadence     *float64  `json:"average_cadence"`
	AverageWatts       *float64  `json:"average_watts"`
	DeviceWatts        bool      `json:"device_watts"`
	AverageHeartrate   *float64  `json:"average_heartrate"`
	MaxHeartrate       *float64  `json:"max_heartrate"`
	LapIndex           jsonx.Int `json:"lap_index"`
}

// Zone is a single heart-rate or power zone.
type Zone struct {
	Min float64  `json:"min"`
	Max *float64 `json:"max,omitempty"`
}

// DistributionBucket is the time spent in one zone.
type DistributionBucket struct {
	Min  float64   `json:"min"`
	Max  float64   `json:"max"`
	Time jsonx.Int `json:"time"`
}

// ZoneSet is the zones of one kind, heart rate or power.
type ZoneSet struct {
	CustomZones         bool                  `json:"custom_zones"`
	Zones               []Zone                `json:"zones"`
	DistributionBuckets *[]DistributionBucket `json:"distribution_buckets,omitempty"`
}

// Zones is the response of GET /athlete/zones.
type Zones struct {
	HeartRate *ZoneSet `json:"heart_rate,omitempty"`
	Power     *ZoneSet `json:"power,omitempty"`
}

// Photo is a photo attached to an activity.
type Photo struct {
	ID        *jsonx.Int    `json:"id"`
	UniqueID  *string       `json:"unique_id"`
	URLs      *jsonx.Object `json:"urls"`
	Source    *jsonx.Int    `json:"source"`
	CreatedAt *string       `json:"created_at"`
	Location  []float64     `json:"location"`
	Caption   *string       `json:"caption"`
}

// LeaderboardEntry is one row of a segment leaderboard.
type LeaderboardEntry struct {
	AthleteName  string    `json:"athlete_name"`
	ElapsedTime  float64   `json:"elapsed_time"`
	Rank         jsonx.Int `json:"rank"`
	AverageWatts *float64  `json:"average_watts"`
	AverageHR    *float64  `json:"average_hr"`
}

// Leaderboard is the response of GET /segments/{id}/leaderboard.
type Leaderboard struct {
	EffortCount jsonx.Int          `json:"effort_count"`
	EntryCount  jsonx.Int          `json:"entry_count"`
	Entries     []LeaderboardEntry `json:"entries"`
}

// TokenResponse is the response of the OAuth token endpoint.
type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresAt    int64  `json:"expires_at"`
	Athlete      *struct {
		FirstName string `json:"firstname"`
		LastName  string `json:"lastname"`
	} `json:"athlete"`
}
