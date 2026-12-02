# Query Builder

> **Status:** Planned for a future Laravel Go release. This page defines the intended Go API and behavior; the current `v0.1.0` release does not include this subsystem yet.

Build safe, composable SQL queries.

## Laravel behavior

Laravel Go aims to preserve the conceptual behavior of the corresponding Laravel feature while avoiding language-specific implementation details.

- **Introduction** — behavior covered by the Laravel reference design.
- **Running queries** — behavior covered by the Laravel reference design.
- **Select statements** — behavior covered by the Laravel reference design.
- **Conditions** — behavior covered by the Laravel reference design.
- **Ordering, grouping, limit, and offset** — behavior covered by the Laravel reference design.
- **Conditional clauses** — behavior covered by the Laravel reference design.
- **Joins** — behavior covered by the Laravel reference design.
- **Unions** — behavior covered by the Laravel reference design.
- **Raw expressions** — behavior covered by the Laravel reference design.
- **Inserts** — behavior covered by the Laravel reference design.

## Laravel Go design

The query builder will use parameterized SQL exclusively and provide fluent methods for filtering, ordering, joins, aggregates, and transactions.

The intended public package is `framework/database`. APIs will be small, composable, and backed by standard Go interfaces where replacement or testing matters.

## Planned API

```go
users, err := db.Table("users").
    Where("active", true).
    OrderBy("created_at", "desc").
    Limit(25).
    All(ctx)
```

The example illustrates the target shape of the API. Exact names and signatures may change before the subsystem is released.

## Operational considerations

- Configuration comes from environment variables and application configuration providers.
- Long-running operations accept `context.Context` and honor cancellation and deadlines.
- Errors are returned to the caller and may be translated into HTTP or console responses at the boundary.
- Implementations use deterministic behavior in tests and do not depend on global state.
- Expensive or external resources are released through `Close`, `Shutdown`, or another explicit lifecycle method.

## Testing

Test this subsystem with the standard Go `testing` package. Prefer in-memory adapters for unit tests and isolate external services behind interfaces. Use `httptest` for HTTP behavior and `t.TempDir()` for filesystem behavior.

## Current status

- [ ] Public API stabilized
- [ ] Reference implementation completed
- [ ] Documentation examples verified
- [ ] Integration tests added
- [ ] Included in the next tagged release
