# Changelog

All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

The project has two eras. Releases up to 1.2.1 are the TypeScript server by
[r-huijts](https://github.com/r-huijts/strava-mcp). Everything after is the Go
server, maintained by [m3ow](https://github.com/m3ow-dev) at
[m3ow-dev/strava-mcp](https://github.com/m3ow-dev/strava-mcp).

## Unreleased — the Go server

The first version of the server written in Go.

### Changed

- The server is written in Go and ships as a single binary, `strava-mcp`, instead of an npm package. It exposes the same 27 tools, with the same names, argument schemas and output formats. The Go module is `github.com/m3ow-dev/strava-mcp`, and the project lives at [m3ow-dev/strava-mcp](https://github.com/m3ow-dev/strava-mcp).
- The server speaks MCP through the official Go MCP SDK. It answers the 2026-07-28 `server/discover` probe that OpenCode sends and returns instructions that clients add to the model's system prompt.
- Access tokens are renewed before a request once they have expired, following the flow Strava recommends. Previously any 401 triggered a refresh; Strava also answers 401 for endpoints outside the application's access tier, so each such call cost an extra token refresh.
- `explore-segments` and `get-segment-leaderboard` explain that Strava serves those endpoints only to applications in its Extended Access Tier (segment search since 1 September 2026), instead of reporting an authorization error that suggests reconnecting.
- `get-all-activities` fetches one page per API call, so `maxApiCalls` really limits the number of requests. Previously the first call already retrieved the whole history.
- `get-activity-laps`, `get-activity-photos` and `get-athlete-zones` return the complete API response. Previously every field outside the validator's schema was dropped.
- `connect-strava` returns the page to open when no browser can be started — a headless machine, SSH, a container — instead of waiting five minutes for the timeout, and keeps listening for the authorization meanwhile.
- Empty-result messages no longer start with a stray `M` (`" MNo recent activities found."`).
- The config file is written with owner-only permissions (`0600`).
- The documentation describes the actual credential precedence: environment, then `.env`, then `config.json`.

### Added

- The `strava-mcp` command with `version`, `check` (verifies the stored credentials against Strava and reports where each comes from) and `setup-auth` (obtains tokens without a browser callback, replacing `scripts/setup-auth.ts`).
- `format-workout-file` is registered as a tool. It existed but could not be called.
- Tool annotations (`readOnlyHint`, `destructiveHint`, `openWorldHint`) and titles.
- `STRAVA_AUTH_PORT` to move the callback server off port 8111, `STRAVA_API_URL` and `STRAVA_OAUTH_URL` for proxies, and `LOG_LEVEL` for the stderr log.
- An `opencode.jsonc` that registers the server for sessions opened in the repository.
- Tests for every package: the previous Vitest suites, golden tests that pin tool output to recordings from the TypeScript implementation, formatters pinned to JavaScript's `toFixed`, `toString` and `Math.round`, and stdio smoke tests against the built binary.

### Fixed

- Activity, route and effort IDs are validated as numeric before they are used in a URL or a file name.
- 64-bit identifiers (routes, efforts) are handled exactly; JavaScript rounded IDs above 2^53.
- A pace whose seconds round up is carried into the minutes instead of printing `7:60 /km`.
- An invalid `points_per_page` is rejected instead of producing a division by zero.
- A failed token refresh is reported together with the 401 that triggered it.
- `get-all-activities` renders dates in the configured timezone rather than always the machine's.

### Removed

- The npm package, the TypeScript sources and the npm-specific scripts and manifests.

## 1.2.1 — TypeScript server

### Fixed

- `get-all-activities` filtering by `activityTypes`, by preserving `type` and `sport_type` from the Strava `athlete/activities` response.

### Added

- Vitest test runner and regression tests for `get-all-activities` filtering and schema preservation.
- A stdio-based MCP smoke test script validating tool behavior against the built `dist/server.js`.
- `perceived_exertion` in the detailed activity model.
