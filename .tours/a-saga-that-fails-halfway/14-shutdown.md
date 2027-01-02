`Run` takes no context. Tied to the server's, it would stop advancing sagas while the last requests were still starting them.

`Close` stops the loop and waits for the cycle in progress. It does not run a final one on the way out, since a pass can last minutes and a step killed halfway is the worst outcome available.

"The cycle in progress" is everything already claimed, including instances still waiting for a slot. `cycle` does not look at the stop signal, and neither does `drive`. With slow steps, a full batch can take longer than your shutdown budget.

If `ctx` runs out first, `Close` returns an error and the passes keep running until the process exits. What gets cut off is an ordinary crash: the row keeps its lease until it lapses, and another worker resumes from the last committed cursor. Nothing hands the lease back early.

In a service built from `service.Config`, the saga worker stops before the outbox relay, so the events from its last steps still have a relay polling for them.
