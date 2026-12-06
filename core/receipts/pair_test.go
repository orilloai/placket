package receipts_test

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/orilloai/placket/core/canonical"
	ptesting "github.com/orilloai/placket/core/internal/testing"
	"github.com/orilloai/placket/core/receipts"
	"github.com/orilloai/placket/core/signing"
)

// envelopeOf decodes a receipt's envelope into its members.
func envelopeOf(t testing.TB, r []byte) map[string]any {
	t.Helper()
	var o map[string]any
	if err := json.Unmarshal(r, &o); err != nil {
		t.Fatal(err)
	}
	return o
}

// withEntries writes a receipt again with the signature entries given.
func withEntries(t testing.TB, r []byte, entries ...any) []byte {
	t.Helper()
	o := envelopeOf(t, r)
	o["signatures"] = entries
	return canonicalJSON(t, o)
}

// TestEveryReceiptCarriesBothSignatures builds a receipt and reads its envelope: two entries, the
// Ed25519 one under the mediator's reference and the ML-DSA-87 one under its key id, each over the same
// pre-authentication encoding of the payload, and a statement whose predicate lists both schemes
// (receipt-1, receipt-3, signing-5).
func TestEveryReceiptCarriesBothSignatures(t *testing.T) {
	t.Parallel()
	med := ptesting.Pair(t, "mediator")
	list, _ := chain(t, med, 1)
	o := envelopeOf(t, list[0])
	sigs, _ := o["signatures"].([]any)
	if len(sigs) != 2 {
		t.Fatalf("%d signature entries, want 2", len(sigs))
	}
	ed, ml := sigs[0].(map[string]any), sigs[1].(map[string]any)
	if ed["keyid"] != med.Reference() || ml["keyid"] != med.KeyID() || !strings.HasPrefix(med.KeyID(), "ml-dsa-87:") {
		t.Fatalf("key ids %v and %v", ed["keyid"], ml["keyid"])
	}
	payload := mustPayload(t, list[0])
	edSig, _ := base64.StdEncoding.DecodeString(ed["sig"].(string))
	mlSig, _ := base64.StdEncoding.DecodeString(ml["sig"].(string))
	k, ok := signing.ReadKeys(ptesting.RecordOf(t, med))
	if !ok || !k.VerifyPayload(receipts.PayloadType, payload, edSig, mlSig) {
		t.Fatal("the two signatures do not verify over the same bytes under the key record")
	}
	if !strings.Contains(string(payload), `"algorithms":["ed25519","ml-dsa-87"]`) ||
		!strings.Contains(string(payload), `"predicateType":"https://placket.tech/receipt/0.2"`) {
		t.Fatalf("the signed statement names no algorithms or version: %s", payload)
	}
}

