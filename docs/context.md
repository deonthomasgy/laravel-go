# The Context

> **Status:** Planned for a future Laravel Go release. This page defines the intended Go API and behavior; the current `v0.1.0` release does not include this subsystem yet.

Carry request-scoped values safely through a call tree.

## Laravel behavior

Laravel Go aims to preserve the conceptual behavior of the corresponding Laravel feature while avoiding language-specific implementation details.

- **Introduction** — behavior covered by the Laravel reference design.
- **Adding to the context** — behavior covered by the Laravel reference design.
- **Memoizing with once** — behavior covered by the Laravel reference design.
- **Spawned tasks** — behavior covered by the Laravel reference design.

## Laravel Go design

The context package will build on context.Context and provide typed helpers for values that must follow a request through handlers, services, and queued work.

The intended public package is `framework/context`. APIs will be small, composable, and backed by standard Go interfaces where replacement or testing matters.

## Planned API

```go
ctx := context.WithValue(request.Context(), requestIDKey, id)
return httpx.JSON(http.StatusOK, map[string]string{"request_id": id})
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
