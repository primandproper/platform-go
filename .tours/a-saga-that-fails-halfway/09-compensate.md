The same loop, with the cursor counting down. `Undo` runs through the same `execute`, under a key with a different phase, so undoing a step never replays the record of doing it.

What an `Undo` has to tolerate follows from the previous step:

- **Nothing to undo.** It runs for the step that failed, whether or not that step had any effect.
- **Running twice**, for every reason a `Do` can.
- **State from a failed `Do` being absent.**

Three choices in this function:

- **A step with no `Undo` is skipped** (just above the highlight), and no event is emitted for it, since nothing was compensated.
- **Delays are ignored on the way back.** A delay means "wait before doing this", and honoring it here would leave the effects in place longer.
- **`LastError` is kept.** A `compensated` row still says why the saga gave up going forward.

When an `Undo` fails it is retried on its own budget, ten attempts by default against three going forward. Giving up on a `Do` costs a compensation. Giving up on an `Undo` costs a person, which is the next step.
