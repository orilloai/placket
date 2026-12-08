package local_test

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/orilloai/placket/adapters/local"
)

// replyFromSocket runs a socket that answers one call with reply and a line feed, and returns what a client
// read from it. It fails the test if the client asked its connection for more than was left of MaxReply
// bytes and one.
func replyFromSocket(t *testing.T, reply []byte) (local.Reply, error) {
	t.Helper()
	rep, conn, err := streamFromSocket(t, func(c net.Conn, _ <-chan struct{}) { _, _ = c.Write(append(reply, '\n')) })
	if conn != nil && conn.past {
		t.Fatalf("a reply of %d bytes: the client asked for more than was left of the cap after %d bytes", len(reply), conn.read)
	}
	return rep, err
}

// watched is a client's connection that counts the bytes the client reads from it. Any read that
// asks for more than is left of MaxReply bytes and one, a read that would cross that count included,
// is refused at once, and past records it: so a read that could take bytes past the cap fails
// whatever the socket has to send, and so does any read of a byte or more once the cap is reached.
// It sees only reads made through the net.Conn it hands the client, before the client's call returns.
type watched struct {
	net.Conn
	read int
	past bool
}

func (w *watched) Read(p []byte) (int, error) {
	if len(p) > local.MaxReply+1-w.read {
		w.past = true
		return 0, errors.New("watched: a read for more than is left of MaxReply bytes and one")
	}
	n, err := w.Conn.Read(p)
	w.read += n
	return n, err
}

// streamFromSocket runs a socket that answers one call by running write on its connection, which it
// closes when write returns; returned is closed once the client's call has returned. It returns what
// the client read, and the client's connection as it watched it.
func streamFromSocket(t *testing.T, write func(c net.Conn, returned <-chan struct{})) (local.Reply, *watched, error) {
	t.Helper()
	sock := filepath.Join(shortDir(t), "s")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	served, returned := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(served)
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		_, _ = bufio.NewReader(c).ReadBytes('\n')
		write(c, returned)
	}()
	w := newWorld(t)
	c := w.client(t, "proposer")
	c.Socket = sock
	c.Timeout = time.Minute
	var conn *watched
	local.WithDial(c, func(network, address string, timeout time.Duration) (net.Conn, error) {
		d, err := net.DialTimeout(network, address, timeout)
		if err != nil {
			return nil, err
		}
		conn = &watched{Conn: d}
		return conn, nil
	})
	rep, err := c.Send([]byte(`{}`))
	close(returned)
	<-served
	return rep, conn, err
}

