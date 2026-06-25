package state

// Default per-state colors used by DefaultPalette until repointed to a built-in
// theme in Task 2. Working is blue, NeedsYou is amber, Done is green; each pairs
// a neutral accent (tab title) with active/inactive backgrounds.
const (
	defaultWorking  = "#2563eb"
	defaultNeedsYou = "#f59e0b"
	defaultDone     = "#22c55e"
	defaultAccent   = "#ffffff"
)

// resetColor is the Kitty sentinel that reverts a tab color to the theme
// default.
const resetColor = "NONE"

// StateColors is the resolved color model for one paintable state: an accent
// (tab title, mapped to active_fg and inactive_fg) and the active/inactive tab
// backgrounds.
type StateColors struct {
	Accent     string
	ActiveBg   string
	InactiveBg string
}

// Palette holds the resolved StateColors for each paintable state.
type Palette struct {
	Working  StateColors
	NeedsYou StateColors
	Done     StateColors
}

// DefaultPalette returns the built-in palette. This is a temporary inline
// palette repointed to the Signal/light theme in Task 2.
func DefaultPalette() Palette {
	return Palette{
		Working:  StateColors{Accent: defaultAccent, ActiveBg: defaultWorking, InactiveBg: defaultWorking},
		NeedsYou: StateColors{Accent: defaultAccent, ActiveBg: defaultNeedsYou, InactiveBg: defaultNeedsYou},
		Done:     StateColors{Accent: defaultAccent, ActiveBg: defaultDone, InactiveBg: defaultDone},
	}
}

// LoadPalette builds a palette from the FLICK_COLOR_WORKING,
// FLICK_COLOR_NEEDS_YOU, and FLICK_COLOR_DONE environment variables, read via
// getenv. Each override replaces both backgrounds (ActiveBg and InactiveBg) for
// its state while keeping the accent; a missing or invalid override leaves that
// state at the default.
func LoadPalette(getenv func(string) string) Palette {
	p := DefaultPalette()
	p.Working = overrideBg(p.Working, getenv("FLICK_COLOR_WORKING"))
	p.NeedsYou = overrideBg(p.NeedsYou, getenv("FLICK_COLOR_NEEDS_YOU"))
	p.Done = overrideBg(p.Done, getenv("FLICK_COLOR_DONE"))
	return p
}

// overrideBg returns sc with both backgrounds set to value when value is a valid
// color, otherwise sc unchanged. The accent is always preserved.
func overrideBg(sc StateColors, value string) StateColors {
	if isValidColor(value) {
		sc.ActiveBg = value
		sc.InactiveBg = value
	}
	return sc
}

// Colors returns the Kitty color key→value map for a state and whether flick
// should issue a paint call. Working, NeedsYou, and Done paint four keys: the
// accent on active_fg and inactive_fg, and the per-state active_bg and
// inactive_bg. Clear reverts all four keys to NONE. Ignore returns nil and
// false.
func (p Palette) Colors(s State) (map[string]string, bool) {
	var sc StateColors
	switch s {
	case Working:
		sc = p.Working
	case NeedsYou:
		sc = p.NeedsYou
	case Done:
		sc = p.Done
	case Clear:
		return map[string]string{
			"active_fg":   resetColor,
			"inactive_fg": resetColor,
			"active_bg":   resetColor,
			"inactive_bg": resetColor,
		}, true
	default:
		return nil, false
	}

	return map[string]string{
		"active_fg":   sc.Accent,
		"inactive_fg": sc.Accent,
		"active_bg":   sc.ActiveBg,
		"inactive_bg": sc.InactiveBg,
	}, true
}

// isValidColor reports whether s is a color flick will pass to Kitty: either a
// hex color (#rgb, #rrggbb, or #rrggbbaa) or a named color. Kitty's named
// colors include X11 names that carry a numeric suffix (e.g. gray50,
// dodgerblue2), so a name may contain digits after its leading letter; a
// purely numeric string is not a color name.
func isValidColor(s string) bool {
	if s == "" {
		return false
	}

	if s[0] == '#' {
		hex := s[1:]
		if len(hex) != 3 && len(hex) != 6 && len(hex) != 8 {
			return false
		}
		for _, r := range hex {
			if !isHexDigit(r) {
				return false
			}
		}
		return true
	}

	// A color name must start with a letter; remaining runes may be letters or
	// digits (X11 names such as gray50 or dodgerblue2).
	for i, r := range s {
		if i == 0 {
			if !isLetter(r) {
				return false
			}
			continue
		}
		if !isLetter(r) && !isDigit(r) {
			return false
		}
	}
	return true
}

func isHexDigit(r rune) bool {
	return (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')
}

func isLetter(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

func isDigit(r rune) bool {
	return r >= '0' && r <= '9'
}
