// Package install wires flick's Claude Code hooks into the global
// settings.json. The merge and remove logic here is pure: it transforms one
// settings.json byte stream into another without touching the filesystem.
// Unrelated top-level keys, unrelated hook events, and foreign hook entries are
// preserved verbatim (carried as json.RawMessage) so flick only ever adds,
// updates, or removes its own four hooks.
package install

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

// notificationMatcher is the matcher flick's Notification hook uses so only
// permission prompts (not arbitrary notifications) reach flick.
const notificationMatcher = "permission_prompt"

// flickEvents lists the Claude Code hook events flick registers, in a stable
// order. Only Notification carries a matcher; the rest match unconditionally.
var flickEvents = []struct {
	name    string
	matcher string
}{
	{name: "UserPromptSubmit"},
	{name: "Stop"},
	{name: "SessionEnd"},
	{name: "Notification", matcher: notificationMatcher},
}

// hookEntry is a single command hook within a group.
type hookEntry struct {
	Type    string `json:"type"`
	Command string `json:"command"`
}

// hookGroup is one entry in an event's hook array: an optional matcher plus the
// command hooks it triggers. Only the fields flick writes are modeled; foreign
// groups are never decoded into this type (they stay as json.RawMessage).
type hookGroup struct {
	Matcher string      `json:"matcher,omitempty"`
	Hooks   []hookEntry `json:"hooks"`
}

// probeGroup is a read-only view used to detect whether a foreign group is in
// fact a flick group, by inspecting its hook commands.
type probeGroup struct {
	Hooks []struct {
		Command string `json:"command"`
	} `json:"hooks"`
}

// merge returns settings with flick's four hooks registered to run binPath.
// It is idempotent: an existing flick group for an event is updated in place
// (picking up a new binPath), never duplicated; foreign groups and keys are
// preserved. The input may be empty (treated as an empty config).
func merge(existing []byte, binPath string) ([]byte, error) {
	settings, err := decodeSettings(existing)
	if err != nil {
		return nil, err
	}
	hooks, err := decodeHooks(settings)
	if err != nil {
		return nil, err
	}

	cmd := flickCommand(binPath)
	for _, ev := range flickEvents {
		group := hookGroup{
			Matcher: ev.matcher,
			Hooks:   []hookEntry{{Type: "command", Command: cmd}},
		}
		raw, err := json.Marshal(group)
		if err != nil {
			return nil, fmt.Errorf("encode %s hook: %w", ev.name, err)
		}

		// Drop every existing flick group, then append exactly one fresh
		// group, so a file with duplicate flick groups (e.g. hand-edited)
		// collapses to a single hook rather than keeping the extras.
		kept := make([]json.RawMessage, 0, len(hooks[ev.name]))
		for _, g := range hooks[ev.name] {
			if !isFlickGroup(g) {
				kept = append(kept, g)
			}
		}
		hooks[ev.name] = append(kept, raw)
	}

	return encodeSettings(settings, hooks)
}

// remove returns settings with flick's hooks stripped from every event. Event
// arrays left empty are pruned, and the hooks key is dropped if no events
// remain. Foreign groups and unrelated keys are preserved.
func remove(existing []byte) ([]byte, error) {
	settings, err := decodeSettings(existing)
	if err != nil {
		return nil, err
	}
	hooks, err := decodeHooks(settings)
	if err != nil {
		return nil, err
	}

	for name, groups := range hooks {
		kept := make([]json.RawMessage, 0, len(groups))
		for _, g := range groups {
			if !isFlickGroup(g) {
				kept = append(kept, g)
			}
		}
		if len(kept) == 0 {
			delete(hooks, name)
		} else {
			hooks[name] = kept
		}
	}

	return encodeSettings(settings, hooks)
}

// canonicalize round-trips settings.json through the same decode/encode path
// merge and remove use, without changing any hooks. Comparing a transform's
// output against the canonical form of the input reveals whether the transform
// actually changed flick's hooks, as opposed to merely reformatting a file that
// happened to be indented or ordered differently. It returns the canonical bytes
// and false when the input is malformed (callers fall back to a raw comparison).
func canonicalize(existing []byte) ([]byte, bool) {
	settings, err := decodeSettings(existing)
	if err != nil {
		return nil, false
	}
	hooks, err := decodeHooks(settings)
	if err != nil {
		return nil, false
	}
	out, err := encodeSettings(settings, hooks)
	if err != nil {
		return nil, false
	}
	return out, true
}

// decodeSettings parses settings.json into a key-preserving map. Empty or
// whitespace-only input yields an empty config (not an error).
func decodeSettings(data []byte) (map[string]json.RawMessage, error) {
	settings := map[string]json.RawMessage{}
	if len(bytes.TrimSpace(data)) == 0 {
		return settings, nil
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		return nil, fmt.Errorf("parse settings: %w", err)
	}
	return settings, nil
}

// decodeHooks extracts the hooks object as event name to raw group arrays. A
// missing or empty hooks key yields an empty map.
func decodeHooks(settings map[string]json.RawMessage) (map[string][]json.RawMessage, error) {
	hooks := map[string][]json.RawMessage{}
	raw, ok := settings["hooks"]
	if !ok || len(bytes.TrimSpace(raw)) == 0 {
		return hooks, nil
	}
	if err := json.Unmarshal(raw, &hooks); err != nil {
		return nil, fmt.Errorf("parse hooks: %w", err)
	}
	// A JSON null leaves the map nil after unmarshal; treat it as the
	// missing/empty case so callers can safely assign into it.
	if hooks == nil {
		hooks = map[string][]json.RawMessage{}
	}
	return hooks, nil
}

// encodeSettings folds hooks back into settings and renders indented JSON. The
// hooks key is dropped when no events remain. Output is deterministic (map keys
// are sorted by encoding/json), so re-running merge produces identical bytes.
func encodeSettings(settings map[string]json.RawMessage, hooks map[string][]json.RawMessage) ([]byte, error) {
	if len(hooks) == 0 {
		delete(settings, "hooks")
	} else {
		raw, err := json.Marshal(hooks)
		if err != nil {
			return nil, fmt.Errorf("encode hooks: %w", err)
		}
		settings["hooks"] = raw
	}

	out, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode settings: %w", err)
	}
	return append(out, '\n'), nil
}

// isFlickGroup reports whether a hook group is one flick owns, i.e. any of its
// hook commands runs the flick binary's hook subcommand.
func isFlickGroup(group json.RawMessage) bool {
	var pg probeGroup
	if err := json.Unmarshal(group, &pg); err != nil {
		return false
	}
	for _, h := range pg.Hooks {
		if isFlickCommand(h.Command) {
			return true
		}
	}
	return false
}

// isFlickCommand reports whether command invokes "<...>/flick hook", matching on
// the binary's basename so any install path (or the legacy "$HOME"/go/bin form)
// is recognized.
func isFlickCommand(command string) bool {
	c := strings.TrimSpace(command)
	if !strings.HasSuffix(c, " hook") {
		return false
	}
	bin := strings.TrimSpace(strings.TrimSuffix(c, " hook"))
	bin = strings.Trim(bin, `"'`)
	return filepath.Base(bin) == "flick"
}

// flickCommand renders the hook command string for binPath, quoting the path
// when it contains whitespace so the shell sees a single argument.
func flickCommand(binPath string) string {
	if strings.ContainsAny(binPath, " \t") {
		return fmt.Sprintf("%q hook", binPath)
	}
	return binPath + " hook"
}
