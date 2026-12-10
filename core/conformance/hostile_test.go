package conformance

import (
	"os"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
)

// hostileMembers is the hostile set as this repository publishes it: each class and the vectors it
// holds, in the order vectors/hostile.txt lists them. A vector moved to another class, added or
// removed changes the list and this together, so a reviewer sees both.
var hostileMembers = map[string][]string{
	"stripped": {
		"signatures/receipt-without-its-ml-dsa-signature",
		"signatures/receipt-without-its-ed25519-signature",
		"signatures/receipt-with-no-signature",
		"close/a-close-without-its-ml-dsa-signature",
		"close/a-close-without-its-ed25519-signature",
		"signatures/receipt-under-a-key-record-short-of-a-signature",
		"signatures/receipt-under-a-key-record-without-its-ed25519-signature",
		"signatures/sig-missing",
	},
	"altered": {
		"receipts/an-edited-receipt",
		"receipts/signed-again-by-another-key",
		"receipts/a-keyid-of-another-mediator",
		"receipts/a-receipt-that-names-another-mediator",
		"receipts/a-receipt-of-version-0-1",
		"close/a-close-of-version-0-1",
		"signatures/receipt-ed25519-signature-with-one-bit-flipped",
		"signatures/receipt-ml-dsa-signature-with-one-bit-flipped",
		"close/a-close-with-its-ml-dsa-signature-one-bit-flipped",
		"signatures/receipt-ml-dsa-signature-by-another-key",
		"signatures/receipt-ml-dsa-signature-of-the-payload-alone",
		"signatures/receipt-ml-dsa-signature-under-the-context-of-0-1",
		"signatures/receipt-ml-dsa-signature-with-no-context",
		"signatures/receipt-ml-dsa-signature-by-the-pre-hash-variant",
		"signatures/receipt-signatures-in-the-other-order",
		"signatures/receipt-under-a-key-record-of-another-ml-dsa-key",
		"signatures/edited-after-signing",
		"signatures/envelope-by-another-key",
		"signatures/type-uri-of-the-operation",
	},
	"small-order": {
		"signatures/receipt-under-a-key-record-of-a-small-order-key",
		"signatures/small-order-key",
	},
	"non-canonical": {
		"receipts/payload-bytes-not-canonical",
		"receipts/receipt-bytes-not-canonical",
		"receipts/a-payload-with-a-space-added",
		"receipts/a-payload-with-its-members-reordered",
		"receipts/a-payload-with-seq-written-1-0",
		"close/a-close-payload-with-a-space-added",
		"signatures/receipt-malleated-signature",
		"signatures/malleated-signature",
		"signatures/receipt-ml-dsa-signature-with-a-hint-not-in-its-one-encoding",
		"signatures/receipt-ed25519-signature-in-another-base64-spelling",
		"signatures/receipt-under-a-key-record-of-a-non-canonical-key",
		"signatures/sig-uppercase",
	},
	"malformed": {
		"receipts/a-signature-of-63-bytes",
		"receipts/payload-not-in-base64",
		"receipts/a-member-the-receipt-does-not-list",
		"receipts/an-ed25519-signature-twice",
		"receipts/a-mediator-that-is-not-a-reference",
		"signatures/receipt-with-a-third-signature-not-reserved",
		"signatures/receipt-ml-dsa-signature-of-4626-bytes",
		"signatures/receipt-ml-dsa-keyid-in-uppercase",
		"signatures/receipt-under-a-key-record-of-a-short-ml-dsa-key",
		"signatures/reference-short",
		"signatures/reference-uppercase",
		"signatures/reference-other-prefix",
	},
}

