# Events

> **Status:** Planned for a future Laravel Go release. This page defines the intended Go API and behavior; the current `v0.1.0` release does not include this subsystem yet.

Decouple application behavior with events and listeners.

## Laravel behavior

Laravel Go aims to preserve the conceptual behavior of the corresponding Laravel feature while avoiding language-specific implementation details.

- **Introduction** — behavior covered by the Laravel reference design.
- **Defining events** — behavior covered by the Laravel reference design.
- **Defining listeners** — behavior covered by the Laravel reference design.
- **Dispatching events** — behavior covered by the Laravel reference design.
- **Queued listeners** — behavior covered by the Laravel reference design.
- **Database transactions** — behavior covered by the Laravel reference design.
- **Testing events** — behavior covered by the Laravel reference design.

## Laravel Go design

Events will be typed Go values dispatched through a dispatcher. Listeners subscribe by event type and run synchronously by default, with an optional asynchronous queue adapter.

The intended public package is `framework/events`. APIs will be small, composable, and backed by standard Go interfaces where replacement or testing matters.

## Planned API

```go
events.Dispatch(ctx, UserRegistered{UserID: user.ID})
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
