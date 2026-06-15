package cmd

import (
	"runtime/debug"
	"strings"
)

// version is overridden at link time via -ldflags (see Makefile).
var version = "dev"

func resolveVersion() string {
	if version != "dev" {
		return version
	}

	info, ok := debug.ReadBuildInfo()
	if !ok {
		return version
	}

	if v := info.Main.Version; v != "" && v != "(devel)" {
		return v
	}

	var revision string
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			revision = setting.Value
		case "vcs.modified":
			if setting.Value == "true" && revision != "" {
				revision += "-dirty"
			}
		}
	}
	if revision != "" {
		if len(revision) > 7 && !strings.Contains(revision, "-dirty") {
			revision = revision[:7]
		}
		return revision
	}

	return version
}
