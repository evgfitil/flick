package install

import (
	"strings"
	"testing"
)

// getenvFor returns a getenv backed by a fixed map, for environment injection.
func getenvFor(env map[string]string) func(string) string {
	return func(k string) string { return env[k] }
}

func TestRemoteControlLive(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want bool
	}{
		{"listen socket present", map[string]string{"KITTY_LISTEN_ON": "unix:/tmp/kitty-1"}, true},
		{"listen socket empty", map[string]string{"KITTY_LISTEN_ON": ""}, false},
		{"listen socket unset", map[string]string{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := remoteControlLive(getenvFor(tt.env)); got != tt.want {
				t.Errorf("remoteControlLive = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestKittyStatusLineReflectsListenOn(t *testing.T) {
	live := kittyStatusLine(getenvFor(map[string]string{"KITTY_LISTEN_ON": "unix:/tmp/kitty-1"}))
	if !strings.Contains(live, "looks enabled") {
		t.Errorf("status with KITTY_LISTEN_ON set = %q, want enabled message", live)
	}
	absent := kittyStatusLine(getenvFor(nil))
	if !strings.Contains(absent, "does not look enabled") {
		t.Errorf("status without KITTY_LISTEN_ON = %q, want disabled message", absent)
	}
}

func TestKittyConfSnippetIsStable(t *testing.T) {
	// The snippet must carry the two settings flick depends on.
	for _, want := range []string{"allow_remote_control socket-only", "listen_on unix:/tmp/kitty-{kitty_pid}"} {
		if !strings.Contains(kittyConfSnippet, want) {
			t.Errorf("snippet missing %q:\n%s", want, kittyConfSnippet)
		}
	}
}

func TestPrintKittyGuidanceIncludesSnippetAndStatus(t *testing.T) {
	var b strings.Builder
	printKittyGuidance(&b, getenvFor(map[string]string{"KITTY_LISTEN_ON": "unix:/tmp/kitty-1"}))
	out := b.String()
	if !strings.Contains(out, kittyConfSnippet) {
		t.Errorf("guidance missing snippet:\n%s", out)
	}
	if !strings.Contains(out, "looks enabled") {
		t.Errorf("guidance missing live status:\n%s", out)
	}
	if !strings.Contains(out, "kitty.conf") {
		t.Errorf("guidance missing kitty.conf reference:\n%s", out)
	}
}

func TestInstallPrintsKittyGuidance(t *testing.T) {
	home := t.TempDir()
	o, out, _ := testOptions(t, home)
	o.Getenv = func(k string) string {
		switch k {
		case "HOME":
			return home
		case "KITTY_LISTEN_ON":
			return "unix:/tmp/kitty-1"
		}
		return ""
	}

	if err := Install(o); err != nil {
		t.Fatalf("Install: %v", err)
	}
	if !strings.Contains(out.String(), kittyConfSnippet) {
		t.Errorf("Install did not print Kitty guidance:\n%s", out.String())
	}
}
