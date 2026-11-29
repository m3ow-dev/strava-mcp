package strava

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/r-huijts/strava-mcp/internal/config"
)

// fakeStrava is a scripted Strava API for tests.
type fakeStrava struct {
	api   *httptest.Server
	oauth *httptest.Server

	refreshes atomic.Int32
	seenMu    sync.Mutex
	seen      []string // bearer tokens the API was offered
	// token is the access token the API accepts.
	token atomic.Value // string
	// refresh is the refresh token the OAuth endpoint accepts; it rotates.
	refreshTok atomic.Value
	// onRefreshFail, if set, makes the token endpoint answer 400.
	refreshFails atomic.Bool
}

func newFakeStrava(t *testing.T) (*fakeStrava, *Client, *config.Store) {
	t.Helper()
	f := &fakeStrava{}
	f.token.Store("access-1")
	f.refreshTok.Store("refresh-1")

	mux := http.NewServeMux()
	mux.HandleFunc("GET /athlete", func(w http.ResponseWriter, r *http.Request) {
		f.authenticated(w, r, `{"id":42,"resource_state":3,"firstname":"Jane","lastname":"Doe","premium":true,"summit":true,"measurement_preference":"feet","shoes":[{"id":"g1","name":"Pegasus 40","primary":true,"distance":12345}]}`)
	})
	mux.HandleFunc("GET /athletes/42/stats", func(w http.ResponseWriter, r *http.Request) {
		f.authenticated(w, r, `{"biggest_ride_distance":150000.5,"biggest_climb_elevation_gain":1200.4,
			"recent_ride_totals":{"count":2,"distance":100000,"moving_time":10800,"elapsed_time":12000,"elevation_gain":500},
			"recent_run_totals":{"count":0,"distance":0,"moving_time":0,"elapsed_time":0,"elevation_gain":0},
			"recent_swim_totals":{"count":0,"distance":0,"moving_time":0,"elapsed_time":0,"elevation_gain":0},
			"ytd_ride_totals":{"count":2,"distance":100000,"moving_time":10800,"elapsed_time":12000,"elevation_gain":500},
			"ytd_run_totals":{"count":0,"distance":0,"moving_time":0,"elapsed_time":0,"elevation_gain":0},
			"ytd_swim_totals":{"count":0,"distance":0,"moving_time":0,"elapsed_time":0,"elevation_gain":0},
			"all_ride_totals":{"count":2,"distance":100000,"moving_time":10800,"elapsed_time":12000,"elevation_gain":500},
			"all_run_totals":{"count":0,"distance":0,"moving_time":0,"elapsed_time":0,"elevation_gain":0},
			"all_swim_totals":{"count":0,"distance":0,"moving_time":0,"elapsed_time":0,"elevation_gain":0}}`)
	})
	mux.HandleFunc("GET /athletes/999/stats", func(w http.ResponseWriter, r *http.Request) {
		f.authenticated(w, r, `{"message":"Record Not Found","errors":[{"resource":"Athlete","field":"id","code":"invalid"}]}`, http.StatusNotFound)
	})
	mux.HandleFunc("GET /segments/7/leaderboard", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") != "2" || r.URL.Query().Get("following") != "true" {
			http.Error(w, "missing query params", http.StatusBadRequest)
			return
		}
		f.authenticated(w, r, `{"effort_count":1500,"entry_count":3,"entries":[
			{"athlete_name":"Alice","elapsed_time":325,"moving_time":320,"start_date":"2024-06-01T10:00:00Z","rank":1,"average_watts":280,"average_hr":172},
			{"athlete_name":"Charlie","elapsed_time":3720,"moving_time":3700,"start_date":"2024-04-20T08:00:00Z","rank":3}]}`)
	})
	mux.HandleFunc("GET /segments/8/leaderboard", func(w http.ResponseWriter, r *http.Request) {
		f.authenticated(w, r, `{"message":"Payment Required"}`, http.StatusPaymentRequired)
	})
	mux.HandleFunc("GET /segments/explore", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("bounds") != "40.0,-105.3,40.1,-105.2" || r.URL.Query().Get("activity_type") != "riding" || r.URL.Query().Get("min_cat") != "2" {
			http.Error(w, "bad query: "+r.URL.RawQuery, http.StatusBadRequest)
			return
		}
		f.authenticated(w, r, `{"segments":[{"id":1,"name":"Flagstaff","climb_category":2,"climb_category_desc":"2","avg_grade":6.8,"start_latlng":[40,-105],"end_latlng":[40.01,-105],"elev_difference":300,"distance":5200,"points":"abc","starred":true}]}`)
	})
	mux.HandleFunc("PUT /segments/7/starred", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]bool
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["starred"] != true {
			http.Error(w, "bad body", http.StatusBadRequest)
			return
		}
		f.authenticated(w, r, `{"id":7,"name":"Hill","activity_type":"Ride","distance":1000,"average_grade":3.5,"maximum_grade":9,"created_at":"2020-01-01T00:00:00Z","effort_count":10,"athlete_count":5,"hazardous":false,"star_count":2,"starred":true}`)
	})
	mux.HandleFunc("GET /routes/55/export_gpx", func(w http.ResponseWriter, r *http.Request) {
		f.authenticated(w, r, `<?xml version="1.0"?><gpx/>`)
	})
	mux.HandleFunc("GET /activities/9/streams/time,watts", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("resolution") != "low" || r.URL.Query().Get("series_type") != "distance" {
			http.Error(w, "bad query", http.StatusBadRequest)
			return
		}
		f.authenticated(w, r, `[{"type":"time","data":[0,1,2],"series_type":"distance","original_size":3,"resolution":"low"},
			{"type":"watts","data":[200,205.5,210],"series_type":"distance","original_size":3,"resolution":"low"}]`)
	})
	mux.HandleFunc("GET /not-json", func(w http.ResponseWriter, r *http.Request) {
		f.authenticated(w, r, `<html>oops</html>`)
	})
	mux.HandleFunc("GET /athlete/activities", func(w http.ResponseWriter, r *http.Request) {
		page := r.URL.Query().Get("page")
		switch page {
		case "1":
			var items []map[string]any
			for i := 0; i < 3; i++ {
				items = append(items, map[string]any{"id": 1000 + i, "name": "Run", "distance": 5000.25, "start_date": "2024-12-03T20:02:12Z", "type": "Run", "sport_type": "Run", "moving_time": 4237})
			}
			f.authenticated(w, r, mustJSON(items))
		case "2":
			f.authenticated(w, r, `[{"id":7,"name":"Last","distance":10,"start_date":"2024-01-01T00:00:00Z","type":"Ride","sport_type":"Ride","moving_time":60}]`)
		default:
			f.authenticated(w, r, `[]`)
		}
	})
	f.api = httptest.NewServer(mux)
	t.Cleanup(f.api.Close)

	oauth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		if f.refreshFails.Load() || body["refresh_token"] != f.refreshTok.Load() {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"message":"Bad Request"}`))
			return
		}
		f.refreshes.Add(1)
		f.refreshTok.Store("refresh-rotated")
		f.token.Store("access-2")
		_, _ = w.Write([]byte(`{"access_token":"access-2","refresh_token":"refresh-rotated","expires_at":1900000000,"athlete":{"firstname":"Jane","lastname":"Doe"}}`))
	}))
	f.oauth = oauth
	t.Cleanup(f.oauth.Close)

	store := config.NewStore(t.TempDir() + "/config.json")
	t.Setenv(config.EnvAccessToken, "access-1")
	t.Setenv(config.EnvRefreshToken, "refresh-1")
	t.Setenv(config.EnvClientID, "client-id")
	t.Setenv(config.EnvClientSecret, "client-secret")
	c := NewClient(store, testLogger(t))
	c.BaseURL = f.api.URL
	c.TokenURL = f.oauth.URL
	c.PageDelay = 0
	return f, c, store
}

// authenticated writes body if the request carries the current token.
func (f *fakeStrava) authenticated(w http.ResponseWriter, r *http.Request, body string, status ...int) {
	f.recordToken(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if r.Header.Get("Authorization") != "Bearer "+f.token.Load().(string) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"message":"Authorization Error"}`))
		return
	}
	if len(status) > 0 {
		w.WriteHeader(status[0])
	}
	_, _ = w.Write([]byte(body))
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestClientHappyPath(t *testing.T) {
	_, c, _ := newFakeStrava(t)
	ctx := context.Background()

	athlete, err := c.GetAuthenticatedAthlete(ctx)
	if err != nil {
		t.Fatalf("GetAuthenticatedAthlete: %v", err)
	}
	if athlete.ID != 42 || athlete.Name() != "Jane Doe" || !athlete.PrefersFeet() || len(athlete.Shoes) != 1 {
		t.Errorf("athlete decoded as %#v", athlete)
	}

	stats, err := c.GetAthleteStats(ctx, 42)
	if err != nil {
		t.Fatalf("GetAthleteStats: %v", err)
	}
	if got := stats.Totals("recent", "ride"); got.Count != 2 || got.Distance != 100000 {
		t.Errorf("recent ride totals = %#v", got)
	}
	if got := stats.Totals("ytd", "ride"); got.MovingTime != 10800 {
		t.Errorf("ytd ride totals = %#v", got)
	}

	board, err := c.GetSegmentLeaderboard(ctx, 7, LeaderboardParams{Page: 2, Following: true})
	if err != nil || board.EffortCount != 1500 || len(board.Entries) != 2 {
		t.Fatalf("GetSegmentLeaderboard: %v, %#v", err, board)
	}
	if board.Entries[1].AverageWatts != nil {
		t.Errorf("Charlie has no watts: %#v", board.Entries[1])
	}

	explored, err := c.ExploreSegments(ctx, "40.0,-105.3,40.1,-105.2", "riding", intPtr(2), nil)
	if err != nil || len(explored.Segments) != 1 || !explored.Segments[0].Starred {
		t.Fatalf("ExploreSegments: %v, %#v", err, explored)
	}
	if _, err := c.ExploreSegments(ctx, "nope", "riding", nil, nil); err == nil || !strings.Contains(err.Error(), "Valid bounds") {
		t.Errorf("invalid bounds should be rejected, got %v", err)
	}

	segment, err := c.StarSegment(ctx, 7, true)
	if err != nil || !segment.Starred || segment.EffortCount != 10 {
		t.Fatalf("StarSegment: %v, %#v", err, segment)
	}

	gpx, err := c.ExportRouteGPX(ctx, "55")
	if err != nil || gpx != `<?xml version="1.0"?><gpx/>` {
		t.Fatalf("ExportRouteGPX: %v, %q", err, gpx)
	}

	streams, err := c.GetActivityStreams(ctx, "9", []string{"time", "watts"}, "low", "distance")
	if err != nil || len(streams) != 2 || streams[1].Data[1] != 205.5 {
		t.Fatalf("GetActivityStreams: %v, %#v", err, streams)
	}
}

