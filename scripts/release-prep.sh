#!/bin/sh
# release-prep.sh: prepares a release of placket at version X.Y.Z (docs/release.md, "Cutting a
# release"). Loom runs it when the maintainer asks for a release, in a fresh clone of placket's main
# whose remote origin is GitHub's, with gh signed in as its GitHub App, go and jq. The maintainer
# approves and merges the pull request it opens; GitHub lets no one approve a pull request they
# opened:
#
#   release-prep.sh X.Y.Z [--date YYYY-MM-DD]
#
# The core and the binary are released at one version, so every release tags the core, whether or
# not core/ changed since its last tag. In order:
#
# 1. It refuses a major version other than 0 or 1, which Go cannot take of the core. It fetches
#    origin's main into origin/main, and the tags, and refuses, before it changes anything, unless the
#    working tree is clean, a file git does not track included; the clone is checked out at
#    origin/main, so the script and the Makefile that ran it are main's own; X.Y.Z is above the
#    latest vX.Y.Z tag and the latest core/vX.Y.Z tag; CHANGELOG.md has entries under Unreleased and
#    no section for X.Y.Z, and the README a line go get github.com/orilloai/placket/core@vX.Y.Z, both
#    at origin/main; no branch release-X.Y.Z is on origin; and the jobs ci and red-green-tests of the
#    loom workflow's run on the push of origin/main passed, as gh reads them.
#    A core/vX.Y.Z tag that is already on origin, left by an earlier run for X.Y.Z, is taken when its
#    commit's core/ is origin/main's, and refused otherwise: no core tag can be moved, so the release
#    then takes the next version; so is one that is not annotated "placket core vX.Y.Z". A
#    core/vX.Y.Z tag in this clone that is not on origin is refused.
# 2. It tags origin/main core/vX.Y.Z, annotated "placket core vX.Y.Z", and pushes that tag alone.
# 3. In a worktree of its own, detached at origin/main, it drops any replace of the core and requires
#    the core at vX.Y.Z in the root module (go get, then go mod tidy), and fails unless go.mod then
#    requires the core at vX.Y.Z with no replace of it; it moves CHANGELOG.md's Unreleased entries
#    under "## [X.Y.Z] - DATE", DATE from --date or else today, and sets the README's go get line to
#    core@vX.Y.Z, and commits that. It makes the same commit on GitHub through gh api, with no author
#    and no signature, so GitHub signs it as the App; it checks the tree GitHub made is the commit's,
#    and creates the branch release-X.Y.Z on origin only once GitHub reports the commit verified. The
#    clone's own checkout and its branches are never touched: release-X.Y.Z is made on origin alone,
#    and fetched into origin/release-X.Y.Z.
# 4. It opens the release pull request with gh, its body in the shape of the pull request template.
#
# It prints one line per step, "release-prep: <what it did>", the last one the pull request's URL. A
# refusal prints "release-prep: refused: <reason>" and exits 1, with nothing changed. A step that
# fails after the core tag is pushed prints the tool's output and "release-prep: failed: <step>: ...",
# and exits 1; an interrupt prints "release-prep: interrupted" and exits 1. Either way the script
# removes its worktree, and deletes the core tag it made unless it reached origin, so a run for X.Y.Z
# again then tags the core or takes its tag. A
# malformed argument, or a date that is not a day of the calendar alone on one line, prints
# "release-prep: usage: ..." and exits 2, before anything is tagged.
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
# oneline <text>: whether the text is one line, with no newline in it or at its end, so that a check
# of its lines with grep -x reads all of it.
oneline() {
	case $1 in
	*'
'*) return 1 ;;
	esac
}
oneline "$version" && printf '%s\n' "$version" | grep -Eqx '(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)' ||
	usage "release-prep.sh X.Y.Z [--date YYYY-MM-DD]"
