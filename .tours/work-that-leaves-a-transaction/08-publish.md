The claim has committed. Now the relay talks to the broker, and the two systems with no shared commit meet.

Messages are published one at a time, in `created_at` order. A failure does not stop the batch: it is recorded against that one row and the loop continues. That is safe for ordering because the claim predicate admitted at most one message per key into the batch, so no later message here depends on the one that failed.

Then `markPublished` retires everything that made it, in one statement, presenting the claim token once.

Look at what is not here: no transaction spans the publish and the mark, and none could. The comment at the bottom of the highlight says so directly: if the mark fails, the messages are on the broker and still look unpublished, and the next cycle republishes them. That is the at-least-once window, and it is the only delivery guarantee the package claims.

Two smaller facts:

- **Published rows are marked, not deleted.** A reaper removes them after `Retention` (a day by default), so a duplicate or a gap can be investigated afterwards.
- **Nothing here fails loudly.** `cycle` has no caller to return an error to. A claim error or a publish error is logged, counted and retried, which is why the package documentation calls `outbox_backlog_age_seconds` the signal that matters: only the age of the oldest undelivered row separates "publishing steadily" from "falling behind".
