// Package errtext holds one sentence of cause and fix for every code placket mcp can return and every
// code the command line prints, in one table, so the MCP tools' error text, the mediator API's
// reference and the CLI reference say the same. A row is keyed by where its code comes from: a code
// in a door reply by its member, door, rejection or error; every other code by the package whose
// Code type declares it, the command line's own codes under adapters/cli. The same spelling under two
// keys has two rows, each saying what it means there. The command line prints only the code; its
// sentence is in the CLI reference. A detail word that follows a code is named in that code's
// sentence. Two kinds of code have no row, since another text says what they mean: the verifier's
// code after error verify (spec/protocol.md, verify-1), and a judge config's code after error judge
// (docs/adr/0009-who-decided.md).
//
// It imports nothing of placket, so the references' generators read it without the adapters.
package errtext

import "sort"

// The keys of the codes in a door reply, by the reply's member.
const (
	FromDoor      = "door"
	FromRejection = "rejection"
	FromError     = "error"
)

// The keys of the other codes, by the package that declares them.
const (
	FromClient  = "adapters/client"
	FromMCP     = "adapters/mcp"
	FromState   = "adapters/state"
	FromKeyfile = "adapters/keyfile"
	FromLocal   = "adapters/local"
	FromCLI     = "adapters/cli"
	FromJournal = "adapters/journal"
)

// A Row is one code's sentence: where the code comes from, the code, and the sentence.
type Row struct {
	From, Code, Sentence string
}

type key struct{ from, code string }

