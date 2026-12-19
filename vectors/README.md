# Conformance vectors

A conformance vector states inputs and the exact results an implementation of the placket protocol must produce from them. Section 10 of `spec/protocol.md` defines what a vector is, and `spec/schema/vector.json` is its format. This directory holds the vectors, the generators that write them, the coverage list that says which requirement each one covers, the hostile set, and this file.

The vectors cover every section of the protocol: the canonical form, signing, founding with its seals, openings, views and acceptances, the door and composition, questions with their answers, deadlines and release, receipts, verifying, conformance to the Accord, reconciling and closing an Accord. The coverage list leaves no requirement and no scenario open.

## Layout

| Path | What it is |
|---|---|
| `<group>/<name>.json` | One vector. Its `vector` member is this path without `.json`. The group is the section of the protocol it tests. |
| `<group>/*.go` | The group's generator: a Go command, run from this directory as `go run ./<group>`, that writes every vector of the group and removes any it no longer writes. |
| `signatures/kit/` | What the generators share: canonical bytes of the values they build, keys, salts, hashes, signatures, receipts, founding sets and their seals, openings, views and acceptances, messages, envelopes and the vector files. It is written from the text with the Go standard library alone. |
| `go.mod` | The generators' module, `github.com/orilloai/placket/vectors`. It requires nothing: no generator can reach the core. |
| `coverage.json` | The coverage list. |
| `hostile.txt` | The hostile set: the vectors every verifier must refuse, each with its class. |
| `README.md` | This file. |

Every `.json` file here but `coverage.json` is read as a vector. A file that is not a valid vector fails the run; nothing under `vectors/` is skipped.

## Groups and the packages they test

A group's vectors test the core packages in its row. Its generator must not import any of them, nor the conformance runner (`core/conformance`), which runs every group. The `vectors-independent` check in `make ci` reads this table: a generator in a group with no row is refused, and so is a Go file outside every group's directory.

| Group | Sections of the protocol | Packages it tests |
|---|---|---|
| `canonical` | 1 | `canonical` |
| `signatures` | 2 | `signing`, `receipts` |
| `founding` | 3 | `setup`, `founding`, `composition` |
| `view` | 3 | `founding`, `composition` |
| `crossing` | 4, 5 | `composition`, `mediator` |
| `receipts` | 7, 8, 9 | `receipts`, `mediator` |
| `questions` | 6 | `mediator`, `receipts`, `answer` |
| `conform` | 8 | `conform` |
| `conform-view` | 8 | `conform` |
| `close` | 8, 13 | `mediator`, `receipts` |

The `signatures` group holds, beside `sign` and `verify-signature` vectors, `verify` vectors of a receipt's payload signature, so a fault in `receipts` shows there too.

## How a vector is written and checked

A vector's expected result never comes from the code it tests (`vectors-independent` in `docs/rules/tests.md`).

