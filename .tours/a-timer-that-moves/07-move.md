Scheduling a key that already has a timer moves it. The new instant wins outright, later as readily as earlier, because "the trial was extended" has to be expressible.

The first five assignments make it a new schedule: new instant, new payload, attempts back to zero, last error cleared, `fired_at` cleared. That last one means scheduling a key that has already fired starts it again.

The two `CASE` expressions are about somebody firing it right now. If the instant changed, the lease and the name on it are both revoked:

- **The new schedule is claimable as soon as it is due.** It does not wait out a lease taken on an instant that no longer exists.
- **The worker holding the old one has lost both fences.** Its instant is wrong and its name is gone.

If the instant did not change, both are left alone. That case gets its own step.

MySQL's version of this statement assigns the lease and the name before `run_at`. MySQL evaluates assignments left to right, so the other order would compare the new instant with itself and never see a move.
