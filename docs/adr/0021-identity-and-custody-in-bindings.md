# 0021. Identity and custody in bindings

Status: accepted. Date: 2026-12-07. Changes records 0002, 0006 and 0012.

## Context

A receipt names actors by their keys, and the founding set says which principal bound each actor to its roles (record 0006). That says who vouches for a key. It does not say who the actor is, who checked that, or who holds the key that signs as the actor. A hosted service that runs the mediator for many accounts may hold every key of an account's actors: the agent's, the server's and the person's. A self-hoster usually holds all of them on one machine. A record that leaves custody out lets a reader take a signature by an actor's key for that actor's own act, when the key's holder signed it.

A reader should be able to learn who acted from the records alone, without asking the service that ran the mediator. That needs the actor's identity in the record. A named identity, such as an account at a sign-in provider, is personal data, and an Accord's founding set is read by every party and every verifier: it may hold the identity only in a form that names no one until its holder chooses to open it.

Protocol 0.1 already lets a principal bind an actor to roles, and allows any number of principals per Accord. Nothing here changes that.

## Decision

### Custody

- **A binding says who holds its actor's key.** It gains `custody`, required: the actor reference of the party that holds the actor's private key. The actor itself, when it keeps its own key; its principal, when the principal holds it; the mediator's operator, when the service that runs the mediator holds it, as a hosted service does; or any other party. A binding without `custody` is `invalid-shape` at founding's row 2, as a binding without `policy` is. No new code.
- **Custody is the principal's signed statement**, covered by its signature like every other member of the binding, and hashed into the Accord id with the set. Founding reads its form only. Placket cannot see who holds a key; what it guarantees is that the record says who does, and who said so.
- **A reference, not a word.** `custody` names a key, as `principal` and `operator` do, so it says exactly who, with no closed list of kinds of holder that a later holder would outgrow. A reader learns that the operator holds a key by comparing `custody` with `mediator.operator`.

### Identity

- **A binding may name its actor's identity.** It gains `identity`, optional: an object of exactly `commitment` and `checker`. An actor with no identity worth naming, such as a test key, has none, and its binding leaves `identity` out.
- **The identity is an issuer and a subject**, `{"issuer","subject"}`, each a non-empty string: the authority that names the actor and the actor's name under it, as a sign-in provider's issuer and subject identifier are.
- **It is held as a salted commitment.** `commitment` is `sha256:` and the lowercase hex of the SHA-256 of a 32-byte salt and then the identity's canonical bytes: the same salted digest as a seal (setup-contract-12), in the form `hash.json` reads. The principal mints the salt. The salt stops a reader from testing guessed identities against the commitment.
- **`checker`** is the actor reference of the party that checked the identity before the principal signed the binding: in a hosted service, the operator whose sign-in step checked it; for a self-hoster, usually the principal itself.
- **The identity's opening** is `{"identity":{"issuer","subject"},"salt"}`, the salt in lowercase hex: a format of its own (`identity.json`). Its principal keeps it. Anyone given it checks it against the binding's commitment. Nothing in placket writes it into a founding set, a receipt, a journal or anything it prints.
- **The identity is never in the clear in a record.** The binding's format is closed, so a binding whose `identity` holds an `issuer` or a `subject`, or any member but the two, is `invalid-shape`.

### What is not in it

- No signed proof from a sign-in or SSO provider, no organization as principal and no customer's own principal key. Each fits the format as it stands: a proof is checked against the identity's opening, an organization is one more principal's key, and a customer's own principal key is a principal key the customer holds, which signs bindings as any principal's does.
- No tenant or application field. A receipt under one principal fails in an export of another principal's Accord because the Accord id commits to the principals and the bindings, and section 8's row 1 checks each receipt's Accord, with one mediator for both Accords.
- The verifier prints no custody per answer. Custody is in the binding, which `verify --founding` reads; what it prints is unchanged.

### The command line

- **`placket bind` takes `--custody <actor>`, required**, and writes it into the binding.
- **`placket bind` takes `--issuer`, `--subject` and `--checker`**, all three or none. With them it mints a 32-byte salt, writes the commitment and the checker into the binding's `identity`, and writes the identity's opening to `<hex of the actor reference>.identity.json` in `--out DIR`, the current directory by default, mode 0600, never replacing a file. It prints the opening's path on standard error, and puts it in its `--json` object under `identity`, never the opening's bytes. One or two of the three flags alone is `usage`, and so is an issuer or a subject that is empty.
- `placket init` and the demo name the principal as the holder of every actor's key, since one person holds every key there.

### The core's names

- `core/setup`: `Identity`, a binding's identity as founding read it, its `Commitment` and `Checker`; `Accord.Identity`, a member's identity and whether its binding names one; `Accord.Custody`, the reference of the holder of a member's key; `CommitIdentity`, which commits to an issuer and a subject under a salt and returns the commitment and the opening's bytes; `OpenIdentity`, which checks an opening against a commitment and returns the issuer and the subject; and `CodeIdentity`, its refusal, which is not a founding code.

## Consequences

- Every binding changes, so every founding set, Accord id, receipt and vector changes, within protocol 0.2.
- A record says who holds each actor's key. A hosted service that holds them says so in every binding it signs, where every party and verifier reads it.
- Who an actor is can be proved from the founding set and the identity's opening, with no call to the service that ran the mediator. Without the opening, the founding set names no one.
- A principal that loses an identity's opening can no longer prove that identity. Placket keeps no copy.

This changes record 0002, whose list of the core's names gains the names above; record 0006, whose binding gains `custody` and `identity`; and record 0012, whose `bind` gains `--custody`, `--issuer`, `--subject`, `--checker` and `--out`.
