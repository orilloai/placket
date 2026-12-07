# 0016. Mutants in signing, receipts and the mediator

Status: accepted. Date: 2026-12-05. Changes record 0004. Changed by record 0017.

## Context

Record 0004 left mutation testing to the reviewer: a test that runs code but checks nothing passes `red-green-tests`, and coverage counts it as covering that code. Coverage is reported, never gated, since a gate on it invites tests written for the number.

Three packages of the core hold what a verifier relies on. `core/signing` signs and checks signatures, `core/receipts` builds and verifies receipts and the journal's chain, and `core/mediator` decides what crosses. A bug in any of them that no test catches is a bug a release could ship. A reviewer reads the tests a change adds, but cannot tell by reading whether the package's tests as a whole would catch a planted bug, and cannot tell when a change weakens them.

Mutation testing plants such bugs. A tool changes one operator or condition of the code at a time, a mutant, and runs the package's tests against it: the mutant is killed when a test fails and lives when every test passes.

## Decision

- **The tool is Gremlins**, `github.com/go-gremlins/gremlins`, pinned in the `Makefile` at v0.7.0 and built with `go install` into `make`'s scratch directory, so no module requires it. Of the tools for Go, it runs a mutant's tests with `go test -overlay` and never writes a source file, so it can run beside the other steps of `make ci`; it runs mutants side by side, writes a JSON report and can leave files out. go-mutesting writes each mutant over the source file and puts it back, one at a time. ooze is a library a module must require, which `core-no-deps` refuses in the core.
- **Every mutant type is on**, the six Gremlins leaves off by default among them, such as `&&` turned to `||` and a loop's `break` turned to `continue`.
- **The score** of a package is its killed mutants over its killed, lived and not covered ones: of the mutants a test could have caught, the share it did. A mutant that timed out, or that does not build, is counted neither way, so a slow runner cannot lower a score.
- **A gate on three packages.** `core/signing`, `core/receipts` and `core/mediator` each have a floor, set from their first measured score and written in the `Makefile` (`MUTANT_FLOORS`), and `make ci`'s step `mutants` refuses a score below it. A floor is lowered only by the maintainer's ruling, as a rules change. It may be raised in any rules change.
- **A report elsewhere.** Every other package of the core is mutated on a push to `main` and its score printed, never gated (`coverage-reported`). The adapters are not mutated: their tests run sockets, child processes and timers, and would take a mutant's run from seconds to minutes.
- **Which files.** GitHub's job `ci` on a push to `main` mutates the whole core. The release job's `make ci` on the same push mutates only what changed, which is nothing, so a release does not wait on a second run. Any other run mutates only the gated packages' files changed since the merge base with `main`, so a pull request that touches none runs no mutant and `make ci` stays fast (`ci-stays-fast`). A changed test file, or a file under the package's `testdata/`, changes what the package's tests catch anywhere in it, so the whole package is mutated. So is a package with a source file removed or renamed: what the file held is gone, and no file of it is left to mutate. A changed file that scores below the floor on its own is judged by its whole package, since the floor is the package's. `MUTANTS=all` or `MUTANTS=changed` picks one by hand.
- **The step's lines.** One line per package mutated, with its counts, its score and its floor; when it refuses, a line for each mutant that lived or no test reached, with its file, line and column, then the refusal, which links `coverage-reported`'s heading. `tests/test_mutants.sh` proves each case on a fixture module.

## Consequences

- A change that weakens the tests of a gated package, or adds code to it that no test checks, fails `make ci` on its pull request, or on the next push to `main` when the weakening is in a file it did not change. Its builder adds the test the lines name, or asks the maintainer to lower the floor.
- Mutation testing still cannot see a check that was never written: it changes code that is there. A verifier step left out entirely has no mutant. The reviewer and the conformance vectors still carry that.
- The `ci` job of a push to `main` takes longer: the whole core's mutants run there, beside the other steps, about 2,500 of them run, against a time limit of 30 minutes that the workflow sets.
- Gremlins is at 0.x, so a flag or its report may change between minor versions. A new version lands in a rules change of its own, with the floors measured again.
