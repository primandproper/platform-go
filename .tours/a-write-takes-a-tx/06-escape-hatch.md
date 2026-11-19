There is one more way to get a `Tx`, and it is deliberate. `database.NewTxForTesting(exec)` presents any executor as a `Tx` with no transaction behind it. It exists because hand-written `Client` doubles implement `WithTransaction` by invoking the callback with an executor they made up, and they cannot implement `Tx` themselves: the marker is unexported.

primitives-go calls it the one hole in the guarantee, and the compiler cannot close it, because the function has to be exported for tests in other modules to reach. So the line is held by lint instead. This `forbidigo` rule fails any call to it, and an exclusion further down the file relaxes the rule for `_test.go` and nothing else. The exclusion is scoped by message text, not by linter, so `forbidigo`'s other rule (`t.SkipNow`) keeps applying in tests.

`make lint` is what runs this: the `golang_lint` target runs `golangci-lint run --config=.golangci.yml ./...` in the pinned container image.

The consequence for the claim in the README: "a `Tx` is producible only inside `Client.WithTransaction`" is true of production code in this repository because of the type plus this rule, not because of the type alone. A consumer who wants the same guarantee in their own code has to copy the rule.
