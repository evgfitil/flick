// Package env implements the runtime guard that decides whether flick may paint
// the current Kitty tab.
package env

// CanPaint reports whether the current process runs in a Kitty tab that flick
// can address. It is true only when both KITTY_WINDOW_ID and KITTY_LISTEN_ON are
// set (the originating instance is addressable over the inherited socket) and
// neither TMUX nor ZELLIJ is set (multiplexers break --self tab addressing).
// getenv supplies environment lookups so callers and tests can inject values.
func CanPaint(getenv func(string) string) bool {
	if getenv("KITTY_WINDOW_ID") == "" || getenv("KITTY_LISTEN_ON") == "" {
		return false
	}
	if getenv("TMUX") != "" || getenv("ZELLIJ") != "" {
		return false
	}
	return true
}
