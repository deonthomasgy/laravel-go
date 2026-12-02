# Request Lifecycle

> **Status:** Planned for a future Laravel Go release. This page defines the intended Go API and behavior; the current `v0.1.0` release does not include this subsystem yet.

Understand how a request travels through the router, middleware, handler, and response writer.

## Laravel behavior

Laravel Go aims to preserve the conceptual behavior of the corresponding Laravel feature while avoiding language-specific implementation details.

- **Introduction** — behavior covered by the Laravel reference design.
- **Starting up** — behavior covered by the Laravel reference design.
- **Handling a request** — behavior covered by the Laravel reference design.
- **Where your startup code goes** — behavior covered by the Laravel reference design.

## Laravel Go design

The lifecycle is explicit and observable. A request enters through net/http, is matched by the router, enriched with route parameters, passed through middleware, and finally converted into an httpx.Response.

The intended public package is `framework/foundation and framework/routing`. APIs will be small, composable, and backed by standard Go interfaces where replacement or testing matters.

## Planned API

```go
router.Use(requestContext)
router.Get("/users/{user}", showUser)

func showUser(request *httpx.Request) *httpx.Response {
    return httpx.JSON(http.StatusOK, request.Param("user"))
}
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
