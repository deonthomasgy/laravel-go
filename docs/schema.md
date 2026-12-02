# Schema Builder

> **Status:** Planned for a future Laravel Go release. This page defines the intended Go API and behavior; the current `v0.1.0` release does not include this subsystem yet.

Define and evolve database schemas in Go.

## Laravel behavior

Laravel Go aims to preserve the conceptual behavior of the corresponding Laravel feature while avoiding language-specific implementation details.

- **Introduction** — behavior covered by the Laravel reference design.
- **Tables** — behavior covered by the Laravel reference design.
- **Columns** — behavior covered by the Laravel reference design.
- **Indexes** — behavior covered by the Laravel reference design.
- **Foreign keys** — behavior covered by the Laravel reference design.
- **Check constraints** — behavior covered by the Laravel reference design.
- **Vector columns** — behavior covered by the Laravel reference design.
- **Changing large tables** — behavior covered by the Laravel reference design.
- **Inspecting the schema** — behavior covered by the Laravel reference design.

## Laravel Go design

The schema builder will support tables, columns, indexes, foreign keys, and portable schema operations. Database-specific changes will be explicit.

The intended public package is `framework/database`. APIs will be small, composable, and backed by standard Go interfaces where replacement or testing matters.

## Planned API

```go
err := schema.CreateTable("users", func(table *schema.Table) {
    table.ID("id")
    table.String("name")
    table.Timestamp("created_at")
})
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