func TestClientRefreshesExpiredToken(t *testing.T) {
	ctx := context.Background()
	f, c, store := newFakeStrava(t)
	f.token.Store("expired") // the API now rejects access-1

	athlete, err := c.GetAuthenticatedAthlete(ctx)
	if err != nil {
		t.Fatalf("GetAuthenticatedAthlete after expiry: %v", err)
	}
	if athlete.ID != 42 {
		t.Errorf("athlete = %#v", athlete)
	}
	if f.refreshes.Load() != 1 {
		t.Errorf("token refreshed %d times, want 1", f.refreshes.Load())
	}
	if got := store.AccessToken(); got != "access-2" {
		t.Errorf("AccessToken() = %q, want the refreshed token", got)
	}
	if cfg := store.Load(); cfg.RefreshToken != "refresh-rotated" || cfg.ExpiresAt != 1900000000 {
		t.Errorf("tokens not persisted: %#v", cfg)
	}
}

func TestClientRefreshFailureIsReported(t *testing.T) {
	ctx := context.Background()
	f, c, _ := newFakeStrava(t)
	f.token.Store("expired")
	f.refreshFails.Store(true)

	_, err := c.GetRecentActivities(ctx, 5)
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Status != 401 {
		t.Fatalf("want a 401 *Error, got %v (%T)", err, err)
	}
	msg := err.Error()
	if !strings.HasPrefix(msg, "Strava API Error in getAllActivities (401): ") || !strings.Contains(msg, "token refresh failed") {
		t.Errorf("error = %q", msg)
	}
}

