# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## Unreleased

### Changed

- The server is now written in Go and ships as a single binary (`strava-mcp`) instead of an npm package. Tool names, argument schemas and output formats are unchanged, and existing credentials in `~/.config/strava-mcp/config.json` carry over.
- The server speaks MCP through the official Go SDK. It answers the 2026-07-28 `server/discover` probe that OpenCode sends and returns instructions that clients add to the model's system prompt.
- `get-all-activities` now fetches one page per API call, so `maxApiCalls` really limits the number of requests. Previously the first call already retrieved the whole history.
- `get-activity-laps`, `get-activity-photos` and `get-athlete-zones` return the complete API response. Previously every field outside the validator's schema was dropped.
- `connect-strava` returns the page to open when no browser can be started (headless machines, SSH, containers) instead of waiting five minutes for the timeout, and keeps listening for the authorization meanwhile.
- Empty-result messages no longer start with a stray `M` (`" MNo recent activities found."`).
- The config file is written with owner-only permissions (0600).
- The `README` documents the actual credential precedence: environment, then `.env`, then `config.json`.
- Access tokens are renewed before a request once they have expired (the flow Strava recommends) instead of after any 401. Strava also answers 401 for endpoints outside the application's access tier, so each such call used to cost an extra token refresh.
- `explore-segments` and `get-segment-leaderboard` explain that Strava serves those endpoints only to Extended Access Tier applications (segment search since 1 September 2026), instead of reporting an authorization error that suggests reconnecting.

### Added

- `format-workout-file` is registered as a tool (it existed but could not be called), and escapes notes inside the generated XML.
- `strava-mcp check` verifies the stored credentials against Strava and reports where each one comes from.
- `strava-mcp setup-auth` obtains tokens without a browser callback, for headless machines (replaces `scripts/setup-auth.ts`).
- Tool annotations (`readOnlyHint`, `destructiveHint`, `openWorldHint`) and titles.
- `STRAVA_AUTH_PORT` to move the callback server off port 8111, `STRAVA_API_URL`/`STRAVA_OAUTH_URL` for proxies, and `LOG_LEVEL` for the stderr log.
- An `opencode.jsonc` that registers the server for sessions opened in the repository.
- Tests: unit tests for every package, a port of the previous Vitest suites, golden tests that pin tool output to output recorded from the TypeScript implementation, and stdio smoke tests against the built binary.

### Fixed

- Activity, route and effort IDs are validated as numeric before they are used in a URL or a file name.
- 64-bit identifiers (routes, efforts) are handled exactly; JavaScript rounded IDs above 2^53.
- An invalid `points_per_page` is rejected instead of producing a division by zero.
- A failed token refresh is reported together with the 401 that triggered it.
- Pace no longer prints impossible values such as "7:60 /km" when the seconds round up.
- `get-all-activities` renders dates in the configured timezone rather than always the machine's.

### Removed

- The npm package, the TypeScript sources and the npm-specific scripts and manifests. The unused stream fixtures under `tests/fixtures/` went with them.

## 1.2.1 and earlier

### Fixed
- Fix `get-all-activities` filtering by `activityTypes` by preserving `type` and `sport_type` fields from the Strava `athlete/activities` response schema.

### Added
- Add Vitest test runner and regression tests for `get-all-activities` filtering and schema preservation.
- Add a stdio-based MCP smoke test script to validate tool behavior against the built `dist/server.js`.
- Add `perceived_exertion` data in activity detailed model.
