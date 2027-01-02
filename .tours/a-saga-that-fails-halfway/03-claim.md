The claim is one transaction: select the due ids, update them, read them back. It takes no executor from the caller, because the lease has to be committed before a step runs.

Due means `running` or `compensating`, past `next_attempt`, and with `claimed_until` empty or in the past. On Postgres and MySQL the select is `FOR UPDATE SKIP LOCKED`, so two claims running at once get different rows.

**The attempt is counted here, not on failure.** A step that kills its process never gets to report an error. Counting at claim means it still spends its budget, and the instance eventually compensates instead of being reclaimed forever. The read-back exists so the worker sees the count after the increment.

**What the update does not write is a name.** Compare [the outbox's claim](docent:tour/work-that-leaves-a-transaction.tour#claim), which stamps a token that later writes must present. Here the row records that somebody holds it and until when, and nothing about who. No later write can ask "is this still mine?". The saga worker relies on a distributed lock for that instead, which is the next step.
