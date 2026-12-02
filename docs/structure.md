# Application Structure

A Laravel Go application is a normal Go module. The initial skeleton keeps the application entry point in `main.go`.

```text
example-app/
├── .env
├── .env.example
├── .gitignore
├── README.md
├── go.mod
└── main.go
```

## `main.go`

The `main` function creates and runs the framework application:

```go
app := foundation.New(configure)
if err := app.Run(context.Background()); err != nil {
    log.Fatal(err)
}
```

`foundation.New` loads configuration, registers the standard middleware and health endpoint, and calls the application's route configurator.

## Route configuration

Routes are registered explicitly:

```go
func configure(router *routing.Router) {
    router.Get("/", welcome)
    router.Get("/users/{user}", showUser)
}
```

This keeps application startup explicit and avoids reflection or code generation in the initial release.

## Framework packages

Applications import framework packages from the `github.com/deonthomasgy/laravel-go/framework` namespace:

- `foundation` — application lifecycle and HTTP server
- `httpx` — requests and responses
- `routing` — routes and middleware
- `middleware` — reusable middleware
- `config` — environment configuration
- `testing` — HTTP test helpers

## Planned structure

As the framework grows, generated applications will adopt a domain-oriented structure similar to Laravel:

```text
app/
├── handlers/
├── models/
├── middleware/
├── events/
├── listeners/
└── config/
```

Database migrations, configuration files, views, and frontend resources will be added alongside that structure as their respective subsystems become available.
