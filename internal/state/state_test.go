package state

import (
	"testing"

	"github.com/evgfitil/flick/internal/event"
)

func TestFromEvent(t *testing.T) {
	tests := []struct {
		name string
		ev   event.HookEvent
		want State
	}{
		{
			name: "UserPromptSubmit -> Working",
			ev:   event.HookEvent{HookEventName: "UserPromptSubmit"},
			want: Working,
		},
		{
			name: "Notification with empty message -> NeedsYou (matcher-only)",
			ev:   event.HookEvent{HookEventName: "Notification"},
			want: NeedsYou,
		},
		{
			name: "Notification with permission message -> NeedsYou",
			ev:   event.HookEvent{HookEventName: "Notification", Message: "Claude needs your permission to run Bash"},
			want: NeedsYou,
		},
		{
			// Matcher-only: any Notification reaching flick is trusted, so even a
			// message whose wording does not look like a permission prompt still
			// paints NeedsYou. flick must not second-guess the settings.json matcher.
			name: "Notification with unrelated message -> NeedsYou (matcher authoritative)",
			ev:   event.HookEvent{HookEventName: "Notification", Message: "Background task finished"},
			want: NeedsYou,
		},
		{
			name: "Stop -> Done (sticky)",
			ev:   event.HookEvent{HookEventName: "Stop"},
			want: Done,
		},
		{
			name: "SessionEnd -> Clear",
			ev:   event.HookEvent{HookEventName: "SessionEnd"},
			want: Clear,
		},
		{
			name: "unknown event -> Ignore",
			ev:   event.HookEvent{HookEventName: "PreToolUse"},
			want: Ignore,
		},
		{
			name: "empty event -> Ignore",
			ev:   event.HookEvent{},
			want: Ignore,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FromEvent(tt.ev); got != tt.want {
				t.Errorf("FromEvent(%+v) = %v, want %v", tt.ev, got, tt.want)
			}
		})
	}
}

func TestStateString(t *testing.T) {
	tests := []struct {
		s    State
		want string
	}{
		{Working, "working"},
		{NeedsYou, "needs-you"},
		{Done, "done"},
		{Clear, "clear"},
		{Ignore, "ignore"},
		{State(99), "ignore"},
	}

	for _, tt := range tests {
		if got := tt.s.String(); got != tt.want {
			t.Errorf("State(%d).String() = %q, want %q", tt.s, got, tt.want)
		}
	}
}
