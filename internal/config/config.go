// Package config reads and writes mcli's persistent configuration (config.yaml).
//
// The file is a nested YAML map. Known keys are addressed with dotted names
// (e.g. "cache.ttl") and validated on Set and on Load; unknown keys found in the
// file are preserved on Save but cannot be set through the CLI.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/paths"
)

// DefaultRegistryURL is the official plugin registry index.
const DefaultRegistryURL = "https://github.com/italo-batista/mcli/releases/download/registry/index.json"

// SchemaVersion of config.yaml.
const SchemaVersion = 1

// Key describes a configuration key.
type Key struct {
	Name        string
	Default     string
	Description string
	// validate returns the normalized value or an error explaining the rule.
	validate func(c *Config, v string) (string, error)
}

var keys = []Key{
	{Name: "recommender.model", Default: "default", Description: "recommendation model", validate: validateModel},
	{Name: "registry.url", Default: DefaultRegistryURL, Description: "plugin registry index URL", validate: validateURL},
	{Name: "cache.ttl", Default: "5s", Description: "entity cache lifetime", validate: durationBetween(time.Second, 10*time.Minute)},
	{Name: "probe.timeout", Default: "1500ms", Description: "entity discovery timeout", validate: durationBetween(100*time.Millisecond, 30*time.Second)},
	{Name: "suggestions.max", Default: "5", Description: "number of post-command suggestions", validate: intBetween(1, 5)},
	{Name: "history.enabled", Default: "true", Description: "learn from executed commands", validate: validateBool},
}

// Keys returns the known keys sorted by name.
func Keys() []Key {
	out := append([]Key(nil), keys...)
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func lookup(name string) (Key, bool) {
	for _, k := range keys {
		if k.Name == name {
			return k, true
		}
	}
	return Key{}, false
}

// Config is the in-memory configuration.
type Config struct {
	tree map[string]any
	// ModelValidator validates recommender.model against the registered strategies.
	// It is injected by the caller so this package does not depend on the recommender.
	ModelValidator func(name string) error
}

// KV is a key with its effective value.
type KV struct {
	Key       string
	Value     string
	IsDefault bool
}

// Load reads path. A missing file yields defaults. A malformed file or an invalid
// stored value returns an actionable error naming the file.
func Load(path string) (*Config, error) {
	c := &Config{tree: map[string]any{"schema_version": SchemaVersion}}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return nil, core.NewUserError(core.ExitCodeGeneric, "cannot read configuration", err.Error(),
			"check permissions of "+path, err)
	}
	tree := map[string]any{}
	if err := yaml.Unmarshal(b, &tree); err != nil {
		return nil, core.NewUserError(core.ExitCodeGeneric, "configuration file is malformed: "+path, err.Error(),
			"fix the YAML or delete the file to restore defaults", err)
	}
	if tree == nil {
		tree = map[string]any{}
	}
	c.tree = tree
	for _, k := range keys {
		raw, ok := c.raw(k.Name)
		if !ok {
			continue
		}
		if _, err := k.validate(&Config{}, raw); err != nil && k.Name != "recommender.model" {
			return nil, core.NewUserError(core.ExitCodeGeneric, "invalid value in "+path, fmt.Sprintf("%s: %v", k.Name, err),
				fmt.Sprintf("run `mcli config set %s <value>` or edit the file", k.Name), err)
		}
	}
	return c, nil
}

// Save writes the configuration atomically with 0600 permissions.
func (c *Config) Save(path string) error {
	c.tree["schema_version"] = SchemaVersion
	b, err := yaml.Marshal(c.tree)
	if err != nil {
		return err
	}
	if err := paths.WriteFileAtomic(path, b); err != nil {
		return core.NewUserError(core.ExitCodeGeneric, "cannot save configuration", err.Error(), "check permissions of "+filepath.Dir(path), err)
	}
	return nil
}

// Get returns the effective value of a known key.
func (c *Config) Get(name string) (string, error) {
	k, ok := lookup(name)
	if !ok {
		return "", unknownKey(name)
	}
	if v, ok := c.raw(name); ok {
		return v, nil
	}
	return k.Default, nil
}

// Set validates and stores a value. On error the previous value is kept.
func (c *Config) Set(name, value string) error {
	k, ok := lookup(name)
	if !ok {
		return unknownKey(name)
	}
	norm, err := k.validate(c, strings.TrimSpace(value))
	if err != nil {
		return core.NewUserError(core.ExitCodeUsage, fmt.Sprintf("invalid value %q for %s", value, name), err.Error(),
			"previous value kept; see `mcli config list`", err)
	}
	parts := strings.Split(name, ".")
	node := c.tree
	for _, p := range parts[:len(parts)-1] {
		child, ok := node[p].(map[string]any)
		if !ok {
			child = map[string]any{}
			node[p] = child
		}
		node = child
	}
	node[parts[len(parts)-1]] = norm
	return nil
}

