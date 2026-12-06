#!/bin/sh
# scripts/release-prep.sh prepares a release (docs/release.md, "Cutting a release"): it tags the core
# core/vX.Y.Z at origin/main every release, and pushes a branch on which the root requires that core,
# CHANGELOG.md's Unreleased entries are under X.Y.Z and the README's go get names it, then opens the
# release pull request. It refuses, with nothing changed, a tree with changes, a version not above
# the latest tags, a CHANGELOG.md with nothing under Unreleased, a README with no go get line, a
# release branch already there and origin/main's checks not passed. A core tag left by an earlier run
# for the same version is taken when its core/ is origin/main's, and refused otherwise.
#
# Each case runs the script in a clone of a scratch repository whose origin is a bare repository on
# disk, with Go reading the core from a module proxy in a directory and gh a stand-in that prints the
# checks it is given and records the pull request it is asked to open. Nothing reaches the network.
set -u

root=$(cd "$(dirname "$0")/.." && pwd)
prep=$root/scripts/release-prep.sh
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' INT TERM
failed=0
origin=$tmp/origin.git
clone=$tmp/clone
seed=$tmp/seed
proxy=$tmp/proxy
out=$tmp/out
core=github.com/orilloai/placket/core

# git, Go and gh see only this test's settings: a git identity that does not sign, Go's modules from
# the proxy directory with no checksum database, and gh the stand-in.
printf '[user]\n\tname = placket\n\temail = placket@example.invalid\n[commit]\n\tgpgsign = false\n[tag]\n\tgpgsign = false\n[init]\n\tdefaultBranch = main\n' >"$tmp/gitconfig"
GIT_CONFIG_GLOBAL=$tmp/gitconfig GIT_CONFIG_NOSYSTEM=1
GOPROXY=file://$proxy GOSUMDB=off GOPRIVATE='' GONOPROXY='' GONOSUMDB='' GOMODCACHE=$tmp/modcache
GOFLAGS=-modcacherw GOTOOLCHAIN=local GOWORK=off
GH_LOG=$tmp/gh.log GH_CHECKS=$tmp/checks.json
PATH=$tmp/bin:$PATH
export GIT_CONFIG_GLOBAL GIT_CONFIG_NOSYSTEM GOPROXY GOSUMDB GOPRIVATE GONOPROXY GONOSUMDB GOMODCACHE \
	GOFLAGS GOTOOLCHAIN GOWORK GH_LOG GH_CHECKS PATH

mkdir "$tmp/bin"
cat >"$tmp/bin/gh" <<'EOF'
#!/bin/sh
# The stand-in for gh: api prints the checks file, pr create prints a pull request's URL; each call's
# arguments are recorded, one to a line, then "--".
printf '%s\n' "$@" >>"$GH_LOG"
echo -- >>"$GH_LOG"
case $1 in
api) [ -f "$GH_CHECKS" ] && cat "$GH_CHECKS" ;;
pr)
	if [ -n "${GH_PR_FAIL:-}" ]; then
		echo 'could not create the pull request' >&2
		exit 1
	fi
	[ "$2" = create ] && echo https://github.com/orilloai/placket/pull/7
	;;
*) exit 1 ;;
esac
EOF
chmod +x "$tmp/bin/gh"

# checks <ci> <red-green-tests>: the checks gh reads for origin/main, each a conclusion, a status
# other than completed, or "none" for no run of it. A later run of ci that failed stands before it.
checks() {
	jq -n --arg ci "$1" --arg rg "$2" '{check_runs: ([
		{id: 1, name: "ci", status: "completed", conclusion: "failure"},
		{id: 2, name: "macos", status: "completed", conclusion: "success"}]
		+ [{id: 3, name: "ci", c: $ci}, {id: 4, name: "red-green-tests", c: $rg} | select(.c != "none")
			| if .c == "queued" or .c == "in_progress" then {id, name, status: .c, conclusion: null}
				else {id, name, status: "completed", conclusion: .c} end])}' >"$GH_CHECKS"
}

