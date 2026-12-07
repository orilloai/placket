# 0019. The root builds against the core in the tree, and a release against its tag

Status: accepted. Date: 2026-12-06. Changes record 0014.

## Context

Record 0014 has the root module require the core at a tag once the core is tagged, with no `replace`, so the binary is built against what a Go user outside placket gets. Since record 0018, `scripts/release-prep.sh` tags the core at `main` before each release, at the release's version. Two things follow between releases.

A change that needs a core name no tag holds, such as a new protocol version, cannot land whole. Its core half lands first, the core is tagged, and its root half lands after. Between the two, `main` holds a requirement text and vectors the binary does not follow, and every later change of the same kind repeats the split.

A core change that the root does not need by name lands, and the root keeps the old tag. The binary then lacks it. On `main` at the time of this record, the root requires `core/v0.1.1`, and eight files of the core have changed since that tag, one of them a check the full verifier makes of a close; the changelog lists that check under `placket verify`, which the binary built from `main` does not make. Nothing in `make ci` would have stopped a release from shipping that binary.

What record 0014 protects matters at a release: what ships is built against a tagged core. Between releases, what matters is that the binary's tests run on the core a change is made to.

## Decision

- **Between releases, either state.** The root requires the core at `v0.0.0` replaced with `./core`, or at a tag with no `replace`. A change that needs a core name no tag holds moves the root to `v0.0.0` with its `replace`, in the same pull request as the core change.
- **At a release, the tag, and the tag is the tree's core.** The root requires the core at a tag `core/vX.Y.Z` the clone holds, with no `replace`, and every file under `core/` in the tree is that tag's file. So before a release, `scripts/release-prep.sh` tags the core at `main` (record 0018), and the release pull request requires that tag.
- **What a release is, to the check.** A tree is at a release when the newest version section of `CHANGELOG.md` names a version the clone has no tag `vX.Y.Z` for. A release pull request adds that section, and the release workflow runs `make ci` at the merge before it tags, so both are checked. The check reads tags with git: a tree that is not a git clone is not checked at a release, and a clone with no release tag says so on a note. GitHub's runs clone every tag.
- `root-module` holds both, in `make ci`.

## Consequences

- A protocol version lands one change at a time, each whole, with the root on the core in the tree; the core is tagged once, before the release that ships it.
- A release cannot ship a binary built against a core older, or newer, than its tag: a core change after the tag, a test file included, needs a new tag before the release.
- The root's `go.sum` holds no line for the core while it is replaced, and gains the tag's lines in the release pull request.
- The README's Go section and the core's promised names still follow tags: a Go project outside placket gets only what is tagged.
