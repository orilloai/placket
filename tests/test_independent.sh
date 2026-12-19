#!/bin/sh
# The independent check of the vectors (vectors-independent): with openssl and shell tools alone,
# and no placket code, re-compute every hash and signature the vectors carry that a correct
# implementation must produce, Ed25519 and ML-DSA-87 both, and check each against the vector.
#
# - Typed hashes (canonical-3): canonical vectors' hashes, Accord ids, card hashes, the policy each
#   binding of an accepted set names, message hashes in envelopes and receipts, and receipt ids.
# - Seals (setup-contract-12): every opening an accepted found vector or a view vector gives, its
#   salt and then its declaration's canonical bytes, against its actor's seal entry.
# - View hashes (setup-contract-14): every view a view vector expects, against its expected typed
#   hash, its Accord and its viewer's opening salt; every acceptance of a found vector whose
#   member has a view vector of the same Accord, against that view's hash; and every view a conform
#   vector gives, against its viewer's acceptance, which must name it unless the vector expects
#   acceptance-view.
# - Salted digests (crossing-3): every accepted give's part and every delivery, against its receipt;
#   and every accepted or changed answer of a resolve step, its salt and its text, against its
#   resolution receipt and, for a change, its release.
# - Actors' signatures (signing-2): sign vectors, re-signed with the signer's seed; valid
#   verify-signature vectors; every opened declaration, every binding and every acceptance of an
#   accepted set, the acceptance's Accord its set's; every accepted
#   give's envelope; every answer call of a resolve step and of a conform vector that conforms.
# - Deciders (receipt-11): every receipt an answer step writes names the typed hash of its call,
#   and an accept's or a change's call names its receipt's digest.
# - Close receipts (close-2): every close a scenario writes or a verify vector holds before its
#   failing index names its Accord as its subject and pins each chain at the re-computed id of its
#   last receipt; its unfetched entries name re-computed ids.
# - Receipts' signatures (section 8, row 3): every receipt a scenario writes, delivers, or expects of a
#   give, resolve, tick or close step or of a fetch after a close, a resolve step's release and a give's
#   or an advise step's judgment receipts included; every receipt of a conform vector, its delivery's
#   included; and every receipt a verify or reconcile vector expects to pass that row, holds after the
#   receipt it expects to fail, or a party kept, whatever the reconciliation is expected to find: both
#   its signatures (signing-5), the Ed25519 one by the key record's actor and the ML-DSA-87 one, as pure
#   ML-DSA-87 under the context placket/0.2, by the key record's ML-DSA-87 key, its keyid that key's
#   re-computed key id. Every receipt a scenario or a conform vector holds, the value of each member
#   named receipt, receiptHex or receiptText but inside a delivered part's data, must have been read
#   so, byte for byte, or the check fails. A verify or reconcile vector holds its receipts only in its
#   list and in what a party kept, and each is read there: before the failing one, as above; the
#   failing one, as its code says below; after it, as above, but for a receipt notjson names. A receipt
#   expected to fail signature whose form is sound, so that only its signed bytes or its signers can be
#   wrong, must have at least one of its two signatures refused by openssl.
# - Key records (signing-5): the mediator's key record of every set of a found or view vector, accepted
#   or refused, but one founding refuses for its record, and of every scenario, conform vector, and
#   verify or reconcile vector that does not expect reference: both its signatures, over its signing
#   bytes under the key record's type URI. A scenario's mediator's ML-DSA-87 seed, in mlDsaKeys, makes
#   the record's ML-DSA-87 key. A verify vector that expects reference, or a found vector that expects
#   mediator-keys, with a record sound in form must have one of its record's signatures refused by
#   openssl, or its actor's key be one signing-1 refuses by its bytes: a point of small order or one not
#   canonically encoded; a found vector's record may instead name another actor than its set's mediator,
#   both its signatures verifying. Every receipt under a record a verify vector refuses is read under
#   the keys the record names or, for a key of the record that does not read, the key of that scheme
#   of the mediator of the Accord the receipt names, from that Accord's accepted found vector, whose
#   key record verified (underrefused).
# - Refusals derived from the vector (section 8): a receipt a verify vector expects to fail
#   not-canonical has its bytes or its payload's shown not canonical from the bytes alone; one that
#   expects version, its statement in canonical bytes and of another version of placket's; one that
#   expects mediator, both its signatures verifying and its statement naming another mediator.
# - Positive controls: a vector that names one defect has no broken signature beside it.
#   Each signature of a refused receipt or key record that is of its length, and that the vector does
#   not name as refused, verifies, whatever keyid it names and in whichever spelling of base64 basenc
#   reads, but in the receipt bothrefused names, refused for its signed bytes, whose ML-DSA-87
#   signature openssl must refuse too. A receipt that is JSON, refused for its bytes, its version, its
#   payload type, its form, a row left to the runner or its key record, must have one signature of
#   each scheme verify, so that two of one scheme never stand for both; but a 0.1 receipt refused for
#   its version, which holds its one Ed25519 signature, and a receipt whose form leaves a scheme without
#   a signature, named by hand (formonly). A receipt refused for its payload type verifies over the
#   payload type it was signed under, its own or the receipt payload type.
#   A receipt whose Ed25519 signature openssl refuses must hold its ML-DSA-87 entry in its form and,
#   with OpenSSL 3.5, verifying. A second defect of form beside one is not looked for. A
#   verify-signature vector refused for the case of its reference or its sig verifies in lowercase. A
#   key record refused for its key alone has its ML-DSA-87 signature and every receipt under it
#   verifying. An ML-DSA-87 signature refused for how it was made verifies when
#   made so (mlcontrol): with no context, under 0.1's, over the payload alone, as HashML-DSA-87 with
#   SHA-512, with one bit of its c-tilde flipped back, or with its hint's unused bytes set to 0.
# - The hostile set (conformance-vectors-12): each vector vectors/hostile.txt names is counted once
#   above, refused by openssl, by signing-1, for its form or by a refusal derived from it; the check
#   prints how many of each.
#   Every other refusal rests on the text's hand derivation, and is not counted.
#
# The ML-DSA-87 half needs an OpenSSL that verifies ML-DSA-87, 3.5 or later. PLACKET_OPENSSL names
# the openssl to run, and is openssl on PATH when unset. With an older one the check says so, names
# the ML-DSA-87 half not checked, and checks the Ed25519 half alone: a receipt expected to fail
# signature whose Ed25519 half openssl accepts must then be one this check names by hand as refused
# for its ML-DSA-87 half alone, and no ML-DSA-87 control runs. PLACKET_INDEPENDENT_ML_DSA=required
# makes an older one a failure (vectors/README.md).
#
# A preimage the vector holds as hex is used as it is. One it does not is rebuilt with jq, and then
# proved canonical before it is hashed or verified: printable ASCII with no backslash, so that no
# string needs an escape and names sort the same by byte and by UTF-16 code unit; no token but the
# three literals and plain integers in the safe range; jq's sorted, compact output. A preimage that
# cannot be proved so fails the check; nothing is skipped silently. It prints the openssl version and
# path, first, and a count per group. When that openssl, or the library it loads, is not the release
# .github/openssl.sh pins, it says so next, before any failure, and again after whatever stops it
# failed. It fails when .github/openssl.sh prints no <version>-<sha256>, when the tool is not
# OpenSSL 3.0 or later, when any group of the vectors' README has a count of 0, or when one item
# fails. The tools it needs are named in vectors/README.md.
set -u

root=$(cd "$(dirname "$0")/.." && pwd)
V=$root/vectors
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' INT TERM
failed=0
: >"$tmp/counts"
: >"$tmp/prevs"
: >"$tmp/pendings"
: >"$tmp/hostile"

say() { echo "independent: $*"; }
# die <message>: the check stops, failed. With an openssl other than the pinned one, it says so
# again after the message, where a reader of the failure looks.
die() {
	say "$*"
	[ -z "${unpinned:-}" ] || say "$unpinned"
	exit 1
}
bad() { say "FAIL: $*"; failed=1; }
counted() { echo "$1" >>"$tmp/counts"; }
# hostile <vector> <how>: a vector refused, and how this check found it so, for the hostile set's count.
hostile() { echo "$1 $2" >>"$tmp/hostile"; }

ossl=$(command -v "${PLACKET_OPENSSL:-openssl}") || die "${PLACKET_OPENSSL:-openssl}: not found; this check needs openssl (vectors/README.md)"
# openssl, wherever it is called below, is the one PLACKET_OPENSSL names, by its path.
openssl() { "$ossl" "$@"; }
version=$(openssl version 2>/dev/null)
say "$version: $ossl"
# GitHub runs this check with the OpenSSL .github/openssl.sh pins. Another one is allowed, but said
# so here, before any failure, the other tools' included, and again by die: a failure may then come
# from that OpenSSL or the platform rather than the vectors, and the pinned one tells the two apart
# (vectors/README.md). openssl version prints the release of the binary, and in its Library field
# that of the library it loads when the two differ: both must be the pin.
pin=$(sh "$root/.github/openssl.sh" pin 2>/dev/null) || pin=
pinned=${pin%-*}
pinsum=${pin##*-}
case "$pinned" in
"" | *[!0-9.]* | .* | *. | *..*) pinsum= ;;
esac
case "$pinsum" in
*[!0-9a-f]*) pinsum= ;;
esac
[ "$pinned-$pinsum" = "$pin" ] && [ ${#pinsum} -eq 64 ] || die "FAIL: .github/openssl.sh pin printed no <version>-<sha256>: $pin"
unpinned="this openssl, or the library it loads, is not OpenSSL $pinned, the release GitHub runs this check with (.github/openssl.sh). A failure may come from this openssl or this platform rather than the vectors: run the check again with the pinned release (vectors/README.md)"
case "$version" in
"OpenSSL $pinned "*)
	case "$version" in
	*"(Library: "*)
		case "${version#*"(Library: "}" in
		"OpenSSL $pinned "*) unpinned= ;;
		esac
		;;
	*) unpinned= ;;
	esac
	;;
esac
[ -z "$unpinned" ] || say "$unpinned"
case "$version" in
OpenSSL\ [3-9].* | OpenSSL\ [1-9][0-9].*) ;;
*) die "openssl is not OpenSSL 3.0 or later: $version" ;;
esac
for tool in jq basenc od base64 cmp sed grep awk tr wc cut; do
	command -v "$tool" >/dev/null 2>&1 || die "$tool: not found; this check needs it (vectors/README.md)"
done
# ml is yes when this openssl verifies ML-DSA-87.
algorithms=$(openssl list -signature-algorithms 2>/dev/null)
case "$algorithms" in
*ML-DSA-87*) ml=yes ;;
*)
	ml=no
	[ "${PLACKET_INDEPENDENT_ML_DSA:-}" = required ] && die "FAIL: $version does not verify ML-DSA-87, and PLACKET_INDEPENDENT_ML_DSA=required: name OpenSSL 3.5 or later in PLACKET_OPENSSL (vectors/README.md)"
	say "ML-DSA-87: not checked: $version does not verify ML-DSA-87; name OpenSSL 3.5 or later in PLACKET_OPENSSL to check it (vectors/README.md)"
	;;
esac

ext=https://placket.tech/crossing/0.2
intoto=application/vnd.in-toto+json
tdecl=https://placket.tech/declaration/0.2
tbind=https://placket.tech/binding/0.2
tenv=https://placket.tech/envelope/0.2
tanswer=https://placket.tech/answer/0.2
tclose=https://placket.tech/close/0.2
tacc=https://placket.tech/acceptance/0.2
tkeys=https://placket.tech/keys/0.2
mlcontext=placket/0.2

# json <file>: jq's reading of the bytes, failing where jq fails and for bytes that hold a NUL byte,
# which JSON never holds. jq 1.7.1 and 1.8.1 as released stop reading at one and take what came
# before it, or nothing, for the whole input, where Ubuntu's jq refuses the byte: such bytes are
# refused here, before any jq reads them.
json() { LC_ALL=C tr -d '\000' <"$1" | cmp -s - "$1" && jq . "$1"; }
hex2bin() { tr -d '\n' | tr 'abcdef' 'ABCDEF' | basenc --base16 -d; }
bin2hex() { od -An -v -tx1 | tr -d ' \n'; }
sha() { openssl dgst -sha256 -binary "$1" | bin2hex; }

# pub <reference>: the path of the key's public key in PEM, or failure for a malformed reference.
pub() {
	_h=${1#ed25519:}
	case "$_h" in *[!0-9a-f]* | "") return 1 ;; esac
	[ ${#_h} -eq 64 ] || return 1
	_p=$tmp/pub-$_h.pem
	if [ ! -f "$_p" ]; then
		printf '302a300506032b6570032100%s' "$_h" | hex2bin >"$_p.der"
		openssl pkey -pubin -inform DER -in "$_p.der" -out "$_p" 2>/dev/null || return 1
	fi
	echo "$_p"
}

# priv <seed>: the path of the key whose seed is given, in PEM.
priv() {
	_k=$tmp/priv-$1.pem
	if [ ! -f "$_k" ]; then
		printf '302e020100300506032b657004220420%s' "$1" | hex2bin >"$_k.der"
		openssl pkey -inform DER -in "$_k.der" -out "$_k" 2>/dev/null || return 1
	fi
	echo "$_k"
}

# refof <seed>: the actor reference of a seed, derived by openssl.
refof() {
	_k=$(priv "$1") || return 1
	echo "ed25519:$(openssl pkey -in "$_k" -pubout -outform DER | tail -c 32 | bin2hex)"
}

# everify <message file> <signature file> <reference>: openssl verifies the signature.
everify() {
	_p=$(pub "$3") || return 1
	openssl pkeyutl -verify -pubin -inkey "$_p" -rawin -in "$1" -sigfile "$2" >/dev/null 2>&1
}

# The canonical encodings of the eight points of small order, from RFC 8032's curve: the identity, the
# point of order 2, the two of order 4 and the four of order 8 (signing-1).
smallorder="0100000000000000000000000000000000000000000000000000000000000000 ecffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f"
smallorder="$smallorder 0000000000000000000000000000000000000000000000000000000000000000 0000000000000000000000000000000000000000000000000000000000000080"
smallorder="$smallorder 26e8958fc2b227b045c3f489f2ef98f0d5dfac05d3c63339b13802886d53fc05 26e8958fc2b227b045c3f489f2ef98f0d5dfac05d3c63339b13802886d53fc85"
smallorder="$smallorder c7176a703d4dd84fba3c0b760d10670f2a2053fa2c39ccc64ec7fd7792ac037a c7176a703d4dd84fba3c0b760d10670f2a2053fa2c39ccc64ec7fd7792ac03fa"

# refusedkey <reference>: the reference's key is one signing-1 refuses by its 32 bytes alone: a point
# of small order; x = 0, which holds only for y = 1 and y = p - 1, with its sign bit set; or y, its
# low 255 bits read little-endian, at or above p = 2^255 - 19, which holds only when its first byte is
# ed or above, its last is 7f or ff, and the thirty between are ff.
refusedkey() {
	_h=${1#ed25519:}
	case " $smallorder " in *" $_h "*) return 0 ;; esac
	case "$_h" in
	0100000000000000000000000000000000000000000000000000000000000080 | ecffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff) return 0 ;;
	esac
	case "$_h" in
	e[d-f]ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f | e[d-f]ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff) return 0 ;;
	f[0-9a-f]ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f | f[0-9a-f]ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff) return 0 ;;
	esac
	return 1
}

