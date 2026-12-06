#!/bin/sh
# scripts/release-detect.sh says whether a push to main is a release (docs/release.md): a release when
# the push adds one version section to CHANGELOG.md, a resume when that version's tag is at the push
# and its release is missing or a draft, and otherwise not a release push, or a refusal with its
# reason. A release or a resume is refused when the push's go.mod does not require the core at the
# release's own version, or when its core/ is not the one that version's core tag holds.
#
# Each case builds a small git repository at run time and runs the script in it, checking the exact
# line it prints, its exit code and the notes it writes.
set -u

root=$(cd "$(dirname "$0")/.." && pwd)
detect=$root/scripts/release-detect.sh
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' INT TERM
failed=0
out=$tmp/out
repo=$tmp/repo

g() { git -C "$repo" -c user.name=placket -c user.email=placket@example.invalid -c commit.gpgsign=false -c tag.gpgsign=false "$@"; }

# fresh: a repository whose first commit holds a changelog with an Unreleased section only, and a
# core.
fresh() {
	rm -rf "$repo"
	mkdir -p "$repo/core"
	g init -q
	printf '# Changelog\n\n## [Unreleased]\n\n- Something new.\n' >"$repo/CHANGELOG.md"
	printf 'module github.com/orilloai/placket/core\n\ngo 1.27\n' >"$repo/core/go.mod"
	g add -A
	g commit -q -m first
}

# commit <message>: commits the tree as it is, and prints the commit.
commit() {
	g add -A
	g commit -q -m "$1"
	g rev-parse HEAD
}

# release_section <version> <date>: the changelog with the Unreleased section moved under <version>,
# above the sections already there, go.mod requiring the core at v<version>, and core/v<version>
# tagged at the commit the release is made on, unless it is a tag already.
release_section() {
	g rev-parse -q --verify "refs/tags/core/v$1" >/dev/null || g tag -a "core/v$1" -m "placket core v$1"
	printf 'module github.com/orilloai/placket\n\ngo 1.27\n\nrequire github.com/orilloai/placket/core v%s\n' "$1" >"$repo/go.mod"
	{
		printf '# Changelog\n\n## [Unreleased]\n\n## [%s] - %s\n\n### Added\n\n- Something new.\n- `placket version`.\n\n' "$1" "$2"
		sed -n '/^## \[[0-9]/,$p' "$repo/CHANGELOG.md"
	} >"$tmp/changelog"
	mv "$tmp/changelog" "$repo/CHANGELOG.md"
}

# expect <name> <exit> <line> <args>...: the script, run in the repository, prints exactly <line> and
# exits <exit>.
expect() {
	name=$1 code=$2 want=$3
	shift 3
	(cd "$repo" && sh "$detect" "$@") >"$out" 2>&1
	got=$?
	if [ "$got" -ne "$code" ] || [ "$(cat "$out")" != "$want" ]; then
		echo "FAIL $name: want exit $code and '$want', got exit $got"
		sed 's/^/    | /' "$out"
		failed=1
		return 1
	fi
	echo "ok   $name"
}

notes=$tmp/notes.md
printf '### Added\n\n- Something new.\n- `placket version`.\n' >"$tmp/want-notes"

# D1: a push that adds one section, with no tag yet, is a release, and its notes are the section's body.
fresh
before=$(g rev-parse HEAD)
release_section 0.1.0 2026-12-01
after=$(commit 'Release 0.1.0')
if expect "a push that adds one section is a release" 0 "release 0.1.0" \
	--before "$before" --after "$after" --today 2026-12-01 --release-state none --notes "$notes"; then
	if ! cmp -s "$notes" "$tmp/want-notes"; then
		echo "FAIL the notes are not the section's body"
		diff "$tmp/want-notes" "$notes" | sed 's/^/    | /'
		failed=1
	else
		echo "ok   the notes are the section's body"
	fi
fi
expect "a section dated the day before is a release" 0 "release 0.1.0" \
	--before "$before" --after "$after" --today 2026-12-02 --release-state none

