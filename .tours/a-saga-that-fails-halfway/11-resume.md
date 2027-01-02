Fix the cause first, then call `Runner.Resume`. It accepts only `stuck` instances, and it checks the definition and the step names again before touching the row, so a drifted instance cannot be resumed until the lists match.

It returns the instance to the phase it left. An instance that was compensating never resumes forward, because that would redo the steps it was in the middle of undoing.

If `ResumeStatus` is missing or nonsense, it picks `compensating`. Undoing something that was never done is required to be harmless; redoing something half-undone is not.

`Requeue` is guarded on the status still being `stuck`, so two operators pressing the button at once resume it once. It also zeroes `attempts`, so the step that broke gets its full budget again, and makes the row claimable now.

Resume continues from the same cursor. It does not skip the step that failed, and there is no method here that does.
