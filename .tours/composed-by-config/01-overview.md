`service` is the composition root: one config struct describing a whole service, and one walk that registers everything it names with a `samber/do` injector. Its package doc states the rule this tour follows:

> The composition decision is presence in the config, and nothing else.

There are no feature flags and no builder, because there is nothing left for them to decide once the config has said which sections exist.

The tour follows one path, in the order a process takes it:

1. The config shape, and why a pointer's nil-ness means nothing until validation has run.
2. `ValidateWithContext`, which is where presence is actually decided.
3. `Register`, which turns each surviving section into lazy providers.
4. One config package's bridge, and what "absent means noop" looks like in code.
5. `RegisterTransports`, which mounts a surface only when its parts resolve.
6. `New`, `Run` and `Shutdown`: eager construction, then the order things come up and go down.
7. One edge case: a section that is refused unless another is present.
8. The tests that keep the roster of sections from drifting away from the tree.

By the end you should be able to predict, for any section of a consumer's config, what registers, what mounts, what starts, and what fails (and when) if a piece it needs is missing.