# D2: the same push, its tag at it and its release a draft or missing, a week later, is a resume.
g tag -a v0.1.0 -m v0.1.0 "$after"
rm -f "$notes"
if expect "a tagged push whose release is a draft is a resume" 0 "resume 0.1.0" \
	--before "$before" --after "$after" --today 2026-12-08 --release-state draft --notes "$notes"; then
	if ! cmp -s "$notes" "$tmp/want-notes"; then
		echo "FAIL the resume's notes are not the section's body"
		failed=1
	fi
fi
expect "a tagged push with no release is a resume" 0 "resume 0.1.0" \
	--before "$before" --after "$after" --today 2026-12-08 --release-state none

# D3: published already, or no section added, is not a release push.
expect "a tagged push whose release is published is not a release push" 0 "not a release push" \
	--before "$before" --after "$after" --today 2026-12-08 --release-state published
echo more >"$repo/README.md"
next=$(commit 'Not a release')
expect "a push that adds no section is not a release push" 0 "not a release push" \
	--before "$after" --after "$next" --today 2026-12-08 --release-state none
expect "a push that adds no section is not a release push in a private repository" 0 "not a release push" \
	--before "$after" --after "$next" --today 2026-12-08 --release-state none --private
printf '\n- A fix.\n' >>"$repo/CHANGELOG.md"
edited=$(commit 'An edit under a released section')
expect "a push that edits a released section is not a release push" 0 "not a release push" \
	--before "$next" --after "$edited" --today 2026-12-08 --release-state none

# A second release, above the first: its notes stop at the first release's heading.
release_section 0.2.0 2026-12-09
second=$(commit 'Release 0.2.0')
rm -f "$notes"
if expect "a second release above the first is a release" 0 "release 0.2.0" \
	--before "$edited" --after "$second" --today 2026-12-09 --release-state none --notes "$notes"; then
	if ! cmp -s "$notes" "$tmp/want-notes"; then
		echo "FAIL the second release's notes are not its own section's body"
		diff "$tmp/want-notes" "$notes" | sed 's/^/    | /'
		failed=1
	else
		echo "ok   the second release's notes stop at the first release's heading"
	fi
fi

# D4: the refusals.
fresh
before=$(g rev-parse HEAD)
release_section 0.1.0 2026-12-01
release_section 0.1.1 2026-12-01
after=$(commit 'Two releases')
expect "two new sections are refused" 1 "release: refused: 2 new version sections" \
	--before "$before" --after "$after" --today 2026-12-01 --release-state none

fresh
g tag -a v0.2.0 -m v0.2.0
before=$(g rev-parse HEAD)
release_section 0.1.0 2026-12-01
after=$(commit 'An older release')
expect "a version below the latest tag is refused" 1 "release: refused: 0.1.0 is not above the latest tag v0.2.0" \
	--before "$before" --after "$after" --today 2026-12-01 --release-state none
g tag -d v0.2.0 >/dev/null
g tag -a v0.1.0 -m v0.1.0 "$before"
expect "a version tagged at another commit is refused" 1 "release: refused: v0.1.0 is a tag at another commit" \
	--before "$before" --after "$after" --today 2026-12-01 --release-state none
g tag -d v0.1.0 >/dev/null
g tag -a v0.1.0-rc.1 -m rc "$before"
g tag -a v0.0.9 -m v0.0.9 "$before"
expect "a version above the latest tag is a release" 0 "release 0.1.0" \
	--before "$before" --after "$after" --today 2026-12-01 --release-state none
g tag -a v0.1.0 -m v0.1.0 "$after"
g tag -a v0.1.1 -m v0.1.1 "$before"
expect "a resume below the latest tag is refused" 1 "release: refused: 0.1.0 is not above the latest tag v0.1.1" \
	--before "$before" --after "$after" --today 2026-12-01 --release-state draft
