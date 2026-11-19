This is the select from the previous step, as it is written in the corpus generator. The positional verbs make it hard to read, so here is the shape:

```sql
WHERE m.published_at IS NULL
  AND m.quarantined_at IS NULL
  AND m.next_attempt <= :now
  AND (m.claimed_until IS NULL OR m.claimed_until <= :now)
  AND (m.partition_key = '' OR NOT EXISTS (
        SELECT 1 FROM outbox_messages prior
        WHERE prior.partition_key = m.partition_key
          AND prior.published_at IS NULL
          AND prior.quarantined_at IS NULL
          AND (prior.created_at, prior.id) < (m.created_at, m.id)))
ORDER BY m.created_at, m.id
```

The ordering guarantee is the last predicate and nothing else. A keyed row is claimable only when no earlier row with the same key is still undelivered, so at most one message per key is in flight across the whole fleet, and its successor cannot be claimed until it lands. Several relays give up global order and keep per-key order. Unkeyed rows skip the check.

Three consequences worth holding:

- **"Earlier" is `(created_at, id)`.** One `Enqueue` stamps every row with one instant, so two messages sharing a key and an enqueue would not block each other under a bare `<`.
- **The guarantee ends at the quarantine.** The subquery tests `quarantined_at IS NULL`, so a row the relay has given up on stops blocking its key. The poison step shows what that buys and costs.
- **It ends at the publish call too.** The relay does not forward the key to the publisher as an ordering key, so what the broker does with two messages for one key is the broker's business.

The select takes no lock even in `skip_locked` mode. The comment above this function records why: a locking read over this predicate is a range lock, on MySQL that covers the gap every new enqueue inserts into, and once recording put an enqueue inside nearly every store write that became a common deadlock. The lock is taken afterwards, by primary key.
