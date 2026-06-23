package event

import (
	"errors"
	"strings"
	"testing"
)

func TestParseValid(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  HookEvent
	}{
		{
			name:  "Stop",
			input: `{"hook_event_name":"Stop","session_id":"s1","cwd":"/repo"}`,
			want:  HookEvent{HookEventName: "Stop", SessionID: "s1", Cwd: "/repo"},
		},
		{
			name:  "Notification with message",
			input: `{"hook_event_name":"Notification","session_id":"s2","cwd":"/repo","message":"permission needed"}`,
			want:  HookEvent{HookEventName: "Notification", SessionID: "s2", Cwd: "/repo", Message: "permission needed"},
		},
		{
			name:  "UserPromptSubmit",
			input: `{"hook_event_name":"UserPromptSubmit","session_id":"s3","cwd":"/repo"}`,
			want:  HookEvent{HookEventName: "UserPromptSubmit", SessionID: "s3", Cwd: "/repo"},
		},
		{
			name:  "SessionEnd",
			input: `{"hook_event_name":"SessionEnd","session_id":"s4","cwd":"/repo"}`,
			want:  HookEvent{HookEventName: "SessionEnd", SessionID: "s4", Cwd: "/repo"},
		},
		{
			name:  "unknown fields ignored",
			input: `{"hook_event_name":"Stop","extra":"x","tool_name":"Bash"}`,
			want:  HookEvent{HookEventName: "Stop"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(strings.NewReader(tt.input))
			if err != nil {
				t.Fatalf("Parse() unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("Parse() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{name: "empty input", input: ""},
		{name: "malformed JSON", input: `{"hook_event_name":`},
		{name: "not an object", input: `not json at all`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse(strings.NewReader(tt.input))
			if err == nil {
				t.Fatalf("Parse(%q) expected error, got nil", tt.input)
			}
		})
	}
}

// errReader always fails, to exercise the read-error branch.
type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("boom") }

func TestParseReadError(t *testing.T) {
	_, err := Parse(errReader{})
	if err == nil {
		t.Fatal("Parse() expected error on read failure, got nil")
	}
	if !strings.Contains(err.Error(), "read hook input") {
		t.Errorf("Parse() error = %v, want it to mention read failure", err)
	}
}
