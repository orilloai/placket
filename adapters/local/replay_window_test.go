package local_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/orilloai/placket/adapters/local"
)

// TestANonceIsReplayedForTwoMinutes sends a call, then the same nonce again, each time in a call of
// its own time. Two minutes on, after another call that lets the door forget old nonces, the nonce
// is still replayed. A second later the door has forgotten it, and a call that carries it passes.
func TestANonceIsReplayedForTwoMinutes(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	start(t, w.window(t))
	p := key(t, "proposer")
	c := w.client(t, "proposer")
	first := w.clock.Now()
	send := func(at time.Time, nonce byte) local.Reply {
		t.Helper()
		w.clock.Set(at)
		line, err := local.SignCall(p, local.OpGet, w.accord, at, bytes.Repeat([]byte{nonce}, 16), nil)
		if err != nil {
			t.Fatal(err)
		}
		rep, err := c.Send(line)
		if err != nil {
			t.Fatalf("at %s: %v", local.Stamp(at), err)
		}
		return rep
	}
	if rep := send(first, 7); rep.Door != "" || rep.Rejection != "" || rep.Error != "" {
		t.Fatalf("the first call: door %q, rejection %q, error %q", rep.Door, rep.Rejection, rep.Error)
	}
	later := first.Add(120 * time.Second)
	if rep := send(later, 8); rep.Door != "" || rep.Rejection != "" || rep.Error != "" {
		t.Fatalf("a fresh call two minutes on: door %q, rejection %q, error %q", rep.Door, rep.Rejection, rep.Error)
	}
	if rep := send(later, 7); rep.Door != local.Replayed {
		t.Fatalf("a nonce seen two minutes ago: got door %q", rep.Door)
	}
	if rep := send(later.Add(time.Second), 7); rep.Door != "" || rep.Rejection != "" || rep.Error != "" {
		t.Fatalf("a nonce seen two minutes and a second ago: door %q, rejection %q, error %q", rep.Door, rep.Rejection, rep.Error)
	}
}

// TestASeenNonceIsTheLastCheck spends a nonce, then sends it again in calls that each fail one of
// the door's earlier checks: each is refused with that check's code, not replayed
// (door-check-order).
func TestASeenNonceIsTheLastCheck(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	start(t, w.window(t))
	p := key(t, "proposer")
	now := w.clock.Now()
	nonce := bytes.Repeat([]byte{7}, 16)
	sign := func(op, accord string, at time.Time) []byte {
		t.Helper()
		b, err := local.SignCall(p, op, accord, at, nonce, nil)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	c := w.client(t, "proposer")
	if rep, err := c.Send(sign(local.OpGet, w.accord, now)); err != nil || rep.Door != "" || rep.Rejection != "" || rep.Error != "" {
		t.Fatalf("the first call: door %q, rejection %q, error %q, %v", rep.Door, rep.Rejection, rep.Error, err)
	}
	other := "sha256:" + strings.Repeat("0", 64)
	cases := []struct {
		name string
		line []byte
		want local.DoorCode
	}{
		{"an op there is none of", sign("check", w.accord, now), local.BadCall},
		{"a bad signature", bytes.Replace(sign(local.OpGet, w.accord, now), []byte(p.Reference()), []byte(key(t, "decider").Reference()), 1), local.BadSignature},
		{"another Accord", sign(local.OpGet, other, now), local.WrongAccord},
		{"stale, late", sign(local.OpGet, w.accord, now.Add(-61*time.Second)), local.Stale},
		{"stale, early", sign(local.OpGet, w.accord, now.Add(61*time.Second)), local.Stale},
		{"nothing else wrong", sign(local.OpGet, w.accord, now), local.Replayed},
	}
	for _, x := range cases {
		rep, err := c.Send(x.line)
		if err != nil || rep.Door != x.want || rep.Rejection != "" || rep.Error != "" {
			t.Fatalf("%s: got door %q, rejection %q, error %q, %v", x.name, rep.Door, rep.Rejection, rep.Error, err)
		}
	}
}

// TestANonceIsExactlyThirtyTwoHexDigits reads calls whose nonce is lowercase hex of another length
// than 32 digits: each is bad-call. The same call with a nonce of 32 digits parses.
func TestANonceIsExactlyThirtyTwoHexDigits(t *testing.T) {
	t.Parallel()
	good, err := local.SignCall(key(t, "proposer"), local.OpGet, "a", time.Date(2026, 11, 12, 9, 0, 0, 0, time.UTC), make([]byte, 16), nil)
	if err != nil {
		t.Fatal(err)
	}
	if c, code := local.ParseCall(good); code != "" || c.Nonce != strings.Repeat("0", 32) {
		t.Fatalf("a nonce of 32 digits: got %q, nonce %q", code, c.Nonce)
	}
	var o map[string]any
	if err := json.Unmarshal(good, &o); err != nil {
		t.Fatal(err)
	}
	call := o["call"].(map[string]any)
	for _, n := range []int{0, 2, 30, 31, 33, 34, 64} {
		call["nonce"] = strings.Repeat("a", n)
		b, err := json.Marshal(o)
		if err != nil {
			t.Fatal(err)
		}
		if _, code := local.ParseCall(b); code != local.BadCall {
			t.Fatalf("a nonce of %d digits: got %q", n, code)
		}
	}
}