// TestAClientReadsNoReplyPastMaxReply refuses with code reply a well-formed questions reply longer
// than MaxReply, four times MaxCall, and a reply of MaxReply bytes and one with no line feed, sent
// on a connection held open: the client refuses it while the socket sends nothing more, having read
// those bytes, asked no read of its connection for more than was left of them, and called no
// further read. It reads one of MaxReply bytes as far as its form.
func TestAClientReadsNoReplyPastMaxReply(t *testing.T) {
	t.Parallel()
	if local.MaxReply != 4*local.MaxCall {
		t.Fatalf("MaxReply is %d, want %d", local.MaxReply, 4*local.MaxCall)
	}
	head := `{"ok":true,"questions":[{"asker":"` + key(t, "decider").Reference() + `","deadline":"2026-01-01T00:00:00Z","form":"text","id":"sha256:` +
		strings.Repeat("0", 64) + `","kind":"proposal","receipt":{},"salt":"` + strings.Repeat("0", 64) + `","size":1,"text":"`
	tail := `"}]}`
	wellFormed := func(n int) []byte { return []byte(head + strings.Repeat("a", n-len(head)-len(tail)) + tail) }
	if rep, err := replyFromSocket(t, wellFormed(local.MaxReply)); err != nil || len(rep.Questions) != 1 {
		t.Fatalf("a questions reply of MaxReply bytes: got %d questions, %v", len(rep.Questions), err)
	}
	if _, err := replyFromSocket(t, wellFormed(local.MaxReply+1)); err == nil || err.Error() != "local: reply" {
		t.Fatalf("a questions reply of MaxReply+1 bytes: got %v, want local: reply", err)
	}
	// The socket sends the first byte past MaxReply and no line feed, then holds the connection open
	// and sends nothing more until the client's call has returned, or for 20s. The client must refuse
	// the reply in that time, having read exactly those bytes, each read asking for no more than was
	// left of them, and called no further read of its connection.
	held := true
	_, conn, err := streamFromSocket(t, func(c net.Conn, returned <-chan struct{}) {
		_ = c.SetWriteDeadline(time.Now().Add(20 * time.Second))
		_, _ = c.Write(bytes.Repeat([]byte("a"), local.MaxReply+1))
		select {
		case <-returned:
		case <-time.After(20 * time.Second):
			held = false
		}
	})
	switch {
	case conn == nil:
		t.Fatal("a reply of MaxReply+1 bytes with no line feed: the client did not connect")
	case conn.past:
		t.Fatalf("a reply of MaxReply+1 bytes with no line feed: the client asked for more than was left of the cap after %d bytes", conn.read)
	case !held:
		t.Fatal("a reply of MaxReply+1 bytes with no line feed: the client had not returned 20s after it")
	case conn.read != local.MaxReply+1:
		t.Fatalf("a reply of MaxReply+1 bytes with no line feed: the client read %d bytes, want %d", conn.read, local.MaxReply+1)
	case err == nil || err.Error() != "local: reply":
		t.Fatalf("a reply of MaxReply+1 bytes with no line feed: got %v, want local: reply", err)
	}
	ok := []byte(`{"ok":true}`)
	exact := append(bytes.Repeat([]byte(" "), local.MaxReply-len(ok)), ok...)
	if rep, err := replyFromSocket(t, exact); err != nil || rep.Door != "" {
		t.Fatalf("a reply of MaxReply bytes: got %v", err)
	}
}

// TestRunEndsEveryConnectionItOpened connects to a window and sends nothing; once the window has
// stopped, the connection is closed at once, not when its deadline passes (goroutines-owned).
func TestRunEndsEveryConnectionItOpened(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	win := start(t, w.window(t))
	c, err := net.Dial("unix", w.socket)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	// The window's accept is not synchronised with the dial: give it the connection first.
	time.Sleep(100 * time.Millisecond)
	win.stop(t)
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	// Closed or reset, the connection ends at once; only a read that waits out its deadline fails.
	if _, err := c.Read(make([]byte, 1)); err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("reading after the window stopped: got %v, want the connection ended", err)
	}
}

// TestNoSecretPrintsFromACallReplyOrAsked prints a Call, a Reply and an Asked, alone and as a
// field of a struct, under every verb: none shows the body, the salt or the answer it
// holds, as text or in hex (secrets-never-print).
func TestNoSecretPrintsFromACallReplyOrAsked(t *testing.T) {
	t.Parallel()
	secret := "SEKRET-BODY"
	msg := secret
	for _, v := range []any{
		local.Call{Message: []byte(secret), Answer: secret, Bytes: []byte(secret), Salt: []byte(secret), AnswerCall: []byte(secret)},
		local.Reply{Delivery: []byte(secret)},
		local.Asked{Message: &msg, Kind: secret, Salt: []byte(secret), Raw: []byte(secret), Receipt: []byte(secret)},
	} {
		noSecretPrints(t, v, secret)
	}
}

// noSecretPrints prints v, a pointer to it and a struct holding it in an exported field, under every
// verb, and fails if the secret, or its hex, shows. fmt reaches no method of a value in an unexported
// field, so no type can promise that case.
func noSecretPrints(t *testing.T, v any, secret string) {
	t.Helper()
	nested := struct{ Held any }{v}
	for _, x := range []any{v, &v, nested} {
		for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%x", "%X", "%q", "%d"} {
			out := fmt.Sprintf(verb, x)
			if strings.Contains(out, secret) || strings.Contains(strings.ToLower(out), hex.EncodeToString([]byte(secret))) {
				t.Fatalf("%T under %s printed %q", v, verb, out)
			}
		}
	}
}