[ -n "$date" ] || date=$(date +%Y-%m-%d)
# A day of the calendar, and nothing before or after it: the month 01 to 12, and the day within that
# month, February 29 in a leap year alone.
oneline "$date" && printf '%s\n' "$date" | grep -Eqx '[0-9]{4}-[0-9]{2}-[0-9]{2}' && awk -v s="$date" 'BEGIN {
	y = substr(s, 1, 4) + 0; m = substr(s, 6, 2) + 0; d = substr(s, 9, 2) + 0
	split("31 28 31 30 31 30 31 31 30 31 30 31", n, " ")
	if (y % 4 == 0 && (y % 100 != 0 || y % 400 == 0)) n[2] = 29
	exit !(m >= 1 && m <= 12 && d >= 1 && d <= n[m]) }' || usage "--date YYYY-MM-DD"
# The core's module path has no major version suffix such as /v2, so Go takes only its v0 and v1
# versions: a core tag of any other major version could never be required, nor moved or deleted.
case $version in
0.* | 1.*) ;;
*) refuse "$version: Go takes only v0 and v1 of the core, whose module path has no major version suffix" ;;
esac
v=$version
branch=release-$v
tag=core/v$v

top=$(git rev-parse --show-toplevel 2>/dev/null) || refuse "not in a git clone"
cd "$top" || refuse "cannot enter $top"
tmp=$(mktemp -d) || refuse "cannot make a scratch directory"
wt=$tmp/release
# ourtag: the tag object this run made as the core tag in this clone, set only once git made it,
# and cleared once it reached origin.
ourtag=''
# On any exit the worktree is removed, and the core tag while it is still the one this run made and
# has not reached origin, so that a run again does not find it left in the clone, and a tag another
# run made is never deleted. The clone's own checkout and branches are never touched.
cleanup() {
	git -C "$top" worktree remove --force "$wt" >/dev/null 2>&1
	rm -rf "$tmp"
	git -C "$top" worktree prune >/dev/null 2>&1
	[ -z "$ourtag" ] || git -C "$top" update-ref -d "refs/tags/$tag" "$ourtag" >/dev/null 2>&1
}
trap cleanup EXIT
trap 'say interrupted; exit 1' INT TERM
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

# 1. The refusals, in order, before anything changes; the major version's is above.
# Every file git does not track counts, whatever status.showUntrackedFiles says.
status=$(git status --porcelain --untracked-files=all 2>"$log") || {
	sed 's/^/    | /' "$log"
	refuse "cannot read the working tree's status"
}
[ -z "$status" ] || refuse "the working tree has changes; commit or stash them first"
git fetch -q --tags origin '+refs/heads/main:refs/remotes/origin/main' >"$log" 2>&1 || {
	sed 's/^/    | /' "$log"
	refuse "cannot fetch main and the tags from origin"
}
sha=$(git rev-parse -q --verify 'refs/remotes/origin/main^{commit}') || refuse "origin/main: no such branch"
# The script and the Makefile that ran it are origin's main's own: the clone is checked out there.
head=$(git rev-parse -q --verify 'HEAD^{commit}') || head=none
[ "$head" = "$sha" ] || refuse "the clone is at $head, not origin/main's $sha; run it in a fresh clone of main"

latest=$(versions v | tail -n 1)
if [ -n "$latest" ] && ! above "$v" "$latest"; then
	refuse "$v is not above the latest tag v$latest"
fi
latest=$(versions core/v | tail -n 1)
if at=$(git rev-parse -q --verify "refs/tags/$tag^{commit}"); then
	# Left by an earlier run for this version: taken when it is on origin as it is here, it is the
	# latest core tag, it is annotated as this script annotates it, and its core/ is origin/main's.
	git ls-remote --tags --refs origin "refs/tags/$tag" >"$log" 2>&1 || {
		sed 's/^/    | /' "$log"
		refuse "cannot list origin's tags"
	}
	[ "$(awk -v r="refs/tags/$tag" '$2 == r { print $1 }' "$log")" = "$(git rev-parse "refs/tags/$tag")" ] ||
		refuse "$tag is a tag in this clone that is not on origin as it is here; delete it with git tag -d $tag"
	if above "$latest" "$v"; then
		refuse "$v is not above the latest core tag core/v$latest"
	fi
	[ "$(git for-each-ref --format='%(objecttype) %(*objecttype)|%(contents:subject)|%(contents:body)' "refs/tags/$tag")" = \
		"tag commit|placket core v$v|" ] ||
		refuse "$tag is not a tag annotated \"placket core v$v\"; release the next version"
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
# A version with a section in CHANGELOG.md already, as when its release pull request merged and the
# release workflow stopped before it tagged vX.Y.Z, is not prepared again: release-detect reads a
# push that adds a second section of a version it has seen as no release.
git show "$sha:CHANGELOG.md" 2>/dev/null | awk -v h="## [$v]" 'index($0, h) == 1 { found = 1 } END { exit !found }' &&
	refuse "CHANGELOG.md at origin/main already has a section for $v; release the next version"
