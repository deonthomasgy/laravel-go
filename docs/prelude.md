# The Prelude

> **Status:** Planned for a future Laravel Go release. This page defines the intended Go API and behavior; the current `v0.1.0` release does not include this subsystem yet.

Import the small set of framework types required for most Laravel Go applications.

## Laravel behavior

Laravel Go aims to preserve the conceptual behavior of the corresponding Laravel feature while avoiding language-specific implementation details.

- **Introduction** — behavior covered by the Laravel reference design.
- **What the prelude includes** — behavior covered by the Laravel reference design.
- **Importing everything else** — behavior covered by the Laravel reference design.
- **The testing prelude** — behavior covered by the Laravel reference design.

## Laravel Go design

The prelude will be a convenience package, not a required dependency. It re-exports stable, frequently used types while keeping the underlying packages independently importable.

The intended public package is `framework/httpx, framework/routing, and framework/foundation`. APIs will be small, composable, and backed by standard Go interfaces where replacement or testing matters.

## Planned API

```go
import "github.com/deonthomasgy/laravel-go/prelude"

var _ prelude.Handler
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
