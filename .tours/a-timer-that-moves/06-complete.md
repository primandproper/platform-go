The fences are the three-part `IN`: key, instant and name have to match one row together. The batch arrives as three arrays joined on position, so the nth of each is one firing.

A match sets `fired_at`, and that is what takes the row out of every future claim. It is marked and not deleted so "did the expiry run, and when" can still be answered. `Reap` removes it after `Retention`, a week by default.

Two things the statement does not do:

- **It does not check `lease_until`.** The question is who holds the firing, not whether the lease is still fresh. The overrun step depends on that.
- **It does not fail when nothing matches.** `Complete` returns nil, adds the shortfall to the `timers_fenced` counter and logs it. The handler has already run, so an error would give the caller nothing to do. A steady rate on that counter usually means leases are shorter than the work.

On MySQL and SQLite the statement binds the name and the keys, with no instant. That is still both fences: every statement that changes `run_at` clears or revokes `leased_by` with it, so a row that still answers to a claim's name is still on that claim's instant.
