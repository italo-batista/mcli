package registry

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/plugin"
)

// LoadActive loads every active installed plugin, re-verifying each file against the
// checksum recorded at install time. Broken plugins are skipped and reported as
// actionable errors; they never crash the caller.
func (s *Store) LoadActive(runner core.Runner) ([]*plugin.Plugin, []error) {
	st, err := s.ReadState()
	if err != nil {
		return nil, []error{err}
	}
	var out []*plugin.Plugin
	var errs []error
	for _, e := range st.Plugins {
		if !e.Active {
			continue
		}
		p, err := s.loadOne(e, runner)
		if err != nil {
			errs = append(errs, core.NewUserError(core.ExitCodeVerification, fmt.Sprintf("plugin %s is damaged and was disabled", e.Name), err.Error(),
				fmt.Sprintf("run `mcli add plugin %s` to reinstall it", e.Name), err))
			continue
		}
		out = append(out, p)
	}
	return out, errs
}

func (s *Store) loadOne(e Installed, runner core.Runner) (*plugin.Plugin, error) {
	if e.File == "" || filepath.Base(e.File) != e.File {
		return nil, fmt.Errorf("invalid file reference %q", e.File)
	}
	b, err := os.ReadFile(filepath.Join(s.Dirs.Plugins(), e.File))
	if err != nil {
		return nil, err
	}
	if SHA256Hex(b) != e.SHA256 {
		return nil, fmt.Errorf("package file does not match its recorded checksum")
	}
	return plugin.Load(b, runner)
}
