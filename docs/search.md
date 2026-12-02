# Search

> **Status:** Planned for a future Laravel Go release. This page defines the intended Go API and behavior; the current `v0.1.0` release does not include this subsystem yet.

Index and query application models.

## Laravel behavior

Laravel Go aims to preserve the conceptual behavior of the corresponding Laravel feature while avoiding language-specific implementation details.

- **Introduction** — behavior covered by the Laravel reference design.
- **Configuration** — behavior covered by the Laravel reference design.
- **Making models searchable** — behavior covered by the Laravel reference design.
- **Searching** — behavior covered by the Laravel reference design.
- **Semantic search** — behavior covered by the Laravel reference design.
- **Keeping the index in sync** — behavior covered by the Laravel reference design.
- **Custom engines** — behavior covered by the Laravel reference design.
- **Testing** — behavior covered by the Laravel reference design.

## Laravel Go design

Search will define an engine interface and support database-backed full-text search first. Engine-specific query options will live in dedicated packages.

The intended public package is `framework/search`. APIs will be small, composable, and backed by standard Go interfaces where replacement or testing matters.

## Planned API

```go
results, err := search.Query(ctx, "invoice:*", search.Options{Limit: 20})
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
