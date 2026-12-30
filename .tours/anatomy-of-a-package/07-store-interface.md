This is what the container holds and what application code should depend on. `SQLStore` is the only implementation the module ships; the interface exists so the mock, and a consumer's own narrower dependencies, have something to satisfy.

`Store` is two interfaces embedded, and the comment says why: they have two callers. `ListStore` is reached by whoever administers a deployment, `SignupStore` by the request path. A component depends on the half it uses, and `Store` is for the wiring that provides both.

The long comment above the type is the package's contract, and each heading in it is a rule the method set obeys:

- every write takes the caller's transaction
- every read takes an executor
- every write but one answers with the row it wrote
- the scope is an argument, even where the entity carries one

In this module the interface's doc comment is where the rules are stated, and the methods below it are instances. Other packages follow the same layout.
