package cli

import (
	"errors"
	"fmt"
	"sort"
	"strconv"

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
// (journal.ReadHeld): queued, still held by the window, or handed out, fetched and never recorded by
// its receiver, so no file holds it; with no held/, neither. Unkept is what the protocol's lists do
// not say: each release a state directory recorded in delivered.jsonl and holds no line of in
// kept.jsonl, as after a fetch cut short between the two, or a get without --keep.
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
	// held/ is read after receipts.jsonl, so a receipt written meanwhile is in neither, and before the
	// state directories, so a delivery fetched meanwhile is recorded or still held.
	held, heldKnown, err := journal.ReadHeld(*dir)
	if err != nil {
		return r.failed(err)
	}
	var ks []receipts.Kept
	keptIDs := map[string]map[string]bool{}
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
		parts, err := d.Kept()
		if err != nil {
			return r.failed(err)
		}
		ks = append(ks, receipts.Kept{Actor: d.Actor(), Envelopes: envs, Delivered: del})
		keptIDs[d.Actor()] = keptReceipts(parts)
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
	unkept := unkeptReleases(medKeys, list, ks, keptIDs)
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

// unkeptReleases lists, for each party in actor-reference order, the releases it recorded in
// delivered.jsonl, in the order recorded, that its kept.jsonl holds no line of: a release receipt
// among the presented receipts (receipt-6), addressed to the party, whose id no kept delivery names.
// It is called once Reconcile has passed over the same receipts, so Verify and Releases pass too and
// their errors are not read; it verifies the list a second time, since Reconcile returns no places.
// Each delivered receipt Reconcile passed decodes and is addressed to its party.
func unkeptReleases(mediator []byte, list [][]byte, ks []receipts.Kept, kept map[string]map[string]bool) []receipts.Item {
	verified, _ := receipts.Verify(mediator, list)
	places, _ := receipts.Releases(verified)
	release := map[string]bool{}
	for i, p := range places {
		if p.Role == receipts.RoleRelease {
			release[verified[i].Statement().ID] = true
		}
	}
	parties := append([]receipts.Kept(nil), ks...)
	sort.SliceStable(parties, func(i, j int) bool { return canonical.Less(parties[i].Actor, parties[j].Actor) })
	var out []receipts.Item
	for _, k := range parties {
		for _, d := range k.Delivered {
			if st, err := receipts.Decode(d); err == nil && release[st.ID] && !kept[k.Actor][st.ID] {
				out = append(out, receipts.Item{Actor: k.Actor, ReceiptID: st.ID})
			}
		}
	}
	return out
}

// keptReceipts are the ids of the receipts of the deliveries a state directory kept, from its lines
// of kept.jsonl: a line that is no delivery, such as an answer's call or a part the key gave, names
// none.
func keptReceipts(parts [][]byte) map[string]bool {
	ids := map[string]bool{}
	for _, l := range parts {
		var k keptDelivery
		if strict.Decode(l, &k) && k.ReceiptID != "" {
			ids[k.ReceiptID] = true
		}
	}
	return ids
}
