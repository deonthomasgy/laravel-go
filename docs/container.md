> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Service Container

- [Introduction](#introduction)
- [Registering services](#registering-services)
    - [Registering services in `app.go`](#registering-services-in-app)
    - [Building a fresh service each time](#building-a-fresh-service-each-time)
    - [Depending on other services](#depending-on-other-services)
    - [Trait contracts](#trait-contracts)
    - [Replacing a service](#replacing-a-service)
    - [Registering services with attributes](#service-functions)
- [Using services](#using-services)
    - [In handlers](#in-handlers)
    - [Anywhere else](#anywhere-else)
    - [When the application boots](#when-the-application-boots)
- [Singletons and shared state](#services-are-shared)

<a name="introduction"></a>
## Introduction

Most applications have values they build once and use everywhere: a client for your payment provider, a calculator that knows your tax rates, or a cache of settings loaded from the database. Building one in every handler is wasteful, and passing it through every function is tedious. The service container holds values like these. You register a service once, Laravel builds it the first time something needs it, and every handler that asks for it by type gets the same instance.

Many Go frameworks keep shared values in a single application state struct, such as Go's standard net/http package's `State`, which every handler receives whole. Laravel registers each service on its own instead. A handler asks for just the services it uses, such as `Inject<Stripe>`, and a service that nothing asks for is never built.

A handler that takes `Inject<Stripe>` doesn't need to know where the API key comes from or how the client is built. And in tests, you may [swap the service](testing.md#swapping-services) for a fake without changing the handler.

Laravel registers its own services, such as the database, the cache, and the mailer, and you reach them through helpers such as `mail.To(user)`. You'll use the container for the services your application adds.

Reserve the container for types that hold configuration, external clients, shared state, or a [interface contract](#trait-contracts) you want to swap in tests. Stateless domain logic, such as placing an order or building an export, doesn't need an empty struct registered as a singleton. Write plain `func` functions in a module such as `orders.go` instead, and call your models, helpers such as `mail.To(user)`, or [`container.Resolve`](#anywhere-else) directly from them.

<a name="registering-services"></a>
## Registering services

Say your application charges cards through Stripe. The client needs your Stripe key, which a [configuration section](configuration.md#your-own-config-sections) reads from the environment. This file defines the client and its configuration section:

```go
// services/stripe.go
package services

import (
	"context"
	"strconv"
	"github.com/deonthomasgy/laravel-go/framework/http/client"
)

type StripeConfig struct {
	Key string `env:"STRIPE_KEY,required"`
}

type Stripe struct {
	key string
}

func NewStripe(key string) *Stripe {
	return &Stripe{key: key}
}

func (s *Stripe) Charge(ctx context.Context, cents uint64) error {
	_, err := client.Post(ctx, "https://api.stripe.com/v1/payment_intents").
		Token(s.key).
		Form(map[string]string{
			"amount":   strconv.FormatUint(cents, 10),
			"currency": "usd",
		}).
		Send()

	return err
}
```

<a name="registering-services-in-app"></a>
### Registering services in `app.go`

Register the service in `app.go` with `WithServices`. `singleton` registers an asynchronous factory that runs the first time something asks for the service:

```go
// app.go
package app

import (
	"github.com/deonthomasgy/laravel-go/framework/foundation"
	"github.com/deonthomasgy/laravel-go/framework/config"
	"github.com/deonthomasgy/laravel-go/app/services"
)

func Configure() *foundation.ApplicationBuilder {
	return foundation.New().WithServices(func(app *foundation.Application) {
		app.Singleton(func(app *foundation.Application) (*services.Stripe, error) {
			var cfg services.StripeConfig
			config.Section(app.Config(), &cfg)

			return services.NewStripe(cfg.Key), nil
		})
	})
}
```

Any handler can now take an `Inject<Stripe>`. The factory receives the container, so it may read your configuration with `app.config()`. It returns a `error`, so you may use `?`. If it fails, the code that asked gets the error, and the next request tries again.

When a service needs nothing from your configuration or other services, you may build it yourself and register the finished value with `instance`. This `Pricing` calculator only needs your tax rate:

```go
// app.go
import "github.com/deonthomasgy/laravel-go/app/services"

app.Instance(services.NewPricing(0.07))
```

Handlers then take `Inject<Pricing>`, the same as for a service built by a factory. To build a new service every time something asks for it, use `bind`, as [Building a fresh service each time](#building-a-fresh-service-each-time) describes.

> [!NOTE]
> Register the service itself, such as `Stripe`, rather than an `*Stripe`. The container already shares one instance, and `Inject<Stripe>` looks for it under `Stripe`. Keep `Arc<T>` for the fields of services that [depend on other services](#depending-on-other-services).

<a name="building-a-fresh-service-each-time"></a>
### Building a fresh service each time

`singleton` builds one service and shares it with every request, which suits a payment client or anything else that works the same for every request. When a service needs something from the current request, such as the tenant or the logged-in user, register it with `bind` instead. Its factory runs every time something asks for the service, inside the request that asks, so it may read that request's [context values](context.md#adding-to-the-context). This `TenantReports` service is built for the tenant the current request belongs to:

```go
// app.go
import (
	"github.com/deonthomasgy/laravel-go/framework/foundation"
	"github.com/deonthomasgy/laravel-go/framework/context"
	"github.com/deonthomasgy/laravel-go/app/services"
)

app.Bind(func(app *foundation.Application) (*services.TenantReports, error) {
	tenant := context.Get[string](app.Context(), "tenant")

	return services.NewTenantReports(tenant), nil
})
```

For a [interface contract](#trait-contracts), use `Bind`. To register a fresh-each-time service next to its code instead of in `app.go`, use the [`app.Bind` attribute](#service-functions).

<a name="depending-on-other-services"></a>
### Depending on other services

Services often need other services. A checkout, for example, needs Stripe to take payments. Keep the other service in an `Arc<T>` field:

```go
// services/checkout.go
package services

import "context"

type Checkout struct {
	stripe *Stripe
}

func NewCheckout(stripe *Stripe) *Checkout {
	return &Checkout{stripe: stripe}
}

func (c *Checkout) Pay(ctx context.Context, cents uint64) error {
	return c.stripe.Charge(ctx, cents)
}
```

In the factory, resolve the other service from the container. `resolve` returns it as an `Arc<T>`, ready to keep in a field:

```go
// app.go
app.Singleton(func(app *foundation.Application) (*services.Checkout, error) {
	stripe, err := container.Resolve[*services.Stripe](app.Context())
	if err != nil {
		return nil, err
	}

	return services.NewCheckout(stripe), nil
})
```

`Checkout` shares the same `Stripe` as every handler that takes `Inject<Stripe>`.

<a name="trait-contracts"></a>
### Trait contracts

Sometimes you'd like code to use a service without naming its implementation. Say your application looks up addresses through a geocoder. It uses Mapbox today, but you might move to Google Maps later. Register the geocoder under a interface contract, and your handlers ask for `Inject<dyn Geocoder>`. Switching to Google Maps then changes one registration and no handlers.

Go can't call `func` trait methods through `dyn Trait`, so add the `asynchronous-trait` package to your `go.mod` and put `interface` on the trait and on each implementation:

```toml
require github.com/deonthomasgy/laravel-go v0.1.0
```

Define the contract:

```go
// services/geocoder.go
package services

import "context"

type Coordinates struct {
	Latitude  float64
	Longitude float64
}

type Geocoder interface {
	Locate(ctx context.Context, address string) (Coordinates, error)
}
```

Then implement it for Mapbox:

```go
// services/mapbox.go
package services

import "context"

type MapboxConfig struct {
	Token string `env:"MAPBOX_TOKEN,required"`
}

type Mapbox struct {
	token string
}

func NewMapbox(token string) *Mapbox {
	return &Mapbox{token: token}
}

func (m *Mapbox) Locate(ctx context.Context, address string) (Coordinates, error) {
	// Fetch the address's coordinates from Mapbox's API...
}
```

Register it with `Singleton`, whose factory returns the service as an `Arc<dyn Geocoder>`:

```go
// app.go
import (
	"github.com/deonthomasgy/laravel-go/framework/foundation"
	"github.com/deonthomasgy/laravel-go/framework/config"
	"github.com/deonthomasgy/laravel-go/app/services"
)

app.Singleton(new(services.Geocoder), func(app *foundation.Application) (any, error) {
	var cfg services.MapboxConfig
	config.Section(app.Config(), &cfg)

	return services.NewMapbox(cfg.Token), nil
})
```

Now your handlers can ask for the contract instead of Mapbox itself. This one looks up an address without knowing which service answers:

```go
import (
	"fmt"
	"github.com/deonthomasgy/laravel-go/framework/httpx"
	"github.com/deonthomasgy/laravel-go/framework/container"
	"github.com/deonthomasgy/laravel-go/app/services"
)

func Show(r *httpx.Request) *httpx.Response {
	geocoder := container.Resolve[services.Geocoder](r.Context())
	place, err := geocoder.Locate(r.Context(), "1600 Pennsylvania Ave NW, Washington, DC")
	if err != nil {
		return httpx.JSONError(err, 500)
	}

	return httpx.Text(fmt.Sprintf("%f, %f", place.Latitude, place.Longitude))
}
```

To move to Google Maps, implement `Geocoder` for a `GoogleMaps` service and change the registration. The handlers stay as they are. If you also register `Mapbox` itself, register the contract separately: the container never binds a struct's traits on its own. For a value you've already built, use `Instance`.

Contracts make your tests simpler too. In a test, you may swap in a fake geocoder that returns fixed coordinates, so your tests never call Mapbox, and Mapbox needs no test-only code of its own. The testing guide's [swapping services](testing.md#swapping-services) section shows how, with `Swap`.

<a name="replacing-a-service"></a>
### Replacing a service

Registering the same type again replaces the earlier registration. Your application's services register after every package's, so you may replace a package's service, such as a `Stripe` client from a billing package, with your own:

```go
// app.go
foundation.New().WithServices(func(app *foundation.Application) {
	app.Instance(services.NewStripe("sk_test_..."))
})
```

<a name="service-functions"></a>
### Registering services with attributes

Each service you register in `app.go` adds another factory to that file, so it can get long. The `app.Singleton` and `app.Bind` attributes let you register a service next to its code instead. Mark an asynchronous function with `app.Singleton`, and it becomes the factory for the service it returns. The function takes what the service needs as arguments, the same way a handler does: configuration sections as `Section<T>`, and other services as `Inject<T>`.

This function registers the same `Stripe` service, from `services/stripe.go`:

```go
// services/stripe.go
func StripeProvider(cfg services.StripeConfig) (*Stripe, error) {
	return NewStripe(cfg.Key), nil
}
```

To [build a fresh service each time](#building-a-fresh-service-each-time) something asks for it, use `app.Bind` instead:

```go
// services/reports.go
func TenantReportsProvider(ctx context.Context) (*TenantReports, error) {
	return NewTenantReports(context.Get[string](ctx, "tenant")), nil
}
```

Laravel finds these services on its own, so you don't register them in `app.go`. They may live in any module, as long as the module is declared, such as with `import "./services"` in `main.go`. Go only compiles declared modules, so Laravel never sees a service in a file you haven't declared.

To register the service under a [interface contract](#trait-contracts) too, name the contract with `as`. This function registers the Mapbox geocoder from that section, in place of its `Singleton` call in `app.go`:

```go
// services/mapbox.go
func MapboxProvider(cfg services.MapboxConfig) (Geocoder, error) {
	return NewMapbox(cfg.Token), nil
}
```

Handlers that take `Inject<dyn Geocoder>` and handlers that take `Inject<Mapbox>` now share the same instance.

<a name="using-services"></a>
## Using services

<a name="in-handlers"></a>
### In handlers

Handlers take an `Inject<T>` argument, which dereferences to the service:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/httpx"
	"github.com/deonthomasgy/laravel-go/framework/container"
	"github.com/deonthomasgy/laravel-go/app/services"
)

func Store(r *httpx.Request) *httpx.Response {
	stripe := container.Resolve[*services.Stripe](r.Context())
	if err := stripe.Charge(r.Context(), 2000); err != nil {
		return httpx.JSONError(err, 500)
	}

	return httpx.Redirect().Back()
}
```

[Middleware functions](middleware.md#middleware-arguments), [jobs](queues.md), [listeners](events.md), and [console commands](console.md) take services as `Inject<T>` arguments the same way.

<a name="anywhere-else"></a>
### Anywhere else

Code without handler arguments, such as a scheduled task or the closure given to [`once`](context.md#memoizing-with-once), can call `container.Resolve`. Resolving may build the service, so `` it:

```go
import (
	"context"
	"github.com/deonthomasgy/laravel-go/framework/container"
	"github.com/deonthomasgy/laravel-go/app/services"
)

func ChargeMonthlyFee(ctx context.Context) error {
	stripe, err := container.Resolve[*services.Stripe](ctx)
	if err != nil {
		return err
	}

	return stripe.Charge(ctx, 1000)
}
```

`container.Resolve` works anywhere your application runs: in requests, commands, jobs, boot hooks, and tests.

<a name="when-the-application-boots"></a>
### When the application boots

Laravel builds each service the first time something uses it, not when the application boots. If a factory fails, such as when its server is down, the first request that needs the service fails. To build a service at boot instead, resolve it in a `booted` callback in `app.go`. The callback runs once, after every package's provider boots, and an error from it stops the application from booting:

```go
// app.go
import (
	"github.com/deonthomasgy/laravel-go/framework/foundation"
	"github.com/deonthomasgy/laravel-go/framework/container"
	"github.com/deonthomasgy/laravel-go/app/services"
)

foundation.New().Booted(func(app *foundation.Application) error {
	_, err := container.Resolve[*services.Stripe](app.Context())
	return err
})
```

<a name="services-are-shared"></a>
## Singletons and shared state

A singleton serves every request for as long as your application runs, and `Inject<T>` gives each request a shared reference to it, as an `Arc` would. So a service's fields hold what every request shares, never anything about one request. Pass the current user and other per-request values to its methods instead:

```go
// services/checkout.go
package services

import (
	"context"
	"sync/atomic"
	"github.com/deonthomasgy/laravel-go/framework/logging"
	"github.com/deonthomasgy/laravel-go/app/models"
)

type Checkout struct {
	stripe *Stripe
	orders uint64
}

func NewCheckout(stripe *Stripe) *Checkout {
	return &Checkout{stripe: stripe}
}

func (c *Checkout) Pay(ctx context.Context, user *models.User, cents uint64) error {
	if err := c.stripe.Charge(ctx, cents); err != nil {
		return err
	}
	atomic.AddUint64(&c.orders, 1)

	logging.Info(ctx, "Checkout complete", "user_id", user.ID, "cents", cents)

	return nil
}
```

The handler passes in the logged-in user, so two customers checking out at the same moment never see each other's details:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/httpx"
	"github.com/deonthomasgy/laravel-go/framework/container"
	"github.com/deonthomasgy/laravel-go/framework/auth"
	"github.com/deonthomasgy/laravel-go/app/models"
	"github.com/deonthomasgy/laravel-go/app/services"
)

func Store(r *httpx.Request) *httpx.Response {
	user := auth.User[*models.User](r.Context())
	checkout := container.Resolve[*services.Checkout](r.Context())

	if err := checkout.Pay(r.Context(), user, 2000); err != nil {
		return httpx.JSONError(err, 500)
	}

	return httpx.Redirect().Back()
}
```

`orders` counts every order the service takes, across all requests. `pay` only has `(s *Stripe)`, so the count is an `AtomicU64`, which it can update through a shared reference. For other data a service changes as it runs, use a `Mutex`, as you would for any value shared between threads.

> [!NOTE]
> A handler that holds a standard `Mutex` lock across an `` doesn't compile, and the error points at its route: "this function can't handle requests". Add [``](handlers.md#when-a-function-cant-handle-requests) to the handler, and the compiler names the lock. Release the lock before the ``, or use `sync.Mutex` if you need to hold it.
