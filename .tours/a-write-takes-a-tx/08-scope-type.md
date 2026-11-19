A few lines further into `CreateComment` the scope is settled, and this helper is where the shape of `tenancy.Scope` becomes visible from platform-go.

First the rule it implements. `Comment` has a `Scope` field, so the write could have read the tenant off the entity and skipped the argument. The `Store` interface comment records that this was considered and rejected: a scope read from a field is a scope *derived* from another value, which makes "which tenant is this write for" answerable only by reading a struct the caller assembled somewhere else. So the argument is what the statement binds. An entity naming a different scope is `ErrScopeMismatch`, refused and not corrected; an entity naming none adopts the argument.

"Naming none" is `comment.Scope != (tenancy.Scope{})`, and that test only means something because of how the type is built. In primitives-go (v2.17.1) it is:

```go
type Scope struct {
	owner string // the identifier as stored; empty for Global
	known bool   // separates Global from the zero value
}
```

| Value | `known` | `owner` | Meaning |
| --- | --- | --- | --- |
| `Scope{}` | false | `""` | nobody decided |
| `tenancy.Global()` | true | `""` | data belonging to no tenant |
| `tenancy.Of("acct_1")` | true | `"acct_1"` | that tenant |

A string can only spell two of those three. Its empty value reads as "no filter" in any query that concatenates it, and an owner ID typed `string` is indistinguishable from every other string argument, so two can be swapped silently. With the struct, the absence of an owner has to be said, and it is said as `Global()`.

`Global()` is a scope like any other and matches only itself: a global row is invisible to a tenant scope and the reverse. It is stored as the empty identifier, so a single-tenant application passes it everywhere, every row carries `""`, every read filters on `""`, and the filter never excludes anything.

`Of("")` does not return `Global()`. It returns the zero value, because an empty ID in a caller's hand is a failed lookup, not a request for the global scope.
