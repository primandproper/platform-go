`MaxAttempts` is unlimited by default, which suits work that fails for passing reasons. With a ceiling set, an item that has used its claims stops being handed out. It isn't deleted, and nothing announces it: it sits in the table, with its last error, counted by `Stats.Stalled`.

Attempts count claims, not failures. So a duplicate claim, or a shutdown that handed the item back unstarted, uses up budget too. A low ceiling with leases that often lapse will stall items that never failed.

`Requeue` is the way back, and it is an operator's call. Three choices in this statement are deliberate:

- **It takes keys, not claimed items.** An operator holds no claim, so there is no name to present.
- **It leaves the lease alone.** An item can be stalled and leased at once, if the claim that hit the ceiling is still running. That worker's report is still its own.
- **It keeps priority, enqueue time and the last error.** Those are what the row was kept for.

A fresh `Enqueue` won't revive a stalled item. It is still unfinished, so the enqueue merges, and the attempt count stays where it was.