# publish <version> <commit>: the core at <commit> of the seed, in the proxy at <version>.
publish() {
	d=$proxy/$core/@v
	mkdir -p "$d"
	git -C "$seed" archive --format=zip --prefix="$core@$1/" "$2:core" >"$d/$1.zip"
	git -C "$seed" show "$2:core/go.mod" >"$d/$1.mod"
	printf '{"Version":"%s","Time":"2026-12-01T00:00:00Z"}\n' "$1" >"$d/$1.info"
	echo "$1" >>"$d/list"
}

# seed_commit <message>: commits the seed's tree, pushes it to origin's main and prints the commit.
seed_commit() {
	git -C "$seed" add -A
	git -C "$seed" commit -q -m "$1"
	git -C "$seed" push -q origin HEAD:main
	git -C "$seed" rev-parse HEAD
}

# The seed: a root module that imports a package of the core, a changelog with entries under
# Unreleased, a README with the core's go get line, v0.1.0 and core/v0.1.0 at its first commit, and a
# change to the core since.
git init -q --bare "$origin"
git init -q "$seed"
git -C "$seed" remote add origin "$origin"
mkdir -p "$seed/core/x"
printf 'module %s\n\ngo 1.27\n' "$core" >"$seed/core/go.mod"
printf 'package x\n\n// F is one.\nfunc F() int { return 1 }\n' >"$seed/core/x/x.go"
printf 'module github.com/orilloai/placket\n\ngo 1.27\n\nrequire %s v0.1.0\n' "$core" >"$seed/go.mod"
printf 'package placket\n\nimport "%s/x"\n\n// V is the core'"'"'s value.\nvar V = x.F()\n' "$core" >"$seed/placket.go"
printf '# Changelog\n\n## Unreleased\n\n### Changed\n\n- Something new.\n\n## [0.1.0] - 2026-11-24\n\n### Added\n\n- The first release.\n' >"$seed/CHANGELOG.md"
printf '# placket\n\n```sh\ngo get %s@v0.1.0\n```\n' "$core" >"$seed/README.md"
git -C "$seed" add -A
git -C "$seed" commit -q -m first
publish v0.1.0 HEAD
(cd "$seed" && go mod tidy) >"$out" 2>&1 || { sed 's/^/    | /' "$out"; echo "FAIL the seed's go mod tidy"; exit 1; }
first=$(seed_commit 'The root requires core v0.1.0')
git -C "$seed" tag -a v0.1.0 -m "placket v0.1.0"
git -C "$seed" tag -a core/v0.1.0 -m "placket core v0.1.0"
git -C "$seed" push -q origin v0.1.0 core/v0.1.0
printf 'package x\n\n// F is two.\nfunc F() int { return 2 }\n' >"$seed/core/x/x.go"
main=$(seed_commit 'A core change')
git clone -q "$origin" "$clone"

# run <args>...: the script, run in the clone, its output in $out and its exit code in $rc.
run() {
	: >"$GH_LOG"
	(cd "$clone" && sh "$prep" "$@") >"$out" 2>&1
	rc=$?
}

# expect <name> <exit> <want>: the last run exited <exit> and printed exactly the lines of <want>.
expect() {
	if [ "$rc" -ne "$2" ] || [ "$(cat "$out")" != "$3" ]; then
		echo "FAIL $1: want exit $2 and:"
		printf '%s\n' "$3" | sed 's/^/    > /'
		echo "    got exit $rc and:"
		sed 's/^/    | /' "$out"
		failed=1
		return 1
	fi
	echo "ok   $1"
}

# same <name> <want> <got>: two values are the same.
same() {
	if [ "$2" != "$3" ]; then
		echo "FAIL $1: want:"
		printf '%s\n' "$2" | sed 's/^/    > /'
		echo "    got:"
		printf '%s\n' "$3" | sed 's/^/    | /'
		failed=1
		return 1
	fi
	echo "ok   $1"
}

