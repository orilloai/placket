package setup_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/orilloai/placket/core/canonical"
	ptesting "github.com/orilloai/placket/core/internal/testing"
	"github.com/orilloai/placket/core/setup"
	"github.com/orilloai/placket/core/signing"
)

// The decider's identity in the ask-and-log vector, which the operator checked: the vectors commit
// to it under the first 32 bytes of the SHA-256 of "placket vectors: salt identity ", the decider's
// reference and " 0" (vectors/signatures/kit).
const (
	deciderIssuer  = "https://accounts.example"
	deciderSubject = "decider-4471"
)

func vectorIdentitySalt(ref string) []byte {
	s := sha256.Sum256([]byte("placket vectors: salt identity " + ref + " 0"))
	return s[:]
}

// bindingOf returns the binding in set whose actor is the vectors' key of name.
func bindingOf(t testing.TB, set map[string]any, name string) map[string]any {
	t.Helper()
	ref := ptesting.Key(t, name).Reference()
	for _, x := range set["bindings"].([]any) {
		if b := x.(map[string]any); b["actor"] == ref {
			return b
		}
	}
	t.Fatalf("no binding for %s", name)
	return nil
}

// signBinding signs b again by the vectors' principal, as every binding of the ask-and-log set is.
func signBinding(t testing.TB, b map[string]any) {
	t.Helper()
	delete(b, "sig")
	sig, err := signing.Sign(encode(t, b), signing.TypeBinding, ptesting.Key(t, "principal"))
	if err != nil {
		t.Fatal(err)
	}
	b["sig"] = sig
}

// TestABindingThatDoesNotSayWhoHoldsItsKey takes custody out of each binding of the ask-and-log set
// in turn, or writes it in a form that names no actor, signs the binding again, and founds: each is
// invalid-shape at row 2, so no Accord founds with an actor whose key holder the record does not name
// (setup-contract-17, P38).
func TestABindingThatDoesNotSayWhoHoldsItsKey(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"proposer", "applier", "decider"} {
		for what, custody := range map[string]any{
			"no custody":           nil,
			"a word":               "operator",
			"a number":             7,
			"uppercase hex":        "ed25519:" + "AB" + hex.EncodeToString(make([]byte, 31)),
			"an empty string":      "",
			"a list of references": []any{ptesting.Key(t, "operator").Reference()},
		} {
			t.Run(name+": "+what, func(t *testing.T) {
				t.Parallel()
				set, at := base(t, "ask-and-log")
				b := bindingOf(t, set, name)
				if custody == nil {
					delete(b, "custody")
				} else {
					b["custody"] = custody
				}
				signBinding(t, b)
				if got := foundCode(t, encode(t, set), at); got != setup.InvalidShape {
					t.Fatalf("founded %s, want %s", got, setup.InvalidShape)
				}
			})
		}
	}
}

// TestAnIdentityIsOnlyACommitment writes the decider's identity into its binding in the clear, in
// place of the commitment or beside it, or leaves the commitment's form, signs the binding again,
// and founds: each is invalid-shape, so no founded set holds a named identity but as a commitment
// (setup-contract-17, P39). The ask-and-log set itself founds, and holds neither the issuer nor the
// subject.
func TestAnIdentityIsOnlyACommitment(t *testing.T) {
	t.Parallel()
	set, at := base(t, "ask-and-log")
	clear := encode(t, set)
	if got := foundCode(t, clear, at); got != founded {
		t.Fatalf("the ask-and-log set: %s", got)
	}
	for _, s := range []string{deciderIssuer, deciderSubject} {
		if bytes.Contains(clear, []byte(s)) {
			t.Fatalf("the founding set holds %q in the clear", s)
		}
	}
	operator := ptesting.Key(t, "operator").Reference()
	commitment := bindingOf(t, set, "decider")["identity"].(map[string]any)["commitment"]
	for what, identity := range map[string]any{
		"issuer and subject in place of the commitment": map[string]any{"issuer": deciderIssuer, "subject": deciderSubject, "checker": operator},
		"issuer and subject beside the commitment":      map[string]any{"commitment": commitment, "checker": operator, "issuer": deciderIssuer, "subject": deciderSubject},
		"the subject beside the commitment":             map[string]any{"commitment": commitment, "checker": operator, "subject": deciderSubject},
		"the opening's salt beside the commitment":      map[string]any{"commitment": commitment, "checker": operator, "salt": hex.EncodeToString(vectorIdentitySalt("x"))},
		"a commitment in plain hex":                     map[string]any{"commitment": commitment.(string)[len("sha256:"):], "checker": operator},
		"a commitment that is the issuer":               map[string]any{"commitment": deciderIssuer, "checker": operator},
		"no checker":                                    map[string]any{"commitment": commitment},
		"no commitment":                                 map[string]any{"checker": operator},
		"a checker that is no reference":                map[string]any{"commitment": commitment, "checker": "operator"},
		"the identity as a string":                      deciderIssuer + " " + deciderSubject,
		"an empty identity":                             map[string]any{},
	} {
		t.Run(what, func(t *testing.T) {
			t.Parallel()
			set, at := base(t, "ask-and-log")
			b := bindingOf(t, set, "decider")
			b["identity"] = identity
			signBinding(t, b)
			if got := foundCode(t, encode(t, set), at); got != setup.InvalidShape {
				t.Fatalf("founded %s, want %s", got, setup.InvalidShape)
			}
		})
	}
}

