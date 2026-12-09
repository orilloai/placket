#!/bin/sh
# The OpenSSL that make ci checks the vectors' ML-DSA-87 signatures with (tests/test_independent.sh),
# in loom.yml's ci job and release.yml's release job. Ubuntu's own is 3.0, which cannot verify
# ML-DSA-87, so both jobs build this one and run make ci with PLACKET_OPENSSL naming it and
# PLACKET_INDEPENDENT_ML_DSA=required. It sits with the workflows, which are the maintainer's, and
# has no test in tests/: every run of the ci job builds or checks with it.
#
# The version and the SHA-256 of its release tarball are pinned here, and only here: both jobs read
# them from this file. Nothing fetches the newest release at build time. A bump is a reviewed change
# to these two lines, the checksum taken from openssl-library.org/source/ and the tarball's PGP
# signature checked against the OpenSSL signing key that page names.
#
#   sh .github/openssl.sh pin              prints <version>-<sha256>, for the cache key
#   sh .github/openssl.sh build <prefix>   downloads the release tarball, refuses it unless its
#                                          SHA-256 is the pinned one, builds it, and installs it
#                                          under <prefix>, an absolute path: <prefix>/bin/openssl
#   sh .github/openssl.sh check <prefix>   fails unless <prefix>/bin/openssl is the pinned version
#                                          and lists ML-DSA-87; build runs it, and loom.yml runs
#                                          it on a build restored from the cache
set -eu

version=4.1.1
sha256=cb6a1080edd2f71fd0cf785d57df479fe67998aa166151f407cb50e50db8fc62

die() {
	echo "openssl.sh: $*" >&2
	exit 1
}

# check <prefix>: the build says it is the pinned release and lists ML-DSA-87, or it is refused.
check() {
	[ -x "$1/bin/openssl" ] || die "no openssl at $1/bin/openssl"
	built=$("$1/bin/openssl" version) || die "$1/bin/openssl does not run"
	case $built in
	"OpenSSL $version "*) ;;
	*) die "$1/bin/openssl says it is $built, not OpenSSL $version" ;;
	esac
	algorithms=$("$1/bin/openssl" list -signature-algorithms) || die "$1/bin/openssl cannot list its signature algorithms"
	case $algorithms in
	*ML-DSA-87*) ;;
	*) die "$1/bin/openssl, OpenSSL $version, does not list ML-DSA-87" ;;
	esac
	echo "$built: $1/bin/openssl"
}

case ${1:-} in
pin)
	[ $# -eq 1 ] || die "usage: openssl.sh pin"
	echo "$version-$sha256"
	;;
build)
	[ $# -eq 2 ] || die "usage: openssl.sh build <prefix>"
	prefix=$2
	case $prefix in
	/*) ;;
	*) die "the prefix must be an absolute path: $prefix" ;;
	esac
	work=$(mktemp -d)
	trap 'rm -rf "$work"' EXIT
	tarball=$work/openssl-$version.tar.gz
	curl -fsSL --proto '=https' --tlsv1.2 --retry 3 -o "$tarball" \
		"https://github.com/openssl/openssl/releases/download/openssl-$version/openssl-$version.tar.gz"
	got=$(sha256sum "$tarball" | cut -d ' ' -f 1)
	[ "$got" = "$sha256" ] || die "openssl-$version.tar.gz has SHA-256 $got, not the pinned $sha256"
	tar -xzf "$tarball" -C "$work"
	# Static, so the binary needs no library path; no tests or docs, which make ci does not run.
	(
		cd "$work/openssl-$version"
		./Configure --prefix="$prefix" --openssldir="$prefix/ssl" --libdir=lib \
			no-shared no-tests no-docs >/dev/null
		make -j"$(nproc)" >/dev/null
		make install_sw >/dev/null
	)
	check "$prefix"
	;;
check)
	[ $# -eq 2 ] || die "usage: openssl.sh check <prefix>"
	check "$2"
	;;
*)
	die "usage: openssl.sh pin | openssl.sh build <prefix> | openssl.sh check <prefix>"
	;;
esac
