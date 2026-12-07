package cli_test

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/orilloai/placket/adapters/cli"
)

// TestCommandsAtOnce runs two give processes for one actor at once, and eight actors calling at
// once, with the race detector: the two take consecutive seqs, no give is refused envelope-sequence,
// and every chain verifies (state-lock, one-mediator-goroutine). A give the mediator rejects leaves
// seq as it was and its envelope line removed; and a delivered.jsonl that ends in a line with no
// line feed loses that line, with one line on stderr, before the next fetched receipt is written on
// a line of its own.
func TestCommandsAtOnce(t *testing.T) {
	t.Parallel()
	peers := []string{"p1", "p2", "p3", "p4", "p5", "p6", "p7", "p8"}
	a := newAccord(t, peers...)
	a.start(t)

	var procs []*exec.Cmd
	var outs []*bytes.Buffer
	for i := 0; i < 2; i++ {
		var b bytes.Buffer
		c := exec.Command(bin, a.as("p1", "give", "--to", a.refs["p2"], "--kind", "note", "--text", fmt.Sprint("note ", i))...)
		c.Stdout, c.Stderr = &b, &b
		procs, outs = append(procs, c), append(outs, &b)
	}
	for _, c := range procs {
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
	}
	for i, c := range procs {
		if err := c.Wait(); err != nil || !strings.HasPrefix(outs[i].String(), notVerified+"pass ok ") {
			t.Fatalf("give process %d: %v\n%s", i, err, outs[i])
		}
	}
	if b, _ := os.ReadFile(filepath.Join(a.state("p1"), "seq")); string(b) != "2\n" {
		t.Fatalf("seq %q", b)
	}

	var wg sync.WaitGroup
	errs := make(chan string, 64)
	for i, p := range peers {
		wg.Add(1)
		go func(p, to string) {
			defer wg.Done()
			for j := 0; j < 3; j++ {
				if r := run(t, env(), a.as(p, "give", "--to", a.refs[to], "--kind", "note", "--text", "a note")...); r.code != 0 {
					errs <- p + ": " + r.String()
				}
				if r := run(t, env(), a.as(p, "get")...); r.code != 0 {
					errs <- p + ": " + r.String()
				}
			}
		}(p, peers[(i+1)%len(peers)])
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Fatal(e)
	}
	if r := must(t, "verify", "--mediator", a.keys(t, "mediator"), "--receipts", a.journal()); !strings.Contains(r.stderr, "\n"+fmt.Sprintf(cli.LineValid, 26, a.refs["mediator"])+"\n") {
		t.Fatalf("verify: %v", r)
	}

	seq, _ := os.ReadFile(filepath.Join(a.state("p1"), "seq"))
	envs, _ := os.ReadFile(filepath.Join(a.state("p1"), "envelopes.jsonl"))
	if r := run(t, env(), a.as("p1", "give", "--to", a.refs["stranger"], "--kind", "note", "--text", "x")...); r.code != 2 || r.stderr != "rejected receiver-unknown\n" {
		t.Fatalf("a rejected give: %v", r)
	}
	seq2, _ := os.ReadFile(filepath.Join(a.state("p1"), "seq"))
	envs2, _ := os.ReadFile(filepath.Join(a.state("p1"), "envelopes.jsonl"))
	if !bytes.Equal(seq, seq2) || !bytes.Equal(envs, envs2) {
		t.Fatalf("a rejected give changed seq %q to %q, or envelopes", seq, seq2)
	}

	must(t, a.as("p3", "give", "--to", a.refs["p2"], "--kind", "note", "--text", "one more")...)
	p := filepath.Join(a.state("p2"), "delivered.jsonl")
	f, _ := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0o600)
	_, _ = f.WriteString(`{"payload":"torn`)
	_ = f.Close()
	before, _ := os.ReadFile(p)
	r := must(t, a.as("p2", "get")...)
	n := strings.Count(string(before), "\n")
	if r.lines()[0] != fmt.Sprintf("state: delivered.jsonl line %d had no line feed and was never written; removed", n+1) {
		t.Fatalf("get: %v", r)
	}
	after, _ := os.ReadFile(p)
	if !bytes.HasPrefix(after, before[:bytes.LastIndexByte(before, '\n')+1]) || strings.Count(string(after), "\n") != n+1 || !bytes.HasSuffix(after, []byte("}\n")) ||
		bytes.Contains(after, []byte("torn")) {
		t.Fatalf("delivered.jsonl: %q", after)
	}
}