git show "$sha:README.md" 2>/dev/null | grep -q "go get $core@v[0-9][0-9]*\.[0-9][0-9]*\.[0-9][0-9]*" ||
	refuse "README.md at origin/main has no line go get $core@vX.Y.Z"

git ls-remote --heads origin "refs/heads/$branch" >"$log" 2>&1 || {
	sed 's/^/    | /' "$log"
	refuse "cannot list origin's branches"
}
[ -s "$log" ] && refuse "a branch $branch is already on origin; close its pull request and delete it first"

# The checks: the jobs of the newest run of the loom workflow on the push of origin/main.
gh api "repos/$repo/actions/workflows/loom.yml/runs?head_sha=$sha&event=push&branch=main&per_page=100" >"$tmp/runs.json" 2>"$log" || {
	sed 's/^/    | /' "$log"
	refuse "cannot read origin/main's checks with gh"
}
run=$(jq -r --arg r "$repo" --arg s "$sha" '[.workflow_runs[]? | select(.path == ".github/workflows/loom.yml"
	and .event == "push" and .head_branch == "main" and .head_sha == $s
	and .repository.full_name == $r and .head_repository.full_name == $r)] | max_by(.id) | .id // ""' "$tmp/runs.json" 2>"$log") ||
	refuse "cannot read origin/main's checks with gh"
if [ -n "$run" ]; then
	gh api "repos/$repo/actions/runs/$run/jobs?per_page=100" >"$tmp/jobs.json" 2>"$log" || {
		sed 's/^/    | /' "$log"
		refuse "cannot read origin/main's checks with gh"
	}
else
	echo '{"jobs": []}' >"$tmp/jobs.json"
fi
for check in ci red-green-tests; do
	state=$(jq -r --arg n "$check" --arg s "$sha" --argjson id "${run:-0}" '[.jobs[]? | select(.name == $n
		and .run_id == $id and .head_sha == $s)] | max_by(.id) |
		if . == null then "missing" elif .status != "completed" then .status else .conclusion end' "$tmp/jobs.json" 2>"$log") ||
		refuse "cannot read origin/main's checks with gh"
	[ "$state" = success ] || refuse "origin/main's check $check is $state, not success"
done
say "origin/main is $sha, and its checks ci and red-green-tests passed"

# 2. The core tag, every release.
if [ -z "$at" ]; then
	# The tag object is made first, with no name pointing at it, and recorded in ourtag; only then is
	# refs/tags/core/vX.Y.Z made, pointing at it, so an interrupt the moment the name exists still
	# finds it to delete. The name is made only where none is, so a tag another run made first is
	# never taken; nor is it deleted, since ourtag is cleared when git refuses the name. (A tag
	# another run made in the same second, by the same tagger, is the same object as this run's.)
	ident=$(git var GIT_COMMITTER_IDENT 2>"$log") &&
		ourtag=$(printf 'object %s\ntype commit\ntag %s\ntagger %s\n\nplacket core v%s\n' "$sha" "$tag" "$ident" "$v" |
			git mktag 2>"$log") &&
		git update-ref "refs/tags/$tag" "$ourtag" '' >"$log" 2>&1 || {
		ourtag=''
		sed 's/^/    | /' "$log"
		refuse "cannot tag $tag"
	}
	# The core tag alone: --no-follow-tags, so that push.followTags pushes no other tag with it.
	if ! git push -q --no-follow-tags origin "refs/tags/$tag" >"$log" 2>&1; then
		sed 's/^/    | /' "$log"
		refuse "cannot push $tag to origin"
	fi
	ourtag=''
	say "tagged $tag at $sha and pushed it"
else
	say "$tag is already at $at, whose core/ is origin/main's, so this release takes it"
