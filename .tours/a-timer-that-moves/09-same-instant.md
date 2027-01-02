An upstream that delivers at least once will eventually send "start trial" twice, with the same end date. Treated as a move, the second delivery would free a row somebody is firing, and a second worker would fire it alongside them. So when the instant matches the row, the lease and its name stay, and this test shows both halves: nobody else can claim it, and the worker in flight still retires it.

The comparison is with the instant on the row, which makes the protection narrower than "redelivery is harmless". Three cases fall outside it:

- **The timer already fired.** The schedule clears `fired_at` whatever the instant, so a redelivery that arrives afterwards fires the timer again.
- **The timer failed once.** A release moves `run_at` to the retry time, so the original instant no longer matches the row. A redelivery then counts as a move: it drops the backoff, resets the attempts and, if the retry is running, revokes its lease. A second worker can claim it while the first is still working.
- **The payload changed and the instant did not.** The new payload is written under the live lease, the worker finishes with the old one, and its `Complete` matches. The new payload is never delivered.

An upstream that can redeliver should decide in its own transaction whether this is news, and call `Schedule` only when it is.