g tag -d v0.1.0 v0.1.1 >/dev/null
expect "a section dated two days after today is refused" 1 "release: refused: 0.1.0 is dated 2026-12-01, more than one day from 2026-11-29" \
	--before "$before" --after "$after" --today 2026-11-29 --release-state none
expect "a section dated two days before today is refused" 1 "release: refused: 0.1.0 is dated 2026-12-01, more than one day from 2026-12-03" \
	--before "$before" --after "$after" --today 2026-12-03 --release-state none
expect "a section dated across a month is a release" 0 "release 0.1.0" \
	--before "$before" --after "$after" --today 2026-11-30 --release-state none
expect "a release in a private repository is refused" 1 "release: refused: repository is private" \
	--before "$before" --after "$after" --today 2026-12-01 --release-state none --private
g tag -a v0.1.0 -m v0.1.0 "$after"
expect "a resume in a private repository is refused" 1 "release: refused: repository is private" \
	--before "$before" --after "$after" --today 2026-12-01 --release-state draft --private
g tag -d v0.1.0 >/dev/null

echo more >"$repo/README.md"
plain=$(commit 'No section')
g tag -a v0.3.0 -m v0.3.0 "$plain"
expect "a tag at a push whose changelog has no section for it is refused" 1 \
	"release: refused: v0.3.0 is a tag at this push, and CHANGELOG.md has no section for 0.3.0" \
	--before "$after" --after "$plain" --today 2026-12-01 --release-state none

# A push whose before is the zero commit reads as one from an empty tree.
fresh
release_section 0.1.0 2026-12-31
after=$(commit 'A release at the year end')
expect "a section dated a day before a new year is a release" 0 "release 0.1.0" \
	--before 0000000000000000000000000000000000000000 --after "$after" --today 2027-01-01 --release-state none

# Arguments that cannot be read are a usage error.
expect "a release state that is not one of the three is refused" 2 "release-detect: usage: --release-state none|draft|published" \
	--before "$before" --after "$after" --today 2026-12-01 --release-state maybe
expect "a day that is not a date is refused" 2 "release-detect: usage: --today YYYY-MM-DD" \
	--before "$before" --after "$after" --today 12/01/2026 --release-state none

# A changelog that ends with link references: the notes stop at the first of them.
fresh
before=$(g rev-parse HEAD)
release_section 0.1.0 2026-12-01
printf '[Unreleased]: https://github.com/orilloai/placket/compare/v0.1.0...HEAD\n[0.1.0]: https://github.com/orilloai/placket/releases/tag/v0.1.0\n' >>"$repo/CHANGELOG.md"
after=$(commit 'Release 0.1.0, with links')
rm -f "$notes"
if expect "a changelog ending with link references is a release" 0 "release 0.1.0" \
	--before "$before" --after "$after" --today 2026-12-01 --release-state none --notes "$notes"; then
	if ! cmp -s "$notes" "$tmp/want-notes"; then
		echo "FAIL the notes take in the link references"
		diff "$tmp/want-notes" "$notes" | sed 's/^/    | /'
		failed=1
	else
		echo "ok   the notes stop at the link references"
	fi
fi

# Versions compare by number, part by part, not as text: v0.10.0 is above v0.9.0.
fresh
g tag -a v0.9.0 -m v0.9.0
g tag -a v0.10.0 -m v0.10.0
before=$(g rev-parse HEAD)
release_section 0.9.1 2026-12-01
after=$(commit 'Release 0.9.1')
expect "a version below a latest tag that is greater by number, not as text, is refused" 1 \
	"release: refused: 0.9.1 is not above the latest tag v0.10.0" \
	--before "$before" --after "$after" --today 2026-12-01 --release-state none
fresh
g tag -a v0.9.0 -m v0.9.0
before=$(g rev-parse HEAD)
release_section 0.10.0 2026-12-01
after=$(commit 'Release 0.10.0')
expect "a version above the latest tag by number, not as text, is a release" 0 "release 0.10.0" \
	--before "$before" --after "$after" --today 2026-12-01 --release-state none