// TestAReceiptShortOfASignatureFails verifies a receipt with either of its two signatures removed,
// broken, by another key or in the other order, and each fails signature; so does a list under a key
// record that names the right Ed25519 key and another ML-DSA-87 key (receipt-6, signing-5).
func TestAReceiptShortOfASignatureFails(t *testing.T) {
	t.Parallel()
	med, other := ptesting.Pair(t, "mediator"), ptesting.Pair(t, "stranger")
	list, _ := chain(t, med, 2)
	record := ptesting.RecordOf(t, med)
	sigs := envelopeOf(t, list[1])["signatures"].([]any)
	otherSigs := envelopeOf(t, withPayloadOf(t, list[1], other))["signatures"].([]any)
	flipped := func(e any) any {
		m := map[string]any{}
		for k, v := range e.(map[string]any) {
			m[k] = v
		}
		b, _ := base64.StdEncoding.DecodeString(m["sig"].(string))
		b[len(b)/2] ^= 1
		m["sig"] = base64.StdEncoding.EncodeToString(b)
		return m
	}
	mlByOther := map[string]any{"keyid": med.KeyID(), "sig": otherSigs[1].(map[string]any)["sig"]}
	for name, r := range map[string][]byte{
		"the Ed25519 signature alone":           withEntries(t, list[1], sigs[0]),
		"the ML-DSA-87 signature alone":         withEntries(t, list[1], sigs[1]),
		"the two in the other order":            withEntries(t, list[1], sigs[1], sigs[0]),
		"a broken ML-DSA-87 signature":          withEntries(t, list[1], sigs[0], flipped(sigs[1])),
		"a broken Ed25519 signature":            withEntries(t, list[1], flipped(sigs[0]), sigs[1]),
		"an ML-DSA-87 signature by another key": withEntries(t, list[1], sigs[0], mlByOther),
		"no signature":                          withEntries(t, list[1]),
	} {
		if _, err := receipts.Verify(record, [][]byte{list[0], r}); !isCode(err, receipts.CodeSignature, 1) {
			t.Errorf("%s: Verify = %v, want signature at 1", name, err)
		}
	}
	// The reserved slot is read for shape only.
	reserved := map[string]any{"keyid": "slh-dsa-shake-256s:00", "sig": base64.StdEncoding.EncodeToString([]byte("later"))}
	if _, err := receipts.Verify(record, [][]byte{list[0], withEntries(t, list[1], sigs[0], sigs[1], reserved)}); err != nil {
		t.Errorf("a receipt with the reserved slot: %v", err)
	}
	notReserved := map[string]any{"keyid": "ed25519-again", "sig": sigs[0].(map[string]any)["sig"]}
	if _, err := receipts.Verify(record, [][]byte{list[0], withEntries(t, list[1], sigs[0], sigs[1], notReserved)}); !isCode(err, receipts.CodeSignature, 1) {
		t.Errorf("a third entry outside the reserved slot: %v, want signature at 1", err)
	}
	// A key record whose ML-DSA-87 key is another's names no key that signed the receipts.
	swapped, err := signing.NewPair(ptesting.Key(t, "mediator"), ptesting.MLDSAKey(t, "stranger"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := receipts.Verify(ptesting.RecordOf(t, swapped), list); !isCode(err, receipts.CodeSignature, 0) {
		t.Errorf("under a key record of another ML-DSA-87 key: %v, want signature at 0", err)
	}
	if _, err := receipts.Verify([]byte(ptesting.Key(t, "mediator").Reference()), list); !isCode(err, receipts.CodeReference, -1) {
		t.Errorf("under the mediator's reference alone: %v, want reference", err)
	}
}

// withPayloadOf signs a receipt's payload again with another pair.
func withPayloadOf(t *testing.T, r []byte, p signing.Pair) []byte {
	t.Helper()
	payload := mustPayload(t, r)
	o := envelopeOf(t, r)
	o["signatures"] = signaturesOver(t, p, payload)
	return canonicalJSON(t, o)
}

// TestAReceiptSignedAgainKeepsItsID verifies a receipt and the same statement signed again with an
// ML-DSA-87 signature of other bytes: both verify, and their ids are equal, since an id is the typed
// hash of the statement alone (receipt-1).
func TestAReceiptSignedAgainKeepsItsID(t *testing.T) {
	t.Parallel()
	med := ptesting.Pair(t, "mediator")
	list, ids := chain(t, med, 1)
	payload := mustPayload(t, list[0])
	sigs := envelopeOf(t, list[0])["signatures"].([]any)
	// A randomized signer gives a second, different, valid signature of the same bytes.
	again := ptesting.HedgedPair(t, "mediator")
	_, ml, err := again.SignPayload(receipts.PayloadType, payload)
	if err != nil {
		t.Fatal(err)
	}
	second := map[string]any{"keyid": med.KeyID(), "sig": base64.StdEncoding.EncodeToString(ml)}
	if second["sig"] == sigs[1].(map[string]any)["sig"] {
		t.Fatal("the second signature is the first")
	}
	resigned := withEntries(t, list[0], sigs[0], second)
	got, err := receipts.Verify(ptesting.RecordOf(t, med), [][]byte{resigned})
	if err != nil || got[0].Statement().ID != ids[0] {
		t.Fatalf("the receipt signed again: %v; id %s, want %s", err, got[0].Statement().ID, ids[0])
	}
	if id, _ := canonical.TypedHash(payload); id != ids[0] {
		t.Fatalf("the id is not the statement's typed hash")
	}
}

// TestAReceiptOfAnotherVersionFailsVersion verifies a receipt and a close of protocol 0.1, and one of
// a later version, each signed by both keys: each fails version at row 2a, before its signatures are
// read, so one signed once fails version too; and Decode refuses each by its version (receipt-12).
func TestAReceiptOfAnotherVersionFailsVersion(t *testing.T) {
	t.Parallel()
	med := ptesting.Pair(t, "mediator")
	list, _ := chain(t, med, 2)
	record := ptesting.RecordOf(t, med)
	for _, pt := range []string{"https://placket.tech/receipt/0.1", "https://placket.tech/close/0.1", "https://placket.tech/receipt/0.3"} {
		var st map[string]any
		if err := json.Unmarshal(mustPayload(t, list[1]), &st); err != nil {
			t.Fatal(err)
		}
		st["predicateType"] = pt
		r, _ := signed(t, med, st)
		if _, err := receipts.Verify(record, [][]byte{list[0], r}); !isCode(err, receipts.CodeVersion, 1) {
			t.Errorf("%s: Verify = %v, want version at 1", pt, err)
		}
		once := withEntries(t, r, envelopeOf(t, r)["signatures"].([]any)[0])
		if _, err := receipts.Verify(record, [][]byte{list[0], once}); !isCode(err, receipts.CodeVersion, 1) {
			t.Errorf("%s signed once: Verify = %v, want version at 1", pt, err)
		}
		if _, err := receipts.Decode(r); !isCode(err, receipts.CodeVersion, 0) {
			t.Errorf("%s: Decode = %v, want version", pt, err)
		}
	}
	// A predicate type outside placket's URIs is not a version; it fails the statement row.
	var st map[string]any
	_ = json.Unmarshal(mustPayload(t, list[0]), &st)
	st["predicateType"] = "https://example.com/receipt/0.1"
	r, _ := signed(t, med, st)
	if _, err := receipts.Verify(record, [][]byte{r}); !isCode(err, receipts.CodeStatementType, 0) {
		t.Errorf("a predicate type outside placket's: %v, want statement-type at 0", err)
	}
}

// TestTheSignedAlgorithmsAreTheTwo verifies a receipt whose signed predicate lists the schemes in
// another order, lists one, or none, each signed by both keys: each fails statement-type (receipt-3).
func TestTheSignedAlgorithmsAreTheTwo(t *testing.T) {
	t.Parallel()
	med := ptesting.Pair(t, "mediator")
	list, _ := chain(t, med, 1)
	for name, algs := range map[string]any{
		"the other order": []any{"ml-dsa-87", "ed25519"},
		"one":             []any{"ed25519"},
		"a third":         []any{"ed25519", "ml-dsa-87", "slh-dsa"},
		"none":            nil,
	} {
		var st map[string]any
		_ = json.Unmarshal(mustPayload(t, list[0]), &st)
		p := st["predicate"].(map[string]any)
		if algs == nil {
			delete(p, "algorithms")
		} else {
			p["algorithms"] = algs
		}
		r, _ := signed(t, med, st)
		if _, err := receipts.Verify(ptesting.RecordOf(t, med), [][]byte{r}); !isCode(err, receipts.CodeStatementType, 0) {
			t.Errorf("%s: %v, want statement-type at 0", name, err)
		}
	}
}

// TestASignerThatFailsWritesNoReceipt builds a receipt and a close with a pair whose ML-DSA-87
// signer fails: each returns signer and no receipt.
func TestASignerThatFailsWritesNoReceipt(t *testing.T) {
	t.Parallel()
	p, err := signing.NewPair(ptesting.Key(t, "mediator"), downSigner{public: ptesting.MLDSAKey(t, "mediator").PublicKey()})
	if err != nil {
		t.Fatal(err)
	}
	from := ptesting.Key(t, "proposer").Reference()
	r, v, err := receipts.Build(receipts.Subject{Name: "note", Digest: strings.Repeat("ab", 32)}, receipts.Predicate{
		Accord: accord, Card: card, Kind: receipts.KindCrossing, From: from, To: from, Seq: 1, At: "2026-11-12T09:00:00Z",
		Envelope: receipts.Envelope{Sender: from, Seq: 1, Hash: mhash}, Verdict: "pass", Reason: "ok",
		By: receipts.By{Decider: receipts.ByTerms},
	}, p)
	if !isCode(err, receipts.CodeSigner, -1) || r != nil || v.Statement().ID != "" {
		t.Fatalf("Build with a failing signer: %v", err)
	}
	r, v, err = receipts.BuildClose(receipts.Close{Accord: accord, Card: card, At: "2026-11-12T09:00:00Z"}, p)
	if _, ok := v.Close(); !isCode(err, receipts.CodeSigner, -1) || r != nil || ok {
		t.Fatalf("BuildClose with a failing signer: %v", err)
	}
}

// downSigner is a key manager that cannot be reached.
type downSigner struct{ public []byte }

func (d downSigner) PublicKey() []byte { return d.public }

func (d downSigner) SignMu([]byte) ([]byte, error) { return nil, errors.New("unreachable") }

// TestNoCallerChangesTheAlgorithms changes the list Algorithms returns: the next call returns the
// two schemes again, and a receipt built and verified after the change still lists them, in their
// order, and verifies (receipt-1, receipt-3).
func TestNoCallerChangesTheAlgorithms(t *testing.T) {
	t.Parallel()
	got := receipts.Algorithms()
	if want := []string{signing.AlgorithmEd25519, signing.AlgorithmMLDSA87}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Algorithms() = %q, want %q", got, want)
	}
	got[0], got[1] = got[1], "slh-dsa"
	if again := receipts.Algorithms(); again[0] != signing.AlgorithmEd25519 || again[1] != signing.AlgorithmMLDSA87 {
		t.Fatalf("a caller's change reached the list: %q", again)
	}
	med := ptesting.Pair(t, "mediator")
	list, _ := chain(t, med, 2)
	var st struct {
		Predicate struct{ Algorithms []string }
	}
	if err := json.Unmarshal(mustPayload(t, list[1]), &st); err != nil ||
		!reflect.DeepEqual(st.Predicate.Algorithms, []string{signing.AlgorithmEd25519, signing.AlgorithmMLDSA87}) {
		t.Fatalf("the predicate's algorithms: %q, %v", st.Predicate.Algorithms, err)
	}
	if _, err := receipts.Verify(ptesting.RecordOf(t, med), list); err != nil {
		t.Fatalf("Verify after the change: %v", err)
	}
}
