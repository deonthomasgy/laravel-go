# Middleware

Middleware wraps request handlers to perform work before and after the handler runs. Laravel Go middleware follows the standard Go function-wrapping model.

## Registering global middleware

Global middleware runs for every request:

```go
router.Use(middleware.RequestID())
router.Use(middleware.Recover(logger))
```

Middleware is entered in registration order. The response then unwinds through the same middleware in reverse order.

## Route middleware

Attach middleware to an individual route:

```go
router.Get("/account", account).Use(authentication)
```

Route middleware runs after global middleware and before the route handler.

## Writing middleware

A middleware function receives the next handler and returns a new handler:

```go
func RequireAPIKey(next routing.Handler) routing.Handler {
    return func(request *httpx.Request) *httpx.Response {
        if request.Header("X-API-Key") == "" {
            return httpx.JSONError(http.StatusUnauthorized, "API key required")
        }

        return next(request)
    }
}
```

Register it globally or on a route:

```go
router.Use(RequireAPIKey)
router.Get("/private", privateHandler).Use(RequireAPIKey)
```

## Middleware order

For the following registration:

```go
router.Use(first)
router.Use(second)
router.Get("/", handler)
```

A request is processed in this order:

1. `first` before the next handler
2. `second` before the next handler
3. The route handler
4. `second` after the route handler
5. `first` after the route handler

This makes it possible to enrich requests on the way in and inspect or modify responses on the way out.

## Short-circuiting

A middleware may return a response without calling the next handler:

```go
func RequireMaintenance(request *httpx.Request) *httpx.Response {
    return httpx.Text("Service unavailable")
}
```

To use a short-circuiting middleware, adapt it to the middleware shape:

```go
func RequireMaintenance(next routing.Handler) routing.Handler {
    return func(request *httpx.Request) *httpx.Response {
        return httpx.Text("Service unavailable")
    }
}
```

## Recovering from panics

The framework installs panic recovery by default:

```go
router.Use(middleware.Recover(logger))
```

The recovery middleware converts a panic into a `500 Internal Server Error` response and logs the panic with request context. Production responses do not expose the panic value.

## Request IDs

The `RequestID` middleware adds an `X-Request-ID` response header:

```go
router.Use(middleware.RequestID())
```

If the incoming request already contains `X-Request-ID`, that value is preserved. This makes it possible to correlate requests across service boundaries.

## Testing middleware

Test middleware with `httptest` and a small terminal handler:

```go
func TestAuthentication(t *testing.T) {
    router := routing.New()
    router.Get("/private", privateHandler).Use(RequireAPIKey)

    request := httptest.NewRequest(http.MethodGet, "/private", nil)
    response := httptest.NewRecorder()
    router.ServeHTTP(response, request)

    if response.Code != http.StatusUnauthorized {
        t.Fatalf("expected 401, got %d", response.Code)
    }
}
```

## Planned extensions

Future middleware packages will provide session loading, CSRF validation, authentication, authorization, rate limiting, request tracing, and request context propagation. Each integration will remain optional so applications only pay for the features they enable.

## Current status

The current `v0.1.0` release includes:

- Global middleware
- Route middleware
- Request ID middleware
- Panic recovery middleware
- Middleware chaining and short-circuiting
