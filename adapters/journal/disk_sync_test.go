package journal

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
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

// TestAnAppendWhoseSyncFailsIsAnError appends to a file that is not there and to one that is, each
// with a sync that fails: the append returns the sync's failure, so a write that may not survive a
// crash is never taken for one that will (journal-synced). Neither syncs the directory after it.
func TestAnAppendWhoseSyncFailsIsAnError(t *testing.T) {
	t.Parallel()
	p := filepath.Join(t.TempDir(), FileReceipts)
	failed := errors.New("sync failed")
	d := osDisk{
		syncDir:  func(string) error { t.Error("an append whose sync failed synced the directory"); return nil },
		syncFile: func(*os.File) error { return failed },
	}
	if err := d.Append(p, []byte("a\n")); !errors.Is(err, failed) {
		t.Fatalf("an append that made its file: got %v, want the sync's failure", err)
	}
	if err := d.Append(p, []byte("b\n")); !errors.Is(err, failed) {
		t.Fatalf("an append to a file there: got %v, want the sync's failure", err)
	}
}
