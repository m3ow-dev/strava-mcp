// Package strava is a client for the Strava API v3.
//
// Every call authenticates with the access token held by the config store.
// A token that has expired is renewed before the request that needs it.
// Failures are reported as [*Error] values whose text matches what the
// original TypeScript client produced.
package strava

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/r-huijts/strava-mcp/internal/config"
)

const (
	// DefaultBaseURL is the root of Strava API v3. Strava has announced a move
	// to https://api-v3.strava.com, available from 4 January 2027; until then
	// this address keeps working, and STRAVA_API_URL overrides it.
	DefaultBaseURL = "https://www.strava.com/api/v3"
	// DefaultTokenURL is Strava's OAuth token endpoint.
	DefaultTokenURL = "https://www.strava.com/oauth/token"
	// AuthorizeURL is Strava's OAuth authorization page.
	AuthorizeURL = "https://www.strava.com/oauth/authorize"

	defaultUserAgent = "strava-mcp"
	maxBodySize      = 64 << 20
)

var boundsRE = regexp.MustCompile(`^-?\d+(\.\d+)?,-?\d+(\.\d+)?,-?\d+(\.\d+)?,-?\d+(\.\d+)?$`)

// Client talks to the Strava API on behalf of the configured athlete.
type Client struct {
	BaseURL   string
	TokenURL  string
	HTTP      *http.Client
	UserAgent string
	Store     *config.Store
	Logger    *slog.Logger
	// PageDelay is the pause Pause waits for between pages of the activity
	// history, to stay clear of Strava's rate limits.
	PageDelay time.Duration

	refreshMu sync.Mutex
}

// NewClient returns a client that uses the tokens in store.
func NewClient(store *config.Store, logger *slog.Logger) *Client {
	if logger == nil {
		logger = slog.Default()
	}
	return &Client{
		BaseURL:   DefaultBaseURL,
		TokenURL:  DefaultTokenURL,
		HTTP:      &http.Client{Timeout: 60 * time.Second},
		UserAgent: defaultUserAgent,
		Store:     store,
		Logger:    logger,
		PageDelay: 100 * time.Millisecond,
	}
}

// request describes one HTTP call to the API.
type request struct {
	method string
	path   string // relative to BaseURL, without a leading slash
	query  url.Values
	body   []byte // JSON body, if any
	text   bool   // expect a plain-text (XML) response
}

// refreshMargin is how long before its expiry an access token is renewed, to
// cover clock differences between this machine and Strava.
const refreshMargin = 60 * time.Second

// tokenExpired reports whether an access token with the given expiry (Unix
// seconds, 0 when unknown) has expired or is about to.
func tokenExpired(expiresAt int64) bool {
	return expiresAt != 0 && time.Now().Add(refreshMargin).Unix() >= expiresAt
}

// tokenState is what the client knows about the validity of an access token.
type tokenState int

const (
	// tokenUnknown means no expiry is recorded, as for tokens supplied through
	// the environment: the client can only find out from Strava's answer.
	tokenUnknown tokenState = iota
	// tokenFresh means the recorded expiry is still ahead.
	tokenFresh
	// tokenStale means the recorded expiry has passed.
	tokenStale
)

func tokenStateAt(expiresAt int64) tokenState {
	switch {
	case expiresAt == 0:
		return tokenUnknown
	case tokenExpired(expiresAt):
		return tokenStale
	}
	return tokenFresh
}

