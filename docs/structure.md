> **Laravel Go status:** The core behavior described here is available in the current release. All examples use Go APIs for the Laravel Go project.

# Directory Structure

- [Introduction](#introduction)
- [The root directory](#the-root-directory)
    - [The `resources` directory](#the-resources-directory)
    - [The `storage` directory](#the-storage-directory)
    - [The `tests` directory](#the-tests-directory)
- [The `src` directory](#the-src-directory)
    - [Configuring your application](#configuring-your-application)
    - [Routes, handlers, and middleware](#routes-handlers-and-middleware)
    - [Models](#models)
    - [Configuration files](#config-files)
    - [Console commands and the schedule](#console-commands-and-the-schedule)
    - [Events and listeners](#events-and-listeners)
    - [Adding your own modules](#adding-your-own-modules)

<a name="introduction"></a>
## Introduction

A new Laravel application already has a place for your routes, handlers, models, and page components, so you, your teammates, and the agents that write code with you know where to find each part.

As you work, a few paths appear that Git ignores: Go's build output in `target/`, `node_modules/`, the assets Vite builds into `public/build/`, the SSR bundle in `bootstrap/ssr/`, and your `.env` file.

<a name="the-root-directory"></a>
## The root directory

| Path | What it holds |
| --- | --- |
| `go.mod` | Your project's name, its dependencies, and the framework's [Go features](database.md#drivers), such as the database driver. |
| `generate.go` | Rebuilds your application when you add a migration, because your migrations compile into the binary. |
| `.env` | Your [environment configuration](configuration.md#environment-configuration), such as your database URL and encryption key. |
| `package.json` | Your frontend dependencies and the npm scripts, such as `npm run dev`. |
| `vite.config.ts` | Vite's configuration: its plugins, your frontend's entry point, and the formatting and lint rules that `npm run check` applies. |
| `database/migrations/` | Your [migrations](migrations.md), one Go file per change. |
| `database/seeders/` | Your [seeders](seeding.md), which fill a database with rows. |
| `src/` | Your application's [Go code](#the-src-directory). |
| `resources/` | Your [frontend's source](#the-resources-directory), such as page components and styles. |
| `public/` | Files your application serves as they are, such as `favicon.ico` and the assets in `public/build/`. |
| `storage/` | [Files your application writes](#the-storage-directory) as it runs, such as uploads and logs. |
| `bootstrap/ssr/` | The [server-side rendering](inertia.md#server-side-rendering) bundle that `npm run build:ssr` builds. |
| `tests/` | Your [tests](#the-tests-directory). |

You may rename your project in the `[package]` section of `go.mod`. Keep the `[lib]` name `app`, though, because Laravel and your tests find your code by that name, as in `import "github.com/deonthomasgy/laravel-go/app/models"`.

<a name="the-resources-directory"></a>
### The `resources` directory

The `resources` directory holds your frontend's source, which Vite builds into `public/build/`:

| Path | What it holds |
| --- | --- |
| `resources/js/app.tsx` | Your frontend's entry point, which starts Inertia. |
| `resources/js/pages/` | Your [Inertia](inertia.md) page components. A handler renders one by name, so `inertia.Render(r, "Welcome", value)` renders `Welcome.tsx`. `Error.tsx` renders your application's [error pages](inertia.md#error-pages). |
| `resources/views/app.html` | The [root view](inertia.md#the-root-view), the HTML document that every page renders in. Your other [views](views.md) live in `resources/views` too. |
| `resources/css/app.css` | Your styles, which import Tailwind. |
| `resources/images/` | Images your pages import. Vite bundles them with your other assets. |

<a name="the-storage-directory"></a>
### The `storage` directory

The `storage` directory holds the files your application writes, and Git ignores what's inside. `storage/app/` is for files your application keeps, such as uploads or a SQLite database. The `public` [disk](filesystem.md) stores its files in `storage/app/public`, and Laravel [serves them](filesystem.md#the-public-disk) at `/storage`, so a user can download an avatar stored at `avatars/1.png` from `/storage/avatars/1.png`. The `local` disk keeps private files in `storage/app/private`.

In production, you'll usually store uploads in object storage instead, so every server sees the same files and they survive a redeploy. [Laravel Cloud Object Storage](filesystem.md#laravel-cloud-object-storage) works out of the box with no extra Go features, and you can also use any [S3-compatible disk](filesystem.md#s3-compatible-disks) by enabling Laravel's `s3` feature.

`storage/logs/` holds log files when you use the `daily` [log channel](logging.md#channels). By default, logs go to standard error, so the directory stays empty until you change that setting.

<a name="the-tests-directory"></a>
### The `tests` directory

The `tests` directory holds your [tests](testing.md). Go compiles each file in it as a separate package that depends on your application, so a test sees only the modules `app/app.go` declares `exported`. Your application starts with two: `welcome.go` tests the welcome page, and `routes/api.go` tests the `/api/version` route. Run them with `go test ./...`. They need a PostgreSQL database, as [Refreshing the database](testing.md#refreshing-the-database) explains.

<a name="the-src-directory"></a>
## The `src` directory

Most of your code lives in `src`, with a module for each kind of code, such as `routes` for your route files and `models` for your models.

<a name="configuring-your-application"></a>
### Configuring your application

`app/app.go` configures your application. Its `configure` function registers your migrations, your packages' [service providers](packages.md#service-providers), your [authentication](authentication.md) guard, your route files, and your [middleware](middleware.md). You'll come back to it whenever you register something new.

`main.go` runs that configuration. With no arguments, it serves your application, and with a command name, such as `laravel migrate`, it runs that [console command](console.md).

`app_test.go` starts from the same `configure` function, so your tests run the application you ship. It calls `testing` to read `.env.testing` or `.env`, applies your test environment overrides, and enables `RefreshDatabase`, which gives each test its own database. `func TestFeature(t *testing.T)` calls its `create` function, so add test-only overrides there, as [Configuring your tests](testing.md#configuring-your-tests) describes.

`app/app.go` declares your application's modules, as [Adding your own modules](#adding-your-own-modules) describes.

<a name="routes-handlers-and-middleware"></a>
### Routes, handlers, and middleware

The `src/routes` directory holds your route files. Most routes belong in `routes/web.go`, whose routes run with sessions, encrypted cookies, [CSRF protection](csrf.md), and Inertia. Routes in `routes/api.go` are stateless, and Laravel prefixes their URIs with `/api`, so the `/version` route in `routes/api.go` responds at `/api/version`. `routes/channels.go` decides who may subscribe to your private and presence [broadcast channels](broadcasting.md). [Routing](routing.md#the-default-route-files) covers the route files in detail.

Routes point at [handlers](handlers.md), the asynchronous functions in `src/http/handlers` that turn a request into a response. Give each resource its own module, such as `handlers.Posts` for the routes that list, show, and store posts. `src/http/middleware` holds your [middleware](middleware.md), including `HandleInertiaRequests`, which [shares data](inertia.md#shared-data) with every page, and an example `func Middleware` function you may replace.

<a name="models"></a>
### Models

The `src/models` directory holds your [models](models.md). A model is a struct that reads and writes one of your database tables. Your application starts with a `User` model for its `users` table, which [authentication](authentication.md) uses to log users in.

<a name="config-files"></a>
### Configuration files

The `src/config` directory holds your [configuration files](configuration.md#config-files). Most settings come from your `.env` file, so a new application only has three: `config/database.go` for your database connections, `config/cors.go` for [cross-origin requests](routing.md#cors), and `config/services.go` for [your own sections](configuration.md#your-own-config-sections), such as your Sentry DSN. When you need to change something environment variables can't express, such as adding a cache store, you add a file here.

<a name="console-commands-and-the-schedule"></a>
### Console commands and the schedule

The `src/console` directory holds your [console commands](console.md#writing-commands). `app/console/kernel.go` declares each command's file and holds your [schedule](scheduling.md).

Your application starts with an example `inspire` command in `app/console/commands/inspire.go`, which prints an inspiring quote when you run `laravel inspire`, and a schedule that runs it every hour. It's there to show you a command's shape, so you may delete it once you've written your own. Remove its `mod` line and its schedule entry from `app/console/kernel.go` too.

<a name="events-and-listeners"></a>
### Events and listeners

The `src/events` directory holds your [events](events.md), the structs that describe something your application did, such as `UserRegistered`. The `src/listeners` directory holds the `func Handle` functions that respond to them. For example, a `SendWelcomeEmail` listener might email each new user. Your application starts with one of each, `ExampleEvent` and `HandleExample`, to show their shape.

<a name="adding-your-own-modules"></a>
### Adding your own modules

As your application grows, you'll write code your application has no module for yet. Give each kind its own module. These are the usual ones:

| Module | What it holds |
| --- | --- |
| `src/jobs/` | Your [queued jobs](queues.md#creating-jobs). |
| `src/mail/` | Your [mailables](mail.md#writing-mailables). |
| `app/notifications/notifications.go` | Your [notifications](notifications.md#writing-notifications). |
| `src/policies/` | Your [authorization policies](authorization.md#writing-policies). |
| `src/services/` | Your [services](container.md), registered with [`app.Singleton` or `app.Bind`](container.md#service-functions). |
| `app/features.go` | Your [feature flags](feature-flags.md#defining-features). |

Declare each new module in `app/app.go`, and declare its files in the module's `package.go`. This `jobs` module holds a `SendWelcomeEmail` job in `app/jobs/send_welcome_email.go`:

```go
// app/app.go
package app
```

```go
// app/jobs/package.go
package jobs

// SendWelcomeEmail is defined in send_welcome_email.go
```

Declare a module `exported` when your tests need its items, such as a job your test checks was dispatched. Your application keeps `console` private, because tests run commands by name.

You may also group a larger feature into a module of its own rather than splitting it across kind-based directories. For example, `src/services/` works well for standalone API clients, while a `src/billing/` module can keep its payment client, configuration section, middleware, and queued jobs together in one place.

Laravel finds your commands, schedule, listeners, jobs, services, feature flags, and config sections by their attributes in any declared module, so you don't register them in `app/app.go`. Go compiles only the modules you declare, though. If you forget a `mod` line, Go skips the file without a warning, and nothing in it runs.
