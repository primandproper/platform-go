This is the Postgres claim, from [the committed corpus](docent:tour/statement-to-querier.tour#corpus). Selecting and leasing are one statement, so there is no moment at which a timer has been picked and is not yet held.

Due means four things at once: not fired, not under a live lease, past its instant, and not out of attempts. Oldest first. There is no priority column, since a timer already said what it wanted by naming an instant.

What the `UPDATE` does and leaves alone sets up everything after this:

- **It stamps `leased_by`** with a name minted for this claim alone. A retried claim gets a new one.
- **It increments `attempts` now**, and not when the handler fails. A timer that kills its worker still spends an attempt each time.
- **It does not touch `run_at`.** Two successive claims of one firing have the same key and the same instant. Only the name tells them apart.

`reclaimed` compares the previous lease with the epoch. A completed or released row has its lease reset to the epoch, so a later one still standing there means the last holder never reported.

`SKIP LOCKED` lets a fleet share the table without waiting on each other. MySQL and SQLite have no single statement that does all this, so there the claim is several statements in one transaction, ending in a read-back by the name it stamped. The contract is the same, and one test suite runs on all three.
