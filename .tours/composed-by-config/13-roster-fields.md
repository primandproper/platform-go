Presence-as-composition has a failure mode that never breaks a build: a list that stopped being complete. Three tests in `service` hold the `Config` struct from three directions.

- **Struct to validation list.** `TestEverySubConfigIsValidated` (`config_fields_test.go`) parses `config.go` and asserts every pointer field appears in a `validation.Field(&cfg.X)` call. It reads source rather than values because a subsystem missing from the list accepts configurations it should refuse, and there is no failing value to construct for that. `Shredding` sat that way.
- **Struct to Register.** `TestRegister`'s "every sub-config field registers something" sets one field at a time and asserts the injector can build something it could not before.
- **Tree to struct.** This test. It walks the module for config packages that ship a `Register` bridge and requires each to be named by a field on `Config`, or listed in `exemptConfigPackages` with a reason.

The third direction is the one that actually failed. Six config packages shipped a bridge with no field to switch it on, so the only way to configure them was to assemble the sub-config by hand, and nothing reported it: a `Register` function nobody calls compiles as well as one everybody does.

The exemption roster above the test is checked both ways too. A `generic` entry must really have a type parameter on its bridge, an entry that gains a field must be deleted, and an exempt package that no longer ships a bridge fails the second loop here. The stated intent is that an exemption is a decision with its reason recorded, not a way to quiet the test.
