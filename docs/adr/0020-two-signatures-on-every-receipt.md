# 0020. Two signatures on every receipt: protocol 0.2

Status: accepted. Date: 2026-12-06. Changes records 0002, 0005, 0010, 0012 and 0013.

## Context

A receipt is worth what its signature is worth. In protocol 0.1 every receipt carries one Ed25519 signature by the mediator, so a receipt stops being evidence on the day Ed25519 can be forged, and every journal ever written stops with it. A record kept for years has to outlast the scheme that signed it.

Placket answers with a hybrid: the mediator signs every receipt twice, with Ed25519 and with ML-DSA-87 (FIPS 204), and a verifier accepts a receipt only when both signatures hold. A receipt then stays trustworthy while either scheme stands. The parties' own signatures, on declarations, bindings, envelopes, answer calls and acceptances, stay Ed25519: they bind a party at the moment it acts, and the receipt is what is kept.

Two further constraints shape the design. A mediator may keep its ML-DSA key in a key manager that signs ML-DSA's 64-byte message representative, mu, and never sees the message; so the core cannot hold that private key, and the signing must go through a signer that takes mu. And ML-DSA signing may be randomized, so a receipt rebuilt from the same statement need not have the same signature bytes.

Record 0005 says that a new protocol number changes every URI, the card's `spec`, and so every signature, receipt, Accord id and vector, in one change. The receipt's format changes here, so this is that change.

## Decision

### Protocol 0.2

- **Every placket URI and the card's `spec` move to `0.2`** in this change, as record 0005 requires: the five type URIs of signing-4, the receipt's and the close's predicate types, the crossing extension's URI, every schema's `$id`, the mediator API's under `https://placket.tech/api/0.2/` among them, and the vector header's `spec`. A card whose `spec` is `0.1` is `invalid-shape` at founding. The 0.2 tool verifies 0.2 only.
- **A 0.1 receipt is refused by its version.** Section 8 gains row 2a, `version`, after the payload type and before the signatures: a payload whose statement names a predicate type under `https://placket.tech/` other than this version's two (`.../receipt/0.2`, `.../close/0.2`) is `version`. A 0.1 receipt, a 0.1 close and any later version's receipt fail there, before any signature is read, so a verifier says why it refuses them. A statement of no placket predicate type still fails `statement-type` at row 4.
- **Signing-4 takes the rule of record 0015 into its text**: no payload signature is made or checked under a payload type that starts with `https://placket.tech/`.

### The mediator's key pair and its key record

