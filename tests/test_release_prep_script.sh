#!/bin/sh
# scripts/release-prep.sh prepares a release (docs/release.md, "Cutting a release"): it tags the core
# core/vX.Y.Z at origin/main every release, and pushes a branch on which the root requires that core,
# CHANGELOG.md's Unreleased entries are under X.Y.Z and the README's go get names it, then opens the
# release pull request. It refuses, with nothing changed, a tree with changes, a version not above
# the latest tags, a CHANGELOG.md with nothing under Unreleased or with a section of the version
# already, a README with no go get line, a release branch already there, origin/main's checks not
# passed, a clone not checked out at origin/main, and a major version Go cannot take of the core. A
# core tag left by an earlier run for the same version is taken when its core/ is origin/main's, and
# refused otherwise.
#
# Each case runs the script, as its own command, in a clone of a scratch repository whose origin is a
# bare repository on disk, with Go reading the core from a module proxy in a directory and gh a
# stand-in that prints the workflow runs and jobs it is given, makes the blobs, trees, commits and
# branches it is asked for in origin as GitHub's API does, the commits signed unless GH_UNSIGNED is
# set, and records the pull request it is asked to open; with GH_RACE set, it makes the core tag of
# that version in the clone as it reads the jobs, as another run would. Nothing reaches the network.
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
GH_LOG=$tmp/gh.log GH_RUNS=$tmp/runs.json GH_JOBS=$tmp/jobs.json GH_BODY=$tmp/body.md GH_ORIGIN=$origin
REAL_GO=$(command -v go)
PATH=$tmp/bin:$PATH
export GIT_CONFIG_GLOBAL GIT_CONFIG_NOSYSTEM GOPROXY GOSUMDB GOPRIVATE GONOPROXY GONOSUMDB GOMODCACHE \
	GOFLAGS GOTOOLCHAIN GOWORK GH_LOG GH_RUNS GH_JOBS GH_BODY GH_ORIGIN REAL_GO PATH

mkdir "$tmp/bin"
cat >"$tmp/bin/gh" <<'EOF'
#!/bin/sh
# The stand-in for gh: api prints the workflow runs or a run's jobs, or makes in GH_ORIGIN the blob,
# tree, commit or branch its input asks for, as GitHub's git database API does, a commit's author
# the App's and the commit verified unless GH_UNSIGNED is set; pr create writes its body to GH_BODY
# and prints a pull request's URL. Each call's arguments but the body are recorded, one to a line,
# then "--".
prev=''
for a; do
	if [ "$prev" = --body ]; then
		printf '%s\n' "$a" >"$GH_BODY"
		a=BODY
	fi
	printf '%s\n' "$a" >>"$GH_LOG"
	prev=$a
done
echo -- >>"$GH_LOG"
case $1 in
api)
	g="git -C $GH_ORIGIN"
	case $2 in
	*/runs/*/jobs*)
		# Another run for GH_RACE makes its core tag in this clone while this one reads the checks.
		[ -z "${GH_RACE:-}" ] || git tag -a "core/v$GH_RACE" -m "placket core v$GH_RACE" origin/main
		[ -f "$GH_JOBS" ] && cat "$GH_JOBS"
		;;
	*/runs*) [ -f "$GH_RUNS" ] && cat "$GH_RUNS" ;;
	*/git/blobs)
		s=$(jq -j '.content | @base64d' | $g hash-object -w --stdin) || exit 1
		jq -n --arg s "$s" '{sha: $s}'
		;;
	*/git/trees)
		in=$(cat)
		GIT_INDEX_FILE=$GH_ORIGIN/stand-in-index
		export GIT_INDEX_FILE
		$g read-tree "$(printf '%s' "$in" | jq -r .base_tree)" || exit 1
		printf '%s' "$in" | jq -r '.tree[] | [.mode, .sha // "-", .path] | join(",")' | while IFS=, read -r m s p; do
			if [ "$s" = - ]; then $g update-index --force-remove "$p"; else $g update-index --add --cacheinfo "$m,$s,$p"; fi
		done
		t=$($g write-tree) || exit 1
		rm -f "$GIT_INDEX_FILE"
		jq -n --arg s "$t" '{sha: $s}'
		;;
	*/git/commits)
		in=$(cat)
		c=$(printf '%s' "$in" | jq -j .message | GIT_AUTHOR_NAME='placket-app[bot]' GIT_AUTHOR_EMAIL=app@example.invalid \
			$g commit-tree "$(printf '%s' "$in" | jq -r .tree)" -p "$(printf '%s' "$in" | jq -r '.parents[0]')") || exit 1
		if [ -n "${GH_UNSIGNED:-}" ]; then
			jq -n --arg s "$c" '{sha: $s, verification: {verified: false, reason: "unsigned"}}'
		else
			jq -n --arg s "$c" '{sha: $s, verification: {verified: true, reason: "valid"}}'
		fi
		;;
	*/git/refs)
		in=$(cat)
		r=$(printf '%s' "$in" | jq -r .ref)
		if $g rev-parse -q --verify "$r" >/dev/null; then
			echo 'gh: Reference already exists (HTTP 422)' >&2
			exit 1
		fi
		$g update-ref "$r" "$(printf '%s' "$in" | jq -r .sha)" || exit 1
		jq -n --arg r "$r" '{ref: $r}'
		;;
	*) exit 1 ;;
	esac
	;;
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
# The stand-in for go: the real one, after it adds a line to the file TOUCH names, if any and once,
# as a person might edit a file of the clone while the script runs, and, when INTERRUPT is set, sends
# the script that ran it a TERM, as an interrupt would. With REPLACE_AFTER_TIDY set, go mod tidy then
# replaces the core with ./core, as a go.mod the script fails to make a release's would.
cat >"$tmp/bin/go" <<'EOF'
#!/bin/sh
[ -z "${TOUCH:-}" ] || grep -qx 'Edited while the script ran.' "$TOUCH" || echo 'Edited while the script ran.' >>"$TOUCH"
[ -z "${INTERRUPT:-}" ] || kill -TERM "$PPID"
if [ -n "${REPLACE_AFTER_TIDY:-}" ] && [ "$*" = 'mod tidy' ]; then
	"$REAL_GO" mod tidy || exit
	exec "$REAL_GO" mod edit -replace=github.com/orilloai/placket/core=./core