# mlpub <hex>: the path of the ML-DSA-87 public key whose 2,592 bytes the hex holds, in PEM, read by
# openssl from its SubjectPublicKeyInfo (RFC 9881), or failure for hex of another length or a key
# openssl refuses.
mlpub() {
	case "$1" in *[!0-9a-f]* | "") return 1 ;; esac
	[ ${#1} -eq 5184 ] || return 1
	printf '%s' "$1" >"$tmp/mlpub-hex"
	_p=$tmp/mlpub-$(sha "$tmp/mlpub-hex").pem
	if [ ! -f "$_p" ]; then
		{ printf '30820a32300b060960864801650304031303820a2100' | hex2bin; printf '%s' "$1" | hex2bin; } >"$_p.der"
		openssl pkey -pubin -inform DER -in "$_p.der" -out "$_p" 2>/dev/null || return 1
	fi
	echo "$_p"
}

# mlseed <seed hex>: the hex of the ML-DSA-87 public key of the 32-byte seed, FIPS 204's xi, made by
# openssl from its seed-only private key form (RFC 9881).
mlseed() {
	{ printf '3034020100300b06096086480165030403130422 8020' | tr -d ' ' | hex2bin; printf '%s' "$1" | hex2bin; } >"$tmp/mlseed.der"
	openssl pkey -inform DER -in "$tmp/mlseed.der" -pubout -outform DER 2>/dev/null | tail -c 2592 | bin2hex
}

# mlverify <message file> <signature file> <PEM> [<context>]: openssl verifies the signature as pure
# ML-DSA-87 under the context string given, placket's when none is, and under none when it is empty.
mlverify() {
	if [ $# -ge 4 ] && [ -z "$4" ]; then
		openssl pkeyutl -verify -pubin -inkey "$3" -rawin -in "$1" -sigfile "$2" >/dev/null 2>&1
	else
		openssl pkeyutl -verify -pubin -inkey "$3" -rawin -in "$1" -sigfile "$2" -pkeyopt "context-string:${4:-$mlcontext}" >/dev/null 2>&1
	fi
}

# mlprehash <message file> <signature file> <PEM> <public key hex>: openssl verifies the signature as
# HashML-DSA-87 with SHA-512 under placket's context (FIPS 204, algorithm 5), through its mu: the
# SHAKE256, of 64 bytes, of tr, the SHAKE256 of 64 bytes of the public key, and M', the byte 1, the
# context's length and the context, SHA-512's DER object identifier and the message's SHA-512.
mlprehash() {
	printf '%s' "$4" | hex2bin | openssl dgst -shake256 -xoflen 64 -binary >"$tmp/mu-tr" 2>/dev/null || return 1
	{
		cat "$tmp/mu-tr"
		printf '01%02x' "${#mlcontext}" | hex2bin
		printf '%s' "$mlcontext"
		printf '0609608648016503040203' | hex2bin
		openssl dgst -sha512 -binary "$1"
	} | openssl dgst -shake256 -xoflen 64 -binary >"$tmp/mu" 2>/dev/null || return 1
	openssl pkeyutl -verify -pubin -inkey "$3" -in "$tmp/mu" -sigfile "$2" -pkeyopt mu:1 >/dev/null 2>&1
}

# flipbit <in> <out> <byte> <bit>: write to out the bytes of in with the bit given of the byte given,
# counted from 0, flipped.
flipbit() {
	_x=$(bin2hex <"$1")
	_b=$(printf '%s' "$_x" | cut -c$((2 * $3 + 1))-$((2 * $3 + 2)))
	{
		[ "$3" -eq 0 ] || printf '%s' "$_x" | cut -c1-$((2 * $3))
		printf '%02x' $((0x$_b ^ (1 << $4)))
		printf '%s' "$_x" | cut -c$((2 * $3 + 3))-
	} | tr -d '\n' | hex2bin >"$2"
}

# mlcontrol <vector> <PAE file> <statement file> <signature file> <PEM> <public key hex>: the positive
# control of an ML-DSA-87 signature a vector refuses for that signature alone: the signature verifies
# when made as the vector's name says it was. 0 when it does, 1 when it does not, and 2 for a vector
# whose name gives no way to make it so (one by another key, whose key the vector does not hold); 3
# for any other name, which fails the check.
# - with no context: verifies under none; under the context of 0.1: under placket/0.1;
# - of the payload alone: over the statement's bytes, not their pre-authentication encoding;
# - by the pre-hash variant: as HashML-DSA-87 with SHA-512 (mlprehash);
# - with one bit flipped: verifies with one bit of its c-tilde, its first 64 bytes, flipped back;
# - with a hint not in its one encoding: holds a nonzero hint index byte past the last row's count,
#   and verifies with each of those bytes set to 0 (FIPS 204, algorithm 21).
mlcontrol() {
	case "$1" in
	*-with-no-context.json) mlverify "$2" "$4" "$5" "" ;;
	*-under-the-context-of-0-1.json) mlverify "$2" "$4" "$5" placket/0.1 ;;
	*-of-the-payload-alone.json) mlverify "$3" "$4" "$5" ;;
	*-by-the-pre-hash-variant.json) mlprehash "$2" "$4" "$5" "$6" ;;
	*-one-bit-flipped.json)
		_i=0
		while [ "$_i" -lt 512 ]; do
			flipbit "$4" "$tmp/mlflip" $((_i / 8)) $((_i % 8))
			mlverify "$2" "$tmp/mlflip" "$5" && return 0
			_i=$((_i + 1))
		done
		return 1
		;;
	*-hint-not-in-its-one-encoding.json)
		_x=$(bin2hex <"$4")
		[ ${#_x} -eq 9254 ] || return 1
		_c=$((0x$(printf '%s' "$_x" | cut -c9253-9254)))
		[ "$_c" -lt 75 ] || return 1
		_from=$((2 * (4544 + _c)))
		_tail=$(printf '%s' "$_x" | cut -c$((_from + 1))-9238)
		case "$_tail" in *[!0]*) ;; *) return 1 ;; esac
		{
			printf '%s' "$_x" | cut -c1-$_from
			printf '%s' "$_tail" | tr 0-9a-f 0
			printf '%s' "$_x" | cut -c9239-
		} | tr -d '\n' | hex2bin >"$tmp/mlzero"
		mlverify "$2" "$tmp/mlzero" "$5"
		;;
	*-by-another-key.json) return 2 ;;
	*) return 3 ;;
	esac
}

# mlkeys <hex>: make the ML-DSA-87 key the hex holds the one receiptcheck verifies with: mlkey its PEM
# and mlid its key id, ml-dsa-87: and the SHA-256 of its bytes, re-computed. Fails, leaving both
# empty, for a key mlpub refuses, and does nothing when ml is not yes.
mlkey=
mlid=
mlkeys() {
	mlkey=
	mlid=
	[ "$ml" = yes ] || return 0
	mlkey=$(mlpub "$1") || { mlkey=; return 1; }
	printf '%s' "$1" | hex2bin >"$tmp/mlbytes"
	mlid=ml-dsa-87:$(sha "$tmp/mlbytes")
}

# recordcheck <what> <group> <record JSON file>: the key record's two signatures, each over its
# signing bytes under the key record's type URI: the Ed25519 one by its actor and, when ml is yes,
# the ML-DSA-87 one by its ML-DSA-87 key (signing-5). Each that verifies is counted; one that does
# not fails the check. Sets recordok to yes for a record whose signatures all verify, both of them or,
# when ml is not yes, its Ed25519 one, and to no for any other; and, for one that verifies, recordml to
# its ML-DSA-87 key's re-computed key id and recordpem to that key's PEM, or each to - when ml is not
# yes.
recordok=no
recordml=-
recordpem=-
recordcheck() {
	recordok=no
	recordml=-
	recordpem=-
	rebuilt "$1: the key record" 'del(.sig)' "$3" "$tmp/kr" || return 0
	pae "$tkeys" "$tmp/kr" "$tmp/krb"
	jq -r '.sig.ed25519 // ""' "$3" | hex2bin >"$tmp/krsig" 2>/dev/null
	_a=$(jq -r .actor "$3")
	_ed=no
	if everify "$tmp/krb" "$tmp/krsig" "$_a"; then counted "$2"; _ed=yes; else bad "$1: the key record's Ed25519 signature does not verify under openssl"; fi
	if [ "$ml" != yes ]; then
		recordok=$_ed
		return 0
	fi
	jq -r '.sig["ml-dsa-87"] // ""' "$3" | hex2bin >"$tmp/krsig" 2>/dev/null
	if _k=$(mlpub "$(jq -r '.["ml-dsa-87"] // ""' "$3")") && mlverify "$tmp/krb" "$tmp/krsig" "$_k"; then
		counted "$2"
		counted ml-dsa-87
		if [ "$_ed" = yes ]; then
			recordok=yes
			jq -r '.["ml-dsa-87"]' "$3" | hex2bin >"$tmp/krml"
			recordml=ml-dsa-87:$(sha "$tmp/krml")
			recordpem=$_k
		fi
	else bad "$1: the key record's ML-DSA-87 signature does not verify under openssl"; fi
}

# recordhalf <what> <group> <record JSON file> <ed25519 | ml-dsa-87>: the positive control of a key
# record a vector refuses for something else: the record's signature of the scheme given verifies,
# when it and its key are of their form, over the record's signing bytes. 0 when it verifies, and
# counted; 2 when it or its key is not of its form, or ml is not yes for an ML-DSA-87 one; 1 when it
# does not verify, which fails the check.
recordhalf() {
	canon 'del(.sig)' "$3" "$tmp/krh" || return 2
	pae "$tkeys" "$tmp/krh" "$tmp/krhb"
	if [ "$4" = ed25519 ]; then
		jq -e '.sig.ed25519 | type == "string" and test("^[0-9a-f]{128}$")' "$3" >/dev/null 2>&1 || return 2
		_a=$(jq -r '.actor | strings' "$3")
		pub "$_a" >/dev/null || return 2
		jq -r .sig.ed25519 "$3" | hex2bin >"$tmp/krhsig"
		everify "$tmp/krhb" "$tmp/krhsig" "$_a" || { bad "$1: the key record's Ed25519 signature, of its form, does not verify under openssl: the record is refused for more than the vector names"; return 1; }
		counted "$2"
		return 0
	fi
	[ "$ml" = yes ] || return 2
	jq -e '.sig["ml-dsa-87"] | type == "string" and length == 9254 and test("^[0-9a-f]*$")' "$3" >/dev/null 2>&1 || return 2
	_k=$(mlpub "$(jq -r '.["ml-dsa-87"] | strings' "$3")") || return 2
	jq -r '.sig["ml-dsa-87"]' "$3" | hex2bin >"$tmp/krhsig"
	mlverify "$tmp/krhb" "$tmp/krhsig" "$_k" || { bad "$1: the key record's ML-DSA-87 signature, of its form, does not verify under openssl: the record is refused for more than the vector names"; return 1; }
	counted "$2"
	counted ml-dsa-87
}

