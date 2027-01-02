On Postgres a claim is one statement, so nothing is ever selected without also being leased.

The `due` half picks rows that are unfinished, unleased or lapsed, past their delay, and under the attempt ceiling if there is one. `FOR UPDATE SKIP LOCKED` is what lets claimers run side by side: a row another claim has locked is passed over, and because `LIMIT` applies above the lock, it is replaced by the next one instead of shrinking the batch.

The `UPDATE` half then does three things at once:

- **Sets the horizon from `CURRENT_TIMESTAMP`.** The lease arrives as a duration. No worker's clock is ever written to the row or compared with it, so two machines that disagree about the time still agree about the lease.
- **Writes the claim's name.** This overwrites whatever name was there, and that overwrite is what cuts off the previous holder.
- **Increments `attempts`.** Counting at the claim, not at the failure, means an item that kills its worker outright still uses up its budget.

`reclaimed` compares the prior lease with the epoch. Completing or releasing an item resets the lease to the epoch, so a later value can only be a lease that somebody let lapse.
