> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Events

- [Introduction](#introduction)
- [Defining events](#defining-events)
- [Defining listeners](#defining-listeners)
    - [Discovering tagged listeners](#discovering-tagged-listeners)
    - [Registering listeners](#registering-listeners)
- [Dispatching events](#dispatching-events)
    - [Failures](#failures-and-cancellation)
    - [Background dispatch](#background-dispatch)
- [Queued listeners](#queued-listeners)
    - [Queue options](#queue-options)
    - [Listener structs](#listener-structs)
    - [Debouncing listeners](#debouncing-listeners)
- [Database transactions](#database-transactions)
    - [Running listeners in the transaction](#running-listeners-in-the-transaction)
- [Testing events](#testing-events)
    - [Faking selected events](#faking-selected-events)
    - [Testing a listener](#testing-a-listener)
    - [Testing queued listeners](#testing-queued-listeners)

<a name="introduction"></a>
## Introduction

Events provide a clean way to decouple parts of your application so a single action can trigger multiple side effects. When a customer places an order, you may want to email a receipt, record an audit log entry, and notify the warehouse. Rather than growing your order logic with every new step, dispatch an `OrderPlaced` event and let independent listeners react to it.

An event is a plain Go struct, and a listener is an asynchronous function defined with `events.Handler`. Laravel discovers your listeners automatically when the application boots, so no manual registration is required. Models also dispatch [model events](models.md#events) when created, updated, or deleted, and [broadcasting](broadcasting.md) lets you push events to the browser over WebSockets.

<a name="defining-events"></a>
## Defining events

An event is a struct that implements `Event`. New applications keep events in `src/events/`:

```go
type OrderPlaced struct {
    OrderID int64
    Email   string
    Total   int64
}
```

Events store owned values (such as `string` rather than `string`), so clone or copy any data your listeners need instead of borrowing from the request.

<a name="defining-listeners"></a>
## Defining listeners

A listener is an asynchronous function registered with `events.Handler`. Its first parameter is `Event<T>`, which dereferences to your event struct, and it returns either `()` or `error`. New applications keep listeners in `src/listeners/`. For example, this listener emails an `OrderReceipt` [mailable](mail.md#writing-mailables):

```go
import (
    "context"
    "github.com/deonthomasgy/laravel-go/framework/mail"
    "github.com/deonthomasgy/laravel-go/app/events"
)

func SendReceipt(ctx context.Context, event events.OrderPlaced) error {
    return mail.To(event.Email).
        Send(ctx, OrderReceipt{
            OrderID: event.OrderID,
        })
}
```

Like HTTP handlers, listeners may accept [services](container.md) via `Inject<T>` and [config sections](configuration.md#your-own-config-sections) via `Section<T>` in any order after the event parameter.

<a name="discovering-tagged-listeners"></a>
### Discovering tagged listeners

Laravel automatically discovers `events.Handler` functions in your application's `app` library package. You may place them in any module as long as `main.go` declares the module so it is compiled. New applications declare `package listeners` and mark listeners `exported` so tests can reference them directly.

Packages opt into listener discovery inside their service provider's `register` method:

```go
func (p *ServiceProvider) Register(app *foundation.Application) {
    app.Events().Discover("app")
}
```

If your application's library package is not named `app`, call `events.Discover("app")` inside `WithEvents` in `app.go`.

<a name="registering-listeners"></a>
### Registering listeners

To register a listener without `events.Handler` (such as an inline closure or a function defined in another package), call `events.listen` inside `WithEvents` in `app.go`. Laravel infers the event type from the listener's first argument:

```go
foundation.Configure().
    WithEvents(func(events *events.Manager, config *config.Config) {
        events.Listen(func(ctx context.Context, event OrderPlaced) error {
            logger.Info(ctx, "Order placed", "order_id", event.OrderID)
            return nil
        })
    })
```

Packages can register listeners manually in their service provider's `register` method using `app.events().listen(..)`.

> [!WARNING]
> Do not also pass a `events.Handler` function to `events.listen`, or it will run twice for every dispatch.

<a name="dispatching-events"></a>
## Dispatching events

Call `dispatch` on an event instance to notify its listeners. For example, given an `Order` [model](models.md), this function creates an order and dispatches `OrderPlaced`:

```go
func PlaceOrder(ctx context.Context, user *models.User, total int64) (*models.Order, error) {
    order, err := models.Create(ctx, models.Order{
        UserID: user.ID,
        Total:  total,
    })
    if err != nil {
        return nil, err
    }

    err = events.Dispatch(ctx, events.OrderPlaced{
        OrderID: order.ID,
        Email:   user.Email,
        Total:   total,
    })
    if err != nil {
        return nil, err
    }

    return order, nil
}
```

`dispatch` invokes the event's listeners sequentially and resolves once all of them finish.

<a name="failures-and-cancellation"></a>
### Failures

If a listener returns an error, any remaining listeners are skipped and `dispatch` returns that error. A handler propagating the error by returning the error returns an [error response](errors.md). To prevent a failing listener from failing the request, report the error instead of returning it:

```go
event := OrderPlaced{
    OrderID: order.ID,
    Email:   user.Email,
    Total:   total,
}

if err := events.Dispatch(ctx, event); err != nil {
    errors.Report(ctx, err)
}
```

Inside a [database transaction](#database-transactions), listeners run after the transaction commits, so listener errors are returned by `database.Transaction` instead.

<a name="background-dispatch"></a>
### Background dispatch

When a request does not need to wait for listeners to complete, call `DispatchBackground`. It launches the listeners in a background task within the current process and returns immediately without `/* await */`:

```go
events.DispatchBackground(ctx, OrderPlaced{
    OrderID: order.ID,
    Email:   user.Email,
    Total:   total,
})
```

Because no caller awaits the task, Laravel [reports](errors.md) any listener errors automatically. Inside a [database transaction](#database-transactions), the background task starts only after the transaction commits, and a rollback discards it. During graceful shutdown, the server waits for in-flight background events up to `ServerShutdownTimeout`.

> [!WARNING]
> Background events are kept only in memory and are not retried, so a crash or restart can lose them. For work that must complete reliably, use a [queued listener](#queued-listeners).

<a name="queued-listeners"></a>
## Queued listeners

When a listener performs slow work such as sending an email or calling a third-party API, run it on your [queue](queues.md) with `events.ListenQueued`. Because the queue serializes the event until a worker processes it, the event must also implementation `Queueable`:

```go
type OrderPlaced struct {
    OrderID int64
    Email   string
    Total   int64
}

// Registered as queued in the ServiceProvider
func SendReceipt(ctx context.Context, event OrderPlaced) error {
    return mail.To(event.Email).
        Send(ctx, OrderReceipt{
            OrderID: event.OrderID,
        })
}
```

Dispatching the event now pushes a job containing the event so a [queue worker](queues.md#running-the-worker) executes the listener asynchronously, while any non-queued listeners still run inline. Inside a database transaction, the job is pushed only after the transaction commits, like any [queued job](queues.md#database-transactions).

Queued listeners behave like [jobs](queues.md#inside-a-job). After `Event<T>`, they may accept `Inject<T>` services, `Section<T>` config sections, and `&Attempt` to release, delete, or fail the job. Event fields may also hold [models](queues.md#models-in-jobs), which the worker reloads from the database before invoking the listener. If a model's row has been deleted by then, the worker deletes the job without invoking the listener, unless the listener has the `FailWhenMissingModels` option.

<a name="queue-options"></a>
### Queue options

`events.ListenQueued` supports all [`queue.Job` options](queues.md#job-options) (such as `queue`, `tries`, `backoff`, and `timeout`), as well as `connection` and `delay`:

```go
// Configuration in ServiceProvider
func Configure() {
	events.ListenQueued(SendReceipt,
		events.WithConnection("redis"),
		events.WithQueue("emails"),
		events.WithDelay(10*time.Minute),
		events.WithTries(3),
		events.WithBackoff(1*time.Minute),
	)
}

func SendReceipt(ctx context.Context, event OrderPlaced) error {
	// Email the receipt...
	return nil
}
```

Laravel identifies the queued job using the listener's module path, such as `listeners.SendReceipt`. Before renaming or moving a listener that may still have queued jobs in flight, preserve compatibility by setting `Name: "listeners.SendReceipt"`.

<a name="listener-structs"></a>
### Listener structs

When a queued listener needs additional hooks beyond `handle`, place `events.ListenQueued` on a unit struct's method set. Implement an asynchronous `handle` function along with any of the optional hooks below (none take `self`):

| Function | Parameters | Purpose |
| --- | --- | --- |
| `handle` | `Event<T>`, plus services, config sections, and `&Attempt` | Executes the listener on the worker. |
| `failed` | `Event<T>`, `error`, plus services, config sections, and `&Attempt` | Cleans up when the job [fails permanently](queues.md#handling-failures). |
| `ShouldQueue` | `&T` | Returns `false` to skip queueing the listener for this event. |
| `middleware` | `&T` | Returns [job middleware](queues.md#job-middleware) wrapping the listener. |
| `DebounceID` | `&T` | Groups [debounced](#debouncing-listeners) listener runs. |

For example, this listener awards a gift card for orders of $50 or more (`total` in cents) and logs a warning if all retries fail:

```go
type RewardGiftCard struct{}

func (l RewardGiftCard) ShouldQueue(event events.OrderPlaced) bool {
    return event.Total >= 5000
}

func (l RewardGiftCard) Handle(ctx context.Context, event events.OrderPlaced) error {
    return models.Create(ctx, models.GiftCard{
        OrderID: event.OrderID,
        Amount:  500,
    })
}

func (l RewardGiftCard) Failed(ctx context.Context, event events.OrderPlaced, err error) {
    logger.Warn(ctx, "Couldn't reward a gift card", "order_id", event.OrderID, "error", err)
}
```

`ShouldQueue` runs before the job is pushed, so skipped listeners never touch the queue.

<a name="debouncing-listeners"></a>
### Debouncing listeners

When an event fires repeatedly in quick succession, you may want to handle only the final occurrence. For instance, a user saving their profile five times in a minute should receive one confirmation email, not five. Listen for the [`Updated<User>`](models.md#events) model event with `DebounceFor` and a `DebounceID` that groups related events:

```go
type SendProfileUpdatedEmail struct{}

func (l SendProfileUpdatedEmail) DebounceID(event models.Updated[models.User]) int64 {
    return event.Model.ID
}

func (l SendProfileUpdatedEmail) Handle(ctx context.Context, event events.Updated[models.User]) error {
    return mail.To(event.Model.Email).
        Send(ctx, ProfileUpdated{
            User: event.Model,
        })
}
```

Each user now receives a single email one minute after their last update. Without `DebounceID`, every `Updated<User>` event would share a single debounce key across all users. To guarantee the listener still runs if a user keeps saving continuously, cap the wait with `MaxWait`, such as `events.ListenQueued(handler, events.WithDebounce(time.Minute, 5*time.Minute))`.

Debounced jobs are tracked in your default [cache](cache.md) store, so use a shared store like `database` or `redis` when running multiple servers. You can learn more about debouncing options in the [debounced jobs](queues.md#debounced-jobs) documentation.

<a name="database-transactions"></a>
## Database transactions

Events dispatched inside a [database transaction](database.md#transactions) wait until the outermost transaction commits before running their listeners. If the transaction rolls back, the pending events are discarded so listeners never send receipts or read uncommitted rows. Outside a transaction, `dispatch` runs listeners immediately. [Jobs](queues.md#database-transactions) and [broadcasts](broadcasting.md#delivery-and-transactions) also wait for transactions to commit.

For example, this version of `PlaceOrder` saves an order and its payment atomically and dispatches `OrderPlaced` only once both commit:

```go
func PlaceOrder(ctx context.Context, user *models.User, total int64) (*models.Order, error) {
    var order *models.Order
    err := database.Transaction(ctx, func(tx database.Tx) error {
        var err error
        order, err = models.Create(ctx, models.Order{
            UserID: user.ID,
            Total:  total,
        })
        if err != nil {
            return err
        }

        _, err = models.Create(ctx, models.Payment{
            OrderID: order.ID,
            Amount:  total,
        })
        if err != nil {
            return err
        }

        return events.Dispatch(ctx, events.OrderPlaced{
            OrderID: order.ID,
            Email:   user.Email,
            Total:   total,
        })
    })

    return order, err
}
```

Inside the transaction, `dispatch` returns `Ok` immediately and defers execution until commit. If a deferred listener fails after commit, `database.Transaction` returns an `AfterCommitError` while the database changes remain committed. Avoid retrying the transaction, since the order is already saved. You can learn more about handling after-commit failures in the [database transactions](database.md#after-commit-work-from-business-logic) documentation.

<a name="running-listeners-in-the-transaction"></a>
### Running listeners in the transaction

Some listeners must participate in the transaction itself, such as reserving inventory that should succeed or roll back alongside the order. Annotate those listeners with `events.ListenAtDispatch` so they run immediately when `dispatch` is called instead of waiting for commit:

```go
// Registered with events.ListenAtDispatch
func ReserveStock(ctx context.Context, event events.OrderPlaced) error {
    return models.Create(ctx, models.Reservation{
        OrderID: event.OrderID,
    })
}
```

Because `dispatch` runs `AtDispatch` listeners before returning, their database writes commit or roll back with the enclosing transaction, and propagating an error by returning the error rolls the transaction back. All other listeners for the event still wait for commit. Keep `AtDispatch` listeners fast, since the transaction holds its row locks while they execute.

To run every listener of an event at dispatch time, mark the event struct with `events.AtDispatch`. When registering a listener manually in `WithEvents`, call `events.ListenAtDispatch(ReserveStock)`.

<a name="testing-events"></a>
## Testing events

When testing code that dispatches events, you typically want to assert that the expected event was dispatched while testing listeners separately. Call `testing.EventFake(app)` to record dispatched events without executing their listeners, then run assertions on the returned fake:

```go
func TestPlacingAnOrderDispatchesAnEvent(t *testing.T) {
    app := testing.NewApp(t)
    user, _ := models.Create(ctx, models.User{
        Name:     "Taylor",
        Email:    "taylor@example.com",
        Password: "password",
    })

    evs := testing.EventFake(app)

    app.Post("/orders").
        ActingAs(user).
        JSON(map[string]any{"total": 2500}).
        AssertCreated()

    evs.AssertDispatched(events.OrderPlaced{})

    evs.AssertDispatchedWhere(func(event events.OrderPlaced) bool {
        return event.Email == "taylor@example.com" && event.Total == 2500
    })

    evs.AssertDispatchedTimes(events.OrderPlaced{}, 1)
}
```

You may also call `AssertNotDispatched(T{})`, `AssertNotDispatchedWhere`, and `AssertNothingDispatched()`. To inspect recorded events directly, `events.Dispatched(OrderPlaced{})` returns them in dispatch order.

The fake stays active for the lifetime of its handle; dropping the handle restores normal event dispatch. Each test application maintains an isolated fake, so concurrent tests never see each other's events.

<a name="faking-selected-events"></a>
### Faking selected events

To fake only specific events while allowing all other events to run their listeners normally, chain `testing.Only(T{})` before exercising your application:

```go
evs := testing.EventFake(app,
    testing.Only(OrderPlaced{}),
    testing.Only(OrderCancelled{}),
)
```

To fake every event except specific ones, chain `testing.Except(T{})`, such as `testing.EventFake(app, testing.Except(OrderShipped{}))`.

<a name="testing-a-listener"></a>
### Testing a listener

To test a single listener in isolation without running other listeners for the same event, pass the listener and event instance to `app.listener`. The listener resolves its injected services normally, so [swapped fakes](testing.md#swapping-services) and helpers like the [mail fake](mail.md#testing) work as expected:

```go
func TestCustomersGetAReceipt(t *testing.T) {
    app := testing.NewApp(t)
    m := testing.MailFake(app)

    testing.RunListener(t, app, listeners.SendReceipt, events.OrderPlaced{
        OrderID: 42,
        Email:   "taylor@example.com",
        Total:   2500,
    })

    m.AssertSentWhere(func(email mail.Message) bool {
        return email.HasTo("taylor@example.com")
    })
}
```

`app.listener` returns any error produced by the listener. For a queued listener, `app.listener` pushes its job onto the queue; because tests use the `sync` queue connection even when a listener specifies a custom `connection`, the job executes before `app.listener` returns.

<a name="testing-queued-listeners"></a>
### Testing queued listeners

A queued listener pushes a `Queued<L>` job that dereferences to the event. To verify that dispatching an event queued the listener, use the [queue fake](queues.md#faking-the-queue):

```go
func TestPlacingAnOrderQueuesTheReceipt(t *testing.T) {
    app := testing.NewApp(t)
    user, _ := models.Create(ctx, models.User{
        Name:     "Taylor",
        Email:    "taylor@example.com",
        Password: "password",
    })

    q := testing.QueueFake(app)

    app.Post("/orders").
        ActingAs(user).
        JSON(map[string]any{"total": 2500}).
        AssertCreated()

    q.AssertPushedWhere(func(job queue.Job) bool {
        event := job.Data().(events.OrderPlaced)
        return event.Email == "taylor@example.com" && job.Queue() == "emails"
    })
}
```

Because `testing.EventFake(app)` prevents listeners from running at all, nothing reaches the queue when both are active. Use `testing.QueueFake(app)` on its own when testing queued listeners.

To test how a single job attempt behaves (such as a release or failure), run the queued listener job directly with [`app.job`](queues.md#testing-a-job):

```go
testing.RunJob(t, app, queue.NewQueued(listeners.SendReceipt, events.OrderPlaced{
    OrderID: 42,
    Email:   "taylor@example.com",
    Total:   2500,
})).AssertSucceeded()
```