// TestWhoActedWithoutAnyonesDatabase founds the ask-and-log set and reads who holds each member's
// key and who the decider is from the Accord alone: the operator holds the proposer's and the
// decider's keys and the principal the applier's; the decider's binding names a commitment checked by
// the operator, which the decider's identity's opening, under the vectors' salt, opens; and no other
// member names one (setup-contract-17, P38, P39).
func TestWhoActedWithoutAnyonesDatabase(t *testing.T) {
	t.Parallel()
	set, at := base(t, "ask-and-log")
	a, err := foundClear(t, encode(t, set), at)
	if err != nil {
		t.Fatal(err)
	}
	ref := func(n string) string { return ptesting.Key(t, n).Reference() }
	for member, holder := range map[string]string{"proposer": "operator", "applier": "principal", "decider": "operator"} {
		if got := a.Custody(ref(member)); got != ref(holder) {
			t.Fatalf("the %s's key is held by %q, want the %s's %q", member, got, holder, ref(holder))
		}
	}
	if got := a.Custody(ref("stranger")); got != "" {
		t.Fatalf("a stranger's key is held by %q, want none", got)
	}
	commitment, opening, err := setup.CommitIdentity(deciderIssuer, deciderSubject, vectorIdentitySalt(ref("decider")))
	if err != nil {
		t.Fatal(err)
	}
	id, ok := a.Identity(ref("decider"))
	if want := (setup.Identity{Commitment: commitment, Checker: ref("operator")}); !ok || id != want {
		t.Fatalf("the decider's identity %+v, %v, want %+v", id, ok, want)
	}
	if want := bindingOf(t, set, "decider")["identity"].(map[string]any)["commitment"]; commitment != want {
		t.Fatalf("the commitment %s, the binding's %s", commitment, want)
	}
	issuer, subject, err := setup.OpenIdentity(opening, id.Commitment)
	if err != nil || issuer != deciderIssuer || subject != deciderSubject {
		t.Fatalf("the opening opens %q %q, %v", issuer, subject, err)
	}
	for _, n := range []string{"proposer", "applier", "stranger"} {
		if id, ok := a.Identity(ref(n)); ok || id != (setup.Identity{}) {
			t.Fatalf("the %s names an identity %+v", n, id)
		}
	}
	var none *setup.Accord
	if id, ok := none.Identity(ref("decider")); ok || id != (setup.Identity{}) || none.Custody(ref("decider")) != "" {
		t.Fatal("a nil Accord names an identity or a custody")
	}
}

