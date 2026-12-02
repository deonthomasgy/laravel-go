# File Storage

> **Status:** Planned for a future Laravel Go release. This page defines the intended Go API and behavior; the current `v0.1.0` release does not include this subsystem yet.

Store files locally or in S3-compatible object storage.

## Laravel behavior

Laravel Go aims to preserve the conceptual behavior of the corresponding Laravel feature while avoiding language-specific implementation details.

- **Introduction** — behavior covered by the Laravel reference design.
- **Configuration** — behavior covered by the Laravel reference design.
- **Obtaining disk instances** — behavior covered by the Laravel reference design.
- **Retrieving files** — behavior covered by the Laravel reference design.
- **Storing files** — behavior covered by the Laravel reference design.
- **Deleting files** — behavior covered by the Laravel reference design.
- **Directories** — behavior covered by the Laravel reference design.
- **Testing** — behavior covered by the Laravel reference design.

## Laravel Go design

Filesystem operations will be defined by a narrow interface for disks. Local and S3 adapters will share path normalization and error semantics.

The intended public package is `framework/filesystem`. APIs will be small, composable, and backed by standard Go interfaces where replacement or testing matters.

## Planned API

```go
contents, err := disk.Read("avatars/42.png")
if err != nil { return err }
return disk.Write("avatars/42.png", contents)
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