// TestLocalErrorsQuoteNothing plants a secret in a reply that does not read and in one under
// another Accord: the client's error is its code alone (error-text-no-content).
func TestLocalErrorsQuoteNothing(t *testing.T) {
	t.Parallel()
	secret := "SEKRET-REPLY"
	for _, reply := range []string{
		`{"ok":true,"secret":"` + secret + `"}`,
		`{"ok":false,"error":"` + secret + `"}`,
		secret,
	} {
		_, err := replyFromSocket(t, []byte(reply))
		if err == nil || err.Error() != "local: reply" {
			t.Fatalf("%s: got %v, want local: reply", reply, err)
		}
	}
}

// TestAQuestionsReplyFitsMaxReply asks about six text parts of 700 KiB, more than MaxReply holds:
// the answerer's questions call still reads, shows the oldest five in full, each with its receipt and
// salt, and says more, leaving the sixth out; after the reply's cursor, the sixth comes (questions under more).
func TestAQuestionsReplyFitsMaxReply(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	start(t, w.window(t))
	const parts, size = 6, 700 << 10
	text := strings.Repeat("a", size)
	ids := make([]string, 0, parts)
	for i := range parts {
		q := w.give(t, "proposer", "applier", fmt.Sprintf("p-%d", i), "proposal", text)
		if q.Outcome == nil || q.Outcome.Verdict != "escalate" {
			t.Fatalf("part %d was not asked about: %v", i, q.Outcome)
		}
		ids = append(ids, q.Outcome.ReceiptID)
	}
	rep, err := w.client(t, "decider").Call(local.OpQuestions, nil)
	if err != nil {
		t.Fatalf("questions: %v", err)
	}
	if len(rep.Questions) != parts-1 || !rep.More {
		t.Fatalf("got %d questions, more %v, want %d and more", len(rep.Questions), rep.More, parts-1)
	}
	for i, q := range rep.Questions {
		if q.ID != ids[i] || q.Form != "text" || q.Message == nil || *q.Message != text || q.Size == nil || *q.Size != size ||
			len(q.Salt) != 32 || len(q.Receipt) == 0 {
			t.Fatalf("question %d: id %s, form %s, not shown in full", i, q.ID, q.Form)
		}
	}
	// After the cursor of the reply cut short, the one it left out comes, with no more.
	rest, err := w.client(t, "decider").Call(local.OpQuestions, map[string]any{"after": rep.Cursor, "wait": 5})
	if err != nil || len(rest.Questions) != 1 || rest.Questions[0].ID != ids[parts-1] || rest.More {
		t.Fatalf("after the cursor: %v, %d questions, more %v", err, len(rest.Questions), rest.More)
	}
}

// TestRunReturnsAfterEveryReaderEnded connects to a window many times and sends nothing. When Run
// has returned, every connection is already closed: a read that does not wait finds its end, never
// a connection still open (goroutines-owned).
func TestRunReturnsAfterEveryReaderEnded(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	win := start(t, w.window(t))
	conns := make([]*net.UnixConn, 0, 50)
	for range cap(conns) {
		c, err := net.Dial("unix", w.socket)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		conns = append(conns, c.(*net.UnixConn))
	}
	// The window's accept is not synchronised with the dial: give it the connections first.
	time.Sleep(200 * time.Millisecond)
	win.stop(t)
	for i, c := range conns {
		raw, err := c.SyscallConn()
		if err != nil {
			t.Fatal(err)
		}
		n, rerr := -1, error(nil)
		if err := raw.Control(func(fd uintptr) {
			n, _, rerr = syscall.Recvfrom(int(fd), make([]byte, 1), syscall.MSG_PEEK|syscall.MSG_DONTWAIT)
		}); err != nil {
			t.Fatal(err)
		}
		// A connection the window closed reads its end, 0 bytes; one it still holds would block.
		if !(rerr == nil && n == 0) && !errors.Is(rerr, syscall.ECONNRESET) {
			t.Fatalf("connection %d after Run returned: read %d, %v, want its end", i, n, rerr)
		}
	}
}
