package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orilloai/placket/adapters/cli"
	"github.com/orilloai/placket/core/setup"
)

// The issuer and the subject the tests name an actor by, and the identity file that holds them.
const (
	bindIssuer, bindSubject = "https://accounts.example", "ann-subject-7731"
	bindIdentity            = `{"issuer":"https://accounts.example","subject":"ann-subject-7731"}`
)

// writeIdentity writes text to a new file of dir, and returns its path.
func writeIdentity(t testing.TB, dir, name, text string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// bindArgs is a bind of ann, as a peer, by the Accord's principal, with more flags after.
func bindArgs(a *accord, more ...string) []string {
	return append([]string{"bind", "--key", a.key("principal"), "--actor", a.refs["ann"], "--role", "peer",
		"--mediator", a.refs["mediator"], "--until", "2099-01-01T00:00:00Z", "--policy", filepath.Join(a.dir, "policy.json")}, more...)
}

// named is a named binding as bind made it: the binding, its custody and identity, and the opening
// it wrote, with the salt the opening holds.
type named struct {
	binding  []byte
	custody  string
	identity map[string]string
	opening  []byte
	salt     string
}

// readNamed reads the binding a named bind printed and the opening it wrote at path, checks that the
// binding's custody and checker are the operator's, that its identity holds the commitment and the
// checker alone, and that the opening is mode 0600 and opens the commitment to the issuer and the
// subject.
func readNamed(t testing.TB, a *accord, binding []byte, path string) named {
	t.Helper()
	var b struct {
		Custody  string
		Identity map[string]string
	}
	if err := json.Unmarshal(binding, &b); err != nil {
		t.Fatalf("the binding %s: %v", binding, err)
	}
	if b.Custody != a.refs["operator"] || len(b.Identity) != 2 || b.Identity["checker"] != a.refs["operator"] || !strings.HasPrefix(b.Identity["commitment"], "sha256:") {
		t.Fatalf("the binding's custody %q and identity %v", b.Custody, b.Identity)
	}
	fi, err := os.Stat(path)
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("the opening: %v, %v", fi, err)
	}
	opening, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	gotIssuer, gotSubject, err := setup.OpenIdentity(bytes.TrimSuffix(opening, []byte("\n")), b.Identity["commitment"])
	if err != nil || gotIssuer != bindIssuer || gotSubject != bindSubject {
		t.Fatalf("the opening %s opens %q %q, %v", opening, gotIssuer, gotSubject, err)
	}
	var op struct{ Salt string }
	if err := json.Unmarshal(opening, &op); err != nil || len(op.Salt) != 64 {
		t.Fatalf("the opening's salt %q, %v", op.Salt, err)
	}
	return named{binding, b.Custody, b.Identity, opening, op.Salt}
}

// noSecret fails the test when any of the texts holds the issuer, the subject or the salt.
func noSecret(t testing.TB, salt string, texts ...string) {
	t.Helper()
	for _, secret := range []string{bindIssuer, bindSubject, salt} {
		for _, s := range texts {
			if strings.Contains(s, secret) {
				t.Fatalf("bind printed %q", secret)
			}
		}
	}
}

