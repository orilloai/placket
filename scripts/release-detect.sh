#!/bin/sh
# release-detect.sh: is this push to main a release? (docs/release.md)
#
#   release-detect.sh --before SHA --after SHA --today YYYY-MM-DD --release-state none|draft|published
#                     [--private] [--notes FILE]
#
# It reads the git history and tags of the repository it runs in, and makes no network call: the
# release workflow passes in today's date and the state of the release for any tag at the push. It
# prints exactly one line:
#
#   release X.Y.Z        the push added exactly one section "## [X.Y.Z] - YYYY-MM-DD" to CHANGELOG.md,
#                        and vX.Y.Z is not a tag
#   resume X.Y.Z         vX.Y.Z is a tag at the push, and its release is missing or a draft: an earlier
#                        run stopped partway
#   not a release push   no section was added, or the version is tagged here and published; exit 0
#   release: refused: <reason>, exit 1
#
# A push that adds a second section of a version already in CHANGELOG.md is refused.
# A release or a resume is refused unless go.mod at the push requires the core,
# github.com/orilloai/placket/core, at vX.Y.Z, the release's own version, with no replace of it, as
# Go's go mod edit reads it, and the tag core/vX.Y.Z is at a commit whose core/ is the push's: the core and the binary are
# released at one version, and the binary holds the core/ it was released with. Reading go.mod takes
# go and jq on the path. For a release or a resume, --notes FILE gets the body of the version's
# section. "The latest tag" is the greatest vX.Y.Z tag other than one at the push. A malformed
# argument prints "release-detect: usage: ..." and exits 2.
set -u

usage() {
	echo "release-detect: usage: $1"
	exit 2
}
refuse() {
	echo "release: refused: $1"
	exit 1
}

before='' after='' today='' state='' private=false notes=''
while [ $# -gt 0 ]; do
	case $1 in
	--before | --after | --today | --release-state | --notes)
		[ $# -ge 2 ] || usage "$1 needs a value"
		case $1 in
		--before) before=$2 ;;
		--after) after=$2 ;;
		--today) today=$2 ;;
		--release-state) state=$2 ;;
		--notes) notes=$2 ;;
		esac
		shift 2
		;;
	--private)
		private=true
		shift
		;;
	*) usage "release-detect.sh --before SHA --after SHA --today YYYY-MM-DD --release-state none|draft|published [--private] [--notes FILE]" ;;
	esac
done
case $today in
[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]) ;;
*) usage "--today YYYY-MM-DD" ;;
esac
case $state in
none | draft | published) ;;
*) usage "--release-state none|draft|published" ;;
esac
zero=0000000000000000000000000000000000000000
git rev-parse -q --verify "$after^{commit}" >/dev/null || usage "--after: not a commit"
[ "$before" = "$zero" ] || git rev-parse -q --verify "$before^{commit}" >/dev/null || usage "--before: not a commit"

# sections <commit>: "X.Y.Z YYYY-MM-DD" for each version section of CHANGELOG.md at the commit.
sections() {
	[ "$1" = "$zero" ] && return 0
	git show "$1:CHANGELOG.md" 2>/dev/null |
		sed -n 's/^## \[\([0-9][0-9]*\.[0-9][0-9]*\.[0-9][0-9]*\)\] - \([0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]\)[[:space:]]*$/\1 \2/p'
}

# versions: the X.Y.Z of each vX.Y.Z tag read on standard input, greatest last.
versions() {
	sed -n 's/^v\([0-9][0-9]*\.[0-9][0-9]*\.[0-9][0-9]*\)$/\1/p' | sort -t. -k1,1n -k2,2n -k3,3n
}

# above <a> <b>: whether version a is greater than version b.
above() {
	awk -v a="$1" -v b="$2" 'BEGIN {
		split(a, x, "."); split(b, y, ".")
		for (i = 1; i <= 3; i++) { if (x[i] + 0 > y[i] + 0) exit 0; if (x[i] + 0 < y[i] + 0) exit 1 }
		exit 1 }'
}

# days <a> <b>: the number of days from date a to date b, without the sign.
days() {
	awk -v a="$1" -v b="$2" '
		function day(s,   y, m, d) {
			y = substr(s, 1, 4) + 0; m = substr(s, 6, 2) + 0; d = substr(s, 9, 2) + 0
			if (m <= 2) { y--; m += 12 }
			return 365 * y + int(y / 4) - int(y / 100) + int(y / 400) + int((153 * (m - 3) + 2) / 5) + d
		}
		BEGIN { n = day(b) - day(a); print (n < 0 ? -n : n) }'
}

