# Inertia

> **Status:** Planned for a future Laravel Go release. This page defines the intended Go API and behavior; the current `v0.1.0` release does not include this subsystem yet.

Build modern React, Vue, or Svelte applications with server-driven navigation.

## Laravel behavior

Laravel Go aims to preserve the conceptual behavior of the corresponding Laravel feature while avoiding language-specific implementation details.

- **Introduction** — behavior covered by the Laravel reference design.
- **The Inertia middleware** — behavior covered by the Laravel reference design.
- **The root view** — behavior covered by the Laravel reference design.
- **Rendering pages** — behavior covered by the Laravel reference design.
- **Shared data** — behavior covered by the Laravel reference design.
- **Links and prefetching** — behavior covered by the Laravel reference design.
- **Forms** — behavior covered by the Laravel reference design.
- **Polling** — behavior covered by the Laravel reference design.
- **Live props** — behavior covered by the Laravel reference design.
- **Error pages** — behavior covered by the Laravel reference design.

## Laravel Go design

The Inertia adapter will implement the protocol on top of Go templates and HTTP responses. It will remain optional and avoid coupling the core framework to a frontend framework.

The intended public package is `framework/inertia`. APIs will be small, composable, and backed by standard Go interfaces where replacement or testing matters.

## Planned API

```go
return inertia.Render("Users/Index", inertia.Page{
    "Props": map[string]any{"users": users},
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