- **Codes, offsets and verdicts are written by hand** from the protocol's check tables and requirement text, in each generator's tables. The vector's `tests` line says what it tests, and opens with the requirement ids it covers.
- **Bytes, hashes and signatures are computed by the group's generator**, with the Go standard library and the kit. No generator imports any package of the core: the generators' module requires nothing, and a test of the kit (`TestGeneratorsImportNoCore`) reads the imports of every Go file here.
- **Every input an implementation could choose is given** (conformance-vectors-2): keys as seeds, salts, message ids and times. A key's seed is the SHA-256 of `placket vectors: key ` and its name, and a salt's bytes come from the SHA-256 of a label, so every run writes the same bytes.
- **Every accepted set and every accepted give is given as hex.** An accepted `found` vector gives its set as `inputHex`, its canonical bytes; every scenario's `founding` is, in canonical form, the set of an accepted `found` vector; and an accepted give gives its message as `messageHex` and its envelope as `envelopeHex`.
- **Every set is sealed, and every founder that founds one is given what it needs.** Each actor's seal salt comes from a label naming its reference. An accepted `found` vector, a `view` vector, a scenario and a `conform` vector give every opening, each a JSON value under its actor, but where the vector tests founding without them or with some; and every vector that founds gives the acceptances as a JSON value. The kit builds each member's view from the text alone, to sign its acceptance; the `view` group's generator states each view's rows and outcomes by hand, and refuses to write a vector whose view the kit builds otherwise.
- **Every hash and signature is checked independently** by `tests/test_independent.sh`, which `make ci` runs. With OpenSSL and shell tools, and no placket code, it re-computes the typed hashes, the salted digests, the seals, the actors' signatures, the acceptances' included, and both signatures of every receipt, close and key record the vectors carry, the Ed25519 one and the ML-DSA-87 one, pure ML-DSA-87 under the context `placket/0.2`. Every receipt a scenario or a `conform` vector holds, a step's copy as well as the final list's, must be read byte for byte; a `receipt` member inside a delivered part's `data` is the part's body, not a receipt. Every receipt a `verify` or `reconcile` vector holds is read too, where a verifier would stop before it: one after the receipt the vector expects to fail, and one a party kept, both its signatures; one under a key record the vector refuses, under the keys the record names or, for a key of the record that does not read, the key of that scheme of the mediator of the Accord the receipt names, from that Accord's accepted `found` vector, whose key record verified. The few that are bytes that are not JSON, or signed by a key the record does not name, are named by hand in the script, each with what must hold of it. A signature, receipt or key record a `verify`, `verify-signature` or `found` vector refuses for its signatures must have one of its signatures refused by openssl, or its Ed25519 signature accepted by openssl under a key signing-1 refuses by its bytes. One the script's own reading of its form refuses is counted as refused for its form. A receipt refused as `not-canonical`, `version` or `mediator` has that refusal derived from its bytes. Each refusal of a receipt or a key record has a positive control: every signature of the refused item that is of its length, and that the vector does not name as refused, must verify, whatever key id it names, but in the one receipt refused for its edited payload; beside a refusal of a receipt for anything but its signatures, one Ed25519 and, with OpenSSL 3.5 or later, one ML-DSA-87 signature must verify, but in a 0.1 receipt refused for its version, which holds its one Ed25519 signature, and in a receipt whose form leaves a scheme without a signature, named by hand in the script, each checked to still hold the one defect its vector's name says, and the one whose payload is not in base64 with both its signatures verified over the payload of the receipt it was made from; and an ML-DSA-87 signature refused for how it was made must verify when made that way, by another context, over the payload alone, as HashML-DSA-87, or with its one flipped bit or its hint's unused bytes put back. A receipt refused at any other row of section 8 has its signatures checked the same way, and the row itself is left to the runner. A signature in another spelling of base64 is checked as the bytes it spells. It reads every vector of the hostile set and says how each was refused, prints the `openssl` version and path, a count per group and the count of ML-DSA-87 signatures, and fails on any one that does not hold. Where a preimage is canonical bytes the vector does not hold as hex, it rebuilds them with `jq` and proves them canonical, or fails.
- **A planted fault changes no byte.** `tests/test_vectors_independent.sh`, which `make ci` runs, plants each of its faults in turn in each package a group tests, runs the group's generator in a copy of the tree, and checks that no vector byte changed and that the runner fails on the group.
- **A landed vector is never edited to match the code.** It changes only with a format note (below), when the format itself changes.

The independent check needs these tools: `openssl` (OpenSSL 3.0 or later; LibreSSL is refused), `jq`, `basenc` and `base64` (GNU coreutils), `od`, `sed`, `grep`, `awk`, `tr`, `cut` and `wc`. The ML-DSA-87 half needs OpenSSL 3.5 or later, the first to verify ML-DSA-87. `PLACKET_OPENSSL` names the `openssl` it runs, `openssl` on `PATH` when unset. With an older one it prints `ML-DSA-87: not checked`, checks the Ed25519 half alone, and allows a receipt refused for its ML-DSA-87 half alone only for the vectors it names by hand. `PLACKET_INDEPENDENT_ML_DSA=required` makes an older one a failure. `make ci` runs it with the `openssl` on `PATH`, unless `PLACKET_OPENSSL` is set. GitHub's Ubuntu runner has OpenSSL 3.0, so on GitHub, in every pull request's `ci` check and in the release job before it tags, `make ci` runs with `PLACKET_OPENSSL` naming an OpenSSL built from the release tarball `.github/openssl.sh` pins by version and SHA-256, and with `PLACKET_INDEPENDENT_ML_DSA=required`: both halves are checked, and a release whose vectors the check disagrees with is not tagged. A newer OpenSSL is a reviewed change to that pin, never fetched at build time. The check prints the `openssl` it runs first. When that `openssl`, or the library it loads, is not the pinned release, it says so next, before any failure, and again after whatever stops it: a failure may then come from that OpenSSL or the platform rather than the vectors. Build the pinned release with the same script, on Linux or macOS, and run the check, then all of `make ci`, with it. Each command runs only once the one before it passed, so a failed build never leaves the checks to an older OpenSSL already at that path:

