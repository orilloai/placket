# Releases

A placket release is a GitHub release of the tag `vX.Y.Z`. It holds:

- `placket` for Linux and macOS, on amd64 and arm64, one `.tar.gz` archive per platform, each holding the binary, `LICENSE`, `NOTICE` and `README.md`;
- one SBOM per archive, in SPDX JSON, `<archive>.sbom.json`;
- `install.sh`, the one-line install (below);
- `checksums.txt`, the SHA-256 of every archive and SBOM, and of `install.sh`;
- `checksums.txt.sigstore.json`, the cosign bundle that signs `checksums.txt`;
- `placket.rb`, the Homebrew cask. It is written after `checksums.txt` is signed, so it has no line there: what ties it to the signed release is that each of its SHA-256s is an archive's line in `checksums.txt`;
- build provenance for every archive and for `checksums.txt`, kept by GitHub.

Signing and provenance use the release workflow's own GitHub identity: there is no key. Anyone can check that an archive came from placket's release workflow on `main`, and rebuild the binary and its archive to the same bytes. The SBOMs carry their own creation time, so they are signed, through `checksums.txt`, but a rebuild does not reproduce them.

`placket version` says which release a binary is:

```
version v0.1.0
commit 0123456789abcdef0123456789abcdef01234567
commitTime 2026-12-01T09:30:00Z
go go1.27.4
module 0.2.0 sha256:...
```

The version is the one Go stamps from the git state of the build: the tag for a build at a tag, a pseudo-version for any other commit, and a version ending `+dirty` for a tree with changes not committed. A build with no git information, such as one from a source tarball, prints `(devel)`. `commit` and `commitTime` are printed only when the build carries them. `module` is the decision module, as `placket card --default` names it. With `--json`, it prints one object of the same members.

## For users

### Install in one line

```sh
curl -fsSL https://github.com/orilloai/placket/releases/latest/download/install.sh | sh
```

`install.sh` is a POSIX shell script. It finds this machine's platform among the four the release builds, and refuses any other by name. It installs no tool of its own, and checks:

- the signature on `checksums.txt`, with `cosign`, before it reads a line of it, with the identity and issuer below. This check is required: with no `cosign` on `PATH` it downloads nothing, installs nothing, and ends with `install: refused: cosign: ...`, which names `PLACKET_INSTALL_UNSIGNED=1`. That variable, and only that value, goes on without the signature: `curl -fsSL https://github.com/orilloai/placket/releases/latest/download/install.sh | PLACKET_INSTALL_UNSIGNED=1 sh`. It then says the signature was skipped, and its last line, `install: origin: not checked, ...`, says that nothing showed where the binary came from, unless `gh` verified the provenance;
- the archive's SHA-256: it downloads the one archive whose line in `checksums.txt` ends `_<os>_<arch>.tar.gz`, or with `--version vX.Y.Z` is `placket_X.Y.Z_<os>_<arch>.tar.gz`, and checks it against that line;
- the archive's provenance, with `gh` on `PATH` and signed in, as `gh auth status` says. Without either, it says the provenance was skipped and why, and goes on: the signature on `checksums.txt` and the archive's line in it already tie the archive to the release workflow;
- the version: it runs the binary it is about to install, and its `placket version` must print the version the archive is named for before it replaces any `placket` installed.

It prints each check it ran, and each it skipped and why. A check that runs and fails, the checksum included, ends it with `install: refused: <file>: <reason>`, and it writes nothing; any `placket` installed before is left as it was. Then it installs `placket` in `$PLACKET_INSTALL_DIR`, else `~/.local/bin`, never with `sudo`: it writes a file `mktemp` makes in that directory, runs its `version` there, and renames it over any `placket` there, so the rename stays on one file system. It says so when that directory is not on `PATH`, and prints what `placket version` printed.

`curl | sh` runs the script before anything has checked it. To check it first, take it from the release with `checksums.txt` and its bundle, into a new directory, verify them, then run it. Each step runs only when the one before it passed, pasted into a shell or run as a script:

