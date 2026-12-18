package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/orilloai/placket/adapters/client"
	"github.com/orilloai/placket/adapters/local"
	"github.com/orilloai/placket/core/founding"
	"github.com/orilloai/placket/core/receipts"
	"github.com/orilloai/placket/core/setup"
)

func init() {
	commands["watch"] = watchCommand
}

// A sighting is a question one watched mediator showed, the id of one it showed that is not the part
// its ask's receipt names, or the failure that ended its loop.
type sighting struct {
	label     string
	q         local.Asked
	change    bool
	misstated string
	rep       local.Reply
	err       error
}

// watchCommand is `watch --label L... [--count N] [--json]`: it waits on the questions of each
// mediator named, at once, and prints each new question once, as it opens: a block of its id, the
// label, its kind, asker and deadline, then the placket answer, change and decline lines for it, each
// naming the label as given, ready to run once its text is filled in. The change line is left out
// where the label's kept view blocks a changed version to the asker: where its row of the kind
// changed-version given to the asker is not crosses, or it has no such row (changeCrosses). It never
// answers, signs nothing and writes nothing to a state directory. Each label's loop calls questions with the longest
// wait, after the cursor of its last reply, so it waits instead of asking again, and holds no lock
// (state-lock). A question already printed is not printed again; it keeps no state between runs, so
// after a restart it prints the questions still open again. With --count it exits 0 once it has
// printed N; it runs until interrupted otherwise, and exits 0 then. The first failure of any label's
// loop, a refusal or an error, ends it with that refusal's or error's exit. A question the window
// shows that is not the part its ask's receipt names is not printed: watch says so on standard error,
// once, with LineMisstated, and goes on. A question it cannot write to standard output, as when the
// pipe's reader has gone, ends it, tool error file.
//
// With --json each question is one object on a line of its own, as it opens: label, id, kind, asker,
// deadline, form, the part as questions shows it, and commands, the three lines, the change line
// whatever the view says (section 11); the command's
// object follows when it exits.
func watchCommand(r *run, args []string) int {
	fs := newFlags("watch")
	var labels many
	fs.list(&labels, "label")
	count := fs.number("count")
	// --label is required, and checked here: a watch with none prints only error usage.
	if !r.parse(fs, args) || len(labels) == 0 || *count < 0 {
		return r.tool(codeUsage)
	}
	cfg, err := r.config()
	if err != nil {
		return r.failed(err)
	}
	var clients []*client.Client
	for _, l := range labels {
		m, err := cfg.Find(l)
		if err != nil {
			return r.failed(err)
		}
		c, err := client.Open(m, client.Options{Now: r.env.Now, Rand: r.env.Rand, Stderr: r.stderr})
		if err != nil {
			return r.failed(err)
		}
		clients = append(clients, c)
	}
	ctx, stop := context.WithCancel(r.env.Context)
	var wg sync.WaitGroup
	// Every loop is this command's: it stops them and waits for each before it returns
	// (goroutines-owned).
	defer func() {
		stop()
		wg.Wait()
	}()
	seen := make(chan sighting)
	for i, c := range clients {
		wg.Add(1)
		go func() {
			defer wg.Done()
			watchOne(ctx, labels[i], c, seen)
		}()
	}
	printed := 0
	for {
		select {
		case <-r.env.Context.Done():
			return ExitOK
		case s := <-seen:
			if s.err != nil {
				return r.failed(s.err)
			}
			if code, refused := r.refusal(s.rep); refused {
				return code
			}
			if s.misstated != "" {
				fmt.Fprintf(r.stderr, LineMisstated+"\n", s.label, field(s.misstated))
				continue
			}
			// With its output closed, as when its reader has gone, watch has no one to show a
			// question to, so it ends.
			if !r.printQuestion(s.label, s.q, s.change) {
				return r.tool(codeFile)
			}
			if printed++; *count > 0 && printed == *count {
				return ExitOK
			}
		}
	}
}

