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
./placket verify --accord sha256:d506b4fb36bd6a12ec5d2cee9d3dd61a0f4d7402371b0d50f4543485d888a2bf --receipts scripts/demo/journal --founding scripts/demo/founding.json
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
go get github.com/orilloai/placket/core@v0.1.1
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
- A verified journal whose decisions were not all checked against the terms, or that does not conform: `claim: each receipt and close is signed by this mediator.`

Every claim line is followed by the scope line, which says what no receipt claims:

`not claimed: what any party did with a part after it crossed; anything that did not go through this mediator; reworded or derived content; who was at a key.`

A receipt also does not show that the mediator is honest, or that its clock is true. In this version the window is one process on one machine, run by one party to the Accord: a receipt from it proves less to the other parties than a receipt from a mediator nobody in the Accord runs, and what they still hold is their own kept receipts and parts, which `placket reconcile` checks against any journal they are shown.

## Run the demo

`make demo` runs the worked example, `scripts/demo.sh`, with Go 1.27 on Linux or macOS: it builds the `placket` binary, makes the keys of a mediator, an operator, a principal and three parties (a proposer, an applier and a decider), signs their terms and bindings, seals each party's terms, founds the Accord from the seals, and starts a window, to which each party consents by accepting its own view. Then the proposer asks three proposals and waits on each; the decider accepts the first, changes the second with a comment, and declines the third with a comment, each from its own commands; the applier fetches what was released. The proposer leaves a fourth proposal open and is refused when it tries to answer it itself, and gives a part of a kind no term names, which is blocked. The window is killed and started again: the open proposal is closed as undeliverable, and the applier fetches the changed version it had not fetched yet. Last, a third party verifies the journal with the terms sealed, the operator verifies it again with every opening, each party checks its own receipts against the view it accepted, a third party reconciles each party's records with it and exports the log, four rows; then changes one character of a receipt's signature, and verification fails. `sh scripts/demo.sh DIR` keeps everything it made in `DIR`.

