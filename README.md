# Strava MCP Server

**Talk to your Strava data using AI.**

Connect your AI assistant to your Strava account and ask questions in plain English: "How far did I run this month?", "Analyze my last ride", or "Show me my fastest segments."

Works with any client that speaks the [Model Context Protocol](https://modelcontextprotocol.io) over stdio: OpenCode, Claude Code, Claude Desktop, and others. It is a single Go binary with no runtime dependencies.

[![MseeP.ai Security Assessment Badge](https://mseep.net/pr/r-huijts-strava-mcp-badge.png)](https://mseep.ai/app/r-huijts-strava-mcp)

<a href="https://glama.ai/mcp/servers/@r-huijts/strava-mcp">
  <img width="380" height="200" src="https://glama.ai/mcp/servers/@r-huijts/strava-mcp/badge" alt="Strava Server MCP server" />
</a>

---

## What Can You Do With This?

Once connected, just talk to your assistant like you're talking to a friend who has access to all your Strava data:

### 🏃 Track Your Progress
> "How many kilometers did I run this month?"
>
> "Compare my running stats from January to December"
>
> "What's my longest ride ever?"

### 📊 Analyze Your Workouts
> "Break down my last cycling workout - show me power, heart rate, and cadence"
>
> "How did my heart rate zones look during yesterday's run?"
>
> "What was my average pace for each lap in my interval training?"

### 🗺️ Explore Routes & Segments
> "What are the most popular cycling segments near Central Park?"
>
> "Show me my starred segments"
>
> "Export my Sunday morning route as a GPX file"

### 🏆 Get Coaching Insights
> "Analyze my training load this week"
>
> "How does my current fitness compare to last month?"
>
> "Give me a summary of my cycling performance this year"

---

## Quick Start (3 Steps)

### Step 1: Add the server to your MCP client

You need Go 1.25 or newer. Install the server:

```bash
go install github.com/r-huijts/strava-mcp/cmd/strava-mcp@latest
```

(Installing `@latest` fetches the module from GitHub, so it needs this version of the repository to be published there. To install from a checkout instead: `git clone https://github.com/r-huijts/strava-mcp && cd strava-mcp && make install`.)

**OpenCode** — run this from the project you want to use it in, or add `--global` to use it everywhere:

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

This repository ships an `opencode.jsonc` that runs the server straight from source, so sessions opened inside the checkout get the tools without installing anything.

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

On Windows, give the full path to the executable, e.g. `"C:\\Users\\you\\go\\bin\\strava-mcp.exe"`.

### Step 2: Reload the client

OpenCode picks configuration up live. Claude Desktop needs to be quit and reopened.

### Step 3: Connect Your Strava

Just say to your assistant:

> **"Connect my Strava account"**

A browser window opens. Enter your Strava API credentials, authorize the app, and you're done!

**That's it!** Start asking about your activities.

---

## Connecting Your Strava Account

### First Time Setup

When you say "Connect my Strava account", here's what happens:

1. **A browser window opens** showing a setup page
2. **Enter your Strava API credentials** (Client ID and Client Secret)
3. **Click "Continue to Strava"** - you're redirected to Strava
4. **Authorize the app** on Strava's website
5. **See the success message** - you can close the browser
6. **Done!** Your assistant confirms you're connected

Your credentials are saved locally at `~/.config/strava-mcp/config.json` and persist across sessions. Expired access tokens are refreshed automatically.

### Getting Your Strava API Credentials

You need to create a free Strava API application (one-time setup):

1. Go to [strava.com/settings/api](https://www.strava.com/settings/api)
2. Click "Create an App" (or view your existing app)
3. Fill in the form:
   - **Application Name**: Anything you want (e.g., "My AI Assistant")
   - **Category**: Choose any
   - **Website**: Can be anything (e.g., `http://localhost`)
   - **Authorization Callback Domain**: Must be `localhost`
4. Copy your **Client ID** and **Client Secret**

That's it! You only need to do this once.

### Managing Your Connection

- **Check status**: "Am I connected to Strava?"
- **Reconnect**: "Connect my Strava account" (use `force: true` to reconnect)
- **Disconnect**: "Disconnect my Strava account"

From a terminal, `strava-mcp check` verifies the stored credentials against the Strava API and reports where each one comes from, without printing them.

### Without a Browser on the Server

`connect-strava` opens a browser **on the machine running the server**. When none can be opened (a headless box, a container, an SSH session) the tool does not wait: it answers right away with the page to open, and keeps listening for five minutes.

- **Remote server with a desktop on your side**: forward the port and open the page locally: `ssh -L 8111:localhost:8111 your-server`, then visit `http://localhost:8111/setup`.
- **No way to reach the port**: run `strava-mcp setup-auth` in a terminal on the server instead. It prints an authorization URL to open in any browser; after approving, copy the `code` value from the address bar and paste it back. The Strava application's "Authorization Callback Domain" must be `localhost`.

### Credentials From Environment Variables

Instead of the browser flow you can provide tokens yourself. Set `STRAVA_ACCESS_TOKEN`, `STRAVA_REFRESH_TOKEN`, `STRAVA_CLIENT_ID` and `STRAVA_CLIENT_SECRET` in the environment or in a `.env` file in the server's working directory; see [`.env.example`](.env.example).

---

## Installation Options

### Option A: Install the Binary

```bash
go install github.com/r-huijts/strava-mcp/cmd/strava-mcp@latest
```

This puts `strava-mcp` in `$(go env GOPATH)/bin` (usually `~/go/bin`), so make sure that directory is on your `PATH`.

### Option B: Build From Source

```bash
git clone https://github.com/r-huijts/strava-mcp
cd strava-mcp
make install        # or: make build, which writes bin/strava-mcp
```

### Option C: Run From Source Without Installing

```bash
go run ./cmd/strava-mcp
```

The first run compiles the server (a few seconds, cached afterwards). This is what the bundled `opencode.jsonc` does.

---

## Example Conversations

### Morning Check-in

> **You**: What did I do for exercise this week?
>
> **Assistant**: Looking at your Strava activities this week, you completed:
> - Monday: 5.2km run (28:15)
> - Wednesday: 45km bike ride (1:32:00)
> - Saturday: 10km run (52:30)
>
> Total: 60.2km across 3 activities. Nice consistency!

### Workout Analysis

> **You**: Analyze my last cycling workout in detail
>
> **Assistant**: Here's a breakdown of your ride "Evening Loop" from yesterday:
>
> **Overview**
> - Distance: 42.3 km
> - Time: 1:28:45
> - Avg Speed: 28.6 km/h
>
> **Power Analysis**
> - Average Power: 185W
> - Normalized Power: 198W
> - Max Power: 520W
>
> **Heart Rate**
> - Average: 142 bpm
> - Max: 175 bpm
> - Time in Zone 4+: 23 minutes
>
> Your power-to-heart-rate ratio suggests good aerobic efficiency...

### Finding New Routes

> **You**: Find me some challenging cycling climbs near Boulder, Colorado
>
> **Assistant**: Here are popular climbing segments near Boulder:
>
> 1. **Flagstaff Road** - 5.2km, 6.8% avg grade
> 2. **Sunshine Canyon** - 3.8km, 7.2% avg grade
> 3. **Left Hand Canyon** - 8.1km, 4.5% avg grade
>
> Want me to star any of these so you can find them easily later?

---

## Available Tools

### Account & Profile

| What you can ask | What it does |
|------------------|--------------|
| "Connect my Strava account" | Links your Strava to the assistant |
| "Check my Strava connection" | Shows connection status |
| "Disconnect my Strava account" | Unlinks Strava and clears stored tokens |
| "Get my Strava profile" | Shows your profile info |
| "What shoes do I have?" | Lists your shoes and usage distance |
| "What are my training zones?" | Shows HR and power zones |

### Activities

| What you can ask | What it does |
|------------------|--------------|
| "Show my recent activities" | Lists your latest workouts |
| "Get all my runs from January" | Fetches activities with filters |
| "Analyze activity 12345" | Detailed info about one activity |
| "Show the laps from my last run" | Lap-by-lap breakdown |
| "Get heart rate data from my ride" | Time-series workout data (optimized compact format) |
| "Show photos from my hike" | Activity photos |

### Stats & Progress

| What you can ask | What it does |
|------------------|--------------|
| "What are my running stats?" | YTD and all-time totals |
| "How far have I cycled this year?" | Activity totals by type |
| "What's my longest ride?" | Personal records |

### Segments

| What you can ask | What it does |
|------------------|--------------|
| "Show my starred segments" | Your favorite segments |
| "Find segments near [location]" | Discover popular segments (Extended Access Tier only, see below) |
| "Get details on segment 12345" | Segment info |
| "Star this segment" | Save to favorites |
| "Show my efforts on [segment]" | Your attempts on a segment |
| "Who's fastest on [segment]?" | Leaderboard, filterable by club, age group, date... (Extended Access Tier only) |

### Routes

| What you can ask | What it does |
|------------------|--------------|
| "List my saved routes" | Your created routes |
| "Get details for my [route name]" | Route info |
| "Export [route] as GPX" | Download for GPS devices |
| "Export [route] as TCX" | Download for GPS devices |

### Clubs

| What you can ask | What it does |
|------------------|--------------|
| "What clubs am I in?" | Lists your Strava clubs |

### Workouts

| What you can ask | What it does |
|------------------|--------------|
| "Turn this workout into a Zwift file" | Formats a workout plan into a structured file (currently Zwift `.zwo`) |

### Server

| What you can ask | What it does |
|------------------|--------------|
| "What version is the Strava server?" | Shows the MCP server version and metadata |

In OpenCode the tools appear as `strava_<tool>` (for example `strava_get-athlete-profile`); permissions can be granted per tool with that name.

Two tools need more than a working connection: Strava serves segment search and leaderboards only to applications in its **Extended Access Tier** (it restricted segment search this way on 1 September 2026, and answers leaderboards with 403 for other applications). An application you create for yourself is on the Standard Tier whatever your Strava subscription, so `explore-segments` and `get-segment-leaderboard` explain that instead of returning data. Everything else works on a Standard Tier app.

---

## Troubleshooting

### The server does not show up as connected

- Run `opencode mcp list` to see its state, and `/mcps` inside OpenCode to reconnect it.
- Run the command by hand, exactly as configured: `strava-mcp` should print `Starting Strava MCP Server v…` and then wait. Anything else is the error.
- Set `LOG_LEVEL=debug` in the server's `environment` for a verbose log on stderr.
- When the server is started with `go run`, the first start compiles it. If that exceeds the startup timeout, build it first (`make build`) and point the config at `./bin/strava-mcp`.

### "Connect my Strava account" doesn't open a browser

- The browser opens on the machine running the server. Over SSH or in a container none can be opened; the tool then returns the page to open. See [Without a Browser on the Server](#without-a-browser-on-the-server).
- Make sure port 8111 isn't blocked by a firewall, or pick another with `STRAVA_AUTH_PORT`.

### "Port 8111 is already in use"

Another connection attempt is still waiting, or something else listens there. Finish or wait for it, or set `STRAVA_AUTH_PORT`.

### "Authentication failed" or "Invalid token"

- Access tokens expire after a few hours and are refreshed automatically. If refreshing fails, say "Connect my Strava account" to reconnect.
- Make sure your Strava API application is still active at [strava.com/settings/api](https://www.strava.com/settings/api)
- `strava-mcp check` tells you which credentials were found and whether Strava accepts them.

### "Missing credentials" error

- Say "Connect my Strava account" to run the browser flow, or
- set the four `STRAVA_*` variables in the environment or a `.env` file in the server's working directory (see [Developer notes](#environment-variables)).

### explore-segments and get-segment-leaderboard return a 🔒 message

Strava serves those two endpoints only to applications in its **Extended Access Tier**; segment search was restricted this way on 1 September 2026 and leaderboards answer 403 for other applications. A personal application is on the Standard Tier whatever the athlete's subscription, so this is expected and reconnecting does not help. Find and star segments on strava.com, then use `list-starred-segments`, `get-segment` and `list-segment-efforts`.

### "requires a Strava subscription" or "Access denied"

Some endpoints (leaderboards, segment efforts, zones) need a Strava subscription or a scope the connection didn't grant. Reconnecting requests the full set of scopes.

### The assistant doesn't see the tools

- Make sure the configuration file is valid JSON (no trailing commas, unless the file is `.jsonc`).
- OpenCode reloads configuration live; `/reload` forces a full reload.
- Check the client's log for the server's stderr output.

---

## For Developers

<details>
<summary>Click to expand technical details</summary>

### Layout

```
cmd/strava-mcp/          command line: the stdio server, plus version/check/setup-auth
internal/mcpserver/      wires the tools into an MCP server (github.com/modelcontextprotocol/go-sdk)
internal/tools/          one file per tool, same names and output formats as before
internal/strava/         Strava API client: models, token refresh, error mapping
internal/auth/           the browser-based OAuth flow behind connect-strava
internal/config/         credentials: environment, .env file, config.json
internal/format/         shared formatting helpers
```

The server speaks MCP over stdin/stdout. Stdout carries the protocol exclusively; all logging goes to stderr.

### Environment Variables

| Variable | Description |
|----------|-------------|
| `STRAVA_CLIENT_ID` | Your Strava Application Client ID |
| `STRAVA_CLIENT_SECRET` | Your Strava Application Client Secret |
| `STRAVA_ACCESS_TOKEN` | OAuth access token |
| `STRAVA_REFRESH_TOKEN` | OAuth refresh token |
| `ROUTE_EXPORT_PATH` | Directory for GPX/TCX exports |
| `STRAVA_AUTH_PORT` | Port of the connect-strava callback server (default 8111) |
| `STRAVA_API_URL`, `STRAVA_OAUTH_URL` | Strava endpoints, for proxies (default: `www.strava.com`) |
| `LOG_LEVEL` | `debug`, `info`, `warn` or `error` (default `info`) |

### Token Refresh

Access tokens last six hours. Once a token's recorded expiry has passed, the server renews it before the request that needs it (the flow Strava recommends), keeps the new tokens for the running process and saves them to `~/.config/strava-mcp/config.json`. A 401 for a token that has not expired is reported as what it is — Strava declining the endpoint for the application — and does not trigger a refresh.

Strava has announced that the API root moves to `https://api-v3.strava.com`, available from 4 January 2027. The default stays on the current address until that one is verified; `STRAVA_API_URL` switches it without a rebuild.

### Config Priority

Highest first:

1. Environment variables
2. A `.env` file in the server's working directory (loaded at start-up; it never overrides a variable that is already set)
3. `~/.config/strava-mcp/config.json`, written by the `connect-strava` tool

### Building & Testing

```bash
make build       # bin/strava-mcp
make test        # everything, including stdio smoke tests against the built binary
make test-short  # unit tests only
make test-race   # everything under the race detector
make lint        # go vet + gofmt check
make cross       # Linux/macOS/Windows binaries in dist/
```

### Activity Streams Optimization

The `get-activity-streams` tool uses a compact format by default, reducing payload size by ~70-80% while preserving all data:

- **Compact format** (default): Raw arrays with metadata, ~70-80% smaller, ideal for LLM processing
- **Verbose format**: Human-readable objects with formatted values (backward compatible)
- **Smart chunking**: Large activities automatically split into ~50KB chunks
- **Optional downsampling**: Can reduce very large datasets while preserving key features

The compact format includes comprehensive metadata (units, descriptions, statistics) so LLMs can understand the raw numeric data.

### Relationship to the TypeScript Server

This is a port of the TypeScript server (`@r-huijts/strava-mcp-server`). Tool names, argument schemas and output formats are unchanged, and `internal/tools/testdata/golden-ts.json` holds output recorded from the TypeScript implementation so the tests can pin the Go tools to it. The config file location and layout are shared, so an existing connection carries over.

Deliberate differences:

- Access tokens are renewed when they expire, before the request that needs them, instead of on every 401. Strava also answers 401 for endpoints outside the application's access tier, which used to cost a token refresh on every such call.
- `explore-segments` and `get-segment-leaderboard` explain Strava's Extended Access Tier restriction instead of reporting an authorization error.
- 64-bit identifiers are handled exactly. JavaScript rounded IDs above 2^53, so `list-athlete-routes` used to print wrong IDs for routes like `3520962969457550864`.
- `maxApiCalls` of `get-all-activities` now bounds the number of API requests, as documented; previously a single call fetched the whole history.
- The empty-result messages no longer start with a stray `M` (`" MNo recent activities found."`).
- `format-workout-file` is registered (it existed but was not reachable before), and escapes notes inside the generated XML.
- Activity and route IDs are validated to be numeric before they are used in a URL or a file name.
- Laps, photos and zones are returned as the complete API response; previously every field outside the validator's schema was dropped.
- Errors from an expired token that could not be refreshed say so, and a `connect-strava` attempt that cannot open a browser returns the URL to visit instead of waiting for the timeout.

### API Reference

The server implements the Model Context Protocol and exposes 27 tools for Strava API v3. See the source code in `internal/tools/` for implementation details.

### Contributing

Contributions welcome! Please submit a Pull Request.

</details>

---

## License

MIT License - see LICENSE file for details.

---

**Questions?** Open an issue on [GitHub](https://github.com/r-huijts/strava-mcp/issues).