```sh
dir=$(mktemp -d) && cd "$dir" &&
base=https://github.com/orilloai/placket/releases/latest/download &&
curl -fsSLO "$base/install.sh" -O "$base/checksums.txt" -O "$base/checksums.txt.sigstore.json" &&
cosign verify-blob --bundle checksums.txt.sigstore.json \
  --certificate-identity https://github.com/orilloai/placket/.github/workflows/release.yml@refs/heads/main \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  checksums.txt &&
grep ' install.sh$' checksums.txt | shasum -a 256 -c &&
sh install.sh
```

`--version vX.Y.Z` installs that release in place of the latest: `sh install.sh --version v0.1.0`, or `| sh -s -- --version v0.1.0`; an empty `--version` is refused. `PLACKET_RELEASE_BASE`, when set, is the URL of a directory holding a release's files, which replaces either: an `https://` URL or a `file://` directory, and every download is held to that scheme; any other is refused before anything is downloaded. A base is checked as the release is, signature first, and `--version` still names the one archive taken from it. `tests/test_install.sh` points it at a `file://` directory. The whole script is one function, called in braces on its last line, so a download cut short anywhere, within that line too, runs nothing.

### Homebrew

On macOS or Linux:

```sh
brew install --cask orilloai/tap/placket
```

The cask installs from the release's archives at their SHA-256s in `checksums.txt`. On macOS it clears the quarantine mark of the installed `placket`, so its first run asks nothing. The tap takes the cask from each published release within the hour, with no step after the release.

### Download

With the GitHub command line, into a new directory:

```sh
gh release download v0.1.0 --repo orilloai/placket --dir placket-v0.1.0
```

Or take every asset of the release's page into one directory.

### Check the signature and the provenance

`scripts/release-check.sh` holds the checks, and the steps below are its commands. It needs `cosign` and `gh`, signed in, and runs on the downloaded directory:

```sh
scripts/release-check.sh --release v0.1.0 placket-v0.1.0
```

It ends `release-check: ok`, or `release-check: refused: <file>: <reason>`. It checks the signature and the provenance before it opens an archive or runs the binary in it. By hand, in the directory, in this order:

1. The signature on `checksums.txt`:

   ```sh
   cosign verify-blob --bundle checksums.txt.sigstore.json \
     --certificate-identity https://github.com/orilloai/placket/.github/workflows/release.yml@refs/heads/main \
     --certificate-oidc-issuer https://token.actions.githubusercontent.com \
     checksums.txt
   ```

2. The checksums: `shasum -a 256 -c checksums.txt`.
3. The provenance of each archive:

   ```sh
   gh attestation verify placket_0.1.0_linux_amd64.tar.gz --repo orilloai/placket \
     --cert-identity https://github.com/orilloai/placket/.github/workflows/release.yml@refs/heads/main \
     --cert-oidc-issuer https://token.actions.githubusercontent.com \
     --source-ref refs/heads/main --deny-self-hosted-runners
   ```

4. The version: unpack the archive for your platform and run `./placket version`. Its first line is `version v0.1.0`.

`install.sh` is checked with the rest: `release-check.sh` checks its line in `checksums.txt`, as `shasum -a 256 -c checksums.txt` does.

### Rebuild

A rebuild needs a git clone at the tag, since Go reads the version from git; a source tarball has no git information and builds `(devel)`. It needs exactly the Go that `go.mod`'s `toolchain` line names. That line is only a minimum: a newer Go installed locally would build with itself and give other bytes. So the build sets `GOTOOLCHAIN` to that line's version, and the `go` command fetches that Go when it is not the one installed. Build to a directory outside the clone, so the tree stays clean and Go stamps no `+dirty`:

```sh
git clone --branch v0.1.0 https://github.com/orilloai/placket.git
cd placket
OUT=$(mktemp -d)
TOOLCHAIN=$(sed -n 's/^toolchain //p' go.mod)
GOTOOLCHAIN=$TOOLCHAIN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o "$OUT/placket" ./cmd/placket
tar -xzOf ../placket-v0.1.0/placket_0.1.0_linux_amd64.tar.gz placket | cmp - "$OUT/placket"
```

`cmp` prints nothing when the two are the same bytes. Set `GOOS` and `GOARCH` for the archive to compare against: `linux` or `darwin`, `amd64` or `arm64`. The archive itself is rebuilt by the release tooling at the tag, `GOTOOLCHAIN=$TOOLCHAIN goreleaser release --snapshot --clean --skip=sign`, with the version of GoReleaser the release workflow pins: every time inside an archive is the commit's. A snapshot's archives are named `placket_<version>-SNAPSHOT-<commit>_<os>_<arch>.tar.gz`, not `placket_<version>_<os>_<arch>.tar.gz`, so compare the hashes platform by platform, not the lines of the two `checksums.txt`:

