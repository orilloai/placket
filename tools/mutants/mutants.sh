#!/bin/sh
# mutants: the step of make ci that plants bugs in the core and counts how many a test catches
# (docs/rules/tests.md#coverage-reported). A mutation tool, Gremlins, changes one operator at a time in
# a package's code and runs that package's tests against it: a mutant is killed when a test fails, and
# lives when every test passes. A package's score is its killed mutants over the mutants a test could
# have killed: killed, lived and not covered. A mutant that timed out, or does not build, is in neither.
#
# The score of each gated package (core/signing, core/receipts, core/mediator) must be at least its
# floor, set from its first measured score and lowered only by the maintainer's ruling. Every other
# package of the core is reported, never gated.
#
# Which files it mutates is set by MUTANTS:
# - all: every package of the core, whole. The default in GitHub's job ci on a push to main. The
#   release job's make ci on the same push is a changed run, with nothing changed: the ci job has
#   already mutated that commit.
# - changed (any other run): only the gated packages' files that changed since the merge base of BASE
#   and HEAD, committed or not. A changed test file or testdata/ file changes what the package's tests
#   catch anywhere in it, so the whole package is mutated. A source file removed, or renamed, is gone
#   with what it held, and no file of it is left to mutate, so the whole package is mutated then too.
#   When the changed files score below the floor, the whole package is mutated and judged instead,
#   since the floor is the package's. Where no gated file changed, no mutant runs. Without a merge
#   base, every gated package is mutated whole.
#
# The environment: PLACKET_GREMLINS, the tool's binary; MUTANT_FLOORS, "<package>=<floor>" for each
# gated package, the floor a percentage with two decimals; MUTANTS and BASE, as above; MUTANT_WORK, a
# scratch directory of this user's own. Run from the repository's root.
set -u

step=mutants
rule='(docs/rules/tests.md#coverage-reported)'
work=$MUTANT_WORK
gremlins=$PLACKET_GREMLINS
mode=${MUTANTS:-}
if [ -z "$mode" ]; then
	if [ "${GITHUB_EVENT_NAME:-}" = push ] && [ "${GITHUB_REF:-}" = refs/heads/main ] && [ "${GITHUB_JOB:-}" = ci ]; then
		mode=all
	else
		mode=changed
	fi
fi
case $mode in all | changed) ;; *)
	echo "$step: MUTANTS=$mode: not all or changed"
	exit 1
	;;
esac

# Each run's report and the tool's own output stay in $work/mutants; this script prints the counts,
# and the tool's output only when it could not run.
rm -rf "$work/mutants"
mkdir "$work/mutants" || exit 1
refused=0

# The gated packages and their floors, each floor in hundredths of a percent.
gated=
for f in $MUTANT_FLOORS; do
	p=${f%%=*}
	v=${f#*=}
	case $v in
	[0-9].[0-9][0-9] | [0-9][0-9].[0-9][0-9] | 100.00) ;;
	*)
		echo "$step: MUTANT_FLOORS: $f: the floor is not a percentage with two decimals"
		exit 1
		;;
	esac
	[ -d "core/$p" ] || {
		echo "$step: MUTANT_FLOORS: $f: no package core/$p"
		exit 1
	}
	gated="$gated $p"
done
floor() {
	for f in $MUTANT_FLOORS; do
		if [ "${f%%=*}" = "$1" ]; then
			v=${f#*=}
			echo "${v%.*}${v#*.}" | sed 's/^0*//; s/^$/0/'
			return
		fi
	done
}
isgated() {
	case " $gated " in *" $1 "*) return 0 ;; esac
	return 1
}

# percent <hundredths>: 9825 as 98.25.
percent() {
	printf '%d.%02d' $(($1 / 100)) $(($1 % 100))
}

# mutate <package> <name> <file>...: run the tool over core/<package>, on the files named, or every file
# when none is, never a subpackage's. It leaves the counts in k (killed), l (lived), c (not covered), t
# (timed out) and the score in hundredths in s (-1 when no mutant was judged), and fails when the tool
# could not run.
mutate() {
	pkg=$1
	name=$2
	shift 2
	keep=" $* "
	# A subpackage's files are left out, and, when files are named, every other file of the package.
	set -- -E /
	if [ "$keep" != "  " ]; then
		for g in "core/$pkg"/*.go; do
			b=${g##*/}
			case $b in *_test.go) continue ;; esac
			case $keep in *" $b "*) continue ;; esac
			set -- "$@" -E "^$(echo "$b" | sed 's/[.]/[.]/g')\$"
		done
	fi
	out="$work/mutants/$name"
	rc=0
	(cd core && "$gremlins" unleash --silent --output="$out.json" \
		--invert-assignments --invert-bitwise --invert-bwassign --invert-logical --invert-loopctrl \
		--remove-self-assignments "$@" "./$pkg") >"$out.out" 2>&1 || rc=$?
	if [ "$rc" -ne 0 ]; then
		cat "$out.out"
		echo "$step: core/$pkg: the mutation tool could not run (exit $rc)"
		return 1
	fi
	set -- $(jq -r '[.files[]?.mutations[]?.status] |
		[map(select(. == "KILLED")), map(select(. == "LIVED")), map(select(. == "NOT COVERED")),
			map(select(. == "TIMED OUT"))] | map(length) | @sh' "$out.json") || return 1
	k=$1 l=$2 c=$3 t=$4
	j=$((k + l + c))
	if [ "$j" -eq 0 ]; then s=-1; else s=$((k * 10000 / j)); fi
}

