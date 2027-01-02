The same relay that publishes also cleans up, on its own ticker, and it runs two passes because the two kinds of row are kept for different reasons:

| Row | Kept for | Deleting it means |
| --- | --- | --- |
| published | `Retention`, a day by default | losing the evidence of a delivery |
| quarantined | `QuarantineRetention`, 30 days by default | losing an event nobody ever received |

**The second one is real data loss, on a schedule.** Thirty days after the relay gives up on a message, it is gone. This pass reads the rows before deleting them so it can write one `Warn` line each, with the id and the last error. That line is the last record that the event existed, and it doesn't include the payload.

So the quarantine is a deadline, not an archive. Alert on `outbox_messages_quarantined`. Config validation accepts a quarantine window shorter than the published one, and only the field's comment warns against it.

Rows that are merely late are never reaped. Neither pass touches a message that is still waiting to be published, however old it gets. For those, `outbox_backlog_age_seconds` is the signal: every other number can look healthy while the relay falls behind.

Quarantined rows aren't in the backlog, so that gauge recovers when the relay gives up on a message. Watch both.
