# placket

placket sits at the handoff between agents, people and tools. Clear cases pass, the rest go to the person who answers for them, and every decision leaves a signed receipt that others can verify.

[placket.tech](https://placket.tech) says what it is for and how it works.

**For AI agents:** https://placket.tech/agents.md is a brief for an agent assessing placket for its person. An agent working on placket's own code reads [`AGENTS.md`](AGENTS.md) instead.

## Install

Placket is one binary, for Linux and macOS on amd64 and arm64. Any one of these installs it:

- **Homebrew**, on macOS or Linux: `brew install --cask orilloai/tap/placket`. Homebrew checks each archive against the SHA-256 the cask names, which the tap takes from the release only after checking the signature on its `checksums.txt`; at install, Homebrew itself checks neither the signature nor the provenance.
- **The install script**. Needs `cosign` (`brew install cosign`). The script checks the release's signature before it installs anything:

  ```sh
  curl -fsSL https://github.com/orilloai/placket/releases/latest/download/install.sh | sh
  ```

  Without `cosign` on `PATH` it installs nothing, unless `PLACKET_INSTALL_UNSIGNED=1` tells it to go on without the signature; then, unless `gh` verified the archive's provenance, it ends by saying the binary's origin was not checked. It also checks the archive's SHA-256 against its line in `checksums.txt`, and the archive's provenance with `gh` when `gh` is installed and signed in, and puts `placket` in `~/.local/bin`.
- **Claude Code**, through placket's plugin, whose skills install placket with your yes, set it up with you, and suggest where it could gate what your agents do: `/plugin marketplace add orilloai/placket`, then `/plugin install placket@placket`, then ask for `placket-setup`. Any other agent that reads `SKILL.md` files takes the same skills, as [`skills/README.md`](skills/README.md) says.

To check the install script before it runs, or to install by hand, see [Other ways to install](#other-ways-to-install).

## Quickstart

Each of placket's three uses starts with one `placket init`, which founds its example Accord for you alone and prints every command that comes next. Each guide takes it from there to a receipt you verify, with no judge's key. All three use Claude Code as the agent.

1. **Approve before apply**, the one to start with: an agent proposes the text of a file, you accept, change or decline it, and an applier writes only what you accepted. `placket init approve`, then [`docs/guides/approve.md`](docs/guides/approve.md). As `init` sets it up, every key is in your own account, so the gate records and checks each decision but does not hold against an agent that can run commands as you; for that, the agent runs in an account of its own, as [the guide says](docs/guides/approve.md#what-this-setup-does-not-stop).
2. **An out-gate on a merge**: an agent proposes a merge on GitHub, you answer it, and an applier merges only what you accepted, at the head commit you accepted. `placket init merge`, then [`docs/guides/merge.md`](docs/guides/merge.md).
3. **Handoffs between agents**: a planner hands a plan to a coder, and the coder its work to a reviewer, across two Accords, each with a window of its own and both under one mediator key, each handoff with a receipt. `placket init handoff`, then [`docs/guides/handoff.md`](docs/guides/handoff.md).

### With no agent

Two results need no agent and no key, only a clone of this repository.

**Verify a journal.** The demo's journal of one run is committed under `scripts/demo/`. Verify it against the id of the Accord the demo founded, written out here; the id you verify a journal of your own against comes from your own record of its founding, such as the `accord <id>` line `placket founding` printed, never from the journal you are checking:

```
go build -o placket ./cmd/placket
./placket verify --accord sha256:6ab698e496d5b94f3ee13a52f9c5736de093591d1e73a591fbbc44da026b337e --receipts scripts/demo/journal --founding scripts/demo/founding.json
```

With `placket` installed, skip the build and run `placket verify` with the same flags. It prints each receipt's statement, then its report, which includes `valid: 13 receipts signed by mediator ...`. [Run the demo](#run-the-demo) says what it checks.

**Rehearse a merge gate.** [`patterns/github-merge/`](patterns/github-merge/README.md) runs an agent's merges through placket against a stand-in for GitHub's `gh`, with no repository and no account. It needs `placket` and `jq` on `PATH`, and writes its keys into the directory it runs in, so run it from an empty one:

```sh
here=$PWD && cd "$(mktemp -d)" && sh "$here/patterns/github-merge/pattern.sh"
```

It prints what `patterns/github-merge/expected.txt` holds. Among its lines is `applier: refused pr 8 head-moved`: a push moved pull request 8's head after the applier read it, and GitHub refused the merge, since the applier asks it to merge only the head commit that was accepted.

## What it does

Placket mediates content crossing between parties, and records what crossed in receipts anyone can verify.

It sits at a handoff between parties that do not fully trust each other: agents, people, tools. Each party declares, and signs, the terms under which a part may cross to the other. For every part offered, placket decides whether it passes, is blocked, or must be asked about: then a named person, holding the role the terms name, accepts it, changes it or declines it. Placket signs a receipt for every decision, with Ed25519 and with ML-DSA-87 over the same bytes, chained per pair of parties, and a third party verifies the receipts with the mediator's two public keys alone.

Each part crosses as an [A2A 1.0](https://a2a-protocol.org) message carrying placket's crossing extension, `https://placket.tech/crossing/0.2` ([crossing-1](spec/protocol.md#crossing-1-the-crossing-message)). In 0.1 a party reaches the mediator through placket's own door, a signed call on a local socket, or through the MCP tools `placket mcp` serves.

The first job is ask and log: one system proposes, another applies, and a named person is asked about every proposal. An accepted proposal is released to the applier exactly as it was sent; a changed one is released as the person's version and returned to the proposer; a declined one releases nothing. The deliverable is the signed log of what was asked, answered and released.

## Other ways to install

The install script is the one [`docs/release.md`, "Install in one line"](docs/release.md#install-in-one-line) describes.

`curl | sh` runs the script before anything checks it. To check the script itself first, against the release's signed `checksums.txt`, in a new directory, stopping at the first step that fails:

```sh
dir=$(mktemp -d) && cd "$dir" &&
base=https://github.com/orilloai/placket/releases/latest/download &&
curl -fsSLO "$base/install.sh" -O "$base/checksums.txt" -O "$base/checksums.txt.sigstore.json" &&
cosign verify-blob --bundle checksums.txt.sigstore.json \
  --certificate-identity https://github.com/orilloai/placket/.github/workflows/release.yml@refs/heads/main \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com checksums.txt &&
grep ' install.sh$' checksums.txt | shasum -a 256 -c &&
sh install.sh
```

Or by hand:

1. Download the release archive for your platform, `placket_<version>_<os>_<arch>.tar.gz`, from the release's page, with `checksums.txt` and its signature beside it.
2. Check it, as [`docs/release.md`, "For users"](docs/release.md#for-users) says: the signature, the checksum and the provenance.
3. Unpack it, and put `placket` on your `PATH`:

   ```sh
   tar -xzf placket_0.1.0_linux_amd64.tar.gz placket
   mkdir -p ~/.local/bin && mv placket ~/.local/bin/
   placket version
   ```

The command line installs from the release, in one of the ways above. A versioned `go install` of it is not supported in 0.1.

## Use the core from Go

The core is a Go module of its own, `github.com/orilloai/placket/core`, with no dependency, tagged `core/vX.Y.Z`. A Go project requires it at a tag:

```sh
go get github.com/orilloai/placket/core@v0.2.0
```

Its packages outside `internal/`, which `core/README.md` lists, are its API, and what it promises is "0.x, may change": a later 0.x version may change or remove an exported name, and `CHANGELOG.md` says which. The root module's packages, under `adapters/` and `cmd/`, are not a supported Go API.

This program verifies a mediator's receipts with the mediator's key record alone, its two public keys signed by both. It reads, on standard input, a JSON object whose `mediatorKeys` is the mediator's key record and whose `receipts` lists `{"receipt": ...}` in the order the mediator wrote them, as a receipts vector does, such as `vectors/receipts/a-chain-verifies.json`:

```go
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/orilloai/placket/core/canonical"
	"github.com/orilloai/placket/core/receipts"
)

// maxInput is the most the program reads of standard input.
const maxInput = 16 << 20

func main() {
	input, err := io.ReadAll(io.LimitReader(os.Stdin, maxInput+1))
	if err != nil || len(input) > maxInput {
		refuse("standard input cannot be read, or holds more than 16 MiB")
	}
	// The canonical form refuses a repeated name, bytes after the value and anything else placket's
	// parsing refuses, so the program reads the input as every other reader of it does.
	if _, err := canonical.Form(input); err != nil {
		refuse(err.Error())
	}
	// Members are taken by their exact names: a struct field would also match a name in another case.
	var in map[string]json.RawMessage
	var entries []map[string]json.RawMessage
	if json.Unmarshal(input, &in) != nil || json.Unmarshal(in["receipts"], &entries) != nil || entries == nil {
		refuse("the input is not a JSON object of mediatorKeys and receipts")
	}
	keys, err := canonical.Form(in["mediatorKeys"])
	if err != nil {
		refuse("the mediator's key record is not JSON the canonical form accepts")
	}
	list := make([][]byte, len(entries))
	for i, e := range entries {
		list[i] = e["receipt"]
	}
	verified, err := receipts.Verify(keys, list)
	if err != nil {
		fmt.Fprintln(os.Stderr, "not verified:", err)
		os.Exit(1)
	}
	fmt.Println("verified:", len(verified))
}

func refuse(why string) {
	fmt.Fprintln(os.Stderr, "error input:", why)
	os.Exit(1)
}
```

Fed that vector, it prints `verified: 3`. Change one character of a receipt's signature and it exits 1, naming the first receipt that fails. It refuses an input the canonical form refuses, such as one with a repeated name or bytes after the object, and verifies nothing.

`verified` means only that the receipts hold under the reference the program was given. Anyone can make a key, sign receipts with it, and put its reference beside them, so an input that agrees with itself does not show who the mediator was. Take the reference from your own trusted record of the mediator, obtained apart from the receipts you check, as the [threat model](docs/security/threat-model.md) and [verify](docs/verify.md) say. The example reads both from one input only to stay short.

## What a receipt claims

Each receipt states one decision about one part, under one Accord: the part's salted digest and kind, the two keys, the Accord, the card that names the decision module, and a time. Whoever holds the body and its salt can show that a part is the one judged. `placket show` prints, for each receipt, the line of what it claims, and `placket verify` prints the claim of a verified journal:

- A pass: `claim: the mediator judged this part under the Accord's terms and queued it for the receiver.`
- A block: `claim: the mediator refused this part for the reason shown. Nothing was queued.`
- An ask: `claim: the mediator held this part and asked the roles its terms name. This receipt delivered nothing.`
- An accepted or changed answer: `claim: a key holding the answering role answered. The part named here was judged and queued for the receiver this receipt names.`
- An answer or a changed version that was refused: `claim: a key holding the answering role answered. The part named here was refused for the reason shown.`
- A decline or a cancel: `claim: the question closed without a yes. The receipt names the first holder of the answering role.`
- A timeout or an undeliverable question: `claim: nobody answered. The question closed for the reason shown.`
- A verified journal whose every decision was checked against the terms: `claim: each receipt is this mediator's signed decision about one part under this Accord's terms.`
- The same, for a journal that holds a judgment receipt: `claim: each crossing and resolution receipt is this mediator's signed decision about one part under this Accord's terms, and each judgment receipt its signed report of what it took a judge to say.`
- A verified journal whose decisions were not all checked against the terms, or that does not conform: `claim: each receipt and close is signed by this mediator.`

Every claim line is followed by the scope line, which says what no receipt claims:

`not claimed: what any party did with a part after it crossed; anything that did not go through this mediator; reworded or derived content; who was at a key.`

A receipt also does not show that the mediator is honest, or that its clock is true. In this version the window is one process on one machine, run by one party to the Accord: a receipt from it proves less to the other parties than a receipt from a mediator nobody in the Accord runs, and what they still hold is their own kept receipts and parts, which `placket reconcile` checks against any journal they are shown.

## Run the demo

`make demo` runs the worked example, `scripts/demo.sh`, with Go 1.27 on Linux or macOS: it builds the `placket` binary, makes the keys of a mediator, an operator, a principal and three parties (a proposer, an applier and a decider), signs their terms and bindings, seals each party's terms, founds the Accord from the seals, and starts a window, to which each party consents by accepting its own view. Then the proposer asks three proposals and waits on each; the decider accepts the first, changes the second with a comment, and declines the third with a comment, each from its own commands; the applier fetches what was released. The proposer leaves a fourth proposal open and is refused when it tries to answer it itself, and gives a part of a kind no term names, which is blocked. The window is killed and started again: the open proposal is closed as undeliverable, and the applier fetches the changed version it had not fetched yet. Last, a third party verifies the journal with the terms sealed, the operator verifies it again with every opening, each party checks its own receipts against the view it accepted, a third party reconciles each party's records with it and exports the log, four rows; then changes one character of a receipt's signature, and verification fails. `sh scripts/demo.sh DIR` keeps everything it made in `DIR`.

The journal of one run is committed under `scripts/demo/`, with the founding set, its `acceptances.json`, the mediator's public reference and, for the demo only, every party's opening, and no key. Anyone can verify it, as [With no agent](#with-no-agent) does. Given only the Accord's id, its founding set and the acceptances beside it, it checks what every party signed: that every receipt is the mediator's and names this Accord, its card and its members, and that every member accepted its view. The terms behind each seal stay sealed, so it prints `valid: 13 receipts signed by mediator ...` and `terms: not checked: the declarations are sealed; with every member's opening, --open checks them`, and the journal's `answers.jsonl` shows each answer witnessed by the key that signed it. With every opening, as in a dispute, it checks each seal, each view and every decision:

```
./placket verify --accord sha256:6ab698e496d5b94f3ee13a52f9c5736de093591d1e73a591fbbc44da026b337e --receipts scripts/demo/journal --founding scripts/demo/founding.json $(for o in scripts/demo/openings/*; do printf ' --open %s' "$o"; done)
```

It prints `terms: checked: every seal opens, and every view is the one its member accepted` and `conforms: every decision is one this Accord let its decider make`.

A party also checks its own receipts against the view it accepted, with no other party's terms: every give it sends or receives, and the closing and release of every question it asked or received, against the row of its view that names it. In the demo each party runs, with the view `placket view` kept in its state directory:

```
placket verify --accord "$accord" --receipts journal --founding founding.json --view "proposer.key.state/${accord#sha256:}/view.json"
```

It prints one line per receipt of the party's own, such as `view of <key>: receipts.jsonl line 1 receipt <id> matches give proposal to <key>: ask`, and then `view of <key>: every receipt of its own, 13, matches the view it accepted`. A receipt that does not match exits 1 and names its line; a view that is not the one the party accepted is `error founding acceptance-view`. It does not read the closings a party signs as an answerer on questions it neither asked nor received, nor crossings between two other parties. A view holds its party's own seal salt, the one its seal in the founding set is made with, so a party that hands its view over, to a verifier or anyone else, discloses its seal salt with it: whoever holds the salt can test a guess at that party's declaration against its seal.

## Found an Accord

An Accord is founded from five kinds of file: the policy, the mediator, the card, and each party's sealed declaration and binding. Each party seals its own declaration: the founding set holds the seal, and the opening, which holds the terms, goes to whoever runs the window and to no other party. Then each party is shown its own view of the Accord, what will cross for it, and signs it; the Accord is founded when every party has. For one person who holds every key, `placket init` does all of this in one command (Quickstart). Between parties who each hold their own, these are the steps, the demo's, from `scripts/demo.sh`:

```
# Keys: the mediator, its operator, the principal who binds the parties, and each party.
for k in mediator operator principal proposer applier decider; do
	placket key new --out "$k.key" >"$k.ref"
done
# Each party's terms: the proposer's proposal to the applier is asked of the decider, and each says
# what it gives and gets.
cat >proposer.terms <<'T'
{"terms":[
 {"stance":"maybe","dir":"give","with":["role:applier"],"select":{"kind":["proposal"]},"resolve":{"to":["role:decider"],"timeout":3600}},
 {"stance":"want","dir":"get","with":["role:decider"],"select":{"kind":["answer","changed-version","comment"]}}]}
T
cat >applier.terms <<'T'
{"terms":[
 {"stance":"want","dir":"get","with":["role:proposer"],"select":{"kind":["proposal"]}},
 {"stance":"want","dir":"get","with":["role:decider"],"select":{"kind":["changed-version"]}}]}
T
cat >decider.terms <<'T'
{"terms":[
 {"stance":"want","dir":"give","with":["role:proposer"],"select":{"kind":["answer","changed-version","comment"]}},
 {"stance":"want","dir":"give","with":["role:applier"],"select":{"kind":["changed-version"]}}]}
T
# The policy: the roles that must be held, and each principal with the roles it may grant. Here one
# principal stands behind all three parties.
echo "{\"roles\":[\"proposer\",\"applier\",\"decider\"],\"principals\":[{\"principal\":\"$(cat principal.ref)\",\"roles\":[\"proposer\",\"applier\",\"decider\"]}]}" >policy.json
# Each party signs its terms and seals them; the opening goes to the window's operator alone. Its
# principal binds it to its role under this mediator and this policy.
mkdir -p openings
for a in proposer applier decider; do
	placket declare --key "$a.key" --terms "$a.terms" >"$a.declaration"
	placket seal --key "$a.key" --declaration "$a.declaration" --out openings >"$a.seal"
	placket bind --key principal.key --actor "$(cat "$a.ref")" --role "$a" --mediator "$(cat mediator.ref)" --until 2099-01-01T00:00:00Z \
		--policy policy.json --custody "$(cat principal.ref)" >"$a.binding"
done
echo "{\"actor\":\"$(cat mediator.ref)\",\"keys\":$(placket key record --key mediator.key),\"operator\":\"$(cat operator.ref)\",\"runs\":\"process\"}" >mediator.json
# The card names the decision module this binary runs.
placket card --default >card.json
placket founding --policy policy.json --mediator mediator.json --card card.json \
	--seal proposer.seal --seal applier.seal --seal decider.seal \
	--binding proposer.binding --binding applier.binding --binding decider.binding >founding.json 2>founding.out
placket window --key mediator.key --founding founding.json --openings openings --socket /tmp/plk.s --journal journal &
# The Accord is proposed: each party views its own view and accepts it. The last acceptance founds
# it, and the window writes acceptances.json beside founding.json.
for a in proposer applier decider; do
	placket view --key "$a.key" --socket /tmp/plk.s --accord "$(sed -n 's/^accord //p' founding.out)"
	placket accept --key "$a.key" --socket /tmp/plk.s --accord "$(sed -n 's/^accord //p' founding.out)"
done
```

Each party's binding is signed by that party's own principal, under the policy it names by hash, and gives only roles the policy lets that principal grant. One principal may stand behind every party, as here, or each side may have its own, as in the guarded-export pattern (`patterns/guarded-export/`); `verify --founding` names each member's roles and principal.

`placket card --default` prints the binary's own card on standard output, and on standard error its card hash and `module <version> <hash>`. The hash is taken from the source of the decision module, `core/composition/composition.go`, that the binary was built from, so a binary with another module prints another card (`docs/adr/0007-the-card-and-the-kernel-hash.md`). Never copy a card from another build:

- `placket founding` founds under any card that reads, since whoever founds an Accord need not run its window, but prints `module <version> <hash> is not this build's decision module, <version> <hash>` when the card is not its own.
- `placket window` refuses to run an Accord whose card names another module: it prints that line and `error founding kernel`, and starts nothing. After an upgrade that changes the module, found the Accord again with the new binary's card; the old journal still verifies.
- `placket verify --founding` prints that line after the module line, still verifies, and says that conformance was not checked, since this build cannot decide again as another module would.

The first receipt of the committed demo journal, line 1 of `scripts/demo/journal/receipts.jsonl`, is `seq` 1 of the proposer's chain to the applier, the first proposal's ask:

```
{"payload":"eyJfdHlwZSI6Imh0dHBzOi8vaW4tdG90by5pby9TdGF0ZW1lbnQvdjEiLCJwcmVkaWNhdGUiOnsiYWNjb3JkIjoic2hhMjU2OjZhYjY5OGU0OTZkNWI5NGYzZWUxM2E1MmY5YzU3MzZkZTA5MzU5MWQxZTczYTU5MWZiYmM0NGRhMDI2YjMzN2UiLCJhbGdvcml0aG1zIjpbImVkMjU1MTkiLCJtbC1kc2EtODciXSwiYXQiOiIyMDI2LTEyLTA3VDIzOjQxOjUxWiIsImJ5IjoidGVybXMiLCJjYXJkIjoic2hhMjU2OjAyMjQ5ZmE0Y2FmYmJlMjkyNjUwMjg5NGZjN2E4NmEzYmMyZmQ0NzNlOWU4YTM1N2JmYzYzNmJkMTUzNjEwOTAiLCJlbnZlbG9wZSI6eyJoYXNoIjoic2hhMjU2OmFmYWY5YjViODRmYmJhMTYwNzk2ZmZmNGQwMzgzNGJlNDE3Nzk0YWQzZDVkNTUwZTFmZjRlYzkzNTQ2NTE2YjQiLCJzZW5kZXIiOiJlZDI1NTE5OjQyZWM4NTAyZGI5ZjUxMTllOTMzZWNhODdkMGE3YTY0MjJhZGUzM2ZiNzZlZGViMGYyMjViMDJjYTJkNThmZWIiLCJzZXEiOjF9LCJmcm9tIjoiZWQyNTUxOTo0MmVjODUwMmRiOWY1MTE5ZTkzM2VjYTg3ZDBhN2E2NDIyYWRlMzNmYjc2ZWRlYjBmMjI1YjAyY2EyZDU4ZmViIiwia2luZCI6ImNyb3NzaW5nIiwibWVkaWF0b3IiOiJlZDI1NTE5OjY5MTllZTJiOTI0ZmU5ODg5MjRmNjYwODhkNTYxZWEzNWY2Y2Y1MTE2ZDNhMDY3NTJmNGVhZjAxZjkzMmM5ZWIiLCJyZWFzb24iOiJtYXliZSIsInNlcSI6MSwidG8iOiJlZDI1NTE5OjBlNDA2ZDdmMjYzMzdkNGRmZTU5NzFmYzQ0YWRjYWQ0NzEzOWU2MmYwNzY5YTE3NWY1ZDM3MWQxYzIwNDUzYWIiLCJ2ZXJkaWN0IjoiZXNjYWxhdGUifSwicHJlZGljYXRlVHlwZSI6Imh0dHBzOi8vcGxhY2tldC50ZWNoL3JlY2VpcHQvMC4yIiwic3ViamVjdCI6W3siZGlnZXN0Ijp7InNhbHRlZC1zaGEyNTYiOiIzNjU1M2NmZTAxNjMwODI0MGQ0MjE4NThmZGFjOGQ4MjRiNDdjOWYxM2ZjZTk1N2JjZDY1NmMzY2ExMTljYjVkIn0sIm5hbWUiOiJwcm9wb3NhbCJ9XX0=","payloadType":"application/vnd.in-toto+json","signatures":[{"keyid":"ed25519:6919ee2b924fe988924f66088d561ea35f6cf5116d3a06752f4eaf01f932c9eb","sig":"jR/Y5J1teHrT4ZUFZJi54CbZ0NuKqRsRByxnciRZOBn/kTSrsC6LDV/Qa5JIdMKfAggGWpCZ74ZW7NzC5ZbQDw=="},{"keyid":"ml-dsa-87:5becc5d4d825d76bf9b2f49499508003352107305b5592dc7ec27fb3bb675257","sig":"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"}]}
```

and `placket show --receipt` prints, on standard error, then on standard output:

```
not verified
ask maybe proposal 2026-12-07T23:41:51Z
from ed25519:42ec8502db9f5119e933eca87d0a7a6422ade33fb76edeb0f225b02ca2d58feb to ed25519:0e406d7f26337d4dfe5971fc44adcad47139e62f0769a175f5d371d1c20453ab
module: named by card sha256:02249fa4cafbbe2926502894fc7a86a3bc2fd473e9e8a357bfc636bd15361090.
claim: the mediator held this part and asked the roles its terms name. This receipt delivered nothing.
not claimed: what any party did with a part after it crossed; anything that did not go through this mediator; reworded or derived content; who was at a key.
not verified: this receipt was decoded without checking its signature, its mediator or its chain
receipt sha256:10543dce3346845b559f806a7effc6a9f460dc36c20c334c802fd2544e53d9fe
crossing from ed25519:42ec8502db9f5119e933eca87d0a7a6422ade33fb76edeb0f225b02ca2d58feb to ed25519:0e406d7f26337d4dfe5971fc44adcad47139e62f0769a175f5d371d1c20453ab
verdict escalate, reason maybe
by terms
subject proposal, salted-sha256 36553cfe016308240d421858fdac8d824b47c9f13fce957bcd656c3ca119cb5d
accord sha256:6ab698e496d5b94f3ee13a52f9c5736de093591d1e73a591fbbc44da026b337e, card sha256:02249fa4cafbbe2926502894fc7a86a3bc2fd473e9e8a357bfc636bd15361090
mediator ed25519:6919ee2b924fe988924f66088d561ea35f6cf5116d3a06752f4eaf01f932c9eb, seq 1, at 2026-12-07T23:41:51Z
envelope of ed25519:42ec8502db9f5119e933eca87d0a7a6422ade33fb76edeb0f225b02ca2d58feb, seq 1, hash sha256:afaf9b5b84fbba160796fff4d03834be417794ad3d5d550e1ff4ec93546516b4
```

## Judges

A `maybe` term may list judges, each to `decide` or to `advise`, where the terms would ask a person. When both sides' matching terms list the same judges, the window asks the `decide` judges in order, within 20 seconds for them all: the first pass or block decides the part, and when every judge says none the part is asked as before. An `advise` judge runs after the receipt is written, and decides nothing. A judge never answers a question and never runs at release. In v0.1.0 the one judge provider is Jev, called with your own key.

```
placket card --default --judge judge.json >card.json
# Type the key: it is not echoed, and it stays out of the shell's history.
stty -echo; read -r PLACKET_JEV_KEY; stty echo; export PLACKET_JEV_KEY
placket window --key mediator.key --founding founding.json --openings openings --socket /tmp/plk.s --journal journal --judge judge.json
```

`judge.json` is the judge's config: its name, provider, host, model, threshold and instruction. Its hash goes into the card, and the window runs only the configs its card lists. The key is read once from `PLACKET_JEV_KEY` and written nowhere; at start the window prints which kinds may go to which host, or that a judge with no key sends nothing. A request goes to the path `/v1/systemone` on the config's host. It carries the part's kind, its body and the config's instruction and model, and the adapter's fixed words: one question, `verdict`, of type `choice`, between two criteria, `pass`, "The content meets the instruction.", and `block`, "The content does not meet the instruction." Nothing else of the part goes, and a raw body is never sent. What each judge said goes in the journal's `judged/` directory, never in a receipt. `patterns/shadow-judge/` runs a judge to advise, with no key; `docs/security/threat-model.md` says what a judge can and cannot be trusted with.

## Where to start

The repository's layout and rules come first:

- `AGENTS.md`: where everything goes, and which rules to read before you change a part; `docs/rules/` holds every rule, by name.
- `CONTRIBUTING.md`: how a change is made and reviewed.
- `spec/`: the protocol placket runs, operation by operation, and the formats it signs. `spec/README.md` says where to start.
- `vectors/`: the conformance vectors and their coverage list. `vectors/README.md` says how a vector is written and checked.
- `docs/README.md`: the docs, in order: quickstarts, concepts, guides, the references to the command line, the mediator API and the protocol, and how to verify a journal.
- `docs/adr/`: the decisions behind the layout, the core, the door, the journal and the conformance runner.
- `core/`: the Go core, which touches nothing of the world; `adapters/` and `cmd/placket/`: the door, the journal, the files each party keeps, the log and the command line.

`make ci` runs every check.

## Contributing

Contributions are welcome, however they are made, with a person who answers for them. `CONTRIBUTING.md` says how.

## Security

Report a vulnerability privately, as `SECURITY.md` says. `docs/security/threat-model.md` says what placket protects and what it does not.

## Licence

Apache License 2.0, for the code and the requirement text: see `LICENSE`.
