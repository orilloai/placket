package state

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// TestAKeptCloseSyncsTheDirectory keeps a close in close.json when it is absent, and when a crash
// left it with no line feed, so it is replaced through a file renamed over it. Each syncs the
// directory once, so the new name survives a crash. When the directory's sync fails, each is code
// state naming close.json, and the file holds the close all the same.
func TestAKeptCloseSyncsTheDirectory(t *testing.T) {
	t.Parallel()
	receipt := []byte(`{"payloadType":"application/vnd.in-toto+json","payload":"e30=","signatures":[]}`)
	for _, fails := range []bool{false, true} {
		for _, c := range []struct {
			name string
			torn []byte
		}{{"absent", nil}, {"torn", receipt[:10]}} {
			name := c.name
			path := filepath.Join(t.TempDir(), "s")
			d, err := Open(path, "ed25519:"+strings.Repeat("1", 64), io.Discard)
			if err != nil {
				t.Fatal(err)
			}
			if c.torn != nil {
				if err := os.WriteFile(d.file(FileClose), c.torn, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			var synced []string
			d.syncDir = func(p string) error {
				synced = append(synced, p)
				if fails {
					return errors.New("sync failed")
				}
				return nil
			}
			err = d.KeepClose(receipt)
			if fails {
				if e, ok := err.(*Error); !ok || *e != (Error{Code: CodeState, File: FileClose}) {
					t.Fatalf("%s, the sync failing: got %#v, want code state naming %s", name, err, FileClose)
				}
			} else if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if !reflect.DeepEqual(synced, []string{path}) {
				t.Fatalf("%s, the sync failing %v: synced %q", name, fails, synced)
			}
			if b, err := os.ReadFile(d.file(FileClose)); err != nil || string(b) != string(receipt)+"\n" {
				t.Fatalf("%s, the sync failing %v: close.json holds %q, %v", name, fails, b, err)
			}
		}
	}
}