// TestTheHostileSet runs the repository's vectors and reads its hostile list (conformance-vectors-12):
// the list is there, each class holds exactly the vectors hostileMembers names, the run counts each
// class so, and every vector it names is refused, by the verifier, with the code and at the index
// the vector expects.
func TestTheHostileSet(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile(repoVectors + "/hostile.txt")
	if err != nil {
		t.Fatalf("the hostile set: %v", err)
	}
	members := map[string][]string{}
	for _, l := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		class, name, _ := strings.Cut(l, " ")
		members[class] = append(members[class], name)
	}
	if !reflect.DeepEqual(members, hostileMembers) {
		for _, c := range hostileClasses {
			if !reflect.DeepEqual(members[c], hostileMembers[c]) {
				t.Errorf("the hostile set's class %s: %q, want %q", c, members[c], hostileMembers[c])
			}
		}
		if len(members) != len(hostileMembers) {
			t.Errorf("the hostile set: %d classes, want %d", len(members), len(hostileMembers))
		}
	}
	r := Run(os.DirFS(repoSpec), os.DirFS(repoVectors), Default())
	if len(r.Hostile) != len(hostileClasses) {
		t.Fatalf("the hostile set: %d classes, want %d: vectors/hostile.txt is missing or unread", len(r.Hostile), len(hostileClasses))
	}
	var want []Class
	for _, c := range hostileClasses {
		want = append(want, Class{c, len(hostileMembers[c])})
	}
	if !reflect.DeepEqual(r.Hostile, want) {
		t.Errorf("the hostile set's classes: %v, want %v", r.Hostile, want)
	}
	for _, v := range r.Results {
		if !v.Passed() {
			t.Errorf("%s: %s: %s", v.Path, v.Check, v.Reason)
		}
	}
	for _, p := range r.Problems {
		t.Errorf("the run: %s", p)
	}
}

// TestTheHostileListIsExact feeds the list's check each defect it refuses, one list at a time, and
// compares every problem (conformance-vectors-12).
func TestTheHostileListIsExact(t *testing.T) {
	t.Parallel()
	refused := `{"operation":"verify","expect":{"code":"signature","index":0}}`
	vectors := fstest.MapFS{
		"g/stripped.json":    {Data: []byte(refused)},
		"g/altered.json":     {Data: []byte(refused)},
		"g/small.json":       {Data: []byte(`{"operation":"verify-signature","expect":{"valid":false}}`)},
		"g/canonical.json":   {Data: []byte(refused)},
		"g/malformed.json":   {Data: []byte(refused)},
		"g/verifies.json":    {Data: []byte(`{"operation":"verify","expect":{"verified":1}}`)},
		"g/valid.json":       {Data: []byte(`{"operation":"verify-signature","expect":{"valid":true}}`)},
		"g/a-found.json":     {Data: []byte(`{"operation":"found","expect":{"code":"mediator-keys"}}`)},
		"g/no-expect.json":   {Data: []byte(`{"operation":"verify"}`)},
		"g/not-json.json":    {Data: []byte(`{`)},
		"g/code-number.json": {Data: []byte(`{"operation":"verify","expect":{"code":1}}`)},
	}
	found := map[string]bool{}
	for p := range vectors {
		found[p[:len(p)-len(".json")]] = true
	}
	const whole = "stripped g/stripped\naltered g/altered\nsmall-order g/small\nnon-canonical g/canonical\nmalformed g/malformed\n"
	all := []Class{{"stripped", 1}, {"altered", 1}, {"small-order", 1}, {"non-canonical", 1}, {"malformed", 1}}
	for _, c := range []struct {
		list    string
		want    []string
		classes []Class
	}{
		{whole, nil, all},
		{"stripped g/stripped\naltered g/altered\nsmall-order g/small\nnon-canonical g/canonical\nmalformed g/malformed", nil, all},
		{whole + "altered g/verifies\n",
			[]string{`vectors/hostile.txt: line 6: g/verifies is no verify vector that expects a code and no verify-signature vector that expects valid false`}, all},
		{whole + "malformed g/valid\naltered g/a-found\nstripped g/no-expect\naltered g/not-json\nmalformed g/code-number\n",
			[]string{
				`vectors/hostile.txt: line 6: g/valid is no verify vector that expects a code and no verify-signature vector that expects valid false`,
				`vectors/hostile.txt: line 7: g/a-found is no verify vector that expects a code and no verify-signature vector that expects valid false`,
				`vectors/hostile.txt: line 8: g/no-expect is no verify vector that expects a code and no verify-signature vector that expects valid false`,
				`vectors/hostile.txt: line 9: g/not-json is no verify vector that expects a code and no verify-signature vector that expects valid false`,
				`vectors/hostile.txt: line 10: g/code-number is no verify vector that expects a code and no verify-signature vector that expects valid false`,
			}, all},
		{whole + "altered g/stripped\n",
			[]string{`vectors/hostile.txt: line 6: g/stripped is named twice`}, all},
		{whole + "altered g/absent\n",
			[]string{`vectors/hostile.txt: line 6: names g/absent, and there is no vectors/g/absent.json`}, all},
		{"stripped g/stripped\naltered g/altered\nnon-canonical g/canonical\nmalformed g/malformed\n",
			[]string{`vectors/hostile.txt: no vector of the class small-order`},
			[]Class{{"stripped", 1}, {"altered", 1}, {"small-order", 0}, {"non-canonical", 1}, {"malformed", 1}}},
		{whole + "forged g/verifies\n\nstripped  g/stripped\nstripped G/x\nstripped\n",
			[]string{
				`vectors/hostile.txt: line 6: "forged g/verifies" is not a class of the hostile set, a space and a vector's name`,
				`vectors/hostile.txt: line 7: "" is not a class of the hostile set, a space and a vector's name`,
				`vectors/hostile.txt: line 8: "stripped  g/stripped" is not a class of the hostile set, a space and a vector's name`,
				`vectors/hostile.txt: line 9: "stripped G/x" is not a class of the hostile set, a space and a vector's name`,
				`vectors/hostile.txt: line 10: "stripped" is not a class of the hostile set, a space and a vector's name`,
			}, all},
	} {
		v := fstest.MapFS{"hostile.txt": {Data: []byte(c.list)}}
		for k, f := range vectors {
			v[k] = f
		}
		problems, classes, present := checkHostile(v, found)
		if !present {
			t.Fatalf("%q: the list was not read", c.list)
		}
		if !reflect.DeepEqual(problems, c.want) {
			t.Errorf("%q:\n  got  %q\n  want %q", c.list, problems, c.want)
		}
		if !reflect.DeepEqual(classes, c.classes) {
			t.Errorf("%q: classes %v, want %v", c.list, classes, c.classes)
		}
	}
	if problems, classes, present := checkHostile(vectors, found); present || problems != nil || classes != nil {
		t.Errorf("no list: %v %v %v, want nothing read", problems, classes, present)
	}
	unread := fstest.MapFS{"hostile.txt/x": {Data: []byte("stripped g/stripped\n")}}
	problems, classes, present := checkHostile(unread, found)
	if want := []string{"vectors/hostile.txt: is there and does not read"}; !present || !reflect.DeepEqual(problems, want) || classes != nil {
		t.Errorf("a list that does not read: %q %v %v, want %q, no class, read", problems, classes, present, want)
	}
}

