#!/bin/sh
# tests/test_property_checks.sh chooses the faults it plants. On a change, each fault whose file the
# change touches, or whose Go test is in a file the change touches, and none, said in one line, when
# it touches neither; all of them when the change touches that test, the property checks or the
# threat model, when HEAD is on origin/main, when there is no origin/main, and when
# PLACKET_PROPERTY_CHECKS=all is set.
#
# Each case runs the test in a git repository made at run time from a copy of this one, with an
# origin/main, and with PLACKET_PROPERTY_CHECKS_LIST=1, which prints the faults it would plant, one a
# line, and runs no Go test.
set -u

root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' INT TERM
failed=0
repo=$tmp/repo
out=$tmp/out
journal=adapters/journal/journal.go
replay=adapters/local/replay_window_test.go

fail() {
	echo "FAIL: $*"
	failed=1
}

g() { git -C "$repo" -c user.name=placket -c user.email=placket@example.invalid -c commit.gpgsign=false "$@"; }

# commit <message>: commits the tree as it is.
commit() {
	g add -A
	g commit -q -m "$1"
}

# branch: a branch named change at origin/main, its tree clean.
branch() {
	g checkout -q -f -B change refs/remotes/origin/main
	g clean -q -f -d
}

# touch_file <path>: a line added to the end of a file of the repository.
touch_file() { printf '\n' >>"$repo/$1"; }

# choose [<setting>]: the faults the test chooses in the repository, with PLACKET_PROPERTY_CHECKS set
# to the setting, empty by default: its first line in $out.line, the faults in $out.faults, sorted.
# It fails when the test does not exit 0.
choose() {
	if ! PLACKET_PROPERTY_CHECKS=${1:-} PLACKET_PROPERTY_CHECKS_LIST=1 sh "$repo/tests/test_property_checks.sh" >"$out" 2>&1; then
		fail "the test refused in its list mode"
		sed 's/^/    /' "$out"
	fi
	grep -v '	' "$out" >"$out.line"
	grep '	' "$out" | sort >"$out.faults"
}

# expect_line <name> <line>: the test printed exactly that one line besides the faults.
expect_line() {
	[ "$(cat "$out.line")" = "$2" ] || {
		fail "$1: printed \"$(cat "$out.line")\", want \"$2\""
	}
}

# expect_all <name> <why>: every fault is chosen, for the reason given.
expect_all() {
	expect_line "$1" "property checks: planting all $total faults: $2"
	cmp -s "$out.faults" "$tmp/all" || fail "$1: did not choose every fault"
}

# expect_only <name> <path>: exactly the faults in the file given, or naming a Go test in it, and at
# least one.
expect_only() {
	awk -F'\t' -v f="$2" '$2 == f || $4 == f' "$tmp/all" >"$tmp/want"
	n=$(wc -l <"$tmp/want" | tr -d ' ')
	[ "$n" -gt 0 ] || fail "$1: no fault is in $2 or names a Go test in it; the case tests nothing"
	expect_line "$1" "property checks: planting $n of $total faults: each in a file the change touches, or naming a Go test in one"
	cmp -s "$out.faults" "$tmp/want" || {
		fail "$1: chose other faults than those of $2"
		diff "$tmp/want" "$out.faults" | sed 's/^/    /'
	}
}

# The repository: a copy of this one, without .git, committed once on main, with origin/main at it.
mkdir "$repo"
for f in "$root"/* "$root"/.[!.]*; do
	[ -e "$f" ] || continue
	[ "${f##*/}" = .git ] && continue
	cp -R "$f" "$repo/"
done
g init -q
g symbolic-ref HEAD refs/heads/main
commit main
g update-ref refs/remotes/origin/main HEAD

# Every fault, as PLACKET_PROPERTY_CHECKS=all lists them: as many as the test's list holds.
choose all
cp "$out.faults" "$tmp/all"
total=$(wc -l <"$tmp/all" | tr -d ' ')
listed=$(grep -cE "^(faults=')?[PA][0-9]+	" "$root/tests/test_property_checks.sh")
[ "$total" -gt 0 ] && [ "$total" -eq "$listed" ] || fail "PLACKET_PROPERTY_CHECKS=all chose $total faults, the test lists $listed"
expect_line "PLACKET_PROPERTY_CHECKS=all" "property checks: planting all $total faults: PLACKET_PROPERTY_CHECKS=all is set"

# A push to main: HEAD is origin/main.
choose
expect_all "HEAD on origin/main" "HEAD is on origin/main"

# No origin/main.
g update-ref -d refs/remotes/origin/main
choose
expect_all "no origin/main" "there is no origin/main to compare with"
g update-ref refs/remotes/origin/main HEAD

# A change to one file of code plants the faults in it, and those whose Go test is in it.
branch
touch_file "$journal"
commit "Change the journal"
choose
expect_only "a change to $journal" "$journal"

# A change to one test file plants the faults whose Go test is in it.
branch
touch_file "$replay"
commit "Change a test"
choose
expect_only "a change to $replay" "$replay"

# The working tree counts, as well as the commits.
branch
touch_file README.md
commit "Change the README"
touch_file "$journal"
choose
expect_only "an uncommitted change to $journal" "$journal"

# A pull request's merge: what main gained since the branch left it is not the change.
branch
touch_file "$journal"
commit "Change the journal"
g checkout -q -f main
touch_file core/receipts/verify.go
commit "Change verify on main"
g update-ref refs/remotes/origin/main HEAD
g checkout -q --detach HEAD
g merge -q --no-ff -m "Merge the change" change
choose
expect_only "a merge of a change to $journal" "$journal"
g checkout -q -f main

# A change to the test, the property checks or the threat model plants all.
for f in tests/test_property_checks.sh docs/security/property-checks.md docs/security/threat-model.md; do
	branch
	touch_file "$f"
	commit "Change $f"
	choose
	expect_all "a change to $f" "the change touches $f"
done

# A change that touches nothing a fault depends on plants none, and says so in one line.
branch
touch_file README.md
commit "Change the README"
choose
expect_line "a change to README.md" "property checks: planting none of $total faults: the change touches no file of a fault or of the Go test it names, nor this test, the property checks or the threat model"
[ -s "$out.faults" ] && fail "a change to README.md: chose faults"

# PLACKET_PROPERTY_CHECKS=all plants all, whatever the change.
choose all
expect_all "PLACKET_PROPERTY_CHECKS=all on a change" "PLACKET_PROPERTY_CHECKS=all is set"

[ "$failed" -eq 0 ] || exit 1
echo "property checks selection: ok"