# notes <version>: writes the body of the version's section at the push to the notes file, its blank
# lines at either end left out.
write_notes() {
	[ -n "$notes" ] || return 0
	git show "$after:CHANGELOG.md" | awk -v h="## [$1] - " '
		in_section && (/^## / || /^\[[^]]*\]: /) { exit }
		in_section { line[++n] = $0 }
		index($0, h) == 1 { in_section = 1 }
		END {
			s = 1; while (s <= n && line[s] ~ /^[[:space:]]*$/) s++
			e = n; while (e >= s && line[e] ~ /^[[:space:]]*$/) e--
			for (i = s; i <= e; i++) print line[i]
		}' >"$notes" || usage "--notes: cannot write $notes"
}

# core_required <version>: refuses a push whose go.mod does not require the core at v<version>,
# replaces the core, or whose core/ is not the one tagged core/v<version>, such as when a change to core/ merged after the
# core tag and before the release. Go's own parser reads go.mod (go mod edit -json, in a directory of
# its own, so no module there picks a toolchain and nothing is fetched): a require line alone or in a
# block, its path and version bare or quoted, comments aside.
core_required() {
	required='' replaced=''
	if git cat-file -e "$after:go.mod" 2>/dev/null; then
		dir=$(mktemp -d) || refuse "cannot make a scratch directory"
		git show "$after:go.mod" >"$dir/go.mod.push" &&
			(cd "$dir" && GOWORK=off GOTOOLCHAIN=local GOFLAGS='' go mod edit -json go.mod.push) >"$dir/go.json" 2>/dev/null &&
			required=$(jq -r '.Require[]? | select(.Path == "github.com/orilloai/placket/core") | .Version' "$dir/go.json") &&
			replaced=$(jq -r '[.Replace[]? | select(.Old.Path == "github.com/orilloai/placket/core") |
				.New.Path + (if .New.Version then " " + .New.Version else "" end)] | join(", ")' "$dir/go.json") ||
			{
				rm -rf "$dir"
				refuse "cannot read go.mod with go mod edit"
			}
		rm -rf "$dir"
	fi
	if [ "$required" != "v$1" ]; then
		[ -n "$required" ] || refuse "go.mod does not require core v$1"
		refuse "go.mod requires core $(echo $required), not v$1"
	fi
	[ -z "$replaced" ] || refuse "go.mod replaces core v$1 with $replaced"
	tagged=$(git rev-parse -q --verify "refs/tags/core/v$1^{commit}") || refuse "core/v$1 is not a tag"
	pushed=$(git rev-parse -q --verify "$after:core") || refuse "the push has no core/"
	[ "$(git rev-parse -q --verify "$tagged:core")" = "$pushed" ] ||
		refuse "core/ at the push differs from core/v$1's, at $tagged; release the next version"
}

# not_above_latest <version> <tag at the push>: refuses a version not greater than the latest tag.
not_above_latest() {
	latest=$(git tag -l 'v*' | grep -v -x -F "${2:-none}" | versions | tail -n 1)
	if [ -n "$latest" ] && ! above "$1" "$latest"; then
		refuse "$1 is not above the latest tag v$latest"
	fi
}

here=$(git tag --points-at "$after" 'v*' | versions | tail -n 1)
if [ -n "$here" ]; then
	if [ "$state" = published ]; then
		echo "not a release push"
		exit 0
	fi
	sections "$after" | awk -v v="$here" '$1 == v { found = 1 } END { exit !found }' ||
		refuse "v$here is a tag at this push, and CHANGELOG.md has no section for $here"
	not_above_latest "$here" "v$here"
	core_required "$here"
	[ "$private" = false ] || refuse "repository is private"
	write_notes "$here"
	echo "resume $here"
	exit 0
fi

# A push that adds a second section of a version, as a release pull request for a version already
# released or merged would, adds no new version, and is refused rather than taken for no release.
twice=$(OLD=$(sections "$before") && export OLD && sections "$after" | awk '
	BEGIN { n = split(ENVIRON["OLD"], l, "\n"); for (i = 1; i <= n; i++) { split(l[i], x, " "); old[x[1]]++ } }
	{ count[$1]++ }
	END { for (v in count) if (count[v] > 1 && count[v] > old[v] + 0) print v }' | sort | head -n 1)
[ -z "$twice" ] || refuse "CHANGELOG.md has a second section for $twice"

new=$(OLD=$(sections "$before") && export OLD && sections "$after" | awk '
	BEGIN { n = split(ENVIRON["OLD"], l, "\n"); for (i = 1; i <= n; i++) { split(l[i], x, " "); old[x[1]] = 1 } }
	!($1 in old)')
count=$(printf '%s' "$new" | grep -c .)
if [ "$count" -eq 0 ]; then
	echo "not a release push"
	exit 0
fi
[ "$count" -eq 1 ] || refuse "$count new version sections"
version=${new% *}
dated=${new#* }
git rev-parse -q --verify "refs/tags/v$version" >/dev/null && refuse "v$version is a tag at another commit"
not_above_latest "$version" ""
core_required "$version"
[ "$(days "$dated" "$today")" -le 1 ] || refuse "$version is dated $dated, more than one day from $today"
[ "$private" = false ] || refuse "repository is private"
write_notes "$version"
echo "release $version"
