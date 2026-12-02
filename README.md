# Laravel Go

[![Netlify](https://img.shields.io/badge/Netlify-Live-00C7B1?logo=netlify&logoColor=white)](https://laravel-go-docs.netlify.app)

Laravel Go is an independent, idiomatic Go implementation of the Laravel application experience. It began as a behavioral port of the MIT-licensed [Laravel for Rust](https://github.com/laravel/rust-framework) framework and follows Laravel's conventions for routing, configuration, application lifecycle, and developer tooling.

> **Status:** early development. The current milestone provides the application foundation, routing, middleware, configuration, testing helpers, CLI, and application skeleton. Database, validation, sessions, queues, and Inertia support are planned.

This project is not affiliated with or endorsed by Laravel Holdings Inc. See [NOTICE](NOTICE).

## Documentation

Read the documentation online at [laravel-go-docs.netlify.app](https://laravel-go-docs.netlify.app), or build it locally:

```bash
npm ci
npm run docs:dev
```

The documentation covers every topic in the Laravel reference navigation. Subsystems that are not implemented yet are clearly marked as planned. Source documentation is in [`docs`](docs/README.md).

### Go example catalog

Every documentation page is backed by the upstream Laravel Rust reference. The source examples are tracked in [`docs/examples.manifest.json`](docs/examples.manifest.json), while their Go translations are stored in [`docs/examples.go.json`](docs/examples.go.json). The catalog records the source and target language, source and target checksums, code, and translated inline expressions for every example.

Regenerate the source manifest after updating the upstream reference:

```bash
python3 scripts/build-example-manifest.py
```

Rebuild the Go catalog with the configured Pi model (this step requires the model to be available):

```bash
python3 scripts/build-go-example-catalog.py
```

Apply the catalog to every documentation page:

```bash
python3 scripts/sync-go-examples.py
```

Verify that all 67 pages match the catalog without changing files:

```bash
python3 scripts/sync-go-examples.py --check
```

The same check is available through `make docs-examples-check`. It verifies the source and target checksums, confirms that every Rust block and inline expression has a Go translation, parses every translated Go example with Go's parser, and ensures each documentation page matches the generated output.

## Requirements

- Go 1.27 or later
- Git

## Install the CLI

From a checkout:

```bash
go install github.com/deonthomasgy/laravel-go/cmd/laravel@latest
```

Ensure `$(go env GOPATH)/bin` is available on your `PATH`.

## Create an application

```bash
laravel new example-app
cd example-app
laravel dev
```

Visit <http://127.0.0.1:8000>. The generated application includes a welcome route and the standard `/up` health endpoint.

When developing the framework locally, the CLI automatically adds a local `replace` directive pointing the generated application at this checkout. Set `LARAVEL_GO_PATH` to override framework discovery.

## Application structure

```text
example-app/
├── main.go
├── go.mod
├── .env.example
└── README.md
```

A minimal application looks like this:

```go
package main

import (
    "context"
    "log"

    "github.com/deonthomasgy/laravel-go/framework/foundation"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/routing"
)

func configure(router *routing.Router) {
    router.Get("/", func(request *httpx.Request) *httpx.Response {
        return httpx.HTML("<h1>Laravel Go</h1>")
    })
}

func main() {
    app := foundation.New(configure)
    if err := app.Run(context.Background()); err != nil {
        log.Fatal(err)
    }
}
```

## CLI

```text
laravel new [name] [options]  Create a new application
laravel dev                   Start the development server
laravel serve                 Start the application server
laravel route:list            List registered routes
laravel version               Show the CLI version
```

Options for `laravel new`:

- `--name <name>` sets the application and Go module name.
- `--no-tidy` skips `go mod tidy` after generation.

## Framework packages

| Package | Purpose |
| --- | --- |
| `framework/foundation` | Application lifecycle, server, shutdown, and commands |
| `framework/routing` | HTTP routing, parameters, named routes, and middleware |
| `framework/httpx` | Framework request and response types |
| `framework/middleware` | Request ID and panic recovery middleware |
| `framework/config` | Environment and `.env` configuration |
| `framework/testing` | In-memory HTTP test helpers |

## Development

```bash
make check
```

Or run the individual commands:

```bash
gofmt -w $(find . -name '*.go')
go vet ./...
go test ./...
```

## Roadmap

1. Database connections, migrations, query builder, and models
2. Validation and typed request input
3. Session and cookie management
4. Container and application providers
5. Console commands and application commands
6. Events, listeners, cache, and queues
7. Authentication and authorization
8. Inertia and frontend integration

See the [documentation](docs/README.md) for installation and usage guides, [docs/architecture.md](docs/architecture.md) for the design direction, and [docs/roadmap.md](docs/roadmap.md) for the planned delivery sequence.

## License

MIT. See [LICENSE](LICENSE).
