package version

import (
	"runtime/debug"
	"testing"
)

func TestResolve(t *testing.T) {
	main := debug.Module{Path: modulePath, Version: "v1.2.0"}
	host := debug.Module{Path: "example.org/gateway", Version: "v9.0.0"}
	for _, tc := range []struct {
		name, injected string
		info           *debug.BuildInfo
		want           string
	}{
		{"release overrides module", "v2.0.0", &debug.BuildInfo{Main: main}, "v2.0.0"},
		{"installed CLI", "", &debug.BuildInfo{Main: main}, main.Version},
		{"SDK dependency", "", &debug.BuildInfo{Main: host, Deps: []*debug.Module{&main}}, main.Version},
		{"versioned replacement", "", &debug.BuildInfo{Main: host, Deps: []*debug.Module{{Path: modulePath, Version: "v1.0.0", Replace: &debug.Module{Version: "v1.3.0"}}}}, "v1.3.0"},
		{"local replacement", "", &debug.BuildInfo{Main: host, Deps: []*debug.Module{{Path: modulePath, Version: "v1.0.0", Replace: &debug.Module{Path: "../iuv"}}}}, "dev"},
		{"development build", "", &debug.BuildInfo{Main: debug.Module{Path: modulePath, Version: "(devel)"}}, "dev"},
		{"no iuv module", "", &debug.BuildInfo{Main: host}, "dev"},
		{"no build info", "", nil, "dev"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := resolve(tc.injected, tc.info); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