var table = map[key]string{
	// The door's own codes (adapters/local.DoorCode).
	{FromDoor, "too-large"}:     "The call is longer than the door reads; send a smaller part.",
	{FromDoor, "bad-call"}:      "The call is not in the door's format, or its wait is not a whole number from 0 to 60; check the call against the mediator API.",
	{FromDoor, "bad-signature"}: "The call's signature does not verify under its caller's key; sign it with the key it names.",
	{FromDoor, "wrong-accord"}:  "The window serves another Accord than the call names; check the mediator's Accord id.",
	{FromDoor, "stale"}:         "The call's time is more than 60 seconds from the window's clock; set the clock right and call again.",
	{FromDoor, "replayed"}:      "The window has seen the call's nonce already; call again with a fresh nonce.",
	{FromDoor, "door-internal"}: "The window failed after the call passed its checks; call again, and see the window's log if it fails again.",
	{FromDoor, "judge-busy"}:    "The caller's last give is still with a judge; wait for its reply, then give again.",
	{FromDoor, "not-founded"}:   "The Accord is proposed, not founded: every member must view and accept its view first; run placket view and placket accept.",

	// The mediator's rejections (core/mediator.RejectionCode).
	{FromRejection, "not-a-member"}:       "The key is not a member of the Accord; use a key the founding set binds.",
	{FromRejection, "envelope-signature"}: "The envelope's signature does not verify under the giver's key; sign it with the giving key.",
	{FromRejection, "not-canonical"}:      "The message is not in canonical form; send its canonical bytes.",
	{FromRejection, "envelope-hash"}:      "The envelope names another message than the one sent; sign the envelope over this message's hash.",
	{FromRejection, "envelope-sequence"}:  "The envelope's seq is not above the last the mediator took from this key; give at the next seq.",
	{FromRejection, "extension-missing"}:  "The message lacks placket's extension or its role; build it as a member gives one.",
	{FromRejection, "receiver-unknown"}:   "The receiver is not a member of the Accord; give to a member's actor reference.",
	{FromRejection, "accord-mismatch"}:    "The message names another Accord than the window's; name this mediator's Accord.",
	{FromRejection, "one-part"}:           "The message must carry exactly one part; send each part on its own.",
	{FromRejection, "one-body"}:           "The part must carry exactly one body, a text, a raw body or data; send one.",
	{FromRejection, "url-unsupported"}:    "A part given by URL does not cross; send its body.",
	{FromRejection, "part-metadata"}:      "The part's kind or salt is missing or malformed; give a kind and a salt of 32 bytes.",
	{FromRejection, "answer-call"}:        "The answer call does not read, names another Accord, or is not the caller's; sign it with the answering key for this Accord.",
	{FromRejection, "no-open-question"}:   "No question of that id is open; list the open questions, or ask for the result.",
	{FromRejection, "not-an-answerer"}:    "The key may not answer or cancel that question; only its answerers answer it, and only its asker cancels it, while it has answerers.",
	{FromRejection, "answer-body"}:        "The answer's text and salt do not fit its call; send the text whose salted digest the call signs.",
	{FromRejection, "closed"}:             "The Accord is closed and takes no give or answer; found its successor and use that.",

	// The mediator's errors (core/mediator.ErrorCode).
	{FromError, "at"}:        "A time does not keep the timestamp rule; the window's clock is wrong, so check it.",
	{FromError, "internal"}:  "The mediator could not write a receipt or delivery; see the window's log and restart it.",
	{FromError, "unfounded"}: "The window's mediator is not founded; restart the window on its founding set.",
	{FromError, "journal"}:   "A reloaded receipt does not verify or names another Accord; restore the journal or close the Accord.",
	{FromError, "held"}:      "A reloaded delivery is queued by no receipt; restore the journal's held files.",
	{FromError, "question"}:  "A reloaded open question does not match the receipts; restore the journal's questions file.",
	{FromError, "closed"}:    "The Accord is closed already; nothing more can close it.",
	{FromError, "close"}:     "The journal was cut inside a close; run placket window close to finish it.",
	{FromError, "judged"}:    "An advise run names no give's receipt of this mediator, so no judgment receipt was written; this is a fault in the window, so report it.",
	{FromError, "signer"}:    "The mediator's ML-DSA-87 signer failed, so no receipt was written and nothing changed; check the signer, then call again.",

	// adapters/client.Code.
	{FromClient, "bad-config"}:         "The labels config is not in its format; fix mediators.json against api/config/mediators.json.",
	{FromClient, "label-taken"}:        "Two entries of the labels config have one label, or placket init would add a label the config holds already; give each entry its own label, or give init another --label, and with --dir an empty directory.",
	{FromClient, "mediator-collision"}: "Two entries of the labels config use one socket for two Accords, one state directory, or one Accord id with no label; give each its own socket, key or label.",
	{FromClient, "unknown-mediator"}:   "No mediator served has that name; name one by its label, or by its Accord id when it has none, as mediators lists them.",
	{FromClient, "reply"}:              "The window's reply is not what the call asked for; check the socket reaches this Accord's window.",
	{FromClient, "asked"}:              "What the window shows of the question is not the part its ask's receipt names, so nothing was signed; list the questions again.",
	{FromClient, "rand"}:               "The source of randomness failed; call again.",
	{FromClient, "envelope"}:           "The envelope could not be signed; check the key file holds a key.",
	{FromClient, "view"}:               "The key keeps no view of this Accord to accept; run placket view first.",

	// adapters/mcp.Code.
	{FromMCP, "answering-key"}: "The label's key answers questions under its Accord, and placket mcp holds proposing keys only; serve a proposing key, or start it with --allow-answering.",
	{FromMCP, "founding"}:      "The label's founding set cannot be read or does not found, or its kept acceptance is not signed by its key for this Accord; fix the founding path in the labels config, or run placket view and placket accept with its key.",
	{FromMCP, "bad-arguments"}: "The tool's arguments do not fit its input schema, or wait is above 60; send them as the schema says.",
	{FromMCP, "internal"}:      "The call failed in a way no other code names; call again, and report it if it persists.",

	// adapters/state.Code.
	{FromState, "state"}:       "A file of the state directory could not be read or written, or is not in its format; check the directory and its files.",
	{FromState, "state-actor"}: "The state directory belongs to another key; give each key its own state directory.",

	// adapters/keyfile.Code.
	{FromKeyfile, "key"}:        "The key file does not hold a key; give the path of a key placket key new made.",
	{FromKeyfile, "key-read"}:   "The key file could not be read; check its path and its owner.",
	{FromKeyfile, "key-exists"}: "A file is already at the key's path; choose another path.",
	{FromKeyfile, "key-write"}:  "The key file could not be written; check the directory.",
	{FromKeyfile, "key-mode"}:   "The key file can be read by others; make it mode 0600.",

	// adapters/local.Code.
	{FromLocal, "socket"}:      "The window could not be reached, or went away before it replied; start the window, or check the socket path.",
	{FromLocal, "reply"}:       "What the window sent is not a reply; check the socket is a placket window's.",
	{FromLocal, "socket-path"}: "The socket path is longer than the system takes; use a shorter one.",
	{FromLocal, "judge"}:       "The window's judge configs are not the ones its card lists; start it with the card's judges.",
	{FromLocal, "cursor"}:      "The window could not draw its cursors' key; start it again.",

	// The command line's own codes (adapters/cli's type code).
	{FromCLI, "usage"}:         "The command, an argument or a flag is not one it takes, a flag's value is not of its form, or a flag it needs is missing, as the line before says; run it as its usage in the CLI reference says.",
	{FromCLI, "body"}:          "A give names no body or two; give exactly one of --text and --file.",
	{FromCLI, "text"}:          "A text given on the command line, or a file read as text, is not UTF-8; give UTF-8, or give the file with --as raw.",
	{FromCLI, "data"}:          "A file given with --as data is not one JSON value in a form the canonical form takes; fix the file, or give it with --as raw.",
	{FromCLI, "terms"}:         "The terms are not one JSON object a declaration can carry, or could not be signed; fix the terms file.",
	{FromCLI, "file"}:          "A file or directory the command reads or writes could not be read or written, or is not a regular file, and the detail names which, or kept when a fetched body could not be written and was kept in kept.jsonl instead; check the path, and take a kept body from kept.jsonl.",
	{FromCLI, "until"}:         "The binding's --until is not a timestamp in whole seconds; write it as 2099-01-01T00:00:00Z is written.",
	{FromCLI, "comment"}:       "A decline has no comment, or a comment is not UTF-8; give a comment in UTF-8.",
	{FromCLI, "changed"}:       "A change has no version, an empty one, or a file that is not UTF-8; give the version with --text or --file.",
	{FromCLI, "format"}:        "The log's --format is neither json nor csv, --words and --no-words were both given, or --json was given with --format csv; give one format, and --json only with json.",
	{FromCLI, "founding"}:      "The founding set, an opening or the acceptances do not found the Accord, or the successor's set and acceptances do not found it at the close's time, and the detail names the founding code, kernel for a card of another module than this build's, or judge for judge configs that are not the card's; fix the file the detail names, or run the build the card names.",
	{FromCLI, "verify"}:        "The receipts do not verify, and the detail names the verifier's code with the file and the line, accord or card for a journal of more than one Accord or card, or superseded for a successor set that is not the one --successor-accord names, or that does not pin this log's close; restore the journal, or give the successor that supersedes this Accord under the id you accepted.",
	{FromCLI, "delivery"}:      "The --delivery file is not a delivery, or its receipt is none of the receipts; give a delivery of this journal, as get --json saved it.",
	{FromCLI, "card"}:          "The card could not be built with the judges given; check each --judge file.",
	{FromCLI, "path"}:          "The --at path is not a JSON Pointer; write it empty, or with a slash before each token.",
	{FromCLI, "internal"}:      "The command failed in a way no other code names; run it again, and report it if it persists.",
	{FromCLI, "judge"}:         "A --judge file is not a judge's config, and the detail names its code; fix the config as docs/adr/0009-who-decided.md says.",
	{FromCLI, "seal"}:          "The declaration is not one object signed by the key whose actor it names, or its opening could not be made; seal a declaration this key signed.",
	{FromCLI, "dir-not-empty"}: "The directory init would write in holds something already, and init wrote nothing; give --dir an empty or new directory.",

	// adapters/journal.Code.
	{FromJournal, "journal"}:        "A file of the journal is not what a window wrote, or could not be read or written, and the detail names the file, its line and the core's code; restore the journal, or finish a cut close with placket window close.",
	{FromJournal, "journal-locked"}: "Another window holds the journal; stop that window, or give this one another journal.",
}

// Sentence is the sentence of the code from where it comes from, and whether it has one.
func Sentence(from, code string) (string, bool) {
	s, ok := table[key{from, code}]
	return s, ok
}

// Text is a code's error text as placket mcp returns it: the code, a colon and its sentence; the code
// alone when it has none.
func Text(from, code string) string {
	if s, ok := Sentence(from, code); ok {
		return code + ": " + s
	}
	return code
}

// Rows is every row, by where its code comes from, then by code.
func Rows() []Row {
	rows := make([]Row, 0, len(table))
	for k, s := range table {
		rows = append(rows, Row{From: k.from, Code: k.code, Sentence: s})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].From != rows[j].From {
			return rows[i].From < rows[j].From
		}
		return rows[i].Code < rows[j].Code
	})
	return rows
}