fi
exec "$REAL_GO" "$@"
EOF
chmod +x "$tmp/bin/gh" "$tmp/bin/go"

# checks <ci> <red-green-tests> [none]: the jobs gh reads for origin/main in each later run, each a
# conclusion, a status other than completed, or "none" for no such job, in run 10 of the loom
# workflow on the push of origin/main; with a third argument "none", there is no run 10. "checks
# gone" leaves gh nothing to read. The runs gh lists hold others beside it, the jobs one of another
# run, and an earlier ci job of run 10 failed.
checks() { checks_are="$*"; }

# write_checks <ci> <red-green-tests> [none]: writes what gh reads, as checks says, for origin's main.
write_checks() {
	rm -f "$GH_RUNS" "$GH_JOBS"
	[ "$1" = gone ] && return 0
	sha=$(git -C "$origin" rev-parse main)
	jq -n --arg s "$sha" --arg run "${3:-}" '{repository: {full_name: "orilloai/placket"},
		head_repository: {full_name: "orilloai/placket"}, head_branch: "main", head_sha: $s} as $r | {workflow_runs: ([
		$r + {id: 12, path: ".github/workflows/release.yml", event: "push"},
		$r + {id: 11, path: ".github/workflows/loom.yml", event: "pull_request"}]
		+ if $run == "none" then [] else [$r + {id: 10, path: ".github/workflows/loom.yml", event: "push"}] end)}' >"$GH_RUNS"
	jq -n --arg s "$sha" --arg ci "$1" --arg rg "$2" '{jobs: ([
		{id: 1, run_id: 10, head_sha: $s, name: "ci", status: "completed", conclusion: "failure"},
		{id: 2, run_id: 10, head_sha: $s, name: "macos", status: "completed", conclusion: "success"},
		{id: 9, run_id: 11, head_sha: $s, name: "red-green-tests", status: "completed", conclusion: "success"}]
		+ [{id: 3, name: "ci", c: $ci}, {id: 4, name: "red-green-tests", c: $rg} | select(.c != "none")
			| {id, run_id: 10, head_sha: $s, name} + if .c == "queued" or .c == "in_progress"
				then {status: .c, conclusion: null} else {status: "completed", conclusion: .c} end])}' >"$GH_JOBS"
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
	branches_before=$(git -C "$clone" for-each-ref --format='%(refname)' refs/heads | tr '\n' ' ')
	# shellcheck disable=SC2086 # the words checks gave
	write_checks $checks_are
	(cd "$clone" && "$prep" "$@") >"$out" 2>&1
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
	same "$name: the release commit is the one GitHub's API made, its author the App's" 'placket-app[bot]' \
		"$(git -C "$origin" log -1 --format=%an "$head")"
	same "$name: the checks are read from the loom workflow's run, the commit is made through GitHub's API, and the pull request is opened from release-$v to main" \
		"$(printf '%s\n' api "repos/orilloai/placket/actions/workflows/loom.yml/runs?head_sha=$base&event=push&branch=main&per_page=100" -- \
			api "repos/orilloai/placket/actions/runs/10/jobs?per_page=100" --
			for e in blobs blobs blobs blobs trees commits refs; do
				printf '%s\n' api "repos/orilloai/placket/git/$e" -X POST -H 'Accept: application/vnd.github+json' --input - --
			done
			printf '%s\n' pr create --repo orilloai/placket --base main --head "release-$v" --title "Release placket $v, built against core v$v" \
			--body BODY --)" "$(cat "$GH_LOG")"
	same "$name: the pull request's body has the template's parts, in order" "$(printf '%s\n' '**Why**' '**Important points**' \
		'**Risk**' '**How it was checked**' '**Reading map**' '- [ ] I answer for every line of this change and can explain it.' \
		'- [ ] My commits are signed off by me (`git commit -s`). For outside contributors.')" \
		"$(grep -E '^(\*\*|- \[ \])' "$GH_BODY")"
	same "$name: the pull request's body names the release, its date, its core tag and origin/main" 4 \
		"$(grep -c -F -e "Releases placket $v." -e "tagged core/v$v at $at," -e "under $v, dated $d." -e "from origin/main at $base," "$GH_BODY")"
	same "$name: the clone's checkout is not touched, and no worktree is left" main \
		"$(git -C "$clone" symbolic-ref --short HEAD; git -C "$clone" status --porcelain; git -C "$clone" worktree list --porcelain | grep '^worktree ' | sed 1d)"
	same "$name: the clone has no new branch, and origin/release-$v is origin's" "$branches_before$head" \
		"$(git -C "$clone" for-each-ref --format='%(refname)' refs/heads | tr '\n' ' ')$(git -C "$clone" rev-parse -q --verify "refs/remotes/origin/release-$v")"
}

