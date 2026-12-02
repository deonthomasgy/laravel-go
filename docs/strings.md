# Strings

> **Status:** Planned for a future Laravel Go release. This page defines the intended Go API and behavior; the current `v0.1.0` release does not include this subsystem yet.

Manipulate and format application strings.

## Laravel behavior

Laravel Go aims to preserve the conceptual behavior of the corresponding Laravel feature while avoiding language-specific implementation details.

- **Introduction** — behavior covered by the Laravel reference design.
- **Available methods** — behavior covered by the Laravel reference design.
- **Random strings and identifiers** — behavior covered by the Laravel reference design.

## Laravel Go design

String helpers will wrap safe standard-library operations and avoid locale-sensitive transformations unless explicitly requested.

The intended public package is `framework/strings`. APIs will be small, composable, and backed by standard Go interfaces where replacement or testing matters.

## Planned API

```go
slug := strings.Slug("Laravel Go")
limit := strings.Limit(content, 120)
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
