A store write and the event it causes live in two systems that share no commit. Do them one after the other and a crash between them leaves durable state with no event, or an event for a row that rolled back, and nothing detects either.

`outbox` closes that gap by making the event a row in the same transaction. That solves one problem and starts another: now a loop has to move rows to a broker, and a loop can stall, die halfway, run in several copies, or meet a message that never publishes. Most of this tour is about that loop.

The path, in the order the data moves:

1. A comment is created inside a transaction, and its hook enqueues an event on that same transaction.
2. The relay claims the committed row, publishes it, and records that it did.
3. The relay dies between those last two writes, or stalls there long enough for another relay to take over.
4. A publish keeps failing. The row is quarantined, and somebody has to decide what happens to it before retention decides for them.
5. A consumer receives the message, possibly twice.

By the end you should be able to say which row guarantees that the event goes out, which write makes a repeat possible, and what an operator has to do that the relay never will.
