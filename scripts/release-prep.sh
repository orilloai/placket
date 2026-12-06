#!/bin/sh
# release-prep.sh: prepares a release of placket at version X.Y.Z (docs/release.md, "Cutting a
# release"). The maintainer runs it, in their own clone of placket whose remote origin is GitHub's,
# with git set up to sign as themselves, gh signed in, go and jq:
#
#   release-prep.sh X.Y.Z [--date YYYY-MM-DD]
#
# The core and the binary are released at one version, so every release tags the core, whether or
# not core/ changed since its last tag. In order:
#
# 1. It fetches origin, and refuses, before it changes anything, unless the working tree is clean;
#    X.Y.Z is above the latest vX.Y.Z tag and the latest core/vX.Y.Z tag; CHANGELOG.md has entries
#    under Unreleased and the README a line go get github.com/orilloai/placket/core@vX.Y.Z, both at
#    origin/main; no branch release-X.Y.Z is in this clone or on origin; and origin/main's checks ci
#    and red-green-tests passed, as gh reads them. A core/vX.Y.Z tag that is already there, left by an
#    earlier run for X.Y.Z, is taken when its commit's core/ is origin/main's, and refused otherwise:
#    no core tag can be moved, so the release then takes the next version.
# 2. It tags origin/main core/vX.Y.Z, annotated "placket core vX.Y.Z", and pushes the tag.
# 3. On a new branch, release-X.Y.Z from origin/main, it requires the core at vX.Y.Z in the root
#    module (go get, then go mod tidy), moves CHANGELOG.md's Unreleased entries under
#    "## [X.Y.Z] - DATE", DATE from --date or else today, and sets the README's go get line to
#    core@vX.Y.Z. It commits that as the user's own git does, so with their signature, and pushes the
#    branch.
# 4. It opens the release pull request with gh.
#
# It prints one line per step, "release-prep: <what it did>", the last one the pull request's URL. A
# refusal prints "release-prep: refused: <reason>" and exits 1, with nothing changed. A step that
# fails after the core tag is pushed prints the tool's output and "release-prep: failed: <step>: ...",
# puts the clone back on the branch it was on, deletes release-X.Y.Z unless it is on origin, and
# exits 1; a run for X.Y.Z again then takes the core tag as it is. A malformed argument prints
# "release-prep: usage: ..." and exits 2.
set -u

repo=orilloai/placket
core=github.com/orilloai/placket/core

usage() {
	echo "release-prep: usage: $1"
	exit 2
}
say() { echo "release-prep: $1"; }
refuse() {
	say "refused: $1"
	exit 1
}

version='' date=''
while [ $# -gt 0 ]; do
	case $1 in
	--date)
		[ $# -ge 2 ] || usage "--date YYYY-MM-DD"
		date=$2
		shift 2
		;;
	-*) usage "release-prep.sh X.Y.Z [--date YYYY-MM-DD]" ;;
	*)
		[ -z "$version" ] || usage "release-prep.sh X.Y.Z [--date YYYY-MM-DD]"
		version=$1
		shift
		;;
	esac
done
printf '%s\n' "$version" | grep -Eqx '(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)' ||
	usage "release-prep.sh X.Y.Z [--date YYYY-MM-DD]"
[ -n "$date" ] || date=$(date +%Y-%m-%d)
printf '%s\n' "$date" | grep -Eqx '[0-9]{4}-[0-9]{2}-[0-9]{2}' || usage "--date YYYY-MM-DD"
v=$version
branch=release-$v
tag=core/v$v

top=$(git rev-parse --show-toplevel 2>/dev/null) || refuse "not in a git clone"
cd "$top" || refuse "cannot enter $top"
tmp=$(mktemp -d) || refuse "cannot make a scratch directory"
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' INT TERM
log=$tmp/log

# versions <prefix>: the X.Y.Z of each tag <prefix>X.Y.Z, greatest last.
versions() {
	git tag -l "$1*" | sed -n "s|^$1\([0-9][0-9]*\.[0-9][0-9]*\.[0-9][0-9]*\)\$|\1|p" |
		sort -t. -k1,1n -k2,2n -k3,3n
}

# above <a> <b>: whether version a is greater than version b.
above() {
	awk -v a="$1" -v b="$2" 'BEGIN {
		split(a, x, "."); split(b, y, ".")
		for (i = 1; i <= 3; i++) { if (x[i] + 0 > y[i] + 0) exit 0; if (x[i] + 0 < y[i] + 0) exit 1 }
		exit 1 }'
}

# 1. The refusals, in order, before anything changes.
[ -z "$(git status --porcelain)" ] || refuse "the working tree has changes; commit or stash them first"
git fetch -q --tags origin main >"$log" 2>&1 || {
	sed 's/^/    | /' "$log"
	refuse "cannot fetch main and the tags from origin"
}
sha=$(git rev-parse -q --verify 'refs/remotes/origin/main^{commit}') || refuse "origin/main: no such branch"

latest=$(versions v | tail -n 1)
if [ -n "$latest" ] && ! above "$v" "$latest"; then
	refuse "$v is not above the latest tag v$latest"
fi
latest=$(versions core/v | tail -n 1)
if at=$(git rev-parse -q --verify "refs/tags/$tag^{commit}"); then
	# Left by an earlier run for this version: taken when it is the latest core tag and its core/ is
	# origin/main's.
	if above "$latest" "$v"; then
		refuse "$v is not above the latest core tag core/v$latest"
	fi
	[ "$(git rev-parse -q --verify "$at:core")" = "$(git rev-parse -q --verify "$sha:core")" ] ||
		refuse "$tag is at $at, whose core/ differs from origin/main's; release the next version"
