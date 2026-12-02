# Architecture

## Goals

Laravel Go should preserve Laravel's developer experience while using idiomatic Go APIs. It is not a source-code transliteration of Laravel for Rust.

The implementation follows these principles:

1. **Standard library first.** The HTTP server, request lifecycle, and router build on `net/http` rather than requiring a web framework.
2. **Explicit composition.** Applications register routes, middleware, and dependencies explicitly instead of relying on reflection or procedural macros.
3. **Small subsystem interfaces.** Database, cache, queue, session, and storage implementations are selected behind narrow interfaces.
4. **Framework conventions, Go ergonomics.** Familiar Laravel names and workflows are retained where they improve productivity, but Go packages, types, errors, and concurrency remain idiomatic.
5. **Behavioral parity where it matters.** Laravel for Rust and Laravel PHP are behavioral references, especially for routing, validation, database behavior, and testing.

## Package boundaries

```text
framework/
├── foundation/   Application lifecycle and HTTP server
├── httpx/        Request and response types
├── routing/      Router, routes, parameters, and middleware
├── middleware/   Reusable middleware
├── config/       Environment configuration
└── testing/      Test helpers

cmd/laravel/      Developer CLI
internal/skeleton/
```

The initial implementation keeps the framework and CLI in one Go module. Subsystems can later move to separate modules if dependency boundaries require it.

## Request lifecycle

1. `net/http` receives the request.
2. The router finds the first matching method and path.
3. Route parameters are extracted into `httpx.Request.Params`.
4. Global middleware wraps the route handler in registration order.
5. Route middleware wraps the handler.
6. The handler returns an `httpx.Response`.
7. The framework writes status, headers, and body to the client.

## Configuration

Configuration is loaded from the process environment first, then `.env` in the application root. A `.env` value never overrides an environment variable already present in the process.

## Extension model

Rust procedural macros do not have a direct Go equivalent. Laravel Go will prefer explicit registration:

```go
router.Get("/users", listUsers).Use(authentication)
```

Code generation may later support repetitive declarations such as route groups and validation schemas, but it will remain optional and produce ordinary Go source.

## Database direction

The database layer will use `database/sql` with PostgreSQL, MySQL, and SQLite drivers. The public API will separate:

- connection configuration and pooling;
- query construction;
- schema migrations;
- model persistence and relationships;
- transactions and test isolation.

## Compatibility policy

The framework is pre-1.0. Minor releases may introduce breaking API changes. Behavioral compatibility notes should accompany changes that affect Laravel conventions.
