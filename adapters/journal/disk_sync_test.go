package journal

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"syscall"
	"testing"
)

// TestACreateAndARemoveSyncTheDirectory makes a held file and removes it: each syncs the directory,
// so that neither the new name nor its removal is lost in a crash (journal-synced). When the
// directory's sync fails, each returns that failure.
func TestACreateAndARemoveSyncTheDirectory(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	p := filepath.Join(dir, "a")
	var synced []string
	d := osDisk{syncDir: func(p string) error { synced = append(synced, p); return nil }}
	if err := d.Create(p, []byte("a\n")); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(synced, []string{dir}) {
		t.Fatalf("the create synced %q", synced)
	}
	if b, err := os.ReadFile(p); err != nil || string(b) != "a\n" {
		t.Fatalf("the file holds %q, %v", b, err)
	}
	if err := d.Remove(p); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(synced, []string{dir, dir}) {
		t.Fatalf("the remove synced %q", synced)
	}

	failed := errors.New("sync failed")
	d = osDisk{syncDir: func(string) error { return failed }}
	if err := d.Create(p, []byte("a\n")); err != failed {
		t.Fatalf("a create whose directory sync failed: got %v", err)
	}
	if err := d.Remove(p); err != failed {
		t.Fatalf("a remove whose directory sync failed: got %v", err)
	}
}

// TestAnAppendWhoseSyncFailsIsAnError appends to a FIFO, whose sync Linux refuses:
// the append returns the sync's failure, so a write that may not survive a crash is never taken
// for one that will (journal-synced).
func TestAnAppendWhoseSyncFailsIsAnError(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" {
		t.Skip("only Linux refuses a FIFO's sync; macOS takes it")
	}
	p := filepath.Join(t.TempDir(), FileReceipts)
	if err := syscall.Mkfifo(p, 0o600); err != nil {
		t.Fatal(err)
	}
	// A reader, so that opening the FIFO to write does not wait.
	r, err := os.OpenFile(p, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	d := osDisk{syncDir: func(string) error { t.Fatal("an append to a file there synced the directory"); return nil }}
	err = d.Append(p, []byte("a\n"))
	var pe *fs.PathError
	// The test checks that the failure is the sync's, of this file, and not its code, which is the
	// system's own.
	if !errors.As(err, &pe) || pe.Op != "sync" || pe.Path != p || pe.Err == nil {
		t.Fatalf("got %v, want the sync's failure", err)
	}
}
