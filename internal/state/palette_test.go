package state

import (
	"reflect"
	"testing"
)

func TestDefaultPalette(t *testing.T) {
	p := DefaultPalette()
	want := Palette{
		Working:  StateColors{Accent: defaultAccent, ActiveBg: defaultWorking, InactiveBg: defaultWorking},
		NeedsYou: StateColors{Accent: defaultAccent, ActiveBg: defaultNeedsYou, InactiveBg: defaultNeedsYou},
		Done:     StateColors{Accent: defaultAccent, ActiveBg: defaultDone, InactiveBg: defaultDone},
	}
	if p != want {
		t.Errorf("DefaultPalette() = %+v, want %+v", p, want)
	}
}

func TestLoadPalette(t *testing.T) {
	def := DefaultPalette()

	tests := []struct {
		name string
		env  map[string]string
		want Palette
	}{
		{
			name: "no overrides -> defaults",
			env:  map[string]string{},
			want: def,
		},
		{
			name: "all valid bg overrides keep accent",
			env: map[string]string{
				"FLICK_COLOR_WORKING":   "#111111",
				"FLICK_COLOR_NEEDS_YOU": "#222",
				"FLICK_COLOR_DONE":      "#33445566",
			},
			want: Palette{
				Working:  StateColors{Accent: defaultAccent, ActiveBg: "#111111", InactiveBg: "#111111"},
				NeedsYou: StateColors{Accent: defaultAccent, ActiveBg: "#222", InactiveBg: "#222"},
				Done:     StateColors{Accent: defaultAccent, ActiveBg: "#33445566", InactiveBg: "#33445566"},
			},
		},
		{
			name: "valid color name override",
			env:  map[string]string{"FLICK_COLOR_WORKING": "purple"},
			want: Palette{
				Working:  StateColors{Accent: defaultAccent, ActiveBg: "purple", InactiveBg: "purple"},
				NeedsYou: def.NeedsYou,
				Done:     def.Done,
			},
		},
		{
			name: "invalid overrides fall back to defaults",
			env: map[string]string{
				"FLICK_COLOR_WORKING":   "#xyz",
				"FLICK_COLOR_NEEDS_YOU": "not a color",
				"FLICK_COLOR_DONE":      "12345",
			},
			want: def,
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
		want      map[string]string
	}{
		{
			name: "Working paints four keys", state: Working, wantPaint: true,
			want: map[string]string{
				"active_fg": defaultAccent, "inactive_fg": defaultAccent,
				"active_bg": defaultWorking, "inactive_bg": defaultWorking,
			},
		},
		{
			name: "NeedsYou paints four keys", state: NeedsYou, wantPaint: true,
			want: map[string]string{
				"active_fg": defaultAccent, "inactive_fg": defaultAccent,
				"active_bg": defaultNeedsYou, "inactive_bg": defaultNeedsYou,
			},
		},
		{
			name: "Done paints four keys", state: Done, wantPaint: true,
			want: map[string]string{
				"active_fg": defaultAccent, "inactive_fg": defaultAccent,
				"active_bg": defaultDone, "inactive_bg": defaultDone,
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
