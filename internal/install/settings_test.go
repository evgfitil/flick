package install

import (
	"encoding/json"
	"strings"
	"testing"
)

const testBin = "/usr/local/bin/flick"

// parseHooks decodes the hooks block of a settings byte stream for assertions.
func parseHooks(t *testing.T, data []byte) map[string][]json.RawMessage {
	t.Helper()
	var settings map[string]json.RawMessage
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatalf("output is not valid JSON: %v", err)
	}
	hooks := map[string][]json.RawMessage{}
	if raw, ok := settings["hooks"]; ok {
		if err := json.Unmarshal(raw, &hooks); err != nil {
			t.Fatalf("hooks block is not valid JSON: %v", err)
		}
	}
	return hooks
}

// flickGroups returns the flick-owned groups for an event in the output.
func flickGroups(t *testing.T, data []byte, event string) []json.RawMessage {
	t.Helper()
	var out []json.RawMessage
	for _, g := range parseHooks(t, data)[event] {
		if isFlickGroup(g) {
			out = append(out, g)
		}
	}
	return out
}

func TestMergeAddsFourHooksToEmptyConfig(t *testing.T) {
	out, err := merge(nil, testBin)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}

	hooks := parseHooks(t, out)
	for _, ev := range flickEvents {
		groups := hooks[ev.name]
		if len(groups) != 1 {
			t.Fatalf("event %s: got %d groups, want 1", ev.name, len(groups))
		}
		if !isFlickGroup(groups[0]) {
			t.Errorf("event %s: group is not a flick group: %s", ev.name, groups[0])
		}

		var g hookGroup
		if err := json.Unmarshal(groups[0], &g); err != nil {
			t.Fatalf("event %s: decode group: %v", ev.name, err)
		}
		if g.Matcher != ev.matcher {
			t.Errorf("event %s: matcher = %q, want %q", ev.name, g.Matcher, ev.matcher)
		}
		if len(g.Hooks) != 1 || g.Hooks[0].Type != "command" {
			t.Fatalf("event %s: unexpected hooks %+v", ev.name, g.Hooks)
		}
		if want := testBin + " hook"; g.Hooks[0].Command != want {
			t.Errorf("event %s: command = %q, want %q", ev.name, g.Hooks[0].Command, want)
		}
	}
}

func TestMergePreservesUnrelatedKeysAndHooks(t *testing.T) {
	existing := []byte(`{
	  "model": "claude-opus-4-8",
	  "hooks": {
	    "SessionEnd": [
	      {"hooks": [{"type": "command", "command": "/opt/other.py", "timeout": 12}]}
	    ],
	    "PreToolUse": [
	      {"hooks": [{"type": "command", "command": "/opt/guard.py"}]}
	    ]
	  }
	}`)

	out, err := merge(existing, testBin)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}

	var settings map[string]json.RawMessage
	if err := json.Unmarshal(out, &settings); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if got := string(settings["model"]); got != `"claude-opus-4-8"` {
		t.Errorf("model not preserved: %s", got)
	}

	hooks := parseHooks(t, out)
	// Foreign PreToolUse event untouched.
	if len(hooks["PreToolUse"]) != 1 {
		t.Errorf("PreToolUse: got %d groups, want 1", len(hooks["PreToolUse"]))
	}
	// SessionEnd keeps the foreign group and gains exactly one flick group.
	if len(hooks["SessionEnd"]) != 2 {
		t.Fatalf("SessionEnd: got %d groups, want 2", len(hooks["SessionEnd"]))
	}
	if n := len(flickGroups(t, out, "SessionEnd")); n != 1 {
		t.Errorf("SessionEnd: got %d flick groups, want 1", n)
	}
	if !strings.Contains(string(out), "/opt/other.py") || !strings.Contains(string(out), "/opt/guard.py") {
		t.Error("foreign hook commands were dropped")
	}
}

func TestMergeIsIdempotent(t *testing.T) {
	first, err := merge(nil, testBin)
	if err != nil {
		t.Fatalf("first merge: %v", err)
	}
	second, err := merge(first, testBin)
	if err != nil {
		t.Fatalf("second merge: %v", err)
	}
	if string(first) != string(second) {
		t.Errorf("merge is not idempotent:\nfirst:\n%s\nsecond:\n%s", first, second)
	}
}

func TestMergeUpdatesStaleFlickPath(t *testing.T) {
	existing := []byte(`{
	  "hooks": {
	    "Stop": [
	      {"hooks": [{"type": "command", "command": "\"$HOME\"/go/bin/flick hook", "timeout": 5}]}
	    ]
	  }
	}`)

	out, err := merge(existing, testBin)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}

	groups := flickGroups(t, out, "Stop")
	if len(groups) != 1 {
		t.Fatalf("Stop: got %d flick groups, want 1 (no duplication)", len(groups))
	}
	var g hookGroup
	if err := json.Unmarshal(groups[0], &g); err != nil {
		t.Fatalf("decode group: %v", err)
	}
	if want := testBin + " hook"; g.Hooks[0].Command != want {
		t.Errorf("command not updated: got %q, want %q", g.Hooks[0].Command, want)
	}
}

