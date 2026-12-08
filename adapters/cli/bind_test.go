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

// TestBindNamesWhoTheActorIs binds an actor whose key the operator holds, with its issuer and
// subject checked by the operator, with --json. The binding's custody is the operator; its identity
// holds the commitment and the checker and nothing else; the object names the identity's opening, a
// file of mode 0600 that opens the commitment to the issuer and the subject; and standard output,
// standard error and the object hold neither the issuer, the subject nor the salt. The binding founds.
// A second bind into the same directory replaces no file and prints no binding; an issuer without a
// subject, or a subject and a checker without an issuer, is usage and writes nothing; a custody or a
// checker that is no actor reference is usage, so no other text takes their place; an actor that is no
// reference names no file, and is usage; and no --custody is usage (setup-contract-17, commands-3).
func TestBindNamesWhoTheActorIs(t *testing.T) {
	t.Parallel()
	a := newAccord(t, "ann", "bob")
	const issuer, subject = "https://accounts.example", "ann-subject-7731"
	out := t.TempDir()
	bind := func(more ...string) []string {
		return append([]string{"bind", "--key", a.key("principal"), "--actor", a.refs["ann"], "--role", "peer",
			"--mediator", a.refs["mediator"], "--until", "2099-01-01T00:00:00Z", "--policy", filepath.Join(a.dir, "policy.json")}, more...)
	}
	named := []string{"--custody", a.refs["operator"], "--issuer", issuer, "--subject", subject, "--checker", a.refs["operator"], "--out", out}
	r := run(t, env(), append(bind(named...), "--json")...)
	o := object(t, r)
	members(t, o, "exit", "binding", "identity")
	path := filepath.Join(out, strings.TrimPrefix(a.refs["ann"], "ed25519:")+".identity.json")
	if r.stderr != "identity "+path+"\n" {
		t.Fatalf("stderr %q, want the opening's path", r.stderr)
	}
	is(t, o, "identity", quote(path))
	var b struct {
		Custody  string
		Identity map[string]string
	}
	var all map[string]json.RawMessage
	if json.Unmarshal(o["binding"], &b) != nil || json.Unmarshal(o["binding"], &all) != nil {
		t.Fatalf("the binding %s", o["binding"])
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
	if err != nil || gotIssuer != issuer || gotSubject != subject {
		t.Fatalf("the opening %s opens %q %q, %v", opening, gotIssuer, gotSubject, err)
	}
	var op struct{ Salt string }
	if err := json.Unmarshal(opening, &op); err != nil || len(op.Salt) != 64 {
		t.Fatalf("the opening's salt %q, %v", op.Salt, err)
	}
	for _, secret := range []string{issuer, subject, op.Salt} {
		if strings.Contains(r.stdout, secret) || strings.Contains(r.stderr, secret) {
			t.Fatalf("bind printed %q", secret)
		}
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
	if founding.code != cli.ExitOK || strings.Contains(founding.stdout, issuer) || strings.Contains(founding.stdout, subject) {
		t.Fatalf("the set with the named binding: %v", founding)
	}

	if r := run(t, env(), bind(named...)...); r.code != cli.ExitTool || r.stdout != "" || r.stderr != "error file identity\n" {
		t.Fatalf("a second bind into the same directory: %v", r)
	}
	if after, _ := os.ReadFile(path); !bytes.Equal(after, opening) {
		t.Fatal("a second bind replaced the opening")
	}

	empty := t.TempDir()
	for name, c := range map[string]struct {
		args   []string
		stderr string
	}{
		"an issuer without a subject": {[]string{"--custody", a.refs["operator"], "--issuer", issuer, "--checker", a.refs["operator"], "--out", empty},
			"usage: placket bind: --issuer, --subject and --checker are given together\nerror usage\n"},
		"no issuer": {[]string{"--custody", a.refs["operator"], "--subject", subject, "--checker", a.refs["operator"], "--out", empty},
			"usage: placket bind: --issuer, --subject and --checker are given together\nerror usage\n"},
		"no checker": {[]string{"--custody", a.refs["operator"], "--issuer", issuer, "--subject", subject, "--out", empty},
			"usage: placket bind: --issuer, --subject and --checker are given together\nerror usage\n"},
		"an empty custody": {[]string{"--custody", "", "--out", empty}, "usage: placket bind: --custody is required\nerror usage\n"},
		"a custody that is no reference": {[]string{"--custody", "ann@example.com", "--out", empty},
			"usage: placket bind: --custody is an actor reference\nerror usage\n"},
		"a checker that is no reference": {[]string{"--custody", a.refs["operator"], "--issuer", issuer, "--subject", subject, "--checker", "ann@example.com", "--out", empty},
			"usage: placket bind: --checker is an actor reference\nerror usage\n"},
		"a noncharacter subject": {[]string{"--custody", a.refs["operator"], "--issuer", issuer, "--subject", "￾", "--checker", a.refs["operator"], "--out", empty},
			"usage: placket bind: --issuer and --subject are text the canonical form takes\nerror usage\n"},
	} {
		if r := run(t, env(), bind(c.args...)...); r.code != cli.ExitTool || r.stdout != "" || r.stderr != c.stderr {
			t.Errorf("%s: %v", name, r)
		}
	}
	climb := []string{"bind", "--key", a.key("principal"), "--actor", "../ann", "--role", "peer", "--mediator", a.refs["mediator"],
		"--until", "2099-01-01T00:00:00Z", "--policy", filepath.Join(a.dir, "policy.json"),
		"--custody", a.refs["operator"], "--issuer", issuer, "--subject", subject, "--checker", a.refs["operator"], "--out", empty}
	if r := run(t, env(), climb...); r.code != cli.ExitTool || r.stdout != "" ||
		r.stderr != "usage: placket bind: --actor is an actor reference when the binding names an identity\nerror usage\n" {
		t.Errorf("an actor that is no reference: %v", r)
	}
	if l, err := os.ReadDir(empty); err != nil || len(l) != 0 {
		t.Fatalf("a refused bind wrote %v, %v", l, err)
	}
	if l, err := os.ReadDir(filepath.Dir(empty)); err == nil {
		for _, e := range l {
			if strings.HasSuffix(e.Name(), cli.IdentitySuffix) {
				t.Fatalf("a refused bind wrote %s beside its --out", e.Name())
			}
		}
	}
	if r := run(t, env(), bind()...); r.code != cli.ExitTool || r.stdout != "" || r.stderr != "usage: placket bind: --custody is required\nerror usage\n" {
		t.Fatalf("no --custody: %v", r)
	}
}
