package registry

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/paths"
	"github.com/italo-batista/mcli/internal/plugin"
	"github.com/italo-batista/mcli/internal/telemetry"
)

// InstalledSchemaVersion is the installed.json schema version.
const InstalledSchemaVersion = 1

// Installed describes an installed plugin (data-model.md InstalledPlugin).
type Installed struct {
	Name             string    `json:"name"`
	Version          string    `json:"version"`
	SHA256           string    `json:"sha256"`
	PluginAPIVersion int       `json:"plugin_api_version"`
	InstalledAt      time.Time `json:"installed_at"`
	Source           string    `json:"source"` // registry | file
	Active           bool      `json:"active"`
	File             string    `json:"file"` // file name under the plugins directory
}

// State is the installed.json document.
type State struct {
	SchemaVersion int         `json:"schema_version"`
	Plugins       []Installed `json:"plugins"`
}

// Find returns the installed entry for name.
func (s State) Find(name string) (Installed, bool) {
	for _, p := range s.Plugins {
		if p.Name == name {
			return p, true
		}
	}
	return Installed{}, false
}

// Store manages installed plugins under the data directory.
type Store struct {
	Dirs    paths.Dirs
	Metrics *telemetry.Registry
	Now     func() time.Time
}

// NewStore returns a Store.
func NewStore(d paths.Dirs) *Store {
	return &Store{Dirs: d, Metrics: telemetry.Default, Now: time.Now}
}

// ReadState reads installed.json (empty state when missing).
func (s *Store) ReadState() (State, error) {
	st := State{SchemaVersion: InstalledSchemaVersion}
	b, err := os.ReadFile(s.Dirs.InstalledFile())
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	if err := json.Unmarshal(b, &st); err != nil {
		return st, core.NewUserError(core.ExitCodeGeneric, "installed plugin list is corrupted: "+s.Dirs.InstalledFile(), err.Error(),
			"delete the file and run `mcli init` to reinstall plugins", err)
	}
	return st, nil
}

func (s *Store) writeState(st State) error {
	st.SchemaVersion = InstalledSchemaVersion
	sort.Slice(st.Plugins, func(i, j int) bool { return st.Plugins[i].Name < st.Plugins[j].Name })
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return paths.WriteFileAtomic(s.Dirs.InstalledFile(), b)
}

// Expect constrains a package to match its index entry.
type Expect struct {
	Name             string
	Version          string
	PluginAPIVersion int
}

// Install verifies pkg (checksum, schema, compatibility, index consistency) and installs
// it atomically. On any failure the previous installed state is untouched.
func (s *Store) Install(pkg []byte, sha string, expect *Expect, source string) (*plugin.Package, error) {
	start := time.Now()
	p, err := s.install(pkg, sha, expect, source)
	status := "ok"
	if err != nil {
		var ie *plugin.IncompatibleError
		switch {
		case errors.As(err, &ie):
			status = "incompatible"
		case core.ExitCodeOf(err) == core.ExitCodeVerification:
			status = "verification_failed"
		default:
			status = "io_error"
		}
	}
	if s.Metrics != nil {
		s.Metrics.Record("registry", "install", source, status, time.Since(start))
	}
	return p, err
}

func (s *Store) install(pkg []byte, sha string, expect *Expect, source string) (*plugin.Package, error) {
	sha = strings.ToLower(strings.TrimSpace(sha))
	if err := VerifyChecksum(pkg, sha); err != nil {
		return nil, err
	}
	p, err := plugin.Decode(pkg)
	if err != nil {
		var ie *plugin.IncompatibleError
		if errors.As(err, &ie) {
			return nil, core.NewUserError(core.ExitCodeVerification, "plugin package is not compatible with this mcli", err.Error(),
				"upgrade mcli (`brew upgrade mcli`)", err)
		}
		return nil, core.NewUserError(core.ExitCodeVerification, "plugin package failed validation", err.Error(),
			"nothing was installed; report the package to its publisher", err)
	}
	if expect != nil && (p.Name != expect.Name || vp(p.Version) != vp(expect.Version) || p.PluginAPIVersion != expect.PluginAPIVersion) {
		return nil, core.NewUserError(core.ExitCodeVerification, "plugin package does not match the registry index",
			fmt.Sprintf("index says %s %s (api %d), package is %s %s (api %d)", expect.Name, expect.Version, expect.PluginAPIVersion, p.Name, p.Version, p.PluginAPIVersion),
			"nothing was installed; report the registry entry", nil)
	}
	if err := s.Dirs.Ensure(); err != nil {
		return nil, err
	}
	lock, err := paths.Lock(s.Dirs.Data)
	if err != nil {
		return nil, err
	}
	defer func() { _ = lock.Unlock() }()
	st, err := s.ReadState()
	if err != nil {
		return nil, err
	}
	file := fmt.Sprintf("%s@%s-%s.json", p.Name, p.Version, sha[:12])
	// 1. write the new package under a unique name (old one stays in use).
	if err := paths.WriteFileAtomic(filepath.Join(s.Dirs.Plugins(), file), pkg); err != nil {
		return nil, err
	}
	old, hadOld := st.Find(p.Name)
	entry := Installed{Name: p.Name, Version: p.Version, SHA256: sha, PluginAPIVersion: p.PluginAPIVersion,
		InstalledAt: s.Now().UTC(), Source: source, Active: true, File: file}
	next := State{}
	for _, e := range st.Plugins {
		if e.Name != p.Name {
			next.Plugins = append(next.Plugins, e)
		}
	}
	next.Plugins = append(next.Plugins, entry)
	// 2. switch installed.json atomically; a crash before this keeps the old state.
	if err := s.writeState(next); err != nil {
		_ = os.Remove(filepath.Join(s.Dirs.Plugins(), file))
		return nil, err
	}
	// 3. garbage-collect the previous package file.
	if hadOld && old.File != file {
		_ = os.Remove(filepath.Join(s.Dirs.Plugins(), old.File))
	}
	return p, nil
}

// Remove uninstalls name. Local learning data is kept.
func (s *Store) Remove(name string) error {
	lock, err := paths.Lock(s.Dirs.Data)
	if err != nil {
		return err
	}
	defer func() { _ = lock.Unlock() }()
	st, err := s.ReadState()
	if err != nil {
		return err
	}
	old, ok := st.Find(name)
	if !ok {
		return core.NewUserError(core.ExitCodeNotFound, fmt.Sprintf("plugin %q is not installed", name), "", "run `mcli list plugins`", nil)
	}
	next := State{}
	for _, e := range st.Plugins {
		if e.Name != name {
			next.Plugins = append(next.Plugins, e)
		}
	}
	if err := s.writeState(next); err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(s.Dirs.Plugins(), old.File))
	if s.Metrics != nil {
		s.Metrics.Inc(telemetry.Labels{Component: "registry", Operation: "remove", Status: "ok"})
	}
	return nil
}
