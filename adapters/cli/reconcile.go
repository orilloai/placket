package cli

import (
	"errors"
	"fmt"
	"sort"
	"strconv"

	"github.com/orilloai/placket/adapters/client"
	"github.com/orilloai/placket/adapters/internal/strict"
	"github.com/orilloai/placket/adapters/journal"
	"github.com/orilloai/placket/adapters/state"
	"github.com/orilloai/placket/core/canonical"
	"github.com/orilloai/placket/core/receipts"
)

func init() {
	commands["reconcile"] = reconcileCommand
}

// reconcileCommand is `reconcile --mediator M --accord A --card C --receipts DIR --kept DIR...`:
// receipts.Reconcile of the journal's receipts with what each state directory kept. It prints
// {"missing","removed","unkept","unrecorded"} on standard output and one line per entry on standard
// error, or that there is nothing to reconcile.
//
// An unrecorded receipt says where its delivery is, from the names in the journal's held/
// (journal.ReadHeld): queued, still held by the window, or handed out, no longer held and not in the
// state directory's delivered.jsonl, so neither holds it; with no held/, neither word. Unkept is what the protocol's lists do
// not say: each release a state directory recorded in delivered.jsonl and does not keep in
// kept.jsonl, as after a fetch cut short between the two, or a get with neither --keep nor --all
// that wrote the body where it was asked.
func reconcileCommand(r *run, args []string) int {
	fs := newFlags("reconcile")
	med, accord, card := fs.text("mediator"), fs.text("accord"), fs.text("card")
	dir := fs.text("receipts")
	var kept many
	fs.list(&kept, "kept")
	if !r.parse(fs, args) {
		return r.tool(codeUsage)
	}
	list, err := journal.ReadReceipts(*dir, r.stderr)
	if err != nil {
		return r.failed(err)
	}
	// held/ is read after receipts.jsonl: a pass journaled meanwhile wrote its held file first, and a
	// held name that no receipt read names matches nothing. It is read before the state directories,
	// so a delivery fetched meanwhile is recorded or still held.
	held, heldKnown, err := journal.ReadHeld(*dir)
	if err != nil {
		return r.failed(err)
	}
	var ks []receipts.Kept
	var ds []*state.Dir
	for _, path := range kept {
		d, err := state.Read(path)
		if err != nil {
			return r.failed(err)
		}
		envs, err := d.Envelopes()
		if err != nil {
			return r.failed(err)
		}
		del, err := d.Delivered()
		if err != nil {
			return r.failed(err)
		}
		ks = append(ks, receipts.Kept{Actor: d.Actor(), Envelopes: envs, Delivered: del})
		ds = append(ds, d)
	}
	medKeys, _, ok := readKeyRecord(*med)
	if !ok {
		return r.tool(codeFile, "mediator")
	}
	rep, err := receipts.Reconcile(medKeys, *accord, *card, list, ks)
	if err != nil {
		// A state directory whose actor file holds no actor reference: the error names the --kept
		// it came from, in order, and its actor file, never what the file holds.
		var re *receipts.Error
		if errors.As(err, &re) && re.Code == receipts.CodeKept && re.Actor == "" {
			return r.tool(codeVerify, string(re.Code), "--kept", strconv.Itoa(re.Index+1), state.FileActor)
		}
		return r.notVerified(err)
	}
	unkept, err := unkeptReleases(medKeys, list, ks, ds)
	if err != nil {
		return r.failed(err)
	}
	item := func(i receipts.Item) map[string]any {
		return map[string]any{"actor": i.Actor, "receiptId": i.ReceiptID}
	}
	items := func(l []receipts.Item) []map[string]any {
		out := []map[string]any{}
		for _, i := range l {
			out = append(out, item(i))
		}
		return out
	}
	unrecorded := []map[string]any{}
	where := make([]string, len(rep.Unrecorded))
	for n, i := range rep.Unrecorded {
		o := item(i)
		if heldKnown {
			o[memberQueued] = held[i.ReceiptID]
			where[n] = " " + wordHandedOut
			if held[i.ReceiptID] {
				where[n] = " " + wordQueued
			}
		}
		unrecorded = append(unrecorded, o)
	}
	missing := []map[string]any{}
	for _, m := range rep.Missing {
		missing = append(missing, map[string]any{"actor": m.Actor, "seq": m.Seq})
	}
	// An actor is read from a state directory's actor file, which whoever handed the directory over
	// wrote: on its way to a terminal it is escaped, as any field and any JSON of another's is.
	lists := map[string]any{wordRemoved: items(rep.Removed), wordUnrecorded: unrecorded, wordMissing: missing, wordUnkept: items(unkept)}
	line(r.stdout, r.screenJSON(canonicalJSON(lists)))
	for name, v := range lists {
		r.put(name, v)
	}
	for _, i := range rep.Removed {
		fmt.Fprintln(r.stderr, wordRemoved+" "+field(i.Actor)+" "+field(i.ReceiptID))
	}
	for n, i := range rep.Unrecorded {
		fmt.Fprintln(r.stderr, wordUnrecorded+" "+field(i.Actor)+" "+field(i.ReceiptID)+where[n])
	}
	for _, m := range rep.Missing {
		fmt.Fprintln(r.stderr, wordMissing+" "+field(m.Actor)+" seq "+strconv.FormatInt(m.Seq, 10))
	}
	for _, i := range unkept {
		fmt.Fprintln(r.stderr, wordUnkept+" "+field(i.Actor)+" "+field(i.ReceiptID))
	}
	if len(rep.Removed)+len(rep.Unrecorded)+len(rep.Missing)+len(unkept) == 0 {
		fmt.Fprintln(r.stderr, LineNothing)
	}
	return ExitOK
}

