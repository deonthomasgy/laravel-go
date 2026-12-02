# Routing

Laravel Go routes are registered on a `routing.Router`. The router is passed to the application's route configurator.

## Basic routes

```go
func configure(router *routing.Router) {
    router.Get("/", welcome)
    router.Post("/users", storeUser)
    router.Put("/users/{user}", updateUser)
    router.Patch("/users/{user}", patchUser)
    router.Delete("/users/{user}", deleteUser)
}
```

The handler signature is:

```go
func(*httpx.Request) *httpx.Response
```

## Route parameters

Parameters are enclosed in braces and are available through `Request.Param`:

```go
router.Get("/users/{user}/posts/{post}", func(request *httpx.Request) *httpx.Response {
    return httpx.JSON(http.StatusOK, map[string]string{
        "user": request.Param("user"),
        "post": request.Param("post"),
    })
})
```

Static routes take precedence over parameterized routes regardless of registration order.

## Responses

The `httpx` package provides common response helpers:

```go
httpx.Text("Hello")
httpx.HTML("<h1>Hello</h1>")
httpx.JSON(http.StatusCreated, payload)
httpx.JSONError(http.StatusBadRequest, "Invalid request")
httpx.Redirect("/login")
```

## Middleware

Global middleware runs for every route:

```go
router.Use(middleware.RequestID())
```

Route middleware is attached to an individual route:

```go
router.Get("/private", privateHandler).Use(authentication)
```

Middleware has the following shape:

```go
func Example(next routing.Handler) routing.Handler {
    return func(request *httpx.Request) *httpx.Response {
        return next(request)
    }
}
```

Global middleware is entered in registration order. Route middleware runs after global middleware.

## Named routes

Assign a name for diagnostics and future URL generation support:

```go
router.Get("/users/{user}", showUser).SetName("users.show")
```

## Listing routes

Run:

```bash
laravel route:list
```

The output includes the HTTP method, route path, and route name.
