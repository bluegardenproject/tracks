package profile

import "testing"

func TestPreviewPaths(t *testing.T) {
	for _, tt := range []struct {
		name, home, config, state string
		want                      Paths
	}{
		{"defaults", "/home/u", "", "", Paths{
			Config: "/home/u/.config/tracks-v4",
			State:  "/home/u/.local/state/tracks-v4",
			Socket: "/home/u/.local/state/tracks-v4/core.sock",
		}},
		{"explicit roots without HOME", "", "/config", "/state", Paths{
			Config: "/config/tracks-v4",
			State:  "/state/tracks-v4",
			Socket: "/state/tracks-v4/core.sock",
		}},
		{"ignore relative state", "/home/u", "/config", "relative", Paths{
			Config: "/config/tracks-v4",
			State:  "/home/u/.local/state/tracks-v4",
			Socket: "/home/u/.local/state/tracks-v4/core.sock",
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("HOME", tt.home)
			t.Setenv("XDG_CONFIG_HOME", tt.config)
			t.Setenv("XDG_STATE_HOME", tt.state)
			got, err := Resolve()
			if err != nil || got != tt.want {
				t.Fatalf("Resolve() = %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}
