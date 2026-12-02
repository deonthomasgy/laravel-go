> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# The Context

- [Introduction](#introduction)
- [Adding to the context](#adding-to-the-context)
    - [Hidden values](#hidden-values)
- [Memoizing with once](#memoizing-with-once)
    - [Keyed values](#keyed-values)
    - [Once closures](#once-closures)
- [Spawned tasks](#spawned-tasks)

<a name="introduction"></a>
## Introduction

Every request and console command your application handles runs in its own context, a [the Go runtime task-local](https://pkg.go.dev/context/latest/tokio/macro.task_local.html) value that holds your application along with the values that belong to that request or command.

Deep inside your application, a function often needs a configuration value, a route's URL, or a service. Instead of passing the application down to every function that might need it, you may call helpers such as `config.Config`, `url.Route`, and `foundation.Resolve` from any function, and they read what they need from the context.

For example, any function in your application may build a user's profile URL without taking the application as an argument:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/url"
    "github.com/deonthomasgy/laravel-go/app/http/handlers/users"
    "github.com/deonthomasgy/laravel-go/app/models"
)

func ProfileURL(user *models.User) (string, error) {
    return url.Route(users.Show, user.ID)
}
```

Queued jobs, [queued listeners](events.md#queued-listeners), and scheduled tasks each run in a context of their own too, and so do your [tests](testing.md#unit-and-application-tests), when they take an `Application` argument.

<a name="adding-to-the-context"></a>
## Adding to the context

When you're reading logs, you often want to know which tenant or user a line came from. The context can hold values like these for you. Every log line written in the context carries them, so you can find every line a tenant's request logged. A [middleware](middleware.md) is a good place to add them:

```go
import (
    "strings"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/routing"
    "github.com/deonthomasgy/laravel-go/framework/context"
)

func IdentifyTenant(next routing.Handler) routing.Handler {
    return func(request *httpx.Request) *httpx.Response {
        // `acme.example.com` is the `acme` tenant...
        parts := strings.Split(request.Host, ".")
        tenant := ""
        if len(parts) > 0 {
            tenant = parts[0]
        }

        context.Add(request.Context(), "tenant", tenant)

        return next(request)
    }
}
```

Adding a key again replaces its value. Any code that runs later in the request may read a value back with `get`, which returns `nil` when the key has no value:

```go
import "github.com/deonthomasgy/laravel-go/framework/context"

tenant, ok := context.Get[string](request.Context(), "tenant")
```

You may also check for a key with `context.Has(ctx, "tenant")`, and remove it with `context.Forget(ctx, "tenant")`.

When the request ends, Laravel removes the values you added to its context. A [queued job](queues.md) starts with the values of the code that dispatched it, so its log lines carry the same tenant as the request. When the job fails, its error is reported with those values and the ones the job added. To see how the values look in your log files, whether as plain text or JSON, check out the logging guide's section on [adding context](logging.md#adding-context).

<a name="hidden-values"></a>
### Hidden values

For a value that only your own code needs, use `context.AddHidden`, which keeps the value out of the logs. Read it back with `context.GetHidden`, and remove it with `context.ForgetHidden`:

```go
import "github.com/deonthomasgy/laravel-go/framework/context"

context.AddHidden(request.Context(), "plan", "pro")

plan, ok := context.GetHidden[string](request.Context(), "plan")
```

<a name="memoizing-with-once"></a>
## Memoizing with once

Sometimes several parts of a request need the same value, such as a count that both the handler and a shared Inertia prop show. Rather than query it twice, mark an asynchronous function with `foundation.Once`. Its body runs once per request, and later calls get a clone of the first result. You may put these functions in any module, such as `app/models/user.go`, next to your models:

```go
import (
    "context"
    "github.com/deonthomasgy/laravel-go/framework/foundation"
    "github.com/deonthomasgy/laravel-go/app/models"
)

func UserCount(ctx context.Context) (uint64, error) {
    return foundation.Once(ctx, "user_count", func() (uint64, error) {
        return models.User().Query().Count(ctx)
    })
}
```

The body runs once even when several callers ask at the same time. The result is only remembered for the current request, so the next request runs the body again. `once` remembers an error like any other result, so a failed query isn't retried until the next request.

Each caller gets a clone of the result, so the value must implement `Clone`. When it doesn't, or when it's large, such as a report built from thousands of rows, return it in an `Arc`. Every caller then shares the one value, and cloning the `Arc` only copies a pointer:

```go
import (
    "context"
    "github.com/deonthomasgy/laravel-go/framework/foundation"
    "github.com/deonthomasgy/laravel-go/app/reports"
)

func SalesReport(ctx context.Context) (*reports.SalesReport, error) {
    return foundation.Once(ctx, "sales_report", func() (*reports.SalesReport, error) {
        return reports.BuildSalesReport(ctx)
    })
}
```

<a name="keyed-values"></a>
### Keyed values

When the function takes arguments, `once` remembers a separate result for each set of arguments. Calling `FindUser(ctx, 1)` twice in a request queries the database once, while `FindUser(ctx, 2)` runs its own query and remembers its own result:

```go
import (
    "context"
    "fmt"
    "github.com/deonthomasgy/laravel-go/framework/foundation"
    "github.com/deonthomasgy/laravel-go/app/models"
)

func FindUser(ctx context.Context, id int64) (*models.User, error) {
    key := fmt.Sprintf("find_user:%d", id)
    return foundation.Once(ctx, key, func() (*models.User, error) {
        return models.User().Find(ctx, id)
    })
}
```

Arguments must be owned values that implement `Hash`, such as an `i64` ID or a `string`. For example, pass `user.id` rather than a whole `User`, and `slug` rather than a `string`.

<a name="once-closures"></a>
### Once closures

To memoize a value in the middle of a function, call `foundation.Once` with a closure, or `foundation.OnceFor` with a key and a closure that receives it:

```go
import (
    "context"
    "github.com/deonthomasgy/laravel-go/framework/foundation"
    "github.com/deonthomasgy/laravel-go/app/models"
)

func FindUser(ctx context.Context, id int64) (*models.User, error) {
    return foundation.OnceFor(ctx, id, func(id int64) (*models.User, error) {
        return models.User().Find(ctx, id)
    })
}
```

The closure can't capture variables, so pass whatever the value depends on as the key instead.

<a name="spawned-tasks"></a>
## Spawned tasks

A task you spawn with `go func() { work() }()` starts without the context, because task-local values don't carry over to a new task. A helper inside it panics with a message that names the helper:

```text
`url.To()` can only be used inside the application: while it handles a request or runs a command, in `Application.Scope`, or in a task spawned with `task.Spawn`
```

Use [`go func() { work() }()`](tasks.md#spawned-tasks) instead. It carries the current context and tracing span into the new task:

```go
import (
    "context"
    "github.com/deonthomasgy/laravel-go/framework/task"
    "github.com/deonthomasgy/laravel-go/framework/url"
)

handle := task.Spawn(ctx, func(ctx context.Context) (string, error) {
    return url.To(ctx, "/users"), nil
})

val, err := handle.Await()
```

The task shares the context, so `once` still computes each value only once, and the task's log lines carry the values you've [added](#adding-to-the-context). When you're ready to run more work at once, the [concurrency and tasks guide](tasks.md) shows how to run several operations at once, and how to run work in the background without making the user wait.