fi

# From here the core tag is pushed. fail <step>: prints the step's output and what is left, and
# exits 1; on exit, the worktree is removed.
[ -n "$at" ] || at=$sha
fail() {
	sed 's/^/    | /' "$log"
	if [ -n "$(git -C "$top" ls-remote --heads origin "refs/heads/$branch" 2>/dev/null)" ]; then
		say "failed: $1: $tag and the branch $branch are pushed; open the pull request by hand"
	else
		say "failed: $1: $tag is pushed; run release-prep.sh $v again once $1 can pass"
	fi
	exit 1
}

# 3. The release commit, in a worktree of its own, detached: the branch is made on origin alone.
git worktree add -q --detach "$wt" "$sha" >"$log" 2>&1 || fail "git worktree add"
cd "$wt" || fail "git worktree add"
# Between releases the root may require the core at v0.0.0 replaced with ./core (docs/rules/modules.md);
# a release requires the tagged core with no replace, which release-detect checks. So every replace
# of the core, of any version of it, is dropped, and in the same edit the core is required at its
# tag, since no module proxy holds the core at v0.0.0 for go get to start from.
# go.mod as Go reads it: a require or replace line alone or in a block, its path and version bare or quoted.
go mod edit -json >"$tmp/go.json" 2>"$log" || fail "go.mod"
olds=$(jq -r --arg c "$core" '.Replace[]? | select(.Old.Path == $c) | .Old.Path + (if .Old.Version then "@" + .Old.Version else "" end)' \
	"$tmp/go.json" 2>"$log") || fail "go.mod"
set -- -require="$core@v$v"
# A module path and version hold no space, so the list splits on its lines alone.
for old in $olds; do
	set -- "$@" -dropreplace="$old"
done
go mod edit "$@" >"$log" 2>&1 || fail "go.mod"
go get "$core@v$v" >"$log" 2>&1 || fail "go get"
go mod tidy >"$log" 2>&1 || fail "go mod tidy"
go mod edit -json >"$tmp/go.json" 2>"$log" || fail "go.mod"
required=$(jq -r --arg c "$core" '.Require[]? | select(.Path == $c) | .Version' "$tmp/go.json" 2>"$log") || fail "go.mod"
[ "$required" = "v$v" ] || { echo "go.mod requires core $required" >"$log"; fail "go.mod"; }
replaced=$(jq -r --arg c "$core" '[.Replace[]? | select(.Old.Path == $c) | .New.Path] | join(", ")' "$tmp/go.json" 2>"$log") || fail "go.mod"
[ -z "$replaced" ] || { echo "go.mod replaces core with $replaced" >"$log"; fail "go.mod"; }
awk -v h="## [$v] - $date" '{ print } $0 == "## Unreleased" && !done { print ""; print h; done = 1 }' CHANGELOG.md >"$tmp/changelog" &&
	cat "$tmp/changelog" >CHANGELOG.md || fail "CHANGELOG.md"
sed "s|go get $core@v[0-9][0-9]*\.[0-9][0-9]*\.[0-9][0-9]*|go get $core@v$v|" README.md >"$tmp/readme" &&
	cat "$tmp/readme" >README.md || fail "README.md"
title="Release placket $v, built against core v$v"
{ git add CHANGELOG.md README.md go.mod go.sum && git commit -q --no-gpg-sign -m "$title"; } >"$log" 2>&1 || fail "git commit"
say "$branch: the root requires core v$v, CHANGELOG.md's Unreleased entries are under $v, dated $date, and the README's go get names core@v$v"

