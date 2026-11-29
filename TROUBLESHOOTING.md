# Troubleshooting the Server in OpenCode

If `opencode mcp list` does not show `✓ strava connected`, work through these steps.

## Step 1: See What OpenCode Knows

```sh
opencode mcp list
```

- The server is missing: it is not configured for this project. Add it with `opencode mcp add strava -- strava-mcp` (plus `--global` for every project), or rely on the `opencode.jsonc` in this repository when you work inside the checkout.
- `needs authentication`: only remote servers need that; this one is a local command.
- It is listed but not connected: continue below.

## Step 2: Run the Command by Hand

Run exactly what the configuration says. With the binary installed that is:

```sh
strava-mcp
```

You should see a line like `time=… level=INFO msg="Starting Strava MCP Server v…"` and then nothing: the server is waiting for the client on stdin. Press Ctrl-D to exit. Common failures:

- `command not found`: the binary is not on your `PATH`. `go install` puts it in `$(go env GOPATH)/bin`, usually `~/go/bin`.
- The command is `go run ./cmd/strava-mcp`: this needs Go 1.25 or newer and only works with the repository as the working directory. The first run compiles the server; if that takes longer than the startup timeout, run `make build` once and change the command to `./bin/strava-mcp`.

Set `LOG_LEVEL=debug` in the server's `environment` for a verbose log.

## Step 3: Check the Client Log

OpenCode records the server's stderr. Look for the startup line; if it is missing, the process died before reaching the protocol, and the lines above it say why.

## Step 4: Check the Tools

Inside OpenCode, the tools are listed as `strava_<tool>`. If the server is connected but the assistant does not use them, check that a `permissions` entry does not deny them (`"strava_*"`), and run `/reload` to force a fresh tool list.

## Common Problems

### "Port 8111 is already in use"

A connection attempt is still waiting for you, or another program uses the port. Finish the attempt, or choose another port with `STRAVA_AUTH_PORT` in the server's `environment`. When you forward the port over SSH, forward the one you chose.

### "Connect my Strava account" returns a URL instead of opening a browser

The server could not open a browser on the machine it runs on. Open the URL it gives you within five minutes. On a remote machine, forward the port first:

```sh
ssh -L 8111:localhost:8111 your-server
```

If you cannot reach the port at all, run `strava-mcp setup-auth` in a terminal on the server; it needs no callback server.

### "Missing Strava access token" / "Not connected"

No credentials were found. Say "Connect my Strava account", or set the four `STRAVA_*` variables in the environment or in a `.env` file in the server's working directory. `strava-mcp check` shows which credentials the server found and whether Strava accepts them.

### "requires a Strava subscription" / "Access denied"

The Strava account lacks a subscription or a scope for that endpoint. Reconnecting asks for the full set of scopes.

### Still Stuck

- `go test ./...` in the repository runs the test suite, including the stdio smoke tests against a fresh build.
- Open an issue with the output of `strava-mcp version`, `opencode mcp list` and the server's stderr. Remove tokens and secrets before sharing.
