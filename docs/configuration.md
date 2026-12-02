> **Laravel Go status:** The core behavior described here is available in the current release. All examples use Go APIs for the Laravel Go project.

# Configuration

- [Introduction](#introduction)
- [Environment configuration](#environment-configuration)
    - [Determining the current environment](#determining-the-current-environment)
- [Configuration files](#config-files)
    - [Reading environment variables](#reading-environment-variables)
    - [Accessing configuration values](#accessing-configuration-values)
- [Your own configuration sections](#your-own-config-sections)
- [Debug mode](#debug-mode)
- [The base path](#the-base-path)
- [Configuration in tests](#configuration-in-tests)

<a name="introduction"></a>
## Introduction

Your application needs settings that differ between your machine and your servers, such as your database credentials, your mail server, and the keys for the services you call. Laravel reads most of these settings from environment variables, so you rarely need to write any configuration code.

When a setting needs more than a variable, such as a second database connection, you update one of the configuration files in `src/config/`, or add one of your own. Every setting is a typed field, so a misspelled setting is a compile error instead of a silent mistake.

<a name="environment-configuration"></a>
## Environment configuration

It's often helpful to have different settings depending on where your application runs. For example, you may use the memory cache on your machine and Redis in production.

Laravel reads your environment variables from your application's `.env` file. A fresh application includes a `.env.example` file with the most common variables, and the installer copies it to `.env` for you. If you work with a team, keep `.env.example` up to date with placeholder values, so everyone can see which variables the application needs.

Variables set by your server or process manager take precedence over `.env`, so in production you may set them there instead.

> [!WARNING]
> Your `.env` file holds secrets such as your encryption key and database password, so don't commit it to source control.

Wrap a value that contains spaces in double quotes. A value may refer to another variable as `${NAME}`. If a value contains a `$`, such as a password, place it in single quotes to keep it as written:

```ini
APP_NAME="My Application"
MAIL_FROM_NAME="${APP_NAME} Support"
DATABASE_URL='postgres://app:s3cr$t@127.0.0.1/app'
```

<a name="determining-the-current-environment"></a>
### Determining the current environment

The `APP_ENV` variable names the environment your application runs in. Set it to `local` on your machine and `production` on your servers. When `APP_ENV` isn't set, your application runs as `production`.

Laravel is more careful in production. For example:

- Commands that can destroy data, such as [`migrate`](migrations.md#running-migrations-in-production), ask you to confirm before they run.
- Laravel [only answers requests](middleware.md#trusting-hosts) for the host in your `APP_URL` and its subdomains.

You may also [run scheduled tasks](scheduling.md#additional-constraints) only in certain environments. Your tests always run in the `testing` environment.

You may check the environment anywhere in your application, such as in a handler:

```go
import "github.com/deonthomasgy/laravel-go/framework/config"

environment := config.Get().App.Env

if environment.IsLocal() {
    // The environment is local...
}

if environment == config.EnvironmentLocal || environment == config.EnvironmentStaging {
    // The environment is either local or staging...
}
```

<a name="config-files"></a>
## Configuration files

Environment variables cover most settings, but some need code, such as an extra cache store or a second database connection. For those, write a configuration file in `src/config/`. Your application already includes configuration files for the database and CORS, so you may edit those too.

A configuration file is a function marked `config.Section` that receives the environment and returns one of the framework's sections. For example, to add a second database connection for a reporting database in `config/database.go`, start from `database.FromEnv(env)` and register the extra connection:

```go
// config/database.go
package config

import (
	"github.com/deonthomasgy/laravel-go/framework/config"
	"github.com/deonthomasgy/laravel-go/framework/database"
)

func Database(env *config.Env) database.Config {
	db := database.FromEnv(env)

	db.AddConnection(
		"reporting",
		database.ConnectionConfig{
			URL: env.Get("REPORTING_DATABASE_URL", ""),
		},
	)

	return db
}
```

`database.FromEnv` reads your default connection from `DB_CONNECTION`, `DATABASE_URL`, and `DB_MAX_CONNECTIONS`. The [database guide](database.md#configuration) covers connections in detail.

When you create a new configuration file, such as `config/cache.go`, add a `mod` line for it to `config/config.go`:

```go
// config/config.go
package config

import _ "github.com/deonthomasgy/laravel-go/config/cache"
```

<a name="reading-environment-variables"></a>
### Reading environment variables

A configuration file reads variables through its `Env` argument. The `get` method converts a variable into the type you ask for, such as a number, a `bool`, or a `Driver`. It returns `nil` when the variable isn't set, so you may follow it with a default:

```go
lifetime := env.GetInt("SESSION_LIFETIME", 120)
domain := env.Get("SESSION_DOMAIN") // returns empty string if not set
```

<a name="required-variables"></a>
Read a variable your application can't run without, such as an API key, with `require` instead:

```go
stripeKey := env.Require("STRIPE_KEY")
```

When a required variable is missing, or a variable has a value that doesn't make sense, such as `APP_DEBUG=maybe`, your application refuses to start and lists every problem:

```text
the environment is invalid:
  - `APP_DEBUG` is set to `maybe`, which is invalid: provided string was not `true` or `false`
  - `STRIPE_KEY` is required, but isn't set
```

<a name="accessing-configuration-values"></a>
### Accessing configuration values

You may read your configuration anywhere in your application, such as in a handler, middleware, or a console command, by calling `config.Get()`. Each part of the framework has its own section, such as `app`, `session`, or `mail`, and each setting is a field on it:

```go
import (
	"fmt"
	"github.com/deonthomasgy/laravel-go/framework/config"
)

func Show() string {
	cfg := config.Get()

	return fmt.Sprintf("Welcome to %s", cfg.App.Name)
}
```

Settings you add for your own application, such as your Stripe keys, live in [sections of your own](#your-own-config-sections). You read those by their type, as `Section<Stripe>` in a handler or `config.Get().Section("stripe")` elsewhere. The framework's sections work this way too, so `Section<App>` gives a handler the `app` section.

[Service providers](packages.md#service-providers), which packages use to plug into your application, are the exception. They run while your application is starting up, before `config.Get()` is available, so they read configuration from the `app` they receive instead. The configuration is complete by then, so a provider may use it to decide what to register, such as a route you only want on your machine:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/foundation"
	"github.com/deonthomasgy/laravel-go/framework/routing"
)

type MailPreviewServiceProvider struct{}

func (p MailPreviewServiceProvider) Register(app *foundation.Application) {
	if app.Config().App.Env.IsLocal() {
		app.Routing().Get("/mail-preview", MailPreviewShow)
	}
}
```

<a name="your-own-config-sections"></a>
## Your own configuration sections

When your application calls a third-party service such as Stripe, it needs the service's key, and perhaps settings of its own, such as how long to wait for a response. Give those settings a section of your own: a struct that implements `Section`, with each field naming the environment variable it reads.

Your application's `config/services.go` starts with a section for Sentry, as an example of how to define one. It's a convenient home for the credentials of the services your application calls, but you don't have to use it. To add Stripe, add a section next to Sentry's:

```go
// config/services.go
package config

import "time"

type Stripe struct {
	// Stripe's secret key.
	Key string `env:"STRIPE_KEY,required"`

	// The account to send payouts to, if any.
	Account *string `env:"STRIPE_ACCOUNT"`

	// How long to wait for Stripe before giving up.
	Timeout time.Duration `env:"STRIPE_TIMEOUT,seconds" default:"10s"`
}
```

You don't need to register the section. Laravel reads it from the environment when your application starts, and since `STRIPE_KEY` is [required](#required-variables), your application won't start without it.

The `timeout` field shows how a section reads a length of time. Environment variables hold plain text, so `seconds` says that `STRIPE_TIMEOUT=30` means 30 seconds. Without the variable, the timeout is 10 seconds, from `default = 10`. Either way, the field holds an [`ExactDuration`](time.md#lengths-of-time) that you may pass straight to the [HTTP client](http-client.md), as the handler below does.

Each field's ``env:"value"`` takes the variable's name, followed by any of these options:

| Option | Means | Example |
| --- | --- | --- |
| `required` | The application won't start without the variable | ``env:"STRIPE_KEY,required"`` |
| `default = ..` | The value to use when the variable isn't set | ``env:"STRIPE_REGION" default:"us"`` gives `"us"` |
| `seconds`, `minutes` | The variable is a whole number of seconds or minutes | ``env:"STRIPE_TIMEOUT,seconds"`` reads `STRIPE_TIMEOUT=30` as 30 seconds |
| `separator = ","` | The variable is a list, split on the separator, for a `[]string` field | ``env:"ADMIN_ROLES,separator=,"`` reads `ADMIN_ROLES=admin,editor` as `["admin", "editor"]` |

To use your section in a handler, accept it as a `Section` argument:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/httpx"
	"github.com/deonthomasgy/laravel-go/framework/http/client"
)

func Store(stripe Stripe) *httpx.Response {
	_, err := client.Post("https://api.stripe.com/v1/payment_intents").
		Token(stripe.Key).
		Timeout(stripe.Timeout).
		Form(map[string]string{
			"amount":   "2000",
			"currency": "usd",
		}).
		Send()

	if err != nil {
		return httpx.JSONError(err, 500)
	}

	return httpx.Redirect().Back()
}
```

Elsewhere, such as in a job or a console command, read it from the configuration with `section`:

```go
key := config.Get().Section("stripe").(*Stripe).Key
```

<a name="debug-mode"></a>
## Debug mode

`APP_DEBUG` controls how much the user sees when something goes wrong. With debug mode on, server errors render a detailed page with the error, its causes, the route, and the request. Debug mode also picks up changes to your views without a restart. Your application's `.env.example` turns debug mode on for local development.

> [!WARNING]
> Always set `APP_DEBUG` to `false` in production. Debug pages can show your users sensitive details about your application.

<a name="the-base-path"></a>
## The base path

Your application keeps its files in the `public`, `storage`, and `resources` directories. To build a path to one of them, use the `app` section's helpers:

```go
app := config.Get().App

invoice := app.StoragePath("app/invoices/1234.pdf")
logo := app.PublicPath("images/logo.svg")
```

Laravel looks for these directories in the directory your application starts from. If a process manager starts your application from somewhere else, set `APP_BASE_PATH` in the process manager's environment:

```ini
APP_BASE_PATH=/srv/my-app
```

Setting `APP_BASE_PATH` in `.env` doesn't work, because Laravel reads `.env` from the directory your application starts from. You may instead start your application from its own directory, such as with systemd's `WorkingDirectory=` or a container's `WORKDIR`.

<a name="configuration-in-tests"></a>
## Configuration in tests

Each test gets a configuration of its own, so changing a setting in one test never affects another. Tests read your `.env` file (or `.env.testing` when present) and apply the overrides in `testing/testing.go`. The [testing guide](testing.md#configuring-your-tests) lists the overrides new applications start with.

To change a variable for one test, write a function in your test file that builds the application with `WithEnv`, then name it in the test's attribute:

```go
import (
	"testing"
	"time"
	"github.com/deonthomasgy/laravel-go/framework/foundation"
)

func ShortSessions() *foundation.Application {
	return foundation.Testing().WithEnv("SESSION_LIFETIME", "5").Create()
}

func TestSessionsExpireAfterFiveMinutes(t *testing.T) {
	app := ShortSessions()
	if app.Config().Session.Lifetime != 5*time.Minute {
		t.Errorf("expected 5 minutes, got %v", app.Config().Session.Lifetime)
	}
}
```

`WithEnv` changes only the variable you name. Every other setting keeps its value from `.env` and `testing/testing.go`.
