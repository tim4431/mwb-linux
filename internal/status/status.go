// Package status publishes the client's connection state to a small JSON file
// so desktop helpers such as mwb-tray can show it without parsing logs.
//
// The file lives in $XDG_RUNTIME_DIR, which is per-user, tmpfs-backed and
// cleared at logout, so a stale file never survives a reboot. The writer
// replaces it atomically; readers always see a complete document.
package status

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// State is the connection phase of the client.
type State string

const (
	// StateConnecting means the client is dialing or waiting for the peer.
	StateConnecting State = "connecting"
	// StateConnected means a handshake with the peer completed.
	StateConnected State = "connected"
)

// Status is the document stored in the status file.
type Status struct {
	State State `json:"state"`
	// Host is the configured peer address from config.toml.
	Host string `json:"host"`
	// Remote is the peer's machine name, set once connected.
	Remote string `json:"remote,omitempty"`
	// Since is when State was entered.
	Since time.Time `json:"since"`
	// PID identifies the writing process, so readers can discard a file left
	// behind by a client that was killed before it could remove it.
	PID int `json:"pid"`
}

// DefaultPath returns $XDG_RUNTIME_DIR/mwb/status.json, or "" when
// XDG_RUNTIME_DIR is unset. An empty path disables publishing.
func DefaultPath() string {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "mwb", "status.json")
}

// Read loads the status file at path.
func Read(path string) (Status, error) {
	var s Status
	data, err := os.ReadFile(path)
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return s, fmt.Errorf("parse %s: %w", path, err)
	}
	return s, nil
}

// Writer publishes state changes for one client process. Its methods are safe
// for concurrent use; a Writer with an empty path does nothing.
type Writer struct {
	path string
	host string
	pid  int
	now  func() time.Time

	mu     sync.Mutex
	closed bool
}

// NewWriter returns a Writer for path that reports host as the configured peer.
func NewWriter(path, host string) *Writer {
	return &Writer{path: path, host: host, pid: os.Getpid(), now: time.Now}
}

// Set records that the client entered state. remote is the peer's machine
// name and may be empty while connecting.
func (w *Writer) Set(state State, remote string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.path == "" || w.closed {
		return nil
	}
	data, err := json.Marshal(Status{
		State:  state,
		Host:   w.host,
		Remote: remote,
		Since:  w.now(),
		PID:    w.pid,
	})
	if err != nil {
		return err
	}
	return writeAtomic(w.path, data)
}

// Remove deletes the status file if this process wrote it, and stops later
// Set calls from recreating it during shutdown.
func (w *Writer) Remove() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.path == "" || w.closed {
		return nil
	}
	w.closed = true
	s, err := Read(w.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err == nil && s.PID != w.pid {
		return nil // another client owns the file now
	}
	if err := os.Remove(w.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// writeAtomic replaces path with data via a temporary file and rename, so a
// reader never observes a partially written document.
func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".status-*.json")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // no-op after a successful rename
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
