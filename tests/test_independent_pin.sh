#!/bin/sh
# tests/test_independent.sh names the openssl it runs, by version and path. When that is not the
# OpenSSL .github/openssl.sh pins, it says so before any failure and again whenever it stops failed.
# A stand-in openssl answers `version` with the line it is given and `list` with the algorithms it is
# given, and fails anything else, so the check stops early:
# - with no ML-DSA-87 listed and PLACKET_INDEPENDENT_ML_DSA=required, it stops before any vector:
#   under a release other than the pin, and one that only starts with the pin, such as 4.1.10 for
#   4.1.1, the version and path, the note, the failure and the note again, and nothing else; under
#   the pinned release, the version and path and the failure alone;
# - under LibreSSL, refused as no OpenSSL 3.0 or later, the note comes before and after the refusal;
# - a copy of the check over a vectors directory of one empty group reaches its final refusal, after
#   which the note comes again;
# - a copy of the check beside a .github/openssl.sh whose pin command prints no <version>-<sha256>
#   fails, naming the script, rather than taking every openssl for another.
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

pin=$(sh "$root/.github/openssl.sh" pin) || pin=
pinned=${pin%-*}
[ -n "$pinned" ] && [ "$pinned" != "$pin" ] || { echo "FAIL .github/openssl.sh pin printed no <version>-<sha256>: $pin"; exit 1; }

cat >"$tmp/openssl" <<'EOF'
#!/bin/sh
case ${1:-} in
version) echo "$STUB_VERSION" ;;
list) echo "${STUB_LIST:-}" ;;
*) exit 1 ;;
esac
EOF
chmod +x "$tmp/openssl"

note="independent: this openssl is not OpenSSL $pinned, the release GitHub runs this check with (.github/openssl.sh). A failure may come from this openssl or this platform rather than the vectors: run the check again with the pinned release (CONTRIBUTING.md)"

# run <version line> <check> [<algorithms>]: the check's output under the stand-in, in $tmp/out,
# with ML-DSA-87 required, and its exit status.
run() {
	STUB_VERSION=$1 STUB_LIST=${3:-} PLACKET_OPENSSL="$tmp/openssl" PLACKET_INDEPENDENT_ML_DSA=required \
		sh "$2" >"$tmp/out" 2>&1
}

# expect <what> <exit status> <line>...: the output is exactly the lines given, and the status is
# not 0.
expect() {
	_what=$1 _rc=$2
	shift 2
	printf '%s\n' "$@" >"$tmp/want"
	if [ "$_rc" -ne 0 ] && cmp -s "$tmp/want" "$tmp/out"; then
		ok "$_what"
	else
		fail "$_what (exit $_rc)" "$(cat "$tmp/out")"
	fi
}

for v in 3.0.0 "${pinned}0"; do
	line="OpenSSL $v 1 Jan 2026 (Library: stand-in)"
	run "$line" "$root/tests/test_independent.sh"
	expect "OpenSSL $v, not the pinned $pinned: its version and path, the note, the failure and the note again" $? \
		"independent: $line: $tmp/openssl" "$note" \
		"independent: FAIL: $line does not verify ML-DSA-87, and PLACKET_INDEPENDENT_ML_DSA=required: name OpenSSL 3.5 or later in PLACKET_OPENSSL (vectors/README.md)" \
		"$note"
done

line="OpenSSL $pinned 1 Jan 2026 (Library: stand-in)"
run "$line" "$root/tests/test_independent.sh"
expect "the pinned OpenSSL $pinned: its version and path and the failure, and no note" $? \
	"independent: $line: $tmp/openssl" \
	"independent: FAIL: $line does not verify ML-DSA-87, and PLACKET_INDEPENDENT_ML_DSA=required: name OpenSSL 3.5 or later in PLACKET_OPENSSL (vectors/README.md)"

run "LibreSSL 3.3.6" "$root/tests/test_independent.sh"
expect "LibreSSL: the note before and after its refusal" $? \
	"independent: LibreSSL 3.3.6: $tmp/openssl" "$note" \
	"independent: openssl is not OpenSSL 3.0 or later: LibreSSL 3.3.6" "$note"

# A copy of the check over one empty group: it reads no vector, so it stops at its final refusal.
mkdir -p "$tmp/tree/tests" "$tmp/tree/.github" "$tmp/tree/vectors/canonical"
cp "$root/tests/test_independent.sh" "$tmp/tree/tests/"
cp "$root/.github/openssl.sh" "$tmp/tree/.github/"
printf '## Groups and the packages they test\n\n| `canonical` | none | none |\n' >"$tmp/tree/vectors/README.md"
run "OpenSSL 3.0.0 1 Jan 2026 (Library: stand-in)" "$tmp/tree/tests/test_independent.sh" ML-DSA-87
rc=$?
if [ "$rc" -ne 0 ] && [ "$(sed -n 2p "$tmp/out")" = "$note" ] &&
	[ "$(tail -n 2 "$tmp/out" | sed -n 1p)" = "independent: refused: a hash or signature of the vectors does not hold under openssl (vectors/README.md)" ] &&
	[ "$(tail -n 1 "$tmp/out")" = "$note" ]; then
	ok "the final refusal: the note before any failure, and again after the refusal"
else
	fail "the final refusal is not followed by the note (exit $rc)" "$(cat "$tmp/out")"
fi

printf '#!/bin/sh\necho 4.1.1\n' >"$tmp/tree/.github/openssl.sh"
run "OpenSSL 4.1.1 1 Jan 2026 (Library: stand-in)" "$tmp/tree/tests/test_independent.sh"
expect "a pin command that prints no <version>-<sha256>: the check fails, naming .github/openssl.sh" $? \
	"independent: OpenSSL 4.1.1 1 Jan 2026 (Library: stand-in): $tmp/openssl" \
	"independent: FAIL: .github/openssl.sh pin printed no <version>-<sha256>: 4.1.1"

exit $failed
