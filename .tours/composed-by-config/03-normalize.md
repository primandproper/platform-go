Presence is not decided by the env parser and not by `Register`. It is decided in these ten lines.

1. `EnsureDefaults` first, so a service that named itself once is not failed for the four pillar names it did not repeat.
2. `cfgnorm.UnconfiguredToNil` releases every sub-config nothing was put into. This is the load-bearing step: until it runs, every subsystem looks configured, and validation would be a validation of the entire module.
3. `subdefaults.Ensure` applies the survivors' own defaults, and only now. Every constructor in the module defaults before validating, so a parent that validates sub-configs it did not construct has to do the same. Doing it any earlier would fill in every allocated sub-config, and nothing would look unconfigured again. The helper is this module's own (`internal/subdefaults`) and reaches only this module's configs: a primitives-go config is never written to, and validates and builds from a defaulted copy of itself.

`UnconfiguredToNil` lives in primitives-go (`config/cfgnorm`), and its test for "unconfigured" is not the zero value. It parses a fresh instance of the field's type against an empty environment and compares with `reflect.DeepEqual`. A zero check would never fire: `,init` recurses into nested pointers and `envDefault` fills fields, so `databasecfg.Config` is never zero after parsing. The documented consequence: a block that spells out nothing but the library's own defaults configures nothing, and is released.

Below the highlight, the sub-config rules are deliberately empty. `validation.Field(&cfg.Audit)` with no rules means exactly "if this subsystem is present, it validates itself", because ozzo dereferences the pointer and finds nothing to validate behind a nil one.

This method mutates the config, which is why `Register` documents that it must be called first.