# dated <date> <today> <exit> <line> <name>: a push that adds section 0.1.0 dated <date>, run on
# <today>, prints <line> and exits <exit>. The cases cross the end of February in a common year, a
# leap year, a century year that is not a leap year and one that is.
dated() {
	fresh
	before=$(g rev-parse HEAD)
	release_section 0.1.0 "$1"
	after=$(commit "Release 0.1.0 on $1")
	expect "$5" "$3" "$4" --before "$before" --after "$after" --today "$2" --release-state none
}
dated 2027-02-28 2027-03-01 0 "release 0.1.0" \
	"a section dated the day before March 1 in a common year is a release"
dated 2028-02-28 2028-03-01 1 "release: refused: 0.1.0 is dated 2028-02-28, more than one day from 2028-03-01" \
	"a section dated two days before March 1 in a leap year is refused"
dated 2028-02-29 2028-03-01 0 "release 0.1.0" \
	"a section dated February 29, the day before March 1 in a leap year, is a release"
dated 2100-02-28 2100-03-01 0 "release 0.1.0" \
	"a section dated the day before March 1 in a century year that is not a leap year is a release"
dated 2000-02-28 2000-03-01 1 "release: refused: 0.1.0 is dated 2000-02-28, more than one day from 2000-03-01" \
	"a section dated two days before March 1 in a century year that is a leap year is refused"

# D5: the core the push's go.mod requires. A release builds the binary against the core of its own
# version, so a push whose go.mod requires another core, or none, is refused, as a release and as a
# resume.
fresh
before=$(g rev-parse HEAD)
release_section 0.2.0 2026-12-01
printf 'module github.com/orilloai/placket\n\ngo 1.27\n\nrequire github.com/orilloai/placket/core v0.1.0\n' >"$repo/go.mod"
after=$(commit 'Release 0.2.0, against core v0.1.0')
expect "a release whose go.mod requires another core is refused" 1 \
	"release: refused: go.mod requires core v0.1.0, not v0.2.0" \
	--before "$before" --after "$after" --today 2026-12-01 --release-state none
g tag -a v0.2.0 -m v0.2.0 "$after"
expect "a resume whose go.mod requires another core is refused" 1 \
	"release: refused: go.mod requires core v0.1.0, not v0.2.0" \
	--before "$before" --after "$after" --today 2026-12-01 --release-state draft
g tag -d v0.2.0 >/dev/null

printf 'module github.com/orilloai/placket\n\ngo 1.27\n\nrequire github.com/orilloai/placket/core v0.2.0-rc.1 // indirect\n' >"$repo/go.mod"
after=$(commit 'Release 0.2.0, against a core pre-release')
expect "a release whose go.mod requires a pre-release of its core is refused" 1 \
	"release: refused: go.mod requires core v0.2.0-rc.1, not v0.2.0" \
	--before "$before" --after "$after" --today 2026-12-01 --release-state none

printf 'module github.com/orilloai/placket\n\ngo 1.27\n\nrequire example.com/other v0.2.0\n' >"$repo/go.mod"
after=$(commit 'Release 0.2.0, with no core')
expect "a release whose go.mod requires no core is refused" 1 \
	"release: refused: go.mod does not require core v0.2.0" \
	--before "$before" --after "$after" --today 2026-12-01 --release-state none

g rm -q go.mod
after=$(commit 'Release 0.2.0, with no go.mod')
expect "a release with no go.mod is refused" 1 \
	"release: refused: go.mod does not require core v0.2.0" \
	--before "$before" --after "$after" --today 2026-12-01 --release-state none

# The core in a require block, beside another module and a comment, is read as a lone require is;
# a commented-out require is not.
printf 'module github.com/orilloai/placket\n\ngo 1.27\n\n// require github.com/orilloai/placket/core v0.1.0\n\nrequire (\n\texample.com/other v0.1.0\n\tgithub.com/orilloai/placket/core v0.2.0 // the core\n)\n' >"$repo/go.mod"
after=$(commit 'Release 0.2.0, the core in a block')
expect "a release whose go.mod requires its core in a block is a release" 0 "release 0.2.0" \
	--before "$before" --after "$after" --today 2026-12-01 --release-state none