// watchOne is one label's loop: questions with the longest wait, after the last reply's cursor, each
// new question sent on seen once, and the id of each the window showed that is not its ask's part,
// once too, with whether a changed version to its asker can cross, by the view kept when the loop
// starts. It ends when ctx does, on a closed Accord, which opens no question, and after sending a
// failure.
func watchOne(ctx context.Context, label string, c *client.Client, seen chan<- sighting) {
	crosses := changeCrosses(c)
	send := func(s sighting) bool {
		select {
		case seen <- s:
			return true
		case <-ctx.Done():
			return false
		}
	}
	printed, misstated := map[string]bool{}, map[string]bool{}
	cursor := ""
	for {
		shown, err := c.Questions(ctx, local.MaxWait, cursor)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			send(sighting{label: label, err: err})
			return
		}
		if _, _, refused := client.Refused(shown.Reply); refused {
			send(sighting{label: label, rep: shown.Reply})
			return
		}
		for _, id := range shown.Misstated {
			if misstated[id] {
				continue
			}
			misstated[id] = true
			if !send(sighting{label: label, misstated: id}) {
				return
			}
		}
		for _, q := range shown.Questions {
			if printed[q.ID] {
				continue
			}
			printed[q.ID] = true
			if !send(sighting{label: label, q: q, change: crosses(q.Asker)}) {
				return
			}
		}
		if shown.Close != nil {
			return
		}
		cursor = shown.Cursor
	}
}

// changeCrosses reads the client's kept view, once, with no lock and writing nothing (state-lock), and
// says of an asker whether a changed version given to it can cross, as viewCrosses reads the view.
// With no view kept, or one that cannot be read, every asker may be offered a change.
func changeCrosses(c *client.Client) func(asker string) bool {
	b, ok, err := c.Dir().View()
	if err != nil || !ok {
		return func(string) bool { return true }
	}
	return viewCrosses(b, c.Accord(), c.Reference())
}

// viewCrosses reads view, a key's kept view, which may hold any bytes, and says of an asker whether a
// changed version given to it can cross: the view has a crossing row with that counterpart, dir give,
// kind changed-version and outcome crosses (setup-contract-14). An asked row is no such row, since a
// part formed on it is blocked (composition-5). A view that does not decode, or is not viewer's view
// of accord, says nothing otherwise, and every asker may be offered a change.
func viewCrosses(view []byte, accord, viewer string) func(asker string) bool {
	var v struct {
		Accord    string `json:"accord"`
		Viewer    string `json:"viewer"`
		Crossings []struct {
			Counterpart string `json:"counterpart"`
			Dir         string `json:"dir"`
			Kind        string `json:"kind"`
			Outcome     string `json:"outcome"`
		} `json:"crossings"`
	}
	if json.Unmarshal(view, &v) != nil || v.Accord != accord || v.Viewer != viewer {
		return func(string) bool { return true }
	}
	to := map[string]bool{}
	for _, row := range v.Crossings {
		if row.Dir == setup.DirGive && row.Kind == receipts.NameChanged && row.Outcome == founding.Crosses {
			to[row.Counterpart] = true
		}
	}
	return func(asker string) bool { return to[asker] }
}

// answerLines are the commands that answer a question of the mediator named label.
func answerLines(label, id string) []string {
	at := "--label " + label + " --question " + id
	return []string{"placket answer " + at, "placket change " + at + " --text TEXT", "placket decline " + at + " --comment TEXT"}
}

// printQuestion prints one question watch shows: as a block on standard output, each field another
// party wrote escaped, with the change line only when change, or with --json as one object on a line
// of its own, its commands the three lines. It reports whether it was written.
func (r *run) printQuestion(label string, q local.Asked, change bool) bool {
	lines := answerLines(label, q.ID)
	if r.asJSON {
		o := map[string]any{"label": label, "id": q.ID, "kind": q.Kind, "asker": q.Asker, "deadline": q.Deadline, "form": q.Form,
			"commands": map[string]any{"answer": lines[0], "change": lines[1], "decline": lines[2]}}
		switch {
		case q.Message != nil:
			o["message"] = *q.Message
		case q.Size != nil:
			o["size"] = *q.Size
		}
		_, err := r.realOut.Write(append(append([]byte(nil), r.screenJSON(canonicalJSON(o))...), '\n'))
		return err == nil
	}
	if !change {
		lines = []string{lines[0], lines[2]}
	}
	_, err := fmt.Fprintln(r.stdout, "question "+q.ID+"\n"+"label "+label+"\n"+"kind "+field(q.Kind)+"\n"+"asker "+field(q.Asker)+"\n"+
		"deadline "+field(q.Deadline)+"\n"+strings.Join(lines, "\n")+"\n")
	return err == nil
}
