package jev

import (
	"context"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/orilloai/placket/adapters/judge"
)

// padded is a reply whose answer is pass, with no confidence, padded to n bytes by a member the
// adapter does not read.
func padded(t *testing.T, n int) string {
	t.Helper()
	head, tail := `{"answers":{"verdict":{"type":"choice","choice":"pass"}},"pad":"`, `"}`
	if n < len(head)+len(tail) {
		t.Fatalf("no reply of %d bytes", n)
	}
	return head + strings.Repeat("a", n-len(head)-len(tail)) + tail
}

// TestAReplyIsReadUpTo64KiB answers with a reply of exactly 65536 bytes, which is read, and one of
// 65537, which is too-large.
func TestAReplyIsReadUpTo64KiB(t *testing.T) {
	t.Parallel()
	r := newRecorder(t, http.StatusOK, padded(t, 65536))
	if a, err := r.ask(t, plantedKey); err != nil || a.Verdict != "pass" || a.Score != nil {
		t.Fatalf("a reply of 65536 bytes: %v, %v", a.Verdict, err)
	}
	r = newRecorder(t, http.StatusOK, padded(t, 65537))
	if _, err := r.ask(t, plantedKey); code(err) != judge.CodeTooLarge {
		t.Fatalf("a reply of 65537 bytes: %v, want too-large", err)
	}
}

// TestAReplyIsNotReadPastTheCap answers with 65537 bytes and then holds the reply open: the judge
// says too-large at once, without waiting for the rest, well before its context's 5 seconds end.
func TestAReplyIsNotReadPastTheCap(t *testing.T) {
	t.Parallel()
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		_, _ = io.WriteString(w, strings.Repeat("a", 65537))
		w.(http.Flusher).Flush()
		<-req.Context().Done()
	}))
	srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	srv.StartTLS()
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	j := New(config(strings.TrimPrefix(srv.URL, "https://")), plantedKey, srv.Client().Transport)
	start := time.Now()
	_, err := j.Judge(ctx, judge.Request{Kind: "patch", Body: []byte("x")})
	if code(err) != judge.CodeTooLarge {
		t.Fatalf("a reply held open past the cap: %v, want too-large", err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("the judge took %v", d)
	}
}
