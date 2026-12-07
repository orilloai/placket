#!/bin/sh
# The README's Go program runs: built in a module of its own against the core in this tree, and fed a
# receipts vector's reference and receipts, it prints exactly the number the vector expects to
# verify, and exits 0. It refuses a changed signature by naming the receipt, and an input the
# canonical form refuses, such as a repeated name or a second value. The README's Go section gives
# the go get line of the core at the tag the root's go.mod requires, the one a release ships with,
# or, while go.mod replaces the core between releases, at the clone's newest core tag, and says what
# the core's packages promise.
set -u

root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' INT TERM
failed=0

fail() {
	echo "FAIL $1"
	[ -f "$tmp/out" ] && sed 's/^/    | /' "$tmp/out"
	failed=1
}

# The section from its heading to the next one of its level.
awk '/^## / { on = ($0 == "## Use the core from Go") } on' "$root/README.md" >"$tmp/section.md"
if [ ! -s "$tmp/section.md" ]; then
	echo "FAIL README.md has no section '## Use the core from Go'"
	exit 1
fi
# required_core <go.mod>: the version of the core the file requires, as Go reads it: a require line
# alone or in a block, comments aside.
required_core() {
	(cd "$tmp" && GOWORK=off GOTOOLCHAIN=local go mod edit -json "$1") 2>"$tmp/out" |
		jq -r '[.Require[]? | select(.Path == "github.com/orilloai/placket/core") | .Version] | if length == 1 then .[0] else "" end'
}
# Go reads the core's requirement in a require block, beside other modules and comments, as well as
# on a require line of its own.
printf 'module github.com/orilloai/placket\n\ngo 1.27\n\nrequire (\n\t// The core, at its tag.\n\tgithub.com/orilloai/placket/core v0.9.8 // the release'"'"'s\n\texample.com/other v1.0.0\n)\n' >"$tmp/block.mod"
if [ "$(required_core "$tmp/block.mod")" = v0.9.8 ]; then
	echo "ok   the core's requirement is read from a require block"
else
	fail "the core's requirement in a require block, want v0.9.8"
fi
rm -f "$tmp/out"
# replaces_core <go.mod>: true when the file replaces the core, as Go reads it.
replaces_core() {
	(cd "$tmp" && GOWORK=off GOTOOLCHAIN=local go mod edit -json "$1") 2>"$tmp/out" |
		jq -r '[.Replace[]? | select(.Old.Path == "github.com/orilloai/placket/core")] | length > 0'
}
# readme_core <go.mod> <clone>: the core's version the README's go get line names. Between releases
# the root may require the core at v0.0.0 replaced with ./core, which no Go user outside placket can
# get; the line then names the clone's newest tag core/vX.Y.Z. Otherwise it names the version go.mod
# requires.
readme_core() {
	if [ "$(replaces_core "$1")" = true ]; then
		git -C "$2" tag -l 'core/v*' --sort=-v:refname | sed -n '1s|^core/||p'
	else
		required_core "$1"
	fi
}
# has_line <section> <version>: the section holds the go get line of the core at the version as a
# line of its own, exactly, so a version that only begins with it is not taken for it.
has_line() {
	grep -qxF "go get github.com/orilloai/placket/core@$2" "$1"
}
# With the core replaced, the line names the clone's newest core tag, not v0.0.0 and not a release
# tag of the root.
git init -q "$tmp/clone" && git -C "$tmp/clone" -c user.name=t -c user.email=t@example.com commit -q --allow-empty --no-gpg-sign -m t &&
	for t in core/v0.1.0 core/v0.1.1 core/v0.1.10 v0.2.0; do git -C "$tmp/clone" tag "$t"; done
printf 'module github.com/orilloai/placket\n\ngo 1.27\n\nrequire github.com/orilloai/placket/core v0.0.0\n\nreplace github.com/orilloai/placket/core => ./core\n' >"$tmp/replaced.mod"
printf 'go get github.com/orilloai/placket/core@v0.1.10\n' >"$tmp/tagged.md"
printf 'go get github.com/orilloai/placket/core@v0.0.0\n' >"$tmp/untagged.md"
got=$(readme_core "$tmp/replaced.mod" "$tmp/clone")
if [ "$got" = v0.1.10 ] && has_line "$tmp/tagged.md" "$got" && ! has_line "$tmp/untagged.md" "$got"; then
	echo "ok   with the core replaced, the go get line names the newest core tag, and v0.0.0 is refused"
else
	fail "with the core replaced, want the newest core tag v0.1.10, got '$got'"
fi
rm -f "$tmp/out"
core=$(required_core "$root/go.mod")
if [ -z "$core" ]; then
	echo "FAIL go.mod does not require github.com/orilloai/placket/core once"
	sed 's/^/    | /' "$tmp/out"
	exit 1
