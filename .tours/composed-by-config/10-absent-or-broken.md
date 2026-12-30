Every slot in `New` goes through `resolve`, and it is the same distinction `need` draws for surfaces and `InvokeHooks` draws for hooks:

- Nobody registered a `T`: `fn` is never called. The subsystem contributes nothing.
- A `T` was registered and its provider failed: the error is kept, wrapped with the type's name, and every later `resolve` becomes a no-op. `New` reports the first failure.

This is what lets `New` be a walk of what the config named instead of a list of what a service must have.

The distinction is drawn by `injection.InvokeOptional` in primitives-go, and its doc explains why it asks the injector whether `T` is registered before invoking, instead of matching the error against `do.ErrServiceNotFound`. `do` reports a provider that itself invoked something unregistered with that same sentinel, so the sentinel cannot say whether the missing thing was `T` or something `T` needed. Registration presence can. Once `T` is known to be registered, every error is a build failure, a nested not-found included.

`isAbsent` covers the other half. `InvokeOptional` yields a zero `T` for an unregistered service, which is a nil interface for some components and a typed nil pointer for the rest. `any(v) == nil` reads the second as a live component and would hand shutdown a nil receiver, so the check is by reflection.

One component cannot travel through `resolve`: the operations queue is registered under a name rather than a type, so `resolveOperationsQueue` draws the same distinction by hand against the named key.
