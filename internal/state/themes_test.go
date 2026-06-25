package state

import "testing"

// TestThemeValues asserts every built-in theme/variant exposes the exact hex
// values from docs/adr/0002-tab-themes.md (slot order working / needs-you / done,
// triplet acc / a_bg / i_bg).
func TestThemeValues(t *testing.T) {
	tests := []struct {
		theme      string
		appearance string
		want       Palette
	}{
		{
			theme: "signal", appearance: "light",
			want: Palette{
				Working:  StateColors{Accent: "#3f8fd6", ActiveBg: "#b9cbd8", InactiveBg: "#cbd4d8"},
				NeedsYou: StateColors{Accent: "#e0a02e", ActiveBg: "#ddcfb3", InactiveBg: "#dcd5c5"},
				Done:     StateColors{Accent: "#9670d6", ActiveBg: "#cdc4d8", InactiveBg: "#d4d0d8"},
			},
		},
		{
			theme: "signal", appearance: "dark",
			want: Palette{
				Working:  StateColors{Accent: "#5fa3e6", ActiveBg: "#354454", InactiveBg: "#303a45"},
				NeedsYou: StateColors{Accent: "#ecb656", ActiveBg: "#514837", InactiveBg: "#413d34"},
				Done:     StateColors{Accent: "#b08fe6", ActiveBg: "#454054", InactiveBg: "#3a3845"},
			},
		},
		{
			theme: "terra", appearance: "light",
			want: Palette{
				Working:  StateColors{Accent: "#4f9d8a", ActiveBg: "#bdcec7", InactiveBg: "#ccd5cf"},
				NeedsYou: StateColors{Accent: "#d97b4f", ActiveBg: "#dbc7ba", InactiveBg: "#dcd1c9"},
				Done:     StateColors{Accent: "#9d6b9b", ActiveBg: "#cec3cb", InactiveBg: "#d5d0d1"},
			},
		},
		{
			theme: "terra", appearance: "dark",
			want: Palette{
				Working:  StateColors{Accent: "#6bb8a4", ActiveBg: "#374846", InactiveBg: "#323d3d"},
				NeedsYou: StateColors{Accent: "#e89669", ActiveBg: "#50413b", InactiveBg: "#413936"},
				Done:     StateColors{Accent: "#b88cb6", ActiveBg: "#463f4a", InactiveBg: "#3b383f"},
			},
		},
		{
			theme: "glacier", appearance: "light",
			want: Palette{
				Working:  StateColors{Accent: "#3aa9b8", ActiveBg: "#b8d1d1", InactiveBg: "#cad6d4"},
				NeedsYou: StateColors{Accent: "#d4a83a", ActiveBg: "#dad1b5", InactiveBg: "#dbd6c7"},
				Done:     StateColors{Accent: "#6f72d4", ActiveBg: "#c4c5d7", InactiveBg: "#d0d0d8"},
			},
		},
		{
			theme: "glacier", appearance: "dark",
			want: Palette{
				Working:  StateColors{Accent: "#52c4d4", ActiveBg: "#324a50", InactiveBg: "#2f3e43"},
				NeedsYou: StateColors{Accent: "#e6c45a", ActiveBg: "#504a38", InactiveBg: "#413e34"},
				Done:     StateColors{Accent: "#8a8de6", ActiveBg: "#3d3f54", InactiveBg: "#363845"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.theme+"/"+tt.appearance, func(t *testing.T) {
			th, ok := ThemeByName(tt.theme)
			if !ok {
				t.Fatalf("ThemeByName(%q) not found", tt.theme)
			}
			if th.Name != tt.theme {
				t.Errorf("Name = %q, want %q", th.Name, tt.theme)
			}
			if got := th.Variant(tt.appearance); got != tt.want {
				t.Errorf("Variant(%q) = %+v, want %+v", tt.appearance, got, tt.want)
			}
		})
	}
}

func TestThemeByName(t *testing.T) {
	if _, ok := ThemeByName("SIGNAL"); !ok {
		t.Error("ThemeByName is not case-insensitive for known theme")
	}
	if _, ok := ThemeByName("nope"); ok {
		t.Error("ThemeByName returned ok for unknown theme")
	}
}

func TestVariantFallback(t *testing.T) {
	th, _ := ThemeByName("signal")
	if got := th.Variant("bogus"); got != th.Light {
		t.Errorf("Variant(unknown) = %+v, want light %+v", got, th.Light)
	}
	if got := th.Variant("DARK"); got != th.Dark {
		t.Errorf("Variant(DARK) = %+v, want dark %+v", got, th.Dark)
	}
}

func TestValidThemeAndAppearance(t *testing.T) {
	for _, name := range []string{"signal", "Terra", "GLACIER"} {
		if !ValidTheme(name) {
			t.Errorf("ValidTheme(%q) = false, want true", name)
		}
	}
	if ValidTheme("none") {
		t.Error("ValidTheme(none) = true, want false")
	}

	for _, a := range []string{"light", "Dark"} {
		if !ValidAppearance(a) {
			t.Errorf("ValidAppearance(%q) = false, want true", a)
		}
	}
	if ValidAppearance("sepia") {
		t.Error("ValidAppearance(sepia) = true, want false")
	}
}

func TestResolvePalette(t *testing.T) {
	noEnv := func(string) string { return "" }
	sigLight, _ := ThemeByName("signal")
	glacierDark, _ := ThemeByName("glacier")

	tests := []struct {
		name       string
		theme      string
		appearance string
		env        map[string]string
		want       Palette
	}{
		{
			name: "known theme and variant", theme: "glacier", appearance: "dark",
			want: glacierDark.Dark,
		},
		{
			name: "unknown theme falls back to signal", theme: "bogus", appearance: "light",
			want: sigLight.Light,
		},
		{
			name: "unknown appearance falls back to light", theme: "signal", appearance: "sepia",
			want: sigLight.Light,
		},
		{
			name: "both unknown fall back to signal/light", theme: "x", appearance: "y",
			want: sigLight.Light,
		},
		{
			name:  "FLICK_COLOR overrides bg only, accent kept",
			theme: "signal", appearance: "light",
			env: map[string]string{
				"FLICK_COLOR_WORKING":   "#111111",
				"FLICK_COLOR_NEEDS_YOU": "#222",
				"FLICK_COLOR_DONE":      "purple",
			},
			want: Palette{
				Working:  StateColors{Accent: sigLight.Light.Working.Accent, ActiveBg: "#111111", InactiveBg: "#111111"},
				NeedsYou: StateColors{Accent: sigLight.Light.NeedsYou.Accent, ActiveBg: "#222", InactiveBg: "#222"},
				Done:     StateColors{Accent: sigLight.Light.Done.Accent, ActiveBg: "purple", InactiveBg: "purple"},
			},
		},
		{
			name:  "invalid FLICK_COLOR ignored",
			theme: "signal", appearance: "light",
			env:  map[string]string{"FLICK_COLOR_WORKING": "not a color"},
			want: sigLight.Light,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			getenv := noEnv
			if tt.env != nil {
				getenv = func(key string) string { return tt.env[key] }
			}
			if got := ResolvePalette(getenv, tt.theme, tt.appearance); got != tt.want {
				t.Errorf("ResolvePalette(%q, %q) = %+v, want %+v", tt.theme, tt.appearance, got, tt.want)
			}
		})
	}
}