# refused <name> <exit> <line> <args>...: the script prints exactly <line>, exits <exit>, and changes
# no ref of origin's and no ref or file of the clone's.
refused() {
	name=$1 code=$2 line=$3
	shift 3
	git -C "$clone" fetch -q --tags origin
	before=$(git -C "$origin" show-ref; echo; git -C "$clone" show-ref; git -C "$clone" status --porcelain; git -C "$clone" rev-parse HEAD)
	run "$@"
	expect "$name" "$code" "$line" &&
		same "$name: nothing changed" "$before" \
			"$(git -C "$origin" show-ref; echo; git -C "$clone" show-ref; git -C "$clone" status --porcelain; git -C "$clone" rev-parse HEAD)"
}

# released <name> <version> <date> <tag commit> <base>: origin holds core/v<version>, annotated
# "placket core v<version>", at <tag commit>, and a branch release-<version>, one commit on <base>,
# whose root requires the core at v<version>, whose changelog has the Unreleased entries under
# <version> dated <date>, and whose README's go get names it; and the pull request was opened for it.
released() {
	name=$1 v=$2 d=$3 at=$4 base=$5
	same "$name: core/v$v is an annotated tag at $at" "tag placket core v$v $at" \
		"$(git -C "$origin" for-each-ref --format='%(objecttype) %(contents:subject) %(*objectname)' "refs/tags/core/v$v")"
	head=$(git -C "$origin" rev-parse -q --verify "refs/heads/release-$v") || {
		echo "FAIL $name: origin has no branch release-$v"
		failed=1
		return 1
	}
	same "$name: release-$v is one commit on $base" "$base" "$(git -C "$origin" rev-parse "$head^")"
	same "$name: the commit says what it releases" "Release placket $v, built against core v$v" \
		"$(git -C "$origin" log -1 --format=%B "$head" | sed '/^$/d')"
	same "$name: the commit changes CHANGELOG.md, README.md, go.mod and go.sum" \
		"$(printf 'CHANGELOG.md\nREADME.md\ngo.mod\ngo.sum')" "$(git -C "$origin" diff --name-only "$base" "$head")"
	same "$name: go.mod requires the core at v$v" \
		"$(printf 'module github.com/orilloai/placket\n\ngo 1.27\n\nrequire %s v%s' "$core" "$v")" \
		"$(git -C "$origin" show "$head:go.mod")"
	same "$name: go.sum holds the core at v$v alone" "$(printf '%s v%s\n%s v%s/go.mod' "$core" "$v" "$core" "$v")" \
		"$(git -C "$origin" show "$head:go.sum" | cut -d' ' -f1,2)"
	same "$name: the Unreleased entries are under $v, dated $d" \
		"$(git -C "$origin" show "$base:CHANGELOG.md" | sed "s/^## Unreleased\$/## Unreleased\\
\\
## [$v] - $d/")" "$(git -C "$origin" show "$head:CHANGELOG.md")"
	same "$name: the README's go get names core@v$v" "$(printf '# placket\n\n```sh\ngo get %s@v%s\n```' "$core" "$v")" \
		"$(git -C "$origin" show "$head:README.md")"
	same "$name: the pull request is opened from release-$v to main" "$(printf '%s\n' api \
		"repos/orilloai/placket/commits/$base/check-runs?per_page=100" -- pr create --repo orilloai/placket --base main \
		--head "release-$v" --title "Release placket $v, built against core v$v" --body \
		"Releases placket $v. It moves CHANGELOG.md's Unreleased entries under $v, dated $d, and builds the binary against the core at core/v$v, tagged at $at. Merging it releases $v (docs/release.md)." \
		'' "If a frozen format changed since the last release, mark it released in $v in spec/frozen-formats.md on this branch before merging." --)" \
		"$(cat "$GH_LOG")"
}

