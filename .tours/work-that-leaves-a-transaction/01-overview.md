A store write and the thing it causes (an event on a broker, a search index update, a card charge) live in two systems that share no commit. Do them one after the other and a crash between them leaves durable state with no effect, or an effect for a row that rolled back, and nothing detects either.

This module has three packages for that gap. They are siblings, not layers:

| Reach for | When the effect is | What joins your Tx | What you owe |
| --- | --- | --- | --- |
| `outbox` | a message somebody else consumes | the message row itself | a consumer that tolerates duplicates |
| `workqueue` | a unit of work named by a key, done by your own worker | nothing: its enqueue commits on its own | an idempotent handler, and a way to get the key in after commit |
| `saga` | several steps against things that cannot join a transaction, where a late failure means undoing the early ones | the instance row, and its first event | an `Undo` per step that is safe to call with nothing to undo |

The outbox is the spine of this tour because it is the one the other two lean on: `workqueue`'s documentation sends you to it when work must not be lost, and `saga` publishes its own lifecycle through it.

The path, in the order the data moves:

1. A comment is created inside a transaction, and its hook enqueues an event on that same transaction.
2. The relay claims the committed row, publishes it, and records that it did.
3. The relay dies between those two writes (the edge case), and a publish keeps failing (the poison row).
4. A consumer receives the message, possibly twice.
5. `workqueue` and `saga`: what each adds, and where each rejoins the outbox.

By the end you should be able to say, for any effect in a platform package, which row guarantees it happens and which line makes a repeat harmless.