- **The mediator signs with two keys that are one pair**: an Ed25519 key, whose actor reference still names the mediator everywhere a reference does (a binding's `mediator`, the set's `mediator.actor`, a predicate's `mediator`), and an ML-DSA-87 key. The two change together: a new pair is a new key record, so a new Accord, founded as a successor that pins the old one's close (close-4).
- **The key record** is a frozen format of its own (`spec/schema/keys.json`, signing-5): `{"actor":"ed25519:<64 hex>","ml-dsa-87":"<5184 hex>","sig":{"ed25519":"<128 hex>","ml-dsa-87":"<9254 hex>"}}`, the ML-DSA-87 public key as the lowercase hex of its 2,592 bytes and the signatures in lowercase hex. It is signed under a sixth type URI, `https://placket.tech/keys/0.2`, by both keys of the pair, over the same signing bytes: the pre-authentication encoding of the type URI and the canonical bytes of the record without `sig` (signing-2). So each key vouches that the other is its pair, and neither can be swapped under the other's signature alone.
- **The founding set's `mediator` gains `keys`, the key record**, whose `actor` is `mediator.actor`. Founding gains row 2a, `mediator-keys`, after the shape: the record's actor is the mediator's, and both its signatures verify. The record is hashed into the Accord id with the rest of the set, so changing either public key changes the Accord id, and every member's acceptance consents to both keys.

### What both signatures cover

- **One message, two signatures.** A receipt's and a close's two signatures are over the same bytes: DSSE's pre-authentication encoding of the payload type and the payload (signing-2). The Ed25519 signature is as before. The ML-DSA-87 signature is pure ML-DSA-87 (FIPS 204, ML-DSA.Sign, not HashML-DSA) over those bytes under placket's context string for this version, the 11 ASCII bytes `placket/0.2`. A signature with no context, another context, the pre-hash variant or another parameter set fails.
- **The list of algorithms and the version are in the signed bytes.** The payload's predicate gains `algorithms`, the ordered list of the schemes that sign it, exactly `["ed25519","ml-dsa-87"]` in 0.2, and the predicate type ends in the version. A later version can add a scheme to the list without a new envelope, and no signature can be stripped from a receipt without its signed list saying the receipt is short of one.
- **The envelope holds one signature per listed algorithm, in the list's order**: `{"keyid":"ed25519:<hex>","sig":"<base64 of 64 bytes>"}`, then `{"keyid":"ml-dsa-87:<hex>","sig":"<base64 of 4627 bytes>"}`, where the ML-DSA key id is `ml-dsa-87:` and the lowercase hex SHA-256 of the 2,592-byte public key. A key id is a name a reader can match by eye; the verifier checks it, and takes neither key from a receipt.
- **A slot for a later SLH-DSA signature is reserved.** The envelope's `signatures` may hold, after the two, one entry whose `keyid` starts with `slh-dsa-`, kept for a later version's signature over chain heads. A 0.2 mediator never writes it; a 0.2 verifier reads it for shape only (a `keyid` string with that prefix, a `sig` of standard base64) and ignores it.
- **The chain links content, never signatures.** A receipt's id, and so the next receipt's `prev`, is the typed hash of its statement alone, as in 0.1.

### Byte-identical covers the statement

- **A rebuilt receipt is byte-identical in its statement, not in its signatures.** ML-DSA signing may be randomized, so the promise that a receipt built again from the same inputs is the same receipt covers its payload type and payload, and so its id. A vector compares a receipt by its payload type and payload, byte for byte, and checks that its signatures verify under the mediator's key record; it never compares signature bytes (conformance-vectors-5).
- **The core signs deterministically.** The core's own ML-DSA signer uses FIPS 204's deterministic variant: the core reads no randomness (`core-no-world`), and the vectors and every test are reproducible. Nothing in the protocol requires it; a signer that randomizes conforms.

### The ML-DSA half takes a signer, not a key

- **The core computes mu and asks a signer to sign it.** `signing.MuSigner` has two methods: `PublicKey() []byte`, the 2,592-byte public key, and `SignMu(mu []byte) ([]byte, error)`, the 4,627-byte signature of a 64-byte message representative. The core computes mu as FIPS 204 does, `SHAKE256(SHAKE256(pk, 64) ‖ 0x00 ‖ len(ctx) ‖ ctx ‖ M, 64)`, with placket's context string, and hands the signer nothing else: no message content leaves the core, and no message-size limit applies. This is RFC 9881's external mu.
- **Two signers fill the role.** `signing.MLDSAKey`, an ML-DSA-87 key held in memory in the core, for a self-hoster, the tests and the vectors; and a key manager's signer, which lives with whoever runs that key manager, outside this repository.
- **The core checks every signature a signer returns**, as pure ML-DSA-87 over the whole message under the context string, before it uses it. A signer that fails, or returns a signature that does not verify, writes nothing: `receipts.Build` and `receipts.BuildClose` return an error and no receipt, and the mediator reports the failure and keeps its state, so a caller that sends only after a receipt never sends.
- **The Ed25519 half stays a key in memory**, a `signing.Key`, as before.

### The verifier's input

- **A verifier is given the mediator's key record** where it was given the mediator's reference (section 8, verify-1), or takes it from the founding set whose typed hash is the Accord id. Row 0 reads it: its bytes canonical, its shape, and both its signatures, or `reference`. A reference alone no longer suffices: it names the Ed25519 key only, and trusting an ML-DSA key on the Ed25519 key's word would leave the receipts no stronger than Ed25519.
- **Row 3, `signature`, needs both signatures.** It reads the envelope's entries as above; each key id must be the key record's, and each signature must verify, Ed25519 by signing-2 and ML-DSA-87 by signing-5. A receipt short of either, or with either broken, fails `signature`; so does a close.

### The local tool's keys

- **A key file holds one seed, as before.** For a mediator, the command line derives the ML-DSA-87 seed from the key file's Ed25519 seed with HKDF-SHA-256 (RFC 5869; no salt, the info `placket ml-dsa-87 seed`), so one file holds the pair and the two change together. The derivation is the adapter's, not the protocol's: no format, receipt or verifier depends on it.
- **`placket key record --key F`** prints the key record of a key file's pair, one line. `founding --mediator` takes the mediator file with `keys` in it; `verify`, `log` and `reconcile` take `--mediator <file>`, the mediator's key record, where they took its reference.

### The core's names

- `core/signing`: `URIRoot`, `TypeKeys`, `MLDSAContext`, `MLDSAPublicKeySize`, `MLDSASignatureSize`, `MLDSAKeyIDPrefix`, `AlgorithmEd25519`, `AlgorithmMLDSA87`, `MuSigner`, `MLDSAKey`, `NewMLDSAKey`, `Pair`, `NewPair`, `Keys`, `ReadKeys`, and the code `CodeSigner`. `Pair.Record` makes the key record; `Pair.SignPayload` makes both signatures; `Pair.KeyID` and `Keys.KeyID` name the ML-DSA-87 key; `Keys.VerifyPayload` checks both signatures.
- `core/receipts`: `PredicateType` and `ClosePredicateType` at `0.2`; `Algorithms`, a function that returns a new copy of the list each call, so no caller can change what `Build` writes or what the verifier holds a receipt to; `CodeVersion`; `CodeSigner`, a misuse code of `Build` and `BuildClose`, not of the protocol. `Build`, `BuildClose` take a `signing.Pair`; `Verify`, `VerifySubset` and `Reconcile` take the key record's bytes.
- `core/setup`: `CodeMediatorKeys`; `Accord.Keys` returns the set's key record.
- `core/mediator`: `Found`, `Reload` and `Close` take a `signing.Pair`; `CodeSigner` reports a signer that failed.
- `core/conform`: `Evidence.Mediator` is the key record's bytes.
- `adapters/keyfile`: `ParsePair` and `ReadPair`. `adapters/journal`: `Found` takes the key record, and `ParseAccord` returns it. `adapters/export`: `Build` and `BuildAll` take the key record.

## Consequences

- Every receipt carries about 6.3 KB more: the ML-DSA-87 signature in base64. A founding set carries its key record, about 15 KB.
- Every Accord id, receipt, signature and vector changes, and the 0.2 tool reads no 0.1 journal, receipt or founding set.
- A mediator whose ML-DSA key is in a key manager plugs it in as a `MuSigner` and never puts the key in memory.
- The independent OpenSSL check of the vectors keeps recomputing the Ed25519 half; the ML-DSA half needs an OpenSSL that verifies ML-DSA-87, and comes with the regenerated vector set.

This changes record 0002, whose list of the core's names gains the names above and whose `Build`, `Verify` and mediator functions now take the pair or the key record; record 0005, whose one protocol number is now `0.2` and whose five type URIs gain a sixth; record 0010, whose close receipt now carries two signatures and `algorithms`; record 0012, whose schema ids move to `https://placket.tech/api/0.2/` with the protocol number; and record 0013, whose verifier is given the key record and refuses a receipt of another version.
