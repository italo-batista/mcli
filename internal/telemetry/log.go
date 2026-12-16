// Package telemetry provides local-only observability: a rotated JSON log file and
// in-process counters/latency histograms persisted to metrics.json. Nothing is ever
// transmitted off the machine (Constitution I, IV, VIII).
package telemetry

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
)

// RotatingFile is an io.Writer that rotates the file when it exceeds MaxBytes,
// keeping Keep old files (path.1 … path.Keep).
type RotatingFile struct {
	Path     string
	MaxBytes int64
	Keep     int

	mu   sync.Mutex
	f    *os.File
	size int64
}

// Write implements io.Writer.
func (r *RotatingFile) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.f == nil {
		if err := r.open(); err != nil {
			return 0, err
		}
	}
	if r.size+int64(len(p)) > r.MaxBytes && r.size > 0 {
		if err := r.rotate(); err != nil {
			return 0, err
		}
	}
	n, err := r.f.Write(p)
	r.size += int64(n)
	return n, err
}

// Close closes the current file.
func (r *RotatingFile) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.f == nil {
		return nil
	}
	err := r.f.Close()
	r.f = nil
	return err
}

func (r *RotatingFile) open() error {
	if err := os.MkdirAll(filepath.Dir(r.Path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(r.Path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	st, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return err
	}
	r.f, r.size = f, st.Size()
	return nil
}

func (r *RotatingFile) rotate() error {
	_ = r.f.Close()
	r.f = nil
	for i := r.Keep - 1; i >= 1; i-- {
		_ = os.Rename(fmt.Sprintf("%s.%d", r.Path, i), fmt.Sprintf("%s.%d", r.Path, i+1))
	}
	if r.Keep > 0 {
		_ = os.Rename(r.Path, r.Path+".1")
	} else {
		_ = os.Remove(r.Path)
	}
	return r.open()
}

// LogOptions configures NewLogger.
type LogOptions struct {
	Path    string // log file path; empty disables file logging
	Debug   bool   // debug level when true (also MCLI_DEBUG=1)
	Session string // session ID added to every record
}

// NewLogger returns a JSON slog.Logger writing to a rotated file (5 MiB × 3) and a
// closer. When the file cannot be opened, logging is discarded rather than failing.
func NewLogger(o LogOptions) (*slog.Logger, io.Closer) {
	level := slog.LevelInfo
	if o.Debug || os.Getenv("MCLI_DEBUG") == "1" {
		level = slog.LevelDebug
	}
	var w io.Writer = io.Discard
	var closer io.Closer = nopCloser{}
	if o.Path != "" {
		rf := &RotatingFile{Path: o.Path, MaxBytes: 5 << 20, Keep: 3}
		w, closer = rf, rf
	}
	h := slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level})
	l := slog.New(h)
	if o.Session != "" {
		l = l.With("session", o.Session)
	}
	return l, closer
}

type nopCloser struct{}

func (nopCloser) Close() error { return nil }
