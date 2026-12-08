package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/orilloai/placket/adapters/internal/seeds"
	"github.com/orilloai/placket/core/canonical"
)

// FuzzReadIdentity reads any bytes as the identity file bind --identity names, a file a principal
// may take from an integration (fuzz-parsers). It is seeded from the identities the founding vectors
// hold, committed and in the clear, and from hand-written files, one of them not in canonical form. It never panics, and it takes a file
// exactly when the canonical form takes it and it is one object of exactly issuer and subject, both
// strings; the issuer and the subject it returns are that object's, so the file it takes is the
// object they make. Which files it takes is judged on the canonical bytes, apart from how readIdentity
// decodes them.
func FuzzReadIdentity(f *testing.F) {
	f.Add([]byte(`{"issuer":"https://accounts.example","subject":"ann"}`))
	// The same object, not in canonical form: spaces, a line feed and its members in reverse order. A
	// reader that took only canonical bytes would refuse it.
	f.Add([]byte("{ \"subject\" : \"ann\",\n  \"issuer\" : \"https://accounts.example\" }\n"))
	f.Add([]byte(`{"issuer":"","subject":""}`))
	f.Add([]byte(`{"issuer":"a","subject":"b","checker":"c"}`))
	f.Add([]byte(`{"issuer":"a","subject":"b","subject":"c"}`))
	f.Add([]byte(`{"issuer":"a","subject":null}`))
	f.Add([]byte(`{"issuer":null,"subject":"b"}`))
	f.Add([]byte(`{"issuer":"a","subject":7}`))
	f.Add([]byte(`{"issuer":["a"],"subject":"b"}`))
	f.Add([]byte(`{"issuer":"a","subjects":"b"}`))
	f.Add([]byte(`{"issuers":"a","subject":"b"}`))
	f.Add([]byte(`["a","b"]`))
	f.Add([]byte(`{"issuer":"\ud800","subject":"b"}`))
	f.Add([]byte(`{`))
	for _, in := range seeds.Inputs(f, "founding", "identity") {
		f.Add(in)
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		path := filepath.Join(t.TempDir(), "identity.json")
		if err := os.WriteFile(path, b, 0o600); err != nil {
			t.Fatal(err)
		}
		issuer, subject, ok := readIdentity(path)
		want := false
		if c, err := canonical.Form(b); err == nil {
			// The canonical form sorts members and holds no space, so a file of exactly a string
			// issuer and a string subject is {"issuer":"…","subject":"…"} with both values quoted.
			var o map[string]json.RawMessage
			if json.Unmarshal(c, &o) == nil && len(o) == 2 {
				i, s := o["issuer"], o["subject"]
				want = len(i) > 0 && i[0] == '"' && len(s) > 0 && s[0] == '"' &&
					bytes.Equal(c, slices.Concat([]byte(`{"issuer":`), i, []byte(`,"subject":`), s, []byte(`}`)))
			}
			if ok && !bytes.Equal(c, canonicalJSON(map[string]string{"issuer": issuer, "subject": subject})) {
				t.Fatalf("read %q as issuer %q and subject %q", b, issuer, subject)
			}
		}
		if ok != want {
			t.Fatalf("read %q: took it %v, want %v", b, ok, want)
		}
	})
}
