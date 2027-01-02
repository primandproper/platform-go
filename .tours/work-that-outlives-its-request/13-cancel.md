One statement covers both cases, and the `CASE` is the difference:

- **Pending:** it goes straight to `cancelled`. Nothing has started, so there is nothing to unwind. Its queue item is still out there, and whoever claims it is refused by `Begin`.
- **Running:** only `cancel_requested` changes. The next flush carries it back, the reporter closes `Cancelled()`, and the Runner stops when it reaches a point it can describe. `dataprivacy`'s export looks before it collects and again before it packages.

This statement takes no scope. `Service.Cancel` reads the operation under the caller's scope first, and that read is the whole of the tenancy check. Code that calls the store directly has to make it for itself.

When the run ends, the worker records `cancelled` if the channel was closed, whatever the Runner returned. A tidy early return would otherwise be reported as a complete export, and an error as a failure when nothing had gone wrong.

That holds for a Runner that never looked, too. If the flag was up by the final flush, a run that completed all of its work is recorded as cancelled, and its result isn't stored.

The flag stays up if the operation goes back to pending, so a later attempt hears about it on its first flush.