// TestCommitIdentityIsTheSaltedDigest holds a commitment to crossing-3's salted digest of the
// identity's canonical bytes under the salt, written as a typed hash, and the opening to exactly the
// identity and the salt in hex. Changing the salt, the issuer or the subject changes the commitment
// (setup-contract-17, inputs-as-parameters).
func TestCommitIdentityIsTheSaltedDigest(t *testing.T) {
	t.Parallel()
	salt := ptesting.SaltOf("identity")
	commitment, opening, err := setup.CommitIdentity("https://issuer.example", "subject \"1\"", salt)
	if err != nil {
		t.Fatal(err)
	}
	identity := `{"issuer":"https://issuer.example","subject":"subject \"1\""}`
	sum := sha256.Sum256(append(append([]byte(nil), salt...), identity...))
	if want := canonical.HashPrefix + hex.EncodeToString(sum[:]); commitment != want {
		t.Fatalf("commitment %s, want %s", commitment, want)
	}
	if want := `{"identity":` + identity + `,"salt":"` + hex.EncodeToString(salt) + `"}`; string(opening) != want {
		t.Fatalf("opening %s, want %s", opening, want)
	}
	for what, c := range map[string]struct {
		issuer, subject string
		salt            []byte
	}{
		"another salt":    {"https://issuer.example", "subject \"1\"", ptesting.SaltOf("other")},
		"another issuer":  {"https://issuer.example/", "subject \"1\"", salt},
		"another subject": {"https://issuer.example", "subject \"2\"", salt},
		"the two swapped": {"subject \"1\"", "https://issuer.example", salt},
	} {
		got, _, err := setup.CommitIdentity(c.issuer, c.subject, c.salt)
		if err != nil || got == commitment {
			t.Errorf("%s: %s, %v, want another commitment", what, got, err)
		}
	}
}

// TestAnOpeningThatDoesNotOpenItsCommitment checks an identity's opening against its commitment, and
// each opening changed: another salt, another issuer or subject, a salt in uppercase, a salt of 31
// bytes against the digest under those bytes, an empty issuer, a member besides the two, and bytes the
// canonical form refuses. Only the first opens it; each other is refused with identity, its error
// naming the package and the code alone. CommitIdentity refuses an empty issuer or subject, a salt not
// 32 bytes, and a string the canonical form refuses, the same way (setup-contract-17).
func TestAnOpeningThatDoesNotOpenItsCommitment(t *testing.T) {
	t.Parallel()
	salt := ptesting.SaltOf("identity")
	commitment, opening, err := setup.CommitIdentity(deciderIssuer, deciderSubject, salt)
	if err != nil {
		t.Fatal(err)
	}
	if i, s, err := setup.OpenIdentity(opening, commitment); err != nil || i != deciderIssuer || s != deciderSubject {
		t.Fatalf("the opening: %q %q, %v", i, s, err)
	}
	isIdentity := func(err error) bool {
		var se *setup.Error
		return errors.As(err, &se) && se.Code == setup.CodeIdentity && err.Error() == "setup: identity"
	}
	open := func(issuer, subject, salt string, more string) []byte {
		return []byte(fmt.Sprintf(`{"identity":{"issuer":%q,"subject":%q},"salt":%q%s}`, issuer, subject, salt, more))
	}
	hexSalt := hex.EncodeToString(salt)
	if got := open(deciderIssuer, deciderSubject, hexSalt, ""); !bytes.Equal(got, opening) {
		t.Fatalf("the test's opening %s is not the opening %s", got, opening)
	}
	for what, o := range map[string][]byte{
		"another salt":               open(deciderIssuer, deciderSubject, hex.EncodeToString(ptesting.SaltOf("other")), ""),
		"another subject":            open(deciderIssuer, "decider-4472", hexSalt, ""),
		"another issuer":             open("https://accounts.example/", deciderSubject, hexSalt, ""),
		"a salt in uppercase":        open(deciderIssuer, deciderSubject, strings.ToUpper(hexSalt), ""),
		"an empty issuer":            open("", deciderSubject, hexSalt, ""),
		"an empty subject":           open(deciderIssuer, "", hexSalt, ""),
		"a member besides the two":   open(deciderIssuer, deciderSubject, hexSalt, `,"checker":"x"`),
		"a repeated member name":     open(deciderIssuer, deciderSubject, hexSalt, `,"salt":"`+hexSalt+`"`),
		"an identity with a checker": []byte(`{"identity":{"checker":"x","issuer":"` + deciderIssuer + `","subject":"` + deciderSubject + `"},"salt":"` + hexSalt + `"}`),
		"a subject not a string":     []byte(`{"identity":{"issuer":"` + deciderIssuer + `","subject":4471},"salt":"` + hexSalt + `"}`),
		"no identity":                []byte(`{"salt":"` + hexSalt + `"}`),
		"not JSON":                   []byte(`{`),
		"nothing":                    nil,
	} {
		if i, s, err := setup.OpenIdentity(o, commitment); !isIdentity(err) || i != "" || s != "" {
			t.Errorf("%s: %q %q, %v, want identity", what, i, s, err)
		}
	}
	if _, _, err := setup.OpenIdentity(opening, "sha256:"+hex.EncodeToString(make([]byte, 32))); !isIdentity(err) {
		t.Errorf("another commitment: %v, want identity", err)
	}
	// An opening of a 31-byte salt, checked against the salted digest under those 31 bytes: only the
	// salt's length refuses it. The same digest under all 32 bytes is the commitment, so the digest
	// the test builds is the one OpenIdentity compares.
	digest := func(salt []byte) [32]byte {
		return sha256.Sum256(append(append([]byte(nil), salt...), fmt.Sprintf(`{"issuer":%q,"subject":%q}`, deciderIssuer, deciderSubject)...))
	}
	if full := digest(salt); canonical.HashPrefix+hex.EncodeToString(full[:]) != commitment {
		t.Fatalf("the test's digest under the whole salt is not the commitment %s", commitment)
	}
	short := digest(salt[:31])
	if _, _, err := setup.OpenIdentity(open(deciderIssuer, deciderSubject, hexSalt[:62], ""), canonical.HashPrefix+hex.EncodeToString(short[:])); !isIdentity(err) {
		t.Errorf("a salt of 31 bytes: %v, want identity", err)
	}
	for what, c := range map[string]struct {
		issuer, subject string
		salt            []byte
	}{
		"an empty issuer":        {"", deciderSubject, salt},
		"an empty subject":       {deciderIssuer, "", salt},
		"a salt of 31 bytes":     {deciderIssuer, deciderSubject, salt[:31]},
		"a salt of 33 bytes":     {deciderIssuer, deciderSubject, append(append([]byte(nil), salt...), 0)},
		"a subject not UTF-8":    {deciderIssuer, "\xff", salt},
		"an issuer noncharacter": {"￾", deciderSubject, salt},
	} {
		if got, o, err := setup.CommitIdentity(c.issuer, c.subject, c.salt); !isIdentity(err) || got != "" || o != nil {
			t.Errorf("%s: %q %s, %v, want identity", what, got, o, err)
		}
	}
}