// All returns every known key with its effective value, sorted by key.
func (c *Config) All() []KV {
	out := make([]KV, 0, len(keys))
	for _, k := range Keys() {
		v, ok := c.raw(k.Name)
		if !ok {
			v = k.Default
		}
		out = append(out, KV{Key: k.Name, Value: v, IsDefault: !ok})
	}
	return out
}

func (c *Config) raw(name string) (string, bool) {
	var node any = c.tree
	for _, p := range strings.Split(name, ".") {
		m, ok := node.(map[string]any)
		if !ok {
			return "", false
		}
		node, ok = m[p]
		if !ok {
			return "", false
		}
	}
	switch v := node.(type) {
	case string:
		return v, true
	case bool:
		return strconv.FormatBool(v), true
	case int:
		return strconv.Itoa(v), true
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64), true
	case nil, map[string]any:
		return "", false
	default:
		return fmt.Sprint(v), true
	}
}

func (c *Config) value(name string) string {
	v, _ := c.Get(name)
	return v
}

// Model returns recommender.model.
func (c *Config) Model() string { return c.value("recommender.model") }

// RegistryURL returns registry.url.
func (c *Config) RegistryURL() string { return c.value("registry.url") }

// CacheTTL returns cache.ttl.
func (c *Config) CacheTTL() time.Duration { d, _ := time.ParseDuration(c.value("cache.ttl")); return d }

// ProbeTimeout returns probe.timeout.
func (c *Config) ProbeTimeout() time.Duration {
	d, _ := time.ParseDuration(c.value("probe.timeout"))
	return d
}

// SuggestionsMax returns suggestions.max.
func (c *Config) SuggestionsMax() int { n, _ := strconv.Atoi(c.value("suggestions.max")); return n }

// HistoryEnabled returns history.enabled.
func (c *Config) HistoryEnabled() bool {
	b, _ := strconv.ParseBool(c.value("history.enabled"))
	return b
}

func unknownKey(name string) error {
	names := make([]string, 0, len(keys))
	for _, k := range Keys() {
		names = append(names, k.Name)
	}
	return core.NewUserError(core.ExitCodeNotFound, "unknown configuration key "+strconv.Quote(name), "",
		"available keys: "+strings.Join(names, ", "), nil)
}

func validateModel(c *Config, v string) (string, error) {
	if v == "" {
		return "", errors.New("model name must not be empty")
	}
	if c != nil && c.ModelValidator != nil {
		if err := c.ModelValidator(v); err != nil {
			return "", err
		}
	}
	return v, nil
}

func validateURL(_ *Config, v string) (string, error) {
	u, err := url.Parse(v)
	if err != nil || u.Scheme == "" {
		return "", errors.New("must be an absolute URL (https://…, http://localhost…, or file:///…)")
	}
	switch u.Scheme {
	case "https":
		if u.Host == "" {
			return "", errors.New("https URL needs a host")
		}
	case "http":
		h := u.Hostname()
		if h != "localhost" && h != "127.0.0.1" && h != "::1" {
			return "", errors.New("plain http is only allowed for localhost; use https")
		}
	case "file":
		if u.Host != "" || !filepath.IsAbs(u.Path) {
			return "", errors.New("file URLs must be absolute, e.g. file:///path/index.json")
		}
	default:
		return "", fmt.Errorf("unsupported scheme %q", u.Scheme)
	}
	return v, nil
}

func durationBetween(lo, hi time.Duration) func(*Config, string) (string, error) {
	return func(_ *Config, v string) (string, error) {
		d, err := time.ParseDuration(v)
		if err != nil {
			return "", errors.New("must be a duration like 5s or 1500ms")
		}
		if d < lo || d > hi {
			return "", fmt.Errorf("must be between %s and %s", lo, hi)
		}
		return v, nil
	}
}

func intBetween(lo, hi int) func(*Config, string) (string, error) {
	return func(_ *Config, v string) (string, error) {
		n, err := strconv.Atoi(v)
		if err != nil || n < lo || n > hi {
			return "", fmt.Errorf("must be an integer between %d and %d", lo, hi)
		}
		return strconv.Itoa(n), nil
	}
}

func validateBool(_ *Config, v string) (string, error) {
	b, err := strconv.ParseBool(v)
	if err != nil {
		return "", errors.New("must be true or false")
	}
	return strconv.FormatBool(b), nil
}
