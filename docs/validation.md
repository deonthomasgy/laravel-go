# Validation

> **Status:** Planned for a future Laravel Go release. This page defines the intended Go API and behavior; the current `v0.1.0` release does not include this subsystem yet.

Validate request input with composable, type-safe rules.

## Laravel behavior

Laravel Go aims to preserve the conceptual behavior of the corresponding Laravel feature while avoiding language-specific implementation details.

- **Introduction** — behavior covered by the Laravel reference design.
- **Validation quickstart** — behavior covered by the Laravel reference design.
- **Displaying errors and old input** — behavior covered by the Laravel reference design.
- **Authorization and rules from the request** — behavior covered by the Laravel reference design.
- **Validating in a handler** — behavior covered by the Laravel reference design.
- **Validating outside a request** — behavior covered by the Laravel reference design.
- **Filters that ignore bad values** — behavior covered by the Laravel reference design.
- **Available rules** — behavior covered by the Laravel reference design.
- **Conditional rules** — behavior covered by the Laravel reference design.
- **Nested objects** — behavior covered by the Laravel reference design.

## Laravel Go design

Validation will separate parsing from rule evaluation. Rules will be ordinary Go values, validation errors will expose field-level details, and typed input structs will remain optional.

The intended public package is `framework/validation`. APIs will be small, composable, and backed by standard Go interfaces where replacement or testing matters.

## Planned API

```go
type LoginInput struct {
    Email    string `validate:"required,email"`
    Password string `validate:"required,min:12"`
}

errors := validation.Validate(input)
if len(errors) > 0 {
    return httpx.JSON(http.StatusUnprocessableEntity, errors)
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
