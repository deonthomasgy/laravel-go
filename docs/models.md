# Models

> **Status:** Planned for a future Laravel Go release. This page defines the intended Go API and behavior; the current `v0.1.0` release does not include this subsystem yet.

Represent and persist application data.

## Laravel behavior

Laravel Go aims to preserve the conceptual behavior of the corresponding Laravel feature while avoiding language-specific implementation details.

- **Introduction** — behavior covered by the Laravel reference design.
- **Declaring models** — behavior covered by the Laravel reference design.
- **Retrieving models** — behavior covered by the Laravel reference design.
- **Route model binding** — behavior covered by the Laravel reference design.
- **Creating models** — behavior covered by the Laravel reference design.
- **Updating models** — behavior covered by the Laravel reference design.
- **Deleting models** — behavior covered by the Laravel reference design.
- **Serializing models** — behavior covered by the Laravel reference design.
- **Hooks** — behavior covered by the Laravel reference design.
- **Events** — behavior covered by the Laravel reference design.

## Laravel Go design

Models will combine a typed schema with persistence behavior. The API will favor explicit queries and avoid hidden global state or magic property access.

The intended public package is `framework/models`. APIs will be small, composable, and backed by standard Go interfaces where replacement or testing matters.

## Planned API

```go
type User struct {
    ID        int64     `db:"id"`
    Name      string    `db:"name"`
    CreatedAt time.Time `db:"created_at"`
}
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
