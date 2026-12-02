# Task Scheduling

> **Status:** Planned for a future Laravel Go release. This page defines the intended Go API and behavior; the current `v0.1.0` release does not include this subsystem yet.

Schedule recurring application work.

## Laravel behavior

Laravel Go aims to preserve the conceptual behavior of the corresponding Laravel feature while avoiding language-specific implementation details.

- **Introduction** — behavior covered by the Laravel reference design.
- **Defining schedules** — behavior covered by the Laravel reference design.
- **Running the scheduler** — behavior covered by the Laravel reference design.
- **Frequencies and constraints** — behavior covered by the Laravel reference design.
- **Preventing overlap** — behavior covered by the Laravel reference design.
- **Running on one runner** — behavior covered by the Laravel reference design.
- **Running tasks in order** — behavior covered by the Laravel reference design.
- **Sub-minute tasks** — behavior covered by the Laravel reference design.
- **Task output** — behavior covered by the Laravel reference design.
- **Task hooks** — behavior covered by the Laravel reference design.

## Laravel Go design

The scheduler will use Go timers or a worker loop, cron expressions, overlap protection, and explicit timezone handling.

The intended public package is `framework/schedule`. APIs will be small, composable, and backed by standard Go interfaces where replacement or testing matters.

## Planned API

```go
schedule.Every("5m").Do(refreshSearchIndex)
schedule.Command("reports:generate").DailyAt("02:00")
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
