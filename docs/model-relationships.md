# Model Relationships

> **Status:** Planned for a future Laravel Go release. This page defines the intended Go API and behavior; the current `v0.1.0` release does not include this subsystem yet.

Express associations between models.

## Laravel behavior

Laravel Go aims to preserve the conceptual behavior of the corresponding Laravel feature while avoiding language-specific implementation details.

- **Introduction** — behavior covered by the Laravel reference design.
- **Declaring relationships** — behavior covered by the Laravel reference design.
- **Querying related models** — behavior covered by the Laravel reference design.
- **Filtering by related rows** — behavior covered by the Laravel reference design.
- **Eager loading** — behavior covered by the Laravel reference design.
- **Creating and updating related models** — behavior covered by the Laravel reference design.
- **Attaching and syncing join rows** — behavior covered by the Laravel reference design.
- **Defining join-row models** — behavior covered by the Laravel reference design.
- **Polymorphic relationships** — behavior covered by the Laravel reference design.
- **Serializing relationships** — behavior covered by the Laravel reference design.

## Laravel Go design

Relationships will be represented by explicit methods or query types. The API will avoid reflection-heavy ORM conventions while supporting joins and eager loading.

The intended public package is `framework/models`. APIs will be small, composable, and backed by standard Go interfaces where replacement or testing matters.

## Planned API

```go
posts, err := user.Posts(ctx).Where("published", true).All(ctx)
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
