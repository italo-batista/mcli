// Package registry fetches the remote plugin index and packages, verifies them
// (SHA-256 + plugin_api_version) and installs them atomically on the local machine.
package registry

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"golang.org/x/mod/semver"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/paths"
	"github.com/italo-batista/mcli/internal/plugin"
	"github.com/italo-batista/mcli/internal/telemetry"
)

// MaxDownload caps index and package sizes.
const MaxDownload = 5 << 20

// IndexSchemaVersion is the supported index.json schema version.
const IndexSchemaVersion = 1

// Index is the remote registry index (data-model.md RegistryIndex).
type Index struct {
	SchemaVersion int           `json:"schema_version"`
	GeneratedAt   time.Time     `json:"generated_at"`
	Plugins       []IndexPlugin `json:"plugins"`
}

// IndexPlugin lists the versions of one plugin.
type IndexPlugin struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Versions    []IndexVersion `json:"versions"`
}

// IndexVersion is one downloadable package version.
type IndexVersion struct {
	Version          string `json:"version"`
	PluginAPIVersion int    `json:"plugin_api_version"`
	URL              string `json:"url"`
	SHA256           string `json:"sha256"`
	Size             int64  `json:"size"`
}

type cachedIndex struct {
	FetchedAt time.Time `json:"fetched_at"`
	Source    string    `json:"source"`
	Index     Index     `json:"index"`
}

// Client talks to the registry. Network access only happens in FetchIndex and Download,
// which are invoked by explicit user commands (init/add/update/list).
type Client struct {
	IndexURL string
	HTTP     *http.Client
	Dirs     paths.Dirs
	Metrics  *telemetry.Registry
}

// NewClient returns a client with a 10 s HTTP timeout.
func NewClient(indexURL string, dirs paths.Dirs) *Client {
	return &Client{IndexURL: indexURL, HTTP: &http.Client{Timeout: 10 * time.Second}, Dirs: dirs, Metrics: telemetry.Default}
}

// NetworkError marks registry connectivity failures (exit code 3).
func networkError(what string, err error) error {
	return core.NewUserError(core.ExitCodeNetwork, what, err.Error(),
		"check your connection or `mcli config get registry.url`; offline you can use `mcli add plugin --file <package> --sha256 <checksum>`", err)
}

// checkURL enforces https (or localhost http, or file://).
func checkURL(u *url.URL) error {
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		h := u.Hostname()
		if h == "localhost" || h == "127.0.0.1" || h == "::1" {
			return nil
		}
		return fmt.Errorf("refusing insecure URL %s (https required)", u.Redacted())
	case "file":
		return nil
	default:
		return fmt.Errorf("unsupported URL scheme %q", u.Scheme)
	}
}

func (c *Client) get(ctx context.Context, raw, op string) ([]byte, error) {
	start := time.Now()
	u, err := url.Parse(raw)
	provider := "invalid"
	if err == nil {
		provider = u.Scheme
		err = checkURL(u)
	}
	var b []byte
	if err == nil {
		if u.Scheme == "file" {
			b, err = readFileLimited(u.Path)
		} else {
			b, err = c.httpGet(ctx, u)
		}
	}
	status := "ok"
	if err != nil {
		status = "error"
	}
	if c.Metrics != nil {
		c.Metrics.Record("registry", op, provider, status, time.Since(start))
	}
	return b, err
}

func readFileLimited(p string) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return readLimited(f)
}

func readLimited(r io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, MaxDownload+1))
	if err != nil {
		return nil, err
	}
	if len(b) > MaxDownload {
		return nil, fmt.Errorf("download larger than %d bytes", MaxDownload)
	}
	return b, nil
}

func (c *Client) httpGet(ctx context.Context, u *url.URL) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "mcli")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: HTTP %d", u.Redacted(), resp.StatusCode)
	}
	return readLimited(resp.Body)
}

