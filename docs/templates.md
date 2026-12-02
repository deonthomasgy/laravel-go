# Templates

> **Status:** Planned for a future Laravel Go release. This page defines the intended Go API and behavior; the current `v0.1.0` release does not include this subsystem yet.

Compose reusable layouts, partials, and components.

## Laravel behavior

Laravel Go aims to preserve the conceptual behavior of the corresponding Laravel feature while avoiding language-specific implementation details.

- **Introduction** — behavior covered by the Laravel reference design.
- **Displaying data** — behavior covered by the Laravel reference design.
- **Expressions** — behavior covered by the Laravel reference design.
- **Control structures** — behavior covered by the Laravel reference design.
- **Layouts** — behavior covered by the Laravel reference design.
- **Components with macros** — behavior covered by the Laravel reference design.
- **Laravel's helpers** — behavior covered by the Laravel reference design.
- **Filters** — behavior covered by the Laravel reference design.
- **Functions** — behavior covered by the Laravel reference design.
- **Whitespace control** — behavior covered by the Laravel reference design.

## Laravel Go design

Templates will support layouts and named partials without code generation. Components will be registered as render functions and invoked from templates.

The intended public package is `framework/view`. APIs will be small, composable, and backed by standard Go interfaces where replacement or testing matters.

## Planned API

```go
view.RegisterComponent("button", func(data map[string]any) (string, error) {
    return templates.Button(data), nil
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
