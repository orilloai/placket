# Modules and boundaries

What may import what, which modules exist, and which packages the core holds. Dependencies point one way: `cmd` to `adapters` to `core`, and `recipes` to `core`. The mediator API's packages sit beside them: `adapters/mcp` imports `api`, the schemas, which imports nothing of placket; `api/gen` imports `api` and `adapters/errtext`; `adapters/cli/gen`, the CLI reference's generator, imports `adapters/cli` and `adapters/errtext`; and `api`'s external tests import `adapters/local`, `adapters/client`, `adapters/mcp` and the core. `docs/adr/0001-the-repository.md` and `docs/adr/0002-the-core.md` record why.

## `core-imports`

Nothing under `core/`, test files included, imports `github.com/orilloai/placket/adapters`, `/cmd` or `/recipes`, or anything below them.

Why: the core is what a vector can test with no process around it; one import upward brings the world in with it.

Checked by: `make ci`, step `core-imports`; the reviewer reads the imports too.

## `core-no-deps`

`core/go.mod` has no `require`. A dependency in the core needs a decision record first, naming the code path that uses it.

Why: every byte the core writes must come from code the protocol stands behind, at a version that cannot drift.

Checked by: `make ci`, step `core-no-deps`.

## `root-module`

`adapters/` and `cmd/` live in one root module, `github.com/orilloai/placket`, which requires the core module in one of two states: at `v0.0.0`, replaced with `./core`; or at a tagged version, `core/vX.Y.Z`, with no `replace`. Between releases either state holds, and a change that needs a core name no tag holds yet moves the root to `v0.0.0` with its `replace`, in the same pull request as the core change. A release requires the core at a tag, with no `replace`, and the core in the tree is that tag's core, file for file. Nobody commits a `go.work` file.

Why: one module for everything that touches the world, and a build that works the same from a fresh clone. Between releases, a change to the core and the root lands whole, and the binary's tests run on the core in the tree. At a release, the binary is built against the core a Go user outside placket gets, and holds every core change the release lists. `docs/adr/0018-the-root-at-a-release.md` records why.

Checked by: `make ci`, step `root-module`, which takes either state and refuses a `replace` beside a tagged require, and a require at any other version, such as a pseudo-version. At a release it refuses the `replace`, a tag the clone does not hold, and a core in the tree that differs from the tag's, naming each file that differs. A tree is at a release when the newest version section of `CHANGELOG.md` names a version the clone has no tag `vX.Y.Z` for: a release pull request adds that section, and the release workflow tags it after `make ci` passes at the merge. A tree that is not a git clone is not checked at a release, and a clone with no release tag at all says so on a note, since every version would look untagged there; GitHub's runs clone every tag.

## `recipes-core-only`

A recipe uses only the core's exported names, never an adapter.

Why: a recipe is one job built on the protocol, and must work against any door.

Checked by: `make ci`, step `recipes-core-only`, which refuses a file under `recipes/` that imports anything under `adapters/` or `cmd/`.

## `packages-by-adr`

A package beyond the planned map, a second role package, or a capability split across packages, needs a decision record before the code.

Why: the package map is what the reviewers and the vectors are organised by.

Checked by: the reviewer.

## `package-per-capability`

Each protocol capability has one package of the same name in `core/`, and the package comment names the requirement ids it implements.

Why: a reader goes from a requirement to its code, and back, without a search.

Checked by: the reviewer.
