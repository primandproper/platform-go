Definitions are code, and instances outlive deploys. Before running anything, `drive` checks that this process knows the definition and that its step names match the ones copied onto the row at start.

Either mismatch marks the instance `stuck`. Carrying on would mean running a step list, or a compensation, the instance never started with.

The comparison is exact, which has consequences at deploy time:

- **Adding a step to the end is a breaking change** for every instance in flight. So is renaming or reordering one.
- **During a rolling deploy, the old and new builds share the table.** An old worker that claims an instance of a definition only the new build has will mark it stuck, and it stays stuck after the deploy finishes.
- **Only names are compared.** Changing what a `Do` does, or its delay, is invisible here.

To change a saga with instances in flight, register the new shape under a new name and keep the old one until its last instance finishes, or drain first.

Past this check, `drive` loops: one step, one commit, until the instance finishes, has to wait, or uses up `AdvanceTimeout`.