# back_to_main: the clone on main at origin's, with no release branch here or on origin.
back_to_main() {
	git -C "$clone" checkout -q main
	git -C "$clone" fetch -q origin
	git -C "$clone" reset -q --hard origin/main
	for b in $(git -C "$clone" for-each-ref --format='%(refname:short)' 'refs/heads/release-*'); do
		git -C "$clone" branch -q -D "$b"
	done
	for b in $(git -C "$origin" for-each-ref --format='%(refname:short)' 'refs/heads/release-*'); do
		git -C "$origin" branch -q -D "$b"
	done
}

# R1: a release whose core changed since its last tag: the core is tagged at origin/main, and the
# branch is built and its pull request opened.
checks success success
publish v0.2.0 "$main"
run 0.2.0 --date 2026-12-07
expect "a release tags the core and opens its pull request" 0 "release-prep: origin/main is $main, and its checks ci and red-green-tests passed
release-prep: tagged core/v0.2.0 at $main and pushed it
release-prep: release-0.2.0: the root requires core v0.2.0, CHANGELOG.md's Unreleased entries are under 0.2.0, dated 2026-12-07, and the README's go get names core@v0.2.0
release-prep: pushed release-0.2.0
release-prep: opened https://github.com/orilloai/placket/pull/7" &&
	released "the first release" 0.2.0 2026-12-07 "$main" "$main"
same "the clone is left on release-0.2.0" release-0.2.0 "$(git -C "$clone" symbolic-ref --short HEAD)"

# R2: the pull request abandoned, its branch deleted, and main moved on with no change to core/: a
# run for the same version takes the core tag as it is, at its first commit.
back_to_main
echo 'Notes.' >"$seed/NOTES.md"
docs=$(seed_commit 'A change outside the core')
git -C "$clone" fetch -q origin
run 0.2.0 --date 2026-12-08
expect "a second run for the same version, core/ unchanged, takes the core tag" 0 "release-prep: origin/main is $docs, and its checks ci and red-green-tests passed
release-prep: core/v0.2.0 is already at $main, whose core/ is origin/main's, so this release takes it
release-prep: release-0.2.0: the root requires core v0.2.0, CHANGELOG.md's Unreleased entries are under 0.2.0, dated 2026-12-08, and the README's go get names core@v0.2.0
release-prep: pushed release-0.2.0
release-prep: opened https://github.com/orilloai/placket/pull/7" &&
	released "the second run" 0.2.0 2026-12-08 "$main" "$docs"

# R3: abandoned again, and the core changed on main since its tag: the same version is refused, and
# the next one goes on, every release tagging the core.
back_to_main
printf 'package x\n\n// F is three.\nfunc F() int { return 3 }\n' >"$seed/core/x/x.go"
three=$(seed_commit 'Another core change')
refused "a second run for the same version, core/ changed, is refused" 1 \
	"release-prep: refused: core/v0.2.0 is at $main, whose core/ differs from origin/main's; release the next version" 0.2.0
publish v0.2.1 "$three"
run 0.2.1 --date 2026-12-08
expect "the next version goes on" 0 "release-prep: origin/main is $three, and its checks ci and red-green-tests passed
release-prep: tagged core/v0.2.1 at $three and pushed it
release-prep: release-0.2.1: the root requires core v0.2.1, CHANGELOG.md's Unreleased entries are under 0.2.1, dated 2026-12-08, and the README's go get names core@v0.2.1
release-prep: pushed release-0.2.1
release-prep: opened https://github.com/orilloai/placket/pull/7" &&
	released "the next version" 0.2.1 2026-12-08 "$three" "$three"