// FuzzOpenIdentity: OpenIdentity never panics on any bytes, and what it opens is what CommitIdentity
// commits to under the opening's salt (core-no-panic, setup-contract-17).
func FuzzOpenIdentity(f *testing.F) {
	salt := ptesting.SaltOf("identity")
	commitment, opening, err := setup.CommitIdentity(deciderIssuer, deciderSubject, salt)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(opening, commitment)
	f.Add(opening, canonical.HashPrefix+hex.EncodeToString(make([]byte, 32)))
	f.Add([]byte(`{"identity":{"issuer":"","subject":"x"},"salt":"00"}`), commitment)
	f.Add([]byte(`{"identity":{"issuer":"a","subject":"b","subject":"c"},"salt":"`+hex.EncodeToString(salt)+`"}`), commitment)
	f.Add([]byte(`{`), "")
	f.Fuzz(func(t *testing.T, o []byte, c string) {
		issuer, subject, err := setup.OpenIdentity(o, c)
		if err != nil {
			return
		}
		if issuer == "" || subject == "" {
			t.Fatalf("opened an empty issuer or subject: %q %q", issuer, subject)
		}
		var op struct{ Salt string }
		herr := json.Unmarshal(o, &op)
		var salt []byte
		if herr == nil {
			salt, herr = hex.DecodeString(op.Salt)
		}
		if again, _, cerr := setup.CommitIdentity(issuer, subject, salt); herr != nil || cerr != nil || again != c {
			t.Fatalf("opened %q %q, which CommitIdentity commits to as %q, not %q: %v %v", issuer, subject, again, c, herr, cerr)
		}
	})
}

// FuzzCommitIdentity: CommitIdentity never panics, and every opening it writes opens its commitment
// to the same issuer and subject (core-no-panic, setup-contract-17).
func FuzzCommitIdentity(f *testing.F) {
	f.Add(deciderIssuer, deciderSubject, ptesting.SaltOf("identity"))
	f.Add("", "x", make([]byte, 32))
	f.Add("\xff", "￾", make([]byte, 31))
	f.Fuzz(func(t *testing.T, issuer, subject string, salt []byte) {
		c, o, err := setup.CommitIdentity(issuer, subject, salt)
		if err != nil {
			return
		}
		i, s, err := setup.OpenIdentity(o, c)
		if err != nil || i != issuer || s != subject {
			t.Fatalf("the opening of %q %q opens %q %q, %v", issuer, subject, i, s, err)
		}
	})
}
