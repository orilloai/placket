package client_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orilloai/placket/adapters/client"
	"github.com/orilloai/placket/adapters/keyfile"
	"github.com/orilloai/placket/core/answer"
	"github.com/orilloai/placket/core/receipts"
	"github.com/orilloai/placket/core/signing"
)

// updateExamples signs the delivery examples again, under the pair of exampleSeed, from their
// bodies, in place of checking them.
var updateExamples = flag.Bool("update-examples", false, "sign spec/schema/testdata/delivery/accepted/ again")

// The delivery examples of the schema, and the seed of the fixed test pair their receipts are signed
// under, a pair of these examples alone: the Ed25519 key of the seed and the ML-DSA-87 key a key
// file of the seed derives from it (signing-5).
const (
	examplesDir = "../../spec/schema/testdata/delivery/accepted"
	exampleSeed = "6578616d706c657320617265207369676e656420756e64657220746869732031"
)

// TestDeliveryExamplesMatchTheirBodies reads each accepted delivery example as a receiver would:
// its receipt is the current predicate type's, signed under the examples' pair, its id is the
// receipt's (receipt-1), it names the delivery's kind and its body by the salted digest crossing-3
// defines, and its by names the answer call inside the delivery when one is there.
func TestDeliveryExamplesMatchTheirBodies(t *testing.T) {
	key := examplePair(t)
	record, err := key.Record()
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(examplesDir, "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no delivery examples in %s: %v", examplesDir, err)
	}
	for _, f := range files {
		t.Run(filepath.Base(f), func(t *testing.T) {
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			var d client.Delivery
			if err := json.Unmarshal(b, &d); err != nil {
				t.Fatal(err)
			}
			if *updateExamples {
				b = signExample(t, b, d, key)
				if err := os.WriteFile(f, b, 0o644); err != nil {
					t.Fatal(err)
				}
				if err := json.Unmarshal(b, &d); err != nil {
					t.Fatal(err)
				}
			}
			checkExample(t, d, record)
		})
	}
}