```sh
for p in linux_amd64 linux_arm64 darwin_amd64 darwin_arm64; do
  [ "$(grep "_$p.tar.gz\$" dist/checksums.txt | cut -d' ' -f1)" = \
    "$(grep "_$p.tar.gz\$" ../placket-v0.1.0/checksums.txt | cut -d' ' -f1)" ] && echo "$p: same" || echo "$p: differs"
done
```

## For the maintainer

### Cutting a release

The core and the binary are released at one version: each release tags the core `core/vX.Y.Z` and the root `vX.Y.Z`, and the binary is built against that core. One command prepares a release, and one merge makes it. The maintainer asks for a release, and loom, the automation that opens the project's pull requests, runs the command in a fresh clone of `main`, at the head of `origin`'s `main`, never in a clone of another branch, so the command and the script it runs are `main`'s own. Only then does it sign `gh` in as its GitHub App; it needs Go and `jq` too:

```sh
git clone --branch main https://github.com/orilloai/placket.git placket-release
cd placket-release
make release-prep VERSION=X.Y.Z
```

`DATE=YYYY-MM-DD` dates the release section another day than today. Loom runs it, not the maintainer, because `main` needs a code owner's approval given after the last push, and GitHub lets no one approve a pull request they opened: the maintainer, the only code owner, approves and merges the release pull request loom opens. Only loom and an admin may create a `core/v*` tag. It runs `scripts/release-prep.sh X.Y.Z`, which, in order:

1. Refuses a major version other than 0 or 1: the core's module path has no major version suffix such as `/v2`, so Go takes no other version of it, and a core tag of one could never be required, moved or deleted. It fetches `origin`'s `main` into `origin/main`, and the tags, and refuses, changing nothing, unless the working tree is clean, with no file git does not track, whatever `status.showUntrackedFiles` says; the clone is checked out at `origin/main`'s commit; `X.Y.Z` is above the latest `vX.Y.Z` tag and the latest `core/vX.Y.Z` tag; `CHANGELOG.md` at `origin/main` has entries under `Unreleased` and no section for `X.Y.Z`, as one whose release pull request merged and whose release stopped before it tagged `vX.Y.Z` would have, and the README a line `go get github.com/orilloai/placket/core@vX.Y.Z`; no branch `release-X.Y.Z` is on `origin`; and the jobs `ci` and `red-green-tests` of the `loom` workflow's run on the push of `origin/main` passed, as `gh` reads them. A `core/vX.Y.Z` tag in the clone that is not on `origin` as it is in the clone is refused too, and so is one left by an earlier run that is not annotated `placket core vX.Y.Z`.
2. Tags `origin/main` `core/vX.Y.Z`, annotated `placket core vX.Y.Z`, and pushes that tag alone, whatever `push.followTags` says. It does this every release, whether or not `core/` changed since the last core tag, so no one has to check. The tag can point at `origin/main` because the release pull request does not touch `core/`; it must exist before that pull request, since Go downloads only a tagged module version.
3. In a worktree of its own, detached at `origin/main`, drops any `replace` of the core, which the root may hold between releases, runs `go get github.com/orilloai/placket/core@vX.Y.Z` and `go mod tidy` at the root, and stops unless `go.mod` then requires the core at `vX.Y.Z` with no `replace` of it, as release-detect requires. It moves `CHANGELOG.md`'s `Unreleased` entries under `## [X.Y.Z] - YYYY-MM-DD`, and sets the README's `go get` line to `core@vX.Y.Z`, and commits that. It makes the same commit on GitHub through `gh api`, with no author and no signature, so GitHub signs it as the App, which `main` requires. It checks that the tree GitHub made is the commit's, and creates the branch `release-X.Y.Z` on `origin` only once GitHub reports the commit verified; nothing is pushed with git. The clone's own checkout, its files and its branches are never touched: the branch is made on `origin` alone and fetched into `origin/release-X.Y.Z`, so a branch of that name left in the clone stops no later run.
4. Opens the release pull request with `gh`, its body in the shape of the pull request template, and prints its URL.

