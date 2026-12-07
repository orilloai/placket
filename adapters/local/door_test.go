package local_test

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/orilloai/placket/adapters/local"
	"github.com/orilloai/placket/core/answer"
	"github.com/orilloai/placket/core/canonical"
	"github.com/orilloai/placket/core/mediator"
)

// TestTheDoorChecksInOrder sends calls that each fail one of the door's checks, and calls that fail
// two: each is refused with the code of the first that fails (door-check-order), and none changes
// the receipts, the journal or the nonces the door remembers. A stranger's well-signed call whose
// message is not canonical reaches the mediator, whose first row is membership.
func TestTheDoorChecksInOrder(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	start(t, w.window(t))
	p := key(t, "proposer")
	now := w.clock.Now()
	nonce := bytes.Repeat([]byte{7}, 16)
	sign := func(op, accord string, at time.Time, args map[string]any) []byte {
		b, err := local.SignCall(p, op, accord, at, nonce, args)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	good := sign(local.OpGet, w.accord, now, nil)
	// A bad signature: the call's caller changed after it was signed.
	forged := bytes.Replace(good, []byte(p.Reference()), []byte(key(t, "decider").Reference()), 1)
	other := "sha256:" + strings.Repeat("0", 64)
	cases := []struct {
		name string
		line []byte
		want local.DoorCode
	}{
		{"over the size", bytes.Repeat([]byte{'a'}, local.MaxCall+1), local.TooLarge},
		{"over the size, and no JSON", append([]byte(`{"call":`), bytes.Repeat([]byte{' '}, local.MaxCall)...), local.TooLarge},
		{"not JSON", []byte(`{"call"`), local.BadCall},
		{"no sig", []byte(`{"call":{}}`), local.BadCall},
		{"an op there is none of", sign("check", w.accord, now, nil), local.BadCall},
		{"a call of a repeated member", bytes.Replace(good, []byte(`"op":"get"`), []byte(`"op":"get","op":"get"`), 1), local.BadCall},
		{"a bad signature", forged, local.BadSignature},
		{"a bad signature, another Accord and stale", bytes.Replace(sign(local.OpGet, other, now.Add(-time.Hour), nil), []byte(p.Reference()), []byte(key(t, "decider").Reference()), 1), local.BadSignature},
		{"another Accord", sign(local.OpGet, other, now, nil), local.WrongAccord},
		{"another Accord and stale", sign(local.OpGet, other, now.Add(-61*time.Second), nil), local.WrongAccord},
		{"stale, late", sign(local.OpGet, w.accord, now.Add(-61*time.Second), nil), local.Stale},
		{"stale, early", sign(local.OpGet, w.accord, now.Add(61*time.Second), nil), local.Stale},
	}
	before := w.receipts(t)
	journal := snapshot(t, w.journal)
	c := w.client(t, "proposer")
	for _, x := range cases {
		rep, err := c.Send(x.line)
		if err != nil || rep.Door != x.want || rep.Rejection != "" || rep.Error != "" {
			t.Fatalf("%s: got door %q, rejection %q, error %q, %v", x.name, rep.Door, rep.Rejection, rep.Error, err)
		}
	}
	if !bytes.Equal(w.receipts(t), before) || !reflect.DeepEqual(snapshot(t, w.journal), journal) {
		t.Fatal("a refused call wrote to the journal")
	}
	// The nonce of every refused call is still free: the same nonce now passes, once.
	if rep, err := c.Send(sign(local.OpGet, w.accord, now.Add(60*time.Second), nil)); err != nil || rep.Door != "" || rep.Rejection != "" {
		t.Fatalf("a fresh call: door %q, %v", rep.Door, err)
	}
	if rep, _ := c.Send(sign(local.OpGet, w.accord, now, nil)); rep.Door != local.Replayed {
		t.Fatalf("a repeated nonce: got %q", rep.Door)
	}
	// A stranger's call that the door lets through: the mediator's first row refuses it, before it
	// reads the message, which the canonical form would refuse.
	s := key(t, "stranger")
	msg := []byte(`{"messageId":"m","messageId":"m"}`)
	h, _ := canonical.TypedHash([]byte(`{"messageId":"m"}`))
	line, _ := local.SignCall(s, local.OpGive, w.accord, now, bytes.Repeat([]byte{8}, 16), local.GiveArgs(msg, envelope(t, 1, h, s)))
	if rep, err := c.Send(line); err != nil || rep.Rejection != mediator.NotAMember {
		t.Fatalf("a stranger: got rejection %q, door %q, %v", rep.Rejection, rep.Door, err)
	}
	// The door keeps a nonce for 120 seconds: half a minute on, after another call that lets the
	// door forget old nonces, the first nonce is still replayed.
	later := now.Add(30 * time.Second)
	w.clock.Set(later)
	fresh, _ := local.SignCall(p, local.OpGet, w.accord, later, bytes.Repeat([]byte{9}, 16), nil)
	if rep, err := c.Send(fresh); err != nil || rep.Door != "" || rep.Rejection != "" {
		t.Fatalf("a fresh call half a minute on: door %q, %v", rep.Door, err)
	}
	if rep, _ := c.Send(sign(local.OpGet, w.accord, later, nil)); rep.Door != local.Replayed {
		t.Fatalf("a nonce seen half a minute ago: got %q", rep.Door)
	}
}

// TestACallIsAtMostOneMiB holds the door's cap on a call at 1 MiB, its line feed aside: a call of
// exactly 1 MiB passes the size check and is read for its form, and one byte more is too-large.
func TestACallIsAtMostOneMiB(t *testing.T) {
	t.Parallel()
	const mib = 1 << 20
	if local.MaxCall != mib {
		t.Fatalf("MaxCall is %d, want %d", local.MaxCall, mib)
	}
	line := bytes.Repeat([]byte{' '}, mib)
	if _, code := local.ParseCall(line); code != local.BadCall {
		t.Fatalf("a call of 1 MiB: got %q, want %q", code, local.BadCall)
	}
	if _, code := local.ParseCall(append(line, ' ')); code != local.TooLarge {
		t.Fatalf("a call of 1 MiB and a byte: got %q, want %q", code, local.TooLarge)
	}
}

// TestTheSocketReadsNoCallPastOneMiB sends calls through the window's socket, so the reader that
// receives them is held to the cap, not only the parser. A member's get, padded before its first
// brace to exactly 1 MiB, is read whole and served: its reply is the whole empty get's, {"ok":true},
// where a reader that cut it short would leave it without its last brace, bad-call. The same call one
// byte longer is too-large. And with only 1 MiB and 64 KiB sent, no line feed and the connection left
// open, the reply is too-large, so the reader stops within 64 KiB past the cap, without waiting for
// more bytes or for the call's end.
func TestTheSocketReadsNoCallPastOneMiB(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	start(t, w.window(t))
	send := func(b []byte) []byte {
		t.Helper()
		c, err := net.Dial("unix", w.socket)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(10 * time.Second))
		// The write runs beside the read, so a window that stops reading cannot block the test.
		go func() { _, _ = c.Write(b) }()
		line, err := bufio.NewReader(c).ReadBytes('\n')
		if err != nil {
			t.Fatalf("a call of %d bytes: no reply: %v", len(b), err)
		}
		return line
	}
	tooLarge := []byte(`{"door":"too-large","ok":false}` + "\n")
	padded := func(nonce byte, n int) []byte {
		t.Helper()
		call, err := local.SignCall(key(t, "proposer"), local.OpGet, w.accord, w.clock.Now(), bytes.Repeat([]byte{nonce}, 16), nil)
		if err != nil {
			t.Fatal(err)
		}
		return append(append(bytes.Repeat([]byte{' '}, n-len(call)), call...), '\n')
	}
	if got, want := send(padded(1, local.MaxCall)), []byte(`{"ok":true}`+"\n"); !bytes.Equal(got, want) {
		t.Fatalf("a member's get of 1 MiB: got %q, want %q", got, want)
	}
	if got := send(padded(2, local.MaxCall+1)); !bytes.Equal(got, tooLarge) {
		t.Fatalf("a member's get of 1 MiB and a byte: got %q, want %q", got, tooLarge)
	}
	const readAhead = 64 << 10
	if got := send(bytes.Repeat([]byte{' '}, local.MaxCall+readAhead)); !bytes.Equal(got, tooLarge) {
		t.Fatalf("1 MiB and 64 KiB of a call, unended: got %q, want %q", got, tooLarge)
	}
}

