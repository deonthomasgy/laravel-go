# Workflows

> **Status:** Planned for a future Laravel Go release. This page defines the intended Go API and behavior; the current `v0.1.0` release does not include this subsystem yet.

Model durable, multi-step business processes.

## Laravel behavior

Laravel Go aims to preserve the conceptual behavior of the corresponding Laravel feature while avoiding language-specific implementation details.

- **Introduction** — behavior covered by the Laravel reference design.
- **Setup** — behavior covered by the Laravel reference design.
- **Defining workflows** — behavior covered by the Laravel reference design.
- **Starting runs** — behavior covered by the Laravel reference design.
- **Steps** — behavior covered by the Laravel reference design.
- **Rules for `handle`** — behavior covered by the Laravel reference design.
- **Sleeping** — behavior covered by the Laravel reference design.
- **Waiting and resuming** — behavior covered by the Laravel reference design.
- **Inspecting and cancelling runs** — behavior covered by the Laravel reference design.
- **Events** — behavior covered by the Laravel reference design.

## Laravel Go design

Workflows will persist step state so work can resume after failure. Steps will be idempotent where possible and record attempts for observability.

The intended public package is `framework/workflow`. APIs will be small, composable, and backed by standard Go interfaces where replacement or testing matters.

## Planned API

```go
workflow := workflows.New("invoice", workflow.Options{Store: store})
workflow.Step("charge", chargeCustomer)
workflow.Step("send-receipt", sendReceipt)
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
