A `Due` is what the handler gets and also what the worker hands back. `Complete` and `Release` take the `Due`, never a bare key, because the key alone does not say which firing is being reported on.

Two fields do that, and each covers a race the other cannot see:

- **`RunAt`** catches a timer that moved. If the trial was extended, the row's instant is different and a report carrying the old one matches nothing.
- **`LeasedBy`** catches a firing that changed hands. A claim leaves `run_at` where it was, so a stalled worker and the one that replaced it agree on key and instant. Only the name differs.

Other fields are for the handler. `Attempts` is 1 on the first claim of a schedule, and `Reclaimed` says this claim took over a lapsed lease, so somebody else may have done some or all of this work already.

The relay in the outbox names its claims for the same reason: see [a claim is a lease with a name](docent:tour/work-that-leaves-a-transaction.tour#claim). A relay never needs the instant, because nothing moves an outbox message while it is being published. A timer can be moved by anyone with the key.
