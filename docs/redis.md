# Redis

> **Status:** Planned for a future Laravel Go release. This page defines the intended Go API and behavior; the current `v0.1.0` release does not include this subsystem yet.

Use Redis for caching, sessions, queues, and locks.

## Laravel behavior

Laravel Go aims to preserve the conceptual behavior of the corresponding Laravel feature while avoiding language-specific implementation details.

- **Introduction** — behavior covered by the Laravel reference design.
- **Configuration** — behavior covered by the Laravel reference design.
- **Running commands** — behavior covered by the Laravel reference design.
- **Pipelines and transactions** — behavior covered by the Laravel reference design.
- **Pub / Sub** — behavior covered by the Laravel reference design.
- **Blocking commands** — behavior covered by the Laravel reference design.
- **Lost connections** — behavior covered by the Laravel reference design.
- **Adding connections at runtime** — behavior covered by the Laravel reference design.

## Laravel Go design

Redis integrations will use a maintained Go client behind narrow interfaces. The framework will not expose client-specific APIs outside adapter packages.

The intended public package is `framework/redis`. APIs will be small, composable, and backed by standard Go interfaces where replacement or testing matters.

## Planned API

```go
client, err := redis.Open(ctx, redis.Options{Address: "127.0.0.1:6379"})
if err != nil { return err }
defer client.Close()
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