# R4: a step that fails once the core tag is pushed (here the core is not yet in the module proxy):
# the clone is put back on main, its release branch deleted, and a run for the same version once the
# step can pass takes the core tag.
back_to_main
run 0.3.0 --date 2026-12-09
first_line=$(sed -n 1p "$out") last_line=$(sed -n '$p' "$out")
same "a failed step after the tag: its first lines" "release-prep: origin/main is $three, and its checks ci and red-green-tests passed
release-prep: tagged core/v0.3.0 at $three and pushed it" "$(sed -n 1,2p "$out")"
same "a failed step after the tag: its last line and exit" \
	"1 release-prep: failed: go get: core/v0.3.0 is pushed; run release-prep.sh 0.3.0 again once go get can pass" "$rc $last_line"
same "a failed step after the tag: the clone is back on main, clean, with no release branch" "main" \
	"$(git -C "$clone" symbolic-ref --short HEAD; git -C "$clone" status --porcelain; git -C "$clone" for-each-ref 'refs/heads/release-*'; git -C "$origin" for-each-ref 'refs/heads/release-*')"
publish v0.3.0 "$three"
run 0.3.0 --date 2026-12-09
expect "a run after a failed step takes the core tag" 0 "release-prep: origin/main is $three, and its checks ci and red-green-tests passed
release-prep: core/v0.3.0 is already at $three, whose core/ is origin/main's, so this release takes it
release-prep: release-0.3.0: the root requires core v0.3.0, CHANGELOG.md's Unreleased entries are under 0.3.0, dated 2026-12-09, and the README's go get names core@v0.3.0
release-prep: pushed release-0.3.0
release-prep: opened https://github.com/orilloai/placket/pull/7" &&
	released "the run after a failed step" 0.3.0 2026-12-09 "$three" "$three"

# R5: gh cannot open the pull request once the branch is pushed: the run says so, and the clone is
# put back on main with the branch kept.
back_to_main
publish v0.4.0 "$three"
GH_PR_FAIL=1
export GH_PR_FAIL
run 0.4.0 --date 2026-12-09
unset GH_PR_FAIL
expect "a pull request gh cannot open is left to open by hand" 1 "release-prep: origin/main is $three, and its checks ci and red-green-tests passed
release-prep: tagged core/v0.4.0 at $three and pushed it
release-prep: release-0.4.0: the root requires core v0.4.0, CHANGELOG.md's Unreleased entries are under 0.4.0, dated 2026-12-09, and the README's go get names core@v0.4.0
release-prep: pushed release-0.4.0
    | could not create the pull request
release-prep: failed: gh pr create: core/v0.4.0 and the branch release-0.4.0 are pushed; open the pull request by hand"
same "a pull request gh cannot open: the clone is back on main, clean, and the branch is kept" \
	"$(printf 'main\nrefs/heads/release-0.4.0\nrefs/heads/release-0.4.0')" \
	"$(git -C "$clone" symbolic-ref --short HEAD; git -C "$clone" status --porcelain
		git -C "$clone" for-each-ref --format='%(refname)' 'refs/heads/release-*'
		git -C "$origin" for-each-ref --format='%(refname)' 'refs/heads/release-*')"

# The refusals: each prints its one line and changes nothing. Versions compare by number.
back_to_main
git -C "$seed" tag -a core/v0.10.0 -m "placket core v0.10.0" "$first"
git -C "$seed" push -q origin core/v0.10.0
refused "a version not above the latest core tag is refused" 1 \
	"release-prep: refused: 0.9.1 is not above the latest core tag core/v0.10.0" 0.9.1
refused "a core tag left for a version below the latest core tag is refused" 1 \
	"release-prep: refused: 0.3.0 is not above the latest core tag core/v0.10.0" 0.3.0
git -C "$seed" tag -a v0.9.0 -m "placket v0.9.0" "$first"
git -C "$seed" push -q origin v0.9.0
refused "a version not above the latest tag is refused" 1 "release-prep: refused: 0.9.0 is not above the latest tag v0.9.0" 0.9.0
refused "a version below the latest tag by number, not as text, is refused" 1 \
	"release-prep: refused: 0.8.9 is not above the latest tag v0.9.0" 0.8.9

