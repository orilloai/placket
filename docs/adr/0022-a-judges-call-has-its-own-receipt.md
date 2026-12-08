# 0022. A judge's call has its own receipt

Status: accepted. Date: 2026-12-08. Changes records 0002, 0008, 0009 and 0013.

## Context

Every receipt already says who decided it (record 0009, receipt-11): the terms, a judge by its card name, an answer call, which a person signs, or the mediator with its event. A reader of a receipt can tell the rules from a judge from a person. Nothing here changes that.

What a judge said is not in any receipt. A receipt a judge decided names the judge, and the judge's record goes in `judged/`, a file of content that no reader of receipts opens and that may be removed at any time. So a judge that said nothing, below its threshold, out of time or in error, leaves no signed trace; neither does every judge asked before the one that decided, nor an advise judge, which decides nothing. An advise judge's record is written after the give's reply, and a crash before it loses the record. A reader of the journal cannot tell that a judge was asked at all unless it decided.

An Accord can run with no judge. The card's `judges` may be empty (setup-contract-4), and a term that lists no judge sends every maybe to a person. That holds in protocol 0.1 already; it needs no setting of its own.

## Decision

### The judgment receipt

- **A receipt has a third kind, `judgment`**, beside `crossing` and `resolution`. The mediator writes one for each judge it asked about a give, in the order asked, and for nothing else. A raw body is sent to no judge, so it has none.
- **Only a judge asked.** A judge the window never called, because the decide judges' budget ran out before its turn, makes no call and gets no receipt; its record in `judged/` says timeout.
- **What it states.** `from` and `to` are the give's sender and receiver, and it chains in their pair (receipt-5). Its subject is the given part, and its envelope the give's. Its `at` is the time the give arrived, the same as the give's receipt. Its `verdict` is what the judge said: `pass`, `block`, or `none` when it said neither, or said one below its threshold, or failed, or ran out of time. Its `reason` is the use the agreed rule grants the judge, `decide` or `advise`. Its `by` is the judge, `{"judge":"<card name>"}`. It holds no score, threshold or output: those stay in `judged/`.
- **The verdict is the mediator's word.** The judge signs nothing. The receipt says what the mediator took the judge to have said, as a receipt a judge decided always has (threat model, L17). The spec's text for the field says so.
- **Decide judges' receipts come before the give's.** The mediator is given the calls of the give's decide judges, in the order asked. It writes a judgment receipt for each that names a judge the agreed rule lists to decide, up to and including the first that passes or blocks, and then the give's crossing receipt, all in one operation and before any state changes. That first pass or block is the judgment composition reads (composition-7). Any other call is none and gets no receipt, as composition-7 already makes it none: a judge the rule lists only to advise, a judge the rule does not list, or a call after the one that decided.
- **Advise judges' receipts come after.** An advise run ends after the give's reply. The mediator is then given the advise calls with the id of the give's receipt, and writes a judgment receipt for each that names a judge the agreed rule lists to advise, at the give's `at`. Once the Accord is closed it writes none: a closed Accord writes nothing more (close-3), and a verifier lets no receipt follow its close (close-4). A run the window's stop cuts short writes none.
- **A judgment receipt queues nothing, closes nothing and echoes nothing.** It carries the give's envelope, so a reader can match it to the give, but it is not that envelope's echo (crossing-5, receipt-7): a sender whose give's receipt was cut still finds that give missing. Nor does it accept that envelope: a mediator that restarts reads each sender's highest accepted `seq` from the receipts that decided its gives, so a give whose judgment receipts reached the journal and whose own receipt did not is still undecided, and the sender may give it again (crossing-4). Those receipts then record an attempt that decided nothing. A give given again is judged again, and its judgment receipts are written in the same operation as its own receipt, right before it and at its own `at`. A judgment receipt belongs to no question (receipt-6), and a close's `unfetched` never names it.

### Who checks it