The journal of one run is committed under `scripts/demo/`, with the founding set, its `acceptances.json`, the mediator's public reference and, for the demo only, every party's opening, and no key. Anyone can verify it, as [With no agent](#with-no-agent) does. Given only the Accord's id, its founding set and the acceptances beside it, it checks what every party signed: that every receipt is the mediator's and names this Accord, its card and its members, and that every member accepted its view. The terms behind each seal stay sealed, so it prints `valid: 13 receipts signed by mediator ...` and `terms: not checked: the declarations are sealed; with every member's opening, --open checks them`, and the journal's `answers.jsonl` shows each answer witnessed by the key that signed it. With every opening, as in a dispute, it checks each seal, each view and every decision:

```
./placket verify --accord sha256:d506b4fb36bd6a12ec5d2cee9d3dd61a0f4d7402371b0d50f4543485d888a2bf --receipts scripts/demo/journal --founding scripts/demo/founding.json $(for o in scripts/demo/openings/*; do printf ' --open %s' "$o"; done)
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
		--policy policy.json >"$a.binding"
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
{"payload":"eyJfdHlwZSI6Imh0dHBzOi8vaW4tdG90by5pby9TdGF0ZW1lbnQvdjEiLCJwcmVkaWNhdGUiOnsiYWNjb3JkIjoic2hhMjU2OmQ1MDZiNGZiMzZiZDZhMTJlYzVkMmNlZTlkM2RkNjFhMGY0ZDc0MDIzNzFiMGQ1MGY0NTQzNDg1ZDg4OGEyYmYiLCJhbGdvcml0aG1zIjpbImVkMjU1MTkiLCJtbC1kc2EtODciXSwiYXQiOiIyMDI2LTEyLTA2VDA5OjQxOjMzWiIsImJ5IjoidGVybXMiLCJjYXJkIjoic2hhMjU2OjAyMjQ5ZmE0Y2FmYmJlMjkyNjUwMjg5NGZjN2E4NmEzYmMyZmQ0NzNlOWU4YTM1N2JmYzYzNmJkMTUzNjEwOTAiLCJlbnZlbG9wZSI6eyJoYXNoIjoic2hhMjU2OmFhZTc5NmYxZmEyZGRlMWNmNzgzNDU2YTEyMDZlNjljZmJlYTUxMDE1YWJiNWNlZWExODYxNWQ0ODViOGYyOTUiLCJzZW5kZXIiOiJlZDI1NTE5Ojk2Njg3ZjAyMzk4NDJiZjg0NzU2MjQ4MTkxM2RiZTY5MDNhYTcyYjhhOGYzOTg4YTVkMjVmZGVhYzY3YjdkNWUiLCJzZXEiOjF9LCJmcm9tIjoiZWQyNTUxOTo5NjY4N2YwMjM5ODQyYmY4NDc1NjI0ODE5MTNkYmU2OTAzYWE3MmI4YThmMzk4OGE1ZDI1ZmRlYWM2N2I3ZDVlIiwia2luZCI6ImNyb3NzaW5nIiwibWVkaWF0b3IiOiJlZDI1NTE5OjVkMGFiZWE3ZGVhNzMzZjg2ODc0NTBmYzZhMGM2MjE5ZmM2NmRmYjlkMDFkNDFmNDdhNzc2NTA4YTUyOGFkOGIiLCJyZWFzb24iOiJtYXliZSIsInNlcSI6MSwidG8iOiJlZDI1NTE5Ojg0Y2JlOTJmNTgwZGE2ZTZlZGM5N2YwMTU3ZmZiMTcyNGVkODI0ZTg0MWQ2MTcwMmRlZWYyMjUwMmZmYTBjNTEiLCJ2ZXJkaWN0IjoiZXNjYWxhdGUifSwicHJlZGljYXRlVHlwZSI6Imh0dHBzOi8vcGxhY2tldC50ZWNoL3JlY2VpcHQvMC4yIiwic3ViamVjdCI6W3siZGlnZXN0Ijp7InNhbHRlZC1zaGEyNTYiOiJkYTc2Y2FmOTE4NDJlMTVhYjZiNjgxNzRhMTE0ZmNlY2ZlNzgyMmFlNDk5NmJlZmRkYmIxZjQzZDZhMmJlNmFkIn0sIm5hbWUiOiJwcm9wb3NhbCJ9XX0=","payloadType":"application/vnd.in-toto+json","signatures":[{"keyid":"ed25519:5d0abea7dea733f8687450fc6a0c6219fc66dfb9d01d41f47a776508a528ad8b","sig":"JC4zm0a27XvVdO5j0DOFat3JIqNKExCjOzWMSiIuS/gvjkMphcz9PsjDpt1Kf6R43XYXn7mzNbVGCkzbHYU/CA=="},{"keyid":"ml-dsa-87:da7d061eebc9d29c895e18b4acf7dc4e97adc989424ba1d852f20ac10743f10e","sig":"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"}]}
```

and `placket show --receipt` prints, on standard error, then on standard output:

```
not verified
ask maybe proposal 2026-12-06T09:41:33Z
from ed25519:96687f0239842bf847562481913dbe6903aa72b8a8f3988a5d25fdeac67b7d5e to ed25519:84cbe92f580da6e6edc97f0157ffb1724ed824e841d61702deef22502ffa0c51
module: named by card sha256:02249fa4cafbbe2926502894fc7a86a3bc2fd473e9e8a357bfc636bd15361090.
claim: the mediator held this part and asked the roles its terms name. This receipt delivered nothing.
not claimed: what any party did with a part after it crossed; anything that did not go through this mediator; reworded or derived content; who was at a key.
not verified: this receipt was decoded without checking its signature, its mediator or its chain
receipt sha256:18d6aec63335b81fdc41ebd431af1f12651a504c361cf830a572e3a046f8d9ea
crossing from ed25519:96687f0239842bf847562481913dbe6903aa72b8a8f3988a5d25fdeac67b7d5e to ed25519:84cbe92f580da6e6edc97f0157ffb1724ed824e841d61702deef22502ffa0c51
verdict escalate, reason maybe
by terms
subject proposal, salted-sha256 da76caf91842e15ab6b68174a114fcecfe7822ae4996befddbb1f43d6a2be6ad
accord sha256:d506b4fb36bd6a12ec5d2cee9d3dd61a0f4d7402371b0d50f4543485d888a2bf, card sha256:02249fa4cafbbe2926502894fc7a86a3bc2fd473e9e8a357bfc636bd15361090
mediator ed25519:5d0abea7dea733f8687450fc6a0c6219fc66dfb9d01d41f47a776508a528ad8b, seq 1, at 2026-12-06T09:41:33Z
envelope of ed25519:96687f0239842bf847562481913dbe6903aa72b8a8f3988a5d25fdeac67b7d5e, seq 1, hash sha256:aae796f1fa2dde1cf783456a1206e69cfbea51015abb5ceea18615d485b8f295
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