# The commit is made again on GitHub, through its API, with no author and no signature, so GitHub
# signs it as the App gh is signed in as: each changed file's blob, then the tree on origin/main's,
# which must be the local commit's, then the commit, which GitHub must report verified, and only
# then the branch. Nothing is pushed with git.
api() { gh api "$1" -X POST -H 'Accept: application/vnd.github+json' --input - 2>"$log"; }
: >"$tmp/entries"
git diff-tree -r --no-renames --no-commit-id --raw "$sha" HEAD >"$tmp/diff" 2>"$log" || fail "git diff-tree"
while read -r old mode _ blob status path; do
	if [ "$status" = D ]; then
		jq -cn --arg p "$path" --arg m "${old#:}" '{path: $p, mode: $m, type: "blob", sha: null}' >>"$tmp/entries"
		continue
	fi
	got=$(git cat-file blob "$blob" | base64 | tr -d '\n' | jq -Rs '{content: ., encoding: "base64"}' |
		api "repos/$repo/git/blobs" | jq -r '.sha // ""') || fail "gh api"
	[ "$got" = "$blob" ] || { echo "GitHub made the blob of $path ${got:-nothing}, not $blob" >>"$log"; fail "gh api"; }
	jq -cn --arg p "$path" --arg m "$mode" --arg s "$blob" '{path: $p, mode: $m, type: "blob", sha: $s}' >>"$tmp/entries"
done <"$tmp/diff"
want=$(git rev-parse "HEAD^{tree}")
tree=$(jq -s --arg b "$(git rev-parse "$sha^{tree}")" '{base_tree: $b, tree: .}' "$tmp/entries" |
	api "repos/$repo/git/trees" | jq -r '.sha // ""') || fail "gh api"
[ "$tree" = "$want" ] || { echo "GitHub made the tree ${tree:-nothing}, not the release commit's $want" >>"$log"; fail "gh api"; }
made=$(jq -n --arg m "$title" --arg t "$tree" --arg p "$sha" '{message: ($m + "\n"), tree: $t, parents: [$p]}' |
	api "repos/$repo/git/commits" |
	jq -r '[.sha // "-", (.verification.verified // false | tostring), .verification.reason // "none"] | join(" ")') || fail "gh api"
new=${made%% *} reason=${made##* }
case $new in '' | -) echo "GitHub made no commit" >>"$log"; fail "gh api" ;; esac
case $made in
"$new true "*) ;;
*)
	echo "GitHub did not sign the commit $new (reason: $reason); run it with gh signed in as a GitHub App" >>"$log"
	fail "gh api"
	;;
esac
jq -n --arg r "refs/heads/$branch" --arg s "$new" '{ref: $r, sha: $s}' | api "repos/$repo/git/refs" >/dev/null || fail "gh api"
git fetch -q origin "+refs/heads/$branch:refs/remotes/origin/$branch" >"$log" 2>&1 || fail "git fetch"
[ "$(git rev-parse "refs/remotes/origin/$branch")" = "$new" ] ||
	{ echo "origin's $branch is not at $new" >"$log"; fail "git fetch"; }
say "pushed $branch at $new, a commit GitHub signed"
cd "$top" || fail "git worktree remove"
git worktree remove --force "$wt" >"$log" 2>&1 || fail "git worktree remove"

# 4. The release pull request, its body in the shape of .github/pull_request_template.md.
body="Releases placket $v. Merging it tags v$v at the merge, and the release workflow builds, signs and publishes the release (docs/release.md, \"Cutting a release\").

**Why**

The core and the binary are released at one version. The core is tagged $tag at $at, and this pull request builds the binary against it.

**Important points**

- CHANGELOG.md's Unreleased entries move under $v, dated $date. That section is the release's notes, and release-detect refuses a merge more than a day from that date.
- The root's go.mod requires the core at v$v, and the README's go get line names it. Nothing under core/ changes.
- If a frozen format changed since the last release, loom marks it released in $v in spec/frozen-formats.md on this branch before approval.

**Risk**

Medium: merging it publishes v$v, and no v* tag can be moved or deleted. The change is CHANGELOG.md, README.md, go.mod and go.sum alone.

**How it was checked**

scripts/release-prep.sh built it from origin/main at $sha, once that commit's ci and red-green-tests had passed, and made its commit through GitHub's API, which signed it. This pull request's own checks run on it as on any other.

**Reading map**

- Read closely: CHANGELOG.md's section for $v, which becomes the release notes.
- Skim: go.mod, go.sum and README.md.

- [ ] I answer for every line of this change and can explain it.
- [ ] My commits are signed off by me (\`git commit -s\`). For outside contributors."
url=$(gh pr create --repo "$repo" --base main --head "$branch" --title "$title" --body "$body" 2>"$log") || fail "gh pr create"
say "opened $url"
