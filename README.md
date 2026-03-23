# tags

A shared, zero-dependency Go library for consistent tag handling across Laenen Partners services.

Tags are `key:value` strings stored as Postgres `TEXT[]` arrays. They support scoped filtering, internal/public classification, and efficient array operations.

## Install

```sh
go get github.com/laenen-partners/tags
```

## Tag format

```
key:value
```

- **Key** — lowercase alphanumeric, hyphens, underscores, dots (`[a-z0-9._-]+`)
- **Value** — same as key, plus colons allowed (`[a-z0-9._:-]+`)
- **Internal tags** — keys prefixed with `_` are private and never exposed to API consumers

```
tenant:acme                    # scoped public tag
status:running                 # status as a filterable tag
_user:svc-account-3            # internal, auto-injected by middleware
entity:urn:file:abc            # colons allowed in values
```

## Usage

### Creating tags

```go
import "github.com/laenen-partners/tags"

// From raw strings
s, err := tags.New("tenant:acme", "status:running", "_user:svc-1")

// Panic on error (tests only)
s := tags.MustNew("tenant:acme", "team:platform")

// From a map
s := tags.FromMap(map[string]string{
    "tenant": "acme",
    "team":   "platform",
})

// From Postgres TEXT[] scan result
s := tags.FromStrings(row.Tags)
```

### Convenience builders

All builders validate their input and return an error if the value contains invalid characters.

```go
tag, err := tags.Tenant("acme")           // "tenant:acme", nil
tag, err := tags.Workspace("ws-1")        // "workspace:ws-1", nil
tag, err := tags.Principal("user-1")      // "principal:user-1", nil
tag, err := tags.Entity("file-abc")       // "entity:file-abc", nil
tag, err := tags.Team("platform")         // "team:platform", nil
tag, err := tags.Status("running")        // "status:running", nil

// Any prefix
tag, err := tags.Build("custom", "value") // "custom:value", nil

// Invalid input is rejected
_, err := tags.Tenant("ACME")             // error: invalid character
```

### Lookup

```go
s.Has("tenant")               // true
s.Get("tenant")               // "acme", true
s.Value("tenant")             // "acme"
s.Len()                       // 3
```

### Public and internal tags

Keys prefixed with `_` are internal. Use this to separate platform-managed metadata from user-facing tags.

```go
s, _ := tags.New("tenant:acme", "_user:svc-1", "_service:api")

pub := s.Public()             // only tenant:acme
int := s.Internal()           // _user:svc-1, _service:api

tags.IsInternal("_user")      // true
tags.IsInternal("tenant")     // false
```

### Filtering

```go
s.WithPrefix("owner")         // all tags whose key starts with "owner"
s.HasAll(required)            // true if s contains every tag in required (key + value)
s.HasKeys("tenant", "team")   // true if both keys exist (any value)
```

### Enabled / disabled status

