#!/bin/sh
# The independent check of the vectors (vectors-independent): with openssl and shell tools alone,
# and no placket code, re-compute every hash and Ed25519 signature the vectors carry that a correct
# implementation must produce, and check each against the vector.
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
#   give, resolve, tick or close step or of a fetch after a close, a resolve step's release included,
#   and every
#   receipt a verify or reconcile vector expects to pass that row: its Ed25519 signature, the first
#   of its two (signing-5). A receipt expected to fail signature whose form is sound, so that only its
#   signed bytes or its signer can be wrong, must be refused by openssl, unless the vector is one this
#   check names by hand as refused for its ML-DSA-87 half alone, and that half is sound in form. The
#   ML-DSA-87 signatures, the receipts' and the key records', need an OpenSSL that verifies
#   ML-DSA-87 (3.5 or later) and are not recomputed here yet.
#   Every other refusal rests on the text's hand derivation, and is not counted.
#
# A preimage the vector holds as hex is used as it is. One it does not is rebuilt with jq, and then
# proved canonical before it is hashed or verified: printable ASCII with no backslash, so that no
# string needs an escape and names sort the same by byte and by UTF-16 code unit; no token but the
# three literals and plain integers in the safe range; jq's sorted, compact output. A preimage that
# cannot be proved so fails the check; nothing is skipped silently. It prints the openssl version and
# a count per group, and fails when the tool is not OpenSSL 3.0 or later, when any group of the
# vectors' README has a count of 0, or when one item fails. The tools it needs are named in
# vectors/README.md.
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

say() { echo "independent: $*"; }
die() { say "$*"; exit 1; }
bad() { say "FAIL: $*"; failed=1; }
counted() { echo "$1" >>"$tmp/counts"; }

for tool in openssl jq basenc od base64 cmp sed grep awk tr wc; do
	command -v "$tool" >/dev/null 2>&1 || die "$tool: not found; this check needs it (vectors/README.md)"
done
version=$(openssl version 2>/dev/null)
say "$version"
case "$version" in
OpenSSL\ [3-9].* | OpenSSL\ [1-9][0-9].*) ;;
*) die "openssl is not OpenSSL 3.0 or later: $version" ;;
esac

