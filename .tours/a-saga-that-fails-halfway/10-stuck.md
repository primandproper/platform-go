`stuck` means the worker has nothing safe left to try. An `Undo` ran out of attempts, the definition drifted, or the row holds a status or cursor this build cannot interpret.

No worker claims a stuck instance, and no timer revisits it. Something outside is half-done, and it stays that way until a person changes it.

Two things are recorded for that person: `LastError`, and `ResumeStatus`, which is the phase the instance was in. Both phases can end here, and the difference between "was being done" and "was being taken back" cannot be worked out from the cursor alone.

Alert on the gauge, not the counter:

- `saga_instances_stuck` counts workers giving up since the process started. A deploy resets it with the backlog still in the table.
- `saga_instances_stuck_depth` is the number of stuck rows now, sampled every minute by default. `saga.StuckDepth` is the same read for a process that runs no worker.

`markStuck` goes through `persist`, so the `stuck` event commits with the status.