// FetchIndex downloads, validates and caches the index.
func (c *Client) FetchIndex(ctx context.Context) (*Index, error) {
	b, err := c.get(ctx, c.IndexURL, "fetch_index")
	if err != nil {
		return nil, networkError("cannot reach the plugin registry", err)
	}
	ix, err := DecodeIndex(b)
	if err != nil {
		return nil, core.NewUserError(core.ExitCodeVerification, "the registry index is invalid", err.Error(),
			"report it or point registry.url to another registry", err)
	}
	cache := cachedIndex{FetchedAt: time.Now().UTC(), Source: c.IndexURL, Index: *ix}
	if cb, err := json.Marshal(cache); err == nil {
		_ = paths.WriteFileAtomic(c.Dirs.IndexCacheFile(), cb)
	}
	return ix, nil
}

// CachedIndex returns the last fetched index, if any, and when it was fetched.
func (c *Client) CachedIndex() (*Index, time.Time, error) {
	b, err := os.ReadFile(c.Dirs.IndexCacheFile())
	if err != nil {
		return nil, time.Time{}, err
	}
	var ci cachedIndex
	if err := json.Unmarshal(b, &ci); err != nil {
		return nil, time.Time{}, err
	}
	return &ci.Index, ci.FetchedAt, nil
}

// DecodeIndex strictly decodes and validates an index.
func DecodeIndex(b []byte) (*Index, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var ix Index
	if err := dec.Decode(&ix); err != nil {
		return nil, fmt.Errorf("decode index: %w", err)
	}
	if ix.SchemaVersion != IndexSchemaVersion {
		return nil, fmt.Errorf("index schema_version %d not supported", ix.SchemaVersion)
	}
	for _, p := range ix.Plugins {
		if p.Name == "" {
			return nil, errors.New("index entry without name")
		}
		for _, v := range p.Versions {
			if !semver.IsValid(vp(v.Version)) {
				return nil, fmt.Errorf("%s: invalid version %q", p.Name, v.Version)
			}
			if _, err := hex.DecodeString(v.SHA256); err != nil || len(v.SHA256) != 64 {
				return nil, fmt.Errorf("%s %s: invalid sha256", p.Name, v.Version)
			}
			if v.Size < 0 || v.Size > MaxDownload {
				return nil, fmt.Errorf("%s %s: invalid size", p.Name, v.Version)
			}
			if v.URL == "" {
				return nil, fmt.Errorf("%s %s: missing url", p.Name, v.Version)
			}
		}
	}
	return &ix, nil
}

func vp(v string) string {
	if v != "" && v[0] != 'v' {
		return "v" + v
	}
	return v
}

// Find returns the plugin entry by name.
func (ix *Index) Find(name string) (IndexPlugin, bool) {
	for _, p := range ix.Plugins {
		if p.Name == name {
			return p, true
		}
	}
	return IndexPlugin{}, false
}

// Similar returns plugin names close to name (prefix/substring), for error messages.
func (ix *Index) Similar(name string) []string {
	var out []string
	for _, p := range ix.Plugins {
		if strings.Contains(p.Name, name) || strings.Contains(name, p.Name) || (len(name) > 0 && len(p.Name) > 0 && p.Name[0] == name[0]) {
			out = append(out, p.Name)
		}
	}
	if len(out) == 0 {
		for _, p := range ix.Plugins {
			out = append(out, p.Name)
		}
	}
	sort.Strings(out)
	return out
}

