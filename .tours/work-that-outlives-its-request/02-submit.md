`Submit` writes three things in one transaction: the operation row, the privacy request that names it, and the request's audit entry. `s.start` is a call to `operations.Service.StartInTransaction` with this `tx`.

The comment gives the failure it rules out. Record the request, commit, then start the operation, and a crash in between leaves a request that nothing is fulfilling and nobody is told about.

The operation's payload is a `Job` holding the request's ID and nothing more. The worker reads the request when it runs, so there is one copy of what was asked for.

`s.enqueue` is on the other side of the commit, and it returns nothing. It logs a failure and carries on. The next three steps are about why that is allowed.

An erasure held for confirmation skips the start altogether here: `started` stays nil, and `enqueue` does nothing with a nil operation.
