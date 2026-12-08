package cli

import (
	"encoding/json"
	"fmt"
	"io"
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
// [--issuer I --subject S --checker K [--out DIR]]`: the principal P signs a binding giving the actor
// the roles, labels such as decider, under the mediator and the policy until T, saying that C holds
// the actor's key, and prints it. FILE is the founding set's policy: bind puts it in canonical form
// and writes its typed hash into the binding's policy (setup-contract-2, commands-3). A FILE it
// cannot read, or that the canonical form refuses, is tool error file with the detail policy, and no
// binding is printed. Whether the policy lets P grant the roles is founding's to judge, not bind's.
//
// With --issuer, --subject and --checker, all three, the binding names the actor's identity
// (setup-contract-17): bind mints a salt of setup.SaltBytes fresh random bytes, writes the commitment
// and the checker into the binding's identity, and writes the identity's opening,
// {"identity":{"issuer","subject"},"salt"}, to DIR/<hex of the actor reference>.identity.json, mode
// 0600, never replacing a file there; DIR is the current directory when --out is not given. On
// standard error it prints the opening's path, never its bytes, and its --json object names the path
// under identity. No custody, a custody that is not an actor reference, one or two of the three alone,
// an empty issuer or subject or one the canonical form refuses, or with the three an actor or a
// checker that is not an actor reference, is tool error usage; an opening that cannot be written is
// tool error file identity. Either refusal prints no binding.
func bindCommand(r *run, args []string) int {
	fs := newFlags("bind")
	keyPath, actor := fs.text("key"), fs.text("actor")
	med, until := fs.text("mediator"), fs.text("until")
	policyPath := fs.text("policy")
	custody := fs.text("custody")
	issuer, subject, checker := fs.text("issuer"), fs.text("subject"), fs.text("checker")
	out := fs.text("out")
	var roles many
	fs.list(&roles, "role")
	// The table makes --custody required, so every binding says who holds its actor's key
	// (setup-contract-17); the parse refuses it missing or empty.
	if !r.parse(fs, args) {
		return r.tool(codeUsage)
	}
	// A flag that is not UTF-8 is refused, never repaired into another value (parse-strict).
	if !allUTF8(append([]string{*actor, *med, *custody, *issuer, *subject, *checker}, roles...)...) {
		return r.tool(codeUsage)
	}
	// Custody and a checker are actor references, as founding wants them: a binding never carries
	// other text, an email address say, in their place (setup-contract-17).
	if _, isRef := signing.ParseReference(*custody); !isRef {
		fmt.Fprintln(r.stderr, "usage: placket bind: --custody is an actor reference")
		return r.tool(codeUsage)
	}
	named := *issuer != "" || *subject != "" || *checker != ""
	if named && (*issuer == "" || *subject == "" || *checker == "") {
		fmt.Fprintln(r.stderr, "usage: placket bind: --issuer, --subject and --checker are given together")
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
		salt := make([]byte, setup.SaltBytes)
		if _, err := io.ReadFull(r.env.Rand, salt); err != nil {
			return r.tool(codeInternal)
		}
		commitment, o, err := setup.CommitIdentity(*issuer, *subject, salt)
		if err != nil {
			fmt.Fprintln(r.stderr, "usage: placket bind: --issuer and --subject are text the canonical form takes")
			return r.tool(codeUsage)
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
	if named {
		path := filepath.Join(*out, IdentityName(*actor))
		if err := writeNew(path, append(opening, '\n')); err != nil {
			return r.tool(codeFile, "identity")
		}
		fmt.Fprintln(r.stderr, "identity "+path)
		r.put("identity", path)
	}
	line(r.stdout, signed)
	r.put("binding", json.RawMessage(signed))
	return ExitOK
}
