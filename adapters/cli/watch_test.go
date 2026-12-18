package cli_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/orilloai/placket/adapters/cli"
	"github.com/orilloai/placket/adapters/keyfile"
	"github.com/orilloai/placket/adapters/local"
)

// A proc is a command that runs until it ends or is stopped, in this process: its output as it
// comes, and its exit code once it ends.
type proc struct {
	cancel         context.CancelFunc
	done           chan int
	stdout, stderr *syncBuffer
	code           int
	ended          bool
}

// background runs a command with stdin until it ends or the test does.
func background(t testing.TB, e cli.Env, stdin io.Reader, args ...string) *proc {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	e.Context = ctx
	p := &proc{cancel: cancel, done: make(chan int, 1), stdout: &syncBuffer{}, stderr: &syncBuffer{}}
	go func() { p.done <- cli.Run(e, args, stdin, p.stdout, p.stderr) }()
	t.Cleanup(func() { p.stop(t) })
	return p
}

// startWith runs a window command with e and waits until it listens.
func startWith(t testing.TB, e cli.Env, args ...string) *proc {
	t.Helper()
	ready := make(chan struct{})
	e.Ready = ready
	p := background(t, e, strings.NewReader(""), args...)
	select {
	case <-ready:
	case code := <-p.done:
		t.Fatalf("the window exited %d: %s", code, p.stderr.String())
	case <-time.After(10 * time.Second):
		t.Fatal("the window did not start")
	}
	return p
}

// wait waits for the command to end, at most d, and returns its exit code.
func (p *proc) wait(t testing.TB, d time.Duration) int {
	t.Helper()
	if p.ended {
		return p.code
	}
	select {
	case p.code = <-p.done:
		p.ended = true
		return p.code
	case <-time.After(d):
		t.Fatalf("the command did not end; stdout %s; stderr %s", p.stdout.String(), p.stderr.String())
	}
	return 0
}

func (p *proc) stop(t testing.TB) {
	p.cancel()
	if !p.ended {
		p.wait(t, 10*time.Second)
	}
}

