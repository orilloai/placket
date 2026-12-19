#!/bin/sh
# tests/test_independent.sh reads no bytes that hold a NUL byte as JSON, whatever jq it runs with, in
# the vector that holds such bytes. jq 1.7.1 and 1.8.1 as released, which Homebrew and macOS ship,
# stop reading at a NUL byte and exit 0, taking what came before it, or nothing, for the whole input,
# where Ubuntu's jq, the one GitHub runs, refuses the byte. A stand-in jq on PATH exits 0 with nothing
# printed for a file that holds a NUL byte, as the released ones do for a lone NUL byte, and hands
# anything else to the jq it stands in for. A copy of the check runs over the founding group and one
# receipts vector, whose receipt 1 is the one byte 00, named by hand as bytes that are not JSON:
# - the stand-in reads a lone NUL byte as released jq does, so the case below is the one a Mac meets;
# - the check reads the vector, and no failure names it;
# - no bytes that hold a NUL byte reach the stand-in.
set -u

root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' INT TERM
failed=0

fail() {
	echo "FAIL $1"
	shift
	for l; do printf '%s\n' "$l" | sed 's/^/    | /'; done
	failed=1
}
ok() { echo "ok   $1"; }

vector=receipts/a-mediator-that-is-not-a-reference.json
realjq=$(command -v jq) || { echo "FAIL jq: not found"; exit 1; }
mkdir "$tmp/bin"
cat >"$tmp/bin/jq" <<STUB
#!/bin/sh
for a; do
	if [ -f "\$a" ] && ! LC_ALL=C tr -d '\\000' <"\$a" | cmp -s - "\$a"; then
		echo "\$a" >>"$tmp/nul-read"
		exit 0
	fi
done
exec "$realjq" "\$@"
STUB
chmod +x "$tmp/bin/jq"

# The byte in octal: POSIX printf has no \x escape.
printf '\000' >"$tmp/nul"
out=$("$tmp/bin/jq" . "$tmp/nul")
rc=$?
if [ "$rc" -eq 0 ] && [ -z "$out" ] && [ -s "$tmp/nul-read" ]; then
	ok "the stand-in jq reads a lone NUL byte as empty input, exiting 0, as released jq does"
else
	fail "the stand-in jq does not read a NUL byte as released jq does (exit $rc)" "$out"
fi
: >"$tmp/nul-read"

mkdir -p "$tmp/tree/tests" "$tmp/tree/.github" "$tmp/tree/vectors/receipts"
cp "$root/tests/test_independent.sh" "$tmp/tree/tests/"
cp "$root/.github/openssl.sh" "$tmp/tree/.github/"
cp -R "$root/vectors/founding" "$tmp/tree/vectors/"
cp "$root/vectors/$vector" "$tmp/tree/vectors/receipts/"
printf '## Groups and the packages they test\n\n| `founding` | 3 | none |\n| `receipts` | 7 | none |\n' >"$tmp/tree/vectors/README.md"
PATH="$tmp/bin:$PATH" sh "$tmp/tree/tests/test_independent.sh" >"$tmp/out" 2>&1

if ! grep -q '^independent: receipts: [1-9][0-9]* hashes and signatures checked$' "$tmp/out"; then
	fail "the check did not read $vector" "$(cat "$tmp/out")"
elif grep -F "FAIL: $vector" "$tmp/out" >"$tmp/named"; then
	fail "under a jq that reads a NUL byte as empty input, the check fails $vector" "$(cat "$tmp/named")"
else
	ok "under a jq that reads a NUL byte as empty input, the check holds $vector, receipt 1 not JSON"
fi
if [ -s "$tmp/nul-read" ]; then
	fail "bytes that hold a NUL byte reached jq" "$(cat "$tmp/nul-read")"
else
	ok "no bytes that hold a NUL byte reached jq"
fi

exit $failed
