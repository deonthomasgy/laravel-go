# Deployment

> **Status:** Planned for a future Laravel Go release. This page defines the intended Go API and behavior; the current `v0.1.0` release does not include this subsystem yet.

Build, configure, and run a Laravel Go application reliably in production.

## Laravel behavior

Laravel Go aims to preserve the conceptual behavior of the corresponding Laravel feature while avoiding language-specific implementation details.

- **Introduction** — behavior covered by the Laravel reference design.
- **Building for production** — behavior covered by the Laravel reference design.
- **What goes on the server** — behavior covered by the Laravel reference design.
- **Environment configuration** — behavior covered by the Laravel reference design.
- **Running the server** — behavior covered by the Laravel reference design.
- **Running migrations** — behavior covered by the Laravel reference design.
- **Queue workers and the scheduler** — behavior covered by the Laravel reference design.
- **Deploying to Laravel Cloud** — behavior covered by the Laravel reference design.

## Laravel Go design

Deployment follows the Go model: compile a static binary, inject configuration through environment variables, expose the health endpoint, and terminate gracefully on SIGTERM.

The intended public package is `framework/foundation and deployment adapters`. APIs will be small, composable, and backed by standard Go interfaces where replacement or testing matters.

## Planned API

```go
go build -trimpath -ldflags="-s -w" -o bin/app .
APP_ENV=production APP_DEBUG=false ./bin/app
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