# refusedrecord <what> <group> <record JSON file>: a key record the vector expects not to read, at
# section 8's row 0 or founding's row 2a. One not of the key record's form is the text's, and each of
# its signatures that is of its form must verify (recordhalf), and one must be. Otherwise openssl
# reads its Ed25519 signature first: one it refuses is openssl's, its ML-DSA-87 signature verifying;
# one it accepts under a key signing-1 refuses by its bytes is the text's, signing-1's, its ML-DSA-87
# signature verifying; any other must have its ML-DSA-87 signature refused by openssl, or, when ml is
# not yes, be a vector mlonly names, not checked. Sets refusedhow to how it was refused.
refusedhow=
refusedrecord() {
	refusedhow=
	if ! jq -e '(keys == ["actor","ml-dsa-87","sig"]) and (.actor | type == "string")
		and (.["ml-dsa-87"] | type == "string" and length == 5184 and test("^[0-9a-f]*$"))
		and (.sig | type == "object" and keys == ["ed25519","ml-dsa-87"])
		and (.sig.ed25519 | type == "string" and test("^[0-9a-f]{128}$"))
		and (.sig["ml-dsa-87"] | type == "string" and length == 9254 and test("^[0-9a-f]*$"))
		and (.actor | test("^ed25519:[0-9a-f]{64}$"))' "$3" >/dev/null 2>&1; then
		recordhalf "$1" "$2" "$3" ed25519
		_e=$?
		recordhalf "$1" "$2" "$3" ml-dsa-87
		_m=$?
		[ "$_e" -eq 1 ] || [ "$_m" -eq 1 ] && return 0
		if [ "$_e" -eq 2 ] && [ "$_m" -eq 2 ] && [ "$ml" = yes ]; then
			bad "$1: a key record not of its form with no signature of its form that verifies"
			return 0
		fi
		refusedhow=form
		hostile "$1" form
		return 0
	fi
	_a=$(jq -r .actor "$3")
	if ! pub "$_a" >/dev/null; then
		recordhalf "$1" "$2" "$3" ml-dsa-87
		[ $? -eq 1 ] && return 0
		counted "$2"
		refusedhow=openssl
		hostile "$1" openssl
		return 0
	fi
	rebuilt "$1: the key record" 'del(.sig)' "$3" "$tmp/kr" || return 0
	pae "$tkeys" "$tmp/kr" "$tmp/krb"
	jq -r .sig.ed25519 "$3" | hex2bin >"$tmp/krsig"
	if ! everify "$tmp/krb" "$tmp/krsig" "$_a"; then
		recordhalf "$1" "$2" "$3" ml-dsa-87
		[ $? -eq 1 ] && return 0
		counted "$2"
		refusedhow=openssl
		hostile "$1" openssl
		return 0
	fi
	if refusedkey "$_a"; then
		recordhalf "$1" "$2" "$3" ml-dsa-87
		[ $? -eq 1 ] && return 0
		counted "$2"
		refusedhow=signing-1
		hostile "$1" signing-1
		return 0
	fi
	if [ "$ml" = no ]; then
		case " $mlonly " in
		*" $1 "*)
			echo "$1" >>"$tmp/mlonly-seen"
			refusedhow=not-checked
			hostile "$1" not-checked
			;;
		*) bad "$1: openssl verifies the Ed25519 signature of a key record the vector refuses" ;;
		esac
		return 0
	fi
	jq -r '.sig["ml-dsa-87"]' "$3" | hex2bin >"$tmp/krsig"
	if ! _k=$(mlpub "$(jq -r '.["ml-dsa-87"]' "$3")"); then
		counted "$2"
		refusedhow=openssl
		hostile "$1" openssl
	elif mlverify "$tmp/krb" "$tmp/krsig" "$_k"; then
		bad "$1: openssl verifies both signatures of a key record the vector refuses"
	else
		counted "$2"
		counted ml-dsa-87
		refusedhow=openssl
		hostile "$1" openssl
	fi
}

# pae <type> <payload file> <out>: DSSE 1.0's pre-authentication encoding.
pae() {
	_len=$(wc -c <"$2" | tr -d ' ')
	{ printf 'DSSEv1 %s %s %s ' "${#1}" "$1" "$_len"; cat "$2"; } >"$3"
}

# canon <jq filter> <JSON file> <out>: rebuild the canonical bytes of the value the filter selects
# and prove them canonical. Fails when jq cannot, or when the bytes cannot be proved canonical.
canon() {
	jq -jcS "$1" "$2" >"$3" 2>/dev/null || return 1
	if LC_ALL=C grep -q '[^ -~]' "$3" || grep -q '\\' "$3"; then return 2; fi
	_odd=$(sed 's/"[^"]*"//g' "$3" | tr '{}[]:,' '\n\n\n\n\n\n' | grep -v '^$' | grep -Ev '^(true|false|null|0|-?[1-9][0-9]{0,15})$')
	[ -z "$_odd" ] || return 2
	jq -e '[.. | numbers | select(. > 9007199254740991 or . < -9007199254740991)] | length == 0' "$3" >/dev/null 2>&1 || return 2
}

# rebuilt <what> <jq filter> <JSON file> <out>: canon, failing the check with a reason.
rebuilt() {
	canon "$2" "$3" "$4"
	_rc=$?
	case $_rc in
	0) return 0 ;;
	2) bad "$1: the rebuilt bytes cannot be proved canonical" ;;
	*) bad "$1: jq cannot read the value" ;;
	esac
	return 1
}

# sigcheck <what> <group> <object file> <type URI> <reference>: an actor's signature over the
# object's signing bytes verifies under openssl.
sigcheck() {
	rebuilt "$1" 'del(.sig)' "$3" "$tmp/u" || return 0
	pae "$4" "$tmp/u" "$tmp/sb"
	jq -r '.sig' "$3" | hex2bin >"$tmp/sig" 2>/dev/null
	if everify "$tmp/sb" "$tmp/sig" "$5"; then counted "$2"; else bad "$1: the signature does not verify under openssl"; fi
}

# receiptcheck <what> <group> <receipt JSON file> <mediator reference> [<expected id>]: the receipt's
# id is the SHA-256 of its payload's bytes, and its signatures verify over the pre-authentication
# encoding of its payload type and payload, both in base64 as b64 reads it: the Ed25519 one by the
# reference and, when ml is yes, the ML-DSA-87 one by mlkey, under the key id mlid (mlkeys). Leaves
# the statement in $tmp/statement.
receiptcheck() {
	jq -cS . "$3" >>"$tmp/read" 2>/dev/null
	b64 "$3" .payload "$tmp/statement" || { bad "$1: the payload is not in base64 as b64 reads it"; return 1; }
	if [ -n "${5:-}" ]; then
		if [ "sha256:$(sha "$tmp/statement")" = "$5" ]; then counted "$2"; else bad "$1: the receipt id is not the SHA-256 of the statement"; fi
	fi
	[ "$(jq -r '.signatures[0].keyid' "$3")" = "$4" ] || { bad "$1: the keyid is not the mediator's"; return 1; }
	b64 "$3" '.signatures[0].sig' "$tmp/rsig" || { bad "$1: the Ed25519 signature is not in base64 as b64 reads it"; return 1; }
	pae "$(jq -r '.payloadType' "$3")" "$tmp/statement" "$tmp/rpae"
	if everify "$tmp/rpae" "$tmp/rsig" "$4"; then counted "$2"; else bad "$1: the receipt's signature does not verify under openssl"; return 1; fi
	[ "$ml" = yes ] || return 0
	[ -n "$mlkey" ] || { bad "$1: no ML-DSA-87 key of the mediator's to verify with"; return 1; }
	[ "$(jq -r '.signatures[1].keyid' "$3")" = "$mlid" ] || { bad "$1: the second keyid is not the mediator's ML-DSA-87 key id"; return 1; }
	b64 "$3" '.signatures[1].sig' "$tmp/rmlsig" || { bad "$1: the ML-DSA-87 signature is not in base64 as b64 reads it"; return 1; }
	if mlverify "$tmp/rpae" "$tmp/rmlsig" "$mlkey"; then
		counted "$2"
		counted ml-dsa-87
	else
		bad "$1: the receipt's ML-DSA-87 signature does not verify under openssl"
		return 1
	fi
}

# heldreceipts: jq's definition of the receipts a vector holds, as the conformance runner finds them:
# the value of each member named receipt, receiptHex or receiptText, at any depth, but none inside a
# member named data, a delivered part's body, which is application data whatever members it has.
heldreceipts='def held: if type == "object" then to_entries[] | select(.key != "data")
	| if .key == "receipt" or .key == "receiptHex" or .key == "receiptText" then {(.key): .value} else .value | held end
	elif type == "array" then .[] | held else empty end;'

# allread <what> <vector file>: every receipt the vector holds (heldreceipts), a copy in a step as well
# as one in the final list, was read whole by receiptcheck since $tmp/read was emptied: a receipt no
# branch above reads fails the check, and so does one the vector gives as hex or text, which no branch
# reads.
allread() {
	jq -cS "$heldreceipts"' held | .receipt // {(keys[0]): "as hex or text"}' "$2" >"$tmp/held"
	_left=$(awk 'FILENAME == ARGV[1] { r[$0] = 1; next } !($0 in r) { n++ } END { print n + 0 }' "$tmp/read" "$tmp/held")
	[ "$_left" -eq 0 ] || bad "$1: $_left of its receipts not read by this check"
}

# chained <what> <group> <chain file>: the statement in $tmp/statement, whose id receiptcheck has just
# re-computed, names as its prev the re-computed id of the receipt before it in the list from the
# same from to the same to (receipt-5); the chain file holds "<from> <to> <id>" for each receipt
# before it, and the statement is added. A statement with no prev is the first of its pair by the
# text's hand derivation, and is not counted.
chained() {
	_from=$(jq -r .predicate.from "$tmp/statement")
	_to=$(jq -r .predicate.to "$tmp/statement")
	_prev=$(jq -r '.predicate.prev // ""' "$tmp/statement")
	_id=sha256:$(sha "$tmp/statement")
	if [ -n "$_prev" ]; then
		_last=$(awk -v f="$_from" -v t="$_to" '$1 == f && $2 == t { id = $3 } END { print id }' "$3")
		if [ "$_prev" = "$_last" ]; then counted "$2"; echo "$2" >>"$tmp/prevs"; else bad "$1: its prev is not the re-computed id of the receipt before it in its pair"; fi
	fi
	echo "$_from $_to $_id" >>"$3"
}

# closecheck <what> <group> <chain file>: the close statement in $tmp/statement, whose id and
# signature receiptcheck has just re-computed, names as its one subject the Accord by the hex of its
# own accord, and pins every chain of the chain file (close-2): one entry per pair the file holds and
# no other, each naming that pair's last re-computed id and its count of receipts as its seq, since
# every list these vectors close is whole; the pairs distinct and in actor-reference order, by from
# and then by to, which for references of ASCII is jq's order of strings; and each unfetched entry
# names a distinct re-computed id of the file.
closecheck() {
	_acc=$(jq -r .predicate.accord "$tmp/statement")
	if [ "sha256:$(jq -r '.subject[0].digest.sha256' "$tmp/statement")" = "$_acc" ] && [ "$(jq -r '.subject[0].name' "$tmp/statement")" = accord ]; then counted "$2"; else bad "$1: the close's subject is not its Accord"; fi
	_pairs=$(awk '$1 != "null" { print $1 " " $2 }' "$3" | sort -u | wc -l | tr -d ' ')
	if [ "$(jq '.predicate.chains | length' "$tmp/statement")" -eq "$_pairs" ]; then counted "$2"; else bad "$1: the close lists $(jq '.predicate.chains | length' "$tmp/statement") chains for $_pairs pairs"; fi
	if jq -e '[.predicate.chains[] | [.from, .to]] | . == unique' "$tmp/statement" >/dev/null; then counted "$2"; else bad "$1: the close's pairs repeat or are out of order"; fi
	if jq -e '[.predicate.unfetched[].receipt] | length == (unique | length)' "$tmp/statement" >/dev/null; then counted "$2"; else bad "$1: the close names an unfetched receipt twice"; fi
	jq -r '.predicate.chains[] | "\(.from) \(.to) \(.seq) \(.receipt)"' "$tmp/statement" >"$tmp/finals"
	while read -r _f _t _s _r; do
		_last=$(awk -v f="$_f" -v t="$_t" '$1 == f && $2 == t { id = $3; n++ } END { print id " " n }' "$3")
		if [ "$_last" = "$_r $_s" ]; then counted "$2"; echo "$2" >>"$tmp/prevs"; else bad "$1: the chain from $_f to $_t is not pinned at its last re-computed receipt"; fi
	done <"$tmp/finals"
	for _r in $(jq -r '.predicate.unfetched[].receipt' "$tmp/statement"); do
		if awk -v r="$_r" '$3 == r { ok = 1 } END { exit !ok }' "$3"; then counted "$2"; else bad "$1: an unfetched receipt that is no re-computed id"; fi
	done
}

# b64 <JSON file> <jq path to a string> <out>: write to out the bytes the string encodes in padded
# standard base64. Fails for a string the decoder refuses, and for one that is not the one encoding of
# those bytes, as the verifier refuses both: a decoder may write bytes before it refuses, so their
# count alone proves nothing. The string's bytes go to a file whole, since a command substitution
# would drop a line feed at its end and pass a string the verifier refuses.
b64() {
	jq -j "$2" "$1" >"$3.text" 2>/dev/null || return 1
	basenc --base64 -d <"$3.text" >"$3" 2>/dev/null || return 1
	basenc --base64 -w0 "$3" | cmp -s - "$3.text"
}

# sound <receipt JSON file> <reference>: the receipt's form leaves only its signed bytes or its signer
# to be wrong: exactly its three members, two signature entries and maybe a third reserved one (its
# keyid starting slh-dsa- and its sig base64 as b64 reads it), the first naming the mediator, a
# payload and a first signature of 64 bytes, both in base64 as b64 reads it.
sound() {
	jq -e --arg r "$2" '(keys == ["payload","payloadType","signatures"]) and (.payloadType == "application/vnd.in-toto+json")
		and (.signatures | length == 2 or length == 3) and (.signatures[0] | keys == ["keyid","sig"]) and .signatures[0].keyid == $r
		and (.payload | type == "string") and (.signatures[0].sig | type == "string")
		and (.signatures | length == 2 or (.[2] | type == "object" and keys == ["keyid","sig"]
			and (.keyid | type == "string" and startswith("slh-dsa-")) and (.sig | type == "string")))' "$1" >/dev/null 2>&1 || return 1
	if [ "$(jq '.signatures | length' "$1")" = 3 ]; then
		b64 "$1" '.signatures[2].sig' "$tmp/sound-reserved" || return 1
	fi
	b64 "$1" .payload "$tmp/sound-payload" || return 1
	b64 "$1" '.signatures[0].sig' "$tmp/sound-sig" || return 1
	[ "$(wc -c <"$tmp/sound-sig" | tr -d ' ')" = 64 ]
}

# b64loose <JSON file> <jq path to a string> <out>: write to out the bytes the string encodes in padded
# standard base64, read as basenc reads any of its spellings, the one encoding or another, such as one
# whose unused bits are not zero. Fails for a string basenc refuses.
b64loose() {
	b64 "$1" "$2" "$3" && return 0
	jq -j "$2" "$1" >"$3.text" 2>/dev/null || return 1
	basenc --base64 -d <"$3.text" >"$3" 2>/dev/null
}