// do sends an authenticated request and returns the body of a 2xx response.
//
// It follows the flow Strava recommends: an access token that has expired is
// refreshed *before* the request, and a token that has not expired is used as
// is. That matters because Strava also answers 401 "Authorization Error" for
// endpoints outside the application's access tier; refreshing cannot change
// that, so it is not attempted and the error records that the token was valid
// (see [Error.TokenValid]). Tokens without a known expiry get a single
// refresh-and-retry on 401.
func (c *Client) do(ctx context.Context, op string, r request) ([]byte, error) {
	cfg := c.Store.Load()
	if cfg.AccessToken == "" {
		return nil, &Error{Context: op, Err: ErrTokenRequired}
	}
	token, state := cfg.AccessToken, tokenStateAt(cfg.ExpiresAt)

	// Renew a stale token up front. If that fails the request is still sent
	// with the stale token, in case the local clock is simply wrong.
	var refreshErr error
	if state == tokenStale {
		if refreshErr = c.refresh(ctx); refreshErr == nil {
			cfg = c.Store.Load()
			token, state = cfg.AccessToken, tokenStateAt(cfg.ExpiresAt)
		}
	}

	body, status, err := c.send(ctx, token, r)
	if err != nil {
		return nil, &Error{Context: op, Err: err}
	}
	if status != http.StatusUnauthorized {
		return c.outcome(op, body, status)
	}

	switch state {
	case tokenFresh:
		// Strava refused a token that has not expired: refreshing cannot help.
		return nil, &Error{Context: op, Status: status, Message: statusMessage(body, status), TokenValid: true}
	case tokenUnknown:
		// Find out whether a renewal helps: one refresh, one retry.
		if refreshErr = c.refresh(ctx); refreshErr != nil {
			c.Logger.Error("token refresh failed", "op", op, "error", refreshErr)
			break
		}
		if body, status, err = c.send(ctx, c.Store.AccessToken(), r); err != nil {
			return nil, &Error{Context: op, Err: err}
		}
		if status == http.StatusUnauthorized {
			// The renewed token was refused as well; it is valid, the endpoint is not allowed.
			return nil, &Error{Context: op, Status: status, Message: statusMessage(body, status), TokenValid: true}
		}
	}
	// Still refused: either the renewal failed, or the request went out with a
	// stale token because the renewal failed earlier.
	if status == http.StatusUnauthorized {
		return nil, &Error{Context: op, Status: status, Message: statusMessage(body, status), Refresh: refreshErr}
	}
	return c.outcome(op, body, status)
}

// outcome turns a completed response into a body or an error.
func (c *Client) outcome(op string, body []byte, status int) ([]byte, error) {
	if status == http.StatusUnauthorized {
		// An unexpired token was refused: the credentials are fine, the
		// endpoint is what Strava declined.
		return nil, &Error{Context: op, Status: status, Message: statusMessage(body, status), TokenValid: true}
	}
	if status == http.StatusPaymentRequired {
		c.Logger.Warn("Strava subscription required", "op", op)
		return nil, &SubscriptionError{Context: op}
	}
	if status < 200 || status >= 300 {
		msg := statusMessage(body, status)
		c.Logger.Error("Strava API request failed", "op", op, "status", status, "message", msg)
		// 403 forbids a recognised athlete an endpoint; the token itself is valid.
		return nil, &Error{Context: op, Status: status, Message: msg, TokenValid: status == http.StatusForbidden}
	}
	return body, nil
}

// send performs the HTTP call itself and returns the raw response.
func (c *Client) send(ctx context.Context, token string, r request) ([]byte, int, error) {
	u := strings.TrimSuffix(c.BaseURL, "/") + "/" + strings.TrimPrefix(r.path, "/")
	if len(r.query) > 0 {
		u += "?" + r.query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, r.method, u, bytes.NewReader(r.body))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", c.UserAgent)
	if !r.text {
		req.Header.Set("Accept", "application/json")
	}
	if r.body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodySize))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	return body, resp.StatusCode, nil
}

// statusMessage extracts Strava's error message from a response body.
func statusMessage(body []byte, status int) string {
	var payload struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &payload) == nil && payload.Message != "" {
		return payload.Message
	}
	return fmt.Sprintf("Request failed with status code %d", status)
}

