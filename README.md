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

```go
tags.Tenant("acme")           // "tenant:acme"
tags.Workspace("ws-1")        // "workspace:ws-1"
tags.Principal("user-1")      // "principal:user-1"
tags.Entity("file-abc")       // "entity:file-abc"
tags.Team("platform")         // "team:platform"
tags.Status("running")        // "status:running"

// Any prefix
tags.Build("custom", "value") // "custom:value"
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

### Mutation (immutable)

All mutation methods return a new `Set`, leaving the original unchanged.

```go
s2 := s.With("status", "done")       // add or replace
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
| `status` | `tags.PrefixStatus` | Lifecycle state for facet filtering |

Custom prefixes are always allowed via `tags.Build(key, value)`.

## Design decisions

- **Map-backed, slice-serialized** — `Set` uses `map[string]string` internally for O(1) lookups, but serializes to sorted `[]string` for deterministic Postgres storage and GIN indexing.
- **Immutable mutation** — `With`, `Without`, and `Merge` return new sets. No accidental side effects when passing tags between services.
- **Validate on write, not read** — `FromStrings` silently skips invalid tags so the read path never fails. Validation is explicit at API boundaries via `Validate`/`ValidateAll`.
- **Internal prefix convention** — `_` prefixed keys are auto-injected by middleware (from `X-User-ID`, `X-Service-ID` headers) and stripped before API responses.
- **Zero value is safe** — an uninitialized `Set` behaves as empty for all read operations.

## License

[MIT](LICENSE)
