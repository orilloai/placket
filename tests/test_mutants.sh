#!/bin/sh
# The self-test of make ci's step mutants (tools/mutants/mutants.sh): a gated package scoring below
# its floor refuses, a package outside them is only reported, and a run other than GitHub's job ci on a push to main
# mutates only the gated packages' changed files.
#
# Each case makes a minimal copy: the Makefile, tools/mutants/ and the fixture tests/testdata/mutants/,
# a core module whose gated packages are signing (one mutant, killed) and receipts (four mutants, three
# of them killed, so 75.00%), and whose package other has one mutant no test reaches. The copy is a git
# repository with the fixture committed on main. A fixture's test file is kept as <name>_test.go.in and
# named at setup, so that no test run of this repository takes it for one of its own. The case then
# runs $setup there, when it is set, and `make mutants` with the floors signing=100.00 and
# receipts=75.00, and reads the output.
set -u

root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' INT TERM
failed=0
cases=0
setup=
event=
ref=
job=
floors='signing=100.00 receipts=75.00'

# copy: the minimal copy in $tmp/repo, its fixture committed on main with its tests named.
copy() {
	rm -rf "$tmp/repo"
	mkdir -p "$tmp/repo/tools"
	cp "$root/Makefile" "$tmp/repo/"
	cp -R "$root/tools/mutants" "$tmp/repo/tools/"
	cp -R "$root/tests/testdata/mutants/." "$tmp/repo/"
	(
		cd "$tmp/repo" &&
			for f in $(find core -name '*_test.go.in'); do mv "$f" "${f%.in}"; done &&
			git init -q -b main &&
			git add -A &&
			git -c user.name=test -c user.email=test@example.com commit -q -m fixture &&
			git checkout -q -b change
	)
}

# run <make arguments>: make the copy, run $setup in it, which is cleared, then `make mutants` with the
# floors and the arguments given, and GitHub's event, ref and job as $event, $ref and $job say, which
# are cleared: by default none, so a case runs as off GitHub even when this test runs on a push to
# main. MUTANTS is cleared too, since a make run as `make ci MUTANTS=all` exports it. The output goes
# to $tmp/out and the exit status to $rc.
run() {
	copy >"$tmp/out" 2>&1 || {
		rc=2
		return
	}
	if [ -n "$setup" ]; then
		s=$setup
		setup=
		(cd "$tmp/repo" && eval "$s") >"$tmp/out" 2>&1 || {
			echo "setup failed: $s" >>"$tmp/out"
			rc=2
			return
		}
	fi
	(cd "$tmp/repo" && GITHUB_EVENT_NAME=$event GITHUB_REF=$ref GITHUB_JOB=$job MUTANTS= MAKEFLAGS= MAKELEVEL= \
		make --no-print-directory mutants MUTANT_FLOORS="$floors" BASE=main "$@") >"$tmp/out" 2>&1
	rc=$?
	event=
	ref=
	job=
}

# has <line>: the output holds exactly that line.
has() {
	awk -v l="$1" '$0 == l { found = 1 } END { exit !found }' "$tmp/out"
}

bad() {
	echo "FAIL $name: $1"
	sed 's/^/    | /' "$tmp/out"
	failed=$((failed + 1))
}

# expect <rc> <line>...: make exited with rc (2 when the step refused), printed each line given, and printed its time.
expect() {
	want=$1
	shift
	if [ "$rc" -ne "$want" ]; then
		bad "exit $rc, not $want"
		return 1
	fi
	for l in "$@"; do
		if ! has "$l"; then
			bad "no line '$l'"
			return 1
		fi
	done
	if ! grep -q '^time: mutants: [0-9]*s$' "$tmp/out"; then
		bad "no time line"
		return 1
	fi
}

refused='mutants: refused: in each gated package, tests catch at least the share of planted bugs its floor names (docs/rules/tests.md#coverage-reported)'

# The whole core, as the ci job on a push to main runs it: each gated package at or above its floor passes, and a
# package outside them is reported, though no test reaches its mutant.
name=all-at-floor
cases=$((cases + 1))
run MUTANTS=all
if expect 0 'mutants: every package of the core, whole' \
	'mutants: core/other: 0 killed, 0 lived, 1 not covered, 0 timed out: 0.00%, reported' \
	'mutants: core/receipts: 3 killed, 0 lived, 1 not covered, 0 timed out: 75.00%, floor 75.00%' \
	'mutants: core/signing: 1 killed, 0 lived, 0 not covered, 0 timed out: 100.00%, floor 100.00%' \
	'mutants: ok'; then
	echo "ok   $name: every package is mutated; the gated ones pass at their floors, and other is reported"
fi

# GitHub's job ci on a push to main picks the whole core by itself.
name=push-to-main
cases=$((cases + 1))
event=push ref=refs/heads/main job=ci
run
if expect 0 'mutants: every package of the core, whole' 'mutants: ok'; then
	echo "ok   $name: the ci job on a push to main mutates the whole core"
fi

# Another job on the same push, such as the release's, mutates only what changed.
name=push-to-main-release
cases=$((cases + 1))
event=push ref=refs/heads/main job=release
run
if expect 0 "mutants: no file of core/signing core/receipts changed since $(cd "$tmp/repo" && git rev-parse --short main); no mutant run" 'mutants: ok'; then
	echo "ok   $name: another job on a push to main mutates only what changed"
fi

