Start with the cheapest of the three arguments to get wrong. Every RPC on this surface begins in `caller`, and this line is where the scope for the whole request is decided.

It comes off the authenticated principal and never off a request field. The comment on `caller` gives the reason: a tenant a client could name would be a cross-tenant read hiding behind a request field. So `CreateCommentRequest` has nowhere to put one.

`principal.Scope()` returns a `tenancy.Scope`, not a string, and the handler keeps it as that type in `request.scope` until it reaches the store. Nothing between here and the SQL converts it.

One caveat is recorded on `callers.Principal.Scope` itself: a principal that answers `tenancy.Global()` for a domain that should be filed per account is a legal value this layer cannot tell from a considered one. The typing rules out a forgotten scope, not a wrong one.
