A cycle starts by taking ownership of a batch, and the ownership has to be committed before anything is published. That is why the claim is its own transaction and the publish is outside it.

Three statements:

1. **Select** the claimable ids, oldest first. Claimable means unpublished, not quarantined, due (`next_attempt` has passed), and either unleased or leased by a claim whose horizon has passed.
2. **Guarded update**: set `claimed_until`, stamp `claimed_by` with this claim's token, and increment `attempts`, but only on rows that are still claimable.
3. **Read back by token**, not by id. In lease mode two relays ordinarily select the same ids, the guarded update gives each row to whichever got there first, and the read-back returns only what this claim actually won.

Two details carry the failure handling later:

- **`claimToken` is minted per claim, not per relay.** It outlives this transaction on the row, and the writes that report an outcome present it again. A relay slow enough to overrun its lease finds its report matches nothing.
- **`attempts` is incremented here, not on failure.** The corpus comment on `ClaimOutboxMessages` says why: a message that reliably kills its relay mid-publish still consumes an attempt per claim, so it eventually quarantines instead of being reclaimed forever.

`ClaimMode` decides how a fleet divides the backlog. `skip_locked` locks the selected rows by primary key and reads on past the ones another relay holds, so each relay gets a batch of its own. `lease` takes no lock, so relays contend and the losers publish nothing that cycle. Both are exclusive. SQLite has only `lease`.
