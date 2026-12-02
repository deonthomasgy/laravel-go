# Testing

Laravel Go applications are tested with Go's standard `testing` package. The `framework/testing` package provides helpers for in-memory HTTP requests.

## HTTP feature tests

```go
package application_test

import (
    "net/http"
    "testing"

    "github.com/deonthomasgy/laravel-go/framework/foundation"
    "github.com/deonthomasgy/laravel-go/framework/routing"
    testhelper "github.com/deonthomasgy/laravel-go/framework/testing"
)

func TestHealthEndpoint(t *testing.T) {
    app := foundation.New(func(router *routing.Router) {})

    response := testhelper.Request(t, app, http.MethodGet, "/up")

    testhelper.AssertStatus(t, response, http.StatusOK)
    testhelper.AssertJSON(t, response, "status", "ok")
}
```

## Available helpers

- `testing.Request` performs an in-memory request against an application.
- `testing.AssertStatus` verifies the HTTP status code.
- `testing.AssertJSON` verifies a top-level JSON value.

## Running tests

Run all tests from the application directory:

```bash
go test ./...
```

Run one test by name:

```bash
go test -run TestHealthEndpoint
```

The framework itself uses the same tools:

```bash
go test ./...
go vet ./...
```
