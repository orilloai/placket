package cli

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/orilloai/placket/adapters/keyfile"
	"github.com/orilloai/placket/core/canonical"
	"github.com/orilloai/placket/core/signing"
)

func init() { subcommands["key record"] = keyRecordCommand }

// keyRecordCommand is `key record --key F`, which prints the key record of the mediator's pair the
// key file holds, one line (signing-5): the record a founding set's mediator.keys holds, and the file
// verify, log and reconcile take as --mediator. It prints no seed.
func keyRecordCommand(r *run, args []string) int {
	fs := newFlags("key record")
	path := fs.text("key")
	if !r.parse(fs, args) {
		return r.tool(codeUsage)
	}
	p, err := keyfile.ReadPair(*path)
	if err != nil {
		return r.failed(err)
	}
	record, err := p.Record()
	if err != nil {
		return r.tool(codeFile, "key")
	}
	fmt.Fprintln(r.stdout, string(record))
	r.put("actor", p.Reference())
	r.put("keys", json.RawMessage(record))
	return ExitOK
}

// readKeyRecord reads the file of a mediator's key record, given as --mediator, and returns its
// bytes, in canonical form when the canonical form accepts them, and the reference it names when it
// reads (signing-5). A file that cannot be read is false. A record that does not read is returned as
// it is, for the verifier's row 0 to refuse with reference.
func readKeyRecord(path string) ([]byte, string, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, "", false
	}
	b = trimLF(b)
	if c, err := canonical.Form(b); err == nil {
		b = c
	}
	k, _ := signing.ReadKeys(b)
	return b, k.Reference(), true
}
