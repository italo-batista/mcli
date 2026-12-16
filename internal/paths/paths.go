// Package paths resolves mcli's local directories (XDG or MCLI_HOME) and provides
// atomic file writes and advisory cross-process locks.
package paths

import (
	"fmt"
	"os"
	"path/filepath"
)

const appName = "mcli"

// Dirs are the local directories used by mcli.
type Dirs struct {
	Config string // config.yaml
	Data   string // plugins, installed.json, profile.json, history.jsonl
	State  string // mcli.log, metrics.json
	Cache  string // index.json
}

// Resolve returns the directories. MCLI_HOME (if set) puts all four under it;
// otherwise the XDG base directory variables are used with their defaults.
func Resolve() (Dirs, error) {
	if h := os.Getenv("MCLI_HOME"); h != "" {
		return Under(h), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return Dirs{}, fmt.Errorf("cannot determine home directory: %w", err)
	}
	pick := func(env string, def ...string) string {
		if v := os.Getenv(env); v != "" && filepath.IsAbs(v) {
			return filepath.Join(v, appName)
		}
		return filepath.Join(append(append([]string{home}, def...), appName)...)
	}
	return Dirs{
		Config: pick("XDG_CONFIG_HOME", ".config"),
		Data:   pick("XDG_DATA_HOME", ".local", "share"),
		State:  pick("XDG_STATE_HOME", ".local", "state"),
		Cache:  pick("XDG_CACHE_HOME", ".cache"),
	}, nil
}

// Under returns the directory layout rooted at a single base directory.
func Under(base string) Dirs {
	return Dirs{
		Config: filepath.Join(base, "config"),
		Data:   filepath.Join(base, "data"),
		State:  filepath.Join(base, "state"),
		Cache:  filepath.Join(base, "cache"),
	}
}

// Ensure creates all directories with user-only permissions (0700).
func (d Dirs) Ensure() error {
	for _, p := range []string{d.Config, d.Data, d.State, d.Cache, d.Plugins()} {
		if err := os.MkdirAll(p, 0o700); err != nil {
			return fmt.Errorf("create %s: %w", p, err)
		}
		if err := os.Chmod(p, 0o700); err != nil { //nolint:gosec // G302: p is a directory; 0700 is owner-only
			return fmt.Errorf("chmod %s: %w", p, err)
		}
	}
	return nil
}

// Plugins is the directory holding verified plugin packages.
func (d Dirs) Plugins() string { return filepath.Join(d.Data, "plugins") }

// ConfigFile is the path of config.yaml.
func (d Dirs) ConfigFile() string { return filepath.Join(d.Config, "config.yaml") }

// InstalledFile is the path of installed.json.
func (d Dirs) InstalledFile() string { return filepath.Join(d.Data, "installed.json") }

// ProfileFile is the path of profile.json.
func (d Dirs) ProfileFile() string { return filepath.Join(d.Data, "profile.json") }

// HistoryFile is the path of history.jsonl.
func (d Dirs) HistoryFile() string { return filepath.Join(d.Data, "history.jsonl") }

// LogFile is the path of mcli.log.
func (d Dirs) LogFile() string { return filepath.Join(d.State, "mcli.log") }

// MetricsFile is the path of metrics.json.
func (d Dirs) MetricsFile() string { return filepath.Join(d.State, "metrics.json") }

// IndexCacheFile is the path of the cached registry index.
func (d Dirs) IndexCacheFile() string { return filepath.Join(d.Cache, "index.json") }