printf 'module github.com/orilloai/placket\n\ngo 1.27\n\nrequire (\n\tgithub.com/orilloai/placket/core v0.1.0\n)\n' >"$repo/go.mod"
after=$(commit 'Release 0.2.0, another core in a block')
expect "a release whose go.mod requires another core in a block is refused" 1 \
	"release: refused: go.mod requires core v0.1.0, not v0.2.0" \
	--before "$before" --after "$after" --today 2026-12-01 --release-state none

# go.mod read as Go reads it: a module path and version quoted, alone or in a block, are the same
# requirement as bare ones; a path quoted with an escape in it is the path it spells.
printf 'module "github.com/orilloai/placket"\n\ngo 1.27\n\nrequire "github.com/orilloai/placket/core" "v0.2.0"\n' >"$repo/go.mod"
after=$(commit 'Release 0.2.0, the core quoted')
expect "a release whose go.mod requires its core quoted is a release" 0 "release 0.2.0" \
	--before "$before" --after "$after" --today 2026-12-01 --release-state none
printf 'module github.com/orilloai/placket\n\ngo 1.27\n\nrequire (\n\t"github.com/orilloai/placket/\\x63ore" v0.2.0 // the core\n)\n' >"$repo/go.mod"
after=$(commit 'Release 0.2.0, the core quoted in a block')
expect "a release whose go.mod requires its core quoted in a block is a release" 0 "release 0.2.0" \
	--before "$before" --after "$after" --today 2026-12-01 --release-state none
printf 'module github.com/orilloai/placket\n\ngo 1.27\n\nrequire "github.com/orilloai/placket/core" "v0.1.0"\n' >"$repo/go.mod"
after=$(commit 'Release 0.2.0, another core quoted')
expect "a release whose go.mod requires another core quoted is refused" 1 \
	"release: refused: go.mod requires core v0.1.0, not v0.2.0" \
	--before "$before" --after "$after" --today 2026-12-01 --release-state none
# Two requirements of the core: Go keeps both, and neither alone is the release's.
printf 'module github.com/orilloai/placket\n\ngo 1.27\n\nrequire github.com/orilloai/placket/core v0.2.0\nrequire github.com/orilloai/placket/core v0.1.0\n' >"$repo/go.mod"
after=$(commit 'Release 0.2.0, the core required twice')
expect "a release whose go.mod requires its core twice is refused" 1 \
	"release: refused: go.mod requires core v0.2.0 v0.1.0, not v0.2.0" \
	--before "$before" --after "$after" --today 2026-12-01 --release-state none
# A replace of the core, with or without a version, its path bare or quoted, is refused beside the
# release's own require, as a release and as a resume.
printf 'module github.com/orilloai/placket\n\ngo 1.27\n\nrequire github.com/orilloai/placket/core v0.2.0\n\nreplace github.com/orilloai/placket/core => ../elsewhere\n' >"$repo/go.mod"
after=$(commit 'Release 0.2.0, the core replaced with a directory')
expect "a release whose go.mod replaces its core with a directory is refused" 1 \
	"release: refused: go.mod replaces core v0.2.0 with ../elsewhere" \
	--before "$before" --after "$after" --today 2026-12-01 --release-state none
g tag -a v0.2.0 -m v0.2.0 "$after"
expect "a resume whose go.mod replaces its core is refused" 1 \
	"release: refused: go.mod replaces core v0.2.0 with ../elsewhere" \
	--before "$before" --after "$after" --today 2026-12-01 --release-state draft
