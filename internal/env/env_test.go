package env

import "testing"

// fakeGetenv builds a getenv function backed by a fixed map.
func fakeGetenv(vars map[string]string) func(string) string {
	return func(key string) string {
		return vars[key]
	}
}

func TestCanPaint(t *testing.T) {
	// kitty marks both Kitty variables present, the minimum for a paintable tab.
	kitty := map[string]string{
		"KITTY_WINDOW_ID": "7",
		"KITTY_LISTEN_ON": "unix:/tmp/kitty-83862",
	}

	tests := []struct {
		name string
		vars map[string]string
		want bool
	}{
		{
			name: "both kitty vars set, no multiplexer",
			vars: kitty,
			want: true,
		},
		{
			name: "missing KITTY_WINDOW_ID",
			vars: map[string]string{"KITTY_LISTEN_ON": "unix:/tmp/kitty-83862"},
			want: false,
		},
		{
			name: "missing KITTY_LISTEN_ON",
			vars: map[string]string{"KITTY_WINDOW_ID": "7"},
			want: false,
		},
		{
			name: "no variables set",
			vars: map[string]string{},
			want: false,
		},
		{
			name: "kitty vars set but under tmux",
			vars: map[string]string{
				"KITTY_WINDOW_ID": "7",
				"KITTY_LISTEN_ON": "unix:/tmp/kitty-83862",
				"TMUX":            "/tmp/tmux-1000/default,123,0",
			},
			want: false,
		},
		{
			name: "kitty vars set but under zellij",
			vars: map[string]string{
				"KITTY_WINDOW_ID": "7",
				"KITTY_LISTEN_ON": "unix:/tmp/kitty-83862",
				"ZELLIJ":          "0",
			},
			want: false,
		},
		{
			name: "kitty vars set but under both multiplexers",
			vars: map[string]string{
				"KITTY_WINDOW_ID": "7",
				"KITTY_LISTEN_ON": "unix:/tmp/kitty-83862",
				"TMUX":            "/tmp/tmux-1000/default,123,0",
				"ZELLIJ":          "0",
			},
			want: false,
		},
		{
			name: "empty-string values count as unset",
			vars: map[string]string{
				"KITTY_WINDOW_ID": "",
				"KITTY_LISTEN_ON": "",
			},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CanPaint(fakeGetenv(tt.vars)); got != tt.want {
				t.Errorf("CanPaint() = %v, want %v", got, tt.want)
			}
		})
	}
}
