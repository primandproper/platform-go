Work in a queue can arrive at any moment, so a queue has to poll. A timer set already knows when its next firing is owed, so the worker asks and sleeps until then.

`NextDue` reads the earliest moment an outstanding timer becomes claimable, which is the later of its instant and its lease expiry. A timer somebody is firing therefore counts at the end of their lease. Measured at its long-past instant, it would wake the worker again and again for something it cannot claim. The read goes to the writer, because a lagging replica could hide a timer that is already committed.

The result is bounded on both sides:

- **`poll` is the ceiling**, a minute for `Worker` by default. It is what makes a failed read or a lost wakeup cost latency and nothing else.
- **`MinWakeInterval` is the floor**, 100 milliseconds by default. If something is due and a fleet-mate gets to it first, this keeps the loop from spinning.

The gap the read cannot cover is a timer scheduled after the worker went to sleep. One due in five seconds could wait out the rest of a minute's poll. `NotifyChannel` on the scheduling side and `WithWakeup` on this one close that gap. It is Postgres only, and `New` refuses the channel on the other two dialects. Elsewhere, `Poll` is the most a short timer can be late because of sleeping.

`Run` waits only when a pass claimed less than a full batch, so a backlog drains as fast as the handlers allow.
