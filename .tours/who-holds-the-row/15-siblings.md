`workqueue` is one of several leases in the module, and what a late worker can do differs between them.

| Package | Whose clock | What a late report is checked against | What keeps a long job's lease alive |
| --- | --- | --- | --- |
| `workqueue` | the database's | the claim's name | `Extend`, which `Runner` calls |
| `timers` | the database's | the claim's name, and the instant it was scheduled for | nothing |
| `outbox` | the relay's | the claim's name | nothing |
| `webhooks` dispatches | the worker's | the claim's name | nothing |
| `metering` flushes | the flusher's | the flush sequence, which goes up with every recorded flush | nothing |
| `saga` | the worker's | the instance still being active, with a distributed lock around the work | nothing: the lease must outlast a pass |
| `operations` | the database's | the operation still being active | each progress write |

`webhooks` deals with the batch problem from [the step on gaps](docent:step/gaps) by refusing to start: its config works out how long a full batch can take and rejects a lease that doesn't outlast it. It can do that because every request has a timeout. `workqueue` has no such bound on your handler.

The last two are the ones to read carefully. Neither row carries a holder's name, so their SQL can't tell one worker's report from another's. `saga` covers that with a second mechanism, a lock per instance. `operations` guards who may start, and a worker that has stalled past its lease can still write to a row another worker has since picked up.

Whichever one you are using, the questions are the same:

- How long can my work run before the row is offered to somebody else, and does anything extend that?
- When it is offered, what stops my late write?
- What happens if both of us did the work?

The first two have a different answer in each package. The third is always yours. [The outbox's version of a claim](docent:tour/work-that-leaves-a-transaction.tour#claim) is a good next comparison.
