# 0017. The core and the binary at one version

Status: accepted. Date: 2026-12-06. Changes record 0014.

## Context

Up to v0.1.1, the core module and the binary were versioned apart. The maintainer tagged the core `core/vX.Y.Z` by hand, and only when it had changed; the release workflow tagged the binary `vX.Y.Z`. The root module requires the core at a tag, with no `replace` (`root-module`), so a release whose core had changed needed three steps in order: the core tag, a pull request that bumps the root's `go.mod` to it, then the release pull request. Leaving out the first two built the binary against the previous core, without the core's change, and nothing refused it. Each release also asked someone to check whether `core/` had changed since its last tag.

## Decision

- **One version, every release.** Each release tags the core `core/vX.Y.Z` and the binary `vX.Y.Z`, at the same `X.Y.Z`, whether or not `core/` changed. One number, and no check that can be forgotten. A core version may hold nothing new; this is to be revisited once the core has outside Go users who would rather not see such versions.
- **One command prepares it.** `scripts/release-prep.sh X.Y.Z`, through `make release-prep`, is run by loom when the maintainer asks for a release, in a fresh clone of `main`. It refuses a major version other than 0 or 1, which Go cannot take of the core, whose module path has no major version suffix. It refuses unless the clone is checked out at `origin/main`, its working tree clean, the jobs `ci` and `red-green-tests` of the `loom` workflow's run on the push of `origin/main` passed, and `X.Y.Z` is above the latest `vX.Y.Z` and `core/vX.Y.Z` tags. It tags `origin/main` `core/vX.Y.Z`, annotated, and pushes the tag; then, on a new branch in a worktree of its own, so the clone's checkout is never touched, requires that core at the root, moves `CHANGELOG.md`'s `Unreleased` entries under `X.Y.Z`, sets the README's `go get` line, pushes the branch and opens the release pull request. The order is forced: Go downloads only a tagged module version, so the core tag must exist before a pull request that requires it can build. The tag can point at `origin/main` because the release pull request does not touch `core/`.
- **Loom runs it, and GitHub signs the release commit.** `main` needs a code owner's approval given after the last push, and GitHub lets no one approve a pull request they opened, so the maintainer, the only code owner, cannot be the one who opens the release pull request. Loom may create `core/v*` tags. The script makes the release commit through GitHub's API with no signature of its own, so GitHub signs it as the App, which `main`'s required signatures accept, and creates the branch only once GitHub reports the commit verified. The maintainer approves and merges as for any other change. Having the maintainer run it, and merge without an approval, was set aside: it would weaken review for anything merged that way.
- **An abandoned release pull request leaves its core tag.** No `core/v*` tag can be moved or deleted. A later run for the same version takes the tag as it is when it is on `origin` and its commit's `core/` is `origin/main`'s, and refuses when `core/` differs; the release then takes the next version.
- **release-detect checks the core.** A release or resume push whose root `go.mod` does not require the core at the release's own version is refused, and so is one whose `core/` is not the tagged core's, as when a change to `core/` merged between the core tag and the release. A binary is never released against another version of the core, or a core older than its own tree.
- **What does not change.** The release workflow still tags only `vX.Y.Z`: it neither pushes the core tag nor opens the pull request, since the organization does not let GitHub Actions open pull requests and tag creation is kept to a few identities. The release build has no `replace` and no `go.work`, and `root-module` stays.

## Consequences

- A release is one request to loom and one merge for the maintainer, and its binary is always built against the core of its own version.
- A Go user sees a core version every release, some with nothing new in them.
- A run that stops after the core tag is pushed is run again for the same version; one whose `core/` moved on since takes the next version.