# pushed <version>: the line the script prints once origin holds the branch release-<version>.
pushed() { echo "release-prep: pushed release-$1 at $(git -C "$origin" rev-parse -q --verify "refs/heads/release-$1"), a commit GitHub signed"; }

# sync: the clone's main at origin's, as a fresh clone of main would be.
sync() {
	git -C "$clone" fetch -q origin
	git -C "$clone" reset -q --hard origin/main
}

# back_to_main: the clone on main at origin's, and each release pull request abandoned, its branch
# deleted on origin alone, as when it is closed on GitHub.
back_to_main() {
	git -C "$clone" checkout -q main
	git -C "$clone" fetch -q origin
	git -C "$clone" reset -q --hard origin/main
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
$(pushed 0.2.0)
release-prep: opened https://github.com/orilloai/placket/pull/7" &&
	released "the first release" 0.2.0 2026-12-07 "$main" "$main"

# R2: the pull request abandoned, its branch deleted on origin, and main moved on with no change to
# core/: a run for the same version, in the same clone, takes the core tag as it is, at its first
# commit. A branch release-0.2.0 someone made in the clone, as to read the pull request, is left as
# it is.
back_to_main
git -C "$clone" branch -q release-0.2.0 "$main"
echo 'Notes.' >"$seed/NOTES.md"
docs=$(seed_commit 'A change outside the core')
sync
run 0.2.0 --date 2026-12-08
expect "a second run for the same version, core/ unchanged, takes the core tag" 0 "release-prep: origin/main is $docs, and its checks ci and red-green-tests passed
release-prep: core/v0.2.0 is already at $main, whose core/ is origin/main's, so this release takes it
release-prep: release-0.2.0: the root requires core v0.2.0, CHANGELOG.md's Unreleased entries are under 0.2.0, dated 2026-12-08, and the README's go get names core@v0.2.0
$(pushed 0.2.0)
release-prep: opened https://github.com/orilloai/placket/pull/7" &&
	released "the second run" 0.2.0 2026-12-08 "$main" "$docs"
same "the second run leaves the clone's own branch release-0.2.0 as it was" "$main" "$(git -C "$clone" rev-parse release-0.2.0)"
git -C "$clone" branch -q -D release-0.2.0

# R3: abandoned again, and the core changed on main since its tag: the same version is refused, and
# the next one goes on, every release tagging the core.
back_to_main
printf 'package x\n\n// F is three.\nfunc F() int { return 3 }\n' >"$seed/core/x/x.go"
three=$(seed_commit 'Another core change')
sync
refused "a second run for the same version, core/ changed, is refused" 1 \
	"release-prep: refused: core/v0.2.0 is at $main, whose core/ differs from origin/main's; release the next version" 0.2.0
publish v0.2.1 "$three"
run 0.2.1 --date 2026-12-08
expect "the next version goes on" 0 "release-prep: origin/main is $three, and its checks ci and red-green-tests passed
release-prep: tagged core/v0.2.1 at $three and pushed it
release-prep: release-0.2.1: the root requires core v0.2.1, CHANGELOG.md's Unreleased entries are under 0.2.1, dated 2026-12-08, and the README's go get names core@v0.2.1
$(pushed 0.2.1)
release-prep: opened https://github.com/orilloai/placket/pull/7" &&
	released "the next version" 0.2.1 2026-12-08 "$three" "$three"

# R4: a step that fails once the core tag is pushed (here the core is not yet in the module proxy),
# while a file of the clone is edited: the clone's checkout and the edit are left as they are, the
# release branch is deleted, and a run for the same version once the step can pass takes the core tag.
back_to_main
TOUCH=$clone/NOTES.md
export TOUCH
run 0.3.0 --date 2026-12-09
unset TOUCH
same "a failed step after the tag leaves a file edited in the clone as it is" " M NOTES.md
Notes.
Edited while the script ran." "$(git -C "$clone" status --porcelain; cat "$clone/NOTES.md")"
git -C "$clone" checkout -q -- NOTES.md
first_line=$(sed -n 1p "$out") last_line=$(sed -n '$p' "$out")
same "a failed step after the tag: its first lines" "release-prep: origin/main is $three, and its checks ci and red-green-tests passed
release-prep: tagged core/v0.3.0 at $three and pushed it" "$(sed -n 1,2p "$out")"
same "a failed step after the tag: its last line and exit" \
	"1 release-prep: failed: go get: core/v0.3.0 is pushed; run release-prep.sh 0.3.0 again once go get can pass" "$rc $last_line"
same "a failed step after the tag: the clone is on main, with no release branch and no worktree left" main \
	"$(git -C "$clone" symbolic-ref --short HEAD; git -C "$clone" status --porcelain; git -C "$clone" for-each-ref 'refs/heads/release-*'
		git -C "$origin" for-each-ref 'refs/heads/release-*'; git -C "$clone" worktree list --porcelain | grep '^worktree ' | sed 1d)"