// TestTheDoorPassesTheBytes gives, as a member with a valid envelope signature, a message the
// canonical form refuses: the door hands the bytes on as decoded, and the reply is the mediator's
// rejection not-canonical, not a door code (door-passes-bytes).
func TestTheDoorPassesTheBytes(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	start(t, w.window(t))
	p := key(t, "proposer")
	for _, msg := range [][]byte{
		[]byte(`{"messageId":"m","messageId":"n"}`),
		[]byte("{\"messageId\":\"\xff\"}"),
	} {
		h, _ := canonical.TypedHash([]byte(`{}`))
		rep := w.call(t, "proposer", local.OpGive, local.GiveArgs(msg, envelope(t, 1, h, p)))
		if rep.Rejection != mediator.NotCanonical || rep.Door != "" {
			t.Fatalf("%q: got rejection %q, door %q", msg, rep.Rejection, rep.Door)
		}
	}
	if len(w.receipts(t)) != 0 {
		t.Fatal("a rejected give wrote a receipt")
	}
}

// TestParseCallReadsOnlyItsForm reads calls whose members are each wrong in form: each is bad-call,
// and a call that is right in form parses whatever its signature.
func TestParseCallReadsOnlyItsForm(t *testing.T) {
	t.Parallel()
	p := key(t, "proposer")
	answerCall := []byte(`{"action":"changed","from":"x"}`)
	salt := saltOf("a salt")
	good, _ := local.SignCall(p, local.OpResolve, "a", time.Date(2026, 11, 12, 9, 0, 0, 0, time.UTC), make([]byte, 16), local.ResolveArgs(answerCall, "v", salt))
	c, code := local.ParseCall(good)
	if code != "" || c.Op != local.OpResolve || string(c.AnswerCall) != string(answerCall) || c.Answer != "v" || !c.HasAnswer ||
		string(c.Salt) != string(salt) || !c.Verified() {
		t.Fatalf("got %q", code)
	}
	for name, args := range map[string]map[string]any{
		"no answer":               {"text": "v"},
		"an answer not an object": {"answer": "x"},
		"a salt not hex":          {"answer": map[string]any{}, "salt": "zz"},
		"a salt in uppercase":     {"answer": map[string]any{}, "salt": "AB"},
		"the old question":        {"answer": map[string]any{}, "question": "q"},
	} {
		b, _ := local.SignCall(p, local.OpResolve, "a", time.Date(2026, 11, 12, 9, 0, 0, 0, time.UTC), make([]byte, 16), args)
		if _, code := local.ParseCall(b); code != local.BadCall {
			t.Fatalf("resolve args with %s: got %q", name, code)
		}
	}
	var o map[string]any
	_ = json.Unmarshal(good, &o)
	call := o["call"].(map[string]any)
	for name, value := range map[string]any{"at": "2026-11-12T09:00:00.5Z", "nonce": strings.Repeat("A", 32), "args": []any{}, "caller": 1} {
		was := call[name]
		call[name] = value
		b, _ := json.Marshal(o)
		if _, code := local.ParseCall(b); code != local.BadCall {
			t.Fatalf("%s %v: got %q", name, value, code)
		}
		call[name] = was
	}
	o["sig"] = "not base64!"
	b, _ := json.Marshal(o)
	if _, code := local.ParseCall(b); code != local.BadCall {
		t.Fatalf("a sig that is not base64: got %q", code)
	}
	o["sig"] = base64.StdEncoding.EncodeToString(make([]byte, 64))
	b, _ = json.Marshal(o)
	if c, code := local.ParseCall(b); code != "" || c.Verified() {
		t.Fatalf("a wrong sig: got %q, verified %v", code, c.Verified())
	}
}