# counts: the line of counts mutate left.
counts() {
	if [ "$s" -lt 0 ]; then sc="no mutant judged"; else sc="$(percent "$s")%"; fi
	echo "$k killed, $l lived, $c not covered, $t timed out: $sc"
}

# survivors <name> <package>: one line for each mutant of the run that lived or no test reached.
survivors() {
	jq -r --arg p "core/$2/" --arg step "$step" '.files[]? | .file_name as $f | .mutations[]? |
		select(.status == "LIVED" or .status == "NOT COVERED") |
		"\($step): \($p)\($f):\(.line):\(.column): \(.status) \(.type)"' "$work/mutants/$1.json"
}

# judge <package> <name>: hold the run's score against the package's floor.
judge() {
	fl=$(floor "$1")
	if [ "$s" -lt 0 ] && [ "$t" -gt 0 ]; then
		echo "$step: core/$1: $(counts): every mutant timed out, so the tests judged none"
		refused=1
	elif [ "$s" -ge 0 ] && [ "$s" -lt "$fl" ]; then
		survivors "$2" "$1"
		echo "$step: core/$1: $(counts), below its floor $(percent "$fl")%"
		refused=1
	else
		echo "$step: core/$1: $(counts), floor $(percent "$fl")%"
	fi
}

if [ "$mode" = all ]; then
	echo "$step: every package of the core, whole"
	for pkg in $(cd core && go list -f '{{if .GoFiles}}{{.ImportPath}}{{end}}' ./... | sed 's|^[^/]*/[^/]*/[^/]*/core/||'); do
		n=$(echo "$pkg" | tr / _)
		mutate "$pkg" "$n" || exit 1
		if isgated "$pkg"; then judge "$pkg" "$n"; else echo "$step: core/$pkg: $(counts), reported"; fi
	done
else
	base=$(git merge-base "${BASE:-origin/main}" HEAD 2>/dev/null) || base=
	if [ -z "$base" ]; then
		echo "$step: no merge base of ${BASE:-origin/main} and HEAD; every gated package, whole"
		changed=
	else
		changed=$({ git diff --no-renames --name-only "$base" -- core && git ls-files --others --exclude-standard -- core; } | sort -u)
	fi
	ran=0
	for pkg in $gated; do
		files=
		whole=
		removed=
		if [ -z "$base" ]; then whole=1; fi
		for f in $(printf '%s\n' "$changed" | grep "^core/$pkg/" || :); do
			case ${f#core/"$pkg"/} in
			*/* | *_test.go) whole=1 ;;
			*.go)
				if [ -e "$f" ]; then
					files="$files ${f##*/}"
				else
					whole=1
					removed="$removed ${f##*/}"
				fi
				;;
			esac
		done
		[ -n "$whole" ] || [ -n "$files" ] || continue
		ran=1
		if [ -z "$whole" ]; then
			mutate "$pkg" "$pkg-changed" $files || exit 1
			fl=$(floor "$pkg")
			if [ "$s" -lt "$fl" ] && { [ "$s" -ge 0 ] || [ "$t" -gt 0 ]; }; then
				echo "$step: core/$pkg:$files: $(counts), below its floor $(percent "$fl")%; the whole package"
				whole=1
			else
				echo "$step: core/$pkg:$files: $(counts), floor $(percent "$fl")%"
				continue
			fi
		elif [ -n "$removed" ]; then
			echo "$step: core/$pkg:$removed removed; the whole package"
		elif [ -n "$base" ]; then
			echo "$step: core/$pkg: its tests changed; the whole package"
		fi
		mutate "$pkg" "$pkg" || exit 1
		judge "$pkg" "$pkg"
	done
	if [ "$ran" -eq 0 ]; then
		echo "$step: no file of$(for p in $gated; do printf ' core/%s' "$p"; done) changed since $(git rev-parse --short "$base"); no mutant run"
	fi
fi

if [ "$refused" -ne 0 ]; then
	echo "$step: refused: in each gated package, tests catch at least the share of planted bugs its floor names $rule"
	exit 1
fi
echo "$step: ok"
