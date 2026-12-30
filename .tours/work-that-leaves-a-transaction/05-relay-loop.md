```docent-sequence
title: From commit to claim
participants:
  - { id: tx, label: "Caller's Tx" }
  - { id: db, label: Postgres }
  - { id: listener, label: "pgnotify listener" }
  - { id: relay, label: Relay }
messages:
  - { from: tx, to: db, label: "INSERT outbox row", step: enqueue }
  - { from: tx, to: db, label: "pg_notify, held until commit" }
  - { from: tx, to: db, label: "COMMIT" }
  - { from: db, to: listener, label: "NOTIFY delivered", async: true }
  - { from: listener, to: relay, label: "wakeup channel" }
  - { from: relay, to: db, label: "claim a batch", step: claim }
```

The relay is a goroutine with three tickers, a wakeup channel and no caller. This `select` is all of its scheduling.

**The poll ticker is the guarantee.** Every `PollInterval` (a second by default) it runs a cycle whether or not anybody asked. Everything else in the loop exists to make that cheaper or faster, and none of it is trusted.

**The wakeup is a hint.** Because the writer sent `pg_notify` inside the caller's transaction, Postgres delivers it at commit, so a woken relay can never look for a row before it is visible. But `NOTIFY` is at-most-once and connection-scoped: a listener that reconnects misses everything sent while it was away. That is safe here only because the notification carries no information. A lost wake costs up to one poll interval of latency and nothing else.

**The floor keeps a hint from becoming a load.** One notification arrives per commit. A wake that lands within `MinWakeInterval` of the last cycle sets `wakePending` and is served by the floor ticker, so a burst becomes one extra cycle. It is deferred and not dropped so the last enqueue of a burst does not wait out the poll.

`r.wakeup` is a bare channel. The relay knows nothing about `LISTEN`, which is why MySQL and SQLite run the same loop: with no wakeup the channel is nil, a nil channel never fires in a `select`, and the relay polls.

`Run` takes no context on purpose (see its comment, just above the highlight): tied to the server's context it would stop draining while requests were still committing rows.
