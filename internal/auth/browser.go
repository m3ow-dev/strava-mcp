package auth

import (
	"os/exec"
	"runtime"
	"time"
)

// browserSettleDelay is how long a URL handler may take to exit before it is
// assumed to have handed the URL to a browser.
const browserSettleDelay = 2 * time.Second

// OpenBrowser opens url in the user's default browser. It reports whether a
// browser application actually took the URL: a handler that exits with an
// error right away (xdg-open without a display, a missing command) reports
// false, while one that exits cleanly or is still running after a short
// settle delay reports true.
//
// The handler's standard streams are detached, so nothing a browser prints
// can leak into this process's stdout, which carries the MCP protocol.
func OpenBrowser(url string) (bool, error) {
	return launch(browserCommand(url), browserSettleDelay)
}

// launch starts cmd and judges from its exit whether it did its job. A
// process that fails to start or exits non-zero within settle has failed; one
// that exits cleanly, or is still running after settle (having become, or
// handed over to, the browser), has succeeded.
func launch(cmd *exec.Cmd, settle time.Duration) (bool, error) {
	if err := cmd.Start(); err != nil {
		return false, err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	timer := time.NewTimer(settle)
	defer timer.Stop()
	select {
	case err := <-exited:
		return err == nil, err
	case <-timer.C:
		return true, nil
	}
}

// browserCommand returns the platform command that opens url.
func browserCommand(url string) *exec.Cmd {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", url)
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		return exec.Command("xdg-open", url)
	}
}