// TestARunReportsTheHostileList runs the empty fixture with a hostile list: a list that names a
// vector that is not there fails the run, and its classes are counted in the report's lines; with no
// list the run reads none (conformance-vectors-12).
func TestARunReportsTheHostileList(t *testing.T) {
	t.Parallel()
	spec := tree(t, "testdata/spec-small", tree(t, repoSpec, nil))
	vectors := tree(t, "testdata/empty/vectors", nil)
	vectors["hostile.txt"] = &fstest.MapFile{Data: []byte("stripped g/absent\n")}
	r := run(spec, vectors, Default())
	expect(t, r, false,
		`fail: vectors/hostile.txt: line 1: names g/absent, and there is no vectors/g/absent.json`,
		`fail: vectors/hostile.txt: no vector of the class stripped`,
		`fail: vectors/hostile.txt: no vector of the class altered`,
		`fail: vectors/hostile.txt: no vector of the class small-order`,
		`fail: vectors/hostile.txt: no vector of the class non-canonical`,
		`fail: vectors/hostile.txt: no vector of the class malformed`,
		`open: canonical-1: M1`,
		`open: canonical-1: scenario "members sorted": M1`,
		`open: receipt-6: M2`,
		`open: receipt-6: scenario "a chain that verifies": M2`,
		`hostile: stripped: 0 vectors`,
		`hostile: altered: 0 vectors`,
		`hostile: small-order: 0 vectors`,
		`hostile: non-canonical: 0 vectors`,
		`hostile: malformed: 0 vectors`,
		`0 vectors: 0 passed, 0 failed; 6 other failures; 4 entries open`)
}
