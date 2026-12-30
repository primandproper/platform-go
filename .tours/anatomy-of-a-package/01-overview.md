Every package in this module that owns a table is built from the same parts: a `Store` interface, one SQL implementation of it, DDL per dialect, a generated mock, a `config` subpackage, and options where absent means noop. Most also carry a `Hooks` interface.

This tour walks one package, `waitlists`, in the order a service meets it: from the composition root that asks for a store, down through construction, into one write, and out to the schema and the test double.

By the end you should be able to open any sibling (`comments`, `settings`, `issuereports`, `webhooks`) and know which file answers which question, and why each part exists.

Two things get one step each here and no more, because sibling tours cover them: why a write takes a `Tx`, and how a statement becomes a generated querier method.

Press `j` to go on.