// until waits, at most 10 seconds, for the command's standard output to hold n lines.
func (p *proc) until(t testing.TB, n int) []string {
	t.Helper()
	for i := 0; i < 1000; i++ {
		if s := p.stdout.String(); strings.Count(s, "\n") >= n {
			return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no %d lines came: %q", n, p.stdout.String())
	return nil
}

// TestWatchPrintsEachQuestionOnce watches the decider's label while two proposals are asked: it
// prints two blocks, each with the label, kind, asker and deadline and the lines that answer it, and
// with --count 2 then exits 0. The printed answer line runs as printed and closes its question; a
// question printed is not printed again. With --json each question is one object.
func TestWatchPrintsEachQuestionOnce(t *testing.T) {
	t.Parallel()
	a := newAccord(t, "proposer", "applier", "decider")
	a.start(t)
	e, _ := labelsEnv(t, a.entry("decider", "approve"), a.entry("proposer", "merge"))
	w := background(t, e, strings.NewReader(""), "watch", "--label", "approve", "--count", "2")
	j := background(t, e, strings.NewReader(""), "watch", "--label", "approve", "--count", "2", "--json")
	time.Sleep(300 * time.Millisecond)
	var asked []string
	for _, text := range []string{"One.", "Two."} {
		g := run(t, e, "give", "--label", "merge", "--to", a.refs["applier"], "--kind", "proposal", "--text", text)
		if g.code != 4 {
			t.Fatalf("give: %v", g)
		}
		asked = append(asked, last(g.stdout))
		w.until(t, 9*len(asked))
	}
	if code := w.wait(t, 10*time.Second); code != 0 {
		t.Fatalf("watch exited %d: %s", code, w.stderr.String())
	}
	blocks := strings.Split(strings.TrimSuffix(w.stdout.String(), "\n\n"), "\n\n")
	if len(blocks) != 2 {
		t.Fatalf("watch printed %d blocks: %q", len(blocks), w.stdout.String())
	}
	for i, b := range blocks {
		l := strings.Split(b, "\n")
		at := "--label approve --question " + asked[i]
		want := []string{"question " + asked[i], "label approve", "kind proposal", "asker " + a.refs["proposer"]}
		if len(l) != 8 || strings.Join(l[:4], "\n") != strings.Join(want, "\n") || !strings.HasPrefix(l[4], "deadline 20") ||
			l[5] != "placket answer "+at || l[6] != "placket change "+at+" --text TEXT" || l[7] != "placket decline "+at+" --comment TEXT" {
			t.Fatalf("block %d: %q", i, b)
		}
		if i == 0 {
			if r := run(t, e, strings.Fields(l[5])[1:]...); r.code != 0 || !strings.HasPrefix(r.stderr, notVerified+"pass ") {
				t.Fatalf("the printed answer line: %v", r)
			}
		}
	}
	if code := j.wait(t, 10*time.Second); code != 0 {
		t.Fatalf("watch --json exited %d", code)
	}
	lines := strings.Split(strings.TrimSuffix(j.stdout.String(), "\n"), "\n")
	if len(lines) != 3 || lines[2] != `{"exit":0}` {
		t.Fatalf("watch --json printed %q", lines)
	}
	for i, l := range lines[:2] {
		var o struct {
			Label, ID, Kind, Message string
			Commands                 map[string]string
		}
		if err := json.Unmarshal([]byte(l), &o); err != nil || o.Label != "approve" || o.ID != asked[i] || o.Kind != "proposal" ||
			o.Commands["answer"] != "placket answer --label approve --question "+asked[i] {
			t.Fatalf("object %d: %s, %v", i, l, err)
		}
	}
	// A watch started now prints only the question still open: the first was answered.
	again := background(t, e, strings.NewReader(""), "watch", "--label", "approve", "--count", "1")
	if code := again.wait(t, 10*time.Second); code != 0 || !strings.HasPrefix(again.stdout.String(), "question "+asked[1]+"\n") {
		t.Fatalf("a second watch: %d, %q", code, again.stdout.String())
	}
}

// shownQuestions is the questions a window shows name's key, as its reply carries them.
func shownQuestions(t testing.TB, a *accord, name string) []any {
	t.Helper()
	k, err := keyfile.Read(a.key(name))
	if err != nil {
		t.Fatal(err)
	}
	call, err := local.SignCall(k, local.OpQuestions, a.id, time.Now(), []byte(strings.Repeat("n", 16)), nil)
	if err != nil {
		t.Fatal(err)
	}
	c, err := net.Dial("unix", a.socket())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.Write(append(call, '\n')); err != nil {
		t.Fatal(err)
	}
	b, err := bufio.NewReader(c).ReadBytes('\n')
	if err != nil {
		t.Fatal(err)
	}
	var rep struct{ Questions []any }
	if err := json.Unmarshal(b, &rep); err != nil {
		t.Fatal(err)
	}
	return rep.Questions
}

// TestWatchSaysWhatTheWindowMisstates watches a window that shows two questions, the first under a
// salt that does not make its ask's receipt's digest: watch prints the second, says once on standard
// error that it left the first out, with its label and id, and exits 0 at --count 1.
func TestWatchSaysWhatTheWindowMisstates(t *testing.T) {
	t.Parallel()
	a := newAccord(t, "proposer", "applier", "decider")
	a.start(t)
	q1, q2 := a.openOne(t, "One."), a.openOne(t, "Two.")
	shown := shownQuestions(t, a, "decider")
	if len(shown) != 2 {
		t.Fatalf("the window shows %d questions", len(shown))
	}
	shown[0].(map[string]any)["salt"] = strings.Repeat("ab", 32)
	f := newFakeWindow(t, a.dir)
	f.set(t, map[string]any{"ok": true, "questions": shown, "cursor": "c"})
	entry := a.entry("decider", "approve")
	entry["socket"] = f.socket
	e, _ := labelsEnv(t, entry)
	w := background(t, e, strings.NewReader(""), "watch", "--label", "approve", "--count", "1")
	if code := w.wait(t, 10*time.Second); code != 0 || !strings.HasPrefix(w.stdout.String(), "question "+q2+"\n") ||
		strings.Contains(w.stdout.String(), q1) {
		t.Fatalf("watch: %d, %q", code, w.stdout.String())
	}
	if got, want := w.stderr.String(), fmt.Sprintf(cli.LineMisstated+"\n", "approve", q1); got != want {
		t.Fatalf("watch said %q, want %q", got, want)
	}
}

// TestWatchEndsWhenItsOutputCloses watches with --count 2, with and without --json, while one
// question is open and standard output fails every write, as a pipe whose reader has gone: watch
// does not wait for a second question it could not print either, but ends at the first, tool error
// file, exit 3.
func TestWatchEndsWhenItsOutputCloses(t *testing.T) {
	t.Parallel()
	a := newAccord(t, "proposer", "applier", "decider")
	a.start(t)
	a.openOne(t, "One.")
	e, _ := labelsEnv(t, a.entry("decider", "approve"))
	for _, args := range [][]string{{"watch", "--label", "approve", "--count", "2"}, {"watch", "--label", "approve", "--count", "2", "--json"}} {
		done := make(chan result, 1)
		go func() {
			var stderr bytes.Buffer
			code := cli.Run(e, args, strings.NewReader(""), brokenWriter{}, &stderr)
			done <- result{"", stderr.String(), code}
		}()
		select {
		case r := <-done:
			if r.code != 3 || r.stderr != "error file\n" {
				t.Fatalf("%v: %v", args, r)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("%v went on with its output closed", args)
		}
	}
}

// watchBlock runs watch --count 1 on the label, with --json when asJSON, gives one part from the
// asker's label to the receiver once it watches, and returns what watch printed, which it must end
// with exit 0.
func watchBlock(t *testing.T, e cli.Env, label, asker, to, kind string, asJSON bool) string {
	t.Helper()
	args := []string{"watch", "--label", label, "--count", "1"}
	if asJSON {
		args = append(args, "--json")
	}
	w := background(t, e, strings.NewReader(""), args...)
	time.Sleep(300 * time.Millisecond)
	if g := run(t, e, "give", "--label", asker, "--to", to, "--kind", kind, "--text", "Take it."); g.code != 4 {
		t.Fatalf("give: %v", g)
	}
	if code := w.wait(t, 10*time.Second); code != 0 {
		t.Fatalf("watch exited %d: %s", code, w.stderr.String())
	}
	return w.stdout.String()
}

// TestWatchOffersChangeOnlyWhereTheViewLetsItCross watches the person of init approve, whose kept
// view lets a changed version cross to the agent: the block has the answer, change and decline
// lines. On init merge the person's view has no changed-version row to the agent, and on an Accord
// whose decider's view has that row asked, a version to the asker cannot cross: both blocks leave
// the change line out, and watch --json still holds commands.change; so does a view whose row to the
// asker is blocked, or is one the decider gets. With no view kept, one that cannot be read, one of
// another key and one of another Accord, the change line is printed.
func TestWatchOffersChangeOnlyWhereTheViewLetsItCross(t *testing.T) {
	t.Parallel()
	// block checks that out is one question's block of the label, of the kind and asker, with the
	// change line or not.
	block := func(out, label, kind, asker string, change bool) {
		t.Helper()
		l := strings.Split(strings.TrimSuffix(out, "\n\n"), "\n")
		q := strings.TrimPrefix(l[0], "question ")
		at := "--label " + label + " --question " + q
		want := []string{"placket answer " + at}
		if change {
			want = append(want, "placket change "+at+" --text TEXT")
		}
		want = append(want, "placket decline "+at+" --comment TEXT")
		if len(l) != 5+len(want) || !strings.HasPrefix(l[0], "question sha256:") || l[1] != "label "+label ||
			l[2] != "kind "+kind || l[3] != "asker "+asker || !strings.HasPrefix(l[4], "deadline 20") || strings.Join(l[5:], "\n") != strings.Join(want, "\n") ||
			strings.Count(out, "\n\n") != 1 || !strings.HasSuffix(out, "\n\n") {
			t.Fatalf("watch --label %s printed %q, want the change line %v", label, out, change)
		}
	}
	// initThenWatch runs init of the example, starts its window, and watches its person while its
	// agent gives the applier a part of the kind; it returns what watch printed and the agent's
	// reference.
	initThenWatch := func(example string, kind string, asJSON bool) (string, string) {
		t.Helper()
		e, _ := labelsEnv(t)
		got, _ := initRun(t, e, example)
		startLine(t, e, got.Accords[0].Window)
		refs := map[string]string{}
		for _, p := range got.Accords[0].Parties {
			refs[p.Role] = p.Actor
		}
		return watchBlock(t, e, example+"-person", example+"-agent", refs["applier"], kind, asJSON), refs["agent"]
	}
	out, agent := initThenWatch("approve", "proposal", false)
	block(out, "approve-person", "proposal", agent, true)
	out, agent = initThenWatch("merge", "merge", false)
	block(out, "merge-person", "merge", agent, false)

	// With --json, commands keeps the change line, as on a view that lets it cross.
	out, _ = initThenWatch("merge", "merge", true)
	l := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	var o struct {
		ID       string
		Commands map[string]string
	}
	if len(l) != 2 || l[1] != `{"exit":0}` || json.Unmarshal([]byte(l[0]), &o) != nil {
		t.Fatalf("watch --json on merge printed %q", l)
	}
	at := "--label merge-person --question " + o.ID
	if want := map[string]string{
		"answer":  "placket answer " + at,
		"change":  "placket change " + at + " --text TEXT",
		"decline": "placket decline " + at + " --comment TEXT",
	}; !maps.Equal(o.Commands, want) {
		t.Fatalf("watch --json on merge: commands %q, want %q", o.Commands, want)
	}

	// A decider whose view has the changed version to the proposer asked.
	asked := newAccord(t, "offers", "takes", "weighs", "referee")
	asked.start(t)
	view, err := os.ReadFile(filepath.Join(asked.state("weighs"), "view.json"))
	if err != nil || !strings.Contains(string(view), `"counterpart":"`+asked.refs["offers"]+`","dir":"give","kind":"changed-version","outcome":"asked"`) {
		t.Fatalf("the decider's view: %s, %v", view, err)
	}
	e, _ := labelsEnv(t, asked.entry("weighs", "weighs"), asked.entry("offers", "offers"))
	block(watchBlock(t, e, "weighs", "offers", asked.refs["takes"], "proposal", false), "weighs", "proposal", asked.refs["offers"], false)

	// The worked example's decider, whose view lets the version cross, but which keeps a view this
	// watch cannot use.
	a := newAccord(t, "proposer", "applier", "decider")
	a.start(t)
	e, _ = labelsEnv(t, a.entry("decider", "approve"), a.entry("proposer", "merge"))
	kept := filepath.Join(a.state("decider"), "view.json")
	own, err := os.ReadFile(kept)
	if err != nil {
		t.Fatal(err)
	}
	other, err := os.ReadFile(filepath.Join(a.state("applier"), "view.json"))
	if err != nil {
		t.Fatal(err)
	}
	row := `"counterpart":"` + a.refs["proposer"] + `","dir":"give","kind":"changed-version","outcome":`
	blocked := strings.Replace(string(own), row+`"crosses"`, row+`"blocked"`, 1)
	if blocked == string(own) {
		t.Fatalf("the decider's view has no crossing row: %s", own)
	}
	gotten := strings.Replace(string(own), row+`"crosses"`, `"counterpart":"`+a.refs["proposer"]+`","dir":"get","kind":"changed-version","outcome":"crosses"`, 1)
	elsewhere := strings.Replace(blocked, a.id, "sha256:"+strings.Repeat("ab", 32), 1)
	for _, c := range []struct {
		name   string
		view   string
		change bool
	}{
		{"its own view, the row blocked", blocked, false},
		{"its own view, the row one the decider gets", gotten, false},
		{"no view", "", true},
		{"a view that is not JSON", "{\n", true},
		{"the view of another key", string(other), true},
		{"a view of another Accord", elsewhere, true},
	} {
		if err := os.Remove(kept); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if c.view != "" {
			if err := os.WriteFile(kept, []byte(c.view), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		out := watchBlock(t, e, "approve", "merge", a.refs["applier"], "proposal", false)
		if strings.Contains(out, "\nplacket change ") != c.change {
			t.Fatalf("%s: %q", c.name, out)
		}
		block(out, "approve", "proposal", a.refs["proposer"], c.change)
		// The question stays open, so the next watch would print it first: close it.
		q := strings.TrimPrefix(strings.SplitN(out, "\n", 2)[0], "question ")
		must(t, a.as("decider", "decline", "--question", q, "--comment", "No.")...)
	}
}
