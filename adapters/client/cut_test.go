package client_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/orilloai/placket/adapters/cli"
	"github.com/orilloai/placket/adapters/client"
	"github.com/orilloai/placket/adapters/keyfile"
	"github.com/orilloai/placket/adapters/local"
	"github.com/orilloai/placket/core/receipts"
)

// TestAFetchCutShortIsReconciled has the decider accept a proposal, so its release is queued for
// the applier, and cuts the applier's fetch of it short in three places: a process killed once the
// window's reply is in hand and before delivered.jsonl is written, one killed after delivered.jsonl
// and before kept.jsonl, and a get whose reply is never read. Before the fetch, reconcile lists the
// release as unrecorded and queued. After it, neither the journal nor the state directory holds the
// release's text, and reconcile lists it as unrecorded and handed out in the first and the third,
// and as unkept in the second (receipt-7), with --json too.
func TestAFetchCutShortIsReconciled(t *testing.T) {
	t.Parallel()
	for _, point := range []string{"received", "recorded", "reply dropped"} {
		t.Run(point, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t)
			a := w.open(t, "applier")
			id := w.release(t, "Rename the column total to amount.")
			applier := w.refs["applier"]
			unrecorded := func(queued string) string {
				return `{"missing":[],"removed":[],"unkept":[],"unrecorded":[{"actor":"` + applier + `","queued":` + queued + `,"receiptId":"` + id + `"}]}` + "\n"
			}
			if out, errs := w.reconcile(t, a.Dir().Path()); out != unrecorded("true") || errs != "unrecorded "+applier+" "+id+" queued\n" {
				t.Fatalf("reconcile before the fetch: %q %q", out, errs)
			}
			if point == "reply dropped" {
				w.dropReply(t, id)
			} else {
				w.killFetch(t, point)
			}
			if _, err := os.Lstat(w.held(id)); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("the held file after the fetch: %v", err)
			}
			delivered, err := a.Dir().Delivered()
			if err != nil {
				t.Fatal(err)
			}
			if kept, err := a.Dir().Kept(); err != nil || len(kept) != 0 {
				t.Fatalf("kept.jsonl: %q, %v", kept, err)
			}
			out, errs := w.reconcile(t, a.Dir().Path())
			switch point {
			case "recorded":
				if len(delivered) != 1 {
					t.Fatalf("delivered.jsonl: %d lines", len(delivered))
				}
				if out != `{"missing":[],"removed":[],"unkept":[{"actor":"`+applier+`","receiptId":"`+id+`"}],"unrecorded":[]}`+"\n" ||
					errs != "unkept "+applier+" "+id+"\n" {
					t.Fatalf("reconcile: %q %q", out, errs)
				}
			default:
				if len(delivered) != 0 {
					t.Fatalf("delivered.jsonl: %d lines", len(delivered))
				}
				if out != unrecorded("false") || errs != "unrecorded "+applier+" "+id+" handed-out\n" {
					t.Fatalf("reconcile: %q %q", out, errs)
				}
			}
		})
	}
}

// TestKilledWhileFetching is the process TestAFetchCutShortIsReconciled kills: it fetches, with
// keep, and kills itself at the point PLACKET_CLIENT_CUT names, received or recorded. Run on its own
// it does nothing.
func TestKilledWhileFetching(t *testing.T) {
	v := os.Getenv("PLACKET_CLIENT_CUT")
	if v == "" {
		return
	}
	f := strings.Split(v, "\n")
	c, err := client.Open(client.Mediator{Accord: f[1], Key: f[2], Socket: f[3]}, client.Options{Now: time.Now, Rand: rand.Reader})
	if err != nil {
		t.Fatal(err)
	}
	kill := func() { _ = syscall.Kill(os.Getpid(), syscall.SIGKILL) }
	switch f[0] {
	case "received":
		client.SetReceived(kill)
	case "recorded":
		client.SetRecorded(kill)
	}
	_, _ = c.Get(context.Background(), 0, true)
	t.Fatal("not killed at " + f[0])
}

// killFetch runs TestKilledWhileFetching as the applier, killed at point.
func (w *world) killFetch(t *testing.T, point string) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestKilledWhileFetching$")
	cmd.Env = append(os.Environ(), "PLACKET_CLIENT_CUT="+strings.Join([]string{point, w.accord, w.key("applier"), w.socket}, "\n"))
	err := cmd.Run()
	if ee, ok := err.(*exec.ExitError); !ok || ee.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
		t.Fatalf("the process was not killed: %v", err)
	}
}