The release pull request does three things only:

- it moves `CHANGELOG.md`'s `Unreleased` section under the new version, `## [X.Y.Z] - YYYY-MM-DD`, dated the day it merges;
- it bumps the root's `go.mod` to the core tag of the same version, `core/vX.Y.Z`, and the README's `go get` line with it;
- it marks the formats in `spec/frozen-formats.md` released at that version. The script does not: when a format changed since the last release, loom adds that to the branch before the maintainer approves, since a push by the maintainer would need another code owner's approval.

A step that fails after the core tag is pushed prints the tool's output and what is left. On a failure or an interrupt, the script removes its worktree, and deletes a core tag it made that did not reach `origin`, unless the tag in the clone is no longer the one it made. Run it again for the same version once the step can pass: a commit GitHub does not report verified creates no branch, and a run with `gh` signed in as the App then takes the core tag. When `release-X.Y.Z` was pushed but `gh` could not open the pull request, loom opens it by hand, for the reason above.

If a release pull request is abandoned after `core/vX.Y.Z` is pushed, the core tag stays, since no `core/v*` tag can be moved or deleted. Close the pull request and delete its branch on GitHub: a run for the same version then takes `core/vX.Y.Z` as it is when its commit's `core/` is `origin/main`'s, and refuses when `core/` differs, and the release takes the next version.

Approving the release pull request is the decision to release, the register's change included. Once it merges, the release workflow, `.github/workflows/release.yml`, does the rest in one run on the push to `main`. The job runs in the `release` environment, which admits `main` alone, so the token that signs and attests comes only from a run on `main`:

1. `scripts/release-detect.sh` reads the push. It prints `release X.Y.Z` when the push added exactly one version section and `vX.Y.Z` is not a tag; `resume X.Y.Z` when `vX.Y.Z` is a tag at the push and its release is missing or a draft; `not a release push` otherwise, and the run ends there. It refuses two new sections, a push that adds a second section of a version already in `CHANGELOG.md`, a version not above the latest tag, a version tagged at another commit, a push whose root `go.mod`, as `go mod edit -json` reads it, does not require `github.com/orilloai/placket/core` at `vX.Y.Z`, the release's own version, or whose `core/` is not the one at `core/vX.Y.Z`, as when a change to `core/` merged after the core tag, a section dated more than a day from the run, and any release while the repository is private.
2. For a release, the job builds the OpenSSL `.github/openssl.sh` pins, from its release tarball checked against the pinned SHA-256, and `make ci` runs at the commit with it, so `tests/test_independent.sh` checks the ML-DSA-87 signatures beside the Ed25519 ones and fails if it cannot (`vectors/README.md`). Then the workflow pushes the annotated tag `vX.Y.Z` at it.
3. GoReleaser builds the archives, the SBOMs and `checksums.txt`, signs it, and uploads them to a draft release whose notes are the version's section.
4. GitHub's build provenance is added for every archive and for `checksums.txt`.
5. The draft is published.

A run that failed is re-run from the Actions tab. It resumes at step 3: the tag is there and the release is a draft or missing, so it replaces the draft and carries on. The archives are reproducible, so signing again changes nothing they hold.

A push that release-detect refuses publishes nothing, and merging a fix to its section's date later does not help: that push adds no new section, so it is not a release push. To release the version after a refusal, for a date more than a day from the merge or a repository that was private, take it out and put it back: a pull request that moves the section's entries back under `Unreleased`, then a new release PR dated the day it merges. Or release the next version instead.

A refusal because `core/` at the push differs from `core/vX.Y.Z`'s, as when a change to `core/` merged between the core tag and the release merge, leaves the version's number used up, since `core/vX.Y.Z` cannot move, and the version's notes under a section that will never be published. The merge has already emptied `Unreleased`, so `release-prep.sh` refuses the next version until entries come back. Bring them back first: a pull request that moves the refused section's entries back under `Unreleased` and drops its heading, with any entries that arrived since beside them. Then run `release-prep.sh` for the next version. Preparing the next version before that pull request merges would publish it with only the entries that arrived since, and leave the refused version's notes under a version that is never released.