// unkeptReleases lists, for each state directory in actor-reference order, the releases it recorded
// in delivered.jsonl, in the order recorded, that its kept.jsonl does not keep: each a release
// receipt among the presented receipts (receipt-6) addressed to the directory's party. A release is
// kept by a line of kept.jsonl that keeps it as released --kept reads a part: a delivery with one
// body, whose receipt id names the release, of the release's kind, whose digest under the line's
// salt is the release's (commands-7). kept.jsonl is read a line at a time, and read even when the
// directory recorded no release, so one that cannot be read is an error either way.
//
// It is called once Reconcile has passed over the same receipts, so Verify and Releases pass too and
// their errors are not read; it verifies the list a second time, since Reconcile returns no places.
func unkeptReleases(mediator []byte, list [][]byte, ks []receipts.Kept, ds []*state.Dir) ([]receipts.Item, error) {
	verified, _ := receipts.Verify(mediator, list)
	places, _ := receipts.Releases(verified)
	release := map[string]receipts.Statement{}
	for i, p := range places {
		if p.Role == receipts.RoleRelease {
			st := verified[i].Statement()
			release[st.ID] = st
		}
	}
	order := make([]int, len(ks))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool { return canonical.Less(ks[order[i]].Actor, ks[order[j]].Actor) })
	var out []receipts.Item
	for _, n := range order {
		actor := ks[n].Actor
		var recorded []string
		for _, d := range ks[n].Delivered {
			st, err := receipts.Decode(d)
			if rel, is := release[st.ID]; err == nil && is && rel.Predicate.To == actor {
				recorded = append(recorded, st.ID)
			}
		}
		kept := map[string]bool{}
		err := ds[n].EachKept(func(l []byte) {
			if id, ok := keptRelease(l, release); ok {
				kept[id] = true
			}
		})
		if err != nil {
			return nil, err
		}
		for _, id := range recorded {
			if !kept[id] {
				out = append(out, receipts.Item{Actor: actor, ReceiptID: id})
			}
		}
	}
	return out, nil
}

// keptRelease reads a line of kept.jsonl and returns the id of the release in release it keeps, if
// it keeps one, as unkeptReleases says. A line that is no delivery, such as an answer's call or a
// part the key gave, keeps none.
func keptRelease(l []byte, release map[string]receipts.Statement) (string, bool) {
	var k keptDelivery
	if !strict.Decode(l, &k) || !k.OneBody() {
		return "", false
	}
	st, has := release[k.ReceiptID]
	salt, ok := client.SaltBytes(k.Salt)
	if !has || !ok || st.Subject.Name != k.Kind || receipts.Digest(salt, k.Bytes()) != st.Subject.Digest {
		return "", false
	}
	return k.ReceiptID, true
}