publish v0.3.0 "$three"
run 0.3.0 --date 2026-12-09
expect "a run after a failed step takes the core tag" 0 "release-prep: origin/main is $three, and its checks ci and red-green-tests passed
release-prep: core/v0.3.0 is already at $three, whose core/ is origin/main's, so this release takes it
release-prep: release-0.3.0: the root requires core v0.3.0, CHANGELOG.md's Unreleased entries are under 0.3.0, dated 2026-12-09, and the README's go get names core@v0.3.0
$(pushed 0.3.0)
release-prep: opened https://github.com/orilloai/placket/pull/7" &&
	released "the run after a failed step" 0.3.0 2026-12-09 "$three" "$three"

# R5: gh cannot open the pull request once the branch is pushed: the run says so, the clone stays on
# main, and the branch is kept.
back_to_main
publish v0.4.0 "$three"
GH_PR_FAIL=1
export GH_PR_FAIL
run 0.4.0 --date 2026-12-09
unset GH_PR_FAIL
expect "a pull request gh cannot open is left to open by hand" 1 "release-prep: origin/main is $three, and its checks ci and red-green-tests passed
release-prep: tagged core/v0.4.0 at $three and pushed it
release-prep: release-0.4.0: the root requires core v0.4.0, CHANGELOG.md's Unreleased entries are under 0.4.0, dated 2026-12-09, and the README's go get names core@v0.4.0
$(pushed 0.4.0)
    | could not create the pull request
release-prep: failed: gh pr create: core/v0.4.0 and the branch release-0.4.0 are pushed; open the pull request by hand"
same "a pull request gh cannot open: the clone is on main, clean, and the branch is kept on origin" \
	"$(printf 'main\nrefs/heads/release-0.4.0')" \
	"$(git -C "$clone" symbolic-ref --short HEAD; git -C "$clone" status --porcelain
		git -C "$clone" for-each-ref --format='%(refname)' 'refs/heads/release-*'
		git -C "$origin" for-each-ref --format='%(refname)' 'refs/heads/release-*')"

# R6: GitHub does not report the commit it makes verified: no branch is created on origin, the
# release branch is deleted, and a run once GitHub signs takes the core tag.
back_to_main
publish v0.5.0 "$three"
GH_UNSIGNED=1
export GH_UNSIGNED
run 0.5.0 --date 2026-12-10
unset GH_UNSIGNED
same "a commit GitHub did not sign creates no branch" "1 release-prep: origin/main is $three, and its checks ci and red-green-tests passed
release-prep: tagged core/v0.5.0 at $three and pushed it
release-prep: release-0.5.0: the root requires core v0.5.0, CHANGELOG.md's Unreleased entries are under 0.5.0, dated 2026-12-10, and the README's go get names core@v0.5.0
    | GitHub did not sign the commit SHA (reason: unsigned); run it with gh signed in as a GitHub App
release-prep: failed: gh api: core/v0.5.0 is pushed; run release-prep.sh 0.5.0 again once gh api can pass" \
	"$rc $(sed 's/commit [0-9a-f]\{40\} /commit SHA /' "$out")"
same "a commit GitHub did not sign: the clone is on main, with no release branch here or on origin" main \
	"$(git -C "$clone" symbolic-ref --short HEAD; git -C "$clone" status --porcelain; git -C "$clone" for-each-ref 'refs/heads/release-*'
		git -C "$origin" for-each-ref 'refs/heads/release-*'; git -C "$clone" worktree list --porcelain | grep '^worktree ' | sed 1d)"
run 0.5.0 --date 2026-12-10
expect "a run once GitHub signs takes the core tag" 0 "release-prep: origin/main is $three, and its checks ci and red-green-tests passed
release-prep: core/v0.5.0 is already at $three, whose core/ is origin/main's, so this release takes it
release-prep: release-0.5.0: the root requires core v0.5.0, CHANGELOG.md's Unreleased entries are under 0.5.0, dated 2026-12-10, and the README's go get names core@v0.5.0
$(pushed 0.5.0)
release-prep: opened https://github.com/orilloai/placket/pull/7" &&
	released "the run once GitHub signs" 0.5.0 2026-12-10 "$three" "$three"

# R7: the script interrupted once the core tag is pushed, while go runs on the release branch: the
# worktree and the release branch are removed, and a run for the same version takes the core tag.
back_to_main
publish v0.6.0 "$three"
INTERRUPT=1
export INTERRUPT
run 0.6.0 --date 2026-12-10
unset INTERRUPT
expect "an interrupt once the core tag is pushed" 1 "release-prep: origin/main is $three, and its checks ci and red-green-tests passed
release-prep: tagged core/v0.6.0 at $three and pushed it
release-prep: interrupted"
same "an interrupt: the clone is on main, with no release branch here or on origin, and no worktree left" main \
	"$(git -C "$clone" symbolic-ref --short HEAD; git -C "$clone" status --porcelain; git -C "$clone" for-each-ref 'refs/heads/release-*'
		git -C "$origin" for-each-ref 'refs/heads/release-*'; git -C "$clone" worktree list --porcelain | grep '^worktree ' | sed 1d)"
