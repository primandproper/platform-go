The name is minted once per attempt at a claim. It identifies the claim, not the worker, so the same worker taking the same item twice holds it under two names and can't report on one with the other.

The comment gives the sharper reason it is minted here and not one level up, in the retry wrapper. An attempt that failed may still have leased rows. Reusing its name would let the retry report on items it was never handed.

Everything the claim returns carries this name, in `Item.LeasedBy`. That is why `Complete`, `Release` and `Extend` take the `Item` and not its key: handing back the value you were given is what applies the fence.

What an `Item` does not carry is a deadline. Its doc comment says so outright: a worker that compared a deadline with its own clock would reintroduce the clock disagreement the claim just avoided. A worker that wonders whether it still holds an item is meant to finish and let the write find out.