# entrycontrols <what> <group> <receipt JSON file> <reference> [<entry> [<payload type>]]: the positive
# control of a receipt a vector refuses: each signature entry but the one given, whose sig is in base64
# as b64loose reads it and of a scheme's length, 64 bytes for Ed25519 and 4,627 for ML-DSA-87, verifies
# over the pre-authentication encoding of the payload type given, or else the receipt's, and its
# payload, when the payload is in base64
# as b64 reads it: by the reference, when it reads, or, when ml is yes, by mlkey, whatever keyid it
# names, so that a keyid, an order or a spelling of its base64 the vector refuses does not hide a
# broken signature. The vector bothrefused names is refused for its signed bytes, which no control can
# undo, and is left out. Sets controls to how many verified, each counted, and edcontrols and
# mlcontrols to how many of them are Ed25519 and ML-DSA-87 ones; one that does not verify fails the
# check.
controls=0
edcontrols=0
mlcontrols=0
entrycontrols() {
	controls=0
	edcontrols=0
	mlcontrols=0
	case " $bothrefused " in *" ${1%%:*} "*) return 0 ;; esac
	b64 "$3" .payload "$tmp/ec-st" || return 0
	jq -e '.payloadType | type == "string"' "$3" >/dev/null 2>&1 || return 0
	jq -e '.signatures | type == "array"' "$3" >/dev/null 2>&1 || return 0
	pae "${6:-$(jq -r .payloadType "$3")}" "$tmp/ec-st" "$tmp/ec-pae"
	_n=$(jq '.signatures | length' "$3")
	_j=0
	while [ "$_j" -lt "$_n" ]; do
		if [ "$_j" != "${5:-}" ] && jq -e ".signatures[$_j] | objects | .sig | strings" "$3" >/dev/null 2>&1 &&
			b64loose "$3" ".signatures[$_j].sig" "$tmp/ec-sig"; then
			_len=$(wc -c <"$tmp/ec-sig" | tr -d ' ')
			_ok=
			if [ "$_len" = 64 ] && pub "$4" >/dev/null; then
				if everify "$tmp/ec-pae" "$tmp/ec-sig" "$4"; then
					counted "$2"
					edcontrols=$((edcontrols + 1))
					_ok=yes
				else bad "$1: signature $_j, an Ed25519 one in its form, does not verify under openssl: the receipt is refused for more than the vector names"; fi
			elif [ "$ml" = yes ] && [ -n "$mlkey" ] && [ "$_len" = 4627 ]; then
				if mlverify "$tmp/ec-pae" "$tmp/ec-sig" "$mlkey"; then
					counted "$2"
					counted ml-dsa-87
					mlcontrols=$((mlcontrols + 1))
					_ok=yes
				else bad "$1: signature $_j, an ML-DSA-87 one in its form, does not verify under openssl: the receipt is refused for more than the vector names"; fi
			fi
			[ -z "$_ok" ] || controls=$((controls + 1))
		fi
		_j=$((_j + 1))
	done
}

# eachscheme <what> <refusal>: entrycontrols has just verified an Ed25519 signature and, when ml is
# yes, an ML-DSA-87 one beside the refusal named, one of each scheme, so that neither signature hides
# behind it: two of one scheme are not one of each. Fails the check, and returns 1, when it has not.
eachscheme() {
	_each=0
	[ "$edcontrols" -gt 0 ] || { bad "$1: no Ed25519 signature verifies beside $2"; _each=1; }
	[ "$ml" != yes ] || [ "$mlcontrols" -gt 0 ] || { bad "$1: no ML-DSA-87 signature verifies beside $2"; _each=1; }
	return $_each
}

# The verify vectors whose receipt is refused for its form, and whose form leaves a scheme without a
# signature to verify, named by hand from the text as <vector>:<scheme>, the one scheme that must
# verify, or none: the signature of the other is missing or of another length, or the receipt has
# none, or its payload, not in base64, gives no signed bytes. Every other receipt refused for its form
# must have one signature of each scheme verify (eachscheme).
formonly="close/a-close-without-its-ed25519-signature.json:ml-dsa-87 receipts/a-signature-of-63-bytes.json:ml-dsa-87"
formonly="$formonly signatures/receipt-without-its-ed25519-signature.json:ml-dsa-87"
formonly="$formonly close/a-close-without-its-ml-dsa-signature.json:ed25519 signatures/receipt-ml-dsa-signature-of-4626-bytes.json:ed25519"
formonly="$formonly signatures/receipt-without-its-ml-dsa-signature.json:ed25519"
formonly="$formonly receipts/payload-not-in-base64.json:none signatures/receipt-with-no-signature.json:none"
: >"$tmp/formonly-seen"

# entries <receipt JSON file> <keyid prefix>: how many signature entries the receipt holds whose keyid
# starts with the prefix; the last of them, its sig in base64 as b64loose reads it, written to
# $tmp/fd-sig, left empty when there is none or it does not read.
entries() {
	: >"$tmp/fd-sig"
	_c=$(jq --arg p "$2" '[.signatures | arrays | .[] | objects | select(.keyid | strings | startswith($p))] | length' "$1" 2>/dev/null)
	echo "${_c:-0}"
	[ "${_c:-0}" -gt 0 ] || return 0
	b64loose "$1" "[.signatures[] | objects | select(.keyid | strings | startswith(\"$2\"))][-1].sig" "$tmp/fd-sig" || : >"$tmp/fd-sig"
}

# siglen: the length in bytes of $tmp/fd-sig.
siglen() { wc -c <"$tmp/fd-sig" | tr -d ' '; }

# The receipt whose payload, one character changed, is the payload of the receipt refused for its
# payload not in base64, as <vector>:<index>: that receipt's two signatures must verify over this
# one's payload.
payloadsource="receipts/a-chain-verifies.json:0"

# formdefect <what> <vector> <receipt JSON file>: the receipt of a vector formonly names still holds
# the one defect the vector's name says, so that a vector that lost it, or took on another, cannot
# pass under its old name: no Ed25519 entry beside one ML-DSA-87 entry; no ML-DSA-87 entry beside one
# Ed25519 entry; an Ed25519 signature of 63 bytes, or an ML-DSA-87 one of 4,626, beside one entry of
# the other scheme; no signature entry at all; or a payload not in base64 beside one entry of each
# scheme, each of whose signatures verifies over the payload of the receipt payloadsource names, so
# that a broken signature does not hide behind the payload. Fails the check when it does not.
formdefect() {
	_ed=$(entries "$3" ed25519:)
	_edlen=$(siglen)
	_mlc=$(entries "$3" ml-dsa-87:)
	_mllen=$(siglen)
	case $2 in
	close/a-close-without-its-ed25519-signature.json | signatures/receipt-without-its-ed25519-signature.json)
		[ "$_ed" = 0 ] && [ "$_mlc" = 1 ] || bad "$1: not one ML-DSA-87 entry and no Ed25519 one, as its vector's name says"
		;;
	close/a-close-without-its-ml-dsa-signature.json | signatures/receipt-without-its-ml-dsa-signature.json)
		[ "$_ed" = 1 ] && [ "$_mlc" = 0 ] || bad "$1: not one Ed25519 entry and no ML-DSA-87 one, as its vector's name says"
		;;
	receipts/a-signature-of-63-bytes.json)
		[ "$_ed" = 1 ] && [ "$_edlen" = 63 ] && [ "$_mlc" = 1 ] || bad "$1: not an Ed25519 signature of 63 bytes beside one ML-DSA-87 entry, as its vector's name says"
		;;
	signatures/receipt-ml-dsa-signature-of-4626-bytes.json)
		[ "$_mlc" = 1 ] && [ "$_mllen" = 4626 ] && [ "$_ed" = 1 ] || bad "$1: not an ML-DSA-87 signature of 4,626 bytes beside one Ed25519 entry, as its vector's name says"
		;;
	signatures/receipt-with-no-signature.json)
		jq -e '.signatures == []' "$3" >/dev/null 2>&1 || bad "$1: it holds a signature entry, and its vector's name says none"
		;;
	receipts/payload-not-in-base64.json)
		if b64loose "$3" .payload "$tmp/fd-payload"; then bad "$1: its payload is in base64, and its vector's name says not"; fi
		[ "$_ed" = 1 ] && [ "$_mlc" = 1 ] || bad "$1: not one Ed25519 entry and one ML-DSA-87 entry beside its payload"
		_src=$V/${payloadsource%:*}
		_from="the payload of ${payloadsource%:*}'s receipt ${payloadsource##*:}"
		jq ".receipts[${payloadsource##*:}].receipt" "$_src" >"$tmp/fd-src"
		if ! b64 "$tmp/fd-src" .payload "$tmp/fd-st"; then
			bad "$1: $_from is not in base64"
			return 0
		fi
		pae "$intoto" "$tmp/fd-st" "$tmp/fd-pae"
		entries "$3" ed25519: >/dev/null
		if everify "$tmp/fd-pae" "$tmp/fd-sig" "$(jq -r .mediatorKeys.actor "$_src")"; then counted "${2%%/*}"; else
			bad "$1: its Ed25519 signature does not verify under openssl over $_from"
		fi
		if [ "$ml" = yes ]; then
			entries "$3" ml-dsa-87: >/dev/null
			if _fdml=$(mlpub "$(jq -r '.mediatorKeys["ml-dsa-87"]' "$_src")") && mlverify "$tmp/fd-pae" "$tmp/fd-sig" "$_fdml"; then
				counted "${2%%/*}"
				counted ml-dsa-87
			else bad "$1: its ML-DSA-87 signature does not verify under openssl over $_from"; fi
		fi
		;;
	*) bad "$1: named in formonly, but formdefect names no defect for it" ;;
	esac
}

# formschemes <what> <vector> <receipt JSON file>: after entrycontrols on a receipt refused for its
# form, the schemes that must verify: those formonly names for the vector, its defect still there
# (formdefect), or else one of each (eachscheme).
formschemes() {
	for _fo in $formonly; do
		[ "${_fo%:*}" = "$2" ] || continue
		echo "$2" >>"$tmp/formonly-seen"
		formdefect "$1" "$2" "$3"
		case ${_fo##*:} in
		ed25519) [ "$edcontrols" -gt 0 ] || bad "$1: no Ed25519 signature verifies beside the form the vector refuses" ;;
		ml-dsa-87) [ "$ml" != yes ] || [ "$mlcontrols" -gt 0 ] || bad "$1: no ML-DSA-87 signature verifies beside the form the vector refuses" ;;
		esac
		return 0
	done
	eachscheme "$1" "the form the vector refuses" || :
}

# iscanonical <bytes file>: the bytes are proved their own canonical form: canon proves jq's sorted,
# compact output of them canonical, and it is the same bytes.
iscanonical() {
	canon . "$1" "$tmp/ic" && cmp -s "$tmp/ic" "$1"
}

# noncanonical <bytes file>: the bytes are not their own canonical form, shown from the bytes alone:
# jq does not read them as JSON, which the canonical form refuses; or they are printable ASCII with no
# backslash, and jq's sorted, compact output of them is other bytes, or holds a token that is no
# literal and no plain integer of the safe range, which the canonical form refuses or writes
# otherwise. Fails when they are canonical, or cannot be shown either way.
noncanonical() {
	json "$1" >/dev/null 2>&1 || return 0
	if LC_ALL=C grep -q '[^ -~]' "$1" || grep -q '\\' "$1"; then return 1; fi
	canon . "$1" "$tmp/nc"
	case $? in
	2) return 0 ;;
	0) ! cmp -s "$tmp/nc" "$1" ;;
	*) return 1 ;;
	esac
}

# The verify vectors whose receipt or key record is refused for its ML-DSA-87 signature alone, named
# by hand from the text: each holds the mediator's good Ed25519 signature beside an ML-DSA-87 one made
# by another key, over the payload alone, under 0.1's context or under none, by the pre-hash variant
# HashML-DSA, with one bit flipped, or with its hint not in its one encoding. With an openssl that
# cannot verify ML-DSA-87, only these may hold a good Ed25519 half under the code signature or
# reference, and each must.
mlonly="signatures/receipt-ml-dsa-signature-by-another-key.json signatures/receipt-ml-dsa-signature-of-the-payload-alone.json"
mlonly="$mlonly signatures/receipt-ml-dsa-signature-under-the-context-of-0-1.json signatures/receipt-ml-dsa-signature-with-no-context.json"
mlonly="$mlonly signatures/receipt-ml-dsa-signature-with-one-bit-flipped.json signatures/receipt-ml-dsa-signature-with-a-hint-not-in-its-one-encoding.json"
mlonly="$mlonly signatures/receipt-ml-dsa-signature-by-the-pre-hash-variant.json close/a-close-with-its-ml-dsa-signature-one-bit-flipped.json"
mlonly="$mlonly signatures/receipt-under-a-key-record-of-another-ml-dsa-key.json founding/a-key-record-signed-by-another-ml-dsa-key.json"
: >"$tmp/mlonly-seen"

# The verify vectors whose receipt is refused for its signed bytes, named by hand from the text: its
# payload was replaced after both its signatures were made, so neither verifies, entrycontrols leaves
# it out, and openssl must refuse its ML-DSA-87 signature too.
bothrefused="receipts/an-edited-receipt.json"

