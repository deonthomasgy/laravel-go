> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Concurrency and Tasks

- [Introduction](#introduction)
- [Running operations concurrently](#concurrent-operations)
    - [Limiting concurrency](#limiting-concurrency)
- [Time limits and pauses](#time-limits-and-pauses)
- [Background work](#managed-background-work)
- [Spawned tasks](#spawned-tasks)
- [Blocking work](#blocking-work)
- [Ticks](#ticks)
    - [Choosing where ticks run](#choosing-where-ticks-run)
    - [Testing ticks](#testing-ticks)

<a name="introduction"></a>
## Introduction

Requests often need to perform several independent operations, such as counting both users and orders for a dashboard. Running those operations concurrently makes the response only as slow as the slowest query rather than the sum of all of them. Other work, such as notifying a webhook after an order ships, doesn't need to delay the HTTP response at all.

The `task` module provides helpers for running work concurrently and in the background. Prefer these helpers over `go func() { work() }()`: they propagate the application's context and tracing span into the spawned work so `resolve`, `config`, the HTTP client, and logging continue working as expected.

<a name="concurrent-operations"></a>
## Running operations concurrently

To run multiple operations concurrently and wait for all of them to finish, use `task.TryJoin`. It returns each output in the order you passed the operations, or short-circuits on the first error. For example, this dashboard handler counts users and orders in parallel:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/db"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/task"
)

func Show(r *httpx.Request) *httpx.Response {
    users, orders, err := task.TryJoin2(r.Context(),
        func() (int64, error) { return db.Table("users").Count(r.Context()) },
        func() (int64, error) { return db.Table("orders").Count(r.Context()) },
    )

    if err != nil {
        return httpx.JSONError(err, 500)
    }

    return httpx.JSON(map[string]any{
        "users":  users,
        "orders": orders,
    })
}
```

Pass the futures without `.Await()`, since the macro awaits them for you. When the operations do not return a `(value, error)`, use `task.Join` instead.

To race several operations and continue as soon as the first one finishes, use `task.Race`. It executes the winning branch and drops the remaining futures, cancelling them. For example, this handler queries two exchange-rate providers and returns whichever responds first:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/http/client"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/task"
)

func Rates(r *httpx.Request) *httpx.Response {
    res, err := task.Race(r.Context(),
        func(ctx context.Context) (*client.Response, error) { return client.Get(ctx, "https://rates.example.com/latest") },
        func(ctx context.Context) (*client.Response, error) { return client.Get(ctx, "https://backup-rates.example.com/latest") },
    )

    if err != nil {
        return httpx.JSONError(err, 500)
    }

    return httpx.Text(res.String())
}
```

These are re-exports of the Go runtime's macros. Because they run within the current task, the operations can borrow local variables from your handler. They share one thread and interleave while waiting on I/O, which works well for database queries and HTTP requests. Code that blocks the thread stalls the other operations too, so move blocking work to [`task.SpawnBlocking`](#blocking-work).

<a name="limiting-concurrency"></a>
### Limiting concurrency

Sometimes you have a list of items to process, such as fetching the GitHub profile of each organization on a user's account, and the upstream API limits how many requests you may send at once. Pass the collection, the maximum number of operations to run at the same time, and an asynchronous closure to `task.Map`:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/http/client"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/task"
)

func Index(r *httpx.Request) *httpx.Response {
    orgs := []string{"laravel", "go-lang", "golang"}

    profiles, err := task.Map(r.Context(), orgs, 5, func(ctx context.Context, org string) (any, error) {
        var profile any
        err := client.Get("https://api.github.com/orgs/" + org).Do(ctx).JSON(&profile)
        return profile, err
    })

    if err != nil {
        return httpx.JSONError(err, 500)
    }

    return httpx.JSON(profiles)
}
```

`task.Map` returns the results in the order of the input items, so `profiles[0]` is always the profile for `laravel` regardless of which request finished first. If any call returns an error, `task.Map` stops starting remaining items, drops the other in-flight futures to cancel them, and returns that error.

<a name="time-limits-and-pauses"></a>
## Time limits and pauses

An outgoing request waits as long as the remote service takes, which can tie up your handler if an upstream service hangs. To enforce a deadline, pass a duration and a future to `task.Timeout`. Because the operation's own `(value, error)` is nested inside the timeout's `(value, error)`, unwrap both with `??`:

```go
import (
    "time"
    "github.com/deonthomasgy/laravel-go/framework/http/client"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/task"
)

func Rates(r *httpx.Request) *httpx.Response {
    res, err := task.Timeout(r.Context(), 3*time.Second, func(ctx context.Context) (*client.Response, error) {
        return client.Get(ctx, "https://rates.example.com/latest")
    })

    if err != nil {
        return httpx.JSONError(err, 500)
    }

    return httpx.Text(res.String())
}
```

If the operation does not finish in time, `timeout` cancels it and returns a `task.ErrTimeout` error, which Laravel renders as a `504 Gateway Timeout` response. Since the outer `(value, error)` only fails on timeout, you can match on it to fall back cleanly, such as returning cached rates:

```go
import (
    "time"
    "github.com/deonthomasgy/laravel-go/framework/cache"
    "github.com/deonthomasgy/laravel-go/framework/http/client"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/task"
)

func Rates(r *httpx.Request) *httpx.Response {
    res, err := task.Timeout(r.Context(), 3*time.Second, func(ctx context.Context) (*client.Response, error) {
        return client.Get(ctx, "https://rates.example.com/latest")
    })

    if err != nil {
        cached, _ := cache.Get[string](r.Context(), "rates")
        return httpx.Text(cached)
    }

    return httpx.Text(res.String())
}
```

To pause execution without blocking the thread (for example, between rate-limited API calls), await `task.Sleep`. Other requests continue running while the task sleeps:

```go
import (
    "time"
    "github.com/deonthomasgy/laravel-go/framework/task"
)

task.Sleep(ctx, 500*time.Millisecond)
```

<a name="managed-background-work"></a>
## Background work

When the user does not need to wait for an operation to finish, run it with `task.Background`. The task starts immediately while your handler returns its response. For example, this handler marks an order as shipped and notifies a webhook in the background:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/http/client"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/task"
)

func Ship(r *httpx.Request) *httpx.Response {
    id := r.Param("id")

    // Mark the order as shipped...

    task.Background(func(ctx context.Context) error {
        return client.Post(ctx, "https://example.com/webhooks/shipped", map[string]any{
            "order_id": id,
        }).EnsureSuccessful()
    })

    return httpx.Redirect().Back()
}
```

The future returns `error`, and Laravel [reports](errors.md#reporting-errors) any errors or panics as it does for handlers. Capture owned values such as IDs with `func()`, and avoid reading the request or session inside the task since it may outlive the HTTP response. `background` itself only returns an error if the application has already started shutting down, so propagate it by returning the error.

During graceful shutdown, the server waits for in-flight background work to complete, up to `task.ShutdownTimeout`. Console commands also wait for background work before exiting, so you may use `task.Background` inside [commands](console.md#background-work) and [scheduled](scheduling.md) callbacks as well.

> [!WARNING]
> Background work is not a replacement for a [queue](queues.md). Tasks are not retried on failure and any unfinished work is lost if the process exits unexpectedly. For work that must succeed reliably, such as charging a card or sending a receipt, dispatch a queued job instead.

<a name="spawned-tasks"></a>
## Spawned tasks

Sometimes you want to kick off an operation, perform other work in the meantime, and collect its output later in the same handler. `task.Spawn` starts the future as an independent task that may run on another worker thread and returns a handle you can await. Like the other helpers in `task`, it carries the current application context and tracing span into the new task:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/db"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/task"
)

func Show(r *httpx.Request) *httpx.Response {
    ordersHandle := task.Spawn(r.Context(), func(ctx context.Context) (int64, error) {
        return db.Table("orders").Count(ctx)
    })

    users, err := db.Table("users").Count(r.Context())
    if err != nil {
        return httpx.JSONError(err, 500)
    }

    orders, err := ordersHandle.Await()
    if err != nil {
        return httpx.JSONError(err, 500)
    }

    return httpx.JSON(map[string]any{
        "users":  users,
        "orders": orders,
    })
}
```

A spawned task must own any data it uses, so capture values with `func()`. Awaiting the handle fails if the task panicked; otherwise it returns the task's output. When that output is itself a `(value, error)`, `??` unwraps both layers. Spawned task errors are not reported automatically, so return them from your handler or [report](errors.md#reporting-errors) them directly.

Dropping the handle does not cancel the task; it continues running in the background, though server shutdown will not wait for it. Use [`task.Background`](#managed-background-work) for work that graceful shutdown should wait for.

<a name="blocking-work"></a>
## Blocking work

CPU-intensive work or synchronous libraries (such as image resizing or building a large export) block their OS thread until finished, delaying other requests sharing that thread. Offload blocking code with `task.SpawnBlocking`, which runs the closure on a dedicated blocking thread pool while preserving your application context and tracing span:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/task"
)

func Export(r *httpx.Request) *httpx.Response {
    csv, err := task.SpawnBlocking(r.Context(), func() (string, error) {
        // Build a large CSV report with a synchronous library...
        return "id,total\n1,100\n", nil
    }).Await()

    if err != nil {
        return httpx.JSONError(err, 500)
    }

    return httpx.Text(csv)
}
```

Database queries and HTTP client requests are already asynchronous and do not need `task.SpawnBlocking`. Once a blocking closure starts running, it cannot be cancelled mid-flight; wrapping its handle in `task.Timeout` stops waiting for the output, but the closure itself still runs to completion.

<a name="ticks"></a>
## Ticks

Sometimes each process of your application maintains in-memory state, such as buffered view counts that you flush periodically instead of writing to the database on every request. A tick runs an asynchronous callback on a repeating interval inside each server process and each queue worker. Register ticks with `WithTicks` in `cmd/app/main.go`:

```go
import (
	"context"
	"time"

	"github.com/deonthomasgy/laravel-go/framework/foundation"
	"github.com/deonthomasgy/laravel-go/app/services"
)

func flushViewCounts(ctx context.Context, counts *services.ViewCounts) error {
	return counts.Flush(ctx)
}

func Configure() {
	foundation.New(func(app *foundation.Application) {
		app.WithTicks(func(ticks *foundation.TickRegistrar) {
			ticks.Every(10*time.Second, flushViewCounts).
				SetName("flush-view-counts").
				When(func(h foundation.Host) bool {
					return h.IsServer()
				}).
				RunOnShutdown()
		})
	})
}
```

A tick callback is an asynchronous function or closure returning `()` or `error`, and may inject `Inject<T>` [services](container.md) and `Section<T>` [config sections](configuration.md#your-own-config-sections). Each tick runs in its own application context where `resolve`, `config`, and `once` work like they do in a request. Laravel reports any errors or panics from a tick and continues scheduling future ticks. A [service provider](packages.md#service-providers) can register ticks via `app.ticks()` inside `register`.

Each interval starts after the previous tick finishes, so ticks never overlap. You may configure a tick with the following methods:

| Method | Effect |
| --- | --- |
| `name("flush-view-counts")` | Names the tick for log output and [testing](#testing-ticks). |
| `immediately()` | Runs the first tick as soon as the process starts instead of waiting one interval. |
| `jitter(2.seconds())` | Randomizes each wait by up to the given duration so processes started together don't tick in lockstep. |
| `RunOnShutdown()` | Runs the tick one final time during shutdown after in-flight requests or jobs finish, flushing any remaining buffered state. |
| `When(func(h foundation.Host) bool { return h.IsServer() })` | Runs the tick only in the processes the closure accepts. |

Ticks run in the HTTP server (`serve`) and in every [queue worker](queues.md#running-the-worker) (`queue:work`). Other console commands, the scheduler, and tests do not run them automatically.

<a name="choosing-where-ticks-run"></a>
### Choosing where ticks run

Some ticks only apply to a specific type of process. For example, if only HTTP requests increment your buffered view counts, queue workers have nothing to flush. Pass a closure to `when` to inspect the current `Host` and return `true` when the tick should run (Laravel evaluates the closure before each tick, so you may also check configuration values):

```go
import (
    "time"
    "github.com/deonthomasgy/laravel-go/framework/foundation"
)

foundation.New(func(app *foundation.Application) {
    app.WithTicks(func(ticks *foundation.TickRegistrar) {
        ticks.Every(10*time.Second, FlushViewCounts).
            When(func(h foundation.Host) bool { return h.IsServer() })

        ticks.Every(10*time.Second, FlushJobMetrics).
            When(func(h foundation.Host) bool { return h.IsWorker() })

        ticks.Every(10*time.Second, FlushPriorityMetrics).
            When(func(h foundation.Host) bool {
                if worker, ok := h.AsWorker(); ok {
                    for _, q := range worker.Queues {
                        if q == "high" { return true }
                    }
                }
                return false
            })
    })
})
```

`foundation.HostServer` represents the HTTP server, while `foundation.HostWorker` represents a queue worker and carries the connection and queue names it processes. To run ticks inside your own [long-running console commands](console.md#long-running-commands), add `WithTicks` to `// Command` (such as `console.Register("feeds:watch", console.LongRunning(), console.WithTicks())`), which sets the host to `foundation.HostCommand` containing the command's name.

You may also inspect the current process host anywhere in your application, such as inside a job or service, by calling `foundation.CurrentHost()`. It returns `nil` in one-off console commands and tests:

```go
import "github.com/deonthomasgy/laravel-go/framework/foundation"

if host, ok := foundation.CurrentHost(); ok && host.IsWorker() {
    // Running in a queue worker...
}
```

> [!NOTE]
> Every server process and queue worker runs its matching ticks independently. For work that should run once across your entire fleet or at a specific time of day, use the [scheduler](scheduling.md) instead.

<a name="testing-ticks"></a>
### Testing ticks

Tests do not run ticks on a timer. To execute a named tick inside a test, call `app.tick` (which invokes the tick directly without evaluating its `when` closure) and assert on its effects:

```go
import (
    "testing"
    "github.com/deonthomasgy/laravel-go/framework/foundation"
)

func TestFlushingSavesViewCounts(t *testing.T, app *foundation.Application) {
    err := app.Tick(ctx, "flush-view-counts")
    if err != nil {
        t.Fatal(err)
    }

    // Assert on what the tick saved...
}
```
