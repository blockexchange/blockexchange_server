package notify

import (
	"fmt"
	"runtime/debug"
)

// Version returns the vcs revision (and commit time) embedded by the go toolchain at build time
func Version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}

	var revision, time string
	modified := false
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			revision = s.Value
		case "vcs.time":
			time = s.Value
		case "vcs.modified":
			modified = s.Value == "true"
		}
	}

	if revision == "" {
		return fmt.Sprintf("unknown (%s)", info.GoVersion)
	}
	if len(revision) > 12 {
		revision = revision[:12]
	}
	if modified {
		revision += "-dirty"
	}
	return fmt.Sprintf("%s (%s, %s)", revision, time, info.GoVersion)
}
