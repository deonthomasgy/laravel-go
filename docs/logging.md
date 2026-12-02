# Logging

> **Status:** Planned for a future Laravel Go release. This page defines the intended Go API and behavior; the current `v0.1.0` release does not include this subsystem yet.

Write structured application logs with contextual information.

## Laravel behavior

Laravel Go aims to preserve the conceptual behavior of the corresponding Laravel feature while avoiding language-specific implementation details.

- **Introduction** — behavior covered by the Laravel reference design.
- **Configuration** — behavior covered by the Laravel reference design.
- **Writing log messages** — behavior covered by the Laravel reference design.
- **Request context** — behavior covered by the Laravel reference design.
- **Errors and panics** — behavior covered by the Laravel reference design.
- **Framework log lines** — behavior covered by the Laravel reference design.
- **Sending logs elsewhere** — behavior covered by the Laravel reference design.

## Laravel Go design

Laravel Go will use the standard log/slog package. The application logger will accept request IDs and other context fields without introducing a custom logging abstraction.

The intended public package is `framework/foundation and logging`. APIs will be small, composable, and backed by standard Go interfaces where replacement or testing matters.

## Planned API

```go
logger.Info("user created", "user_id", user.ID, "request_id", requestID)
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
