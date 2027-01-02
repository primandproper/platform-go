The lease and the lock protect a pass only if they outlast it. `drive` stops starting steps after `AdvanceTimeout` (2 minutes), and the last step it started can run for `StepTimeout` more (30 seconds), so validation requires both the lease and `LockTTL` to exceed the sum. The defaults are 5 minutes each.

Two things this check does not cover:

**The lease starts at the claim, not at the pass.** A cycle claims `BatchSize` instances (10) and advances `Concurrency` of them at a time (4). The rest wait with their leases already running. If the first two groups both use their full 2 minutes 30, the last two instances begin just as their 5-minute leases end.

**`LockTTL` is checked here and read nowhere else.** The worker calls `TryWithLock`, which takes no TTL. How long the lock lasts is decided where the locker was built:

- **Redis and memory**, through `distributedlockcfg`: `ScopedTTL`, 30 seconds by default, with no refresh unless the locker was given `WithAutoRefresh`. At those defaults a pass longer than 30 seconds outlives its lock.
- **Postgres**: no TTL. The lock is a transaction held open for the whole pass, released when it ends or its connection drops.

So passing this validation says nothing about the real lock. Set the locker's own TTL above the same bound, or turn on refresh.