echo 'A change.' >>"$clone/NOTES.md"
refused "a working tree with changes is refused" 1 \
	"release-prep: refused: the working tree has changes; commit or stash them first" 0.11.0
git -C "$clone" checkout -q -- NOTES.md
echo 'Not committed.' >"$clone/scratch.txt"
refused "a working tree with a file not committed is refused" 1 \
	"release-prep: refused: the working tree has changes; commit or stash them first" 0.11.0
rm "$clone/scratch.txt"

git -C "$clone" branch -q release-0.11.0
refused "a release branch already in the clone is refused" 1 \
	"release-prep: refused: a branch release-0.11.0 is already in this clone; delete it first" 0.11.0
git -C "$clone" branch -q -D release-0.11.0
git -C "$origin" branch -q release-0.11.0 main
refused "a release branch already on origin is refused" 1 \
	"release-prep: refused: a branch release-0.11.0 is already on origin; close its pull request and delete it first" 0.11.0
git -C "$origin" branch -q -D release-0.11.0

checks failure success
refused "origin/main whose ci failed is refused" 1 "release-prep: refused: origin/main's check ci is failure, not success" 0.11.0
checks success in_progress
refused "origin/main whose red-green-tests is running is refused" 1 \
	"release-prep: refused: origin/main's check red-green-tests is in_progress, not success" 0.11.0
checks success none
refused "origin/main with no red-green-tests run is refused" 1 \
	"release-prep: refused: origin/main's check red-green-tests is missing, not success" 0.11.0
rm "$GH_CHECKS"
refused "origin/main whose checks gh cannot read is refused" 1 "release-prep: refused: cannot read origin/main's checks with gh" 0.11.0
checks success success

cp "$seed/CHANGELOG.md" "$tmp/changelog"
printf '# Changelog\n\n## Unreleased\n\n## [0.1.0] - 2026-11-24\n\n### Added\n\n- The first release.\n' >"$seed/CHANGELOG.md"
seed_commit 'Nothing under Unreleased' >/dev/null
refused "a changelog with nothing under Unreleased is refused" 1 \
	"release-prep: refused: CHANGELOG.md at origin/main has no entries under ## Unreleased" 0.11.0
cp "$tmp/changelog" "$seed/CHANGELOG.md"
printf '# placket\n' >"$seed/README.md"
seed_commit 'No go get line' >/dev/null
refused "a README with no go get line for the core is refused" 1 \
	"release-prep: refused: README.md at origin/main has no line go get $core@vX.Y.Z" 0.11.0

# An origin that cannot be fetched.
git -C "$clone" remote set-url origin "$tmp/missing.git"
run 0.11.0
same "an origin that cannot be fetched is refused" "1 release-prep: refused: cannot fetch main and the tags from origin" \
	"$rc $(sed -n '$p' "$out")"
git -C "$clone" remote set-url origin "$origin"

# Arguments that cannot be read are a usage error; outside a git clone, a refusal.
refused "no version is a usage error" 2 "release-prep: usage: release-prep.sh X.Y.Z [--date YYYY-MM-DD]"
refused "a version with a v is a usage error" 2 "release-prep: usage: release-prep.sh X.Y.Z [--date YYYY-MM-DD]" v0.11.0
refused "a version with a leading zero is a usage error" 2 "release-prep: usage: release-prep.sh X.Y.Z [--date YYYY-MM-DD]" 0.011.0
refused "two versions are a usage error" 2 "release-prep: usage: release-prep.sh X.Y.Z [--date YYYY-MM-DD]" 0.11.0 0.12.0
refused "a date that is not one is a usage error" 2 "release-prep: usage: --date YYYY-MM-DD" 0.11.0 --date 12/09/2026
mkdir "$tmp/nowhere"
(cd "$tmp/nowhere" && GIT_CEILING_DIRECTORIES=$tmp sh "$prep" 0.11.0) >"$out" 2>&1
rc=$?
expect "outside a git clone it is refused" 1 "release-prep: refused: not in a git clone"

exit $failed
