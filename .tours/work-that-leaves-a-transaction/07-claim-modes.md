`selectClaimable` is where the two claim modes differ. Either way, the guarded update you just saw decides who gets a row. The mode decides how much the relays get in each other's way.

**`lease`** reads one page of candidates and takes no lock. Relays that poll together read the same page, one of them wins it, and the rest publish nothing that cycle. It is the only mode on SQLite, and a relay configured for `skip_locked` there is switched to it at construction.

**`skip_locked`**, the default, is the loop. It reads a page, tries to lock those rows by id, and keeps the ones nobody else holds. If that leaves the batch short, it reads the next page and tries again, until the batch is full or the candidates run out. A second relay ends up with a batch of its own.

It takes two statements where one would seem to do, and the doc comment says why. A locking read over the claim predicate locks a range. On MySQL, a range lock covers the gap that new messages are inserted into, so a claim would block enqueues, and enqueues run inside other people's transactions. That deadlocked against ordinary writes. Reading without a lock and then locking by primary key touches only rows that already exist.

Two tests hold this down: "a held claim blocks no enqueue" and "a second relay claims past a batch another holds".
