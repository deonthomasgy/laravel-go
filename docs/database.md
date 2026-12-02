# Database

> **Status:** Planned for a future Laravel Go release. This page defines the intended Go API and behavior; the current `v0.1.0` release does not include this subsystem yet.

Connect Laravel Go applications to relational databases.

## Laravel behavior

Laravel Go aims to preserve the conceptual behavior of the corresponding Laravel feature while avoiding language-specific implementation details.

- **Introduction** — behavior covered by the Laravel reference design.
- **Configuration** — behavior covered by the Laravel reference design.
- **Running queries** — behavior covered by the Laravel reference design.
- **Transactions** — behavior covered by the Laravel reference design.
- **Using multiple connections** — behavior covered by the Laravel reference design.
- **Read and write connections** — behavior covered by the Laravel reference design.
- **Listening for queries** — behavior covered by the Laravel reference design.
- **Native SQLx access** — behavior covered by the Laravel reference design.
- **Testing** — behavior covered by the Laravel reference design.

## Laravel Go design

The database layer will use database/sql and support PostgreSQL, MySQL, and SQLite. Connections will be configured centrally and exposed through context-scoped access.

The intended public package is `framework/database`. APIs will be small, composable, and backed by standard Go interfaces where replacement or testing matters.

## Planned API

```go
db, err := database.Open(ctx, database.Config{Driver: "postgres", DSN: dsn})
if err != nil { return err }
defer db.Close()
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
