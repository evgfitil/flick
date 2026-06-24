// Package event parses Claude Code hook events delivered as JSON on stdin.
package event

import (
	"encoding/json"
	"fmt"
	"io"
)

// HookEvent is the subset of a Claude Code hook payload that flick needs to
// decide tab state. Fields not present in a given event stay at their zero
// value (an empty string).
type HookEvent struct {
	// HookEventName is the event type, e.g. "Stop", "Notification",
	// "UserPromptSubmit", "SessionEnd".
	HookEventName string `json:"hook_event_name"`
	// SessionID identifies the originating Claude Code session.
	SessionID string `json:"session_id"`
	// Cwd is the working directory of the session.
	Cwd string `json:"cwd"`
	// Message carries free-text detail (present on Notification events). It is
	// advisory only and must not be relied upon as a structured discriminator.
	Message string `json:"message"`
}

// Parse reads a single hook event JSON object from r and decodes it into a
// HookEvent. It returns a wrapped error if the input is empty or not valid
// JSON.
func Parse(r io.Reader) (HookEvent, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return HookEvent{}, fmt.Errorf("event: read hook input: %w", err)
	}

	if len(data) == 0 {
		return HookEvent{}, fmt.Errorf("event: empty hook input")
	}

	var e HookEvent
	if err := json.Unmarshal(data, &e); err != nil {
		return HookEvent{}, fmt.Errorf("event: decode hook JSON: %w", err)
	}

	return e, nil
}
