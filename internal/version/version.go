// Package version identifies iuv itself, whether built as a CLI or linked into another module.
package version

import "runtime/debug"

const modulePath = "github.com/zhaoblake/iuv"

// release is set with -ldflags by the release build.
var release string

var current = func() string {
	info, _ := debug.ReadBuildInfo()
	return resolve(release, info)
}()

func String() string { return current }

func resolve(injected string, info *debug.BuildInfo) string {
	if injected != "" {
		return injected
	}
	if info != nil {
		if info.Main.Path == modulePath {
			return moduleVersion(&info.Main)
		}
		for _, dep := range info.Deps {
			if dep.Path == modulePath {
				return moduleVersion(dep)
			}
		}
	}
	return "dev"
}

func moduleVersion(m *debug.Module) string {
	if m.Replace != nil {
		m = m.Replace
	}
	if m.Version == "" || m.Version == "(devel)" {
		return "dev"
	}
	return m.Version
}
