package state

import (
	"reflect"
	"testing"
)

func TestDefaultPalette(t *testing.T) {
	sig, ok := ThemeByName(defaultThemeName)
	if !ok {
		t.Fatalf("default theme %q not registered", defaultThemeName)
	}
	want := sig.Variant(defaultAppearanceName)
	if p := DefaultPalette(); p != want {
		t.Errorf("DefaultPalette() = %+v, want %+v (Signal/light)", p, want)
	}
}

func TestPaletteColors(t *testing.T) {
	p := DefaultPalette()

	tests := []struct {
		name      string
		state     State
		wantPaint bool
		want      map[string]string
	}{
		{
			name: "Working paints four keys", state: Working, wantPaint: true,
			want: map[string]string{
				"active_fg": p.Working.Accent, "inactive_fg": p.Working.Accent,
				"active_bg": p.Working.ActiveBg, "inactive_bg": p.Working.InactiveBg,
			},
		},
		{
			name: "NeedsYou paints four keys", state: NeedsYou, wantPaint: true,
			want: map[string]string{
				"active_fg": p.NeedsYou.Accent, "inactive_fg": p.NeedsYou.Accent,
				"active_bg": p.NeedsYou.ActiveBg, "inactive_bg": p.NeedsYou.InactiveBg,
			},
		},
		{
			name: "Done paints four keys", state: Done, wantPaint: true,
			want: map[string]string{
				"active_fg": p.Done.Accent, "inactive_fg": p.Done.Accent,
				"active_bg": p.Done.ActiveBg, "inactive_bg": p.Done.InactiveBg,
			},
		},
		{
			name: "Clear resets four keys to NONE", state: Clear, wantPaint: true,
			want: map[string]string{
				"active_fg": resetColor, "inactive_fg": resetColor,
				"active_bg": resetColor, "inactive_bg": resetColor,
			},
		},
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
			if !reflect.DeepEqual(colors, tt.want) {
				t.Errorf("Colors(%v) = %v, want %v", tt.state, colors, tt.want)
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