ext=https://placket.tech/crossing/0.2
intoto=application/vnd.in-toto+json
tdecl=https://placket.tech/declaration/0.2
tbind=https://placket.tech/binding/0.2
tenv=https://placket.tech/envelope/0.2
tanswer=https://placket.tech/answer/0.2
tclose=https://placket.tech/close/0.2
tacc=https://placket.tech/acceptance/0.2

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
# id is the SHA-256 of its payload's bytes, and its signature verifies over the pre-authentication
# encoding of its payload type and payload, both in base64 as b64 reads it. Leaves the statement in
# $tmp/statement.
receiptcheck() {
	b64 "$3" .payload "$tmp/statement" || { bad "$1: the payload is not in base64 as b64 reads it"; return 1; }
	if [ -n "${5:-}" ]; then
		if [ "sha256:$(sha "$tmp/statement")" = "$5" ]; then counted "$2"; else bad "$1: the receipt id is not the SHA-256 of the statement"; fi
	fi
	[ "$(jq -r '.signatures[0].keyid' "$3")" = "$4" ] || { bad "$1: the keyid is not the mediator's"; return 1; }
	b64 "$3" '.signatures[0].sig' "$tmp/rsig" || { bad "$1: the Ed25519 signature is not in base64 as b64 reads it"; return 1; }
	pae "$(jq -r '.payloadType' "$3")" "$tmp/statement" "$tmp/rpae"
	if everify "$tmp/rpae" "$tmp/rsig" "$4"; then counted "$2"; else bad "$1: the receipt's signature does not verify under openssl"; return 1; fi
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
# to be wrong: exactly its three members, two signature entries, the first naming the mediator, a
# payload and a first signature of 64 bytes, both in base64 as b64 reads it.
sound() {
	jq -e --arg r "$2" '(keys == ["payload","payloadType","signatures"]) and (.payloadType == "application/vnd.in-toto+json")
		and (.signatures | length == 2) and (.signatures[0] | keys == ["keyid","sig"]) and .signatures[0].keyid == $r
		and (.payload | type == "string") and (.signatures[0].sig | type == "string")' "$1" >/dev/null 2>&1 || return 1
	b64 "$1" .payload "$tmp/sound-payload" || return 1
	b64 "$1" '.signatures[0].sig' "$tmp/sound-sig" || return 1
	[ "$(wc -c <"$tmp/sound-sig" | tr -d ' ')" = 64 ]
}

# The verify vectors whose receipt is refused for its ML-DSA-87 signature alone, named by hand from the
# text: each holds the mediator's good Ed25519 signature beside an ML-DSA-87 one made by another key,
# over the payload alone, under 0.1's context or under none. Only these may hold a good Ed25519 half
# under the code signature, and each must.
mlonly="signatures/receipt-ml-dsa-signature-by-another-key.json signatures/receipt-ml-dsa-signature-of-the-payload-alone.json"
mlonly="$mlonly signatures/receipt-ml-dsa-signature-under-the-context-of-0-1.json signatures/receipt-ml-dsa-signature-with-no-context.json"
: >"$tmp/mlonly-seen"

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
for f in "$V"/*/*.json; do
	[ "${f##*/}" = coverage.json ] && continue
	[ "$(jq -r .operation "$f")" = found ] || continue
	jq -e '.expect | has("accord")' "$f" >/dev/null || continue
	g=$(basename "$(dirname "$f")")
	n=${f#"$V/"}
	jq -e 'has("inputHex")' "$f" >/dev/null || { bad "$n: an accepted set not given as inputHex"; continue; }
	jq -r .inputHex "$f" | hex2bin >"$tmp/set"
	a=sha256:$(sha "$tmp/set")
	if [ "$a" = "$(jq -r .expect.accord "$f")" ]; then counted "$g"; echo "$a" >>"$tmp/accords"; else bad "$n: the Accord id"; fi
	if rebuilt "$n: the card" '.card' "$tmp/set" "$tmp/card"; then
		if [ "sha256:$(sha "$tmp/card")" = "$(jq -r .expect.card "$f")" ]; then counted "$g"; else bad "$n: the card hash"; fi
	fi
	sealcheck "$n" "$g" "$f" "$tmp/set"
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
		[ "$(jq -r .expect.valid "$f")" = true ] || continue
		bytesof "$f" '.' input "$tmp/in"
		jq . "$tmp/in" >"$tmp/obj" 2>/dev/null || { bad "$n: the input is not JSON"; continue; }
		sigcheck "$n" "$g" "$tmp/obj" "$(jq -r .typeUri "$f")" "$(jq -r .reference "$f")"
		;;
	view)
		# The view's typed hash, Accord and salt, the seals of the set's openings, and the acceptance of
		# a found vector of the same Accord by the viewer.
		jq -e '.expect | has("view")' "$f" >/dev/null || continue
		jq -r .inputHex "$f" | hex2bin >"$tmp/set"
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
		# Every receipt, under the founding set's mediator, and, where the receipts conform, every
		# answer call given, under the answer type URI by its from.
		med=$(jq -r .founding.mediator.actor "$f")
		nr=$(jq '.receipts | length' "$f")
		i=0
		while [ "$i" -lt "$nr" ]; do
			jq ".receipts[$i].receipt" "$f" >"$tmp/r"
			receiptcheck "$n: receipt $i" "$g" "$tmp/r" "$med"
			i=$((i + 1))
		done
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
		rebuilt "$n: the founding set" '.founding' "$f" "$tmp/set" || continue
		accord=sha256:$(sha "$tmp/set")
		if grep -qxF "$accord" "$tmp/accords"; then counted "$g"; else bad "$n: the founding set is no accepted found vector's"; fi
		rebuilt "$n: the card" '.card' "$tmp/set" "$tmp/card" || continue
		card=sha256:$(sha "$tmp/card")
		med=$(refof "$(jq -r '.keys[.mediator]' "$f")")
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
			case "$(jq -r "$s.op" "$f")" in
			give)
				if jq -e "$s.expect | has(\"receipt\")" "$f" >/dev/null; then
					jq -e "$s | has(\"messageHex\") and has(\"envelopeHex\")" "$f" >/dev/null ||
						{ bad "$n: step $i: an accepted give not given as messageHex and envelopeHex"; i=$((i + 1)); continue; }
					jq -r "$s.messageHex" "$f" | hex2bin >"$tmp/m"
					jq -r "$s.envelopeHex" "$f" | hex2bin >"$tmp/e"
					mh=sha256:$(sha "$tmp/m")
					jq . "$tmp/e" >"$tmp/env"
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
						jq . "$tmp/call" >"$tmp/callj"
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
		;;
	verify | reconcile)
		# The mediator's reference is its key record's actor; the record's two signatures, and each
		# receipt's ML-DSA-87 one, need an OpenSSL that verifies ML-DSA-87, which this check does not ask
		# for yet: it recomputes the Ed25519 half.
		ref=$(jq -r .mediatorKeys.actor "$f")
		code=$(jq -r '.expect.code // ""' "$f")
		[ "$code" = reference ] && continue
		nr=$(jq '.receipts | length' "$f")
		upto=$nr
		case "$code" in "" | presented | kept) ;; *) upto=$(jq -r .expect.index "$f") ;; esac
		: >"$tmp/presented-ids"
		: >"$tmp/chain"
		i=0
		while [ "$i" -le "$upto" ] && [ "$i" -lt "$nr" ]; do
			bytesof "$f" ".receipts[$i]" receipt "$tmp/rb"
			if ! jq . "$tmp/rb" >"$tmp/r" 2>/dev/null; then
				[ "$i" -lt "$upto" ] && bad "$n: receipt $i before the failing one is not JSON"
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
				statement-type | mediator | chain) receiptcheck "$n: receipt $i" "$g" "$tmp/r" "$ref" ;;
				# A receipt refused at row 7 passed row 6, its chain, so its prev is checked too.
				release) receiptcheck "$n: receipt $i" "$g" "$tmp/r" "$ref" && chained "$n: receipt $i" "$g" "$tmp/chain" ;;
				# A receipt refused at row 8 or 9 passed rows 1 to 7; a close is in no chain.
				close | after-close)
					if receiptcheck "$n: receipt $i" "$g" "$tmp/r" "$ref" && [ "$(jq -r .predicateType "$tmp/statement")" != "$tclose" ]; then
						chained "$n: receipt $i" "$g" "$tmp/chain"
					fi
					;;
				signature)
					if sound "$tmp/r" "$ref"; then
						cp "$tmp/sound-payload" "$tmp/statement"
						cp "$tmp/sound-sig" "$tmp/rsig"
						pae "$intoto" "$tmp/statement" "$tmp/rpae"
						# A receipt refused for its ML-DSA-87 half alone has a good Ed25519 half: OpenSSL 3.0
						# cannot judge the other half, so it is neither counted nor failed, but only for a
						# vector named in mlonly whose ML-DSA-87 entry is sound in form (mlsound). Any
						# other good Ed25519 half fails the check.
						if everify "$tmp/rpae" "$tmp/rsig" "$ref"; then
							case " $mlonly " in
							*" $n "*) if mlsound "$tmp/r" "$f"; then echo "$n" >>"$tmp/mlonly-seen"; else bad "$n: receipt $i: its ML-DSA-87 entry is not the mediator's key's in form"; fi ;;
							*) bad "$n: receipt $i: openssl verifies a signature the vector refuses" ;;
							esac
						else counted "$g"; fi
					fi
					;;
				esac
			fi
			i=$((i + 1))
		done
		if [ "$op" = reconcile ] && [ -z "$code" ]; then
			for who in $(jq -r '.kept | keys[]' "$f"); do
				nd=$(jq --arg w "$who" '.kept[$w].delivered | length' "$f")
				: >"$tmp/kept-ids"
				i=0
				while [ "$i" -lt "$nd" ]; do
					bytesof "$f" ".kept[\"$who\"].delivered[$i]" receipt "$tmp/rb"
					jq . "$tmp/rb" >"$tmp/r"
					receiptcheck "$n: $who's kept receipt $i" "$g" "$tmp/r" "$ref" && echo "sha256:$(sha "$tmp/statement")" >>"$tmp/kept-ids"
					i=$((i + 1))
				done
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

for v in $mlonly; do
	grep -qxF "$v" "$tmp/mlonly-seen" || bad "$v: named as refused for its ML-DSA-87 half alone, but its receipt is not a good Ed25519 half beside a sound ML-DSA-87 entry"
done
for g in $groups; do
	c=$(grep -cxF "$g" "$tmp/counts")
	say "$g: $c hashes and signatures checked"
	[ "$c" -gt 0 ] || { say "FAIL: $g: nothing checked"; failed=1; }
done
# The prevs and pending ids, of all groups, re-computed as receipt ids above.
say "$(wc -l <"$tmp/prevs" | tr -d ' ') prevs and $(wc -l <"$tmp/pendings" | tr -d ' ') pending ids checked against re-computed receipt ids"
[ -s "$tmp/prevs" ] || { say "FAIL: no prev checked"; failed=1; }
[ -s "$tmp/pendings" ] || { say "FAIL: no pending id checked"; failed=1; }
if [ "$failed" -ne 0 ]; then say "refused: a hash or signature of the vectors does not hold under openssl (vectors/README.md)"; exit 1; fi
say ok