run 0.6.0 --date 2026-12-10
expect "a run after an interrupt takes the core tag" 0 "release-prep: origin/main is $three, and its checks ci and red-green-tests passed
release-prep: core/v0.6.0 is already at $three, whose core/ is origin/main's, so this release takes it
release-prep: release-0.6.0: the root requires core v0.6.0, CHANGELOG.md's Unreleased entries are under 0.6.0, dated 2026-12-10, and the README's go get names core@v0.6.0
$(pushed 0.6.0)
release-prep: opened https://github.com/orilloai/placket/pull/7" &&
	released "the run after an interrupt" 0.6.0 2026-12-10 "$three" "$three"

# R8: a clone of one other branch alone, at origin's main, whose origin/main is an old commit that a
# fetch of its own branches would not move: the script reads origin's main as it is now.
back_to_main
git -C "$origin" branch -q topic "$three"
git clone -q --single-branch --branch topic "$origin" "$tmp/single"
git -C "$tmp/single" update-ref refs/remotes/origin/main "$first"
publish v0.7.0 "$three"
write_checks success success
: >"$GH_LOG"
(cd "$tmp/single" && "$prep" 0.7.0 --date 2026-12-10) >"$out" 2>&1
rc=$?
expect "a clone of one other branch, its origin/main old, reads origin's main" 0 "release-prep: origin/main is $three, and its checks ci and red-green-tests passed
release-prep: tagged core/v0.7.0 at $three and pushed it
release-prep: release-0.7.0: the root requires core v0.7.0, CHANGELOG.md's Unreleased entries are under 0.7.0, dated 2026-12-10, and the README's go get names core@v0.7.0
$(pushed 0.7.0)
release-prep: opened https://github.com/orilloai/placket/pull/7"
same "a clone of one other branch: origin/release-0.7.0 there is origin's, and no branch is made" "refs/heads/topic $(git -C "$origin" rev-parse release-0.7.0)" \
	"$(git -C "$tmp/single" for-each-ref --format='%(refname)' refs/heads) $(git -C "$tmp/single" rev-parse -q --verify refs/remotes/origin/release-0.7.0)"
git -C "$origin" branch -q -D topic

# R9: the script interrupted while it pushes the core tag, before origin takes it: the tag is not
# left in the clone, and a run for the same version tags the core and goes on.
back_to_main
publish v0.8.0 "$three"
printf '#!/bin/sh\nkill -TERM "$(ps -o ppid= -p "$PPID" | tr -d " ")"\nexit 1\n' >"$clone/.git/hooks/pre-push"
chmod +x "$clone/.git/hooks/pre-push"
run 0.8.0 --date 2026-12-10
rm "$clone/.git/hooks/pre-push"
expect "an interrupt while the core tag is pushed" 1 "release-prep: origin/main is $three, and its checks ci and red-green-tests passed
release-prep: interrupted"
same "an interrupt while the core tag is pushed: no core/v0.8.0 here or on origin" '' \
	"$(git -C "$clone" tag -l core/v0.8.0; git -C "$origin" tag -l core/v0.8.0)"
run 0.8.0 --date 2026-12-10
expect "a run after an interrupt while the core tag is pushed tags the core" 0 "release-prep: origin/main is $three, and its checks ci and red-green-tests passed
release-prep: tagged core/v0.8.0 at $three and pushed it
release-prep: release-0.8.0: the root requires core v0.8.0, CHANGELOG.md's Unreleased entries are under 0.8.0, dated 2026-12-10, and the README's go get names core@v0.8.0
$(pushed 0.8.0)
release-prep: opened https://github.com/orilloai/placket/pull/7" &&
	released "the run after an interrupt while the core tag is pushed" 0.8.0 2026-12-10 "$three" "$three"

# R10: a clone whose git pushes, with every push, each annotated tag that points into what it pushes
# (push.followTags), and that holds such a tag of its own: the core tag reaches origin alone.
back_to_main
publish v0.8.1 "$three"
git -C "$clone" config push.followTags true
git -C "$clone" tag -a other -m "Another tag of the clone's own" origin/main
run 0.8.1 --date 2026-12-10
git -C "$clone" config --unset push.followTags
expect "a release with push.followTags set" 0 "release-prep: origin/main is $three, and its checks ci and red-green-tests passed
release-prep: tagged core/v0.8.1 at $three and pushed it
release-prep: release-0.8.1: the root requires core v0.8.1, CHANGELOG.md's Unreleased entries are under 0.8.1, dated 2026-12-10, and the README's go get names core@v0.8.1
$(pushed 0.8.1)
release-prep: opened https://github.com/orilloai/placket/pull/7"
same "a release with push.followTags set pushes the core tag alone, and leaves the clone's other tag in the clone" \
	"$(printf 'core/v0.8.1\nother')" "$(git -C "$origin" tag -l core/v0.8.1 other; git -C "$clone" tag -l other)"
git -C "$clone" tag -d other >/dev/null

