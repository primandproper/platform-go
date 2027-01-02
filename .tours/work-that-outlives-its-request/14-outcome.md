```docent-state
title: One operation
states: [pending, running, succeeded, failed, cancelled]
transitions:
  - { from: pending, to: running, on: Begin }
  - { from: pending, to: cancelled, on: "Cancel before it starts" }
  - { from: running, to: running, on: "Begin after a lapsed lease" }
  - { from: running, to: pending, on: "retryable error" }
  - { from: running, to: succeeded, on: "Runner returns nil" }
  - { from: running, to: failed, on: "Unretryable, or attempts spent" }
  - { from: running, to: cancelled, on: "flag seen" }
run: [Begin, "retryable error", Begin, "Begin after a lapsed lease", "Unretryable, or attempts spent"]
```

An error is retried by default. Three things aren't:

- **`Unretryable(err)`** is the Runner saying that another try won't help. `dataprivacy` uses it when the request no longer exists. Without it, the client waits through every attempt to learn the same thing.
- **A panic.** It is contained, so it costs its own operation and not the batch. The row gets the panic's value. The stack goes to the span, because the row's message is read by API clients.
- **An unregistered kind**, which fails at once.

A retry is two writes: the row goes back to pending, and the queue item is released with `RetryDelay` (30 seconds by default). On the last attempt the code becomes `attempts_exhausted` and the message keeps the real cause. The ceiling is five unless the kind sets its own.

Look at where the ceiling is tested. It is here, on an error that a Runner returned. An attempt that ends with the process dying never reaches this line, and nothing checks the count before a Runner starts. So a request that reliably kills its worker is claimed again as attempt six, and seven, with `Attempt().Final` true each time. The queue has a `MaxAttempts` of its own that would stop the claims, and it defaults to unlimited.

`Final` exists for a Runner that owes somebody an answer. `dataprivacy` marks a request failed, and tells its subject, only on the attempt it is told is the last, or on an error it marked unretryable.
