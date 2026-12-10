package setup_test

import (
	"testing"

	"github.com/orilloai/placket/core/internal/shape"
	"github.com/orilloai/placket/core/setup"
)

// TestEitherMediatorKeyChangesTheID holds P30 apart from the ids the vectors pin: ask-and-log's set,
// the one that differs from it only in its mediator's key record, naming another ML-DSA-87 key, and
// the one that differs in its mediator's Ed25519 key, each founded as its vector gives it, found to
// three distinct Accord ids. It compares the ids with each other and never with a pinned one, so it
// fails when the ML-DSA-87 key no longer reaches the id, or when the Ed25519 key reaches it neither
// through the key record nor through the bindings that name it (setup-contract-7, signing-5).
func TestEitherMediatorKeyChangesTheID(t *testing.T) {
	t.Parallel()
	vs := vectors(t)
	found := func(name string) (*setup.Accord, shape.Object) {
		t.Helper()
		v, ok := vs[name]
		if !ok || v.Expect.Code != "" {
			t.Fatalf("%s: no accepted vector", name)
		}
		in := v.inputs()
		a, err := setup.Found(in.Set, in.Openings, v.FoundedAt)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		set, _, err := shape.Decode(in.Set)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return a, set.(shape.Object)
	}
	base, baseSet := found("ask-and-log")
	ml, mlSet := found("another-ml-dsa-key-changes-the-id")
	ed, _ := found("another-ed25519-key-changes-the-id")

	// The ML-DSA-87 vector's set is ask-and-log's but for its mediator's key record, and that
	// record's actor is the same: only the ML-DSA-87 key and the signatures over it differ.
	keysOf := func(set shape.Object) shape.Object { return set["mediator"].(shape.Object)["keys"].(shape.Object) }
	bk, mk := keysOf(baseSet), keysOf(mlSet)
	if bk["actor"] != mk["actor"] || bk["ml-dsa-87"] == mk["ml-dsa-87"] {
		t.Fatal("another-ml-dsa-key-changes-the-id does not name another ML-DSA-87 key beside the same actor")
	}
	strip := func(set shape.Object) string {
		c := shape.Object{}
		for k, v := range set {
			c[k] = v
		}
		m := shape.Object{}
		for k, v := range set["mediator"].(shape.Object) {
			m[k] = v
		}
		delete(m, "keys")
		c["mediator"] = m
		return string(shape.Encode(c))
	}
	if strip(baseSet) != strip(mlSet) {
		t.Fatal("another-ml-dsa-key-changes-the-id differs from ask-and-log in more than its mediator's key record")
	}

	if base.ID() == ml.ID() {
		t.Error("another ML-DSA-87 key in the mediator's key record founds to the same Accord id")
	}
	if base.ID() == ed.ID() {
		t.Error("another Ed25519 key for the mediator founds to the same Accord id")
	}
	if ml.ID() == ed.ID() {
		t.Error("the two sets of another mediator key found to the same Accord id")
	}
}
