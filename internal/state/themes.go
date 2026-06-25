package state

import "strings"

// Theme bundles a light and a dark Palette under a stable name. The built-in
// themes embed the verified hex values from docs/adr/0002-tab-themes.md, in slot
// order working / needs-you / done with the acc / a_bg / i_bg triplet mapped to
// StateColors{Accent, ActiveBg, InactiveBg}.
type Theme struct {
	Name  string
	Light Palette
	Dark  Palette
}

// Built-in theme names.
const (
	themeSignal  = "signal"
	themeTerra   = "terra"
	themeGlacier = "glacier"
)

// Supported appearance variants.
const (
	appearanceLight = "light"
	appearanceDark  = "dark"
)

// Built-in default theme and appearance (ADR 0002).
const (
	defaultThemeName      = themeSignal
	defaultAppearanceName = appearanceLight
)

// themes is the registry of built-in themes keyed by lowercase name.
var themes = map[string]Theme{
	themeSignal: {
		Name: themeSignal,
		Light: Palette{
			Working:  StateColors{Accent: "#3f8fd6", ActiveBg: "#b9cbd8", InactiveBg: "#cbd4d8"},
			NeedsYou: StateColors{Accent: "#e0a02e", ActiveBg: "#ddcfb3", InactiveBg: "#dcd5c5"},
			Done:     StateColors{Accent: "#9670d6", ActiveBg: "#cdc4d8", InactiveBg: "#d4d0d8"},
		},
		Dark: Palette{
			Working:  StateColors{Accent: "#5fa3e6", ActiveBg: "#354454", InactiveBg: "#303a45"},
			NeedsYou: StateColors{Accent: "#ecb656", ActiveBg: "#514837", InactiveBg: "#413d34"},
			Done:     StateColors{Accent: "#b08fe6", ActiveBg: "#454054", InactiveBg: "#3a3845"},
		},
	},
	themeTerra: {
		Name: themeTerra,
		Light: Palette{
			Working:  StateColors{Accent: "#4f9d8a", ActiveBg: "#bdcec7", InactiveBg: "#ccd5cf"},
			NeedsYou: StateColors{Accent: "#d97b4f", ActiveBg: "#dbc7ba", InactiveBg: "#dcd1c9"},
			Done:     StateColors{Accent: "#9d6b9b", ActiveBg: "#cec3cb", InactiveBg: "#d5d0d1"},
		},
		Dark: Palette{
			Working:  StateColors{Accent: "#6bb8a4", ActiveBg: "#374846", InactiveBg: "#323d3d"},
			NeedsYou: StateColors{Accent: "#e89669", ActiveBg: "#50413b", InactiveBg: "#413936"},
			Done:     StateColors{Accent: "#b88cb6", ActiveBg: "#463f4a", InactiveBg: "#3b383f"},
		},
	},
	themeGlacier: {
		Name: themeGlacier,
		Light: Palette{
			Working:  StateColors{Accent: "#3aa9b8", ActiveBg: "#b8d1d1", InactiveBg: "#cad6d4"},
			NeedsYou: StateColors{Accent: "#d4a83a", ActiveBg: "#dad1b5", InactiveBg: "#dbd6c7"},
			Done:     StateColors{Accent: "#6f72d4", ActiveBg: "#c4c5d7", InactiveBg: "#d0d0d8"},
		},
		Dark: Palette{
			Working:  StateColors{Accent: "#52c4d4", ActiveBg: "#324a50", InactiveBg: "#2f3e43"},
			NeedsYou: StateColors{Accent: "#e6c45a", ActiveBg: "#504a38", InactiveBg: "#413e34"},
			Done:     StateColors{Accent: "#8a8de6", ActiveBg: "#3d3f54", InactiveBg: "#363845"},
		},
	},
}

// ThemeByName returns the built-in theme registered under name
// (case-insensitive) and whether it exists.
func ThemeByName(name string) (Theme, bool) {
	t, ok := themes[strings.ToLower(name)]
	return t, ok
}

// Variant returns the Palette for the given appearance. The dark variant is
// returned for "dark" (case-insensitive); any other value resolves to light.
func (t Theme) Variant(appearance string) Palette {
	if strings.ToLower(appearance) == appearanceDark {
		return t.Dark
	}
	return t.Light
}

// ValidTheme reports whether name is a known built-in theme (case-insensitive).
func ValidTheme(name string) bool {
	_, ok := themes[strings.ToLower(name)]
	return ok
}

// ValidAppearance reports whether appearance is a supported variant
// (case-insensitive).
func ValidAppearance(appearance string) bool {
	switch strings.ToLower(appearance) {
	case appearanceLight, appearanceDark:
		return true
	default:
		return false
	}
}

// ResolvePalette resolves the palette for the given theme and appearance,
// falling back to the built-in default (Signal/light) when either is unknown,
// then applies the FLICK_COLOR_WORKING / FLICK_COLOR_NEEDS_YOU / FLICK_COLOR_DONE
// escape hatch: each set override replaces that state's ActiveBg and InactiveBg
// with the single given color while preserving the accent.
func ResolvePalette(getenv func(string) string, theme, appearance string) Palette {
	t, ok := ThemeByName(theme)
	if !ok {
		t, _ = ThemeByName(defaultThemeName)
	}
	if !ValidAppearance(appearance) {
		appearance = defaultAppearanceName
	}

	p := t.Variant(appearance)
	p.Working = overrideBg(p.Working, getenv("FLICK_COLOR_WORKING"))
	p.NeedsYou = overrideBg(p.NeedsYou, getenv("FLICK_COLOR_NEEDS_YOU"))
	p.Done = overrideBg(p.Done, getenv("FLICK_COLOR_DONE"))
	return p
}
