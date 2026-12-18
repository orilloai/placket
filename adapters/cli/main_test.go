package cli_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/orilloai/placket/adapters/cli"
	"github.com/orilloai/placket/adapters/keyfile"
	"github.com/orilloai/placket/core/founding"
	"github.com/orilloai/placket/core/setup"
)

// bin is the placket binary, built once for the tests that need processes of their own, with the
// race detector when the tests run under it.
var bin string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "placket-bin")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	bin = filepath.Join(dir, "placket")
	args := []string{"build", "-o", bin}
	if raceBuild {
		args = append(args, "-race")
	}
	cmd := exec.Command("go", append(args, "github.com/orilloai/placket/cmd/placket")...)
	if out, err := cmd.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "building the binary: %v\n%s", err, out)
		os.Exit(1)
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// env is the world a command runs in: the system's clock and randomness, and a wait that polls
// quickly.
func env() cli.Env {
	return cli.Env{Now: time.Now, Rand: rand.Reader, Poll: 20 * time.Millisecond}
}

// A result is what one command printed and its exit code.
type result struct {
	stdout, stderr string
	code           int
}

func (r result) String() string {
	return fmt.Sprintf("exit %d\nstdout: %s\nstderr: %s", r.code, r.stdout, r.stderr)
}

// notVerified is the line give, result and answer print on standard error before the first verdict
// they print from the window's reply, which they do not verify (commands-2).
const notVerified = cli.LineNotVerified + "\n"

// lines is what a command printed on standard error, one line each.
func (r result) lines() []string { return strings.Split(strings.TrimSuffix(r.stderr, "\n"), "\n") }

func run(t testing.TB, e cli.Env, args ...string) result {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cli.Run(e, args, strings.NewReader(""), &stdout, &stderr)
	return result{stdout.String(), stderr.String(), code}
}

// must runs a command that must exit 0, and returns what it printed.
func must(t testing.TB, args ...string) result {
	t.Helper()
	r := run(t, env(), args...)
	if r.code != 0 {
		t.Fatalf("%v: %v", args, r)
	}
	return r
}

// An accord is one Accord's files, made by the commands: keys, terms, declarations, bindings and the
// founding set, in a directory short enough for a unix socket.
type accord struct {
	dir, id, card string
	refs          map[string]string
	window        *window
	// parties are the members, by name, each of which accepts its view the first time the window
	// starts, before which the Accord is proposed (setup-contract-15).
	parties []string
}

func (a *accord) key(name string) string { return filepath.Join(a.dir, name+".key") }
func (a *accord) socket() string         { return filepath.Join(a.dir, "s") }
func (a *accord) journal() string        { return filepath.Join(a.dir, "j") }
func (a *accord) openings() string       { return filepath.Join(a.dir, "openings") }
func (a *accord) founding() string       { return filepath.Join(a.dir, "founding.json") }
func (a *accord) acceptances() string    { return filepath.Join(a.dir, "acceptances.json") }
func (a *accord) state(name string) string {
	return filepath.Join(a.dir, name+".key.state", strings.TrimPrefix(a.id, "sha256:"))
}

// record is the key record of the pair name's key file holds, as `key record` prints it, without its
// line feed (signing-5).
func (a *accord) record(t testing.TB, name string) string {
	t.Helper()
	return strings.TrimSuffix(must(t, "key", "record", "--key", a.key(name)).stdout, "\n")
}

