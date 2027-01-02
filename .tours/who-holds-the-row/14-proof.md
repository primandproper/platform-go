This subtest is the story of the tour, run against a real database: a claim whose lease lapses, a second claim that takes the item, and then the first worker's late reports.

It is the first place to look if you change anything about the fence. The cases around it pin the rest:

- **"a lapsed lease nobody else took still completes"**: the fence is the name, not the time.
- **"a straggler extends nothing"**: a heartbeat from the old holder can't pin the item.
- **"an extension never shortens a lease"**.
- **"requeue leaves a live lease alone"**.

`runRunnerUnderASlowHandler`, further down the file, covers the heartbeat: a handler that outlives its lease while a competitor keeps trying to claim the item. It enqueues a single item, so it says nothing about the batch-mates from [the step on gaps](docent:step/gaps).
