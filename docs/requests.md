# Requests

> **Status:** Planned for a future Laravel Go release. This page defines the intended Go API and behavior; the current `v0.1.0` release does not include this subsystem yet.

Read headers, query parameters, route parameters, and request bodies.

## Laravel behavior

Laravel Go aims to preserve the conceptual behavior of the corresponding Laravel feature while avoiding language-specific implementation details.

- **Introduction** — behavior covered by the Laravel reference design.
- **Accessing the request** — behavior covered by the Laravel reference design.
- **Request path, host, and method** — behavior covered by the Laravel reference design.
- **Request headers** — behavior covered by the Laravel reference design.
- **Content negotiation** — behavior covered by the Laravel reference design.
- **Cookies** — behavior covered by the Laravel reference design.
- **Input** — behavior covered by the Laravel reference design.
- **Files** — behavior covered by the Laravel reference design.
- **Typed, validated input** — behavior covered by the Laravel reference design.
- **Input in middleware** — behavior covered by the Laravel reference design.

## Laravel Go design

Requests wrap net/http requests without hiding the standard library. Typed body decoding will be layered on top using encoding/json and small validation helpers.

The intended public package is `framework/httpx`. APIs will be small, composable, and backed by standard Go interfaces where replacement or testing matters.

## Planned API

```go
type CreateUser struct {
    Name string `json:"name"`
}

var input CreateUser
if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
    return httpx.JSONError(http.StatusBadRequest, "invalid JSON")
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
