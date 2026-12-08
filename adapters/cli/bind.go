package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/orilloai/placket/adapters/keyfile"
	"github.com/orilloai/placket/adapters/local"
	"github.com/orilloai/placket/core/canonical"
	"github.com/orilloai/placket/core/setup"
	"github.com/orilloai/placket/core/signing"
)

func init() {
	commands["bind"] = bindCommand
}

// IdentitySuffix ends the name of the file of an identity's opening: <the hex of the actor
// reference>.identity.json (setup-contract-17).
const IdentitySuffix = ".identity.json"

// IdentityName is the file name of the opening of actor's identity, the hex of its reference and
// IdentitySuffix.
func IdentityName(actor string) string {
	return strings.TrimPrefix(actor, signing.ReferencePrefix) + IdentitySuffix
}

// bindCommand is `bind --key P --actor A --role r... --mediator M --until T --policy FILE --custody C
// [--identity ID --checker K [--out DIR]]`: the principal P signs a binding giving the actor the
// roles, labels such as decider, under the mediator and the policy until T, saying that C holds the
// actor's key, and prints it. FILE is the founding set's policy: bind puts it in canonical form and
// writes its typed hash into the binding's policy (setup-contract-2, commands-3). A FILE it cannot
// read, or that the canonical form refuses, is tool error file with the detail policy, and no
// binding is printed. Whether the policy lets P grant the roles is founding's to judge, not bind's.
//
// With --identity and --checker, both, the binding names the actor's identity (setup-contract-17):
// ID is a file holding the identity, one object of exactly issuer and subject, each a non-empty
// string. bind mints a salt of setup.SaltBytes fresh random bytes, writes the commitment and the
// checker into the binding's identity, and writes the identity's opening,
// {"identity":{"issuer","subject"},"salt"}, to DIR/<hex of the actor reference>.identity.json, mode
// 0600, never replacing a file there; DIR is the current directory when --out is not given. On
// standard error it prints the opening's path, never its bytes, and its --json object names the path
// under opening. No custody, a custody that is not an actor reference, one of --identity and
// --checker without the other, given empty or not, or with both an actor or a checker that is not an
// actor reference, is tool error usage. An ID that cannot be read, or that is not such an object, is
// tool error file identity; an opening that cannot be written, tool error file opening. A binding
// that cannot be written to standard output, or an object that cannot, is tool error file binding,
// and the opening written for it is removed, though part of the binding may have been written.
// Every other refusal prints no binding, and none leaves an opening.
func bindCommand(r *run, args []string) int {
	fs := newFlags("bind")
	keyPath, actor := fs.text("key"), fs.text("actor")
	med, until := fs.text("mediator"), fs.text("until")
	policyPath := fs.text("policy")
	custody := fs.text("custody")
	identityPath, checker := fs.text("identity"), fs.text("checker")
	out := fs.text("out")
	var roles many
	fs.list(&roles, "role")
	// The table makes --custody required, so every binding says who holds its actor's key
	// (setup-contract-17); the parse refuses it missing or empty.
	if !r.parse(fs, args) {
		return r.tool(codeUsage)
	}
	// A flag that is not UTF-8 is refused, never repaired into another value (parse-strict).
	if !allUTF8(append([]string{*actor, *med, *custody, *checker}, roles...)...) {
		return r.tool(codeUsage)
	}
	// Custody and a checker are actor references, as founding wants them: a binding never carries
	// other text, an email address say, in their place (setup-contract-17).
	if _, isRef := signing.ParseReference(*custody); !isRef {
		fmt.Fprintln(r.stderr, "usage: placket bind: --custody is an actor reference")
		return r.tool(codeUsage)
	}
	// Whether the binding names an identity is whether its flags were given, not whether their values
	// are empty: an empty one is refused below, never read as no identity.
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	named := set["identity"] || set["checker"]
	if named && (!set["identity"] || !set["checker"]) {
		fmt.Fprintln(r.stderr, "usage: placket bind: --identity and --checker are given together")
		return r.tool(codeUsage)
	}
	// The opening's file is named for the actor, so an actor that is no reference names no file.
	if _, isRef := signing.ParseReference(*actor); named && !isRef {
		fmt.Fprintln(r.stderr, "usage: placket bind: --actor is an actor reference when the binding names an identity")
		return r.tool(codeUsage)
	}
	if _, isRef := signing.ParseReference(*checker); named && !isRef {
		fmt.Fprintln(r.stderr, "usage: placket bind: --checker is an actor reference")
		return r.tool(codeUsage)
	}
	if t, err := time.Parse(time.RFC3339, *until); err != nil || local.Stamp(t) != *until {
		return r.tool(codeUntil)
	}
	k, err := keyfile.Read(*keyPath)
	if err != nil {
		return r.failed(err)
	}
	policy, ok := readJSON(*policyPath)
	if !ok {
		return r.tool(codeFile, "policy")
	}
	policyHash, err := canonical.TypedHash(policy)
	if err != nil {
		return r.tool(codeFile, "policy")
	}
	b := map[string]any{"actor": *actor, "principal": k.Reference(), "roles": []string(roles), "policy": policyHash,
		"mediator": *med, "until": *until, "custody": *custody}
	var opening []byte
	if named {
		issuer, subject, ok := readIdentity(*identityPath)
		if !ok {
			return r.tool(codeFile, "identity")
		}
		salt := make([]byte, setup.SaltBytes)
		if _, err := io.ReadFull(r.env.Rand, salt); err != nil {
			return r.tool(codeInternal)
		}
		commitment, o, err := setup.CommitIdentity(issuer, subject, salt)
		if err != nil {
			return r.tool(codeFile, "identity")
		}
		b["identity"] = map[string]any{"commitment": commitment, "checker": *checker}
		opening = o
	}
	sig, err := signing.Sign(canonicalJSON(b), signing.TypeBinding, k)
	if err != nil {
		return r.tool(codeInternal)
	}
	b["sig"] = sig
	signed := canonicalJSON(b)
	path := ""
	if named {
		path = filepath.Join(*out, IdentityName(*actor))
		if err := writeNew(path, append(opening, '\n')); err != nil {
			return r.tool(codeFile, "opening")
		}
		r.put("opening", path)
	}
	r.put("binding", json.RawMessage(signed))
	// The binding is delivered, or the opening written for it is removed: an opening with no binding
	// would only stop the next bind into the directory.
	written := writeLine(r.stdout, signed)
	if r.asJSON {
		written = r.printJSON(ExitOK)
	}
	if !written {
		if named {
			_ = os.Remove(path)
		}
		return r.tool(codeFile, "binding")
	}
	if named {
		fmt.Fprintln(r.stderr, "opening "+path)
	}
	return ExitOK
}

// readIdentity reads an identity file: one JSON object the canonical form takes, of exactly issuer
// and subject, both strings. Whether they are empty is CommitIdentity's to judge.
func readIdentity(path string) (issuer, subject string, ok bool) {
	c, ok := readJSON(path)
	if !ok {
		return "", "", false
	}
	var o map[string]json.RawMessage
	if json.Unmarshal(c, &o) != nil || len(o) != 2 {
		return "", "", false
	}
	if json.Unmarshal(o["issuer"], &issuer) != nil || json.Unmarshal(o["subject"], &subject) != nil {
		return "", "", false
	}
	return issuer, subject, o["issuer"] != nil && o["subject"] != nil
}