// keys is a file of the key record of name's key file, as `key record` prints it, which verify, log
// and reconcile take as --mediator.
func (a *accord) keys(t testing.TB, name string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name+".keys")
	if err := os.WriteFile(p, []byte(a.record(t, name)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// mediatorObject is a founding set's mediator: the mediator's reference and key record, and the
// operator's reference, its window run as a process.
func (a *accord) mediatorObject(t testing.TB, operator string) string {
	t.Helper()
	return `{"actor":"` + a.refs["mediator"] + `","keys":` + a.record(t, "mediator") + `,"operator":"` + a.refs[operator] + `","runs":"process"}`
}

// as is the socket flags of a command run by name.
func (a *accord) as(name string, args ...string) []string {
	return append(append([]string(nil), args...), "--key", a.key(name), "--socket", a.socket(), "--accord", a.id)
}

// The terms of the worked example's parties, and of a note any peer gives any other.
var sixTerms = map[string]string{
	"proposer": `{"terms":[
		{"stance":"maybe","dir":"give","with":["role:applier"],"select":{"kind":["proposal"]},"resolve":{"to":["role:decider"],"timeout":3600}},
		{"stance":"want","dir":"get","with":["role:decider"],"select":{"kind":["answer","changed-version","comment"]}}]}`,
	"applier": `{"terms":[
		{"stance":"want","dir":"get","with":["role:proposer"],"select":{"kind":["proposal"]}},
		{"stance":"want","dir":"get","with":["role:decider"],"select":{"kind":["changed-version"]}}]}`,
	"decider": `{"terms":[
		{"stance":"want","dir":"give","with":["role:proposer"],"select":{"kind":["answer","changed-version","comment"]}},
		{"stance":"want","dir":"give","with":["role:applier"],"select":{"kind":["changed-version"]}}]}`,
}

const peerTerms = `{"terms":[{"stance":"want","dir":"give","with":["role:peer"],"select":{"kind":["note"]}},
	{"stance":"want","dir":"get","with":["role:peer"],"select":{"kind":["note"]}}]}`

// newAccord makes an Accord of the parties, each holding the role of its own name, or peer for a
// party with no terms of its own; mediator, operator and principal keys besides. A party's terms
// are the worked example's or those of the comment tests (commentTerms). One principal stands behind
// every party.
func newAccord(t testing.TB, parties ...string) *accord {
	t.Helper()
	return newAccordBy(t, nil, parties...)
}

// newAccordBy makes an Accord as newAccord does, but the binding of each party named in by is signed
// by the principal by names, and the policy has one entry per principal, which may grant the roles
// of the parties it binds. A party by does not name is bound by principal.
func newAccordBy(t testing.TB, by map[string]string, parties ...string) *accord {
	t.Helper()
	return newAccordWith(t, by, nil, parties...)
}

// newAccordWith makes an Accord as newAccordBy does, and the binding of each party named in more
// gives it the roles more names after its own, which the policy also holds.
func newAccordWith(t testing.TB, by map[string]string, more map[string][]string, parties ...string) *accord {
	t.Helper()
	return newAccordUntil(t, by, more, nil, parties...)
}

// newAccordUntil makes an Accord as newAccordWith does, and the binding of each party named in until
// ends at the time until names, in place of 2099-01-01T00:00:00Z.
func newAccordUntil(t testing.TB, by map[string]string, more map[string][]string, until map[string]string, parties ...string) *accord {
	t.Helper()
	principalOf := func(p string) string {
		if pr, ok := by[p]; ok {
			return pr
		}
		return "principal"
	}
	d, err := os.MkdirTemp("/tmp", "plk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(d) })
	a := &accord{dir: d, refs: map[string]string{}, parties: parties}
	if err := os.Mkdir(a.openings(), 0o700); err != nil {
		t.Fatal(err)
	}
	names := []string{"mediator", "operator", "principal", "stranger"}
	for _, p := range parties {
		if pr := principalOf(p); !contains(names, pr) {
			names = append(names, pr)
		}
	}
	for _, k := range append(names, parties...) {
		a.refs[k] = strings.TrimSpace(must(t, "key", "new", "--out", a.key(k)).stdout)
	}
	write := func(name, s string) string {
		p := filepath.Join(d, name)
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	var roles, principals []string
	grants := map[string][]string{}
	termsOf := func(p string) (string, string) {
		terms, role := sixTerms[p], p
		if more, ok := commentTerms[p]; ok {
			terms = more
		}
		if terms == "" {
			terms, role = peerTerms, "peer"
		}
		return terms, role
	}
	for _, p := range parties {
		_, role := termsOf(p)
		pr := principalOf(p)
		if !contains(principals, pr) {
			principals = append(principals, pr)
		}
		for _, r := range append([]string{role}, more[p]...) {
			if !contains(roles, r) {
				roles = append(roles, r)
			}
			if !contains(grants[pr], r) {
				grants[pr] = append(grants[pr], r)
			}
		}
	}
	var entries []any
	for _, pr := range principals {
		entries = append(entries, map[string]any{"principal": a.refs[pr], "roles": grants[pr]})
	}
	pb, _ := json.Marshal(map[string]any{"roles": roles, "principals": entries})
	policy := write("policy.json", string(pb))
	args := []string{"founding"}
	for _, p := range parties {
		terms, role := termsOf(p)
		decl := must(t, "declare", "--key", a.key(p), "--terms", write(p+".terms", terms)).stdout
		entry := must(t, "seal", "--key", a.key(p), "--declaration", write(p+".declaration", decl), "--out", a.openings()).stdout
		bindArgs := []string{"bind", "--key", a.key(principalOf(p)), "--actor", a.refs[p], "--role", role}
		for _, extra := range more[p] {
			bindArgs = append(bindArgs, "--role", extra)
		}
		end, ok := until[p]
		if !ok {
			end = "2099-01-01T00:00:00Z"
		}
		bind := must(t, append(bindArgs, "--mediator", a.refs["mediator"], "--until", end, "--policy", policy,
			"--custody", a.refs[principalOf(p)])...).stdout
		args = append(args, "--seal", write(p+".seal", entry), "--binding", write(p+".binding", bind))
	}
	args = append(args,
		"--policy", policy,
		"--mediator", write("mediator.json", a.mediatorObject(t, "operator")),
		"--card", write("card.json", must(t, "card", "--default").stdout))
	r := must(t, args...)
	write("founding.json", r.stdout)
	for _, l := range r.lines() {
		if f := strings.Fields(l); len(f) == 2 && f[0] == "accord" {
			a.id = f[1]
		} else if len(f) == 2 && f[0] == "card" {
			a.card = f[1]
		}
	}
	a.acceptOnce(t)
	return a
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// A window run in this process by the window command.
type window struct {
	cancel context.CancelFunc
	done   chan int
	stderr *syncBuffer
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}
func (s *syncBuffer) String() string { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

// start runs the Accord's window until the test ends or stop is called. It takes the
// acceptances.json beside the founding set, so it is founded at once; with that file removed, the
// Accord starts proposed.
func (a *accord) start(t testing.TB) *window {
	t.Helper()
	return a.startIn(t, env())
}

// startIn runs the Accord's window as start does, in the world e gives it, such as a clock of the
// test's own.
func (a *accord) startIn(t testing.TB, e cli.Env) *window {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan struct{})
	e.Context, e.Ready = ctx, ready
	w := &window{cancel: cancel, done: make(chan int, 1), stderr: &syncBuffer{}}
	go func() {
		w.done <- cli.Run(e, []string{"window", "--key", a.key("mediator"), "--founding", a.founding(),
			"--openings", a.openings(), "--socket", a.socket(), "--journal", a.journal()}, strings.NewReader(""), &bytes.Buffer{}, w.stderr)
	}()
	select {
	case <-ready:
	case code := <-w.done:
		t.Fatalf("the window exited %d: %s", code, w.stderr.String())
	case <-time.After(10 * time.Second):
		t.Fatal("the window did not start")
	}
	a.window = w
	t.Cleanup(func() { w.stop(t) })
	return w
}

// acceptOnce has every party accept its view in a window of its own, on a socket and journal of its
// own, which writes acceptances.json beside the founding set, and stops it: every window started
// after it is founded at once. Each party keeps its view and acceptance in its state directory.
func (a *accord) acceptOnce(t testing.TB) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan struct{})
	e := env()
	e.Context, e.Ready = ctx, ready
	done, stderr := make(chan int, 1), &syncBuffer{}
	socket := filepath.Join(a.dir, "p")
	go func() {
		done <- cli.Run(e, []string{"window", "--key", a.key("mediator"), "--founding", a.founding(), "--openings", a.openings(),
			"--socket", socket, "--journal", filepath.Join(a.dir, "pj")}, strings.NewReader(""), &bytes.Buffer{}, stderr)
	}()
	select {
	case <-ready:
	case code := <-done:
		t.Fatalf("the proposed window exited %d: %s", code, stderr.String())
	}
	a.acceptAllOn(t, socket, a.id)
	cancel()
	if code := <-done; code != 0 {
		t.Fatalf("the proposed window exited %d: %s", code, stderr.String())
	}
}

// acceptAllOn has every party view and accept its view at the window of the Accord id on the
// socket, the last of which founds the Accord.
func (a *accord) acceptAllOn(t testing.TB, socket, id string) {
	t.Helper()
	for i, p := range a.parties {
		as := []string{"--key", a.key(p), "--socket", socket, "--accord", id}
		must(t, append([]string{"view"}, as...)...)
		r := must(t, append([]string{"accept"}, as...)...)
		if last := i == len(a.parties)-1; strings.Contains(r.stderr, cli.LineFounded) != last {
			t.Fatalf("%s's acceptance: %v", p, r)
		}
	}
}

func (w *window) stop(t testing.TB) {
	if w.cancel == nil {
		return
	}
	w.cancel()
	w.cancel = nil
	select {
	case code := <-w.done:
		if code != 0 {
			t.Errorf("the window exited %d: %s", code, w.stderr.String())
		}
	case <-time.After(10 * time.Second):
		t.Error("the window did not stop")
	}
}

// question waits for the first open question the key may answer and returns its id.
func (a *accord) question(t testing.TB, who string) string {
	t.Helper()
	for i := 0; i < 500; i++ {
		r := run(t, env(), a.as(who, "questions")...)
		if r.code != 0 {
			t.Fatalf("questions: %v", r)
		}
		if l := strings.SplitN(r.stdout, "\n", 2)[0]; l != "" {
			var q struct{ ID string }
			if err := json.Unmarshal([]byte(l), &q); err != nil {
				t.Fatal(err)
			}
			return q.ID
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("no question came")
	return ""
}

// waiting is a give --wait running in the background.
type waiting chan result

// ask gives a proposal with --keep and --wait, in the background, and returns its question.
func (a *accord) ask(t testing.TB, text, topic string, more ...string) (string, waiting) {
	t.Helper()
	w := make(waiting, 1)
	args := a.as("proposer", append([]string{"give", "--to", a.refs["applier"], "--kind", "proposal", "--text", text, "--topic", topic, "--keep", "--wait"}, more...)...)
	go func() { w <- run(t, env(), args...) }()
	return a.question(t, "decider"), w
}

func (w waiting) end(t testing.TB) result {
	t.Helper()
	select {
	case r := <-w:
		return r
	case <-time.After(20 * time.Second):
		t.Fatal("the wait did not end")
	}
	return result{}
}

// drain fetches, with --keep, every delivery queued for the key.
func (a *accord) drain(t testing.TB, who string) []result {
	t.Helper()
	var out []result
	for {
		r := must(t, a.as(who, "get", "--keep")...)
		if r.stderr == "no delivery\n" {
			return out
		}
		out = append(out, r)
	}
}

// A sixRun is the worked example played in process: what each step printed, and the questions.
type sixRun struct {
	*accord
	accepted, changed, declined, open string
	steps                             map[string]result
}

// six plays the worked example's steps 1 to 9: an accept, a change with a comment, a decline with a
// comment, a proposal left open, and a restart, after which every actor fetches what is queued.
func six(t testing.TB) *sixRun {
	t.Helper()
	s := &sixRun{accord: newAccord(t, "proposer", "applier", "decider"), steps: map[string]result{}}
	s.start(t)
	var w waiting
	s.accepted, w = s.ask(t, "Rename the column total to amount.", "billing")
	s.steps["answer"] = must(t, s.as("decider", "answer", "--question", s.accepted)...)
	s.steps["accepted"] = w.end(t)
	s.steps["applier get 1"] = must(t, s.as("applier", "get", "--keep")...)
	s.changed, w = s.ask(t, "Drop the column notes.", "billing")
	s.steps["change"] = must(t, s.as("decider", "change", "--question", s.changed, "--text", "Keep notes, hidden.", "--comment", "Someone reads it.", "--keep")...)
	s.steps["changed"] = w.end(t)
	s.declined, w = s.ask(t, "Delete the table invoices.", "billing")
	s.steps["decline"] = must(t, s.as("decider", "decline", "--question", s.declined, "--comment", "Kept seven years.")...)
	s.steps["declined"] = w.end(t)
	r := run(t, env(), s.as("proposer", "give", "--to", s.refs["applier"], "--kind", "proposal", "--text", "Add an index.", "--topic", "billing", "--keep")...)
	if r.code != 4 {
		t.Fatalf("the open proposal: %v", r)
	}
	s.open = strings.TrimSpace(r.stdout[strings.LastIndex(strings.TrimSuffix(r.stdout, "\n"), "\n")+1:])
	s.window.stop(t)
	s.start(t)
	for _, who := range []string{"applier", "proposer", "decider"} {
		s.drain(t, who)
	}
	return s
}

// opens are verify's --open flags for every party's opening.
func (a *accord) opens() []string {
	var out []string
	for _, p := range a.parties {
		out = append(out, "--open", filepath.Join(a.openings(), cli.OpeningName(a.refs[p])))
	}
	return out
}

// acceptancesOf has every party accept its view of the founding set at setPath, built from the
// Accord's openings with the core alone, and writes acceptances.json's bytes to a file beside it of
// its own name; it returns the file's path. A set whose card names another module, which no window
// serves, is accepted so too.
func (a *accord) acceptancesOf(t testing.TB, setPath string) string {
	t.Helper()
	return a.acceptWith(t, setPath, setPath+".acceptances", func(p string) string { return p })
}

// falseAcceptances are the Accord's acceptances, but for who's, which signs the view of whose, and
// returns the path of their file.
func (a *accord) falseAcceptances(t testing.TB, who, whose string) string {
	t.Helper()
	return a.acceptWith(t, a.founding(), filepath.Join(a.dir, "false.acceptances"), func(p string) string {
		if p == who {
			return whose
		}
		return p
	})
}

// acceptWith writes to out the acceptances of the set at setPath, each party signing the view of the
// party viewOf names.
func (a *accord) acceptWith(t testing.TB, setPath, out string, viewOf func(string) string) string {
	t.Helper()
	return a.acceptWithAt(t, setPath, out, "2026-11-18T09:00:00Z", viewOf)
}

// acceptWithAt writes the acceptances as acceptWith does, each view built from the set as founded at
// at.
func (a *accord) acceptWithAt(t testing.TB, setPath, out, at string, viewOf func(string) string) string {
	t.Helper()
	set, err := os.ReadFile(setPath)
	if err != nil {
		t.Fatal(err)
	}
	openings := map[string][]byte{}
	for _, p := range a.parties {
		b, err := os.ReadFile(filepath.Join(a.openings(), cli.OpeningName(a.refs[p])))
		if err != nil {
			t.Fatal(err)
		}
		openings[a.refs[p]] = bytes.TrimSuffix(b, []byte("\n"))
	}
	acc, err := setup.Found(bytes.TrimSuffix(set, []byte("\n")), setup.Openings{ByActor: openings}, at)
	if err != nil {
		t.Fatal(err)
	}
	var list [][]byte
	for _, p := range a.parties {
		v, err := founding.View(acc, a.refs[viewOf(p)])
		if err != nil {
			t.Fatal(err)
		}
		k, err := keyfile.Read(a.key(p))
		if err != nil {
			t.Fatal(err)
		}
		b, err := founding.Accept(acc.ID(), v, k)
		if err != nil {
			t.Fatal(err)
		}
		list = append(list, b)
	}
	b, err := founding.Acceptances(list)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, append(b, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	return out
}
