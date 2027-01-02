`Cancel` deletes the row on the caller's `tx`, so the trial's deletion and the end of its timer are one commit.

It binds keys alone. There is no fence here, because it is not a report on a firing. It is the owner saying the timer should not exist, and it applies in any state: waiting, leased, stalled or already fired.

The return value is the number of rows deleted, and it says less than it appears to:

- **Zero** means there was no row: never scheduled, already cancelled, or fired and since reaped.
- **One** means a row was there. It does not mean the cancel won. A timer that fired yesterday is still in the table until retention removes it, and one being fired right now is deleted from under its worker.

So the count alone cannot answer "did we stop the email". In the leased case the handler carries on, its `Complete` matches nothing, and the email may be sent. The cancel only guarantees that the row will not fire again. A handler that reads its subject first sees the deletion, if it committed in time.

Cancelling a key and scheduling it again afterwards is safe for the record. The new row has no name on it until somebody claims it, so the old worker's report still matches nothing.
