Every transition in the previous step ends here, and this is where the tour closes its loop.

`persist` commits two things in one transaction: the instance's new position (`Advance`) and the lifecycle events that describe it. The function comment gives both failure modes it rules out: an event without the advance announces a step that did not happen, and an advance without its event leaves a subscriber waiting for a saga that already finished. That is the outbox's argument, made by a package that is itself a client of the outbox.

With `saga.NewOutboxPublisher` as the publisher, `publish` is an `outbox.Writer.Enqueue` on `q`, keyed by instance ID. So from this line on, a saga's events travel the path this tour already walked: the relay's claim, per-key order (a subscriber does not see `completed` before the step completion that preceded it), at-least-once delivery, and the same quarantine trade, where one quarantined event leaves a hole in that instance's stream.

The worker opens this transaction on its own client. There is nobody to join: it runs from a poll tick, the component servicing itself.

**When this write fails** (the database stops answering mid-pass), the step's effect has happened and the cursor has not moved. The error surfaces in `advance`, which logs it and does nothing else: the lease lapses, the instance is claimed again, and the step runs again. `degraded_test.go` pins this: the instance is still `running` at the same step. Whether that second run repeats the effect is the idempotency question from the previous step. "Degraded" is a set of tests about this behaviour, not a mode the worker switches into.

**Retention** is the last difference from the outbox, where the relay reaps its own rows. Saga instances are removed by a `retention.Sweeper` job that `sagacfg` schedules, and only in terminal statuses: a week for `completed`, a month for `compensated` (the one somebody debugs). `RetentionTarget.Validate` refuses any other status at construction, so a running, compensating or stuck row is never deleted at any age. A stuck row is the only record that something is half-done.

Three packages, one rule: put the intent in the transaction, let a leased loop carry it out, name the claim so a straggler cannot lie about the outcome, and make the receiving end safe to repeat.