Every entity can carry a consistent active/disabled lifecycle, inspired by the [Stripe API pattern](https://docs.stripe.com). When an entity is disabled, a machine-readable reason is always required — making it trivial to show why something is off and what to do about it.

```go
// Start active
s, _ := tags.New(tags.Active(), "tenant:acme")
s.IsActive()        // true
s.IsDisabled()      // false
s.DisabledReason()  // ""

// Disable with a reason
s2, err := s.Disable("terms-of-service")
s2.IsActive()        // false
s2.IsDisabled()      // true
s2.DisabledReason()  // "terms-of-service"

// Re-enable (reason is removed automatically)
s3 := s2.Enable()
s3.IsActive()        // true
s3.DisabledReason()  // ""
```

The `Disabled` builder creates both tag strings at once for use in `New`:

```go
status, reason, err := tags.Disabled("fraud")
s, _ := tags.New(status, reason, "tenant:acme")
// status:disabled, disabled-reason:fraud, tenant:acme
```

All inputs are validated — `Disable("INVALID REASON")` returns an error.

This gives you a uniform way to filter, display, and act on disabled entities across every service — no ad-hoc boolean columns needed.

### Visibility

Every entity can declare who is allowed to see it. The `visibility` tag uses a small set of well-known values that map directly to access control rules in `ScopedStore`.

```go
// Default — all workspace members can see it
s, _ := tags.New(tags.Public(), "tenant:acme")
s.IsPublic()       // true

// Or simply omit the tag — unset defaults to public
s2 := tags.MustNew("tenant:acme")
s2.IsPublic()      // true

// Team-gated
s3 := tags.MustNew(tags.Restricted(), "tenant:acme", "team:platform")
s3.IsRestricted()  // true
s3.IsPublic()      // false
s3.Visibility()    // "restricted"

// Owner/creator only
s4 := tags.MustNew(tags.Private(), "tenant:acme", "principal:user-1")
s4.IsPrivate()     // true

// Admins only
s5 := tags.MustNew(tags.Confidential(), "tenant:acme")
s5.IsConfidential() // true
```

| Visibility | Tag | Who can see | ScopedStore behavior |
|---|---|---|---|
| (unset) / `public` | `visibility:public` | All workspace members | No filter |
| `restricted` | `visibility:restricted` | Members of assigned teams | `ExcludeTag` + `UnlessTags` |
| `private` | `visibility:private` | Creator only | `ExcludeTag` + `UnlessTags` with `principal:` tag |
| `confidential` | `visibility:confidential` | Admins only | `ExcludeTag`, no `UnlessTags` bypass |

### Mutation (immutable)

All mutation methods return a new `Set`, leaving the original unchanged.

```go
s2, err := s.With("status", "done")  // add or replace (validates input)
s3 := s.Without("status")            // remove keys
s4 := s.Merge(other)                 // combine sets (other wins on conflict)
```

### Serialization

```go
// To Postgres TEXT[] (sorted, deterministic)
s.Strings()  // []string{"status:running", "tenant:acme"}

// To map
s.Map()      // map[string]string{"tenant": "acme", "status": "running"}
```

### Postgres queries

Tags are stored as `TEXT[]` and queried with array operators:

```sql
CREATE TABLE jobs (
    id    UUID PRIMARY KEY,
    tags  TEXT[] NOT NULL DEFAULT '{}'
);

CREATE INDEX idx_jobs_tags ON jobs USING GIN (tags);
```

#### Contains all (AND filter)

```go
required := tags.MustNew("tenant:acme", "status:running")
expr, arg := tags.ContainsQuery("tags", required)
// expr = "tags @> $1"
// arg  = []string{"status:running", "tenant:acme"}

rows, err := db.Query("SELECT * FROM jobs WHERE "+expr, pq.Array(arg))
```

#### Overlaps any (OR filter)

```go
any := tags.MustNew("team:platform", "team:infra")
expr, arg := tags.OverlapsQuery("tags", any)
// expr = "tags && $1"
// arg  = []string{"team:infra", "team:platform"}

rows, err := db.Query("SELECT * FROM jobs WHERE "+expr, pq.Array(arg))
```

### Validation

Validate at the API boundary, not on read.

```go
err := tags.Validate("tenant:acme")           // nil
err := tags.Validate("BAD TAG")               // error
err := tags.ValidateAll([]string{...})         // first error
```

## Well-known prefixes

| Prefix | Constant | Description |
|---|---|---|
| `tenant` | `tags.PrefixTenant` | Top-level isolation boundary |
| `workspace` | `tags.PrefixWorkspace` | Subdivision within a tenant |
| `principal` | `tags.PrefixPrincipal` | Actor (user, service account, API key) |
| `entity` | `tags.PrefixEntity` | The resource being tagged |
| `team` | `tags.PrefixTeam` | Organizational grouping |
| `status` | `tags.PrefixStatus` | Lifecycle state (`active`, `disabled`) |
| `disabled-reason` | `tags.PrefixDisabledReason` | Machine-readable reason an entity is disabled |
| `visibility` | `tags.PrefixVisibility` | Access control level (`public`, `restricted`, `private`, `confidential`) |

Custom prefixes are always allowed via `tags.Build(key, value)`.

## Design decisions

- **Map-backed, slice-serialized** — `Set` uses `map[string]string` internally for O(1) lookups, but serializes to sorted `[]string` for deterministic Postgres storage and GIN indexing.
- **Immutable mutation** — `With`, `Without`, and `Merge` return new sets. No accidental side effects when passing tags between services.
- **Validate on write, not read** — `FromStrings` silently skips invalid tags so the read path never fails. All builders (`Build`, `Tenant`, `With`, `Disable`, etc.) validate their input and return errors for invalid characters. Additional boundary validation is available via `Validate`/`ValidateAll`.
- **Internal prefix convention** — `_` prefixed keys are auto-injected by middleware (from `X-User-ID`, `X-Service-ID` headers) and stripped before API responses.
- **Zero value is safe** — an uninitialized `Set` behaves as empty for all read operations.

## License

[MIT](LICENSE)
