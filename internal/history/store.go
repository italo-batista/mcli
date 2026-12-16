package history

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/italo-batista/mcli/internal/paths"
)

// DefaultCap is the maximum number of history records kept.
const DefaultCap = 10000

// Record is one executed command (data-model.md HistoryRecord). Line is always sanitized.
type Record struct {
	TS         time.Time `json:"ts"`
	Session    string    `json:"session"`
	Line       string    `json:"line"`
	Plugin     string    `json:"plugin"`
	Signature  string    `json:"signature"`
	ExitClass  string    `json:"exit_class"`
	DurationMS int64     `json:"duration_ms"`
}

// Store is an append-only JSONL history file shared safely by concurrent sessions.
type Store struct {
	path     string
	capLines int
	appended int
}

// NewStore returns a store for path keeping at most capLines records.
func NewStore(path string, capLines int) *Store {
	if capLines <= 0 {
		capLines = DefaultCap
	}
	return &Store{path: path, capLines: capLines}
}

// Append sanitizes and appends rec. Writers serialize through an advisory lock so
// concurrent sessions never interleave lines or lose records during compaction.
func (s *Store) Append(rec Record) error {
	rec.Line = Sanitize(rec.Line)
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false) // keep "<redacted>" readable/greppable
	if err := enc.Encode(rec); err != nil {
		return err
	}
	b := buf.Bytes()
	dir := filepath.Dir(s.path)
	l, err := paths.Lock(dir)
	if err != nil {
		return err
	}
	defer func() { _ = l.Unlock() }()
	f, err := os.OpenFile(s.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("open history: %w", err)
	}
	if _, err := f.Write(b); err != nil {
		_ = f.Close()
		return fmt.Errorf("append history: %w", err)
	}
	if err := f.Close(); err != nil {
		return err
	}
	s.appended++
	// Check the cap every 10% of capacity to amortize the cost.
	if s.appended%max(1, s.capLines/10) == 0 {
		return s.compactLocked()
	}
	return nil
}

func (s *Store) compactLocked() error {
	b, err := os.ReadFile(s.path)
	if err != nil {
		return err
	}
	lines := bytes.SplitAfter(b, []byte("\n"))
	if len(lines) > 0 && len(lines[len(lines)-1]) == 0 {
		lines = lines[:len(lines)-1]
	}
	if len(lines) <= s.capLines {
		return nil
	}
	return paths.WriteFileAtomic(s.path, bytes.Join(lines[len(lines)-s.capLines:], nil))
}

// ReadAll returns all records, skipping malformed lines.
func (s *Store) ReadAll() ([]Record, error) {
	f, err := os.Open(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	var out []Record
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		var r Record
		if json.Unmarshal(sc.Bytes(), &r) == nil {
			out = append(out, r)
		}
	}
	return out, sc.Err()
}

// Clear removes all records.
func (s *Store) Clear() error {
	l, err := paths.Lock(filepath.Dir(s.path))
	if err != nil {
		return err
	}
	defer func() { _ = l.Unlock() }()
	return paths.WriteFileAtomic(s.path, nil)
}
