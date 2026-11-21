package tui

import "time"

// preferences are the app's own settings, the same for every server.
type preferences struct {
	reconnect bool          // reconnect by itself when a connection drops
	keepalive time.Duration // overrides ServerAliveInterval when not 0; negative turns it off
}

var defaultPreferences = preferences{reconnect: true}