g tag -d v0.2.0 >/dev/null
printf 'module github.com/orilloai/placket\n\ngo 1.27\n\nrequire github.com/orilloai/placket/core v0.2.0\n\nreplace (\n\t"github.com/orilloai/placket/\\x63ore" v0.2.0 => example.com/fork v0.2.1 // a fork\n)\n' >"$repo/go.mod"
after=$(commit 'Release 0.2.0, the core quoted and replaced with a module')
expect "a release whose go.mod replaces its core, quoted, with a module is refused" 1 \
	"release: refused: go.mod replaces core v0.2.0 with example.com/fork v0.2.1" \
	--before "$before" --after "$after" --today 2026-12-01 --release-state none
# A go.mod Go cannot parse is refused, not read as requiring no core.
printf 'module github.com/orilloai/placket\n\nrequire `github.com/orilloai/placket/core` v0.2.0\n' >"$repo/go.mod"
after=$(commit 'Release 0.2.0, a go.mod Go cannot parse')
expect "a release whose go.mod Go cannot parse is refused" 1 \
	"release: refused: cannot read go.mod with go mod edit" \
	--before "$before" --after "$after" --today 2026-12-01 --release-state none

# D6: the core the push holds. core/vX.Y.Z is tagged before the release pull request, so a change to
# core/ that merges in between would leave the binary without it: such a push is refused, as a
# release and as a resume, and so is one with no core tag of its version, or no core/.
fresh
before=$(g rev-parse HEAD)
release_section 0.2.0 2026-12-01
printf 'package x\n' >"$repo/core/x.go"
after=$(commit 'Release 0.2.0, after a core change merged past its core tag')
expect "a release whose core/ changed since its core tag is refused" 1 \
	"release: refused: core/ at the push differs from core/v0.2.0's, at $before; release the next version" \
	--before "$before" --after "$after" --today 2026-12-01 --release-state none
g tag -a v0.2.0 -m v0.2.0 "$after"
expect "a resume whose core/ changed since its core tag is refused" 1 \
	"release: refused: core/ at the push differs from core/v0.2.0's, at $before; release the next version" \
	--before "$before" --after "$after" --today 2026-12-01 --release-state draft
g tag -d v0.2.0 >/dev/null
g tag -d core/v0.2.0 >/dev/null
g tag -a core/v0.2.0 -m "placket core v0.2.0" "$after"
expect "a release whose core/ is its core tag's, at another commit, is a release" 0 "release 0.2.0" \
	--before "$before" --after "$after" --today 2026-12-01 --release-state none
g tag -d core/v0.2.0 >/dev/null
expect "a release with no core tag of its version is refused" 1 "release: refused: core/v0.2.0 is not a tag" \
	--before "$before" --after "$after" --today 2026-12-01 --release-state none
g tag -a core/v0.2.0 -m "placket core v0.2.0" "$after"
g rm -q -r core
nocore=$(commit 'Release 0.2.0, with no core')
expect "a release with no core/ is refused" 1 "release: refused: the push has no core/" \
	--before "$before" --after "$nocore" --today 2026-12-01 --release-state none

# D7: a second section of a version. A release pull request for a version whose section merged with
# no tag, as when its release stopped before it tagged, adds a second section of it: refused, not
# taken for no release. A push that leaves a version's two sections as they were is not a release.
fresh
release_section 0.2.0 2026-12-01
before=$(commit 'Release 0.2.0, its release stopped before the tag')
printf '\n- Something since.\n' >>"$repo/CHANGELOG.md"
release_section 0.2.0 2026-12-03
after=$(commit 'Release 0.2.0 again')
expect "a push that adds a second section of a version is refused" 1 \
	"release: refused: CHANGELOG.md has a second section for 0.2.0" \
	--before "$before" --after "$after" --today 2026-12-03 --release-state none
printf 'A note.\n' >"$repo/NOTES.md"
later=$(commit 'A change beside the two sections')
expect "a push that leaves a version's two sections as they were is not a release push" 0 "not a release push" \
	--before "$after" --after "$later" --today 2026-12-03 --release-state none

exit $failed
