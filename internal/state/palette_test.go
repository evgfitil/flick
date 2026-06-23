package state

import "testing"

func TestDefaultPalette(t *testing.T) {
	p := DefaultPalette()
	if p.Working != defaultWorking || p.NeedsYou != defaultNeedsYou || p.Done != defaultDone {
		t.Errorf("DefaultPalette() = %+v, want built-in defaults", p)
	}
}

func TestLoadPalette(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want Palette
	}{
		{
			name: "no overrides -> defaults",
			env:  map[string]string{},
			want: Palette{Working: defaultWorking, NeedsYou: defaultNeedsYou, Done: defaultDone},
		},
		{
			name: "all valid hex overrides",
			env: map[string]string{
				"FLICK_COLOR_WORKING":   "#111111",
				"FLICK_COLOR_NEEDS_YOU": "#222",
				"FLICK_COLOR_DONE":      "#33445566",
			},
			want: Palette{Working: "#111111", NeedsYou: "#222", Done: "#33445566"},
		},
		{
			name: "valid color name override",
			env:  map[string]string{"FLICK_COLOR_WORKING": "purple"},
			want: Palette{Working: "purple", NeedsYou: defaultNeedsYou, Done: defaultDone},
		},
		{
			name: "invalid overrides fall back to defaults",
			env: map[string]string{
				"FLICK_COLOR_WORKING":   "#xyz",
				"FLICK_COLOR_NEEDS_YOU": "not a color",
				"FLICK_COLOR_DONE":      "12345",
			},
			want: Palette{Working: defaultWorking, NeedsYou: defaultNeedsYou, Done: defaultDone},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			getenv := func(key string) string { return tt.env[key] }
			if got := LoadPalette(getenv); got != tt.want {
				t.Errorf("LoadPalette() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestPaletteColors(t *testing.T) {
	p := DefaultPalette()

	tests := []struct {
		name      string
		state     State
		wantPaint bool
		wantBg    string
	}{
		{name: "Working paints blue", state: Working, wantPaint: true, wantBg: defaultWorking},
		{name: "NeedsYou paints amber", state: NeedsYou, wantPaint: true, wantBg: defaultNeedsYou},
		{name: "Done paints green", state: Done, wantPaint: true, wantBg: defaultDone},
		{name: "Clear resets to NONE", state: Clear, wantPaint: true, wantBg: resetColor},
		{name: "Ignore does not paint", state: Ignore, wantPaint: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			colors, paint := p.Colors(tt.state)
			if paint != tt.wantPaint {
				t.Fatalf("Colors(%v) paint = %v, want %v", tt.state, paint, tt.wantPaint)
			}
			if !tt.wantPaint {
				if colors != nil {
					t.Errorf("Colors(%v) = %v, want nil map", tt.state, colors)
				}
				return
			}
			if colors["inactive_bg"] != tt.wantBg || colors["active_bg"] != tt.wantBg {
				t.Errorf("Colors(%v) = %v, want both keys = %q", tt.state, colors, tt.wantBg)
			}
		})
	}
}

func TestIsValidColor(t *testing.T) {
	tests := []struct {
		in   string
		want bool
	}{
		{"#222", true},
		{"#abcdef", true},
		{"#ABCDEF12", true},
		{"red", true},
		{"DarkSlateGray", true},
		{"gray50", true},
		{"dodgerblue2", true},
		{"", false},
		{"5gray", false},
		{"#", false},
		{"#xy", false},
		{"#12", false},
		{"#1234567", false},
		{"#xyz", false},
		{"12345", false},
		{"not a color", false},
		{"red!", false},
	}

	for _, tt := range tests {
		if got := isValidColor(tt.in); got != tt.want {
			t.Errorf("isValidColor(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}