// TestAWindowKilled kills a window process with SIGKILL while a question is open and a released
// proposal is not yet fetched, and starts it again: the question is closed by one receipt, an answer
// to it reaches the window, which rejects it with no-open-question, the proposal is fetched once, and
// verify passes over the journal (restart-reproducible, LOG-13, LOG-18).
func TestAWindowKilled(t *testing.T) {
	t.Parallel()
	a := newAccord(t, "proposer", "applier", "decider")
	var logs []*syncBuffer
	startProc := func() *exec.Cmd {
		b := &syncBuffer{}
		c := exec.Command(bin, "window", "--key", a.key("mediator"), "--founding", filepath.Join(a.dir, "founding.json"), "--openings", a.openings(), "--socket", a.socket(), "--journal", a.journal())
		c.Stderr = b
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		logs = append(logs, b)
		for i := 0; i < 1000; i++ {
			if r := run(t, env(), a.as("decider", "questions")...); r.code == 0 {
				return c
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("the window did not start")
		return nil
	}
	c := startProc()
	released := a.openOne(t, "Rename total.")
	must(t, a.as("decider", "answer", "--question", released)...)
	open := a.openOne(t, "Drop notes.")
	before := strings.Count(string(a.receipts(t)), "\n")
	if err := c.Process.Signal(syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	_ = c.Wait()
	c = startProc()
	defer func() { _ = c.Process.Signal(syscall.SIGTERM); _ = c.Wait() }()
	lines := strings.Split(strings.TrimSpace(string(a.receipts(t))), "\n")
	if len(lines) != before+1 {
		t.Fatalf("%d receipts after the restart, %d before", len(lines), before)
	}
	r := run(t, env(), a.as("proposer", "result", "--question", open)...)
	if r.code != 1 || !regexp.MustCompile(`^not verified\nundeliverable `+receiptID+`\n$`).MatchString(r.stderr) {
		t.Fatalf("result: %v", r)
	}
	if r := run(t, env(), a.as("decider", "answer", "--question", open)...); r.code != 2 || r.stderr != "rejected no-open-question\n" {
		t.Fatalf("an answer after the restart: %v", r)
	}
	got := a.drain(t, "applier")
	if len(got) != 1 || got[0].stdout != "Rename total.\n" {
		t.Fatalf("the applier fetched %v", got)
	}
	if r := must(t, "verify", "--mediator", a.keys(t, "mediator"), "--receipts", a.journal()); !slices.Contains(r.lines(), fmt.Sprintf(cli.LineValid, before+1, a.refs["mediator"])) {
		t.Fatalf("verify: %v", r)
	}
	if !strings.Contains(logs[1].String(), "reloaded block undeliverable ") {
		t.Fatalf("the restarted window: %s", logs[1])
	}
}

// TestAGetToAClosedPipe runs the get process with standard output a pipe whose reader has closed:
// the process is not killed by the signal a closed pipe sends, but exits 3 with error file kept on
// standard error, and kept.jsonl holds the delivery.
func TestAGetToAClosedPipe(t *testing.T) {
	t.Parallel()
	a := newAccord(t, "p1", "p2")
	a.start(t)
	ids := give(t, a, []string{"one"})
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	_ = pr.Close()
	var stderr bytes.Buffer
	c := exec.Command(bin, a.as("p2", "get")...)
	c.Stdout, c.Stderr = pw, &stderr
	err = c.Run()
	_ = pw.Close()
	var ee *exec.ExitError
	if !errors.As(err, &ee) || ee.ExitCode() != 3 || !strings.HasSuffix(stderr.String(), "\nerror file kept\n") {
		t.Fatalf("get to a closed pipe: %v\n%s", err, stderr.String())
	}
	if got := keptIDs(t, a.state("p2")); len(got) != 1 || got[0] != ids[0] {
		t.Fatalf("kept.jsonl holds %v, want %v", got, ids)
	}
}