# R11: the script interrupted the moment git has made the core tag in the clone, before it pushes it:
# the tag is not left in the clone, and a run for the same version tags the core and goes on.
back_to_main
publish v0.8.2 "$three"
cat >"$clone/.git/hooks/reference-transaction" <<'EOF'
#!/bin/sh
# Once refs/tags/core/v0.8.2 is made, sends the script a TERM: $PPID is git, and git's parent the script.
[ "$1" = committed ] || exit 0
awk '$3 == "refs/tags/core/v0.8.2" && $2 !~ /^0+$/ { made = 1 } END { exit !made }' || exit 0
kill -TERM "$(ps -o ppid= -p "$PPID" | tr -d " ")"
EOF
chmod +x "$clone/.git/hooks/reference-transaction"
run 0.8.2 --date 2026-12-10
rm "$clone/.git/hooks/reference-transaction"
expect "an interrupt once the core tag is made in the clone" 1 "release-prep: origin/main is $three, and its checks ci and red-green-tests passed
release-prep: interrupted"
same "an interrupt once the core tag is made in the clone: no core/v0.8.2 here or on origin" '' \
	"$(git -C "$clone" tag -l core/v0.8.2; git -C "$origin" tag -l core/v0.8.2)"
run 0.8.2 --date 2026-12-10
expect "a run after an interrupt once the core tag is made tags the core" 0 "release-prep: origin/main is $three, and its checks ci and red-green-tests passed
release-prep: tagged core/v0.8.2 at $three and pushed it
release-prep: release-0.8.2: the root requires core v0.8.2, CHANGELOG.md's Unreleased entries are under 0.8.2, dated 2026-12-10, and the README's go get names core@v0.8.2
$(pushed 0.8.2)
release-prep: opened https://github.com/orilloai/placket/pull/7" &&
	released "the run after an interrupt once the core tag is made" 0.8.2 2026-12-10 "$three" "$three"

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
# git status shows no file it does not track when status.showUntrackedFiles is no.
git -C "$clone" config status.showUntrackedFiles no
refused "a working tree with a file not committed is refused, whatever status.showUntrackedFiles says" 1 \
	"release-prep: refused: the working tree has changes; commit or stash them first" 0.11.0
git -C "$clone" config --unset status.showUntrackedFiles
rm "$clone/scratch.txt"

# The clone checked out anywhere but origin's main: behind it, or on a branch of its own.
git -C "$clone" checkout -q --detach "$first"
refused "a clone checked out behind origin/main is refused" 1 \
	"release-prep: refused: the clone is at $first, not origin/main's $three; run it in a fresh clone of main" 0.11.0
git -C "$clone" checkout -q -b topic main
echo 'Not reviewed.' >"$clone/NOTES.md"
git -C "$clone" commit -q -am 'A change of the clone'"'"'s own'
refused "a clone on a branch of its own is refused" 1 \
	"release-prep: refused: the clone is at $(git -C "$clone" rev-parse HEAD), not origin/main's $three; run it in a fresh clone of main" 0.11.0
git -C "$clone" checkout -q main
git -C "$clone" branch -q -D topic

# A major version Go cannot take of a core module path with no suffix such as /v2 tags nothing.
refused "a major version 2 is refused" 1 \
	"release-prep: refused: 2.0.0: Go takes only v0 and v1 of the core, whose module path has no major version suffix" 2.0.0
refused "a major version 10 is refused" 1 \
	"release-prep: refused: 10.0.0: Go takes only v0 and v1 of the core, whose module path has no major version suffix" 10.0.0
same "a major version Go cannot take: no core tag of it here or on origin" '' \
	"$(git -C "$clone" tag -l 'core/v2*' 'core/v10*'; git -C "$origin" tag -l 'core/v2*' 'core/v10*')"

cp "$clone/.git/index" "$tmp/index"
echo 'not an index' >"$clone/.git/index"
run 0.11.0
same "a working tree whose status git cannot read is refused" \
	"1 release-prep: refused: cannot read the working tree's status" "$rc $(sed -n '$p' "$out")"
cp "$tmp/index" "$clone/.git/index"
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
checks gone
refused "origin/main whose checks gh cannot read is refused" 1 "release-prep: refused: cannot read origin/main's checks with gh" 0.11.0
checks success success none
refused "origin/main with no run of the loom workflow on its push is refused" 1 \
	"release-prep: refused: origin/main's check ci is missing, not success" 0.11.0
checks success success

git -C "$clone" tag -a core/v0.11.0 -m "placket core v0.11.0" origin/main
refused "a core tag in the clone that is not on origin is refused" 1 \
	"release-prep: refused: core/v0.11.0 is a tag in this clone that is not on origin as it is here; delete it with git tag -d core/v0.11.0" 0.11.0
git -C "$clone" tag -d core/v0.11.0 >/dev/null

# Another run makes core/v0.11.0 in the clone after this one found none: this one cannot make the
# tag, and is refused, leaving the other's tag as it is.
GH_RACE=0.11.0
export GH_RACE
run 0.11.0
unset GH_RACE
other=$(git -C "$clone" rev-parse -q --verify refs/tags/core/v0.11.0)
same "a core tag another run made first: refused" "1 release-prep: refused: cannot tag core/v0.11.0" "$rc $(sed -n '$p' "$out")"
same "a core tag another run made first is left in the clone, and is not on origin" "tag placket core v0.11.0 " \
	"$(git -C "$clone" for-each-ref --format='%(objecttype) %(contents:subject)' refs/tags/core/v0.11.0) $(git -C "$origin" tag -l core/v0.11.0)"
[ -z "$other" ] || git -C "$clone" tag -d core/v0.11.0 >/dev/null