else
	at=''
	if [ -n "$latest" ] && ! above "$v" "$latest"; then
		refuse "$v is not above the latest core tag core/v$latest"
	fi
fi

git show "$sha:CHANGELOG.md" 2>/dev/null | awk '/^## / { on = ($0 == "## Unreleased"); next } on && NF { found = 1 } END { exit !found }' ||
	refuse "CHANGELOG.md at origin/main has no entries under ## Unreleased"
git show "$sha:README.md" 2>/dev/null | grep -q "go get $core@v[0-9][0-9]*\.[0-9][0-9]*\.[0-9][0-9]*" ||
	refuse "README.md at origin/main has no line go get $core@vX.Y.Z"

git rev-parse -q --verify "refs/heads/$branch" >/dev/null &&
	refuse "a branch $branch is already in this clone; delete it first"
git ls-remote --heads origin "refs/heads/$branch" >"$log" 2>&1 || {
	sed 's/^/    | /' "$log"
	refuse "cannot list origin's branches"
}
[ -s "$log" ] && refuse "a branch $branch is already on origin; close its pull request and delete it first"

gh api "repos/$repo/commits/$sha/check-runs?per_page=100" >"$tmp/checks.json" 2>"$log" || {
	sed 's/^/    | /' "$log"
	refuse "cannot read origin/main's checks with gh"
}
for check in ci red-green-tests; do
	state=$(jq -r --arg n "$check" '[.check_runs[]? | select(.name == $n)] | max_by(.id) |
		if . == null then "missing" elif .status != "completed" then .status else .conclusion end' "$tmp/checks.json" 2>"$log") ||
		refuse "cannot read origin/main's checks with gh"
	[ "$state" = success ] || refuse "origin/main's check $check is $state, not success"
done
say "origin/main is $sha, and its checks ci and red-green-tests passed"

# 2. The core tag, every release.
if [ -z "$at" ]; then
	git tag -a "$tag" -m "placket core v$v" "$sha" >"$log" 2>&1 || {
		sed 's/^/    | /' "$log"
		refuse "cannot tag $tag"
	}
	if ! git push -q origin "refs/tags/$tag" >"$log" 2>&1; then
		sed 's/^/    | /' "$log"
		git tag -d "$tag" >/dev/null 2>&1
		refuse "cannot push $tag to origin"
	fi
	say "tagged $tag at $sha and pushed it"
else
	git push -q origin "refs/tags/$tag" >"$log" 2>&1 || {
		sed 's/^/    | /' "$log"
		refuse "cannot push $tag to origin"
	}
	say "$tag is already at $at, whose core/ is origin/main's, so this release takes it"
fi

# From here the core tag is pushed. fail <step>: prints the step's output, puts the clone back on the
# branch it was on, deletes the release branch unless it is on origin, and exits 1.
[ -n "$at" ] || at=$sha
start=$(git symbolic-ref -q --short HEAD || git rev-parse HEAD)
fail() {
	sed 's/^/    | /' "$log"
	git reset -q --hard >/dev/null 2>&1
	git checkout -q "$start" >/dev/null 2>&1
	if [ -n "$(git ls-remote --heads origin "refs/heads/$branch" 2>/dev/null)" ]; then
		say "failed: $1: $tag and the branch $branch are pushed; open the pull request by hand"
	else
		git branch -q -D "$branch" >/dev/null 2>&1
		say "failed: $1: $tag is pushed; run release-prep.sh $v again once $1 can pass"
	fi
	exit 1
}

# 3. The release branch.
git checkout -q -b "$branch" "$sha" >"$log" 2>&1 || fail "git checkout"
go get "$core@v$v" >"$log" 2>&1 || fail "go get"
go mod tidy >"$log" 2>&1 || fail "go mod tidy"
required=$(awk '{ sub(/\/\/.*/, "") }
	block && $1 == ")" { block = 0; next }
	$1 == "require" && $2 == "(" { block = 1; next }
	block && $1 == c { print $2 }
	!block && $1 == "require" && $2 == c { print $3 }' c="$core" go.mod)
[ "$required" = "v$v" ] || { echo "go.mod requires core $required" >"$log"; fail "go.mod"; }
awk -v h="## [$v] - $date" '{ print } $0 == "## Unreleased" && !done { print ""; print h; done = 1 }' CHANGELOG.md >"$tmp/changelog" &&
	cat "$tmp/changelog" >CHANGELOG.md || fail "CHANGELOG.md"
sed "s|go get $core@v[0-9][0-9]*\.[0-9][0-9]*\.[0-9][0-9]*|go get $core@v$v|" README.md >"$tmp/readme" &&
	cat "$tmp/readme" >README.md || fail "README.md"
title="Release placket $v, built against core v$v"
{ git add CHANGELOG.md README.md go.mod go.sum && git commit -q -m "$title"; } >"$log" 2>&1 || fail "git commit"
say "$branch: the root requires core v$v, CHANGELOG.md's Unreleased entries are under $v, dated $date, and the README's go get names core@v$v"
git push -q -u origin "$branch" >"$log" 2>&1 || fail "git push"
say "pushed $branch"

# 4. The release pull request.
body="Releases placket $v. It moves CHANGELOG.md's Unreleased entries under $v, dated $date, and builds the binary against the core at $tag, tagged at $at. Merging it releases $v (docs/release.md).

If a frozen format changed since the last release, mark it released in $v in spec/frozen-formats.md on this branch before merging."
url=$(gh pr create --repo "$repo" --base main --head "$branch" --title "$title" --body "$body" 2>"$log") || fail "gh pr create"
say "opened $url"
