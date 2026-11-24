package status

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func newTestWriter(t *testing.T) (*Writer, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "mwb", "status.json")
	w := NewWriter(path, "192.0.2.10")
	w.now = func() time.Time { return time.Date(2026, 11, 23, 17, 44, 57, 0, time.UTC) }
	return w, path
}

func TestSetWritesReadableStatus(t *testing.T) {
	w, path := newTestWriter(t)

	if err := w.Set(StateConnected, "WINBOX"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	got, err := Read(path)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	want := Status{
		State:  StateConnected,
		Host:   "192.0.2.10",
		Remote: "WINBOX",
		Since:  w.now(),
		PID:    os.Getpid(),
	}
	if !got.Since.Equal(want.Since) {
		t.Fatalf("Since = %v, want %v", got.Since, want.Since)
	}
	got.Since, want.Since = time.Time{}, time.Time{}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestSetReplacesPreviousStateWithoutLeavingTempFiles(t *testing.T) {
	w, path := newTestWriter(t)

	if err := w.Set(StateConnected, "WINBOX"); err != nil {
		t.Fatal(err)
	}
	if err := w.Set(StateConnecting, ""); err != nil {
		t.Fatal(err)
	}
	got, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != StateConnecting || got.Remote != "" {
		t.Fatalf("got %+v, want connecting with no remote", got)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("status dir holds %d entries, want only status.json", len(entries))
	}
}

func TestStatusFileIsPrivate(t *testing.T) {
	w, path := newTestWriter(t)
	if err := w.Set(StateConnecting, ""); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm&0o077 != 0 {
		t.Fatalf("status file mode %v is readable by other users", perm)
	}
}

func TestRemoveDeletesOwnFileAndBlocksLaterWrites(t *testing.T) {
	w, path := newTestWriter(t)
	if err := w.Set(StateConnected, "WINBOX"); err != nil {
		t.Fatal(err)
	}

	if err := w.Remove(); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("status file still present after Remove: %v", err)
	}

	// The reconnect goroutine can race shutdown; a late Set must not
	// resurrect the file after Remove.
	if err := w.Set(StateConnecting, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("Set after Remove recreated the status file")
	}
}

func TestRemoveLeavesFileOwnedByAnotherProcess(t *testing.T) {
	w, path := newTestWriter(t)
	other := NewWriter(path, "192.0.2.10")
	other.pid = w.pid + 1
	if err := other.Set(StateConnected, "WINBOX"); err != nil {
		t.Fatal(err)
	}

	if err := w.Remove(); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("Remove deleted another process's status file: %v", err)
	}
}

func TestEmptyPathDisablesPublishing(t *testing.T) {
	w := NewWriter("", "192.0.2.10")
	if err := w.Set(StateConnected, "WINBOX"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := w.Remove(); err != nil {
		t.Fatalf("Remove: %v", err)
	}
}

func TestDefaultPathFollowsXDGRuntimeDir(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", "/run/user/1000")
	if got, want := DefaultPath(), "/run/user/1000/mwb/status.json"; got != want {
		t.Fatalf("DefaultPath() = %q, want %q", got, want)
	}
	t.Setenv("XDG_RUNTIME_DIR", "")
	if got := DefaultPath(); got != "" {
		t.Fatalf("DefaultPath() = %q without XDG_RUNTIME_DIR, want empty", got)
	}
}

func TestReadRejectsMalformedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "status.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(path); err == nil {
		t.Fatal("Read accepted malformed JSON")
	}
}