```sh
sh .github/openssl.sh build "$HOME/.local/placket-openssl" &&
PLACKET_OPENSSL="$HOME/.local/placket-openssl/bin/openssl" PLACKET_INDEPENDENT_ML_DSA=required sh tests/test_independent.sh &&
PLACKET_OPENSSL="$HOME/.local/placket-openssl/bin/openssl" PLACKET_INDEPENDENT_ML_DSA=required make ci
```

`make ci` runs the check again among its other steps: the second command is the quicker signal. Once the release is built, run either check alone, with the `&&` at the end of its line left out.

The script checks the release tarball's SHA-256 before it builds, and installs only under the directory it is given. It needs a C compiler, `make`, `perl`, `curl`, `tar`, `sha256sum` and `nproc`:

- On Debian or Ubuntu, `build-essential` gives the compiler and `make`. On Fedora, `perl-core` gives the Perl modules OpenSSL's build reads.
- On macOS, the Command Line Tools for Xcode (`xcode-select --install`) give the compiler and `make`. `sha256sum` and `nproc`, like `basenc` and `base64`, come from GNU coreutils: install it with `brew install coreutils`, and put it first on `PATH` with `export PATH="$(brew --prefix coreutils)/libexec/gnubin:$PATH"`.

GitHub runs this check on Linux alone: its macOS job runs the Go modules' tests and no shell test. A failure on a Mac that the pinned release does not explain may come from the platform: say so in the pull request.

To write the vectors again after changing a generator: `cd vectors && for g in canonical signatures founding view crossing receipts questions conform conform-view close; do go run ./$g; done`. The planted-fault test fails when the committed vectors are not what the generators write.

## How the runner judges a vector

The runner is the Go package `core/conformance`; `make ci` runs it over this directory as the `runner-no-silent-pass` step. It takes each vector through the checks of section 10, in order, and the first that fails decides:

1. **Header.** The file is one JSON value with no repeated name at any depth, in well-formed UTF-8, that the canonical form accepts; `vector`, `spec` and `tests` are present and strings; `vector` is the file's own path. So a vector file holds no fraction, no integer outside the safe range and no noncharacter: an input that needs one is given as hex.
2. **Schema.** The whole vector, against `spec/schema/vector.json`, at every depth. The runner reads the schema itself: it refuses a schema keyword it does not implement instead of passing over it, and it checks the schema against its own accepted and refused examples before any vector.
3. **Inputs.** Each byte input given exactly once, in one of its forms, and every hex form decodes.
4. **Operation.** The runner has a handler for the vector's operation. A vector whose operation no handler runs fails; it is not skipped.
5. **Results.** The handler reports each part it compared. A part that differs fails the vector, and so does a pending part, one the handler cannot run yet, and a handler that reports no part at all.

A vector passes or fails. Nothing is skipped and nothing is pending in a green run.

## The hostile set

`hostile.txt` lists the vectors a verifier of this version must refuse (conformance-vectors-12), one a line: its class, a space and its name, as the coverage list names it. The classes are `stripped`, `altered`, `small-order`, `non-canonical` and `malformed`, each with at least one vector. Every vector it names is a `verify` vector that expects a code or a `verify-signature` vector that expects `valid` false, so a verifier passes it only by refusing it with the code and at the index it expects. Most are vectors of other requirements as well, and live in their own groups; the twelve written for the set alone are in `signatures`, beside a close in `close`. The runner fails a run whose list breaks any of this, prints the count of each class, and runs every vector the list names, as it runs every vector. Another verifier can be checked against the same set: run each vector the list names and compare its code and index.

The list is this directory's own record, as the coverage list is, and not a frozen format; it changes with the vectors it names, in the same change.

## The coverage list

`coverage.json` maps every requirement id of `spec/ids.txt`, and every scenario of `spec/protocol.md` under it, to what covers it:

```json
"canonical-4": {
  "vectors": ["canonical/duplicate-key"],
  "scenarios": {
    "a repeated name": {"vectors": ["canonical/duplicate-key"]},
    "names that differ in case": {"open": "M1"}
  }
}
```

An entry has either what covers it, or `open`, the milestone that writes its vectors (`M1`, `M2` or `M3`). What covers it is `vectors`, the names of the vectors that cover it, or `tests`, the Go tests that cover a scenario no vector operation can run, or both. A Go test is named as the directory of its package and its name, joined by a colon: `core/receipts:TestAForgedReceiptShowsAsARealOne`. An entry covered only in part also has `rest`, with `open`, the milestone that writes the rest, and `what`, one line saying what stays open, so it never reads as covered in full:

