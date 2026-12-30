`RegisterTransports` is the second call a consumer makes, and it takes no config. It reads presence off the injector instead: `mountTransports` calls one method like this per surface, gRPC lane then HTTP lane, alphabetical within each so the mounted names and the OpenAPI document are the same on every boot.

Read `billing()` top to bottom as "what this surface is built from":

- `need[billing.Store]` returns false when nobody registered one. The method returns, nothing is recorded, and no error is set. A config naming no billing registers no store, so no surface mounts, and that is not a failure. A store that was registered and cannot be built sets `m.err` instead.
- `m.caller` is where a missing `Transports.Extractor` becomes `ErrNilPrincipalExtractor`. The check sits here rather than at the top of `mountTransports` so that a consumer who configured nothing to mount has said nothing wrong.
- `m.t.Authorizers.BillingAccounts` is passed even when nil. It is a required seam, and letting the nil travel to the constructor makes the refusal billing's own sentinel rather than one this package invents.

`mountedGRPC` appends to the `[]grpcserver.RegistrationFunc` that the gRPC server's provider resolves. `RegisterTransports` owns that key, and `do` refuses a second provider for a type, which is why an application's own gRPC services arrive through `Transports.Registrations`.

Error mappers are not registered here. `Register` already installed all of them unconditionally, so a mount has nothing to switch on. The one standing exception is `operations/http.New`, which installs its own HTTP mapper when that surface mounts.

All of this is lazy too: nothing mounts until `New` invokes it.