func TestMergeCollapsesDuplicateFlickGroups(t *testing.T) {
	// A hand-edited file with two flick groups in one event must collapse to a
	// single group, matching the "never duplicated" guarantee.
	existing := []byte(`{
	  "hooks": {
	    "Stop": [
	      {"hooks": [{"type": "command", "command": "/old/a/flick hook"}]},
	      {"hooks": [{"type": "command", "command": "/old/b/flick hook"}]}
	    ]
	  }
	}`)

	out, err := merge(existing, testBin)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}

	groups := flickGroups(t, out, "Stop")
	if len(groups) != 1 {
		t.Fatalf("Stop: got %d flick groups, want 1 (duplicates collapsed)", len(groups))
	}
	var g hookGroup
	if err := json.Unmarshal(groups[0], &g); err != nil {
		t.Fatalf("decode group: %v", err)
	}
	if want := testBin + " hook"; g.Hooks[0].Command != want {
		t.Errorf("command not updated: got %q, want %q", g.Hooks[0].Command, want)
	}
}

func TestRemoveIsInverseAndPreservesForeignHooks(t *testing.T) {
	existing := []byte(`{
	  "model": "x",
	  "hooks": {
	    "SessionEnd": [
	      {"hooks": [{"type": "command", "command": "/opt/other.py", "timeout": 12}]}
	    ]
	  }
	}`)

	merged, err := merge(existing, testBin)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	removed, err := remove(merged)
	if err != nil {
		t.Fatalf("remove: %v", err)
	}

	hooks := parseHooks(t, removed)
	// The four flick-only events are pruned entirely.
	for _, ev := range []string{"UserPromptSubmit", "Stop", "Notification"} {
		if _, ok := hooks[ev]; ok {
			t.Errorf("event %s should be pruned after remove", ev)
		}
	}
	// SessionEnd keeps only the foreign group.
	if len(hooks["SessionEnd"]) != 1 {
		t.Fatalf("SessionEnd: got %d groups, want 1", len(hooks["SessionEnd"]))
	}
	if isFlickGroup(hooks["SessionEnd"][0]) {
		t.Error("foreign SessionEnd group was removed")
	}
	if !strings.Contains(string(removed), "/opt/other.py") {
		t.Error("foreign hook command was dropped on remove")
	}
}

func TestRemoveDropsHooksKeyWhenEmpty(t *testing.T) {
	merged, err := merge(nil, testBin)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	removed, err := remove(merged)
	if err != nil {
		t.Fatalf("remove: %v", err)
	}

	var settings map[string]json.RawMessage
	if err := json.Unmarshal(removed, &settings); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if _, ok := settings["hooks"]; ok {
		t.Errorf("hooks key should be dropped when no events remain: %s", removed)
	}
}

func TestNullHooksValueIsTreatedAsEmpty(t *testing.T) {
	existing := []byte(`{"hooks": null}`)

	out, err := merge(existing, testBin)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	var settings map[string]json.RawMessage
	if err := json.Unmarshal(out, &settings); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if _, ok := settings["hooks"]; !ok {
		t.Errorf("merge should add hooks for null hooks value: %s", out)
	}

	if _, err := remove(existing); err != nil {
		t.Fatalf("remove: %v", err)
	}
}

func TestMalformedJSONErrors(t *testing.T) {
	bad := []byte(`{"hooks": ]`)
	if _, err := merge(bad, testBin); err == nil {
		t.Error("merge: expected error on malformed JSON")
	}
	if _, err := remove(bad); err == nil {
		t.Error("remove: expected error on malformed JSON")
	}
}

func TestIsFlickCommand(t *testing.T) {
	tests := []struct {
		command string
		want    bool
	}{
		{"/usr/local/bin/flick hook", true},
		{`"$HOME"/go/bin/flick hook`, true},
		{"flick hook", true},
		{`"/path with space/flick" hook`, true},
		{"/usr/local/bin/flick clear", false},
		{"/opt/other.py", false},
		{"/usr/local/bin/notflick hook", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := isFlickCommand(tt.command); got != tt.want {
			t.Errorf("isFlickCommand(%q) = %v, want %v", tt.command, got, tt.want)
		}
	}
}

func TestFlickCommandQuotesSpaces(t *testing.T) {
	got := flickCommand("/path with space/flick")
	want := `"/path with space/flick" hook`
	if got != want {
		t.Errorf("flickCommand = %q, want %q", got, want)
	}
	if !isFlickCommand(got) {
		t.Errorf("quoted command not recognized as flick: %q", got)
	}
}