```json
"a proposal is asked about": {
  "vectors": ["questions/a-proposal-is-asked-about"],
  "rest": {"open": "M2", "what": "the question's deadline, which only a tick step shows"}
}
```

The runner prints every open entry and every entry with a `rest` on each run, and fails when:

- an id of `spec/ids.txt`, or a scenario of `spec/protocol.md`, has no entry;
- an entry names an id or a scenario the text does not have;
- an entry names a vector that is not here;
- a vector here is named by no entry;
- an entry, or its `tests` or `rest`, does not have the form above;
- no vector is found while the list names one.

`tests/test_coverage_tests.sh`, which `make ci` runs, checks the Go tests: each one the list names exists and passes in a run of its module's named tests alone, one `go test` per module, and each scenario no vector operation can run names one.

## Format notes

A change to a frozen format, the vector format included, carries a note here and in its row of `spec/frozen-formats.md`, in the same change (`format-change-noted`).

- 0.1, before release: the register gains the answer call, the door's signed call that accepts or changes an answer, which parties keep beside the delivery it came with (`spec/frozen-formats.md`). No vector holds one, and no vector changes.
- 0.1, before release: a principal per party (`spec/frozen-formats.md`). A founding set's policy lists each principal with the roles it may grant, and each binding names the typed hash of the policy it was signed for; founding gains `binding-role` and `binding-policy`, and the vector format's list of founding codes gains them too. Every group was written again: every founding set, binding and Accord id changed, and so did every scenario vector's receipts, ids and hashes that follow from them. No code, verdict, reason or step of a scenario changed.

- 0.1, before release: one host, one protocol number and 32-byte salts (`spec/frozen-formats.md`, decision record 0005). Every vector's type URIs, predicate type and crossing extension are under `https://placket.tech/`, every salt is 32 bytes, a `resolve` step's `salt` included, and every message a member gives has `role` `ROLE_USER`. Every group was written again, once: every signature, receipt, id and hash changed. The vector `signatures/registration-reserved` is gone with the reserved type, and vectors were added for a URI under the old host for each signed kind, a give in the agent's role and a card of another `spec`. No other code, verdict, reason or step changed.

- 0.1, before release: who decided, the answer call, judges and conformance (`spec/frozen-formats.md`, decision records 0009 and 0013). Every group was written again: every receipt's predicate names its decider in `by`, and every card lost `checks`. The scenario vectors' answer steps carry the signed call as `callHex`, the deliveries an answer queues carry it as `answer`, and an undeliverable step is `question` and `undeliverable`; the runner pairs an answer step's call with its `expect`. A new group, `conform`, tests `core/conform`, and `questions` tests `core/answer` too. Retired or renamed: `founding/a-check-and-maybe-without-resolve`, renamed `a-judge-and-maybe-without-resolve`; `founding/a-check-and-no-binding`, renamed `a-judge-and-no-binding`, now `judge-unknown`; `founding/term-names-a-check`, now `term-invalid`; `receipts/a-reserved-check-reason`, renamed `a-retired-check-reason`, now `statement-type`; and `questions/a-cancel`, a cancel by the decider that is now `not-an-answerer`, merged into `questions/cancel-by-asker`. Added: the judge vectors of `crossing`, the answer call's of `signatures`, `questions` and `receipts`, the judged and superseding sets of `founding`, and the `conform` group.

- 0.1, before release: the close (`spec/frozen-formats.md`, decision record 0010). A new group, `close`, tests a close in `mediator` and `receipts`: scenario vectors with a `close` step, which expects the closings it writes and the close receipt, and `verify` vectors that expect `after-close`, `close` or `verified`. A scenario's `get` step expects `close` once a closed Accord's queue is empty, and a `give` or `resolve` step the rejection `closed`. `conform/close-*.json` add the close's closings to the `conform` group. No landed vector changes.

- 0.1, before release: sealed terms (`spec/frozen-formats.md`, decision record 0006). Every founding set holds its declarations as seal entries, so every Accord id changed, and with it every scenario vector's receipts, ids and hashes; every group but `canonical` was written again. Every vector that founds gives its openings and its acceptances, and the kit gains the seal, the opening, an independent view builder and the acceptance. `found` vectors may expect `terms` `not-checked`, and `conform` vectors' `conforms` may too. A new group, `view`, holds `view` vectors, filed under section 3. Added: the seal, opening and acceptance vectors of `founding` (row 4a and rows 18 to 21, and founding without the openings), the acceptance vectors of `signatures`, and the `conform` vectors of a verifier with no opening or some. No code, verdict, reason or step of an existing vector changed.

