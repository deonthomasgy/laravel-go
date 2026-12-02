# Installation

Laravel Go is currently in beta. Releases before 1.0 may contain breaking changes to APIs and configuration.

Laravel Go provides the routing, middleware, configuration, application lifecycle, and testing helpers needed to build an HTTP application. It currently uses Go's standard `net/http` server and requires Go 1.27 or later.

## Requirements

Before creating your first Laravel Go application, install:

- [Go 1.27 or later](https://go.dev/dl/)
- Git

Verify your Go installation:

```bash
go version
```

The version should be at least `go1.27`.

## Installing the Laravel CLI

The Laravel CLI creates new applications and runs application commands.

Install it with Go:

```bash
go install github.com/deonthomasgy/laravel-go/cmd/laravel@latest
```

Make sure the Go binary directory is available on your `PATH`:

```bash
export PATH="$(go env GOPATH)/bin:$PATH"
```

On Windows, add `%USERPROFILE%\go\bin` to your `Path` environment variable.

Verify the installation:

```bash
laravel version
```

You should see:

```text
Laravel CLI 0.1.0
```

### Installing from a source checkout

To install the development version from a clone:

```bash
git clone git@github.com:deonthomasgy/laravel-go.git
cd laravel-go
go install ./cmd/laravel
```

The development CLI automatically adds a local module replacement when it creates an application from this checkout.

## Creating an application

Create an application with the `new` command:

```bash
laravel new example-app
cd example-app
```

The command:

1. Creates the application directory and Go module.
2. Writes the standard application skeleton.
3. Creates a local `.env` file from `.env.example`.
4. Runs `go mod tidy` to resolve the framework dependency.
5. Prints the next commands to run.

Start the application:

```bash
laravel dev
```

The development server listens at <http://127.0.0.1:8000>. Visit that address to see the generated welcome page.

The standard health endpoint is available at <http://127.0.0.1:8000/up>:

```json
{"status":"ok"}
```

## Application structure

A newly generated application contains:

```text
example-app/
├── .env
├── .env.example
├── .gitignore
├── README.md
├── go.mod
└── main.go
```

The generated `main.go` configures the application router:

```go
package main

import (
    "context"
    "log"

    "github.com/deonthomasgy/laravel-go/framework/foundation"
    "github.com/laravel-go/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/routing"
)

func configure(router *routing.Router) {
    router.Get("/", func(request *httpx.Request) *httpx.Response {
        return httpx.HTML("<h1>Laravel Go</h1><p>Your application is running.</p>")
    })
}

func main() {
    app := foundation.New(configure)
    if err := app.Run(context.Background()); err != nil {
        log.Fatal(err)
    }
}
```

## Configuration

The generated `.env` file contains the core application configuration:

```ini
APP_NAME="Laravel Go"
APP_ENV=local
APP_DEBUG=true
APP_ADDR=127.0.0.1:8000
```

Process environment variables take precedence over values in `.env`. Keep `.env` out of source control, and commit `.env.example` instead.

See [configuration](configuration.md) for details.

## Listing routes

The `route:list` command displays the methods, paths, and names of registered routes:

```bash
laravel route:list
```

Example output:

```text
GET     /                              -
GET     /up                            -
```

## Running in production

Build the application and run it with Go directly:

```bash
go build -o bin/example-app .
./bin/example-app
```

Before deploying, set:

```ini
APP_ENV=production
APP_DEBUG=false
```

The application shuts down gracefully when it receives `SIGINT` or `SIGTERM`.

## Current limitations

The current release does not yet include database connections, migrations, models, validation, sessions, queues, authentication, or Inertia. These features are listed in the [roadmap](roadmap.md).

## Next steps

After creating your first application, learn how to:

- [Configure the application](configuration.md)
- [Register routes and middleware](routing.md)
- [Understand the application structure](structure.md)
- [Write HTTP tests](testing.md)
