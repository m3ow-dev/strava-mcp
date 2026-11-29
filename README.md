# Strava MCP Server

**Talk to your Strava data using AI.**

A [Model Context Protocol](https://modelcontextprotocol.io) server for the Strava API. Connect it to your assistant and ask in plain English: "How far did I run this month?", "Analyze my last ride", or "Show me my recent activities."

It is a single Go binary with no runtime dependencies. It works with any MCP client that runs local commands over stdio: OpenCode, Claude Code, Claude Desktop, and others.

**Maintained by [m3ow](https://github.com/m3ow-dev)** · [github.com/m3ow-dev/strava-mcp](https://github.com/m3ow-dev/strava-mcp)

---

## Status

| | |
|---|---|
| Current release | 1.3.0 (tag `v1.3.0`) |
| Runtime | Go 1.25 or newer, single static binary (`strava-mcp`) |
| Dependencies | One: the official [Go MCP SDK](https://github.com/modelcontextprotocol/go-sdk) |
| Tools | 27 |
| Verified against the live Strava API | 23 of 27 (29 November 2026) — see [What works with a personal Strava app](#what-works-with-a-personal-strava-app) |
| Credentials | Compatible with the config file of the original TypeScript server, so an existing connection carries over |

This project is a Go port of the TypeScript server by [r-huijts](https://github.com/r-huijts/strava-mcp). Tool names, argument schemas and output formats are unchanged. See [Credits and license](#credits-and-license).

---

## What you can do

### 🏃 Track your progress
> "How many kilometers did I run this month?"
>
> "Compare my running stats from January to December"
>
> "What's my longest ride ever?"

### 📊 Analyze your workouts
> "Break down my last cycling workout — show me power, heart rate and cadence"
>
> "How did my heart rate zones look during yesterday's run?"
>
> "What was my pace for each kilometre of my last run?"

### 🗺️ Routes and segments
> "List my saved routes"
>
> "Export my Sunday route as a GPX file"
>
> "Show my efforts on [segment]"

### 🏆 Coaching insights
> "Analyze my training load this week"
>
> "How does my current fitness compare to last month?"
>
> "Summarize my cycling this year"

---

## Requirements

- Go 1.25 or newer, to install the server
- A Strava account
- A Strava API application — free to create, see [step 3](#3-connect-your-strava-account)

## Quick start

### 1. Install

```sh
go install github.com/m3ow-dev/strava-mcp/cmd/strava-mcp@latest
```

This puts `strava-mcp` in `$(go env GOPATH)/bin`, usually `~/go/bin`; make sure that directory is on your `PATH`. Other ways to install are under [Installation options](#installation-options).

### 2. Add the server to your MCP client

**OpenCode** — run this in the project you want to use it in, or add `--global` to use it everywhere:

```sh
opencode mcp add strava -- strava-mcp
opencode mcp list
```

```
✓ strava  connected
```

The same thing as configuration, in `opencode.json(c)`:

```jsonc
{
  "$schema": "https://opencode.ai/config.json",
  "mcp": {
    "servers": {
      "strava": { "type": "local", "command": ["strava-mcp"] }
    }
  }
}
```

The tools then appear as `strava_<tool>`, for example `strava_get-recent-activities`, and permissions can be granted per tool with that name.

**Claude Code**

```sh
claude mcp add --transport stdio strava -- strava-mcp
```

**Claude Desktop** — add this to `claude_desktop_config.json`:

```json
{
  "mcpServers": {
    "strava": { "command": "strava-mcp" }
  }
}
```

On Windows give the full path to the executable, for example `"C:\\Users\\you\\go\\bin\\strava-mcp.exe"`.

OpenCode applies configuration changes live. Claude Desktop has to be quit and reopened.

### 3. Connect your Strava account

Say to your assistant:

> **"Connect my Strava account"**

A browser window opens with a setup page. It asks for the Client ID and Client Secret of a Strava API application, which you create once:

1. Go to [strava.com/settings/api](https://www.strava.com/settings/api) and create an application.
2. Fill in the form:
   - **Application Name**: anything, for example "OpenCode"
   - **Category**: anything
   - **Website**: anything, for example `http://localhost`
   - **Authorization Callback Domain**: `localhost` — exactly that, without `http://` and without a port
3. Copy the **Client ID** and **Client Secret** from the same page.

Back in the setup page, paste them, click **Continue to Strava**, and approve the access. That's all: the assistant confirms the connection, and you can start asking about your activities.

The credentials are saved in `~/.config/strava-mcp/config.json` and persist across sessions. Access tokens are renewed automatically.

---

## What works with a personal Strava app

Strava serves two of the endpoints the server uses only to applications in its **Extended Access Tier**. An application you create for yourself is on the **Standard Tier**, whatever your own Strava subscription is, so these tools explain the restriction instead of returning data:

| Tool | What Strava answers | Since |
|---|---|---|
| `explore-segments` | 401 `Authorization Error` | 1 September 2026 ([Strava changelog](https://developers.strava.com/docs/changelog/)) |
| `get-segment-leaderboard` | 403 `Forbidden` | observed since the same change |

To find segments, browse and star them on strava.com, then use `list-starred-segments`, `get-segment` and `list-segment-efforts` here.

Everything else was exercised against the live API on 29 November 2026 with a Standard Tier application and a Strava subscriber's account:

- **Account:** `connect-strava`, `check-strava-connection`, `get-athlete-profile`, `get-athlete-stats`, `get-athlete-shoes`, `get-athlete-zones`
- **Activities:** `get-recent-activities`, `get-all-activities`, `get-activity-details`, `get-activity-laps`, `get-activity-streams`, `get-activity-photos`
- **Segments:** `list-starred-segments`, `get-segment`, `star-segment`, `list-segment-efforts`
- **Routes:** `list-athlete-routes`, `get-route`, `export-route-gpx`, `export-route-tcx`
- **Clubs:** `list-athlete-clubs`
- **Local:** `format-workout-file`, `get-server-version`

`star-segment` was exercised as a no-op — unstarring a segment that was not starred — so nothing on the account changed.

Two tools are covered by the test suite but were not run against the live API: `disconnect-strava`, because it removes the stored connection, and `get-segment-effort`, which needs an effort ID that was not at hand.

---

## Connecting your Strava account

### How the connection works

`connect-strava` starts a small web server on `http://localhost:8111`, opens your browser there, redirects you to Strava to approve the access, and receives the result. It waits up to five minutes.

The connection requests these scopes: `profile:read_all`, `activity:read_all`, `activity:read` and `profile:write`. That is everything the server needs; there is no reason to reconnect for permissions later.

### Managing the connection

- **Check status:** "Am I connected to Strava?"
- **Reconnect:** "Connect my Strava account" (with `force: true` to switch accounts)
- **Disconnect:** "Disconnect my Strava account"

From a terminal, `strava-mcp check` reports which credentials were found, where each one comes from, and whether Strava accepts them. It never prints them.

### Without a browser on the server

`connect-strava` opens a browser **on the machine that runs the server**. When none can be opened — a headless machine, a container, an SSH session — the tool answers immediately with the page to open instead of waiting, and keeps listening for five minutes.

- **Remote server, desktop on your side:** forward the port and open the page locally: `ssh -L 8111:localhost:8111 your-server`, then visit `http://localhost:8111/setup`.
- **No way to reach the port:** run `strava-mcp setup-auth` in a terminal on the server. It prints an authorization URL to open in any browser; after approving, copy the `code` value from the address bar and paste it back. The application's "Authorization Callback Domain" must be `localhost`.

Port 8111 can be changed with `STRAVA_AUTH_PORT`.

### Credentials from environment variables

Instead of the browser flow you can supply tokens yourself: set `STRAVA_ACCESS_TOKEN`, `STRAVA_REFRESH_TOKEN`, `STRAVA_CLIENT_ID` and `STRAVA_CLIENT_SECRET` in the environment, or in a `.env` file in the server's working directory — see [`.env.example`](.env.example).

---

## Command line

| Command | What it does |
|---|---|
| `strava-mcp` | Serve on stdin/stdout (the default; what MCP clients start) |
| `strava-mcp version` | Print the server version |
| `strava-mcp check` | Verify the stored credentials against the Strava API |
| `strava-mcp setup-auth` | Obtain tokens without the browser callback flow |
| `strava-mcp help` | Show usage and environment variables |

The server logs to stderr only; stdout carries the protocol. `LOG_LEVEL=debug` makes the log verbose.

---

## Installation options

### Install the binary

```sh
go install github.com/m3ow-dev/strava-mcp/cmd/strava-mcp@latest
```

`@latest` resolves to the newest release tag; `strava-mcp version` reports it. To pin a version, replace `@latest` with `@v1.3.0`.

### Build from source

```sh
git clone https://github.com/m3ow-dev/strava-mcp
cd strava-mcp
make install     # or: make build, which writes bin/strava-mcp
```

### Run from source without installing

```sh
go run ./cmd/strava-mcp
```

The first run compiles the server, which takes a few seconds and is cached afterwards. The `opencode.jsonc` in this repository does exactly this, so sessions opened inside the checkout get the tools without installing anything.

Binaries for other systems: `make cross` writes Linux, macOS and Windows builds into `dist/`.

---

## Example conversations

### Morning check-in
> **You**: What did I do for exercise this week?
>
> **Assistant**: Looking at your Strava activities this week, you completed:
> - Monday: 5.2 km run (28:15)
> - Wednesday: 45 km ride (1:32:00)
> - Saturday: 10 km run (52:30)
>
> Total: 60.2 km across 3 activities. Nice consistency!

### Workout analysis
> **You**: Analyze my last ride in detail
>
> **Assistant**: Here's the breakdown of "Evening Loop" from yesterday:
>
> **Overview** — 42.3 km in 1:28:45, 28.6 km/h average, 424 m of climbing
>
> **Power** — 182 W average, 198 W normalized, 612 W maximum
>
> **Heart rate** — 149 bpm average, 181 bpm maximum, 23 minutes in Zone 4 and above
>
> Your heart rate stayed flat while your pace held in the last third, which is a good sign for an endurance ride.

### Routes
> **You**: Export my Sunday route for my bike computer
>
> **Assistant**: Done — `route-1234567.gpx` is in your export folder: 42.3 km with 424 m of climbing over 8 segments.

---

## Available tools

### Account and profile

| Ask | Tool |
|---|---|
| "Connect my Strava account" | `connect-strava` |
| "Am I connected?" | `check-strava-connection` |
| "Disconnect my Strava account" | `disconnect-strava` |
| "Get my Strava profile" | `get-athlete-profile` |
| "What are my running stats?" | `get-athlete-stats` |
| "What shoes do I have?" | `get-athlete-shoes` |
| "What are my training zones?" | `get-athlete-zones` |

### Activities

| Ask | Tool |
|---|---|
| "Show my recent activities" | `get-recent-activities` |
| "Get all my rides from March" | `get-all-activities` |
| "Analyze activity 12345" | `get-activity-details` |
| "Show the laps of my last run" | `get-activity-laps` |
| "Get the heart rate data from my ride" | `get-activity-streams` |
| "Show photos from my hike" | `get-activity-photos` |

### Segments

| Ask | Tool |
|---|---|
| "Show my starred segments" | `list-starred-segments` |
| "Star this segment" | `star-segment` |
| "Get details for segment 12345" | `get-segment` |
| "Show my efforts on this segment" | `list-segment-efforts` |
| "Get details for effort 67890" | `get-segment-effort` |
| "Find segments near [location]" | `explore-segments` — Extended Access Tier only |
| "Who is fastest on [segment]?" | `get-segment-leaderboard` — Extended Access Tier only |

### Routes and clubs

| Ask | Tool |
|---|---|
| "List my saved routes" | `list-athlete-routes` |
| "Get details for my route" | `get-route` |
| "Export it as GPX" | `export-route-gpx` (needs `ROUTE_EXPORT_PATH`) |
| "Export it as TCX" | `export-route-tcx` (needs `ROUTE_EXPORT_PATH`) |
| "What clubs am I in?" | `list-athlete-clubs` |

### Workout files and server

| Ask | Tool |
|---|---|
| "Turn this workout into a Zwift file" | `format-workout-file` (Zwift `.zwo`) |
| "What version is the server?" | `get-server-version` |

---

## Troubleshooting

### The server does not show up as connected

- Run `opencode mcp list` to see its state, and `/mcps` inside OpenCode to reconnect it.
- Run the command by hand, exactly as configured: `strava-mcp` should print `Starting Strava MCP Server v…` and then wait. Anything else is the error.
- Set `LOG_LEVEL=debug` in the server's `environment` for a verbose log.
- When the server is started with `go run`, the first start compiles it. If that exceeds the startup timeout, build it first (`make build`) and point the configuration at `./bin/strava-mcp`.
- `command not found`: the binary is not on your `PATH`. `go install` puts it in `$(go env GOPATH)/bin`.

More steps: [TROUBLESHOOTING.md](TROUBLESHOOTING.md).

### "Connect my Strava account" doesn't open a browser

The browser opens on the machine running the server. Over SSH or in a container none can be opened; the tool then returns the page to open — see [Without a browser on the server](#without-a-browser-on-the-server). Also make sure port 8111 isn't blocked by a firewall, or choose another with `STRAVA_AUTH_PORT`.

### "Port 8111 is already in use"

Another connection attempt is still waiting, or something else listens there. Finish it, or set `STRAVA_AUTH_PORT`.

### "Missing Strava access token" or "Not connected"

Say "Connect my Strava account", or set the four `STRAVA_*` variables. `strava-mcp check` shows which credentials the server found and whether Strava accepts them.

### A tool answers with 🔒 and "Extended Access Tier"

Expected for `explore-segments` and `get-segment-leaderboard` on a personal application. Reconnecting does not help; see [What works with a personal Strava app](#what-works-with-a-personal-strava-app).

### "requires a Strava subscription" or "Access denied"

The account, or the connection, lacks a subscription or a scope for that endpoint. Reconnecting requests every scope.

### The assistant doesn't see the tools

- Make sure the configuration file is valid JSON — no trailing commas unless it is a `.jsonc` file.
- In OpenCode, run `/reload` to force a full reload, and check that no `permissions` entry denies `strava_*`.

---

## For developers

<details>
<summary>Expand technical details</summary>

### Layout

```
cmd/strava-mcp/          the command line: stdio server, version, check, setup-auth
internal/mcpserver/      wires the tools into an MCP server (Go MCP SDK)
internal/tools/          one file per tool
internal/strava/         Strava API client: models, token renewal, error mapping
internal/auth/           the browser-based OAuth flow behind connect-strava
internal/config/         credentials: environment, .env file, config.json
internal/format/         number and date formatting shared by the tools
```

Stdout carries the protocol exclusively; all logging goes to stderr.

### Environment variables

| Variable | Description |
|---|---|
| `STRAVA_CLIENT_ID` | Strava application Client ID |
| `STRAVA_CLIENT_SECRET` | Strava application Client Secret |
| `STRAVA_ACCESS_TOKEN` | OAuth access token |
| `STRAVA_REFRESH_TOKEN` | OAuth refresh token |
| `ROUTE_EXPORT_PATH` | Directory for GPX/TCX exports |
| `STRAVA_AUTH_PORT` | Port of the connect-strava callback server (default 8111) |
| `STRAVA_API_URL`, `STRAVA_OAUTH_URL` | Strava endpoints, for proxies (defaults on `www.strava.com`) |
| `LOG_LEVEL` | `debug`, `info`, `warn` or `error` (default `info`) |

### Where credentials come from

Highest priority first:

1. Environment variables
2. A `.env` file in the server's working directory, loaded at start-up; it never overrides a variable that is already set
3. `~/.config/strava-mcp/config.json`, written by `connect-strava` and `setup-auth`, with owner-only permissions

### Tokens

Strava's access tokens last six hours. The server renews a token **before** the request that needs it once its recorded expiry has passed — the flow Strava recommends — and keeps the new tokens for the running process and in the config file. A 401 for a token that has not expired is reported as what it is, Strava declining the endpoint for the application, and does not trigger a renewal.

### Strava API notes

- **Access tiers.** Segment search and leaderboards are limited to the Extended Access Tier (see above). Everything else works on the Standard Tier.
- **Rate limits.** In November 2026 Strava listed, for a Standard Tier application, 200 requests per 15 minutes and 2,000 per day overall, of which 100 per 15 minutes and 1,000 per day may be reads. Each tool costs one or two requests; `get-all-activities` costs one per 200 activities and pauses briefly between pages.
- **Identifiers.** Strava's identifiers are 64-bit integers. The server keeps them exact; code that stores them in a double-precision number rounds values above 2^53, such as route IDs.
- **API address.** Strava has announced that the API root moves to `https://api-v3.strava.com`, available from 4 January 2027. The default stays on the current address until that one has been verified; `STRAVA_API_URL` switches it without a rebuild.

### Building and testing

```sh
make build       # bin/strava-mcp
make test        # everything, including stdio smoke tests against the built binary
make test-short  # unit tests only
make test-race   # everything under the race detector
make lint        # go vet and a formatting check
make cross       # Linux, macOS and Windows binaries in dist/
```

The tests never contact Strava: a fake API stands in for it, and the suite passes with outbound network blocked.

### How the port is checked against the original

`internal/tools/testdata/golden-ts.json` holds the output of the original TypeScript tools for 29 scenarios against fixed Strava responses in `strava-fixtures.json`. The Go tools must reproduce it byte for byte, apart from one listed, intentional change. The number formatters are pinned the same way, to the output of JavaScript's `toFixed`, `toString` and `Math.round` over 200,000 values each.

### Differences from the TypeScript server

Tool names, argument schemas and output formats are otherwise unchanged. The deliberate differences:

- Access tokens are renewed when they expire, before the request that needs them, instead of on every 401.
- `explore-segments` and `get-segment-leaderboard` explain the Extended Access Tier restriction instead of reporting an authorization error that suggests reconnecting.
- 64-bit identifiers are exact (see above).
- `maxApiCalls` of `get-all-activities` bounds the number of API requests; previously a single call fetched the whole history.
- `format-workout-file` is registered — it existed but could not be called — and escapes notes inside the generated XML.
- Laps, photos and zones are returned as the complete API response; previously every field outside the validator's schema was dropped.
- Empty-result messages no longer start with a stray `M` (`" MNo recent activities found."`).
- A pace whose seconds round up is carried into the minutes, instead of printing `7:60 /km`.
- Activity, route and effort IDs are validated as numeric before they are used in a URL or a file name.
- `connect-strava` returns the page to open when no browser can be started, instead of waiting for its timeout.

### Contributing

Issues and pull requests go to [m3ow-dev/strava-mcp](https://github.com/m3ow-dev/strava-mcp). Run `make lint test` before submitting.

</details>

---

## Credits and license

This project is a port of [r-huijts/strava-mcp](https://github.com/r-huijts/strava-mcp), the TypeScript Strava MCP server by r-huijts, whose tool design, output formats and documentation it builds on. The Go server is maintained by [m3ow](https://github.com/m3ow-dev).

MIT License — see [LICENSE](LICENSE). Both copyright notices are retained.