- 0.1, before release: a member's view check (`spec/frozen-formats.md`, decision record 0013). A `conform` vector may give `view`, one member's view as a JSON value, with its founding set; it then expects `viewed`, the number of receipts read against the view, when the receipts conform, and may expect the codes `acceptance-view`, at index -1, and `view-conformance`. A new group, `conform-view`, holds those vectors and tests `core/conform`, filed under section 8; each gives the sealed set with no opening, and its generator states by hand every row of a view its vectors read. No landed vector changes.

- 0.1, before release: a receipt's payload is its canonical bytes (`spec/frozen-formats.md`, decision record 0013). A receipt whose payload the canonical form accepts but would write otherwise fails `verify` with `not-canonical` at section 8's row 1. New `verify` vectors: `receipts/a-payload-with-a-space-added`, `a-payload-with-its-members-reordered` and `a-payload-with-seq-written-1-0`, and `close/a-close-payload-with-a-space-added`, each signed by the mediator over the rewritten bytes and expecting `not-canonical`; and `receipts/an-envelope-written-another-way`, a receipt given as `receiptText` with its envelope's members in another order and with spaces, which verifies. No landed vector changes.

- 0.2, before release: two signatures on every receipt (`spec/frozen-formats.md`, decision record 0020). Every group was written again: every type URI, predicate type, crossing extension and `spec` is at `0.2`, every founding set's `mediator` holds its key record, signed by both keys of the mediator's pair, and every receipt and close carries the mediator's Ed25519 and ML-DSA-87 signatures over the same bytes and the predicate's `algorithms`, so every Accord id, receipt, id and hash changed. A key's ML-DSA-87 seed is HKDF-SHA-256 of its Ed25519 seed, with no salt and the info `placket ml-dsa-87 seed`, as the command line derives a mediator's from its key file, and the kit signs ML-DSA-87 in its deterministic variant, so every run writes the same bytes. A `scenario` vector gives the mediator's ML-DSA-87 seed in `mlDsaKeys`; a `verify`, `reconcile` and `conform` vector gives the key record as `mediatorKeys` in place of `reference`; and the runner compares a receipt by its payload type and payload and verifies its signatures without comparing them. Retired: `receipts/two-signatures`, since two signatures are now the rule, replaced by `receipts/an-ed25519-signature-twice`, a third entry that repeats the Ed25519 one. Changed in what it tests: `founding/a-card-of-another-spec`, whose card's `spec` is now `0.1`. Added: the key record vectors of `founding` (either key changes the id, and row 2a's `mediator-keys`), the signature vectors of `signatures` (a receipt short of either signature, an ML-DSA-87 signature made another way, the reserved slot, and a key record that does not read), `receipts/a-receipt-of-version-0-1` and `close/a-close-of-version-0-1` (`version`), and `close/a-close-without-its-ml-dsa-signature` and `a-close-without-its-ed25519-signature`. No other code, verdict, reason or step changed. The independent check recomputes the Ed25519 signatures; the ML-DSA-87 ones need an OpenSSL that verifies ML-DSA-87, and come with the regenerated vector set of protocol 0.2.

- 0.2, before release: identity and custody in bindings (`spec/frozen-formats.md`, decision record 0021). Every binding gains `custody`; in the ask-and-log Accord the operator holds the proposer's and the decider's keys and the principal the applier's, and the decider's binding names its identity as a commitment checked by the operator, while every other set's bindings say the principal holds each key. Every founding set, Accord id, receipt, id and hash changed, and every group but `canonical` was written again. Added: `founding/binding-without-custody`, `binding-custody-not-a-reference`, `identity-in-the-clear`, `identity-also-in-the-clear`, `identity-commitment-not-a-hash` and `identity-without-checker`, each `invalid-shape`, and `conform/a-receipt-under-another-principal`, `accord`. No code, verdict, reason or step of a landed vector changed, and the vector format did not change.

- 0.2, before release: a judge's call has its own receipt (`spec/frozen-formats.md`, decision record 0022). A give step's `judge`, one judgment, became `judges`, the calls of its decide judges in the order asked, each a `name` and a `verdict`, `pass`, `block` or `none`, and its outcome gains `judgments`, the judgment receipts written before its own; a new step, `advise`, gives the advise calls for a give's receipt and expects the judgment receipts written. The judged scenario vectors were written again: `crossing/judge-pass` and `judge-block` each gain jev's judgment receipt before the give's, whose `seq` is 2, and `judge-one-side`, `judges-differ`, `judge-advise` and `judge-beside-a-want` carry their call in `judges` and write no judgment receipt. No other vector changed: the `conform` and `conform-view` vectors that name a judge give the same receipts. Added: `founding/stacked`, the set of the stacked judges; `crossing/judge-none`, `two-decide-judges-the-first-says-none`, `a-call-after-the-judge-that-decided`, `an-advise-judge-after-the-receipt` and `a-judged-give-and-its-advise-step`; `questions/an-accord-whose-card-lists-no-judge`; `close/an-advise-judge-after-the-close`, `a-close-after-a-judged-give` and `an-unfetched-judgment-receipt`; `receipts/a-judgment-receipt`, `a-judgment-receipt-with-reason-ok`, `a-judgment-receipt-that-escalates`, `a-judgment-receipt-by-the-terms`, `a-crossing-receipt-with-verdict-none`, `a-crossing-receipt-with-reason-decide`, `a-judgment-receipt-of-another-members-envelope`, `an-advise-receipt-between-an-ask-and-its-closing` and `a-judgment-receipt-is-no-echo`; `conform/a-judgment-receipt-of-a-judge-that-advises`, `a-judgment-receipt-under-terms-with-no-judge`, `judgment-receipts-that-conform`, `a-body-under-a-judged-pass` and `a-body-under-a-judgment-receipt`; and `conform-view/a-judgment-receipt-the-row-lists` and `a-judgment-receipt-under-a-use-the-row-does-not-grant`.

- 0.2, before release: the hostile set (`spec/frozen-formats.md`). A new list, `hostile.txt`, names 53 vectors a verifier must refuse, in five classes (conformance-vectors-12). Added to `signatures`: `receipt-with-no-signature`, `receipt-under-a-key-record-without-its-ed25519-signature`, `receipt-ed25519-signature-with-one-bit-flipped`, `receipt-ml-dsa-signature-with-one-bit-flipped`, `receipt-under-a-key-record-of-a-small-order-key`, `receipt-under-a-key-record-of-a-non-canonical-key`, `receipt-ml-dsa-signature-with-a-hint-not-in-its-one-encoding`, `receipt-ml-dsa-signature-by-the-pre-hash-variant`, `receipt-ed25519-signature-in-another-base64-spelling`, `receipt-ml-dsa-signature-of-4626-bytes`, `receipt-ml-dsa-keyid-in-uppercase` and `receipt-under-a-key-record-of-a-short-ml-dsa-key`; and to `close`, `a-close-with-its-ml-dsa-signature-one-bit-flipped`. Each is a `verify` vector that expects `signature` or `reference`. The two key records of the identity point carry Ed25519 signatures the bare equation of signing-2 accepts, so only signing-1's check of the key refuses them, and `small-order-key`, a landed vector of signing-1, carries a new signature of the same kind under its key of order 8. Every group was written again for 0.2. Three other landed vectors of `receipts` are signed again over their own bytes, so that the defect each names is all that is refused: `a-mediator-that-is-not-a-reference` and `a-reconciling-mediator-that-is-not-a-reference`, whose key record both the mediator's keys now sign with its actor the word `mediator`, and `payload-bytes-not-canonical`, whose receipt both keys now sign over the payload that repeats a name. No other landed vector changed; the vector format did not change. The independent check now recomputes the ML-DSA-87 signatures too, with OpenSSL 3.5 or later.

The vector format is at version 0.2 as written. The coverage list is this directory's own record, not a frozen format; its `tests` and `rest` members were added with the first vectors.

## Known limits

- `vectors-independent` reads import paths as written. A generator that reaches a tested package through another package it may import is not seen; the generators' module, which requires nothing, the kit's import test and the planted-fault run cover that.
- The planted-fault run plants the faults listed in `tests/test_vectors_independent.sh`, at least one per package a group tests, two in the mediator, one in a give and one in an answer, and one in composition's view rows, written against the package's code as it is. A fault whose text the code no longer holds fails the run rather than passing, and is rewritten with the code.
- The independent check proves a rebuilt preimage canonical only when it is printable ASCII with no escape. Every preimage the vectors rebuild is; one that is not fails the check and must be given as hex.