func TestClientRefreshWithoutCredentials(t *testing.T) {
	_, c, _ := newFakeStrava(t)
	t.Setenv(config.EnvClientID, "")
	t.Setenv(config.EnvClientSecret, "")

	unauthorized := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer unauthorized.Close()
	c.BaseURL = unauthorized.URL

	_, err := c.GetRecentActivities(context.Background(), 5)
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Status != 401 || apiErr.Refresh == nil ||
		!strings.Contains(apiErr.Refresh.Error(), "Missing refresh credentials") {
		t.Errorf("want a 401 with a 'Missing refresh credentials' refresh error, got %v", err)
	}
}

func TestClientErrors(t *testing.T) {
	ctx := context.Background()
	_, c, _ := newFakeStrava(t)

	_, err := c.GetAthleteStats(ctx, 999)
	if !IsNotFound(err) || !strings.Contains(err.Error(), "(404): Record Not Found") {
		t.Errorf("404: %v", err)
	}

	_, err = c.GetSegmentLeaderboard(ctx, 8, LeaderboardParams{})
	if !IsSubscriptionRequired(err) || !strings.HasPrefix(err.Error(), "SUBSCRIPTION_REQUIRED:") {
		t.Errorf("402: %v", err)
	}

	var athlete Athlete
	_, err = c.getJSON(ctx, "broken", "not-json", nil, &athlete)
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Status != 0 || !strings.Contains(err.Error(), "invalid data format received from Strava API") {
		t.Errorf("non-JSON body: %v", err)
	}

	if _, err := c.GetActivityByID(ctx, 0); err == nil {
		t.Errorf("activity id 0 should be rejected")
	}
	if _, err := c.GetAthleteStats(ctx, 0); err == nil {
		t.Errorf("athlete id 0 should be rejected")
	}
	if IsRateLimited(errors.New("Strava API Error in x (429): Rate Limit Exceeded")) != true {
		t.Errorf("429 should be classified as rate limited")
	}
}

