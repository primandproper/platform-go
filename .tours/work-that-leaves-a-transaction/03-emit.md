`Emit` builds one `outbox.Message` and enqueues it on the `tx` it was given. Three fields decide everything downstream:

- **`Topic`** is the emitter's single data-change topic. The relay resolves one publisher per topic later.
- **`Payload`** is an envelope whose `ID` was minted a few lines above, before either write. That ID is the stable name of this event for every audience, which matters once delivery turns out to be at-least-once.
- **`Key`** is the event's ordering key, defaulting to the scope's owner. So by default a tenant's events are published in the order they were written, and a global-scope deployment (empty owner) gets an empty key, which is the outbox's spelling of "unordered".

The payload is handed over as a value, not as rendered bytes, so that a side effect registered on the writer can inspect it. The comment above the call names the one that does: `searchsync` derives index events from it.

After this call `Emit` goes on to `Dispatcher.Dispatch`, which writes webhook delivery rows on the same `tx`. That is `webhooks`' own delivery queue to subscriber endpoints and a different path from the one this tour follows.