fi
tag=$(readme_core "$root/go.mod" "$root")
if [ -z "$tag" ]; then
	fail "go.mod replaces the core and the clone has no tag core/vX.Y.Z for the go get line"
elif has_line "$tmp/section.md" "$tag"; then
	echo "ok   the Go section has the line: go get github.com/orilloai/placket/core@$tag"
else
	fail "the Go section has no line exactly: go get github.com/orilloai/placket/core@$tag"
fi
for want in '0.x, may change' 'internal/'; do
	if grep -qF "$want" "$tmp/section.md"; then
		echo "ok   the Go section says: $want"
	else
		fail "the Go section does not say: $want"
	fi
done

# The section's one go block, as a main package.
mkdir "$tmp/example"
awk '/^```go$/ { n++; on = 1; next } /^```$/ { on = 0 } on && n == 1' "$tmp/section.md" >"$tmp/example/main.go"
if [ "$(grep -c '^```go$' "$tmp/section.md")" -ne 1 ] || [ ! -s "$tmp/example/main.go" ]; then
	echo "FAIL the Go section does not hold exactly one go block"
	exit 1
fi
printf 'module example.com/verify\n\ngo 1.27\n\nrequire github.com/orilloai/placket/core %s\n\nreplace github.com/orilloai/placket/core => %s/core\n' "$core" "$root" >"$tmp/example/go.mod"
if ! (cd "$tmp/example" && GOWORK=off GOFLAGS=-mod=mod GOPROXY=off go build -o "$tmp/verify" .) >"$tmp/out" 2>&1; then
	echo "FAIL the README's Go program does not build against the core in this tree"
	sed 's/^/    | /' "$tmp/out"
	exit 1
fi

vector=$root/vectors/receipts/a-chain-verifies.json
want="verified: $(jq -r '.expect.verified' "$vector")"
"$tmp/verify" <"$vector" >"$tmp/out" 2>&1
rc=$?
if [ "$rc" -eq 0 ] && [ "$(cat "$tmp/out")" = "$want" ] && [ "$want" = "verified: 3" ]; then
	echo "ok   the README's Go program verifies the vector's receipts and prints '$want'"
else
	echo "exit $rc" >>"$tmp/out"
	fail "the README's Go program on $vector, want exactly '$want' and exit 0"
fi

# refused NAME FILE WANT: the program, fed FILE, prints exactly WANT on standard error, nothing on
# standard output, and exits 1.
refused() {
	"$tmp/verify" <"$2" >"$tmp/stdout" 2>"$tmp/stderr"
	rc=$?
	if [ "$rc" -eq 1 ] && [ ! -s "$tmp/stdout" ] && [ "$(cat "$tmp/stderr")" = "$3" ]; then
		echo "ok   the README's Go program refuses $1: $3"
	else
		{ cat "$tmp/stdout" "$tmp/stderr"; echo "exit $rc"; } >"$tmp/out"
		fail "the README's Go program on $1, want exactly '$3' on standard error and exit 1"
	fi
}

# A receipt changed by one character of its signature does not verify, and the first receipt that
# fails is named.
jq '.receipts[1].receipt.signatures[0].sig |= (if startswith("A") then "B" else "A" end + .[1:])' "$vector" >"$tmp/broken.json"
refused 'a receipt whose signature was changed' "$tmp/broken.json" 'not verified: receipts: signature at index 1'

# The vector on one line, and its length: a name repeated after its last member, or bytes after it,
# is refused at that offset.
jq -c . "$vector" | tr -d '\n' >"$tmp/line.json"
end=$(wc -c <"$tmp/line.json" | tr -d ' ')
sed 's/}$/,"receipts":[]}/' "$tmp/line.json" >"$tmp/repeated.json"
refused 'a repeated member name' "$tmp/repeated.json" "error input: canonical: duplicate-key at offset $end"
{ cat "$tmp/line.json"; printf '{}'; } >"$tmp/trailing.json"
refused 'a second JSON value after the object' "$tmp/trailing.json" "error input: canonical: invalid-json at offset $end"

# A name that differs only in case is another member, which the program does not read.
sed 's/}$/,"Receipts":[]}/' "$tmp/line.json" >"$tmp/case.json"
"$tmp/verify" <"$tmp/case.json" >"$tmp/out" 2>&1
rc=$?
if [ "$rc" -eq 0 ] && [ "$(cat "$tmp/out")" = "$want" ]; then
	echo "ok   the README's Go program reads members by their exact names"
else
	echo "exit $rc" >>"$tmp/out"
	fail "the README's Go program with a member 'Receipts' added, want exactly '$want' and exit 0"
fi

exit $failed
