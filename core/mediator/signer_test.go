package mediator_test

import (
	"errors"
	"testing"

	ptesting "github.com/orilloai/placket/core/internal/testing"
	"github.com/orilloai/placket/core/mediator"
	"github.com/orilloai/placket/core/receipts"
	"github.com/orilloai/placket/core/signing"
)

// switched is an ML-DSA-87 signer that can be made to fail, as a key manager that cannot be reached.
type switched struct {
	key  signing.MLDSAKey
	down *bool
}

func (s switched) PublicKey() []byte { return s.key.PublicKey() }

func (s switched) SignMu(mu []byte) ([]byte, error) {
	if *s.down {
		return nil, errors.New("the key manager cannot be reached")
	}
	return s.key.SignMu(mu)
}

// TestASignerThatFailsWritesNothing founds a mediator whose ML-DSA-87 signer then fails: a give, a
// tick and a close each return signer, write no receipt and change nothing; once the signer is back,
// the same give passes and the receipts verify under the key record (signing-5).
func TestASignerThatFailsWritesNothing(t *testing.T) {
	t.Parallel()
	down := false
	pair, err := signing.NewPair(ptesting.Key(t, "mediator"), switched{key: ptesting.MLDSAKey(t, "mediator"), down: &down})
	if err != nil {
		t.Fatal(err)
	}
	set, at := askAndLog(t)
	m, err := mediator.Found(set, pair, at)
	if err != nil {
		t.Fatal(err)
	}
	p, ap := ptesting.Key(t, "proposer"), ptesting.Key(t, "applier")
	prop := message(t, m.Accord(), "q", ap.Reference(), "proposal", "A proposal.", nil)
	if _, err := m.Give(p.Reference(), prop, envelope(t, 1, prop, p), nil, "2026-11-12T09:00:00Z"); err != nil {
		t.Fatal(err)
	}
	note := message(t, m.Accord(), "n", ap.Reference(), "note", "A note.", nil)
	down = true
	before, pending := len(m.Receipts()), len(m.Pending())
	var me *mediator.Error
	if _, err := m.Give(p.Reference(), note, envelope(t, 2, note, p), nil, "2026-11-12T09:01:00Z"); !errors.As(err, &me) || me.Code != mediator.CodeSigner {
		t.Fatalf("a give with the signer down: %v, want signer", err)
	}
	if _, err := m.Tick("2026-11-13T09:00:00Z"); !errors.As(err, &me) || me.Code != mediator.CodeSigner {
		t.Fatalf("a tick past the deadline with the signer down: %v, want signer", err)
	}
	if len(m.Receipts()) != before || len(m.Pending()) != pending {
		t.Fatalf("a failed signer changed the state: %d receipts, %d pending", len(m.Receipts()), len(m.Pending()))
	}
	var open []mediator.Open
	for _, id := range m.Pending() {
		q, ok, err := m.Question(pair.Reference(), id)
		if err != nil || !ok {
			t.Fatalf("the open question: %v", err)
		}
		open = append(open, mediator.Open{Question: q.ID, Deadline: q.Deadline, Roles: q.Roles})
	}
	if _, _, _, err := mediator.Close(set, m.Receipts(), open, nil, at, pair, "2026-11-12T09:02:00Z"); !errors.As(err, &me) || me.Code != mediator.CodeSigner {
		t.Fatalf("a close with the signer down: %v, want signer", err)
	}
	down = false
	if _, err := m.Give(p.Reference(), note, envelope(t, 2, note, p), nil, "2026-11-12T09:01:00Z"); err != nil {
		t.Fatalf("the same give once the signer is back: %v", err)
	}
	if _, err := receipts.Verify(ptesting.Record(t, "mediator"), m.Receipts()); err != nil || len(m.Receipts()) != before+1 {
		t.Fatalf("the receipts after the signer came back: %d, %v", len(m.Receipts()), err)
	}
}

