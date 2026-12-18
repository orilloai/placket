package cli

import (
	"encoding/json"
	"testing"

	"github.com/orilloai/placket/adapters/internal/seeds"
)

// FuzzViewCrosses reads any bytes as a key's kept view, as watch reads view.json from its state
// directory to choose whether a question's block offers the change line (fuzz-parsers). It never
// panics; bytes that are not JSON, and a view of another Accord or viewer, say nothing of what
// crosses, so every asker may be offered a change. Its seeds are the views of the view and
// conform-view vectors, each read as its own viewer's view of its own Accord, then as another
// viewer's and of another Accord, for each of its counterparts, and hand-written views, some that do
// not decode.
func FuzzViewCrosses(f *testing.F) {
	f.Add([]byte(`null`), "", "", "")
	f.Add([]byte(`{"crossings":"x"}`), "", "", "")
	f.Add([]byte(`{"accord":1,"viewer":[]}`), "", "", "")
	f.Add([]byte(`{"crossings":[{"counterpart":"a","dir":"give","kind":"changed-version","outcome":"crosses"}]}`), "", "", "a")
	for _, group := range []string{"view", "conform-view"} {
		for _, in := range seeds.Inputs(f, group, "view") {
			var v struct {
				Accord, Viewer string
				Crossings      []struct{ Counterpart string }
			}
			if json.Unmarshal(in, &v) != nil {
				f.Add(in, "", "", "")
				continue
			}
			f.Add(in, v.Accord, v.Viewer, "")
			for _, row := range v.Crossings {
				f.Add(in, v.Accord, v.Viewer, row.Counterpart)
				f.Add(in, v.Accord, "", row.Counterpart)
				f.Add(in, "", v.Viewer, row.Counterpart)
			}
		}
	}
	f.Fuzz(func(t *testing.T, view []byte, accord, viewer, asker string) {
		crosses := viewCrosses(view, accord, viewer)(asker)
		if !json.Valid(view) && !crosses {
			t.Fatalf("bytes that are not JSON kept the change from %q: %q", asker, view)
		}
		var of struct{ Accord, Viewer string }
		if json.Unmarshal(view, &of) == nil && (of.Accord != accord || of.Viewer != viewer) && !crosses {
			t.Fatalf("a view of %q by %q, read for %q by %q, kept the change from %q", of.Accord, of.Viewer, accord, viewer, asker)
		}
	})
}