// TestBindNamesWhoTheActorIs binds an actor whose key the operator holds, with the issuer and the
// subject of an identity file checked by the operator, once printing the binding and once with
// --json. Each binding's custody is the operator; its identity holds the commitment and the checker
// and nothing else; standard error, and the object, name the identity's opening, a file of mode 0600
// that opens the commitment to the issuer and the subject; and neither standard output, standard
// error nor the object holds the issuer, the subject or the salt. Each bind mints its own salt, so
// the two commitments to one identity differ. The binding founds. A second bind into the same
// directory replaces no file and prints no binding (setup-contract-17, commands-3).
func TestBindNamesWhoTheActorIs(t *testing.T) {
	t.Parallel()
	a := newAccord(t, "ann", "bob")
	identity := writeIdentity(t, t.TempDir(), "identity.json", bindIdentity)
	file := strings.TrimPrefix(a.refs["ann"], "ed25519:") + ".identity.json"
	flags := func(out string) []string {
		return []string{"--custody", a.refs["operator"], "--identity", identity, "--checker", a.refs["operator"], "--out", out}
	}

	plainOut := t.TempDir()
	plain := run(t, env(), bindArgs(a, flags(plainOut)...)...)
	plainPath := filepath.Join(plainOut, file)
	if plain.code != cli.ExitOK || plain.stderr != "opening "+plainPath+"\n" || !strings.HasSuffix(plain.stdout, "\n") || strings.Count(plain.stdout, "\n") != 1 {
		t.Fatalf("bind: %v", plain)
	}
	p := readNamed(t, a, []byte(strings.TrimSuffix(plain.stdout, "\n")), plainPath)
	noSecret(t, p.salt, plain.stdout, plain.stderr)

	jsonOut := t.TempDir()
	r := run(t, env(), append(bindArgs(a, flags(jsonOut)...), "--json")...)
	o := object(t, r)
	members(t, o, "exit", "binding", "opening")
	jsonPath := filepath.Join(jsonOut, file)
	if r.stderr != "opening "+jsonPath+"\n" {
		t.Fatalf("stderr %q, want the opening's path", r.stderr)
	}
	is(t, o, "opening", quote(jsonPath))
	j := readNamed(t, a, o["binding"], jsonPath)
	noSecret(t, j.salt, r.stdout, r.stderr)

	// Each bind mints a salt of its own: the same identity commits to two commitments.
	if p.salt == j.salt || p.identity["commitment"] == j.identity["commitment"] {
		t.Fatalf("two binds of one identity used one salt %s, or made one commitment %s", p.salt, p.identity["commitment"])
	}

	// The binding founds in the Accord's set in place of ann's.
	annBinding := filepath.Join(a.dir, "ann.named.binding")
	if err := os.WriteFile(annBinding, append(o["binding"], '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	founding := run(t, env(), "founding", "--policy", filepath.Join(a.dir, "policy.json"), "--mediator", filepath.Join(a.dir, "mediator.json"),
		"--card", filepath.Join(a.dir, "card.json"),
		"--seal", filepath.Join(a.dir, "ann.seal"), "--binding", annBinding,
		"--seal", filepath.Join(a.dir, "bob.seal"), "--binding", filepath.Join(a.dir, "bob.binding"))
	if founding.code != cli.ExitOK || strings.Contains(founding.stdout, bindIssuer) || strings.Contains(founding.stdout, bindSubject) {
		t.Fatalf("the set with the named binding: %v", founding)
	}

	if r := run(t, env(), bindArgs(a, flags(jsonOut)...)...); r.code != cli.ExitTool || r.stdout != "" || r.stderr != "error file opening\n" {
		t.Fatalf("a second bind into the same directory: %v", r)
	}
	if after, _ := os.ReadFile(jsonPath); !bytes.Equal(after, j.opening) {
		t.Fatal("a second bind replaced the opening")
	}
}

// TestBindRefusesACustodyOrAnIdentityItCannotName binds with an identity file and no checker, a checker and
// no identity file, either one given empty, or both given empty; with a custody or a checker that is
// no actor reference; with an actor that is no reference; and with no custody: each is tool error
// usage. An identity file that cannot be read, that is not JSON, or that is not one object of exactly
// a non-empty issuer and a non-empty subject the canonical form takes, is tool error file identity.
// None prints a binding or writes an opening, so a flag given empty never makes a binding that names
// no identity (setup-contract-17, commands-3).
func TestBindRefusesACustodyOrAnIdentityItCannotName(t *testing.T) {
	t.Parallel()
	a := newAccord(t, "ann", "bob")
	in := t.TempDir()
	identity := writeIdentity(t, in, "identity.json", bindIdentity)
	op := a.refs["operator"]
	const together = "usage: placket bind: --identity and --checker are given together\nerror usage\n"
	out := t.TempDir()
	for name, c := range map[string]struct {
		args   []string
		stderr string
	}{
		"an identity without a checker": {[]string{"--custody", op, "--identity", identity}, together},
		"a checker without an identity": {[]string{"--custody", op, "--checker", op}, together},
		"an empty identity alone":       {[]string{"--custody", op, "--identity", ""}, together},
		"an empty checker alone":        {[]string{"--custody", op, "--checker", ""}, together},
		"an empty identity and an empty checker": {[]string{"--custody", op, "--identity", "", "--checker", ""},
			"usage: placket bind: --checker is an actor reference\nerror usage\n"},
		"an empty identity with a checker": {[]string{"--custody", op, "--identity", "", "--checker", op}, "error file identity\n"},
		"an empty checker with an identity": {[]string{"--custody", op, "--identity", identity, "--checker", ""},
			"usage: placket bind: --checker is an actor reference\nerror usage\n"},
		"an empty custody": {[]string{"--custody", ""}, "usage: placket bind: --custody is required\nerror usage\n"},
		"no custody":       {nil, "usage: placket bind: --custody is required\nerror usage\n"},
		"a custody that is no reference": {[]string{"--custody", "ann@example.com"},
			"usage: placket bind: --custody is an actor reference\nerror usage\n"},
		"a checker that is no reference": {[]string{"--custody", op, "--identity", identity, "--checker", "ann@example.com"},
			"usage: placket bind: --checker is an actor reference\nerror usage\n"},
		"an identity file that is missing": {[]string{"--custody", op, "--identity", filepath.Join(in, "missing.json"), "--checker", op},
			"error file identity\n"},
	} {
		if r := run(t, env(), bindArgs(a, append(c.args, "--out", out)...)...); r.code != cli.ExitTool || r.stdout != "" || r.stderr != c.stderr {
			t.Errorf("%s: %v", name, r)
		}
	}
	for name, text := range map[string]string{
		"not JSON":               `issuer=https://accounts.example`,
		"a list":                 `["https://accounts.example","ann"]`,
		"no subject":             `{"issuer":"https://accounts.example"}`,
		"no issuer":              `{"subject":"ann"}`,
		"an empty issuer":        `{"issuer":"","subject":"ann"}`,
		"an empty subject":       `{"issuer":"https://accounts.example","subject":""}`,
		"a subject not a string": `{"issuer":"https://accounts.example","subject":7}`,
		"another member":         `{"issuer":"https://accounts.example","subject":"ann","email":"ann@example.com"}`,
		"a noncharacter subject": `{"issuer":"https://accounts.example","subject":"￾"}`,
		"a byte not UTF-8":       "{\"issuer\":\"https://accounts.example\",\"subject\":\"" + notUTF8 + "\"}",
	} {
		p := writeIdentity(t, in, strings.ReplaceAll(name, " ", "-")+".json", text)
		r := run(t, env(), bindArgs(a, "--custody", op, "--identity", p, "--checker", op, "--out", out)...)
		if r.code != cli.ExitTool || r.stdout != "" || r.stderr != "error file identity\n" {
			t.Errorf("an identity file holding %s: %v", name, r)
		}
	}
	climb := []string{"bind", "--key", a.key("principal"), "--actor", "../ann", "--role", "peer", "--mediator", a.refs["mediator"],
		"--until", "2099-01-01T00:00:00Z", "--policy", filepath.Join(a.dir, "policy.json"),
		"--custody", op, "--identity", identity, "--checker", op, "--out", out}
	if r := run(t, env(), climb...); r.code != cli.ExitTool || r.stdout != "" ||
		r.stderr != "usage: placket bind: --actor is an actor reference when the binding names an identity\nerror usage\n" {
		t.Errorf("an actor that is no reference: %v", r)
	}
	if l, err := os.ReadDir(out); err != nil || len(l) != 0 {
		t.Fatalf("a refused bind wrote %v, %v", l, err)
	}
	if l, err := os.ReadDir(filepath.Dir(out)); err == nil {
		for _, e := range l {
			if strings.HasSuffix(e.Name(), cli.IdentitySuffix) {
				t.Fatalf("a refused bind wrote %s beside its --out", e.Name())
			}
		}
	}
}

// TestBindLeavesNoOpeningWhenTheBindingIsNotWritten binds a named identity while standard output
// fails every write, printing the binding and with --json: each exits 3 with error file binding, and
// leaves no opening behind, so the same bind into the same directory then makes the binding.
func TestBindLeavesNoOpeningWhenTheBindingIsNotWritten(t *testing.T) {
	t.Parallel()
	a := newAccord(t, "ann", "bob")
	identity := writeIdentity(t, t.TempDir(), "identity.json", bindIdentity)
	for _, more := range [][]string{nil, {"--json"}} {
		out := t.TempDir()
		args := append(bindArgs(a, "--custody", a.refs["operator"], "--identity", identity, "--checker", a.refs["operator"], "--out", out), more...)
		if r := runBroken(t, args...); r.code != cli.ExitTool || !strings.HasSuffix(r.stderr, "error file binding\n") || strings.Contains(r.stderr, "opening ") {
			t.Fatalf("bind %v with standard output closed: %v", more, r)
		}
		if l, err := os.ReadDir(out); err != nil || len(l) != 0 {
			t.Fatalf("bind %v with standard output closed left %v, %v", more, l, err)
		}
		r := run(t, env(), args...)
		if r.code != cli.ExitOK {
			t.Fatalf("bind %v again: %v", more, r)
		}
	}
}
