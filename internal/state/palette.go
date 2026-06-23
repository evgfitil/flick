package state

// Default tab colors. Working is blue, NeedsYou is amber, Done is green.
const (
	defaultWorking  = "#2563eb"
	defaultNeedsYou = "#f59e0b"
	defaultDone     = "#22c55e"
)

// resetColor is the Kitty sentinel that reverts a tab color to the theme
// default.
const resetColor = "NONE"

// Palette holds the resolved color for each paintable state.
type Palette struct {
	Working  string
	NeedsYou string
	Done     string
}

// DefaultPalette returns the built-in palette.
func DefaultPalette() Palette {
	return Palette{
		Working:  defaultWorking,
		NeedsYou: defaultNeedsYou,
		Done:     defaultDone,
	}
}

// LoadPalette builds a palette from the FLICK_COLOR_WORKING,
// FLICK_COLOR_NEEDS_YOU, and FLICK_COLOR_DONE environment variables, read via
// getenv. A missing or invalid override falls back to the default for that
// state.
func LoadPalette(getenv func(string) string) Palette {
	p := DefaultPalette()
	p.Working = override(getenv("FLICK_COLOR_WORKING"), p.Working)
	p.NeedsYou = override(getenv("FLICK_COLOR_NEEDS_YOU"), p.NeedsYou)
	p.Done = override(getenv("FLICK_COLOR_DONE"), p.Done)
	return p
}

// override returns value when it is a valid color, otherwise fallback.
func override(value, fallback string) string {
	if isValidColor(value) {
		return value
	}
	return fallback
}

// Colors returns the Kitty color key→value map for a state and whether flick
// should issue a paint call. Working, NeedsYou, and Done paint inactive_bg
// (primary, seen from another tab) and active_bg. Clear reverts both keys to
// NONE. Ignore returns nil and false.
func (p Palette) Colors(s State) (map[string]string, bool) {
	var c string
	switch s {
	case Working:
		c = p.Working
	case NeedsYou:
		c = p.NeedsYou
	case Done:
		c = p.Done
	case Clear:
		c = resetColor
	default:
		return nil, false
	}

	return map[string]string{"inactive_bg": c, "active_bg": c}, true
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
