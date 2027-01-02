Finished instances are deleted by a scheduled `retention.Sweeper` job that `sagacfg.NewJobs` builds: `completed` after a week, `compensated` after a month, because an instance that unwound is the one somebody debugs.

Everything else is refused here, when the sweeper is constructed, so a policy aimed at `stuck` or `running` is a process that does not start. The delete also names the status in its predicate. Age alone could not tell a finished saga from one sitting out a long delay. A stuck row may be the only record that something is half-done, so it is kept at any age.

The age is measured from `last_updated_at`, so the clock starts when the instance finished.

What to take away when you write a saga:

- **Configure an idempotency manager**, unless every step is naturally repeatable. Several of the failures on this tour are harmless with one and a second charge without.
- **Write each `Undo` for a `Do` that may or may not have happened**, and that left nothing in the state.
- **Check the lock's real TTL**, where the locker is built.
- **Alert on `saga_instances_stuck_depth`**, and decide beforehand who answers it.
- **Treat the step list as a schema.** Changing it strands whatever is in flight.
