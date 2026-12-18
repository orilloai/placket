package cli_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/orilloai/placket/adapters/cli"
	"github.com/orilloai/placket/adapters/keyfile"
	"github.com/orilloai/placket/core/composition"
	"github.com/orilloai/placket/core/receipts"
)

func (s *sixRun) reconcile(t testing.TB, kept ...string) result {
	t.Helper()
	args := []string{"reconcile", "--mediator", s.keys(t, "mediator"), "--accord", s.id, "--card", s.card, "--receipts", s.journal()}
	for _, k := range kept {
		args = append(args, "--kept", k)
	}
	return must(t, args...)
}

// TestReconcileVerifyAndCancel reconciles each actor of the worked example after its last get and
// finds nothing; then a delivered line removed is unrecorded and handed out, a pass to the applier that no journal
// line holds is removed, and an envelope no receipt echoes is missing. A cancel by its asker closes
// a question with one receipt, and by an answerer is not-an-answerer, exit 2 (maybe-6). verify --founding with
// the founding set prints the operator and the module, and with another Accord's fails founding.
func TestReconcileVerifyAndCancel(t *testing.T) {
	t.Parallel()
	s := six(t)
	for _, who := range []string{"proposer", "applier", "decider"} {
		if r := s.reconcile(t, s.state(who)); r.stdout != `{"missing":[],"removed":[],"unkept":[],"unrecorded":[]}`+"\n" || r.stderr != "nothing to reconcile\n" {
			t.Fatalf("%s: %v", who, r)
		}
	}
	applier := copyDir(t, s.state("applier"))
	p := filepath.Join(applier, "delivered.jsonl")
	b, _ := os.ReadFile(p)
	lines := strings.SplitAfter(string(b), "\n")
	_ = os.WriteFile(p, []byte(strings.Join(lines[1:], "")), 0o600)
	first, _ := receipts.Decode([]byte(strings.TrimSpace(lines[0])))
	if r := s.reconcile(t, applier); r.stderr != "unrecorded "+s.refs["applier"]+" "+first.ID+" handed-out\n" {
		t.Fatalf("a delivered line removed: %v", r)
	}

	applier = copyDir(t, s.state("applier"))
	k, err := keyfile.ReadPair(s.key("mediator"))
	if err != nil {
		t.Fatal(err)
	}
	pass, v, err := receipts.Build(receipts.Subject{Name: "proposal", Digest: strings.Repeat("ab", 32)}, receipts.Predicate{
		Accord: s.id, Card: s.card, Kind: receipts.KindCrossing, From: s.refs["proposer"], To: s.refs["applier"],
		Seq: 1, At: "2026-11-12T09:00:00Z", Envelope: receipts.Envelope{Sender: s.refs["proposer"], Seq: 50, Hash: "sha256:" + strings.Repeat("cd", 32)},
		Verdict: "pass", Reason: "ok", By: receipts.By{Decider: receipts.ByTerms},
	}, k)
	if err != nil {
		t.Fatal(err)
	}
	id := v.Statement().ID
	f, _ := os.OpenFile(filepath.Join(applier, "delivered.jsonl"), os.O_APPEND|os.O_WRONLY, 0o600)
	_, _ = f.Write(append(pass, '\n'))
	_ = f.Close()
	if r := s.reconcile(t, applier); r.stderr != "removed "+s.refs["applier"]+" "+id+"\n" {
		t.Fatalf("a delivered receipt no journal holds: %v", r)
	}

	proposer := copyDir(t, s.state("proposer"))
	f, _ = os.OpenFile(filepath.Join(proposer, "envelopes.jsonl"), os.O_APPEND|os.O_WRONLY, 0o600)
	_, _ = f.WriteString(`{"hash":"sha256:` + strings.Repeat("ef", 32) + `","seq":99}` + "\n")
	_ = f.Close()
	if r := s.reconcile(t, proposer); r.stderr != "missing "+s.refs["proposer"]+" seq 99\n" {
		t.Fatalf("an envelope no receipt echoes: %v", r)
	}

	q := s.openOne(t, "Cancel me.")
	before := strings.Count(string(s.receipts(t)), "\n")
	if r := run(t, env(), s.as("decider", "cancel", "--question", q)...); r.code != 2 || r.stderr != "rejected not-an-answerer\n" {
		t.Fatalf("the decider's cancel: %v", r)
	}
	r := must(t, s.as("proposer", "cancel", "--question", q)...)
	if !strings.HasPrefix(r.stderr, "block cancelled sha256:") || strings.Count(string(s.receipts(t)), "\n") != before+1 {
		t.Fatalf("the asker's cancel: %v", r)
	}

	r = must(t, append([]string{"verify", "--mediator", s.keys(t, "mediator"), "--receipts", s.journal(), "--founding", filepath.Join(s.dir, "founding.json")}, s.opens()...)...)
	l := r.lines()
	if l[1] != "operator "+s.refs["operator"]+" runs process" || l[2] != "module "+composition.KernelVersion+" "+composition.KernelHash() ||
		l[6] != fmt.Sprintf(cli.LineCustody, s.refs["operator"], 0, 3) ||
		l[14] != "pass 6 block 3 ask 5" || l[15] != "questions closed 5 open 0" || l[16] != "releases 2 blocked releases 0" ||
		!slices.Contains(l, fmt.Sprintf(cli.LineValid, 14, s.refs["mediator"])) || !slices.Contains(l, cli.LineConforms) {
		t.Fatalf("verify --founding: %q", l)
	}
	// One member line each, in actor-reference order, all under the one principal.
	var members []string
	for _, who := range []string{"proposer", "applier", "decider"} {
		members = append(members, "member "+s.refs[who]+" roles "+who+" principal "+s.refs["principal"])
	}
	sort.Strings(members)
	if !slices.Equal(l[3:6], members) {
		t.Fatalf("verify --founding members: %q, want %q", l[3:6], members)
	}
	other := newAccord(t, "proposer", "applier", "decider")
	if r := run(t, env(), "verify", "--mediator", s.keys(t, "mediator"), "--receipts", s.journal(), "--founding", filepath.Join(other.dir, "founding.json")); r.code != 3 || r.stderr != "error founding\n" {
		t.Fatalf("verify with another Accord's founding set: %v", r)
	}
}

