A trial ends on the 14th. Something has to happen at that instant, once, even if every process that was running when the trial began has since been replaced. `timers` makes that a row: this key, this instant, and whether it has fired.

The easy half is making it durable. The half worth a tour is that the row can change while somebody is acting on it. A customer extends the trial at the same moment a worker is running the expiry. Another worker stalls past its lease and comes back to report on a firing that is no longer its own. Each of those is a late write against a row that means something else now.

| What happened during the firing | What stops the late report |
| --- | --- |
| the timer was moved to another instant | the instant the claim was handed no longer matches |
| the lease lapsed and another worker took it | the name on the claim no longer matches |
| the lease lapsed and nobody took it | nothing, on purpose: the report is still true |

The path:

1. A schedule is written in the caller's transaction, as an absolute instant.
2. A worker claims it and gets back two fences.
3. The timer is rescheduled while the handler is running, then rescheduled to the instant it already had.
4. A worker overruns its lease, and the loop that has to record outcomes around that.
5. Waiting, failing, stalling and cancelling.

By the end you should be able to say which late writes land, which match nothing, and which duplicates only the handler can absorb.
