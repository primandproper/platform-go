A pass ends with up to three kinds of report:

- **Handled: `Complete`.** If the write itself fails, the error is logged and the pass carries on. The leases lapse, and the items run again.
- **Failed: `Release`, with a delay and the error.** The delay is flat (30 seconds by default). Without it, a failing item would come straight back and spin. Failures are grouped by message, so a batch felled by one broken dependency is one statement.
- **Never started: `Release` with no delay.** These were claimed, and then a shutdown arrived. Handing them back makes them claimable right away, where a lapsing lease would hold them for the rest of its length.

`Release` is fenced exactly like `Complete`. An unfenced hand-back from A would clear B's lease and offer the item to a third worker while B is still on it.

Every one of those paths has already spent an attempt, including the items that were never started, because the claim counted it. That matters once there is a ceiling.
