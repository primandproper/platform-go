```docent-sequence
title: A stalled worker comes back
participants:
  - { id: a, label: "Worker A" }
  - { id: row, label: "operations row" }
  - { id: b, label: "Worker B" }
messages:
  - { from: a, to: row, label: "Begin: running, attempt 1", step: begin }
  - { from: a, to: row, label: "flushes stop, the lease lapses" }
  - { from: b, to: row, label: "Begin: running, attempt 2" }
  - { from: a, to: row, label: "flush: Held, and the lease moves", step: progress-sql }
  - { from: a, to: row, label: "Finish: recorded" }
  - { from: b, to: row, label: "flush: not held", step: lost-lease }
```

Say A can't reach the database for longer than a lease. B begins the operation. Then A recovers, with its Runner still going.

The row is `running`, and it was `running` before. Here is what each of A's writes finds:

| A's write | Guard | What happens |
| --- | --- | --- |
| Progress | `state = running` | Matches. A overwrites B's unit and message, extends the lease, and is told `Held: true`. |
| Finish | `state` is pending or running | Matches. A's outcome is recorded while B is still working. |
| Release | `state = running` | Matches. The row goes back to pending under B, and a third worker may begin it. |

A never learns that it lost the row. B does, from its next flush, because by then the row really has left `running`. The first worker to finish is the one whose result stands, and the other one abandons.

So what the guard prevents is a second outcome landing on a row that is already terminal. It doesn't tell two holders of a running row apart. The row has an attempt count and a revision that differ between A and B, but no statement compares them.

The queue is stricter. A claim there stamps a name, and `Complete` and `Release` match on it, so A can't retire or hand back B's queue item. The outbox relay guards its rows the same way, and [its crash step](docent:tour/work-that-leaves-a-transaction.tour#crash-window) shows what the name buys.

For whoever writes a Runner, the rule is that two copies may run at once and either may be the one that is recorded. `Reporter.Attempt().ID` is the operation's ID, the same on every attempt, which makes it the natural idempotency key for anything the Runner does outside the database.