A `v*` tag pushed by hand starts nothing, and since no `v*` tag can be moved or deleted, its version number is used up: a release PR for it is refused as "a tag at another commit".

A release can be withdrawn from GitHub, but its signature in the public transparency log and its provenance records stay.

On every pull request, the workflow also builds a snapshot twice without signing, checks that the two builds' archives are the same bytes, and runs `scripts/release-check.sh --snapshot` on it, which also checks the checkout's `install.sh` against its line in `checksums.txt`, and the cask GoReleaser wrote, `dist/homebrew/Casks/placket.rb`: each URL names this release's archive for the platform of its block, each SHA-256 is that archive's line in `checksums.txt`, and its macOS step clears the quarantine mark of `placket`. It is not a required check.

### The Homebrew tap

The tap is the repository `orilloai/homebrew-tap`, which holds `Casks/placket.rb`. GoReleaser writes the cask and pushes it nowhere: the release only attaches it. Placket's own workflows hold no token for the tap. A workflow in the tap, on a schedule and by hand, takes the cask from placket's latest published release, so it only ever names published assets, and writes `zap :not_required` where GoReleaser writes a comment, which `brew style` refuses; checks the signature on that release's `checksums.txt` and that each of the cask's SHA-256s is an archive's line there; and brings it in with the tap's own token. When only the cask's version and its four SHA-256s change, the lines the signed `checksums.txt` vouches for, it pushes the cask to the tap's `main`; when anything else in the cask changes, such as an install step, it pushes the cask to `update-cask` and opens a pull request for the maintainer to review, since `placket.rb` itself is not signed. The tap's `main` has no ruleset yet, so nothing yet holds a person's push to `main` to that review, and the organization does not let GitHub Actions open pull requests, so in the second case the workflow fails after its push to `update-cask`, and the maintainer opens the pull request. The header comment of the workflow below says a ruleset lets GitHub Actions push past its review; that holds once the tap gains its ruleset and the workflow its own identity. It runs every hour, so the cask follows a release within the hour; running it by hand after a release brings it at once.

The tap's workflow, `.github/workflows/update.yml`:

```yaml
# Takes the cask from placket's latest published release, checks it against the release's signed
# checksums.txt, and brings it here. Hourly, and by hand, so the tap follows a release within the
# hour with no step after the release merge.
#
# A routine update, one in which only the version and the four SHA-256s change, is pushed to main:
# those are the lines the signed checksums.txt vouches for. Any other change, such as a new install
# step or URL, is opened as a pull request on update-cask for the maintainer to review, since
# placket.rb itself is not signed. The main ruleset lets GitHub Actions push past its review for the
# routine case.
name: update
on:
  schedule:
    - cron: "23 * * * *"
  workflow_dispatch:
permissions:
  contents: write
  pull-requests: write
concurrency:
  group: update
  cancel-in-progress: false
jobs:
  update:
    runs-on: ubuntu-24.04
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
      - uses: sigstore/cosign-installer@756fe2d284c7292c4e9b62c8a28f1e5629c59532 # v4.1.3
        with:
          cosign-release: v3.1.4
      - name: Take the cask from placket's latest published release
        env:
          GH_TOKEN: ${{ github.token }}
        run: |
          set -eu
          tag=$(gh release view --repo orilloai/placket --json tagName --jq .tagName)
          d=$RUNNER_TEMP/release
          gh release download "$tag" --repo orilloai/placket --dir "$d" \
            --pattern placket.rb --pattern checksums.txt --pattern checksums.txt.sigstore.json
          cosign verify-blob --bundle "$d/checksums.txt.sigstore.json" \
            --certificate-identity https://github.com/orilloai/placket/.github/workflows/release.yml@refs/heads/main \
            --certificate-oidc-issuer https://token.actions.githubusercontent.com \
            "$d/checksums.txt"
          # Each SHA-256 of the cask is an archive's line in checksums.txt, one for each of the four.
          sed -n 's/^ *sha256 "\([0-9a-f]\{64\}\)"$/\1/p' "$d/placket.rb" >"$d/sums"
          n=0
          while read -r s; do
            grep -q "^$s  placket_.*\.tar\.gz\$" "$d/checksums.txt" || { echo "::error::sha256 $s is no archive's line in checksums.txt"; exit 1; }
            n=$((n + 1))
          done <"$d/sums"
          [ "$n" -eq 4 ] || { echo "::error::the cask has $n SHA-256s, not 4"; exit 1; }
          # GoReleaser writes a comment where a cask with nothing to zap says so, which brew style
          # refuses (Cask/ZapNotRequired): the one line this tap writes otherwise than the release.
          sed 's/^  # No zap stanza required$/  zap :not_required/' "$d/placket.rb" >"$d/cask.rb"
          mkdir -p Casks
          if cmp -s "$d/cask.rb" Casks/placket.rb; then echo "the cask is already $tag's"; exit 0; fi
          git config user.name 'github-actions[bot]'
          git config user.email '41898282+github-actions[bot]@users.noreply.github.com'
          # The cask with its version and SHA-256 lines left out: what checksums.txt does not vouch for.
          shape() { grep -v -E '^ *(version "[^"]*"|sha256 "[0-9a-f]{64}")$' "$1" 2>/dev/null || true; }
          if [ -f Casks/placket.rb ] && [ "$(shape "$d/cask.rb")" = "$(shape Casks/placket.rb)" ]; then
            cp "$d/cask.rb" Casks/placket.rb
            git add Casks/placket.rb
            git commit -m "placket $tag"
            git push origin HEAD:main
            echo "pushed the cask of $tag: only its version and SHA-256s changed"
            exit 0
          fi
          # Anything else changed: a pull request for the maintainer, on one branch, refreshed in place.
          git switch -c update-cask
          cp "$d/cask.rb" Casks/placket.rb
          git add Casks/placket.rb
          git commit -m "placket $tag, with changes beyond its version and SHA-256s"
          git push --force origin update-cask
          if [ -z "$(gh pr list --head update-cask --state open --json number --jq '.[].number')" ]; then
            gh pr create --base main --head update-cask --title "placket $tag: the cask changes beyond its version and SHA-256s" \
              --body "The cask of placket $tag changes more than its version and its four SHA-256s, which the release's signed checksums.txt vouches for; the rest of placket.rb is not signed. Its SHA-256s were checked. Review the diff, then merge."
          fi
          echo "::notice::opened or refreshed the pull request on update-cask: the cask of $tag changes beyond its version and SHA-256s"
```

### Versions

- Tags are `vMAJOR.MINOR.PATCH`, for the binary and the root module alike. The first release is `v0.1.0`.
- The core module, `github.com/orilloai/placket/core`, has tags of its own, `core/vMAJOR.MINOR.PATCH`, and the core and the binary are tagged at the same version every release: `scripts/release-prep.sh` tags the core `core/vX.Y.Z` at `main` before the release pull request, whether or not the core changed, and the release workflow tags the binary `vX.Y.Z` when that pull request merges. So a core version may hold nothing new. Up to `v0.1.1`, the maintainer tagged the core by hand. GitHub refuses to move or delete a core tag, as it does a release tag. The release workflow names the version GoReleaser builds, so a release or a snapshot takes it only from a `vX.Y.Z` tag, never from a core tag.
- Between releases, the root module may require the core at `v0.0.0` replaced with `./core`, so a change to the core and the root lands in one pull request. A release requires the core of its own version at its tag, with no `replace`, and the core in the tree must be that tag's core (`root-module`, and release-detect checks it), so the binary is built against the core a Go user outside placket gets and holds every core change the release lists.
- The protocol's version and each frozen format's version are their own, in the register `spec/frozen-formats.md` (`format-change-noted`); each release's notes name them.
- Go's version is set in two places that change together: the `toolchain` line of `go.mod`, which the release workflow builds with, and `GO_VERSION` in `.github/workflows/loom.yml`, which `make ci` runs with.
- GoReleaser, cosign and syft are pinned by version in the release workflow; a change of any of them may change the archives' bytes, so it lands in its own pull request.
- OpenSSL, which `make ci` checks the vectors' signatures with, is pinned once, by version and the SHA-256 of its release tarball, in `.github/openssl.sh`, which both the release job and `loom.yml`'s `ci` job read. It is never fetched as the newest at build time: a newer one is a reviewed change to that pin, the checksum taken from openssl-library.org and the tarball's signature checked against the OpenSSL signing key that site names. It changes no archive's bytes.
