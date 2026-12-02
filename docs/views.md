# Views

> **Status:** Planned for a future Laravel Go release. This page defines the intended Go API and behavior; the current `v0.1.0` release does not include this subsystem yet.

Render server-side HTML with a Go-native template engine.

## Laravel behavior

Laravel Go aims to preserve the conceptual behavior of the corresponding Laravel feature while avoiding language-specific implementation details.

- **Introduction** — behavior covered by the Laravel reference design.
- **Creating and rendering views** — behavior covered by the Laravel reference design.
- **Passing data to views** — behavior covered by the Laravel reference design.
- **Rendering fragments** — behavior covered by the Laravel reference design.
- **Reloading and deploying views** — behavior covered by the Laravel reference design.
- **Views from packages** — behavior covered by the Laravel reference design.
- **Other template engines** — behavior covered by the Laravel reference design.
- **Testing views** — behavior covered by the Laravel reference design.

## Laravel Go design

Views will use html/template by default. The rendering API will support layouts, sections, components, and escaping while keeping template lookup explicit.

The intended public package is `framework/view`. APIs will be small, composable, and backed by standard Go interfaces where replacement or testing matters.

## Planned API

```go
view := view.New(view.Config{Directory: "templates"})
return view.Render("home", map[string]any{"Title": "Dashboard"})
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
