Every transition ends in this function. One transaction holds the instance's new position and the events describing it. An event without the advance would announce a step that did not happen; an advance without its event would leave a subscriber waiting for a saga that already finished.

With `saga.NewOutboxPublisher`, `publish` enqueues to the outbox on `q`, keyed by instance ID, so one instance's events are relayed in order. That order has the outbox's usual exception: [a quarantined event](docent:tour/work-that-leaves-a-transaction.tour#poison) leaves a hole in the stream. The publisher is optional. Without one, the cursor still moves and no one hears about it.

`Advance` zeroes `attempts`, since the step they counted is done. It keeps the lease if the pass is carrying straight on, and clears it if the instance finished or the next step has a delay.

**When this write fails**, the step's effect has happened and the row does not say so. The error ends the pass, the lease lapses, and the same step runs again from the same cursor. `degraded_test.go` pins that the cursor stays put. Whether the effect repeats is the question from the previous step.

Your `Do` gets a context and the state, not this transaction. If several steps in a row only write to the local database, they wanted one transaction and not a saga.