// refresh exchanges the stored refresh token for a new token pair. Concurrent
// callers share a single exchange: a caller that acquires the lock after
// another has just renewed an unexpired token simply uses that token.
func (c *Client) refresh(ctx context.Context) error {
	c.refreshMu.Lock()
	defer c.refreshMu.Unlock()

	cfg := c.Store.Load()
	if cfg.ExpiresAt != 0 && !tokenExpired(cfg.ExpiresAt) {
		return nil // renewed by another caller meanwhile
	}
	if cfg.RefreshToken == "" || cfg.ClientID == "" || cfg.ClientSecret == "" {
		return errors.New("Missing refresh credentials. Please connect your Strava account first using the 'connect-strava' tool.")
	}
	c.Logger.Info("refreshing Strava access token")
	tok, err := c.exchange(ctx, map[string]string{
		"client_id":     cfg.ClientID,
		"client_secret": cfg.ClientSecret,
		"refresh_token": cfg.RefreshToken,
		"grant_type":    "refresh_token",
	})
	if err != nil {
		return fmt.Errorf("Failed to refresh Strava access token: %w", err)
	}
	if tok.AccessToken == "" || tok.RefreshToken == "" {
		return errors.New("Failed to refresh Strava access token: refresh response missing required tokens")
	}
	if err := c.Store.UpdateTokens(tok.AccessToken, tok.RefreshToken, tok.ExpiresAt); err != nil {
		// The tokens are in use for this session; only persistence failed.
		c.Logger.Warn("could not persist refreshed tokens", "error", err)
	}
	c.Logger.Info("token refreshed", "expires", time.Unix(tok.ExpiresAt, 0).Format(time.RFC3339))
	return nil
}

// exchange posts a grant to the OAuth token endpoint.
func (c *Client) exchange(ctx context.Context, payload map[string]string) (*TokenResponse, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.TokenURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.UserAgent)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBodySize))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// Callers add their own context; the body message is what Strava
		// shows users (e.g. "Authorization Error" or a bad client secret).
		return nil, errors.New(statusMessage(data, resp.StatusCode))
	}
	var tok TokenResponse
	if err := json.Unmarshal(data, &tok); err != nil {
		return nil, fmt.Errorf("invalid token response: %w", err)
	}
	return &tok, nil
}

// ExchangeAuthorizationCode trades the code from the OAuth redirect for tokens.
func (c *Client) ExchangeAuthorizationCode(ctx context.Context, clientID, clientSecret, code string) (*TokenResponse, error) {
	return c.exchange(ctx, map[string]string{
		"client_id":     clientID,
		"client_secret": clientSecret,
		"code":          code,
		"grant_type":    "authorization_code",
	})
}

// getJSON performs a GET and decodes the response into out (if non-nil). It
// also returns the raw response, for tools that echo it back verbatim.
func (c *Client) getJSON(ctx context.Context, op, path string, query url.Values, out any) (json.RawMessage, error) {
	body, err := c.do(ctx, op, request{method: http.MethodGet, path: path, query: query})
	if err != nil {
		return nil, err
	}
	if out != nil {
		if err := json.Unmarshal(body, out); err != nil {
			return nil, &Error{Context: op, Err: fmt.Errorf("invalid data format received from Strava API: %w", err)}
		}
	}
	return body, nil
}

// GetAuthenticatedAthlete fetches the profile of the authenticated athlete.
func (c *Client) GetAuthenticatedAthlete(ctx context.Context) (*Athlete, error) {
	var athlete Athlete
	_, err := c.getJSON(ctx, "getAuthenticatedAthlete", "athlete", nil, &athlete)
	if err != nil {
		return nil, err
	}
	return &athlete, nil
}

// GetAthleteStats fetches the activity statistics of an athlete.
func (c *Client) GetAthleteStats(ctx context.Context, athleteID int64) (*Stats, error) {
	if athleteID == 0 {
		return nil, errors.New("Athlete ID is required to fetch stats.")
	}
	var stats Stats
	_, err := c.getJSON(ctx, fmt.Sprintf("getAthleteStats for ID %d", athleteID), fmt.Sprintf("athletes/%d/stats", athleteID), nil, &stats)
	if err != nil {
		return nil, err
	}
	return &stats, nil
}

// ListActivities fetches one page of the authenticated athlete's activities.
// before and after are Unix timestamps in seconds; pass 0 to leave them out.
func (c *Client) ListActivities(ctx context.Context, page, perPage int, before, after int64) ([]Activity, error) {
	query := url.Values{}
	query.Set("page", strconv.Itoa(page))
	query.Set("per_page", strconv.Itoa(perPage))
	if before != 0 {
		query.Set("before", strconv.FormatInt(before, 10))
	}
	if after != 0 {
		query.Set("after", strconv.FormatInt(after, 10))
	}
	var activities []Activity
	_, err := c.getJSON(ctx, "getAllActivities", "athlete/activities", query, &activities)
	if err != nil {
		return nil, err
	}
	return activities, nil
}