- **The verifier's statement row** takes, for a judgment receipt, a verdict `pass`, `block` or `none`, a reason `decide` or `advise`, and only a judge as its decider (receipt-4, receipt-11).
- **Conformance's decision row** checks that the judge it names is one the agreed rule of the give's crossing lists, with the use its reason names, the rule found by composition with no judgment (composition-7). A judge the rule does not list, or lists with the other use, is `decision`.
- **A member's view** reads a judgment receipt of its own give against the row the give falls under: it matches only an `asked` row that lists the judge with that use.
- What a verifier does not check: that a crossing receipt a judge decided has its judge's receipt right before it. Each judgment receipt is checked alone, against the terms.

### Rules-only

- An Accord whose card lists no judge is the rules-only mode. It is fixed at founding, since the card is hashed into the Accord id, so a reader of the journal knows which mode applied. No setting is added. A conformance vector pins it: a maybe term asked, answered by a person and released, with no judgment receipt.

### The window

- The window hands the mediator every decide call its run made, in order, and journals the judgment receipts and the give's receipt, synced, before it replies (journal-synced). When an advise run comes back, it hands the mediator the advise calls, journals their receipts, synced, and then appends their records to `judged/`. A failed write of either ends the window, as before.
- The give's reply stays as it is, and so does every line the command line prints of the window's events. The Go value of a give's event does change: each `mediator.Outcome` in `Event.Outcomes` now carries its `Judgments`.
- What the command line prints changes as follows. `placket show` prints a judgment receipt's own claim line: that the mediator asked the judge under the use shown and took it to say the verdict shown, that the judge signed nothing, and that the receipt decided and delivered nothing. `placket verify` counts a judgment receipt in no verdict and prints no decision line for it, and when the journal conforms and holds one, its claim line says that each crossing and resolution receipt is the mediator's signed decision and each judgment receipt its signed report of what it took a judge to say; with a member's view, it prints a view line for each judgment receipt of the viewer's, as for any receipt row 4a reads, and counts it in the view line; and with a delivery whose receipt is a judgment receipt, it prints that the body does not conform, exit 1, since no delivery is under one (verify-1 row 5). `placket log` lists crossings and questions, and a judgment receipt is neither, so the log does not change. An advise run whose receipt id names no give's receipt is the mediator's error `judged`, a fault in the window.

### The vector format

- A give step's `judge`, one judgment, becomes `judges`, the list of the decide calls in the order asked, each a `name` and a `verdict`, `pass`, `block` or `none`. Its outcome gains `judgments`, the judgment receipts written before the give's, in order, present exactly when one was written.
- A new step, `advise`, gives the advise calls of a give's receipt by its `receiptId`, each a `name` and a `verdict`, and expects `judgments`, the receipts written, in order, empty when none was, as once the Accord is closed.

### Its names

**`receipts`**

- `KindJudgment`: the kind of a judgment receipt.
- `VerdictNone`: the verdict of a judgment receipt whose judge said neither pass nor block.
- `RoleJudgment`: the place of a judgment receipt in the questions of its list: in none.

**`mediator`**

- `Mediator.Give` takes the decide calls, `judged []composition.Judgment`, in place of one judgment. A call whose `Verdict` is neither `Pass` nor `Block` is none.
- `Outcome.Judgments`: the judgment receipts the operation wrote before its own receipt, in order.
- `Mediator.Advised`: writes the judgment receipts of a give's advise calls.
- `CodeJudged`: the error of an `Advised` whose receipt id names no give's crossing receipt of the mediator.

## Consequences

- Every judge asked about a give leaves a signed receipt in the journal, synced as every receipt is, including the ones that decided nothing; a crash after the reply loses an advise judge's output, never a receipt already written.
- The journal grows by one receipt per judge asked. A judged give writes up to as many receipts as its rule lists judges, and then its own.
- A reader sees that a judge was asked, under which grant and what the mediator took it to say; never the score, the threshold or the output, which stay in `judged/` and may still be removed.
- A judge's verdict in a receipt is the mediator's word, as a receipt a judge decided already was. Signing a judge's own answer would need a judge that signs, a later version's.
- Every judged give's chain gains receipts, so a scenario vector with a judge changes, and the vector format changes with it. A give no judge reaches writes exactly what it wrote before.
