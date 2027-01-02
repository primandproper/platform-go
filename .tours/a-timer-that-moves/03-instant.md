Two clocks are involved in a timer, and they answer different questions.

**The caller's clock picks the instant.** `ScheduleIn` is the only place a delay becomes one, and what is stored is the result. "In three days", stored as an offset, would mean three days from whichever process last evaluated it. `2026-08-21T09:00:00Z` means the same thing to all of them, including the ones that have not started yet.

**The database's clock decides whether it has arrived.** The claim compares `run_at` with the server's current time, and so do lease expiry, lateness and retention. Workers with skewed clocks cannot disagree about what is due.

The one adjustment made on the way in is rounding, and it only goes up. Postgres and MySQL keep microseconds, and `Schedule` rounds the instant up to the next whole one. SQLite keeps milliseconds, and its statement rounds up again. Late by a fraction is acceptable and early is not.

A non-positive delay is allowed and means due now. A zero `RunAt` is refused with `ErrZeroRunAt`, because that is what a forgotten assignment looks like.
