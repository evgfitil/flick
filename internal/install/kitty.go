package install

import (
	"fmt"
	"io"
)

// kittyConfSnippet is the kitty.conf configuration flick needs for remote
// control over a user-private socket. It is print-only guidance: flick never
// edits kitty.conf. Kept as a stable constant so tests can assert its content.
const kittyConfSnippet = `# Allow remote control only over the listen socket, not the TTY escape channel.
allow_remote_control socket-only

# A user-scoped, per-instance socket. {kitty_pid} keeps each instance distinct
# and the path private to your user.
listen_on unix:/tmp/kitty-{kitty_pid}`

// remoteControlLive reports whether Kitty remote control looks enabled for the
// current session, inferred from KITTY_LISTEN_ON being present in the inherited
// environment. It is a hint for the install guidance, not the runtime guard
// (see env.CanPaint); getenv supplies environment lookups for testability.
func remoteControlLive(getenv func(string) string) bool {
	return getenv("KITTY_LISTEN_ON") != ""
}

// kittyStatusLine returns a one-line summary of whether remote control appears
// live for the current session, used to tailor the install guidance.
func kittyStatusLine(getenv func(string) string) string {
	if remoteControlLive(getenv) {
		return "Kitty remote control looks enabled (KITTY_LISTEN_ON is set)."
	}
	return "Kitty remote control does not look enabled (KITTY_LISTEN_ON is unset)."
}

// printKittyGuidance writes the Kitty remote-control status line and the
// kitty.conf snippet to w. It never edits kitty.conf; the user must apply the
// snippet themselves and restart Kitty.
func printKittyGuidance(w io.Writer, getenv func(string) string) {
	_, _ = fmt.Fprintf(w, "\nKitty: %s\n", kittyStatusLine(getenv))
	_, _ = fmt.Fprintln(w, "flick needs remote control enabled. Add this to your kitty.conf:")
	_, _ = fmt.Fprintf(w, "\n%s\n\n", kittyConfSnippet)
	_, _ = fmt.Fprintln(w, "Then restart Kitty (or start a new instance) so the socket is created.")
}
