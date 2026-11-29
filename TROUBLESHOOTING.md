# Troubleshooting

Ordered by what you see. Steps that name OpenCode apply to it specifically; the rest holds for any MCP client.

## The server does not connect

1. **See what the client knows.** In OpenCode:

   ```sh
   opencode mcp list
   ```

   - The server is missing: it is not configured for this project. Add it with `opencode mcp add strava -- strava-mcp` (plus `--global` for every project), or rely on the `opencode.jsonc` in this repository when you work inside the checkout.
   - Listed but not connected: continue below.

2. **Run the command by hand**, exactly as configured. With the binary installed that is:

   ```sh
   strava-mcp
   ```

   You should see a line like `time=… level=INFO msg="Starting Strava MCP Server v…"` and then nothing: the server is waiting for the client on stdin. Press Ctrl-D to exit. Anything else is the error:

   - `command not found`: the binary is not on your `PATH`. `go install` puts it in `$(go env GOPATH)/bin`, usually `~/go/bin`.
   - `go install …@latest` installs an old build, or fails, right after a release: the module proxy caches what `@latest` means, and the cache takes a while to expire. Pin the release instead — `go install github.com/m3ow-dev/strava-mcp/cmd/strava-mcp@v1.3.0` — which is served as soon as the tag exists.
   - `go install` ends with `module declares its path as: … but was required as: …`: the module path in the repository's `go.mod` does not match the address. The module is `github.com/m3ow-dev/strava-mcp`. To install from a checkout instead: `make install`.
   - The command is `go run ./cmd/strava-mcp`: this needs Go 1.25 or newer and only works with the repository as the working directory. The first run compiles the server; if that exceeds the startup timeout, run `make build` once and change the command to `./bin/strava-mcp`.

3. **Read the client's log.** The client records the server's stderr. If the startup line is missing, the process died before reaching the protocol, and the lines above it say why. Set `LOG_LEVEL=debug` in the server's `environment` for a verbose log.

4. **Check the tools.** In OpenCode the tools are listed as `strava_<tool>`. If the server is connected but the assistant does not use them, make sure no `permissions` entry denies them (`"strava_*"`), then run `/reload` for a fresh tool list. In other clients, confirm the configuration file is valid JSON — no trailing commas unless the file is `.jsonc`.

## "Connect my Strava account" returns a URL instead of opening a browser

The server could not open a browser on the machine it runs on — expected over SSH or in a container. Open the URL it gives you within five minutes. On a remote machine, forward the port first:

```sh
ssh -L 8111:localhost:8111 your-server
```

If you cannot reach the port at all, run `strava-mcp setup-auth` in a terminal on the server; it needs no callback server.

If you expected a browser to open, check that one is installed and that `DISPLAY` is set in the server's environment; on Linux the server calls `xdg-open`.

## "Port 8111 is already in use"

A connection attempt is still waiting for you, or another program uses the port. Finish the attempt, or choose another port with `STRAVA_AUTH_PORT` in the server's `environment`. When you forward the port over SSH, forward the one you chose.

## "Missing Strava access token" or "Not connected"

No credentials were found. Say "Connect my Strava account", or set the four `STRAVA_*` variables in the environment or in a `.env` file in the server's working directory.

`strava-mcp check` shows which credentials the server found, where each one comes from, and whether Strava accepts them. It never prints them.

## "Connection Failed — Failed to exchange authorization code"

Strava rejected the Client ID or Client Secret, or the code had already been used. Check both values on [strava.com/settings/api](https://www.strava.com/settings/api) and start again with "Connect my Strava account". A new Client Secret invalidates the old one; reconnect after regenerating it.

## A tool answers with 🔒 and "Extended Access Tier"

`explore-segments` and `get-segment-leaderboard` do this on every personal application. Strava serves segment search only to its Extended Access Tier (since 1 September 2026) and answers leaderboards with 403 for other applications. Neither a Strava subscription nor reconnecting changes that. Find and star segments on strava.com, then use `list-starred-segments`, `get-segment` and `list-segment-efforts`.

## "requires a Strava subscription" or "Access denied"

The Strava account, or the connection, lacks a subscription or a scope for that endpoint. Reconnecting requests every scope.

## "Rate limit reached"

Strava allows a Standard Tier application 100 read requests per 15 minutes and 1,000 per day. Wait a few minutes, and keep `maxApiCalls` of `get-all-activities` small when you fetch a long history.

## Still stuck

- `make test` in the repository runs the test suite, including stdio smoke tests against a fresh build. The tests do not contact Strava.
- `strava-mcp version` reports the exact build; include its output.
- Open an issue at [m3ow-dev/strava-mcp/issues](https://github.com/m3ow-dev/strava-mcp/issues) with the version, what the client logged, and the server's stderr. Remove tokens and secrets before sharing.