# A test deleted from a gated package drops its score below the floor: the step refuses, naming each
# mutant no test now catches.
name=all-test-deleted
cases=$((cases + 1))
setup='rm core/receipts/pos_test.go'
run MUTANTS=all
if expect 2 'mutants: core/receipts: 1 killed, 0 lived, 3 not covered, 0 timed out: 25.00%, below its floor 75.00%' \
	'mutants: core/receipts/r.go:9:33: NOT COVERED CONDITIONALS_BOUNDARY' \
	'mutants: core/receipts/r.go:9:33: NOT COVERED CONDITIONALS_NEGATION' "$refused"; then
	echo "ok   $name: a deleted test refuses the package, naming what lives"
fi

# A test that still runs the code but no longer checks it leaves mutants that live.
name=all-test-weakened
cases=$((cases + 1))
setup="printf 'package receipts\n\nimport \"testing\"\n\nfunc TestPos(t *testing.T) { _ = Pos(0) }\n' >core/receipts/pos_test.go"
run MUTANTS=all
if expect 2 'mutants: core/receipts: 1 killed, 2 lived, 1 not covered, 0 timed out: 25.00%, below its floor 75.00%' \
	'mutants: core/receipts/r.go:9:33: LIVED CONDITIONALS_BOUNDARY' "$refused"; then
	echo "ok   $name: a test that checks nothing leaves its mutants alive, and refuses"
fi

# A change that touches no file of a gated package runs no mutant, whatever else it changes.
name=changed-none
cases=$((cases + 1))
setup='echo "// A change." >>core/other/o.go && git add -A && git -c user.name=test -c user.email=test@example.com commit -q -m other'
run
if expect 0 "mutants: no file of core/signing core/receipts changed since $(cd "$tmp/repo" && git rev-parse --short main); no mutant run" 'mutants: ok' &&
	! grep -q 'core/other' "$tmp/out"; then
	echo "ok   $name: a change outside the gated packages runs no mutant"
fi

# A changed source file is mutated alone, uncommitted changes included.
name=changed-file
cases=$((cases + 1))
setup='echo "// A change." >>core/receipts/r.go'
run
if expect 0 'mutants: core/receipts: r.go: 3 killed, 0 lived, 0 not covered, 0 timed out: 100.00%, floor 75.00%' 'mutants: ok' &&
	! grep -q 'core/signing' "$tmp/out"; then
	echo "ok   $name: only the changed file of receipts is mutated"
fi

# A changed file that scores below the floor on its own is judged by its whole package.
name=changed-file-below
cases=$((cases + 1))
setup='echo "// A change." >>core/receipts/q.go'
run
if expect 0 'mutants: core/receipts: q.go: 0 killed, 0 lived, 1 not covered, 0 timed out: 0.00%, below its floor 75.00%; the whole package' \
	'mutants: core/receipts: 3 killed, 0 lived, 1 not covered, 0 timed out: 75.00%, floor 75.00%' 'mutants: ok'; then
	echo "ok   $name: a changed file below the floor is judged by its whole package"
fi

# A deleted test file changes what the package's tests catch anywhere in it: the whole package is
# mutated, and refuses.
name=changed-test-deleted
cases=$((cases + 1))
setup='git rm -q core/receipts/pos_test.go && git -c user.name=test -c user.email=test@example.com commit -q -m "delete a test"'
run
if expect 2 'mutants: core/receipts: its tests changed; the whole package' \
	'mutants: core/receipts: 1 killed, 0 lived, 3 not covered, 0 timed out: 25.00%, below its floor 75.00%' "$refused"; then
	echo "ok   $name: a deleted test file mutates its whole package, and refuses"
fi

# A removed source file leaves no file of it to mutate, and takes what it held from the package: the
# whole package is mutated and judged.
name=changed-file-removed
cases=$((cases + 1))
setup='git rm -q core/receipts/q.go && git -c user.name=test -c user.email=test@example.com commit -q -m "remove a file"'
run
if expect 0 'mutants: core/receipts: q.go removed; the whole package' \
	'mutants: core/receipts: 3 killed, 0 lived, 0 not covered, 0 timed out: 100.00%, floor 75.00%' 'mutants: ok' &&
	! grep -q 'core/signing' "$tmp/out"; then
	echo "ok   $name: a removed source file mutates its whole package"
fi

# A renamed source file is a removed one too: the whole package, and not the new name alone.
name=changed-file-renamed
cases=$((cases + 1))
setup='git mv core/receipts/r.go core/receipts/r2.go && git -c user.name=test -c user.email=test@example.com commit -q -m "rename a file"'
run
if expect 0 'mutants: core/receipts: r.go removed; the whole package' \
	'mutants: core/receipts: 3 killed, 0 lived, 1 not covered, 0 timed out: 75.00%, floor 75.00%' 'mutants: ok'; then
	echo "ok   $name: a renamed source file mutates its whole package"
fi

# Without a merge base, every gated package is mutated whole, and no other.
name=no-merge-base
cases=$((cases + 1))
run BASE=no-such-branch
if expect 0 'mutants: no merge base of no-such-branch and HEAD; every gated package, whole' \
	'mutants: core/signing: 1 killed, 0 lived, 0 not covered, 0 timed out: 100.00%, floor 100.00%' 'mutants: ok' &&
	! grep -q 'core/other' "$tmp/out"; then
	echo "ok   $name: with no merge base, the gated packages are mutated whole"
fi

# A floor that is not a percentage with two decimals stops the step before any mutant runs.
name=bad-floor
cases=$((cases + 1))
floors='signing=100 receipts=75.00'
run MUTANTS=all
floors='signing=100.00 receipts=75.00'
if expect 2 'mutants: MUTANT_FLOORS: signing=100: the floor is not a percentage with two decimals'; then
	echo "ok   $name: a floor without two decimals is refused"
fi

echo "$cases cases, $failed failed"
[ "$failed" -eq 0 ]