# mlsound <receipt JSON file> <vector file>: the receipt's second entry is the ML-DSA-87 one in form,
# so that only its signature's bytes can be wrong: exactly keyid and sig; keyid ml-dsa-87: and the
# SHA-256, re-computed, of the key record's ML-DSA-87 public key of 2,592 bytes; sig 4,627 bytes in
# base64 as b64 reads it; and the statement in $tmp/statement lists ed25519 and ml-dsa-87 as its algorithms.
mlsound() {
	_ml=$(jq -r '.mediatorKeys["ml-dsa-87"] // ""' "$2")
	case "$_ml" in *[!0-9a-f]* | "") return 1 ;; esac
	[ ${#_ml} -eq 5184 ] || return 1
	printf '%s' "$_ml" | hex2bin >"$tmp/mlpub"
	jq -e --arg k "ml-dsa-87:$(sha "$tmp/mlpub")" '(.signatures[1] | keys == ["keyid","sig"]) and .signatures[1].keyid == $k
		and (.signatures[1].sig | type == "string")' "$1" >/dev/null 2>&1 || return 1
	b64 "$1" '.signatures[1].sig' "$tmp/mlsig" || return 1
	[ "$(wc -c <"$tmp/mlsig" | tr -d ' ')" = 4627 ] || return 1
	jq -e '.predicate.algorithms == ["ed25519","ml-dsa-87"]' "$tmp/statement" >/dev/null 2>&1
}

# placed <what> <vector file>: every receipt a verify or reconcile vector holds, each member named
# receipt, receiptHex or receiptText but inside a member named data, is one of its list or one a party
# kept, the two places this check reads receipts from: one anywhere else fails the check.
placed() {
	_stray=$(jq '[paths | select((.[-1] | IN("receipt", "receiptHex", "receiptText")) and (any(.[]; . == "data") | not))
		| select(((length == 3 and .[0] == "receipts" and (.[1] | type) == "number")
			or (length == 5 and .[0] == "kept" and .[2] == "delivered" and (.[3] | type) == "number")) | not)] | length' "$2")
	[ "$_stray" = 0 ] || bad "$1: $_stray of its receipts where this check reads none"
}

# The receipts a vector holds as bytes that are not JSON where no verifier reads them, after the
# failing one or under a refused key record, named by hand from the text as <vector>:<index>: each a
# second defect, placed to show that the first refusal is the one reported. Each must not be JSON,
# and every other receipt in those places must be, both its signatures read.
notjson="receipts/the-first-failure-of-the-first-failing-receipt.json:3 receipts/a-mediator-that-is-not-a-reference.json:1"
: >"$tmp/notjson-seen"

# isnotjson <vector> <index> <receipt bytes file>: 0 for a receipt notjson names whose bytes jq does
# not read, noted as seen; 1 for any other, failing the check for one notjson names that jq reads.
isnotjson() {
	case " $notjson " in
	*" $1:$2 "*)
		echo "$1:$2" >>"$tmp/notjson-seen"
		json "$3" >/dev/null 2>&1 || return 0
		bad "$1: receipt $2 is JSON, and is named by hand as bytes that are not"
		;;
	esac
	return 1
}

# afterfailing <vector> <index> <group> <receipt bytes file> <reference>: a receipt after the one a
# verify or reconcile vector expects to fail, which a verifier never reaches: it is JSON and both its
# signatures verify, with their keyids (receiptcheck), so that no broken signature hides behind an
# earlier refusal; or it is one notjson names.
afterfailing() {
	isnotjson "$1" "$2" "$4" && return 0
	if json "$4" >"$tmp/r" 2>/dev/null; then
		receiptcheck "$1: receipt $2, after the failing one" "$3" "$tmp/r" "$5"
	else bad "$1: receipt $2, after the failing one, is not JSON"; fi
}

# The verify vectors whose refused key record names another ML-DSA-87 key than the mediator's, named
# by hand from the text: its receipts are the mediator's, their ML-DSA-87 signatures by its own key,
# which the vector does not hold. Under it, a receipt's Ed25519 signature verifies by the record's
# actor; its ML-DSA-87 entry names another key id than the record's key, and, when ml is yes, openssl
# refuses its signature under the record's key and verifies it under the key its keyid names, which
# must be the ML-DSA-87 key of the record's actor as the mediator of the Accord the receipt names
# (accordkeys).
swappedml="signatures/receipt-under-a-key-record-of-another-ml-dsa-key.json"
: >"$tmp/swappedml-seen"

# accordkeys <receipt JSON file>: the keys of the mediator of the Accord the receipt's statement names,
# as an accepted found vector whose record verified gives them ($tmp/accordkeys; every found vector is
# read before any verify vector): accactor its actor, accmlid its ML-DSA-87 key id and accpem that
# key's PEM, each empty when no such set gives them, and the last two when ml is not yes.
accordkeys() {
	accactor=
	accmlid=
	accpem=
	b64 "$1" .payload "$tmp/akst" || return 0
	_acc=$(jq -r '.predicate.accord | strings' "$tmp/akst" 2>/dev/null)
	[ -n "$_acc" ] || return 0
	accactor=$(awk -v a="$_acc" '$1 == a { print $2; exit }' "$tmp/accordkeys")
	accmlid=$(awk -v a="$_acc" '$1 == a && $3 != "-" { print $3; exit }' "$tmp/accordkeys")
	accpem=$(awk -v a="$_acc" '$1 == a && $4 != "-" { print $4; exit }' "$tmp/accordkeys")
}

# underrefused <what> <group> <vector file> <reference>: every receipt of a vector whose key record is
# refused, read under the keys the record names. Under a record refused for its key alone, signing-1's,
# each receipt is checked whole (receiptcheck), both its signatures and their keyids, so the key is all
# that is refused. Under a record swappedml names, as that list says. Under any other, each signature of
# each receipt in its form is checked by entrycontrols under a key of its scheme: the record's, when it
# reads; or else that of the mediator of the Accord the receipt names (accordkeys): its actor's
# Ed25519 key, and its ML-DSA-87 key. One of each scheme must verify, the ML-DSA-87 one when ml is yes
# (eachscheme), so that a broken signature hides behind no refusal of its record, whether or not the
# record's own key reads. A reconcile vector's kept receipts under a refused record are not read, and
# a vector that holds any fails the check.
underrefused() {
	_nr=$(jq '.receipts | length' "$3")
	[ "$_nr" -gt 0 ] || bad "$1: a key record the vector refuses, with no receipt under it"
	[ "$(jq '[.kept // {} | .[] | .delivered // [] | .[]] | length' "$3")" = 0 ] ||
		bad "$1: a receipt a party kept under a key record the vector refuses, which this check does not read"
	mlkeys "$(jq -r '.mediatorKeys["ml-dsa-87"] | strings' "$3")" || mlkey=
	_recml=$mlkey
	_i=0
	while [ "$_i" -lt "$_nr" ]; do
		bytesof "$3" ".receipts[$_i]" receipt "$tmp/urb"
		if isnotjson "$1" "$_i" "$tmp/urb"; then
			:
		elif ! json "$tmp/urb" >"$tmp/r" 2>/dev/null; then
			bad "$1: receipt $_i under the refused record is not JSON"
		elif [ "$refusedhow" = signing-1 ]; then
			receiptcheck "$1: receipt $_i under the refused key" "$2" "$tmp/r" "$4"
		elif case " $swappedml " in *" $1 "*) true ;; *) false ;; esac; then
			echo "$1" >>"$tmp/swappedml-seen"
			entrycontrols "$1: receipt $_i under the refused record" "$2" "$tmp/r" "$4" 1
			[ "$edcontrols" -eq 1 ] && [ "$controls" -eq 1 ] || bad "$1: receipt $_i: its Ed25519 signature does not verify under its record's actor"
			_kid=$(jq -r '.signatures[1].keyid | strings' "$tmp/r")
			printf '%s' "$(jq -r '.mediatorKeys["ml-dsa-87"] | strings' "$3")" | hex2bin >"$tmp/urml"
			[ "$_kid" != "ml-dsa-87:$(sha "$tmp/urml")" ] && case "$_kid" in ml-dsa-87:*) true ;; *) false ;; esac ||
				bad "$1: receipt $_i: its ML-DSA-87 entry does not name another key than its record's"
			if [ "$ml" = yes ]; then
				if b64 "$tmp/r" '.signatures[1].sig' "$tmp/ursig" && b64 "$tmp/r" .payload "$tmp/urst"; then
					pae "$(jq -r .payloadType "$tmp/r")" "$tmp/urst" "$tmp/urpae"
					if [ -n "$mlkey" ] && mlverify "$tmp/urpae" "$tmp/ursig" "$mlkey"; then
						bad "$1: receipt $_i: openssl verifies its ML-DSA-87 signature under its record's key, which the vector names as another"
					else counted "$2"; fi
					accordkeys "$tmp/r"
					if [ "$accactor" != "$4" ] || [ "$accmlid" != "$_kid" ] || [ -z "$accpem" ]; then
						bad "$1: receipt $_i: its ML-DSA-87 keyid is not the key of $4 as the mediator of the Accord it names"
					elif mlverify "$tmp/urpae" "$tmp/ursig" "$accpem"; then
						counted "$2"
						counted ml-dsa-87
					else bad "$1: receipt $_i: its ML-DSA-87 signature does not verify under the key its keyid names"; fi
				else bad "$1: receipt $_i: its ML-DSA-87 entry is not in base64 as b64 reads it"; fi
			fi
		else
			# Each key: the record's, when it reads; or else that of the mediator of the Accord the
			# receipt names.
			accordkeys "$tmp/r"
			_ek=$4
			pub "$_ek" >/dev/null || _ek=$accactor
			mlkey=$_recml
			[ "$ml" != yes ] || [ -n "$mlkey" ] || mlkey=$accpem
			entrycontrols "$1: receipt $_i under the refused record" "$2" "$tmp/r" "$_ek"
			eachscheme "$1: receipt $_i" "the refusal of its key record" || :
		fi
		_i=$((_i + 1))
	done
}

# digestcheck <what> <group> <part or delivery JSON file> <statement file>: the salted digest of the
# salt and the body is the statement's subject digest. A part keeps its salt in its metadata; a
# delivery at its top level.
digestcheck() {
	_salt=$(jq -r --arg e "$ext" '.salt // .metadata[$e].salt' "$3")
	printf '%s' "$_salt" | hex2bin >"$tmp/dg"
	if jq -e 'has("text")' "$3" >/dev/null; then
		jq -j '.text' "$3" >>"$tmp/dg"
	elif jq -e 'has("raw")' "$3" >/dev/null; then
		jq -r '.raw' "$3" | base64 -d >>"$tmp/dg"
	else
		rebuilt "$1: data body" '.data' "$3" "$tmp/data" || return 0
		cat "$tmp/data" >>"$tmp/dg"
	fi
	_want=$(jq -r '.subject[0].digest["salted-sha256"]' "$4")
	if [ "$(sha "$tmp/dg")" = "$_want" ]; then counted "$2"; else bad "$1: the salted digest is not the receipt's"; fi
}

# bytes <JSON file> <jq path to an object holding a form> <prefix> <out>: write the bytes of a byte
# input given as <prefix>, <prefix>Text or <prefix>Hex (conformance-vectors-8). Fails for hex or
# text, and for a value, writes it as jq prints it.
bytesof() {
	_at=$2
	[ "$_at" = . ] && _at=
	if jq -e "$2 | has(\"${3}Hex\")" "$1" >/dev/null; then
		jq -r "$_at.${3}Hex" "$1" | hex2bin >"$4"
	elif jq -e "$2 | has(\"${3}Text\")" "$1" >/dev/null; then
		jq -j "$_at.${3}Text" "$1" >"$4"
	else
		jq -c "$_at.${3}" "$1" >"$4"
	fi
}

# sealcheck <what> <group> <vector file> <set file>: each opening the vector gives as a JSON value
# opens its actor's seal: the SHA-256 of its salt's bytes and its declaration's canonical bytes is
# the seal, and the declaration's signature verifies under the declaration type URI by its actor.
sealcheck() {
	_no=$(jq '.openings // [] | length' "$3")
	_i=0
	while [ "$_i" -lt "$_no" ]; do
		if jq -e ".openings[$_i] | has(\"opening\")" "$3" >/dev/null; then
			_actor=$(jq -r ".openings[$_i].actor" "$3")
			jq ".openings[$_i].opening" "$3" >"$tmp/opening"
			if rebuilt "$1: opening $_i" '.declaration' "$tmp/opening" "$tmp/decl"; then
				jq -r .salt "$tmp/opening" | hex2bin >"$tmp/sl"
				cat "$tmp/decl" >>"$tmp/sl"
				_seal=$(jq -r --arg a "$_actor" '[.declarations[] | select(.actor == $a) | .seal][0] // ""' "$4")
				if [ "sha256:$(sha "$tmp/sl")" = "$_seal" ]; then counted "$2"; else bad "$1: opening $_i does not open its actor's seal"; fi
				jq .declaration "$tmp/opening" >"$tmp/obj"
				sigcheck "$1: opened declaration $_i" "$2" "$tmp/obj" "$tdecl" "$_actor"
			fi
		fi
		_i=$((_i + 1))
	done
}