// FuzzParseCall reads any bytes as a call. It never panics, and a call it reads is at most MaxCall
// bytes with a known op and a wait from 0 to MaxWait. Its seeds are a signed call of each op, and
// of each op that waits, one with a wait, the questions one with an after too.
func FuzzParseCall(f *testing.F) {
	p := key(f, "proposer")
	at := time.Date(2026, 11, 12, 9, 0, 0, 0, time.UTC)
	for _, op := range []string{local.OpGive, local.OpGet, local.OpQuestions, local.OpResolve, local.OpResult, local.OpView, local.OpAccept} {
		args := map[string]any{}
		var waits []map[string]any
		switch op {
		case local.OpGive:
			args = local.GiveArgs([]byte("{}"), []byte("{}"))
		case local.OpAccept:
			args = local.AcceptArgs([]byte(`{"accord":"a","from":"f","sig":"s","view":"v"}`))
		case local.OpResolve:
			args = local.ResolveArgs([]byte(`{"action":"accepted"}`), "accepted", saltOf("a salt"))
		case local.OpResult:
			args = map[string]any{"question": "q"}
			waits = append(waits, map[string]any{"question": "q", "wait": 30})
		case local.OpGet:
			waits = append(waits, map[string]any{"wait": local.MaxWait})
		case local.OpQuestions:
			waits = append(waits, map[string]any{"wait": 10, "after": strings.Repeat("0a", 16)}, map[string]any{"after": ""})
		}
		for _, a := range append([]map[string]any{args}, waits...) {
			b, _ := local.SignCall(p, op, "a", at, make([]byte, 16), a)
			f.Add(b)
		}
	}
	f.Add([]byte(`{"call":{},"sig":""}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		c, code := local.ParseCall(b)
		if code != "" {
			return
		}
		if len(b) > local.MaxCall {
			t.Fatal("a call over the size was read")
		}
		switch c.Op {
		case local.OpGive, local.OpGet, local.OpQuestions, local.OpResolve, local.OpResult, local.OpView, local.OpAccept:
		default:
			t.Fatalf("op %q", c.Op)
		}
		if c.Wait < 0 || c.Wait > local.MaxWait {
			t.Fatalf("wait %d", c.Wait)
		}
		_ = c.Verified()
	})
}

// FuzzParseReply reads any bytes as a reply. It never panics.
func FuzzParseReply(f *testing.F) {
	f.Add([]byte(`{"ok":true}`))
	f.Add([]byte(`{"ok":false,"door":"stale"}`))
	f.Add([]byte(`{"ok":true,"outcome":{"reason":"ok","receipt":{},"receiptId":"x","verdict":"pass"},"salt":"00"}`))
	f.Add([]byte(`{"answerCall":{},"delivery":{"a":1},"ok":true}`))
	f.Add([]byte(`{"ok":true,"questions":[{"asker":"a","deadline":"d","form":"raw","id":"i","kind":"k","size":3}]}`))
	f.Add([]byte(`{"more":true,"ok":true,"questions":[{"asker":"a","deadline":"d","form":"raw","id":"i","kind":"k","raw":"AA==","receipt":{},"salt":"00","size":1}]}`))
	f.Add([]byte(`{"cursor":"00000000000000000000000000000000","ok":true,"questions":[]}`))
	f.Add([]byte(`{"cursor":"0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a","more":true,"ok":true,"questions":[{"asker":"a","deadline":"d","form":"text","id":"i","kind":"k","receipt":{},"salt":"00","size":1,"text":"a"}]}`))
	f.Add([]byte(`{"ok":true,"queued":true}`))
	f.Add([]byte(`{"ok":true,"queued":false}`))
	f.Add([]byte(`{"cursor":"x","ok":true}`))
	f.Add([]byte(`{"ok":true,"view":{"accord":"a","answers":[],"crossings":[],"salt":"00","viewer":"v"}}`))
	f.Add([]byte(`{"founded":false,"ok":true}`))
	f.Add([]byte(`{"founding":"acceptance-view","ok":false}`))
	f.Add([]byte(`{"founded":true,"ok":true,"view":{}}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		_, _ = local.ParseReply(b)
	})
}