// GetRecentActivities fetches the athlete's most recent activities.
func (c *Client) GetRecentActivities(ctx context.Context, perPage int) ([]Activity, error) {
	return c.ListActivities(ctx, 1, perPage, 0, 0)
}

// Pause waits for PageDelay, the courtesy gap between requests when walking
// the activity history, or until ctx is done.
func (c *Client) Pause(ctx context.Context) error {
	if c.PageDelay <= 0 {
		return nil
	}
	timer := time.NewTimer(c.PageDelay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// GetActivityByID fetches one activity in detail.
func (c *Client) GetActivityByID(ctx context.Context, activityID int64) (*DetailedActivity, error) {
	if activityID == 0 {
		return nil, errors.New("Activity ID is required to fetch details.")
	}
	var activity DetailedActivity
	_, err := c.getJSON(ctx, fmt.Sprintf("getActivityById for ID %d", activityID), fmt.Sprintf("activities/%d", activityID), nil, &activity)
	if err != nil {
		return nil, err
	}
	return &activity, nil
}

// ListAthleteClubs lists the clubs the athlete belongs to.
func (c *Client) ListAthleteClubs(ctx context.Context) ([]Club, error) {
	var clubs []Club
	_, err := c.getJSON(ctx, "listAthleteClubs", "athlete/clubs", nil, &clubs)
	if err != nil {
		return nil, err
	}
	return clubs, nil
}

// ListStarredSegments lists the segments the athlete starred.
func (c *Client) ListStarredSegments(ctx context.Context) ([]Segment, error) {
	var segments []Segment
	_, err := c.getJSON(ctx, "listStarredSegments", "segments/starred", nil, &segments)
	if err != nil {
		return nil, err
	}
	return segments, nil
}

// GetSegmentByID fetches one segment in detail.
func (c *Client) GetSegmentByID(ctx context.Context, segmentID int64) (*DetailedSegment, error) {
	if segmentID == 0 {
		return nil, errors.New("Segment ID is required.")
	}
	var segment DetailedSegment
	_, err := c.getJSON(ctx, fmt.Sprintf("getSegmentById for ID %d", segmentID), fmt.Sprintf("segments/%d", segmentID), nil, &segment)
	if err != nil {
		return nil, err
	}
	return &segment, nil
}

// ExploreSegments searches for popular segments inside bounds, a
// "south,lat,north,lng" style comma-separated string. activityType, minCat
// and maxCat are optional filters.
//
// Since 1 September 2026 Strava serves this endpoint only to applications in
// its Extended Access Tier; for others it answers 401 although the token is
// valid, which is reported as an [*Error] with TokenValid set.
func (c *Client) ExploreSegments(ctx context.Context, bounds, activityType string, minCat, maxCat *int) (*ExplorerResponse, error) {
	if !boundsRE.MatchString(bounds) {
		return nil, errors.New("Valid bounds (lat,lng,lat,lng) are required for exploring segments.")
	}
	query := url.Values{"bounds": {bounds}}
	if activityType != "" {
		query.Set("activity_type", activityType)
	}
	if minCat != nil {
		query.Set("min_cat", strconv.Itoa(*minCat))
	}
	if maxCat != nil {
		query.Set("max_cat", strconv.Itoa(*maxCat))
	}
	var resp ExplorerResponse
	_, err := c.getJSON(ctx, fmt.Sprintf("exploreSegments with bounds %s", bounds), "segments/explore", query, &resp)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// StarSegment stars or unstars a segment and returns the updated segment.
func (c *Client) StarSegment(ctx context.Context, segmentID int64, starred bool) (*DetailedSegment, error) {
	if segmentID == 0 {
		return nil, errors.New("Segment ID is required to star/unstar.")
	}
	body, _ := json.Marshal(map[string]bool{"starred": starred})
	op := fmt.Sprintf("starSegment for ID %d with starred=%t", segmentID, starred)
	data, err := c.do(ctx, op, request{method: http.MethodPut, path: fmt.Sprintf("segments/%d/starred", segmentID), body: body})
	if err != nil {
		return nil, err
	}
	var segment DetailedSegment
	if err := json.Unmarshal(data, &segment); err != nil {
		return nil, &Error{Context: op, Err: fmt.Errorf("invalid data format received from Strava API: %w", err)}
	}
	return &segment, nil
}

// GetSegmentEffort fetches one segment effort in detail.
func (c *Client) GetSegmentEffort(ctx context.Context, effortID int64) (*SegmentEffort, error) {
	if effortID == 0 {
		return nil, errors.New("Segment Effort ID is required to fetch details.")
	}
	var effort SegmentEffort
	_, err := c.getJSON(ctx, fmt.Sprintf("getSegmentEffort for ID %d", effortID), fmt.Sprintf("segment_efforts/%d", effortID), nil, &effort)
	if err != nil {
		return nil, err
	}
	return &effort, nil
}

// SegmentEffortsParams filters ListSegmentEfforts. Dates are ISO 8601.
type SegmentEffortsParams struct {
	StartDateLocal string
	EndDateLocal   string
	PerPage        int
}

// ListSegmentEfforts lists the athlete's efforts on a segment.
func (c *Client) ListSegmentEfforts(ctx context.Context, segmentID int64, params SegmentEffortsParams) ([]SegmentEffort, error) {
	if segmentID == 0 {
		return nil, errors.New("Segment ID is required to list efforts.")
	}
	query := url.Values{"segment_id": {strconv.FormatInt(segmentID, 10)}}
	if params.StartDateLocal != "" {
		query.Set("start_date_local", params.StartDateLocal)
	}
	if params.EndDateLocal != "" {
		query.Set("end_date_local", params.EndDateLocal)
	}
	if params.PerPage > 0 {
		query.Set("per_page", strconv.Itoa(params.PerPage))
	}
	var efforts []SegmentEffort
	_, err := c.getJSON(ctx, fmt.Sprintf("listSegmentEfforts for segment ID %d", segmentID), "segment_efforts", query, &efforts)
	if err != nil {
		return nil, err
	}
	return efforts, nil
}

// ListAthleteRoutes lists the routes the athlete created.
func (c *Client) ListAthleteRoutes(ctx context.Context, page, perPage int) ([]Route, error) {
	query := url.Values{
		"page":     {strconv.Itoa(page)},
		"per_page": {strconv.Itoa(perPage)},
	}
	var routes []Route
	_, err := c.getJSON(ctx, "listAthleteRoutes", "athlete/routes", query, &routes)
	if err != nil {
		return nil, err
	}
	return routes, nil
}

// GetRouteByID fetches one route.
func (c *Client) GetRouteByID(ctx context.Context, routeID string) (*Route, error) {
	var route Route
	_, err := c.getJSON(ctx, fmt.Sprintf("fetching route %s", routeID), "routes/"+routeID, nil, &route)
	if err != nil {
		return nil, err
	}
	return &route, nil
}

// exportRoute fetches a route in a device format (GPX or TCX) as XML text.
func (c *Client) exportRoute(ctx context.Context, routeID, format, op string) (string, error) {
	body, err := c.do(ctx, fmt.Sprintf(op, routeID), request{
		method: http.MethodGet,
		path:   fmt.Sprintf("routes/%s/export_%s", routeID, format),
		text:   true,
	})
	if err != nil {
		return "", err
	}
	return string(body), nil
}

// ExportRouteGPX fetches a route as GPX.
func (c *Client) ExportRouteGPX(ctx context.Context, routeID string) (string, error) {
	return c.exportRoute(ctx, routeID, "gpx", "exporting route %s as GPX")
}

// ExportRouteTCX fetches a route as TCX.
func (c *Client) ExportRouteTCX(ctx context.Context, routeID string) (string, error) {
	return c.exportRoute(ctx, routeID, "tcx", "exporting route %s as TCX")
}

// GetActivityStreams fetches time series for an activity. types lists the
// streams to request; resolution ("low", "medium" or "high") and seriesType
// ("distance" or "time") are sent when non-empty.
func (c *Client) GetActivityStreams(ctx context.Context, activityID string, types []string, resolution, seriesType string) ([]Stream, error) {
	query := url.Values{}
	if resolution != "" {
		query.Set("resolution", resolution)
	}
	if seriesType != "" {
		query.Set("series_type", seriesType)
	}
	path := fmt.Sprintf("activities/%s/streams/%s", activityID, strings.Join(types, ","))
	var streams []Stream
	_, err := c.getJSON(ctx, fmt.Sprintf("getActivityStreams(%s)", activityID), path, query, &streams)
	if err != nil {
		return nil, err
	}
	return streams, nil
}

// GetActivityLaps fetches the laps of an activity. It also returns the raw
// response, which the laps tool echoes back in full.
func (c *Client) GetActivityLaps(ctx context.Context, activityID string) ([]Lap, json.RawMessage, error) {
	var laps []Lap
	raw, err := c.getJSON(ctx, fmt.Sprintf("getActivityLaps(%s)", activityID), fmt.Sprintf("activities/%s/laps", activityID), nil, &laps)
	if err != nil {
		return nil, nil, err
	}
	return laps, raw, nil
}

// GetAthleteZones fetches the athlete's heart-rate and power zones, together
// with the raw response.
func (c *Client) GetAthleteZones(ctx context.Context) (*Zones, json.RawMessage, error) {
	var zones Zones
	raw, err := c.getJSON(ctx, "getAthleteZones", "athlete/zones", nil, &zones)
	if err != nil {
		return nil, nil, err
	}
	return &zones, raw, nil
}

// GetActivityPhotos fetches the photos of an activity, together with the raw
// response. size is the photo edge in pixels; nil selects 2048, the size that
// makes Strava return real URLs rather than placeholders.
func (c *Client) GetActivityPhotos(ctx context.Context, activityID int64, size *int) ([]Photo, json.RawMessage, error) {
	pixels := 2048
	if size != nil {
		pixels = *size
	}
	query := url.Values{"photo_sources": {"true"}, "size": {strconv.Itoa(pixels)}}
	var photos []Photo
	raw, err := c.getJSON(ctx, fmt.Sprintf("getActivityPhotos for ID %d", activityID), fmt.Sprintf("activities/%d/photos", activityID), query, &photos)
	if err != nil {
		return nil, nil, err
	}
	return photos, raw, nil
}

// LeaderboardParams filters GetSegmentLeaderboard.
type LeaderboardParams struct {
	Gender      string
	AgeGroup    string
	WeightClass string
	Following   bool
	ClubID      *int64
	DateRange   string
	PerPage     int
	Page        int
}

// GetSegmentLeaderboard fetches the leaderboard of a segment. Strava serves
// leaderboards only to applications in its Extended Access Tier; others get
// 403 with a valid token, reported as an [*Error] with TokenValid set.
func (c *Client) GetSegmentLeaderboard(ctx context.Context, segmentID int64, params LeaderboardParams) (*Leaderboard, error) {
	if segmentID == 0 {
		return nil, errors.New("Segment ID is required.")
	}
	query := url.Values{}
	if params.PerPage > 0 {
		query.Set("per_page", strconv.Itoa(params.PerPage))
	}
	if params.Page > 0 {
		query.Set("page", strconv.Itoa(params.Page))
	}
	if params.Gender != "" {
		query.Set("gender", params.Gender)
	}
	if params.AgeGroup != "" {
		query.Set("age_group", params.AgeGroup)
	}
	if params.WeightClass != "" {
		query.Set("weight_class", params.WeightClass)
	}
	if params.Following {
		query.Set("following", "true")
	}
	if params.ClubID != nil && *params.ClubID != 0 {
		query.Set("club_id", strconv.FormatInt(*params.ClubID, 10))
	}
	if params.DateRange != "" {
		query.Set("date_range", params.DateRange)
	}
	var board Leaderboard
	_, err := c.getJSON(ctx, fmt.Sprintf("getSegmentLeaderboard for segment %d", segmentID), fmt.Sprintf("segments/%d/leaderboard", segmentID), query, &board)
	if err != nil {
		return nil, err
	}
	return &board, nil
}
