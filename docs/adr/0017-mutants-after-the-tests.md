# 0017. Mutants after the tests

Status: accepted. Date: 2026-12-06. Changes record 0016.

## Context

Record 0016 let the step `mutants` run beside the other steps of `make ci`, since Gremlins writes no source file. On a push to `main`, GitHub's job `ci` mutates the whole core: about 2,500 mutants, each a build and a test run, on every processor for many minutes. From the first push of that change on, the job failed on every push to `main`. The step `tests`, which runs every module's tests with the race detector, ran beside it on the same four processors, and the checker's own tests, in `tools/guard/`, ran past `go test`'s time limit of ten minutes. A timing test of `adapters/local` failed in the same runs. A pull request mutates only the gated packages' changed files, most often none, so its run stayed green and did not show it.

The checker's tests had not grown: on macOS, where nothing is mutated, they took between 200 and 320 seconds before that change and after it. Each of their cases runs every rule over a copy of the repository, and `docs-tree-holds` read the headings of a linked page again for each link to it, which was close to half of a case's time.

## Decision

- **In `make ci`, `mutants` starts once `tests` has ended.** The `Makefile` names `tests` as a prerequisite of `mutants` only when `ci` is among the goals: the step reads nothing of the shared run, and `make mutants` run by hand starts no test run. The other steps still run side by side.
- **The checker works out a page's anchors once for each tree**, and skips a line that cannot match a pattern before it runs the pattern. What each rule refuses does not change.
- **The step `tests` prints each package's time**, as `go test` reports it, under the module's line. The job `ci` showed only the step's time, so a package's time on the runner was seen only once it passed the limit.
- What the step `mutants` measures, its floors and when it mutates the whole core do not change.

## Consequences

- On a push to `main`, the whole core's mutants run once the modules' tests have ended, with the processors mostly to themselves. The job is no shorter for it: the processors were already full, and the run is still held to the workflow's limit of 30 minutes. On a host of two processors, `make ci MUTANTS=all` took 23 minutes, 18 of them in `mutants` after the tests.
- The checker's tests, with the race detector, take a quarter of their old time: 71 seconds where they took 314, on the same host of two processors.
- A step slow enough to push another past its time limit shows only where it runs in full, here on a push to `main`. A pull request that changes no file of a gated package runs no mutant, and could not show it.
