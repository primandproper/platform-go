A client that wants a live view gets it from a `Watcher`. The HTTP surface's event stream is built on one.

It delivers whole operations, never deltas. That is what keeps it small: a slow subscriber doesn't need the states it missed, because the newest snapshot includes them. So each subscription has a channel that holds one value, and a newer snapshot replaces an unread one.

A sweep is one query per scope being watched, however many subscribers there are. `push` drops anything whose `revision` isn't higher than the last one sent, and a terminal snapshot closes the channel.

What triggers a sweep is the usual pair. The poll, two seconds by default, is the guarantee. A Postgres notification only shortens the wait, and a floor of 250 milliseconds between reads stops a busy fleet's flushes from becoming a query each.

`Watch` reads the row and delivers it before it returns. Subscribing to an operation that has already finished gives you its outcome and a closed channel.

The scope is fixed when the subscription is made and used for every reread. An operation that belongs to another tenant gets the same answer as one that doesn't exist.

The watcher reports what the row says and nothing more. During a reclaim with [two live workers](docent:step/no-holder), a subscriber sees the unit name alternate between them, and neither the counters nor the revision goes backwards.