// FuzzVerifyAnswerCall checks any bytes as an answer call, as a client reads one inside a delivery,
// with answer.Read. It never panics, and what it accepts is a call of one of the four actions whose
// typed hash is its id (maybe-11). Its seeds are signed answer calls of each action.
func FuzzVerifyAnswerCall(f *testing.F) {
	d := key(f, "decider")
	for _, action := range []answer.Action{answer.Accepted, answer.Changed, answer.Declined, answer.Cancelled} {
		c := answer.Call{Accord: "sha256:" + strings.Repeat("ab", 32), Question: "sha256:" + strings.Repeat("cd", 32), Action: action}
		if action == answer.Accepted || action == answer.Changed {
			c.Digest, c.Release = strings.Repeat("ef", 32), true
		}
		b, err := answer.Sign(c, d)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(b)
	}
	f.Add([]byte(`{"call":"e30=","sig":""}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		a, err := answer.Read(b)
		if err != nil {
			return
		}
		switch a.Action {
		case answer.Accepted, answer.Changed, answer.Declined, answer.Cancelled:
		default:
			t.Fatalf("accepted action %q", a.Action)
		}
		if answer.ID(b) == "" {
			t.Fatal("a call that reads has no id")
		}
	})
}

// misspelled returns spellings of a signed answer call that the canonical form accepts as that call
// but are not its canonical bytes: a space after its first brace, its sig member first, and a letter
// of its action escaped. Each puts back the same canonical bytes, so the call that carries it is
// signed over the same bytes as one that carries the call itself.
func misspelled(t testing.TB, call []byte) map[string][]byte {
	t.Helper()
	i := bytes.LastIndex(call, []byte(`,"sig":`))
	if i < 0 || call[0] != '{' || call[len(call)-1] != '}' {
		t.Fatalf("not a signed call: %s", call)
	}
	s := string(call)
	out := map[string][]byte{
		"a space after its first brace":  []byte("{ " + s[1:]),
		"its sig member first":           []byte("{" + s[i+1:len(s)-1] + "," + s[1:i] + "}"),
		"a letter of its action escaped": []byte(strings.Replace(s, `"action":"a`, `"action":"\u0061`, 1)),
	}
	for name, b := range out {
		c, err := canonical.Form(b)
		if err != nil || !bytes.Equal(c, call) || bytes.Equal(b, call) {
			t.Fatalf("%s: not another spelling of the call", name)
		}
	}
	return out
}

// TestParseCallRefusesAnAnswerCallNotInCanonicalForm reads resolve calls that carry a signed answer
// call spelled otherwise than its canonical bytes: each is bad-call, and none is rewritten into the
// bytes the answerer signed. The call in canonical form is read as carried (door-passes-bytes,
// parse-strict).
func TestParseCallRefusesAnAnswerCallNotInCanonicalForm(t *testing.T) {
	t.Parallel()
	d := key(t, "decider")
	salt := saltOf("a salt")
	signed, err := answer.Sign(answer.Call{Accord: "sha256:" + strings.Repeat("0", 64), Question: "sha256:" + strings.Repeat("1", 64),
		Action: answer.Accepted, Digest: strings.Repeat("2", 64), Release: true}, d)
	if err != nil {
		t.Fatal(err)
	}
	good, err := local.SignCall(d, local.OpResolve, "a", time.Date(2026, 11, 12, 9, 0, 0, 0, time.UTC), make([]byte, 16), local.ResolveArgs(signed, "accepted", salt))
	if err != nil {
		t.Fatal(err)
	}
	if c, code := local.ParseCall(good); code != "" || !bytes.Equal(c.AnswerCall, signed) || !c.Verified() {
		t.Fatalf("the call in canonical form: got %q", code)
	}
	for name, b := range misspelled(t, signed) {
		line := bytes.Replace(good, signed, b, 1)
		if !bytes.Contains(line, b) {
			t.Fatalf("%s: the call does not carry it", name)
		}
		if c, code := local.ParseCall(line); code != local.BadCall || c.AnswerCall != nil {
			t.Fatalf("%s: got %q", name, code)
		}
	}
}
