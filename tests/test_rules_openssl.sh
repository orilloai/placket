#!/bin/sh
# AGENTS.md and CONTRIBUTING.md name the OpenSSL make ci checks the vectors with as the release
# .github/openssl.sh pins, and name no OpenSSL release by number: GitHub runs the check with the pin
# alone, and a bump of the pin then needs no edit of a rules file.
set -u

root=$(cd "$(dirname "$0")/.." && pwd)
cd "$root" || exit 1
failed=0

fail() {
	echo "FAIL $1"
	shift
	for l; do printf '%s\n' "$l" | sed 's/^/    | /'; done
	failed=1
}
ok() { echo "ok   $1"; }

for f in AGENTS.md CONTRIBUTING.md; do
	named=$(grep -onE 'OpenSSL [0-9]+(\.[0-9]+)*' "$f")
	if [ -z "$named" ] && grep -qF 'the OpenSSL release `.github/openssl.sh` pins (`vectors/README.md`' "$f"; then
		ok "$f names the OpenSSL release .github/openssl.sh pins, and no release by number"
	else
		fail "$f does not name the OpenSSL release .github/openssl.sh pins alone" "${named:-names no pinned release}"
	fi
done

exit $failed
