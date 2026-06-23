// Package state maps Claude Code hook events to flick tab states and resolves
// the color palette used to paint the Kitty tab for each state.
package state

import (
	"strings"

	"github.com/evgfitil/flick/internal/event"
)

// State is the visual tab state derived from a hook event.
type State int

const (
	// Ignore means the event carries no actionable signal; flick does nothing.
	Ignore State = iota
	// Working means the session is actively processing a user prompt.
	Working
	// NeedsYou means the session is waiting on the user (e.g. a permission
	// prompt) and the tab should draw attention.
	NeedsYou
	// Done is the sticky terminal state set when a session stops; it persists
	// until the next prompt, SessionEnd, or an explicit clear.
	Done
	// Clear resets the tab color back to the Kitty default.
	Clear
)

// String returns the lower-case name of the state for diagnostics.
func (s State) String() string {
	switch s {
	case Working:
		return "working"
	case NeedsYou:
		return "needs-you"
	case Done:
		return "done"
	case Clear:
		return "clear"
	default:
		return "ignore"
	}
}

// FromEvent maps a hook event to a tab state. The mapping mirrors the state
// model in the MVP plan: UserPromptSubmit supersedes any prior color with
// Working, a permission Notification is NeedsYou, Stop is the sticky Done
// state, SessionEnd clears the tab, and anything else is ignored.
//
// Notification filtering is primarily the job of the settings.json
// "permission_prompt" matcher (matcher-only, per the Task 1 findings). flick
// only inspects the free-text message opportunistically: an empty or
// permission-like message keeps the matcher's verdict (NeedsYou), while a
// message that clearly is not a permission prompt is ignored.
func FromEvent(e event.HookEvent) State {
	switch e.HookEventName {
	case "UserPromptSubmit":
		return Working
	case "Notification":
		if isPermissionNotification(e.Message) {
			return NeedsYou
		}
		return Ignore
	case "Stop":
		return Done
	case "SessionEnd":
		return Clear
	default:
		return Ignore
	}
}

// isPermissionNotification reports whether a Notification message should be
// treated as a request for user action. An empty message yields true so the
// settings.json matcher stays authoritative; a non-empty message is treated as
// actionable only when it contains a permission-like keyword.
func isPermissionNotification(message string) bool {
	if message == "" {
		return true
	}

	msg := strings.ToLower(message)
	keywords := []string{"permission", "approve", "waiting for your input", "needs your"}
	for _, kw := range keywords {
		if strings.Contains(msg, kw) {
			return true
		}
	}
	return false
}