// examplePair is the pair of the examples' seed, as a key file of the seed holds it.
func examplePair(t *testing.T) signing.Pair {
	t.Helper()
	p, err := keyfile.ParsePair([]byte(exampleSeed + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func checkExample(t *testing.T, d client.Delivery, mediator []byte) {
	t.Helper()
	var env struct{ Payload string }
	if err := json.Unmarshal(d.Receipt, &env); err != nil {
		t.Fatal(err)
	}
	payload, err := base64.StdEncoding.DecodeString(env.Payload)
	if err != nil {
		t.Fatal(err)
	}
	var statement struct {
		PredicateType string `json:"predicateType"`
	}
	if err := json.Unmarshal(payload, &statement); err != nil {
		t.Fatal(err)
	}
	if statement.PredicateType != "https://placket.tech/receipt/0.2" {
		t.Fatalf("predicate type %q, want https://placket.tech/receipt/0.2", statement.PredicateType)
	}
	if _, err := receipts.VerifySubset(mediator, [][]byte{d.Receipt}); err != nil {
		t.Fatalf("the receipt does not verify under the examples' key record: %v", err)
	}
	st, err := receipts.Decode(d.Receipt)
	if err != nil {
		t.Fatal(err)
	}
	salt, ok := client.SaltBytes(d.Salt)
	if !ok {
		t.Fatalf("salt %q is not %d bytes of hex", d.Salt, 32)
	}
	if !d.OneBody() {
		t.Fatal("the example holds other than one body")
	}
	if got, want := st.Subject.Digest, receipts.Digest(salt, d.Bytes()); got != want {
		t.Fatalf("the receipt names digest %s, but the body's salted digest is %s", got, want)
	}
	if st.ID != d.ReceiptID {
		t.Fatalf("receiptId %s, but the receipt's id is %s", d.ReceiptID, st.ID)
	}
	if st.Subject.Name != d.Kind {
		t.Fatalf("the receipt names kind %q, the delivery %q", st.Subject.Name, d.Kind)
	}
	if len(d.Answer) > 0 && (st.Predicate.By.Decider != receipts.ByAnswer || st.Predicate.By.Answer != answer.ID(d.Answer)) {
		t.Fatalf("the receipt's by is %+v, not the answer call inside the delivery, %s", st.Predicate.By, answer.ID(d.Answer))
	}
}

// signExample returns the example b with its receipt written again under the pair key: the predicate the
// receipt held, its subject the delivery's kind and the salted digest of its body, by the answer
// call inside the delivery when there is one, else by the by the receipt held, else by the terms,
// and its receiptId the new receipt's. Every other byte of b stays as it was.
func signExample(t *testing.T, b []byte, d client.Delivery, key signing.Pair) []byte {
	t.Helper()
	var env struct {
		Payload    string
		Signatures []struct{ Keyid, Sig string }
	}
	if err := json.Unmarshal(d.Receipt, &env); err != nil || len(env.Signatures) != 2 {
		t.Fatalf("the receipt is no envelope of two signatures: %v", err)
	}
	payload, err := base64.StdEncoding.DecodeString(env.Payload)
	if err != nil {
		t.Fatal(err)
	}
	var old struct {
		Predicate struct {
			Accord, At, Card, From, Kind, Prev, Reason, To, Verdict string
			Seq                                                     int64
			Envelope                                                struct {
				Hash, Sender string
				Seq          int64
			}
			By json.RawMessage
		}
	}
	if err := json.Unmarshal(payload, &old); err != nil {
		t.Fatal(err)
	}
	p := old.Predicate
	by := receipts.By{Decider: receipts.ByTerms}
	var held map[string]string
	switch {
	case len(d.Answer) > 0:
		by = receipts.By{Decider: receipts.ByAnswer, Answer: answer.ID(d.Answer)}
	case json.Unmarshal(p.By, &held) == nil && len(held) == 1:
		for k, v := range held {
			switch by = (receipts.By{Decider: receipts.Decider(k)}); by.Decider {
			case receipts.ByJudge:
				by.Judge = v
			case receipts.ByAnswer:
				by.Answer = v
			case receipts.ByMediator:
				by.Event = receipts.Event(v)
			}
		}
	}
	salt, ok := client.SaltBytes(d.Salt)
	if !ok {
		t.Fatalf("salt %q is not 32 bytes of hex", d.Salt)
	}
	receipt, v, err := receipts.Build(receipts.Subject{Name: d.Kind, Digest: receipts.Digest(salt, d.Bytes())}, receipts.Predicate{
		Accord: p.Accord, Card: p.Card, Kind: p.Kind, From: p.From, To: p.To, Seq: p.Seq, Prev: p.Prev, At: p.At,
		Envelope: receipts.Envelope{Sender: p.Envelope.Sender, Seq: p.Envelope.Seq, Hash: p.Envelope.Hash},
		Verdict:  p.Verdict, Reason: p.Reason, By: by,
	}, key)
	if err != nil {
		t.Fatal(err)
	}
	var now struct {
		Payload    string
		Signatures []struct{ Keyid, Sig string }
	}
	if err := json.Unmarshal(receipt, &now); err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, r := range [][2]string{
		{d.ReceiptID, v.Statement().ID},
		{env.Payload, now.Payload},
		{env.Signatures[0].Keyid, now.Signatures[0].Keyid},
		{env.Signatures[0].Sig, now.Signatures[0].Sig},
		{env.Signatures[1].Keyid, now.Signatures[1].Keyid},
		{env.Signatures[1].Sig, now.Signatures[1].Sig},
	} {
		if strings.Count(s, `"`+r[0]+`"`) != 1 {
			t.Fatalf("the example does not hold %q once", r[0])
		}
		s = strings.Replace(s, `"`+r[0]+`"`, `"`+r[1]+`"`, 1)
	}
	if !bytes.HasSuffix([]byte(s), []byte("\n")) {
		s += "\n"
	}
	return []byte(s)
}
