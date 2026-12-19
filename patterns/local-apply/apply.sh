#!/bin/sh
# The local applier. It writes a file only with what Placket released to it: the text a person in
# the deciding role accepted, or the version they changed it to. A declined proposal releases
# nothing, so it writes nothing. Copy this file alone to run it for real; pattern.sh runs it on
# invented data. See README.md.
#
#   sh apply.sh LABEL FILE [-]
#
# LABEL names the applier's mediator in the labels config, which placket finds where the caller's
# XDG_CONFIG_HOME, or its default, says; FILE is the file it writes. It sets nothing up. It fetches
# each release with `placket get --label LABEL --keep --json` and handles it, and stops once the queue
# is empty. With `-` it fetches nothing and handles the one delivery on standard input, as `placket
# get --json` printed it: placket checks none of that input, so give it only a line of the applier's
# own kept.jsonl (README.md, "When it stops").
#
# It writes each release's text to FILE in place of what FILE held, through a new file beside it,
# mode 0600, renamed over it, and prints `applied accepted FILE` or `applied changed FILE`; or it
# prints `refused <reason>` and writes nothing. It never tries a refused release again. The reasons,
# in the order it checks them:
#   body         the delivery is not a text of kind proposal or changed-version;
#   unwitnessed  it carries no answer call, or the call is not an accept of a proposal or a change of
#                a changed version, or its from is not a key the founding set's bindings give the
#                deciding role;
#   applied      its receipt id is in applied.jsonl, beside this file.
# Where FILE cannot be written, the applier stops instead, exit 1, with a line on standard error that
# says what to do (README.md, "When it stops"), so that the release is not lost with the queue after it.
set -eu

role=decider # CHANGE: the role whose answer releases a proposal, as your Accord's terms name it
forever=no   # CHANGE: yes, to wait for releases until interrupted; no stops once the queue is empty

[ $# -eq 2 ] || { [ $# -eq 3 ] && [ "$3" = - ]; } || { echo "usage: sh apply.sh LABEL FILE [-]" >&2; exit 2; }
label=$1 file=$2 one=${3:-}

here=$(cd "$(dirname "$0")" && pwd)
applied=$here/applied.jsonl
tmp=$(mktemp -d "${TMPDIR:-/tmp}/apply.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' INT TERM
touch "$applied"

# The keys the founding set's bindings give the deciding role. The terms that name the role are
# sealed; the bindings are in the clear.
founding=$(placket mediators --json | jq -r --arg l "$label" '.mediators[] | select(.label == $l) | .founding')
[ -n "$founding" ] || { echo "apply: the labels config has no mediator labelled $label" >&2; exit 2; }
jq -c --arg role "$role" '[.bindings[] | select(.roles | index($role)) | .actor]' "$founding" >"$tmp/deciders.json"

# stop TEXT: the applier stops, for a person to do what TEXT says.
stop() {
	echo "apply: $1" >&2
	exit 1
}

# check: for the one delivery in $tmp/d.json, the first check it fails, or the answer's action,
# accepted or changed; then its receipt id, or - for a delivery refused. placket get has refused a
# delivery whose answer call is not the one its receipt names; the call's signature rests on the
# mediator (README.md, "What it claims").
check() {
	jq -r -s --slurpfile keys "$tmp/deciders.json" --rawfile done "$applied" 'def holds(f): (try f catch false) == true;
		if length != 1 then "body -" else
		.[0].delivery as $d
		| (if holds(($d.kind == "proposal" or $d.kind == "changed-version") and ($d.text | type == "string")
				and ($d.receiptId | test("^sha256:[0-9a-f]{64}$"))) | not then "body"
			elif holds(($d.answer.from as $f | $keys[0] | any(.[]; . == $f))
				and (($d.kind == "proposal" and $d.answer.action == "accepted") or ($d.kind == "changed-version" and $d.answer.action == "changed"))) | not
				then "unwitnessed"
			elif ("\"" + $d.receiptId + "\"") as $id | $done | split("\n") | any(.[]; . == $id) then "applied"
			else $d.answer.action end) as $verdict
		| "\($verdict) \(if $verdict == "accepted" or $verdict == "changed" then $d.receiptId else "-" end)" end' "$tmp/d.json" 2>/dev/null ||
		echo "body -"
}

# apply: handles the one delivery in $tmp/d.json.
apply() {
	read -r verdict id <<-EOF
		$(check)
	EOF
	case $verdict in
	accepted | changed) ;;
	*) echo "refused $verdict"; return ;;
	esac
	# mktemp makes the file beside FILE under a name nobody can guess, and fails if anything is there.
	# The text is written there first, so a FILE that cannot be written leaves nothing recorded.
	part=$(mktemp "$file.XXXXXX" 2>/dev/null) && jq -j '.delivery.text' "$tmp/d.json" >"$part" 2>/dev/null || {
		[ -z "${part:-}" ] || rm -f "$part"
		stop "$file could not be written, and nothing was: once it can be, pipe this release again from kept.jsonl"
	}
	# Kept before the rename, so a release piped again, or a crash after the rename, never writes
	# its text a second time over a later one.
	printf '"%s"\n' "$id" >>"$applied"
	sync
	mv "$part" "$file" 2>/dev/null || {
		rm -f "$part"
		stop "$file could not be replaced, and its receipt id is in applied.jsonl: once it can be, take the id out of applied.jsonl and pipe this release again from kept.jsonl"
	}
	echo "applied $verdict $file"
}

if [ "$one" = - ]; then
	cat >"$tmp/d.json"
	apply
	exit 0
fi
wait=0
[ "$forever" != yes ] || wait=5
while :; do
	rc=0
	placket get --label "$label" --keep --wait "$wait" --json >"$tmp/d.json" 2>"$tmp/get.err" || rc=$?
	[ "$rc" -eq 0 ] || { echo "apply: placket get exited $rc: $(tail -n 1 "$tmp/get.err")" >&2; exit 1; }
	case $(jq -r 'if has("delivery") then "delivery" elif has("close") then "close" else "none" end' "$tmp/d.json") in
	delivery) apply ;;
	close) echo "apply: the Accord is closed" >&2; exit 0 ;;
	*) [ "$forever" = yes ] || exit 0 ;;
	esac
done
