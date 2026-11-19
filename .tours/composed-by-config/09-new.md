Everything so far stored constructors. `New` is where they run, and the comment says why it runs all of them: without that, a database with wrong credentials, or an `EMAIL_PROVIDER` spelled `sendgird`, is a process that starts, reports ready, and fails on its first request.

The body is two different jobs.

**The ordered part** collects lifecycle participants into slots, in the order a service has to come up: infrastructure clients, request-path clients, health, background loops, final flushes, servers last. Nothing binds a listener before what it serves from exists. `resolveServers` is also the one place the transports are built, because `RegisterTransports` ran after `Register` recorded its delta.

**The unordered part** is `resolveRegistered`, which replays the names `Register` recorded through `do.InvokeNamed`. Stores and providers have nothing to start and nothing to close, so they appear in no slot, and until this line existed none of them were built at startup. Anything a slot already built is cached, so this pass decides nothing about order.

The application joins the same slots through options, placed by what they write into: `o.flushes` go first in the flush slot, because an application drain may write into one the platform runs. `o.runners` are appended last so they stop first, because an application loop that writes outbox rows has to finish before the relay it was writing into does.

`New` starts nothing. Dependencies between sections that validation does not check surface here: password reset without `Identity`, or operations without a scheduler for its reapers (`ErrScheduledJobsWithoutScheduler`), fail this call naming what was missing.