// Select picks the requested version (or the highest compatible one when version is "").
func (ix *Index) Select(name, version string) (IndexPlugin, IndexVersion, error) {
	p, ok := ix.Find(name)
	if !ok {
		return p, IndexVersion{}, core.NewUserError(core.ExitCodeNotFound, fmt.Sprintf("plugin %q not found in the registry", name), "",
			"available: "+strings.Join(ix.Similar(name), ", "), nil)
	}
	var best *IndexVersion
	for i := range p.Versions {
		v := &p.Versions[i]
		if version != "" {
			if semver.Compare(vp(v.Version), vp(version)) == 0 {
				if v.PluginAPIVersion != plugin.APIVersion {
					return p, *v, incompatible(name, v)
				}
				return p, *v, nil
			}
			continue
		}
		if v.PluginAPIVersion != plugin.APIVersion || semver.Prerelease(vp(v.Version)) != "" {
			continue
		}
		if best == nil || semver.Compare(vp(v.Version), vp(best.Version)) > 0 {
			best = v
		}
	}
	if version != "" {
		return p, IndexVersion{}, core.NewUserError(core.ExitCodeNotFound, fmt.Sprintf("version %s of %s not found", version, name), "",
			"run `mcli list plugins` to see available versions", nil)
	}
	if best == nil {
		return p, IndexVersion{}, core.NewUserError(core.ExitCodeVerification, fmt.Sprintf("no version of %s is compatible with this mcli", name),
			fmt.Sprintf("this mcli supports plugin_api_version %d", plugin.APIVersion), "upgrade mcli (`brew upgrade mcli`)", nil)
	}
	return p, *best, nil
}

func incompatible(name string, v *IndexVersion) error {
	return core.NewUserError(core.ExitCodeVerification, fmt.Sprintf("%s %s is not compatible with this mcli", name, v.Version),
		fmt.Sprintf("it needs plugin_api_version %d, this mcli supports %d", v.PluginAPIVersion, plugin.APIVersion),
		"upgrade mcli (`brew upgrade mcli`)", nil)
}

// ResolveURL resolves a package URL relative to the index URL and enforces transport rules.
func (c *Client) ResolveURL(ref string) (string, error) {
	base, err := url.Parse(c.IndexURL)
	if err != nil {
		return "", err
	}
	r, err := url.Parse(ref)
	if err != nil {
		return "", err
	}
	u := base.ResolveReference(r)
	if err := checkURL(u); err != nil {
		return "", err
	}
	if base.Scheme != "file" && u.Scheme == "file" {
		return "", fmt.Errorf("remote index may not reference local files")
	}
	return u.String(), nil
}

// Download fetches a package version and verifies size and checksum.
func (c *Client) Download(ctx context.Context, v IndexVersion) ([]byte, error) {
	u, err := c.ResolveURL(v.URL)
	if err != nil {
		return nil, core.NewUserError(core.ExitCodeVerification, "refusing package URL", err.Error(), "report this registry entry", err)
	}
	b, err := c.get(ctx, u, "fetch_package")
	if err != nil {
		return nil, networkError("cannot download plugin package", err)
	}
	if err := VerifyChecksum(b, v.SHA256); err != nil {
		return nil, err
	}
	return b, nil
}

// SHA256Hex returns the hex SHA-256 of b.
func SHA256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// VerifyChecksum compares the SHA-256 of the exact bytes against want (exit code 4 on mismatch).
func VerifyChecksum(b []byte, want string) error {
	got := SHA256Hex(b)
	if !strings.EqualFold(got, strings.TrimSpace(want)) {
		if c := (telemetry.Default); c != nil {
			c.Inc(telemetry.Labels{Component: "registry", Operation: "verify", Status: "checksum_mismatch"})
		}
		return core.NewUserError(core.ExitCodeVerification, "checksum mismatch: the plugin package was modified or corrupted",
			fmt.Sprintf("expected sha256 %s, got %s", short(want), short(got)), "nothing was installed; retry later or report the registry entry", nil)
	}
	return nil
}

func short(h string) string {
	if len(h) > 12 {
		return h[:12] + "…"
	}
	return h
}

// FileURL converts a local path into a file:// URL.
func FileURL(p string) string {
	abs, _ := filepath.Abs(p)
	return (&url.URL{Scheme: "file", Path: abs}).String()
}

// CompareVersions compares two semver strings (with or without a leading "v").
func CompareVersions(a, b string) int { return semver.Compare(vp(a), vp(b)) }