# A core tag on origin for the version, its core/ origin/main's, that is not annotated as the script
# annotates one: a tag with no annotation, and one annotated otherwise.
git -C "$origin" tag core/v0.11.0 main
refused "a core tag with no annotation is refused" 1 \
	"release-prep: refused: core/v0.11.0 is not a tag annotated \"placket core v0.11.0\"; release the next version" 0.11.0
git -C "$origin" tag -d core/v0.11.0 >/dev/null
git -C "$clone" tag -d core/v0.11.0 >/dev/null
git -C "$origin" tag -a core/v0.11.0 -m "placket core v0.11.0, by hand" main
refused "a core tag annotated otherwise is refused" 1 \
	"release-prep: refused: core/v0.11.0 is not a tag annotated \"placket core v0.11.0\"; release the next version" 0.11.0
git -C "$origin" tag -d core/v0.11.0 >/dev/null
git -C "$clone" tag -d core/v0.11.0 >/dev/null

cp "$seed/CHANGELOG.md" "$tmp/changelog"
# A version whose release pull request merged, its section in the changelog, and whose release
# workflow stopped before it tagged v0.11.0: new entries under Unreleased since, and no tag of 0.11.0.
printf '# Changelog\n\n## Unreleased\n\n### Fixed\n\n- Something since.\n\n## [0.11.0] - 2026-12-01\n\n### Changed\n\n- Something new.\n\n## [0.1.0] - 2026-11-24\n\n### Added\n\n- The first release.\n' >"$seed/CHANGELOG.md"
seed_commit 'A section for 0.11.0, with no tag of it' >/dev/null
sync
refused "a version with a section in the changelog already is refused" 1 \
	"release-prep: refused: CHANGELOG.md at origin/main already has a section for 0.11.0; release the next version" 0.11.0
printf '# Changelog\n\n## Unreleased\n\n## [0.1.0] - 2026-11-24\n\n### Added\n\n- The first release.\n' >"$seed/CHANGELOG.md"
seed_commit 'Nothing under Unreleased' >/dev/null
sync
refused "a changelog with nothing under Unreleased is refused" 1 \
	"release-prep: refused: CHANGELOG.md at origin/main has no entries under ## Unreleased" 0.11.0
cp "$tmp/changelog" "$seed/CHANGELOG.md"
printf '# placket\n' >"$seed/README.md"
seed_commit 'No go get line' >/dev/null
sync
refused "a README with no go get line for the core is refused" 1 \
	"release-prep: refused: README.md at origin/main has no line go get $core@vX.Y.Z" 0.11.0

# R12: origin/main whose root requires the core at v0.0.0 replaced with ./core, as it may between
# releases (docs/rules/modules.md): the release drops the replace and requires the core tag, and
# release-detect takes the release pull request's merge. Then the same with the replace naming the
# version, v0.0.0 => ./core.
# detected <name> <version> <base>: release-detect, run in origin, reads the push of release-<version>
# onto <base> as the release of <version>.
detected() {
	same "$1: release-detect takes it" "release $2" "$(cd "$origin" && "$root/scripts/release-detect.sh" \
		--before "$3" --after "$(git rev-parse "refs/heads/release-$2")" --today 2026-12-10 --release-state none 2>&1)"
}
back_to_main
printf '# placket\n\n```sh\ngo get %s@v0.1.0\n```\n' "$core" >"$seed/README.md"
cp "$seed/go.mod" "$tmp/go.mod"
cp "$seed/go.sum" "$tmp/go.sum"
for form in "$core" "$core v0.0.0"; do
	case $form in *' '*) v=0.12.1 ;; *) v=0.12.0 ;; esac
	printf 'module github.com/orilloai/placket\n\ngo 1.27\n\nrequire %s v0.0.0\n\nreplace %s => ./core\n' "$core" "$form" >"$seed/go.mod"
	(cd "$seed" && go mod tidy) >"$out" 2>&1 || { sed 's/^/    | /' "$out"; echo "FAIL the seed's go mod tidy, replaced"; failed=1; }
	base=$(seed_commit "The root builds on the core in the tree: replace $form")
	sync
	publish "v$v" "$base"
	run "$v" --date 2026-12-10
	expect "a release from a root that replaces the core ($form => ./core)" 0 "release-prep: origin/main is $base, and its checks ci and red-green-tests passed
release-prep: tagged core/v$v at $base and pushed it
release-prep: release-$v: the root requires core v$v, CHANGELOG.md's Unreleased entries are under $v, dated 2026-12-10, and the README's go get names core@v$v
$(pushed "$v")
release-prep: opened https://github.com/orilloai/placket/pull/7" &&
		released "the release from a replaced core ($form)" "$v" 2026-12-10 "$base" "$base" &&
		detected "the release from a replaced core ($form)" "$v" "$base"
	back_to_main
done
cp "$tmp/go.mod" "$seed/go.mod"
cp "$tmp/go.sum" "$seed/go.sum"
seed_commit 'The root requires the tagged core again' >/dev/null
sync

