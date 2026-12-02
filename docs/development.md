# Development

> **Status:** Planned for a future Laravel Go release. This page defines the intended Go API and behavior; the current `v0.1.0` release does not include this subsystem yet.

Set up a productive local development loop with live application configuration, repeatable builds, and framework tooling.

## Laravel behavior

Laravel Go aims to preserve the conceptual behavior of the corresponding Laravel feature while avoiding language-specific implementation details.

- **Introduction** — behavior covered by the Laravel reference design.
- **Running your application locally** — behavior covered by the Laravel reference design.
- **Managing Cargo build artifacts and disk space** — behavior covered by the Laravel reference design.
- **Developing with AI agents** — behavior covered by the Laravel reference design.

## Laravel Go design

The Go CLI owns project creation and process orchestration. The framework remains a normal Go library, so standard Go tooling works without a custom compiler or code-generation step.

The intended public package is `cmd/laravel and framework/foundation`. APIs will be small, composable, and backed by standard Go interfaces where replacement or testing matters.

## Planned API

```go
laravel dev
laravel route:list
go test ./...
go build ./...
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