func TestClientWithoutToken(t *testing.T) {
	ctx := context.Background()
	_, c, _ := newFakeStrava(t)
	t.Setenv(config.EnvAccessToken, "")
	_, err := c.GetAuthenticatedAthlete(ctx)
	var apiErr *Error
	if !errors.As(err, &apiErr) || !errors.Is(err, ErrTokenRequired) {
		t.Errorf("want ErrTokenRequired, got %v", err)
	}
}

func TestClientNetworkError(t *testing.T) {
	ctx := context.Background()
	_, c, _ := newFakeStrava(t)
	c.BaseURL = "http://127.0.0.1:1/api/v3"
	_, err := c.GetAuthenticatedAthlete(ctx)
	if err == nil || !strings.HasPrefix(err.Error(), "An unexpected error occurred in getAuthenticatedAthlete: ") {
		t.Errorf("network error = %v", err)
	}
}

func TestListActivitiesPaginates(t *testing.T) {
	_, c, _ := newFakeStrava(t)
	ctx := context.Background()

	// Page 1 comes back full, page 2 short: the fields the tools filter on
	// survive decoding.
	first, err := c.ListActivities(ctx, 1, 3, 1733011200, 1732924800)
	if err != nil || len(first) != 3 {
		t.Fatalf("page 1: %v, %d activities", err, len(first))
	}
	if a := first[0]; a.Type != "Run" || a.SportType != "Run" || a.MovingTime != 4237 || a.Distance != 5000.25 {
		t.Errorf("type/sport_type/moving_time not preserved: %#v", a)
	}
	second, err := c.ListActivities(ctx, 2, 3, 1733011200, 1732924800)
	if err != nil || len(second) != 1 || second[0].ID != 7 {
		t.Fatalf("page 2: %v, %+v", err, second)
	}
	third, err := c.ListActivities(ctx, 3, 3, 0, 0)
	if err != nil || len(third) != 0 {
		t.Fatalf("page 3: %v, %d", err, len(third))
	}
}

func TestPause(t *testing.T) {
	_, c, _ := newFakeStrava(t)
	c.PageDelay = 0
	if err := c.Pause(context.Background()); err != nil {
		t.Errorf("a zero delay must not wait or fail: %v", err)
	}

	c.PageDelay = time.Minute
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := c.Pause(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("Pause must return as soon as ctx is done, got %v", err)
	}

	c.PageDelay = 5 * time.Millisecond
	if err := c.Pause(context.Background()); err != nil {
		t.Errorf("Pause: %v", err)
	}
}

func TestExchangeAuthorizationCode(t *testing.T) {
	f, c, _ := newFakeStrava(t)
	// The fake OAuth endpoint only checks refresh_token; a code exchange has none.
	f.refreshTok.Store("")
	f.refreshFails.Store(false)
	tok, err := c.ExchangeAuthorizationCode(context.Background(), "client-id", "client-secret", "code-123")
	if err != nil {
		t.Fatalf("ExchangeAuthorizationCode: %v", err)
	}
	if tok.AccessToken == "" || tok.Athlete.FirstName != "Jane" {
		t.Errorf("token response = %#v", tok)
	}
}