// dropReply sends the window the applier's get, signed, and closes the connection once the window
// has removed the held file of the delivery id, without reading the reply.
func (w *world) dropReply(t *testing.T, id string) {
	t.Helper()
	k, err := keyfile.Read(w.key("applier"))
	if err != nil {
		t.Fatal(err)
	}
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		t.Fatal(err)
	}
	line, err := local.SignCall(k, local.OpGet, w.accord, time.Now(), nonce, nil)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := net.Dial("unix", w.socket)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.Write(append(line, '\n')); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(10 * time.Second); ; {
		if _, err := os.Lstat(w.held(id)); errors.Is(err, fs.ErrNotExist) {
			return
		}
		if time.Now().After(end) {
			t.Fatal("the window did not hand the delivery out")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// held is the path of the window's held file of the delivery the receipt id queued.
func (w *world) held(id string) string {
	return filepath.Join(w.dir, "j", "held", strings.TrimPrefix(id, "sha256:"))
}

// release has the proposer give a proposal and the decider accept it, and returns the id of the
// release receipt, the journal's last line, queued for the applier.
func (w *world) release(t *testing.T, text string) string {
	t.Helper()
	rep, err := w.open(t, "proposer").Give(context.Background(), client.Message{To: w.refs["applier"], Kind: "proposal", Body: note(text)}, false)
	if err != nil || rep.Outcome == nil {
		t.Fatalf("client.Give: %+v, %v", rep, err)
	}
	if code, _, errs := w.cli(t, "answer", "--key", w.key("decider"), "--socket", w.socket, "--accord", w.accord, "--question", rep.Outcome.ReceiptID); code != 0 {
		t.Fatalf("placket answer: %d %s", code, errs)
	}
	b, err := os.ReadFile(filepath.Join(w.dir, "j", "receipts.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	l := bytes.Split(bytes.TrimSuffix(b, []byte("\n")), []byte("\n"))
	st, err := receipts.Decode(l[len(l)-1])
	if err != nil || st.Predicate.To != w.refs["applier"] || st.Predicate.Verdict != "pass" {
		t.Fatalf("the last receipt: %+v, %v", st, err)
	}
	if _, err := os.Lstat(w.held(st.ID)); err != nil {
		t.Fatalf("the release is not held: %v", err)
	}
	return st.ID
}

// reconcile runs placket reconcile over the window's journal with the state directories kept, and
// returns what it printed on standard output and standard error. With --json it must print the
// same, its object with exit besides.
func (w *world) reconcile(t *testing.T, kept ...string) (string, string) {
	t.Helper()
	code, record, errs := w.cli(t, "key", "record", "--key", w.key("mediator"))
	if code != 0 {
		t.Fatalf("placket key record: %d %s", code, errs)
	}
	med := filepath.Join(t.TempDir(), "mediator.keys")
	if err := os.WriteFile(med, []byte(record), 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(w.dir, "j", "accord"))
	if err != nil {
		t.Fatal(err)
	}
	var acc struct{ Accord, Card string }
	if err := json.Unmarshal(b, &acc); err != nil {
		t.Fatal(err)
	}
	args := []string{"reconcile", "--mediator", med, "--accord", acc.Accord, "--card", acc.Card, "--receipts", filepath.Join(w.dir, "j")}
	for _, k := range kept {
		args = append(args, "--kept", k)
	}
	code, out, errs := w.cli(t, args...)
	if code != 0 {
		t.Fatalf("placket reconcile: %d %s", code, errs)
	}
	code, j, jerrs := w.cli(t, append(args, "--json")...)
	if code != 0 || j != `{"exit":0,`+strings.TrimPrefix(out, "{") || jerrs != errs {
		t.Fatalf("placket reconcile --json: %d %q %q, without it %q %q", code, j, jerrs, out, errs)
	}
	return out, errs
}

// cli runs a command of the command line in this process and returns its exit code and what it
// printed on standard output and standard error.
func (w *world) cli(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := cli.Run(cli.Env{Now: time.Now, Rand: rand.Reader}, args, strings.NewReader(""), &out, &errb)
	return code, out.String(), errb.String()
}
