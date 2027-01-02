`outbox_messages_quarantined` going up is the alarm. `Relay.Quarantined` answers it with a list: id, topic, key, when the relay gave up, how many attempts it took, and the last error. `Release` is what you call once the cause is fixed. The rows become claimable again, due now.

**A released message gets one more publish, not a fresh budget.** The attempt count stays where it was, so if the publish fails again the row goes straight back to quarantine. Releasing a message you haven't fixed costs one failed publish.

**Order is already lost for a keyed message.** Quarantine unblocked its key, so later messages with that key may have gone out in the meantime. A released message is published after them, even though it is older. Before releasing one, ask whether its consumer can take an old event late. Messages for that key that haven't gone out yet do wait again, because the released row counts as an earlier undelivered one.

**Read the return value.** It is the number of ids that were actually in quarantine. A short count means some had already been released, or reaped, or never existed.

Nothing in the relay calls `Release`. If nobody does, the last step in this row's life is the reaper.