// counting is an ML-DSA-87 signer that counts its calls and fails the one numbered *failOn, as a key
// manager that goes down between two signatures of one answer.
type counting struct {
	key           signing.MLDSAKey
	calls, failOn *int
}

func (c counting) PublicKey() []byte { return c.key.PublicKey() }

func (c counting) SignMu(mu []byte) ([]byte, error) {
	*c.calls++
	if *c.calls == *c.failOn {
		return nil, errors.New("the key manager cannot be reached")
	}
	return c.key.SignMu(mu)
}

// TestASignerThatFailsOnTheReleaseWritesNothing answers a question with an accept asking for release,
// with a signer that signs the resolution receipt and fails on the release receipt: the answer
// returns signer, the question stays open, no receipt is written and nothing is queued for the
// asker or the receiver. Once the signer is back, the same answer writes both receipts, which
// verify, and queues both deliveries (signing-5, release-in-resolve).
func TestASignerThatFailsOnTheReleaseWritesNothing(t *testing.T) {
	t.Parallel()
	calls, failOn := 0, 0
	pair, err := signing.NewPair(ptesting.Key(t, "mediator"), counting{key: ptesting.MLDSAKey(t, "mediator"), calls: &calls, failOn: &failOn})
	if err != nil {
		t.Fatal(err)
	}
	set, at := askAndLog(t)
	m, err := mediator.Found(set, pair, at)
	if err != nil {
		t.Fatal(err)
	}
	q := ask(t, m, 1, "p-1", "2026-11-12T09:00:00Z")
	before, pending := m.Receipts(), m.Pending()
	d := ptesting.Key(t, "decider").Reference()
	r := accept(t, m, d, q, true)
	failOn = calls + 2
	if _, err := m.Resolve(d, r, "2026-11-12T09:01:00Z"); !errorCode(err, mediator.CodeSigner) {
		t.Fatalf("an answer whose release the signer fails: %v, want signer", err)
	}
	if calls != failOn {
		t.Fatalf("the signer was asked %d times, want the failure on the release, call %d", calls, failOn)
	}
	unchanged(t, m, before, pending)
	p, ap := ptesting.Key(t, "proposer").Reference(), ptesting.Key(t, "applier").Reference()
	for _, to := range []string{p, ap} {
		if got, err := m.Get(to); got != nil || err != nil {
			t.Fatalf("a delivery escaped the failed answer: %s, %v", got, err)
		}
	}
	outs, err := m.Resolve(d, r, "2026-11-12T09:01:00Z")
	if err != nil || len(outs) != 2 || outs[0].Verdict != "pass" || outs[1].Verdict != "pass" {
		t.Fatalf("the same answer once the signer is back: %+v, %v", outs, err)
	}
	statement(t, m, outs[1].ReceiptID)
	if len(m.Receipts()) != len(before)+2 || len(m.Pending()) != len(pending)-1 {
		t.Fatalf("after the retry: %d receipts, pending %v", len(m.Receipts()), m.Pending())
	}
	for _, to := range []string{p, ap} {
		if got, err := m.Get(to); got == nil || err != nil {
			t.Fatalf("no delivery for %s after the retry: %v", to, err)
		}
	}
}

// TestFoundOnlyWithBothKeysOfTheRecord founds the ask-and-log set with the mediator's Ed25519 key
// paired with another ML-DSA-87 key: the set's key record does not name that pair, so it is
// ErrOtherMediator (setup-contract-7).
func TestFoundOnlyWithBothKeysOfTheRecord(t *testing.T) {
	t.Parallel()
	pair, err := signing.NewPair(ptesting.Key(t, "mediator"), ptesting.MLDSAKey(t, "other-mediator"))
	if err != nil {
		t.Fatal(err)
	}
	set, at := askAndLog(t)
	if _, err := mediator.Found(set, pair, at); !errors.Is(err, mediator.ErrOtherMediator) {
		t.Fatalf("Found with another ML-DSA-87 key: %v, want ErrOtherMediator", err)
	}
}