# The groups the vectors' README lists.
groups=$(awk -F'|' '/^## / { on = ($0 == "## Groups and the packages they test") }
	on && NF >= 4 && $2 ~ /^ *`[a-z0-9-]+` *$/ { g = $2; gsub(/[ `]/, "", g); print g }' "$V/README.md")
[ -n "$groups" ] || die "vectors/README.md lists no group"

# Founding first: every scenario's set must be the set of an accepted found vector.
: >"$tmp/accords"
: >"$tmp/accepted"
: >"$tmp/accordkeys"
for f in "$V"/*/*.json; do
	[ "${f##*/}" = coverage.json ] && continue
	[ "$(jq -r .operation "$f")" = found ] || continue
	g=$(basename "$(dirname "$f")")
	n=${f#"$V/"}
	# A set refused for its mediator's key record (founding's row 2a): a record of another actor than
	# the set's mediator, both its signatures verifying; or one that does not read, as refusedrecord.
	if [ "$(jq -r '.expect.code // ""' "$f")" = mediator-keys ]; then
		bytesof "$f" . input "$tmp/set"
		jq '.mediator.keys' "$tmp/set" >"$tmp/record" 2>/dev/null || { bad "$n: the set does not read"; continue; }
		if [ "$(jq -r '.actor' "$tmp/record")" != "$(jq -r '.mediator.actor' "$tmp/set")" ]; then
			recordcheck "$n" "$g" "$tmp/record"
			counted "$g"
		else
			refusedrecord "$n" "$g" "$tmp/record"
		fi
		continue
	fi
	# A set refused for anything else: its mediator's key record, where the set reads as JSON and holds
	# one, both its signatures checked (signing-5), so no broken record hides behind another refusal.
	if ! jq -e '.expect | has("accord")' "$f" >/dev/null; then
		bytesof "$f" . input "$tmp/set"
		if jq -e '.mediator.keys | type == "object"' "$tmp/set" >/dev/null 2>&1; then
			jq '.mediator.keys' "$tmp/set" >"$tmp/record"
			recordcheck "$n" "$g" "$tmp/record"
		fi
		continue
	fi
	jq -e 'has("inputHex")' "$f" >/dev/null || { bad "$n: an accepted set not given as inputHex"; continue; }
	jq -r .inputHex "$f" | hex2bin >"$tmp/set"
	a=sha256:$(sha "$tmp/set")
	if [ "$a" = "$(jq -r .expect.accord "$f")" ]; then counted "$g"; echo "$a" >>"$tmp/accords"; else bad "$n: the Accord id"; fi
	if rebuilt "$n: the card" '.card' "$tmp/set" "$tmp/card"; then
		if [ "sha256:$(sha "$tmp/card")" = "$(jq -r .expect.card "$f")" ]; then counted "$g"; else bad "$n: the card hash"; fi
	fi
	sealcheck "$n" "$g" "$f" "$tmp/set"
	# The mediator's key record, signed by both its keys (signing-5). A record that verifies, of a set
	# whose Accord id this check re-computed, gives the keys of that Accord's mediator to
	# $tmp/accordkeys, "<Accord> <actor> <ML-DSA-87 key id> <its PEM>", the last two - when ml is not
	# yes: the keys a receipt naming that Accord is checked with under a refused record (underrefused).
	jq .mediator.keys "$tmp/set" >"$tmp/record"
	recordcheck "$n" "$g" "$tmp/record"
	if [ "$recordok" = yes ] && [ "$a" = "$(jq -r .expect.accord "$f")" ] && ! grep -q "^$a " "$tmp/accordkeys"; then
		echo "$a $(jq -r .actor "$tmp/record") $recordml $recordpem" >>"$tmp/accordkeys"
	fi
	# Every acceptance is signed by its from and names this Accord (setup-contract-15); its view's hash
	# is kept for the view vectors.
	na=$(jq '.acceptances // [] | length' "$f")
	i=0
	while [ "$i" -lt "$na" ]; do
		jq ".acceptances[$i]" "$f" >"$tmp/obj"
		sigcheck "$n: acceptance $i" "$g" "$tmp/obj" "$tacc" "$(jq -r .from "$tmp/obj")"
		if [ "$(jq -r .accord "$tmp/obj")" = "$a" ]; then counted "$g"; else bad "$n: acceptance $i names another Accord"; fi
		# Only a founder holding every opening checked the view (row 21).
		if jq -e 'has("openings")' "$f" >/dev/null; then echo "$a $(jq -r '.from + " " + .view' "$tmp/obj")" >>"$tmp/accepted"; fi
		i=$((i + 1))
	done
	# Every binding names the typed hash of the set's policy (setup-contract-2).
	policy=
	if rebuilt "$n: the policy" '.policy' "$tmp/set" "$tmp/policy"; then policy=sha256:$(sha "$tmp/policy"); fi
	nb=$(jq '.bindings | length' "$tmp/set")
	i=0
	while [ "$i" -lt "$nb" ]; do
		jq ".bindings[$i]" "$tmp/set" >"$tmp/obj"
		sigcheck "$n: binding $i" "$g" "$tmp/obj" "$tbind" "$(jq -r .principal "$tmp/obj")"
		if [ -n "$policy" ]; then
			if [ "$(jq -r .policy "$tmp/obj")" = "$policy" ]; then counted "$g"; else bad "$n: binding $i names another policy"; fi
		fi
		i=$((i + 1))
	done
done

for f in "$V"/*/*.json; do
	[ "${f##*/}" = coverage.json ] && continue
	g=$(basename "$(dirname "$f")")
	n=${f#"$V/"}
	op=$(jq -r .operation "$f")
	case "$op" in
	canonical)
		jq -e '.expect | has("canonicalHex")' "$f" >/dev/null || continue
		jq -r .expect.canonicalHex "$f" | hex2bin >"$tmp/c"
		if [ "sha256:$(sha "$tmp/c")" = "$(jq -r .expect.hash "$f")" ]; then counted "$g"; else bad "$n: the typed hash"; fi
		;;
	sign)
		jq .input "$f" >"$tmp/obj"
		t=$(jq -r .typeUri "$f")
		rebuilt "$n" 'del(.sig)' "$tmp/obj" "$tmp/u" || continue
		pae "$t" "$tmp/u" "$tmp/sb"
		if [ "$(bin2hex <"$tmp/sb")" = "$(jq -r .expect.signingBytesHex "$f")" ]; then counted "$g"; else bad "$n: the signing bytes"; fi
		seed=$(jq -r '.keys[.signer]' "$f")
		k=$(priv "$seed") || { bad "$n: the signer's seed"; continue; }
		openssl pkeyutl -sign -inkey "$k" -rawin -in "$tmp/sb" -out "$tmp/sig" 2>/dev/null
		if [ "$(bin2hex <"$tmp/sig")" = "$(jq -r .expect.sig "$f")" ]; then counted "$g"; else bad "$n: openssl signs other bytes"; fi
		jq -r .expect.sig "$f" | hex2bin >"$tmp/sig"
		if everify "$tmp/sb" "$tmp/sig" "$(refof "$seed")"; then counted "$g"; else bad "$n: the signature does not verify"; fi
		;;
	verify-signature)
		bytesof "$f" '.' input "$tmp/in"
		if [ "$(jq -r .expect.valid "$f")" = true ]; then
			json "$tmp/in" >"$tmp/obj" 2>/dev/null || { bad "$n: the input is not JSON"; continue; }
			sigcheck "$n" "$g" "$tmp/obj" "$(jq -r .typeUri "$f")" "$(jq -r .reference "$f")"
			continue
		fi
		# A signature the vector refuses: a reference or a sig not of its form is the text's; any other
		# must be refused by openssl, or be one openssl accepts under a key signing-1 refuses by its
		# bytes, which is the text's, signing-1's.
		reference=$(jq -r .reference "$f")
		if ! json "$tmp/in" >"$tmp/obj" 2>/dev/null || ! pub "$reference" >/dev/null; then
			hostile "$n" form
			# A reference refused for its case alone verifies its signature in lowercase.
			low=$(printf '%s' "$reference" | tr A-F a-f)
			if [ "$low" != "$reference" ] && pub "$low" >/dev/null; then
				sigcheck "$n: its reference in lowercase" "$g" "$tmp/obj" "$(jq -r .typeUri "$f")" "$low"
			fi
		elif ! jq -e '.sig | type == "string" and test("^[0-9a-f]{128}$")' "$tmp/obj" >/dev/null 2>&1; then
			hostile "$n" form
			# A sig refused for its case alone verifies in lowercase.
			if jq -e '.sig | type == "string" and test("^[0-9a-fA-F]{128}$")' "$tmp/obj" >/dev/null 2>&1; then
				jq '.sig |= ascii_downcase' "$tmp/obj" >"$tmp/lowobj"
				sigcheck "$n: its sig in lowercase" "$g" "$tmp/lowobj" "$(jq -r .typeUri "$f")" "$reference"
			fi
		elif rebuilt "$n" 'del(.sig)' "$tmp/obj" "$tmp/u"; then
			pae "$(jq -r .typeUri "$f")" "$tmp/u" "$tmp/sb"
			jq -r .sig "$tmp/obj" | hex2bin >"$tmp/sig"
			if ! everify "$tmp/sb" "$tmp/sig" "$reference"; then
				counted "$g"
				hostile "$n" openssl
			elif refusedkey "$reference"; then
				hostile "$n" signing-1
			else
				bad "$n: openssl verifies a signature the vector refuses"
			fi
		fi
		;;
	view)
		# The view's typed hash, Accord and salt, the seals of the set's openings, and the acceptance of
		# a found vector of the same Accord by the viewer. Every view vector's set holds the mediator's
		# key record, both its signatures checked (signing-5), whatever the vector expects.
		jq -r .inputHex "$f" | hex2bin >"$tmp/set"
		if jq .mediator.keys "$tmp/set" >"$tmp/record" 2>/dev/null; then
			recordcheck "$n" "$g" "$tmp/record"
		else bad "$n: the set holds no key record that reads"; fi
		jq -e '.expect | has("view")' "$f" >/dev/null || continue
		a=sha256:$(sha "$tmp/set")
		sealcheck "$n" "$g" "$f" "$tmp/set"
		rebuilt "$n: the view" '.expect.view' "$f" "$tmp/view" || continue
		h=sha256:$(sha "$tmp/view")
		if [ "$h" = "$(jq -r .expect.hash "$f")" ]; then counted "$g"; else bad "$n: the view's typed hash"; fi
		if [ "$(jq -r .expect.view.accord "$f")" = "$a" ]; then counted "$g"; else bad "$n: the view names another Accord"; fi
		viewer=$(jq -r .viewer "$f")
		salt=$(jq -r --arg v "$viewer" '[.openings[] | select(.actor == $v) | .opening.salt][0] // ""' "$f")
		if [ "$(jq -r .expect.view.salt "$f")" = "$salt" ]; then counted "$g"; else bad "$n: the view's salt is not its viewer's opening salt"; fi
		if signed=$(awk -v a="$a" -v v="$viewer" '$1 == a && $2 == v && !ok { print $3; ok = 1 } END { exit !ok }' "$tmp/accepted"); then
			if [ "$signed" = "$h" ]; then counted "$g"; else bad "$n: a found vector's acceptance by the viewer names another view"; fi
		fi
		;;
	conform)
		# Every receipt, under the founding set's mediator, a delivery's included, and, where the
		# receipts conform, every answer call given, under the answer type URI by its from.
		: >"$tmp/read"
		med=$(jq -r .founding.mediator.actor "$f")
		jq .founding.mediator.keys "$f" >"$tmp/record"
		recordcheck "$n" "$g" "$tmp/record"
		mlkeys "$(jq -r '.founding.mediator.keys["ml-dsa-87"]' "$f")" || bad "$n: the key record's ML-DSA-87 key does not read under openssl"
		nr=$(jq '.receipts | length' "$f")
		i=0
		while [ "$i" -lt "$nr" ]; do
			jq ".receipts[$i].receipt" "$f" >"$tmp/r"
			receiptcheck "$n: receipt $i" "$g" "$tmp/r" "$med"
			i=$((i + 1))
		done
		# A delivery given: its receipt, by its id, and, where the vector expects row 5 to pass, its
		# body's salted digest.
		if jq -e 'has("delivery")' "$f" >/dev/null; then
			jq .delivery "$f" >"$tmp/d"
			jq .receipt "$tmp/d" >"$tmp/r"
			if receiptcheck "$n: the delivery" "$g" "$tmp/r" "$med" "$(jq -r .receiptId "$tmp/d")"; then
				if [ "$(jq -r '.expect.body // false' "$f")" = true ]; then
					cp "$tmp/statement" "$tmp/st"
					digestcheck "$n: the delivery" "$g" "$tmp/d" "$tmp/st"
				fi
			fi
		fi
		allread "$n" "$f"
		# A view given (verify-1 row 0a): its typed hash is the view its viewer's acceptance names,
		# and its Accord is the vector's, but where the vector expects acceptance-view.
		if jq -e 'has("view")' "$f" >/dev/null; then
			rebuilt "$n: the view" '.view' "$f" "$tmp/view" || continue
			h=sha256:$(sha "$tmp/view")
			signed=$(jq -r '.view.viewer as $v | [.acceptances[] | select(.from == $v) | .view][0] // ""' "$f")
			same=no
			if [ "$h" = "$signed" ] && [ "$(jq -r .view.accord "$f")" = "$(jq -r .accord "$f")" ]; then same=yes; fi
			if [ "$(jq -r '.expect.code // ""' "$f")" = acceptance-view ]; then
				if [ "$same" = no ]; then counted "$g"; else bad "$n: the view is the one its viewer accepted"; fi
			elif [ "$same" = yes ]; then counted "$g"; else bad "$n: the view is not the one its viewer accepted"; fi
		fi
		if [ "$(jq -r '.expect.conforms // false' "$f")" = true ]; then
			na=$(jq '.answers | length' "$f")
			i=0
			while [ "$i" -lt "$na" ]; do
				jq ".answers[$i].call" "$f" >"$tmp/callj"
				sigcheck "$n: answer call $i" "$g" "$tmp/callj" "$tanswer" "$(jq -r .from "$tmp/callj")"
				i=$((i + 1))
			done
		fi
		;;
	scenario)
		: >"$tmp/read"
		rebuilt "$n: the founding set" '.founding' "$f" "$tmp/set" || continue
		accord=sha256:$(sha "$tmp/set")
		if grep -qxF "$accord" "$tmp/accords"; then counted "$g"; else bad "$n: the founding set is no accepted found vector's"; fi
		rebuilt "$n: the card" '.card' "$tmp/set" "$tmp/card" || continue
		card=sha256:$(sha "$tmp/card")
		med=$(refof "$(jq -r '.keys[.mediator]' "$f")")
		# The mediator's ML-DSA-87 seed makes the key its set's key record holds (signing-5).
		mlhex=$(jq -r '.founding.mediator.keys["ml-dsa-87"]' "$f")
		jq .founding.mediator.keys "$f" >"$tmp/record"
		recordcheck "$n" "$g" "$tmp/record"
		mlkeys "$mlhex" || bad "$n: the key record's ML-DSA-87 key does not read under openssl"
		if [ "$ml" = yes ]; then
			if [ "$(mlseed "$(jq -r '.mlDsaKeys[.mediator]' "$f")")" = "$mlhex" ]; then counted "$g"; else bad "$n: the mediator's ML-DSA-87 seed makes another key than its key record's"; fi
		fi
		# Every receipt written: its id, its signature, its Accord and card, and its prev. The
		# escalates' re-computed ids, in the order written, less those a later resolution receipt
		# closes, are the open questions: a resolution receipt belongs to the latest escalate before it
		# that echoes the same envelope (receipt-6).
		nr=$(jq '.final.receipts | length' "$f")
		: >"$tmp/chain"
		: >"$tmp/asks"
		: >"$tmp/closed"
		i=0
		while [ "$i" -lt "$nr" ]; do
			jq ".final.receipts[$i].receipt" "$f" >"$tmp/r"
			if receiptcheck "$n: receipt $i" "$g" "$tmp/r" "$med" "$(jq -r ".final.receipts[$i].receiptId" "$f")"; then
				if [ "$(jq -r .predicate.accord "$tmp/statement")" = "$accord" ] && [ "$(jq -r .predicate.card "$tmp/statement")" = "$card" ]; then
					counted "$g"
				else bad "$n: receipt $i names another Accord or card"; fi
				if [ "$(jq -r .predicateType "$tmp/statement")" = "$tclose" ]; then
					closecheck "$n: receipt $i" "$g" "$tmp/chain"
					i=$((i + 1))
					continue
				fi
				chained "$n: receipt $i" "$g" "$tmp/chain"
				echoed=$(jq -r '.predicate.envelope | "\(.sender) \(.seq) \(.hash)"' "$tmp/statement")
				if [ "$(jq -r .predicate.verdict "$tmp/statement")" = escalate ]; then
					echo "sha256:$(sha "$tmp/statement") $echoed" >>"$tmp/asks"
				elif [ "$(jq -r .predicate.kind "$tmp/statement")" = resolution ]; then
					awk -v k="$echoed" '{ e = $2 " " $3 " " $4 } e == k { id = $1 } END { if (id != "") print id }' "$tmp/asks" >>"$tmp/closed"
				fi
			fi
			i=$((i + 1))
		done
		# Every pending id is the re-computed id of its escalate receipt, the k-th open question the
		# k-th escalate written that no resolution closed (maybe-1).
		awk 'FILENAME == ARGV[1] { closed[$1] = 1; next } !($1 in closed) { print $1 }' "$tmp/closed" "$tmp/asks" >"$tmp/escalates"
		jq -r '.final.pending[]' "$f" >"$tmp/pending"
		if [ "$(wc -l <"$tmp/pending")" -ne "$(wc -l <"$tmp/escalates")" ]; then
			bad "$n: final.pending holds $(wc -l <"$tmp/pending" | tr -d ' ') ids for $(wc -l <"$tmp/escalates" | tr -d ' ') escalate receipts no resolution closes"
		else
			k=1
			while read -r id; do
				if [ "$id" = "$(sed -n "${k}p" "$tmp/escalates")" ]; then counted "$g"; echo "$g" >>"$tmp/pendings"; else bad "$n: pending id $k is not its escalate receipt's re-computed id"; fi
				k=$((k + 1))
			done <"$tmp/pending"
		fi
		ns=$(jq '.steps | length' "$f")
		i=0
		while [ "$i" -lt "$ns" ]; do
			s=".steps[$i]"
			# Every judgment receipt a give or an advise step writes, each its own signed receipt.
			nj=$(jq "$s.expect.judgments // [] | length" "$f")
			k=0
			while [ "$k" -lt "$nj" ]; do
				jq "$s.expect.judgments[$k].receipt" "$f" >"$tmp/r"
				if receiptcheck "$n: step $i: judgment $k" "$g" "$tmp/r" "$med" "$(jq -r "$s.expect.judgments[$k].receiptId" "$f")"; then
					if [ "$(jq -r .predicate.accord "$tmp/statement")" = "$accord" ] && [ "$(jq -r .predicate.card "$tmp/statement")" = "$card" ]; then
						counted "$g"
					else bad "$n: step $i: judgment $k names another Accord or card"; fi
				fi
				k=$((k + 1))
			done
			case "$(jq -r "$s.op" "$f")" in
			give)
				if jq -e "$s.expect | has(\"receipt\")" "$f" >/dev/null; then
					jq -e "$s | has(\"messageHex\") and has(\"envelopeHex\")" "$f" >/dev/null ||
						{ bad "$n: step $i: an accepted give not given as messageHex and envelopeHex"; i=$((i + 1)); continue; }
					jq -r "$s.messageHex" "$f" | hex2bin >"$tmp/m"
					jq -r "$s.envelopeHex" "$f" | hex2bin >"$tmp/e"
					mh=sha256:$(sha "$tmp/m")
					json "$tmp/e" >"$tmp/env"
					if [ "$(jq -r .hash "$tmp/env")" = "$mh" ]; then counted "$g"; else bad "$n: step $i: the envelope's hash is not the message's"; fi
					caller=$(refof "$(jq -r ".keys[$s.as]" "$f")")
					sigcheck "$n: step $i: the envelope" "$g" "$tmp/env" "$tenv" "$caller"
					jq "$s.expect.receipt" "$f" >"$tmp/r"
					if receiptcheck "$n: step $i" "$g" "$tmp/r" "$med" "$(jq -r "$s.expect.receiptId" "$f")"; then
						if [ "$(jq -r .predicate.envelope.hash "$tmp/statement")" = "$mh" ]; then counted "$g"; else bad "$n: step $i: the receipt echoes another hash"; fi
						cp "$tmp/statement" "$tmp/st"
						jq '.parts[0]' "$tmp/m" >"$tmp/part"
						digestcheck "$n: step $i" "$g" "$tmp/part" "$tmp/st"
					fi
				fi
				;;
			resolve)
				# The resolution receipt and the release receipt, re-verified; an accepted or changed
				# answer's salted digest re-computed from the step's salt and text, against the
				# resolution's subject and, for a change, the release's; an accept's release against
				# the question's subject, the asked part.
				if jq -e "$s.expect | has(\"receipt\")" "$f" >/dev/null; then
					# An answer step's call: its signature under the answer type URI by its from, and
					# its typed hash, the by every receipt it writes names (maybe-11, receipt-11).
					action=undeliverable
					callid=
					if jq -e "$s | has(\"callHex\")" "$f" >/dev/null; then
						jq -r "$s.callHex" "$f" | hex2bin >"$tmp/call"
						json "$tmp/call" >"$tmp/callj"
						action=$(jq -r .action "$tmp/callj")
						sigcheck "$n: step $i: the answer call" "$g" "$tmp/callj" "$tanswer" "$(jq -r .from "$tmp/callj")"
						callid=sha256:$(sha "$tmp/call")
					fi
					jq "$s.expect.receipt" "$f" >"$tmp/r"
					if receiptcheck "$n: step $i" "$g" "$tmp/r" "$med" "$(jq -r "$s.expect.receiptId" "$f")"; then
						cp "$tmp/statement" "$tmp/st"
						if [ -n "$callid" ]; then
							if [ "$(jq -r .predicate.by.answer "$tmp/st")" = "$callid" ]; then counted "$g"; else bad "$n: step $i: the receipt's by is not its call's typed hash"; fi
						fi
						if [ "$action" = accepted ] || [ "$action" = changed ]; then
							jq -c "{salt: $s.salt, text: $s.answer}" "$f" >"$tmp/answer"
							digestcheck "$n: step $i: the answer" "$g" "$tmp/answer" "$tmp/st"
							if [ "$(jq -r .digest "$tmp/callj")" = "$(jq -r '.subject[0].digest["salted-sha256"]' "$tmp/st")" ]; then counted "$g"; else bad "$n: step $i: the call's digest is not the receipt's"; fi
						fi
					fi
					if jq -e "$s.expect | has(\"release\")" "$f" >/dev/null; then
						jq "$s.expect.release.receipt" "$f" >"$tmp/r"
						if receiptcheck "$n: step $i: the release" "$g" "$tmp/r" "$med" "$(jq -r "$s.expect.release.receiptId" "$f")"; then
							cp "$tmp/statement" "$tmp/rst"
							if [ "$(jq -r .predicate.by.answer "$tmp/rst")" = "$callid" ]; then counted "$g"; else bad "$n: step $i: the release's by is not its call's typed hash"; fi
							if [ "$action" = changed ]; then
								digestcheck "$n: step $i: the released version" "$g" "$tmp/answer" "$tmp/rst"
							else
								qi=$(jq --arg q "$(jq -r .question "$tmp/callj")" '[.final.receipts[].receiptId] | index($q) // -1' "$f")
								if [ "$qi" -ge 0 ]; then
									jq -r ".final.receipts[$qi].receipt.payload" "$f" | base64 -d >"$tmp/qst"
									if [ "$(jq -c .subject "$tmp/qst")" = "$(jq -c .subject "$tmp/rst")" ]; then counted "$g"; else bad "$n: step $i: the release names another part than the question's"; fi
								else
									bad "$n: step $i: the question is no receipt written"
								fi
							fi
						fi
					fi
				fi
				;;
			tick)
				nt=$(jq "$s.expect.receipts | length" "$f")
				k=0
				while [ "$k" -lt "$nt" ]; do
					jq "$s.expect.receipts[$k].receipt" "$f" >"$tmp/r"
					receiptcheck "$n: step $i: timeout $k" "$g" "$tmp/r" "$med" "$(jq -r "$s.expect.receipts[$k].receiptId" "$f")"
					k=$((k + 1))
				done
				;;
			close)
				# Every closing and the close receipt, re-verified.
				nt=$(jq "$s.expect.receipts | length" "$f")
				k=0
				while [ "$k" -lt "$nt" ]; do
					jq "$s.expect.receipts[$k].receipt" "$f" >"$tmp/r"
					receiptcheck "$n: step $i: closing $k" "$g" "$tmp/r" "$med" "$(jq -r "$s.expect.receipts[$k].receiptId" "$f")"
					k=$((k + 1))
				done
				jq "$s.expect.close.receipt" "$f" >"$tmp/r"
				receiptcheck "$n: step $i: the close" "$g" "$tmp/r" "$med" "$(jq -r "$s.expect.close.receiptId" "$f")"
				;;
			get)
				if jq -e "$s.expect | has(\"close\")" "$f" >/dev/null; then
					jq "$s.expect.close.receipt" "$f" >"$tmp/r"
					receiptcheck "$n: step $i: the close" "$g" "$tmp/r" "$med" "$(jq -r "$s.expect.close.receiptId" "$f")"
				fi
				if jq -e "$s.expect | has(\"delivery\")" "$f" >/dev/null; then
					jq "$s.expect.delivery" "$f" >"$tmp/d"
					jq .receipt "$tmp/d" >"$tmp/r"
					if receiptcheck "$n: step $i" "$g" "$tmp/r" "$med" "$(jq -r .receiptId "$tmp/d")"; then
						cp "$tmp/statement" "$tmp/st"
						digestcheck "$n: step $i" "$g" "$tmp/d" "$tmp/st"
					fi
				fi
				;;
			esac
			i=$((i + 1))
		done
		for who in $(jq -r '.final.delivered | keys[]' "$f"); do
			nd=$(jq --arg w "$who" '.final.delivered[$w] | length' "$f")
			i=0
			while [ "$i" -lt "$nd" ]; do
				jq --arg w "$who" ".final.delivered[\$w][$i]" "$f" >"$tmp/d"
				jq .receipt "$tmp/d" >"$tmp/r"
				if receiptcheck "$n: a delivery to $who" "$g" "$tmp/r" "$med" "$(jq -r .receiptId "$tmp/d")"; then
					cp "$tmp/statement" "$tmp/st"
					digestcheck "$n: a delivery to $who" "$g" "$tmp/d" "$tmp/st"
				fi
				i=$((i + 1))
			done
		done
		allread "$n" "$f"
		;;
	verify | reconcile)
		# The mediator's reference is its key record's actor, and the record's two signatures are
		# checked before any receipt, as row 0 reads them.
		ref=$(jq -r .mediatorKeys.actor "$f")
		code=$(jq -r '.expect.code // ""' "$f")
		jq .mediatorKeys "$f" >"$tmp/record"
		placed "$n" "$f"
		if [ "$code" = reference ]; then
			refusedrecord "$n" "$g" "$tmp/record"
			underrefused "$n" "$g" "$f" "$ref"
			continue
		fi
		recordcheck "$n" "$g" "$tmp/record"
		mlkeys "$(jq -r '.mediatorKeys["ml-dsa-87"]' "$f")" || bad "$n: the key record's ML-DSA-87 key does not read under openssl"
		nr=$(jq '.receipts | length' "$f")
		upto=$nr
		case "$code" in "" | presented | kept) ;; *) upto=$(jq -r .expect.index "$f") ;; esac
		case "$upto" in "" | *[!0-9]*) bad "$n: the vector expects $code at no index of its list"; continue ;; esac
		: >"$tmp/presented-ids"
		: >"$tmp/chain"
		i=0
		while [ "$i" -lt "$nr" ]; do
			bytesof "$f" ".receipts[$i]" receipt "$tmp/rb"
			# A receipt after the failing one is read for its signatures alone (afterfailing).
			if [ "$i" -gt "$upto" ]; then
				afterfailing "$n" "$i" "$g" "$tmp/rb" "$ref"
				i=$((i + 1))
				continue
			fi
			if ! json "$tmp/rb" >"$tmp/r" 2>/dev/null; then
				[ "$i" -lt "$upto" ] && bad "$n: receipt $i before the failing one is not JSON"
				[ "$i" -eq "$upto" ] && [ "$code" != not-canonical ] && bad "$n: receipt $i is not JSON, and the vector expects $code"
				# Bytes that are not JSON the canonical form refuses, at row 1.
				if [ "$i" -eq "$upto" ] && [ "$code" = not-canonical ]; then
					counted "$g"
					hostile "$n" bytes
				fi
				i=$((i + 1))
				continue
			fi
			if [ "$i" -lt "$upto" ]; then
				if receiptcheck "$n: receipt $i" "$g" "$tmp/r" "$ref"; then
					echo "sha256:$(sha "$tmp/statement")" >>"$tmp/presented-ids"
					if [ "$(jq -r .predicateType "$tmp/statement")" = "$tclose" ]; then
						closecheck "$n: receipt $i" "$g" "$tmp/chain"
					else
						chained "$n: receipt $i" "$g" "$tmp/chain"
					fi
				fi
			else
				case "$code" in
				not-canonical)
					# Row 1: the receipt's bytes, when the vector gives them as text or hex, or else its
					# payload's, shown not canonical from the bytes; and each signature in its form verifies
					# over the payload as it is, so the bytes alone are what is refused.
					what=
					if ! jq -e ".receipts[$i] | has(\"receipt\")" "$f" >/dev/null && noncanonical "$tmp/rb"; then
						what=receipt
					elif b64 "$tmp/r" .payload "$tmp/ncst" && noncanonical "$tmp/ncst"; then
						what=payload
					fi
					if [ -z "$what" ]; then
						bad "$n: receipt $i: neither its bytes nor its payload's are shown not canonical, and the vector expects not-canonical"
					else
						counted "$g"
						entrycontrols "$n: receipt $i" "$g" "$tmp/r" "$ref"
						if eachscheme "$n: receipt $i" "bytes the vector refuses as not canonical"; then hostile "$n" bytes; fi
					fi
					;;
				version)
					# Row 2a: rows 1 and 2 pass, and the statement's predicateType is placket's and of
					# another version; and each signature in its form verifies, one of each scheme, but
					# for a statement of 0.1, whose receipts 0.1 signs with Ed25519 alone: its one entry.
					if b64 "$tmp/r" .payload "$tmp/vst" && iscanonical "$tmp/vst" && [ "$(jq -r .payloadType "$tmp/r")" = "$intoto" ] &&
						jq -e '.predicateType | type == "string" and startswith("https://placket.tech/")
							and . != "https://placket.tech/receipt/0.2" and . != "https://placket.tech/close/0.2"' "$tmp/vst" >/dev/null 2>&1; then
						counted "$g"
						entrycontrols "$n: receipt $i" "$g" "$tmp/r" "$ref"
						if jq -e '.predicateType | endswith("/0.1")' "$tmp/vst" >/dev/null; then
							if [ "$(jq '.signatures | length' "$tmp/r")" = 1 ] && [ "$edcontrols" -eq 1 ]; then
								hostile "$n" version
							else bad "$n: receipt $i: a statement of 0.1 not signed by one Ed25519 signature that verifies"; fi
						elif eachscheme "$n: receipt $i" "a statement the vector refuses for its version"; then hostile "$n" version; fi
					else
						bad "$n: receipt $i: its statement is not shown, in canonical bytes, to be of another version of placket's, and the vector expects version"
					fi
					;;
				mediator)
					# Row 5: rows 1 to 3 pass, both signatures verifying, and the predicate's mediator is
					# not the key record's actor.
					if receiptcheck "$n: receipt $i" "$g" "$tmp/r" "$ref"; then
						if iscanonical "$tmp/statement" && [ "$(jq -r '.predicate.mediator' "$tmp/statement")" != "$ref" ]; then
							counted "$g"
							hostile "$n" mediator
						else bad "$n: receipt $i: its statement names the key record's actor as its mediator, and the vector expects mediator"; fi
					fi
					;;
				statement-type | chain) receiptcheck "$n: receipt $i" "$g" "$tmp/r" "$ref" ;;
				# A receipt refused at row 7 passed row 6, its chain, so its prev is checked too.
				release) receiptcheck "$n: receipt $i" "$g" "$tmp/r" "$ref" && chained "$n: receipt $i" "$g" "$tmp/chain" ;;
				# A receipt refused at row 8 or 9 passed rows 1 to 7; a close is in no chain.
				close | after-close)
					if receiptcheck "$n: receipt $i" "$g" "$tmp/r" "$ref" && [ "$(jq -r .predicateType "$tmp/statement")" != "$tclose" ]; then
						chained "$n: receipt $i" "$g" "$tmp/chain"
					fi
					;;
				signature)
					# A receipt whose form leaves only its signed bytes or its signers to be wrong must
					# have one of its two signatures refused by openssl; any other is refused by the
					# text's rules of form.
					if sound "$tmp/r" "$ref"; then
						cp "$tmp/sound-payload" "$tmp/statement"
						cp "$tmp/sound-sig" "$tmp/rsig"
						pae "$intoto" "$tmp/statement" "$tmp/rpae"
						if ! everify "$tmp/rpae" "$tmp/rsig" "$ref"; then
							counted "$g"
							hostile "$n" openssl
							# The ML-DSA-87 entry is in its form, and, when ml is yes, its signature verifies,
							# so the Ed25519 one is what is refused; but in a vector bothrefused names, whose
							# ML-DSA-87 signature openssl must refuse too.
							mlsound "$tmp/r" "$f" || bad "$n: receipt $i: its ML-DSA-87 entry is not in its form beside the Ed25519 signature the vector refuses"
							case " $bothrefused " in
							*" $n "*)
								if [ "$ml" = yes ] && mlverify "$tmp/rpae" "$tmp/mlsig" "$mlkey"; then
									bad "$n: receipt $i: openssl verifies the ML-DSA-87 signature of a receipt named as refused for both"
								fi
								;;
							*)
								entrycontrols "$n: receipt $i" "$g" "$tmp/r" "$ref" 0
								[ "$ml" = no ] || [ "$mlcontrols" -gt 0 ] || bad "$n: receipt $i: no ML-DSA-87 signature verifies beside the Ed25519 one the vector refuses"
								;;
							esac
						elif ! mlsound "$tmp/r" "$f"; then
							entrycontrols "$n: receipt $i" "$g" "$tmp/r" "$ref"
							formschemes "$n: receipt $i" "$n" "$tmp/r"
							hostile "$n" form
						elif [ "$ml" = yes ]; then
							if mlverify "$tmp/rpae" "$tmp/mlsig" "$mlkey"; then
								bad "$n: receipt $i: openssl verifies both signatures of a receipt the vector refuses"
							else
								counted "$g"
								counted ml-dsa-87
								hostile "$n" openssl
								# The positive control: the signature verifies made as the vector's name
								# says it was.
								mlcontrol "$n" "$tmp/rpae" "$tmp/statement" "$tmp/mlsig" "$mlkey" "$(jq -r '.mediatorKeys["ml-dsa-87"]' "$f")"
								case $? in
								0) counted "$g"; counted ml-dsa-87 ;;
								1) bad "$n: receipt $i: its ML-DSA-87 signature does not verify made as the vector's name says it was" ;;
								3) bad "$n: receipt $i: its name says no way its ML-DSA-87 signature was made: give it a control in mlcontrol" ;;
								esac
							fi
						else
							# An older openssl cannot judge the ML-DSA-87 half: a receipt refused for it
							# alone is neither counted nor failed, but only for a vector named in mlonly.
							case " $mlonly " in
							*" $n "*)
								echo "$n" >>"$tmp/mlonly-seen"
								hostile "$n" not-checked
								;;
							*) bad "$n: receipt $i: openssl verifies a signature the vector refuses" ;;
							esac
						fi
					else
						# Each signature in its form verifies, so the form alone is what is refused.
						entrycontrols "$n: receipt $i" "$g" "$tmp/r" "$ref"
						formschemes "$n: receipt $i" "$n" "$tmp/r"
						hostile "$n" form
					fi
					;;
				payload-type)
					# Row 2: the receipt's payload type is not the receipt payload type. Each signature in
					# its form verifies, and one of each scheme must: over the payload under its own
					# payload type, or, for a receipt whose payload type was changed after it was signed,
					# under the receipt payload type, whichever its first signature verifies under.
					pt=$(jq -r '.payloadType | strings' "$tmp/r")
					if [ "$pt" = "$intoto" ]; then
						bad "$n: receipt $i: its payload type is the receipt's, and the vector expects payload-type"
					else
						if ! { b64 "$tmp/r" .payload "$tmp/ptst" && b64loose "$tmp/r" '.signatures[0].sig' "$tmp/ptsig" &&
							pae "$pt" "$tmp/ptst" "$tmp/ptpae" && everify "$tmp/ptpae" "$tmp/ptsig" "$ref"; }; then
							pt=$intoto
						fi
						entrycontrols "$n: receipt $i" "$g" "$tmp/r" "$ref" "" "$pt"
						eachscheme "$n: receipt $i" "the payload type the vector refuses"
					fi
					;;
				# Any other row: each signature in its form verifies, and one of each scheme must, so no
				# broken signature hides behind the row; the row itself is the text's hand derivation, left to
				# the runner.
				*)
					entrycontrols "$n: receipt $i" "$g" "$tmp/r" "$ref"
					eachscheme "$n: receipt $i" "the $code the vector expects"
					;;
				esac
			fi
			i=$((i + 1))
		done
		# Every receipt a party kept, both its signatures, whatever the vector expects of the
		# reconciliation; and, where it expects nothing to fail, the ids it names as removed and
		# unrecorded.
		if [ "$op" = reconcile ]; then
			for who in $(jq -r '.kept // {} | keys[]' "$f"); do
				nd=$(jq --arg w "$who" '.kept[$w].delivered | length' "$f")
				: >"$tmp/kept-ids"
				i=0
				while [ "$i" -lt "$nd" ]; do
					bytesof "$f" ".kept[\"$who\"].delivered[$i]" receipt "$tmp/rb"
					if json "$tmp/rb" >"$tmp/r" 2>/dev/null; then
						receiptcheck "$n: $who's kept receipt $i" "$g" "$tmp/r" "$ref" && echo "sha256:$(sha "$tmp/statement")" >>"$tmp/kept-ids"
					else bad "$n: $who's kept receipt $i is not JSON"; fi
					i=$((i + 1))
				done
				[ -z "$code" ] || continue
				for id in $(jq -r --arg w "$who" '.expect.removed[] | select(.actor == $w) | .receiptId' "$f"); do
					if grep -qxF "$id" "$tmp/kept-ids"; then counted "$g"; else bad "$n: a removed id that is no kept receipt's of $who"; fi
				done
				for id in $(jq -r --arg w "$who" '.expect.unrecorded[] | select(.actor == $w) | .receiptId' "$f"); do
					if grep -qxF "$id" "$tmp/presented-ids"; then counted "$g"; else bad "$n: an unrecorded id that is no presented receipt's"; fi
				done
			done
		fi
		;;
	esac
done

for v in $formonly; do
	grep -qxF "${v%:*}" "$tmp/formonly-seen" || bad "${v%:*}: named as refused for a form that leaves a scheme without a signature, but no such receipt of it was read"
done
for v in $swappedml; do
	grep -qxF "$v" "$tmp/swappedml-seen" || bad "$v: named as a key record of another ML-DSA-87 key, but no receipt was read under it"
done
for v in $notjson; do
	grep -qxF "$v" "$tmp/notjson-seen" || bad "${v%:*}: receipt ${v##*:}, named by hand as bytes that are not JSON, is not where this check reads it"
done
if [ "$ml" = no ]; then
	for v in $mlonly; do
		grep -qxF "$v" "$tmp/mlonly-seen" || bad "$v: named as refused for its ML-DSA-87 half alone, but its receipt or key record is not a good Ed25519 half beside a sound ML-DSA-87 one"
	done
fi
# Every vector of the hostile set was read above once, and refused by openssl or by the text.
hostiles=$(awk 'NF == 2 { print $2 ".json" }' "$V/hostile.txt" 2>/dev/null)
[ -n "$hostiles" ] || bad "vectors/hostile.txt: no vector of the hostile set to read"
for v in $hostiles; do
	c=$(awk -v v="$v" '$1 == v' "$tmp/hostile" | wc -l | tr -d ' ')
	[ "$c" -eq 1 ] || bad "$v: a vector of the hostile set read $c times, not once"
done
printf '%s\n' $hostiles >"$tmp/hostiles"
# A vector of the class small-order is refused for its key alone: openssl accepts its Ed25519
# signature, and signing-1 refuses the key by its bytes.
for v in $(awk '$1 == "small-order" { print $2 ".json" }' "$V/hostile.txt" 2>/dev/null); do
	awk -v v="$v" '$1 == v && $2 == "signing-1"' "$tmp/hostile" | grep -q . || bad "$v: a vector of the class small-order whose Ed25519 signature openssl does not accept under its small-order key"
done
awk 'FILENAME == ARGV[1] { in_set[$1] = 1; next } $1 in in_set' "$tmp/hostiles" "$tmp/hostile" >"$tmp/hostile-read"
for how in openssl signing-1 form bytes version mediator not-checked; do
	c=$(awk -v h="$how" '$2 == h' "$tmp/hostile-read" | wc -l | tr -d ' ')
	case $how in
	openssl) say "hostile set: $c vectors refused by openssl" ;;
	signing-1) say "hostile set: $c vectors refused for a key signing-1 refuses by its bytes, its other signatures verifying" ;;
	form) say "hostile set: $c vectors refused for a member, signature or key not of its form, its signatures of their form verifying" ;;
	bytes) say "hostile set: $c vectors refused for bytes shown not canonical, its signatures of their form verifying" ;;
	version) say "hostile set: $c vectors refused for a statement of another version, its signatures of their form verifying" ;;
	mediator) say "hostile set: $c vectors refused for a statement naming another mediator, both its signatures verifying" ;;
	not-checked)
		[ "$c" -eq 0 ] || say "hostile set: $c vectors refused for their ML-DSA-87 half alone, not checked by this openssl"
		[ "$ml" = yes ] || say "hostile set: the positive controls of ML-DSA-87 signatures not run by this openssl"
		;;
	esac
done
c=$(grep -cxF ml-dsa-87 "$tmp/counts")
say "ML-DSA-87: $c signatures checked"
[ "$ml" = no ] || [ "$c" -gt 0 ] || { say "FAIL: ML-DSA-87: nothing checked"; failed=1; }
for g in $groups; do
	c=$(grep -cxF "$g" "$tmp/counts")
	say "$g: $c hashes and signatures checked"
	[ "$c" -gt 0 ] || { say "FAIL: $g: nothing checked"; failed=1; }
done
# The prevs and pending ids, of all groups, re-computed as receipt ids above.
say "$(wc -l <"$tmp/prevs" | tr -d ' ') prevs and $(wc -l <"$tmp/pendings" | tr -d ' ') pending ids checked against re-computed receipt ids"
[ -s "$tmp/prevs" ] || { say "FAIL: no prev checked"; failed=1; }
[ -s "$tmp/pendings" ] || { say "FAIL: no pending id checked"; failed=1; }
[ "$failed" -eq 0 ] || die "refused: a hash or signature of the vectors does not hold under openssl (vectors/README.md)"
say ok