// TestReconcileOneActorTwice gives reconcile the applier's state directory and a copy of it, two
// --kept whose actor files name one actor: the second is error verify kept --kept 2 actor, exit 3,
// and no list is printed (section 9, receipt-7).
func TestReconcileOneActorTwice(t *testing.T) {
	t.Parallel()
	a, _ := accepted(t)
	twin := copyDir(t, a.state("applier"))
	r := run(t, env(), "reconcile", "--mediator", a.keys(t, "mediator"), "--accord", a.id, "--card", a.card, "--receipts", a.journal(),
		"--kept", a.state("applier"), "--kept", twin)
	if r.code != cli.ExitTool || r.stdout != "" || r.stderr != "error verify kept --kept 2 actor\n" {
		t.Fatalf("one actor twice: %v", r)
	}
}

// TestReconcileSaysWhereAReleaseIs reconciles the applier's records against a journal holding a
// release to it, and says where the release is (receipt-7): unrecorded and queued while the
// journal's held/ holds it; unrecorded with neither word over a copy of receipts.jsonl alone, which
// has no held/; and, once a get without --keep has fetched it, unkept, as --json says too. A pass
// that is no release, fetched without --keep, is not unkept, and a release fetched with --keep is
// listed nowhere. A kept line that names the release over another release's body, or over its own
// body of another kind or beside a second body, does not keep it; its own as fetched does.
// A held/ that is a link is error file held, one that cannot be listed error journal held, and a
// kept.jsonl that is a link error file kept.jsonl, whether or not a release was recorded, and one
// with a line past the cap error state kept.jsonl, exit 3, and no list is printed.
func TestReconcileSaysWhereAReleaseIs(t *testing.T) {
	t.Parallel()
	a, _ := accepted(t)
	ids := journalIDs(t, a, a.journal())
	id, applier := ids[len(ids)-1], a.refs["applier"]
	rec := func(dir string, flags ...string) result {
		return run(t, env(), append([]string{"reconcile", "--mediator", a.keys(t, "mediator"), "--accord", a.id, "--card", a.card, "--receipts", dir, "--kept", a.state("applier")}, flags...)...)
	}
	if r := rec(a.journal()); r.code != 0 || r.stderr != "unrecorded "+applier+" "+id+" queued\n" ||
		r.stdout != `{"missing":[],"removed":[],"unkept":[],"unrecorded":[{"actor":"`+applier+`","queued":true,"receiptId":"`+id+`"}]}`+"\n" {
		t.Fatalf("a queued release: %v", r)
	}
	if r := rec(a.journal(), "--json"); r.code != 0 || r.stderr != "unrecorded "+applier+" "+id+" queued\n" ||
		r.stdout != `{"exit":0,"missing":[],"removed":[],"unkept":[],"unrecorded":[{"actor":"`+applier+`","queued":true,"receiptId":"`+id+`"}]}`+"\n" {
		t.Fatalf("a queued release, with --json: %v", r)
	}

	noRelease := copyDir(t, a.state("applier"))
	_ = os.Remove(filepath.Join(noRelease, "kept.jsonl"))
	if err := os.Symlink(filepath.Join(noRelease, "actor"), filepath.Join(noRelease, "kept.jsonl")); err != nil {
		t.Fatal(err)
	}
	if r := run(t, env(), "reconcile", "--mediator", a.keys(t, "mediator"), "--accord", a.id, "--card", a.card, "--receipts", a.journal(), "--kept", noRelease); r.code != cli.ExitTool || r.stdout != "" || r.stderr != "error file kept.jsonl\n" {
		t.Fatalf("a kept.jsonl that is a link, no release recorded: %v", r)
	}

	bare := t.TempDir()
	b, err := os.ReadFile(filepath.Join(a.journal(), "receipts.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bare, "receipts.jsonl"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	if r := rec(bare); r.code != 0 || r.stderr != "unrecorded "+applier+" "+id+"\n" ||
		r.stdout != `{"missing":[],"removed":[],"unkept":[],"unrecorded":[{"actor":"`+applier+`","receiptId":"`+id+`"}]}`+"\n" {
		t.Fatalf("a journal with no held/: %v", r)
	}
	if r := rec(bare, "--json"); r.code != 0 || r.stderr != "unrecorded "+applier+" "+id+"\n" ||
		r.stdout != `{"exit":0,"missing":[],"removed":[],"unkept":[],"unrecorded":[{"actor":"`+applier+`","receiptId":"`+id+`"}]}`+"\n" {
		t.Fatalf("a journal with no held/, with --json: %v", r)
	}
	linked := t.TempDir()
	_ = os.WriteFile(filepath.Join(linked, "receipts.jsonl"), b, 0o600)
	if err := os.Symlink(filepath.Join(a.journal(), "held"), filepath.Join(linked, "held")); err != nil {
		t.Fatal(err)
	}
	if r := rec(linked); r.code != cli.ExitTool || r.stdout != "" || r.stderr != "error file held\n" {
		t.Fatalf("a held/ that is a link: %v", r)
	}
	shut := copyDir(t, a.journal())
	if err := os.Chmod(filepath.Join(shut, "held"), 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(shut, "held"), 0o700) })
	if r := rec(shut); r.code != cli.ExitTool || r.stdout != "" || r.stderr != "error journal held\n" {
		t.Fatalf("a held/ that cannot be listed: %v", r)
	}

	if r := must(t, a.as("applier", "get")...); r.stdout != "Rename total.\n" {
		t.Fatalf("get: %v", r)
	}
	unkept := `"unkept":[{"actor":"` + applier + `","receiptId":"` + id + `"}],"unrecorded":[]}`
	if r := rec(a.journal()); r.code != 0 || r.stderr != "unkept "+applier+" "+id+"\n" || r.stdout != `{"missing":[],"removed":[],`+unkept+"\n" {
		t.Fatalf("a release fetched and not kept: %v", r)
	}
	if r := rec(a.journal(), "--json"); r.code != 0 || r.stderr != "unkept "+applier+" "+id+"\n" || r.stdout != `{"exit":0,"missing":[],"removed":[],`+unkept+"\n" {
		t.Fatalf("a release fetched and not kept, with --json: %v", r)
	}

	linkedKept := copyDir(t, a.state("applier"))
	_ = os.Remove(filepath.Join(linkedKept, "kept.jsonl"))
	if err := os.Symlink(filepath.Join(a.state("applier"), "delivered.jsonl"), filepath.Join(linkedKept, "kept.jsonl")); err != nil {
		t.Fatal(err)
	}
	if r := run(t, env(), "reconcile", "--mediator", a.keys(t, "mediator"), "--accord", a.id, "--card", a.card, "--receipts", a.journal(), "--kept", linkedKept); r.code != cli.ExitTool || r.stdout != "" || r.stderr != "error file kept.jsonl\n" {
		t.Fatalf("a kept.jsonl that is a link: %v", r)
	}

	must(t, a.as("decider", "give", "--to", applier, "--kind", "changed-version", "--text", "Keep total.")...)
	if r := must(t, a.as("applier", "get")...); r.stdout != "Keep total.\n" {
		t.Fatalf("get of a pass that is no release: %v", r)
	}
	if r := rec(a.journal()); r.code != 0 || r.stderr != "unkept "+applier+" "+id+"\n" || r.stdout != `{"missing":[],"removed":[],`+unkept+"\n" {
		t.Fatalf("a pass that is no release, fetched and not kept: %v", r)
	}

	q := a.openOne(t, "Rename count.")
	must(t, a.as("decider", "answer", "--question", q)...)
	if r := must(t, a.as("applier", "get", "--keep")...); r.stdout != "Rename count.\n" {
		t.Fatalf("get --keep: %v", r)
	}
	if r := rec(a.journal()); r.code != 0 || r.stderr != "unkept "+applier+" "+id+"\n" || r.stdout != `{"missing":[],"removed":[],`+unkept+"\n" {
		t.Fatalf("a release fetched and kept besides: %v", r)
	}

	ids = journalIDs(t, a, a.journal())
	keptPath := filepath.Join(a.state("applier"), "kept.jsonl")
	kb, err := os.ReadFile(keptPath)
	if err != nil {
		t.Fatal(err)
	}
	var other string
	for _, l := range strings.SplitAfter(string(kb), "\n") {
		if strings.Contains(l, `"receiptId":"`+ids[len(ids)-1]+`"`) {
			other = strings.Replace(l, ids[len(ids)-1], id, 1)
		}
	}
	if other == "" {
		t.Fatalf("no kept line of the second release: %s", kb)
	}
	if err := os.WriteFile(keptPath, append(kb, other...), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := rec(a.journal()); r.code != 0 || r.stderr != "unkept "+applier+" "+id+"\n" || r.stdout != `{"missing":[],"removed":[],`+unkept+"\n" {
		t.Fatalf("a kept line naming the release with another release's body: %v", r)
	}

	// The release's own body and salt, under its id: of another kind, or beside a second body, the
	// line keeps nothing; as it was fetched, it keeps the release.
	var salt string
	sb, _ := os.ReadFile(filepath.Join(a.state("applier"), "salts.jsonl"))
	for _, l := range strings.Split(strings.TrimSpace(string(sb)), "\n") {
		var sl struct{ ReceiptID, Salt string }
		if json.Unmarshal([]byte(l), &sl) == nil && sl.ReceiptID == id {
			salt = sl.Salt
		}
	}
	if salt == "" {
		t.Fatalf("no salt of the release: %s", sb)
	}
	var base map[string]any
	if err := json.Unmarshal([]byte(other), &base); err != nil {
		t.Fatal(err)
	}
	base["salt"], base["text"] = salt, "Rename total."
	line := func(change func(map[string]any)) []byte {
		m := maps.Clone(base)
		change(m)
		b, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		return append(b, '\n')
	}
	for name, change := range map[string]func(map[string]any){
		"another kind":  func(m map[string]any) { m["kind"] = "changed-version" },
		"a second body": func(m map[string]any) { m["raw"] = base64.StdEncoding.EncodeToString([]byte("Rename total.")) },
	} {
		forged := copyDir(t, a.state("applier"))
		f, err := os.OpenFile(filepath.Join(forged, "kept.jsonl"), os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = f.Write(line(change))
		_ = f.Close()
		if r := run(t, env(), "reconcile", "--mediator", a.keys(t, "mediator"), "--accord", a.id, "--card", a.card, "--receipts", a.journal(), "--kept", forged); r.code != 0 || r.stderr != "unkept "+applier+" "+id+"\n" {
			t.Fatalf("the release's body under %s: %v", name, r)
		}
	}
	if err := os.WriteFile(keptPath, append(append(kb, other...), line(func(map[string]any) {})...), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := rec(a.journal()); r.code != 0 || r.stderr != "nothing to reconcile\n" {
		t.Fatalf("the release kept as it was fetched: %v", r)
	}

	long := copyDir(t, a.state("applier"))
	f, err := os.OpenFile(filepath.Join(long, "kept.jsonl"), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.Write(append(bytes.Repeat([]byte("a"), 4<<20+1), '\n'))
	_ = f.Close()
	if r := run(t, env(), "reconcile", "--mediator", a.keys(t, "mediator"), "--accord", a.id, "--card", a.card, "--receipts", a.journal(), "--kept", long); r.code != cli.ExitTool || r.stdout != "" || r.stderr != "error state kept.jsonl\n" {
		t.Fatalf("a kept.jsonl with a line past the cap: %v", r)
	}
}

// TestReconcileAfterAGetThatKeeps fetches an accepted release without --keep, by a get that keeps
// it all the same: get --all, which keeps each delivery it fetches, and a get whose standard output
// fails, which keeps the body it cannot write. Each leaves a kept.jsonl line of the release, so
// reconcile lists it nowhere, unkept included, and says there is nothing to reconcile.
func TestReconcileAfterAGetThatKeeps(t *testing.T) {
	t.Parallel()
	for _, get := range []struct {
		name  string
		code  int
		fetch func(t *testing.T, a *accord) result
	}{
		{"get --all", 0, func(t *testing.T, a *accord) result { return run(t, env(), a.as("applier", "get", "--all")...) }},
		{"get to a broken output", cli.ExitTool, func(t *testing.T, a *accord) result { return runBroken(t, a.as("applier", "get")...) }},
	} {
		t.Run(get.name, func(t *testing.T) {
			t.Parallel()
			a, _ := accepted(t)
			ids := journalIDs(t, a, a.journal())
			if r := get.fetch(t, a); r.code != get.code {
				t.Fatalf("%s: %v", get.name, r)
			}
			if got := keptIDs(t, a.state("applier")); len(got) != 1 || got[0] != ids[len(ids)-1] {
				t.Fatalf("kept.jsonl holds %v, want the release %s", got, ids[len(ids)-1])
			}
			r := run(t, env(), "reconcile", "--mediator", a.keys(t, "mediator"), "--accord", a.id, "--card", a.card, "--receipts", a.journal(), "--kept", a.state("applier"))
			if r.code != 0 || r.stderr != "nothing to reconcile\n" || r.stdout != `{"missing":[],"removed":[],"unkept":[],"unrecorded":[]}`+"\n" {
				t.Fatalf("reconcile after %s: %v", get.name, r)
			}
		})
	}
}

// TestReconcileSaysWhereADirectPassIs reconciles the applier's records against a journal holding a
// direct pass to it, a changed version the decider gave, once the release before it is fetched and
// kept. The pass reads as a release does (receipt-7): unrecorded and queued while the journal's held/
// holds it, as --json says too; unrecorded and handed out over the applier's records with its
// delivered line removed once a get has fetched it. Fetched without --keep, it is not unkept, which
// names releases only.
func TestReconcileSaysWhereADirectPassIs(t *testing.T) {
	t.Parallel()
	a, _ := accepted(t)
	applier := a.refs["applier"]
	rec := func(kept string, flags ...string) result {
		return run(t, env(), append([]string{"reconcile", "--mediator", a.keys(t, "mediator"), "--accord", a.id, "--card", a.card, "--receipts", a.journal(), "--kept", kept}, flags...)...)
	}
	if r := must(t, a.as("applier", "get", "--keep")...); r.stdout != "Rename total.\n" {
		t.Fatalf("get --keep of the release: %v", r)
	}
	must(t, a.as("decider", "give", "--to", applier, "--kind", "changed-version", "--text", "Keep total.")...)
	ids := journalIDs(t, a, a.journal())
	id := ids[len(ids)-1]
	if r := rec(a.state("applier")); r.code != 0 || r.stderr != "unrecorded "+applier+" "+id+" queued\n" ||
		r.stdout != `{"missing":[],"removed":[],"unkept":[],"unrecorded":[{"actor":"`+applier+`","queued":true,"receiptId":"`+id+`"}]}`+"\n" {
		t.Fatalf("a queued direct pass: %v", r)
	}
	if r := rec(a.state("applier"), "--json"); r.code != 0 || r.stderr != "unrecorded "+applier+" "+id+" queued\n" ||
		r.stdout != `{"exit":0,"missing":[],"removed":[],"unkept":[],"unrecorded":[{"actor":"`+applier+`","queued":true,"receiptId":"`+id+`"}]}`+"\n" {
		t.Fatalf("a queued direct pass, with --json: %v", r)
	}

	if r := must(t, a.as("applier", "get")...); r.stdout != "Keep total.\n" {
		t.Fatalf("get of the direct pass: %v", r)
	}
	if r := rec(a.state("applier")); r.code != 0 || r.stderr != "nothing to reconcile\n" ||
		r.stdout != `{"missing":[],"removed":[],"unkept":[],"unrecorded":[]}`+"\n" {
		t.Fatalf("a direct pass fetched without --keep: %v", r)
	}

	cut := copyDir(t, a.state("applier"))
	p := filepath.Join(cut, "delivered.jsonl")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	all := slices.Collect(strings.Lines(string(b)))
	var kept []string
	for _, l := range all {
		if st, err := receipts.Decode([]byte(strings.TrimSpace(l))); err == nil && st.ID == id {
			continue
		}
		kept = append(kept, l)
	}
	if len(kept) != len(all)-1 {
		t.Fatalf("delivered.jsonl: %q", b)
	}
	if err := os.WriteFile(p, []byte(strings.Join(kept, "")), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := rec(cut); r.code != 0 || r.stderr != "unrecorded "+applier+" "+id+" handed-out\n" ||
		r.stdout != `{"missing":[],"removed":[],"unkept":[],"unrecorded":[{"actor":"`+applier+`","queued":false,"receiptId":"`+id+`"}]}`+"\n" {
		t.Fatalf("a direct pass handed out and never recorded: %v", r)
	}
}
