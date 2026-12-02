> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Package Development

- [Introduction](#introduction)
- [Creating a package](#creating-a-package)
- [Service providers](#service-providers)
    - [What a provider can add](#what-a-provider-can-add)
- [Installing a package](#installing-a-package)
    - [Adding the package](#adding-the-package)
    - [Enabling package features](#enabling-package-features)
    - [Registering the provider](#registering-the-provider)
- [Configuration](#configuration)
- [Services](#services)
- [Routes](#routes)
- [Middleware](#middleware)
- [Views](#views)
- [Assets](#assets)
    - [Building assets with Vite](#building-assets-with-vite)
- [Migrations](#migrations)
- [Commands and scheduled tasks](#commands)
- [Errors](#errors)
- [Logging](#logging)
- [Checks at boot](#checks-at-boot)
- [Testing packages](#testing-packages)

<a name="introduction"></a>
## Introduction

Packages are the primary way to extend Laravel with reusable functionality, from a payment provider client to a full admin panel with its own routes, views, and database tables.

General-purpose Go packages such as `net/http` and `chrono` work in any application by adding them to `go.mod`. Laravel packages go further: they are standard Go library packages that depend on `laravel-go` and integrate with an application through a [service provider](#service-providers), adding configuration, services, routes, views, assets, and migrations.

To illustrate each piece, we'll build `example-package`, a package that serves inspiring quotes with its own configuration, service, routes, middleware, views, and stylesheet.

<a name="creating-a-package"></a>
## Creating a package

Create a library package with `go new --lib`, then add `laravel-go` with default features disabled:

```shell
go get github.com/deonthomasgy/laravel-go/framework
```

Because Go unifies enabled features across the dependency graph, keeping default features enabled in a package would force Inertia and Go template engine onto every application that installs it. Enable `inertia` only if your package uses `github.com/deonthomasgy/laravel-go/framework/inertia`, `minijinja` only if it calls the Go template engine engine directly, and `database` if it ships [migrations](#migrations):

```toml
// go.mod
require github.com/deonthomasgy/laravel-go/framework v0.1.0
// + database subsystem
```

<a name="service-providers"></a>
## Service providers

A service provider is a struct implementing `ServiceProvider` that serves as the entry point for everything your package registers:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/config"
    "github.com/deonthomasgy/laravel-go/framework/foundation"
)

type InspireServiceProvider struct{}

func (p *InspireServiceProvider) Config(c *config.Config) {
    // Register your package's default configuration...
}

func (p *InspireServiceProvider) Register(app *foundation.Application) {
    // Register services, routes, views, commands, and more...
}

func (p *InspireServiceProvider) Boot(app *foundation.Application) error {
    // Validate configuration or run startup checks...
    return nil
}
```

All three methods are optional. Laravel invokes them in order:

1. **`config`** runs on every provider to register default [configuration](#configuration). Application configuration runs afterward so application settings override package defaults.
2. **`register`** runs on every provider to bind services, routes, views, commands, and other hooks. Configuration is final at this stage, so you can inspect `app.config()` to decide what to register.
3. **`boot`** runs once during application startup, before serving requests or running commands. Use it to resolve services and perform [startup checks](#checks-at-boot).

`register` cannot resolve services directly because services are constructed lazily on first use. When one service depends on another, resolve the dependency inside the service's factory.

<a name="what-a-provider-can-add"></a>
### What a provider can add

Inside `register`, `Registrar` exposes builders corresponding to the callbacks in an application's `main.go`:

| Builder | Registers | Counterpart in `main.go` |
| --- | --- | --- |
| `routing()` | [Routes](#routes) and embedded [assets](#assets) | `WithRouting` |
| `middleware()` | Global, `web`, and `api` [middleware](#middleware) | `WithMiddleware` |
| `views()` | [View](#views) namespaces, engines, and shared data | `WithViews` |
| `events()` | [Event listeners](events.md) | `WithEvents` |
| `commands()` | [Console commands](#commands) | `WithCommands` |
| `schedule()` | [Scheduled tasks](#commands) | `WithSchedule` |
| `ticks()` | [Ticks](tasks.md#ticks) that repeat in the server and queue workers | `WithTicks` |
| `errors()` | Custom [error](#errors) statuses and renderers | `WithErrors` |
| `logging()` | Custom [`tracing` layers](#logging) | `WithLogging` |
| `head()` | Default [`<head>` tags](head.md) | `WithHead` |
| `migrations()` | Package [migrations](#migrations) | `WithMigrations` |
| `sessions()`, `cache()`, `mail()`, `queue()`, `features()` | Custom drivers such as a [session store](session.md#session-stores-of-your-own) or [cache store](cache.md#custom-drivers) | `WithServices` |

Packages cannot register [authentication guards](authentication.md#registering-a-guard); only the application registers guards via `WithAuth`.

<a name="installing-a-package"></a>
## Installing a package

Installing a Laravel package into an application takes two explicit steps: adding the package to your `go.mod` and registering its service provider in `main.go`. Registering providers explicitly keeps your application's startup sequence transparent and lets you see every package your application loads in one place.

<a name="adding-the-package"></a>
### Adding the package

From your application's root directory, add the package using `go add`:

```shell
go get github.com/user/example-package
```

Go resolves the latest compatible version and adds the package under `[dependencies]` in your `go.mod`:

```toml
// go.mod
require github.com/user/example-package v0.1.0
```

When developing a package locally alongside an application, you can point Go directly at your local checkout instead using `go add --path ../example-package`.

<a name="enabling-package-features"></a>
### Enabling package features

To keep compile times fast and binaries small, packages often place optional capabilities (such as a `pdf` feature for exporting quotes as PDFs) behind Go features so applications only compile what they actually use. You can enable optional features when adding the package:

```shell
go get github.com/user/example-package/pdf
```

Or enable them directly in `go.mod`:

```toml
// go.mod
require github.com/user/example-package/pdf v0.1.0
```

You do not need to manually enable any `laravel-go` features that a package depends on; Go merges the package's required features with your application's automatically during compilation.

<a name="registering-the-provider"></a>
### Registering the provider

Adding a package to `go.mod` makes its types available to import, but it does not wire anything into your application yet. To activate the package's configuration defaults, services, routes, views, middleware, and migrations, register its service provider in `main.go` using `WithProviders`:

```go
import "github.com/deonthomasgy/laravel-go/framework/foundation"

foundation.New(func(app *foundation.Application) {
    app.Register(&example_package.InspireServiceProvider{})
})
```

Providers execute in the order they are added, so if two providers bind the same service or setting, the later provider overrides the earlier one. Regardless of where `WithProviders` appears in your `foundation.New()` chain, your application's own callbacks (`WithConfig`, `WithServices`, `WithRouting`, `WithMiddleware`, and so on) always run after all providers, ensuring your application can always customize or replace any package default.

<a name="configuration"></a>
## Configuration

Most packages need to expose configurable settings such as API keys, feature toggles, or default behaviors. Inside your package, define a public [configuration section](configuration.md#your-own-config-sections) struct by implementing `Section`, and annotate its fields with ``env:"value"`` attributes so applications can configure them through environment variables:

```go
type InspireConfig struct {
    Header bool     `env:"INSPIRE_HEADER" default:"true"`
    Quotes []string `env:"INSPIRE_QUOTES" separator:"|"`
}
```

While Laravel discovers `Config struct` structs in an application's own `app` package automatically, packages opt in from their service provider's `config` method. Calling `config.Discover("package_name")` inside your package's `ServiceProvider.Config` method loads every implemented section in your package package from the environment:

```go
func (p *InspireServiceProvider) Config(c *config.Config) {
    c.Discover("example_package")
}
```

If you need to construct a configuration section in Go rather than implementing `Section`, you may register it directly with `config.set(..)` inside your package provider's `config` method instead.

Because every package provider's `config` method runs before the application's own `WithConfig` callback, an application that installs your package can override individual fields in `main.go` while keeping the rest of your package's defaults intact. Derive `Clone` on your section struct so consuming applications can mutate it with `Set`:

```go
// main.go (in the consuming application)
foundation.New(func(app *foundation.Application) {
    app.Config().Get("inspire").Set("header", false)
})
```

<a name="services"></a>
## Services

Register your package's [services](container.md) inside `register`. For example, this registers a `Quotes` singleton initialized from `InspireConfig`:

```go
type Quotes struct {
    quotes []string
}

func NewQuotes(quotes []string) *Quotes {
    return &Quotes{quotes: quotes}
}

func (q *Quotes) All() []string {
    return q.quotes
}

func (p *InspireServiceProvider) Register(app *foundation.Application) {
    app.Singleton(func(app *foundation.Application) *Quotes {
        var conf InspireConfig
        app.Config().Unmarshal("inspire", &conf)

        return NewQuotes(conf.Quotes)
    })
}
```

Because singleton factories run lazily on first resolution, they always see the application's final configuration.

You may also define services using [`Singleton` or `Bind`](container.md#service-functions) and call `app.discover` to register all registration-based services, command functions, listeners, and scheduled tasks in your package at once:

```go
func NewQuotes(conf *InspireConfig) (*Quotes, error) {
    return &Quotes{quotes: conf.Quotes}, nil
}

func (p *InspireServiceProvider) Register(app *foundation.Application) {
    app.Discover("example_package")
}
```

Applications can inject your service with `Inject<Quotes>` or replace it in `WithServices`.

<a name="routes"></a>
## Routes

Register routes in the `web` or `api` group through `app.routing()`:

```go
func (p *InspireServiceProvider) Register(app *foundation.Application) {
    app.Routing().Web(func(route routing.Router) {
        route.Get("/inspire", Inspire)
    })
}

// GET /inspire: every quote, one per line.
func Inspire(r *httpx.Request) *httpx.Response {
    quotes := foundation.Resolve[*Quotes](r.Context())
    return httpx.Text(strings.Join(quotes.All(), "\n"))
}
```

Make your route handlers `exported`. Because [routes are identified by their handlers](routing.md#routes-are-identified-by-their-handlers), applications link to package routes via the handler path, such as `router.Get("/inspire", handler)`.

<a name="middleware"></a>
## Middleware

Your package can add global, `web`, or `api` [middleware](middleware.md) through `app.middleware()` inside its service provider's `register` method. Because every provider's `config` method and the application's `WithConfig` callback have already run by the time `register` executes, you can inspect the final `InspireConfig` and attach `AddInspiration` only when `header` is enabled:

```go
func (p *InspireServiceProvider) Register(app *foundation.Application) {
    var conf InspireConfig
    app.Config().Unmarshal("inspire", &conf)

    if conf.Header {
        app.Middleware().Web(func(web middleware.Stack) {
            web.Append(AddInspiration)
        })
    }
}
```

Consuming applications run their own `WithMiddleware` callback after all providers, so an application can also remove a package's middleware in `main.go` using `web.Remove(AddInspiration)`.

<a name="views"></a>
## Views

Because a deployed Laravel application is a single binary without your package's source tree, embed package templates using `embed.FS` (resolved relative to your package's `go.mod`) and register them under a namespace:

```go
//go:embed resources/views/*
var viewsFS embed.FS

func (p *InspireServiceProvider) Register(app *foundation.Application) {
    app.Views().Namespace("inspire", viewsFS)
}
```

Render namespaced views with `view.Render("inspire/quote", map[string]any{"quote": quote})`. Applications can override any package view by placing a file at `resources/views/vendor/inspire/quote.html`.

Your package does not need to enable the `minijinja` feature for `.html` views in production, since the application provides the engine. Enable it in dev-dependencies for your package's own tests:

```shell
go get github.com/deonthomasgy/laravel-go/framework/minijinja
```

In debug builds, Laravel reads embedded files directly from your package directory so template edits appear without recompiling (adding a new file still requires a rebuild).

<a name="assets"></a>
## Assets

Embed stylesheets, scripts, and images with `embed.FS` and register them via `app.routing().assets(..)`. Laravel serves them under `/vendor/<namespace>/<path>`:

```go
//go:embed public/*
var assetsFS embed.FS

func (p *InspireServiceProvider) Register(app *foundation.Application) {
    app.Routing().Assets("inspire", assetsFS)
}
```

Reference package assets using [`VendorAsset`](urls.md#package-assets) in Go or templates:

```html
<link rel="stylesheet" href="{{ vendor_asset("inspire", "inspire.css") }}">
```

Laravel appends a content hash query string (`/vendor/inspire/inspire.css?id=34b6aba9…`) for cache busting. Applications can override any asset by placing a replacement file in `public/vendor/inspire/`.

<a name="building-assets-with-vite"></a>
### Building assets with Vite

If your package compiles JavaScript or CSS with Vite, build the assets before publishing, include the built directory in your published package, and embed it with `embed.FS` so consuming applications do not need Node or Vite.

For a single entry point, this Vite 8 configuration outputs deterministic filenames (`dist/app.js` and `dist/style.css`):

```js
import { defineConfig } from 'vite';

export default defineConfig({
    base: '/vendor/dashboard/',
    publicDir: false,
    build: {
        outDir: 'dist',
        cssCodeSplit: false,
        rolldownOptions: {
            input: 'resources/js/app.js',
            output: {
                entryFileNames: 'app.js',
                assetFileNames: '[name][extname]',
                codeSplitting: false,
            },
        },
    },
});
```

Import your CSS from the JavaScript entry point (`import '../css/app.css'`) and set `base` to `/vendor/<namespace>/` so relative font and image URLs resolve properly. Register the build directory and link the assets from your views:

```go
//go:embed dist/*
var distFS embed.FS

func (p *InspireServiceProvider) Register(app *foundation.Application) {
    app.Routing().Assets("dashboard", distFS)
}
```

```html
<link rel="stylesheet" href="{{ vendor_asset("dashboard", "style.css") }}">
<script type="module" src="{{ vendor_asset("dashboard", "app.js") }}"></script>
```

<a name="including-the-build-in-the-published-package"></a>
#### Including the build in the published package

Because `embed!` reads built files when an application compiles your package, explicitly include `dist/**` in `go.mod` even if `.gitignore` ignores it:

```toml
// Go packages include .go files automatically.
// Keep views and built assets alongside the package as release artifacts.
```

Before running `go publish`, build your frontend bundle with `npx vite build` and run `go package --list` to print every file Go will include in the published `.package` archive. Confirm that `dist/app.js`, `dist/style.css`, and your views appear in the output (and that `node_modules/` does not):

```shell
npx vite build
go list ./...
```

<a name="migrations"></a>
## Migrations

Packages that store database tables can ship [migrations](migrations.md) and register them via `app.migrations()`. Running `migrate` in an application executes package and application migrations together in filename order:

```go
//go:embed database/migrations/*.sql
var migrationsFS embed.FS

func (p *InspireServiceProvider) Register(app *foundation.Application) {
    app.Migrations().Add(migrationsFS)
}
```

Because `app.Migrations().Add()` scans your `database/migrations` directory at compile time, Go will not automatically detect newly added migration files unless you instruct it to watch the directory. Add a `generate` file at the root of your package package so Go recompiles whenever a migration file is added, edited, or renamed:

```go
// No separate build script is needed in Go; the //go:embed directive handles file tracking.
```

<a name="commands"></a>
## Commands and scheduled tasks

Packages can register their own [console commands](console.md#writing-commands) so applications gain new CLI commands as soon as the package's service provider is installed. Define a command function in your package with `Command`, injecting any services it needs with `Inject<T>`:

```go
// List every inspiring quote.
func ListQuotes(c *console.Console) {
    quotes := foundation.Resolve[*Quotes](c.Context())
    for _, quote := range quotes.All() {
        c.Line(quote)
    }
}
// Registered via: app.Commands().Add("inspire:list", ListQuotes)
```

To register your package's `Command` functions, call `app.Discover("package_name")` inside your service provider's `register` method (or register [command structs](console.md#command-structs) explicitly with `app.Commands().Add()`). If a consuming application defines a command with the same name, the application's command overrides the package's.

If your package needs to run recurring background work, you can also register [scheduled tasks](scheduling.md) inside your service provider's `register` method via `app.schedule()`:

```go
func (p *BillingServiceProvider) Register(app *foundation.Application) {
    app.Schedule().
        Command("billing:sync-invoices").
        DailyAt("08:00")
}
```

Scheduled package tasks run automatically whenever the consuming application runs its scheduler.

<a name="errors"></a>
## Errors

Attach HTTP status codes to your package's domain errors using [`Error Status`](errors.md#errors-with-their-own-status) so consuming applications do not have to map each error manually:

```go
// Use framework/errors for status codes
type CardDeclined struct{}

func (e CardDeclined) Error() string { return "The card was declined." }
func (e CardDeclined) Status() int   { return 402 }
```

For additional error handling, use `app.errors()` inside your service provider's `register` method (which exposes the same `Errors` builder as an application's `WithErrors`). For example, a billing package might suppress logging for expected declines, keep sensitive payment fields out of flashed old input, and render a structured JSON response for API requests:

```go
func (p *BillingServiceProvider) Register(app *foundation.Application) {
    errs := app.Errors()

    errs.DontReport(&CardDeclined{})
    errs.DontFlash("card.number", "card.cvc")

    errs.Render(func(err *CardDeclined, req *httpx.Request) *httpx.Response {
        if !req.WantsJSON() {
            return nil
        }

        return httpx.JSON(402, map[string]string{
            "error":   "card_declined",
            "message": err.Error(),
        })
    })
}
```

Consuming applications run their own `WithErrors` callback after all providers, so application status mappings and renderers always take precedence over a package's defaults for the same error type.

<a name="logging"></a>
## Logging

Packages can attach custom `tracing` layers (such as an error tracker or telemetry exporter) through `app.logging()`:

```go
func (p *InspireServiceProvider) Register(app *foundation.Application) {
    var conf TelemetryConfig
    app.Config().Unmarshal("telemetry", &conf)

    if conf.Enabled {
        app.Logging().AddLayer(telemetryLayer())
    }
}
```

To learn how to build and filter custom `tracing` layers, check out [sending logs elsewhere](logging.md#sending-logs-elsewhere) in the logging guide.

<a name="checks-at-boot"></a>
## Checks at boot

Returning an error from `boot` prevents the application from starting, catching misconfigurations at deploy time rather than on the first request:

```go
func (p *InspireServiceProvider) Boot(app *foundation.Application) error {
    var conf InspireConfig
    app.Config().Unmarshal("inspire", &conf)

    if !conf.Header {
        return nil
    }

    quotes := foundation.Resolve[*Quotes](app.Context())

    for _, quote := range quotes.All() {
        if !httpx.IsValidHeaderValue(quote) {
            return foundation.Abort(500, fmt.Sprintf("The quote `%s` can't be sent in a header.", quote))
        }
    }

    return nil
}
```

The startup error names your provider so developers can immediately identify the failing package. Reserve `boot` for startup checks like this; keep registrations in `register` and service initialization in service factories.

<a name="testing-packages"></a>
## Testing packages

Place your package's integration tests in the `tests/` directory at the root of your package package (for example, `tests/package_test.go`). Because Go compiles files in `tests/` as separate packages, your tests exercise your package through its public API as a consuming application will.

If your tests need a Laravel feature your package does not enable in `[dependencies]` (such as `minijinja` for rendering `.html` views), add it under `[dev-dependencies]` in `go.mod` so it is never pulled into applications that install your package:

```toml
// go.mod
// Use 'go test' for development-only dependencies
```

Unlike an application, a package does not have a `main.go` or `testing.go`. Instead, define `configure` and `create` helpers in `tests/package_test.go` that build a minimal test application with `ForTesting()` and register your service provider, then pass `create` to `func TestXxx(t *testing.T)`:

```go
// tests/package_test.go
func configure() *foundation.ApplicationBuilder {
    return foundation.Configure().
        ForTesting().
        WithProviders(&example_package.InspireServiceProvider{})
}

func create() *foundation.Application {
    return configure().Create()
}

func TestPackageRouteAndAssets(t *testing.T) {
    app := create()
    response := testing.Get(app, "/inspire")

    testing.AssertStatus(t, response, 200)
    testing.AssertHasHeader(t, response, "x-inspiration")

    assetResp := testing.Get(app, "/vendor/inspire/inspire.css")
    testing.AssertStatus(t, assetResp, 200)
    testing.AssertHeader(t, assetResp, "Content-Type", "text/css")
}
```

`func TestXxx(t *testing.T)` calls `create()` for every test so each test boots an isolated application in the `testing` environment with a fresh encryption key and in-memory fallbacks for unset settings. Extract the helper rather than sharing a single booted `Application` across tests: giving each test its own application keeps sessions, caches, clocks, fakes, and configuration overrides isolated so tests run safely in parallel.

Returning an `ApplicationBuilder` from `configure()` gives you one place to set shared test defaults, such as `.WithEnv(map[string]string{"KEY": "value"})` for test environment variables, `.RefreshDatabase()` for packages that ship [migrations](#migrations), or host application routes via `.WithRouting(router)` to verify package middleware and injected services:

```go
func configure() *foundation.ApplicationBuilder {
    return foundation.Configure().
        ForTesting().
        WithProviders(&InspireServiceProvider{}).
        WithRouting(func(router routing.Router) {
            router.Web(func(route routing.Router) {
                route.Get("/host", func(r *httpx.Request) *httpx.Response {
                    quotes := foundation.Resolve[*Quotes](r.Context())
                    return httpx.Text(strings.Join(quotes.All(), "\n"))
                })
            })
        })
}
```

When your test suite grows across multiple files under `tests/`, Go compiles each file as its own package. Move `configure()` and `create()` into `tests/common_test.go` as `exported` functions, declare `mod common;` in each test file, and pass `common.Create` to `func TestFeature(t *testing.T)`:

```go
// tests/middleware_test.go
func TestWebResponsesIncludeInspiration(t *testing.T) {
    app := common.Create()
    response := testing.Get(app, "/host")

    testing.AssertStatus(t, response, 200)
    testing.AssertHasHeader(t, response, "x-inspiration")
}
```

When a single test needs custom environment variables or configuration overrides, omit the `Application` argument on `func TestFeature(t *testing.T)` and build the customized application from `configure()` inside the test:

```go
func TestDisablingHeaderSkipsMiddleware(t *testing.T) {
    app := configure().
        WithEnv("INSPIRE_HEADER", "false").
        Create()

    response := testing.Get(app, "/inspire")
    testing.AssertStatus(t, response, 200)
    testing.AssertHeaderMissing(t, response, "x-inspiration")
}
```

Similarly, to test a [boot check](#checks-at-boot) that should reject invalid configuration, call `.Create().Boot()` directly and assert that booting fails:

```go
func TestInvalidQuotesStopBoot(t *testing.T) {
    builder := configure().
        WithConfig("inspire", InspireConfig{
            Header: true,
            Quotes: []string{"Line one\nLine two"},
        })

    err := builder.Create().Boot()
    if err == nil || !strings.Contains(err.Error(), "can't be sent in a header") {
        t.Fatalf("booting should fail with header error, got %v", err)
    }
}
```

Run your package's test suite with `go test ./...`. To explore additional HTTP assertions, authentication helpers, and subsystem fakes, check out the [testing guide](testing.md).
