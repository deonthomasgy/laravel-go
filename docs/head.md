# Head Metadata

> **Status:** Planned for a future Laravel Go release. This page defines the intended Go API and behavior; the current `v0.1.0` release does not include this subsystem yet.

Manage page titles, meta tags, and shared head metadata.

## Laravel behavior

Laravel Go aims to preserve the conceptual behavior of the corresponding Laravel feature while avoiding language-specific implementation details.

- **Introduction** — behavior covered by the Laravel reference design.
- **Rendering the head** — behavior covered by the Laravel reference design.
- **Setting defaults** — behavior covered by the Laravel reference design.
- **Metadata for routes** — behavior covered by the Laravel reference design.
- **Metadata for a page** — behavior covered by the Laravel reference design.
- **Open Graph and Twitter** — behavior covered by the Laravel reference design.
- **Icons, hints, and other tags** — behavior covered by the Laravel reference design.
- **Structured data** — behavior covered by the Laravel reference design.
- **Testing the head** — behavior covered by the Laravel reference design.

## Laravel Go design

The head package will accumulate metadata per request and serialize it safely into the final HTML document.

The intended public package is `framework/head`. APIs will be small, composable, and backed by standard Go interfaces where replacement or testing matters.

## Planned API

```go
head := head.New()
head.SetTitle("Users")
head.AddMeta("description", "Manage application users")
return view.Render("users", head.Data())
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