func TestModelsDecodeLeniently(t *testing.T) {
	var lap Lap
	// Numeric fields written as "600.0" or as strings must still decode.
	in := `{"id":"5","resource_state":2,"name":"Lap 1","elapsed_time":600.0,"moving_time":"590","distance":1000,"lap_index":1,"average_watts":null}`
	if err := json.Unmarshal([]byte(in), &lap); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if lap.ID != 5 || lap.ElapsedTime != 600 || lap.MovingTime != 590 || lap.AverageWatts != nil {
		t.Errorf("lap = %#v", lap)
	}
}

func testLogger(t *testing.T) *slog.Logger {
	t.Helper()
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func intPtr(i int) *int { return &i }

// seenByAPI returns the bearer tokens the fake API has been offered so far.
func (f *fakeStrava) seenByAPI() []string {
	f.seenMu.Lock()
	defer f.seenMu.Unlock()
	return append([]string(nil), f.seen...)
}

// recordToken notes a token offered to the fake API.
func (f *fakeStrava) recordToken(token string) {
	f.seenMu.Lock()
	f.seen = append(f.seen, token)
	f.seenMu.Unlock()
}

func TestClientRenewsStaleTokenBeforeRequest(t *testing.T) {
	f, c, store := newFakeStrava(t)
	f.token.Store("access-2") // the API now only accepts a renewed token
	// The stored token is past its expiry.
	if err := store.Save(config.Config{ExpiresAt: time.Now().Add(-time.Hour).Unix()}); err != nil {
		t.Fatal(err)
	}

	athlete, err := c.GetAuthenticatedAthlete(context.Background())
	if err != nil || athlete.ID != 42 {
		t.Fatalf("GetAuthenticatedAthlete with a stale token: %v, %+v", err, athlete)
	}
	if f.refreshes.Load() != 1 {
		t.Errorf("token refreshed %d times, want 1", f.refreshes.Load())
	}
	// The stale token never reached the API: the renewal happened first.
	if seen := f.seenByAPI(); len(seen) != 1 || seen[0] != "access-2" {
		t.Errorf("API was offered tokens %v, want exactly [access-2]", seen)
	}
	if got := store.Load(); got.AccessToken != "access-2" || got.ExpiresAt != 1900000000 {
		t.Errorf("renewed tokens not persisted: %#v", got)
	}
}

func TestClientRenewsOnceForConcurrentCallers(t *testing.T) {
	f, c, store := newFakeStrava(t)
	f.token.Store("access-2")
	if err := store.Save(config.Config{ExpiresAt: time.Now().Add(-time.Hour).Unix()}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 6)
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := c.GetAuthenticatedAthlete(context.Background())
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent call: %v", err)
		}
	}
	if f.refreshes.Load() != 1 {
		t.Errorf("token refreshed %d times for 6 callers, want 1", f.refreshes.Load())
	}
}

func TestClientDoesNotRenewFreshTokenRefusedWith401(t *testing.T) {
	f, c, store := newFakeStrava(t)
	f.token.Store("some-other-token") // rejects access-1 although it has not expired
	if err := store.Save(config.Config{ExpiresAt: time.Now().Add(4 * time.Hour).Unix()}); err != nil {
		t.Fatal(err)
	}

	_, err := c.GetAuthenticatedAthlete(context.Background())
	if !IsAccessRestricted(err) {
		t.Fatalf("want an access-restricted error, got %v", err)
	}
	if f.refreshes.Load() != 0 {
		t.Errorf("a valid token was needlessly refreshed %d times", f.refreshes.Load())
	}
	if n := len(f.seenByAPI()); n != 1 {
		t.Errorf("the request was sent %d times, want 1 (no retry)", n)
	}
	if msg := err.Error(); !strings.Contains(msg, "(401): Authorization Error (the access token is valid, so refreshing it will not help)") {
		t.Errorf("error = %q", msg)
	}
}

func TestClientForbiddenIsAccessRestricted(t *testing.T) {
	f, c, store := newFakeStrava(t)
	if err := store.Save(config.Config{ExpiresAt: time.Now().Add(4 * time.Hour).Unix()}); err != nil {
		t.Fatal(err)
	}
	forbidden := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"Forbidden","errors":[]}`))
	}))
	defer forbidden.Close()
	c.BaseURL = forbidden.URL

	_, err := c.GetSegmentLeaderboard(context.Background(), 7, LeaderboardParams{})
	if !IsAccessRestricted(err) || HTTPStatus(err) != 403 {
		t.Errorf("403 for a valid token should count as access restricted, got %v", err)
	}
	if f.refreshes.Load() != 0 {
		t.Errorf("403 must not trigger a refresh")
	}
}
