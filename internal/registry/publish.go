package registry

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/italo-batista/mcli/internal/plugin"
)

// BuildDist produces packages and index.json and returns the index.
func BuildDist(in, out, baseURL string, now time.Time) (*Index, error) {
	entries, err := os.ReadDir(in)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(out, 0o755); err != nil { //nolint:gosec // registry output is a public artifact
		return nil, err
	}
	ix := &Index{SchemaVersion: IndexSchemaVersion, GeneratedAt: now}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		b, p, err := assemble(filepath.Join(in, e.Name()))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name(), err)
		}
		if p.Name != e.Name() {
			return nil, fmt.Errorf("%s: package name %q must match its directory", e.Name(), p.Name)
		}
		file := fmt.Sprintf("%s-%s.json", p.Name, p.Version)
		if err := os.WriteFile(filepath.Join(out, file), b, 0o644); err != nil { //nolint:gosec // public artifact
			return nil, err
		}
		u := file
		if baseURL != "" {
			u = strings.TrimRight(baseURL, "/") + "/" + file
		}
		ix.Plugins = append(ix.Plugins, IndexPlugin{
			Name: p.Name, Description: p.Description,
			Versions: []IndexVersion{{Version: p.Version, PluginAPIVersion: p.PluginAPIVersion, URL: u,
				SHA256: SHA256Hex(b), Size: int64(len(b))}},
		})
	}
	if len(ix.Plugins) == 0 {
		return nil, errors.New("no plugins found")
	}
	sort.Slice(ix.Plugins, func(i, j int) bool { return ix.Plugins[i].Name < ix.Plugins[j].Name })
	ib, err := json.MarshalIndent(ix, "", "  ")
	if err != nil {
		return nil, err
	}
	if _, err := DecodeIndex(ib); err != nil {
		return nil, fmt.Errorf("generated index invalid: %w", err)
	}
	return ix, os.WriteFile(filepath.Join(out, "index.json"), append(ib, '\n'), 0o644) //nolint:gosec // public artifact
}

// assemble merges priors into the plugin source and validates the result.
func assemble(dir string) ([]byte, *plugin.Package, error) {
	src, err := os.ReadFile(filepath.Join(dir, "plugin.json"))
	if err != nil {
		return nil, nil, err
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(src, &doc); err != nil {
		return nil, nil, err
	}
	pr, err := os.ReadFile(filepath.Join(dir, "priors.json"))
	switch {
	case err == nil:
		doc["priors"] = pr
	case !errors.Is(err, os.ErrNotExist):
		return nil, nil, err
	}
	merged, err := json.Marshal(doc)
	if err != nil {
		return nil, nil, err
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, merged, "", "  "); err != nil {
		return nil, nil, err
	}
	buf.WriteByte('\n')
	p, err := plugin.Decode(buf.Bytes())
	if err != nil {
		return nil, nil, err
	}
	return buf.Bytes(), p, nil
}