# R13: the release command on a root with no replace, as in R1 to R11, passes release-detect too.
publish v0.12.2 "$(git -C "$origin" rev-parse main)"
base=$(git -C "$origin" rev-parse main)
run 0.12.2 --date 2026-12-10
expect "a release from a root that requires a tagged core" 0 "release-prep: origin/main is $base, and its checks ci and red-green-tests passed
release-prep: tagged core/v0.12.2 at $base and pushed it
release-prep: release-0.12.2: the root requires core v0.12.2, CHANGELOG.md's Unreleased entries are under 0.12.2, dated 2026-12-10, and the README's go get names core@v0.12.2
$(pushed 0.12.2)
release-prep: opened https://github.com/orilloai/placket/pull/7" &&
	released "the release from a tagged core" 0.12.2 2026-12-10 "$base" "$base" &&
	detected "the release from a tagged core" 0.12.2 "$base"
back_to_main

# R14: a go.mod that still replaces the core once the core is required at its tag fails the run: no
# release branch is made, and the core tag stays pushed for a run once the step can pass.
publish v0.12.3 "$base"
REPLACE_AFTER_TIDY=1
export REPLACE_AFTER_TIDY
run 0.12.3 --date 2026-12-10
unset REPLACE_AFTER_TIDY
expect "a go.mod that still replaces the core fails the run" 1 "release-prep: origin/main is $base, and its checks ci and red-green-tests passed
release-prep: tagged core/v0.12.3 at $base and pushed it
    | go.mod replaces core with ./core
release-prep: failed: go.mod: core/v0.12.3 is pushed; run release-prep.sh 0.12.3 again once go.mod can pass"
same "a go.mod that still replaces the core: no release branch here or on origin, and no worktree left" main \
	"$(git -C "$clone" symbolic-ref --short HEAD; git -C "$clone" status --porcelain; git -C "$clone" for-each-ref 'refs/heads/release-*'
		git -C "$origin" for-each-ref 'refs/heads/release-*'; git -C "$clone" worktree list --porcelain | grep '^worktree ' | sed 1d)"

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
refused "a day past the end of its month is a usage error" 2 "release-prep: usage: --date YYYY-MM-DD" 0.11.0 --date 2026-02-31
refused "February 29 in a common year is a usage error" 2 "release-prep: usage: --date YYYY-MM-DD" 0.11.0 --date 2100-02-29
refused "a thirteenth month is a usage error" 2 "release-prep: usage: --date YYYY-MM-DD" 0.11.0 --date 2026-13-01
refused "a day zero is a usage error" 2 "release-prep: usage: --date YYYY-MM-DD" 0.11.0 --date 2026-12-00
# A date or a version is one line and nothing else: a line before or after it, or a newline at its
# end, is a usage error.
nl='
'
refused "a date followed by an extra line is a usage error" 2 "release-prep: usage: --date YYYY-MM-DD" 0.11.0 --date "2026-12-09${nl}extra"
refused "a date after an extra line is a usage error" 2 "release-prep: usage: --date YYYY-MM-DD" 0.11.0 --date "extra${nl}2026-12-09"
refused "a date with a newline at its end is a usage error" 2 "release-prep: usage: --date YYYY-MM-DD" 0.11.0 --date "2026-12-09$nl"
refused "a version followed by an extra line is a usage error" 2 "release-prep: usage: release-prep.sh X.Y.Z [--date YYYY-MM-DD]" \
	"0.11.0${nl}extra" --date 2026-12-09
# The make target gives VERSION and DATE to the script as they are: a value that holds shell syntax
# is refused as a usage error, and runs nothing.
# make_prep <name> <usage> <assignment>...: make release-prep with the assignments prints exactly the
# usage line <usage>, and the file ran is not made.
make_prep() {
	name=$1 want=$2
	shift 2
	env -u MAKEFLAGS -u MAKELEVEL make -s --no-print-directory -C "$root" release-prep "$@" >"$out" 2>&1
	same "make release-prep with $name: refused as a usage error, running nothing" \
		"$(printf 'release-prep: usage: %s\nnothing ran' "$want")" \
		"$(sed -n 1p "$out"; if [ -e "$tmp/ran" ]; then echo ran; else echo nothing ran; fi)"
	rm -f "$tmp/ran"
}
usage='release-prep.sh X.Y.Z [--date YYYY-MM-DD]'
make_prep 'a VERSION that closes its quotes' "$usage" "VERSION=x\"; touch $tmp/ran; \""
make_prep 'a VERSION with a command substitution' "$usage" "VERSION=x\$\$(touch $tmp/ran)"
make_prep 'a DATE that closes its quotes' '--date YYYY-MM-DD' VERSION=0.11.0 "DATE=x\"; touch $tmp/ran; \""
make_prep 'a DATE with backquotes' '--date YYYY-MM-DD' VERSION=0.11.0 "DATE=x\`touch $tmp/ran\`"
make_prep 'a VERSION that closes a single quote' "$usage" "VERSION=x'; touch $tmp/ran; '"
make_prep 'a VERSION that names a function of make' "$usage" "VERSION=\$(shell touch $tmp/ran)"
make_prep 'a DATE that names a function of make' '--date YYYY-MM-DD' VERSION=0.11.0 "DATE=\$(shell touch $tmp/ran)"

mkdir "$tmp/nowhere"
(cd "$tmp/nowhere" && GIT_CEILING_DIRECTORIES=$tmp "$prep" 0.11.0) >"$out" 2>&1
rc=$?
expect "outside a git clone it is refused" 1 "release-prep: refused: not in a git clone"

exit $failed
