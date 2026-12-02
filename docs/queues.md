> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Queues

- [Introduction](#introduction)
    - [Connections and queues](#connections-and-queues)
- [Configuration](#configuration)
    - [Drivers](#drivers)
    - [The jobs table](#the-jobs-table)
    - [Redis](#redis)
    - [Amazon SQS](#amazon-sqs)
    - [Laravel Cloud](#laravel-cloud)
    - [Defining your own connections](#defining-your-own-connections)
- [Creating jobs](#creating-jobs)
    - [Models in jobs](#models-in-jobs)
    - [Job names](#job-names)
- [Dispatching jobs](#dispatching-jobs)
    - [Connections, queues, and delays](#connections-queues-and-delays)
    - [Database transactions](#database-transactions)
    - [Synchronous dispatching](#synchronous-dispatching)
    - [Dispatching jobs in bulk](#dispatching-jobs-in-bulk)
    - [Debounced jobs](#debounced-jobs)
- [Retries and timeouts](#job-options)
    - [Limiting errors](#limiting-errors)
- [Inside a job](#inside-a-job)
    - [Releasing, deleting, and failing](#releasing-deleting-and-failing)
    - [Handling failures](#handling-failures)
- [Job middleware](#job-middleware)
    - [Defining middleware](#defining-middleware)
    - [Assigning middleware to jobs](#assigning-middleware-to-jobs)
- [Job chains](#job-chains)
    - [Adding jobs to the chain](#adding-jobs-to-the-chain)
    - [Chain failures](#chain-failures)
- [Job batches](#job-batches)
    - [The batches tables](#the-batches-tables)
    - [Batch callbacks](#batch-callbacks)
    - [Chains and batches](#chains-and-batches)
    - [Adding jobs and cancelling batches](#adding-jobs-and-cancelling-batches)
    - [Inspecting batches](#inspecting-batches)
    - [Batch failures](#batch-failures)
    - [Pruning batches](#pruning-batches)
- [Running the worker](#running-the-worker)
    - [Worker options](#worker-options)
    - [Worker concurrency](#worker-concurrency)
    - [Running workers in production](#running-workers-in-production)
    - [Running workers on Laravel Cloud](#laravel-cloud-workers)
    - [Restarting workers](#restarting-workers)
    - [Pausing queues](#pausing-queues)
    - [Counting jobs](#counting-jobs)
- [Failed jobs](#failed-jobs)
- [Events](#events)
- [Writing a driver](#writing-a-driver)
- [Testing](#testing)
    - [Faking the queue](#faking-the-queue)
    - [Testing a job](#testing-a-job)
    - [Testing chains](#testing-chains)
    - [Testing batches](#testing-batches)

<a name="introduction"></a>
## Introduction

While building your web application, you may have work that takes too long to do while a user waits, such as transcoding an uploaded podcast or sending a batch of emails. Queues let you defer that work as a job, so your application responds right away while a separate queue worker process handles it in the background.

Laravel provides a unified queueing API across database, Redis, Amazon SQS, and Laravel Cloud managed queues. Each job is a struct with an asynchronous `handle` method that runs when a worker picks it up via `laravel queue:work`.

For lightweight work that does not need to survive a restart, [`context.Background()`](tasks.md#managed-background-work) runs in the current process without a queue. To queue an event listener, use [queued listeners](events.md#queued-listeners).

<a name="connections-and-queues"></a>
### Connections and queues

Before you dispatch a job, it's important to know the difference between connections and queues. A connection is a backend that keeps jobs, such as your database or a Redis server. A queue is a named list of jobs on a connection, and a connection may have any number of them.

When you dispatch a job without specifying a queue, it's pushed onto the connection's `default` queue. Using separate queues lets you prioritize work. For example, you may push urgent jobs onto a `high` queue and instruct your worker to process them first:

```shell
laravel queue:work --queue=high,default
```

<a name="configuration"></a>
## Configuration

By default, Laravel uses the `database` queue connection and stores queued jobs in a `jobs` table on your default database connection. You can choose a different connection or customize the defaults through your environment variables:

| Variable | Sets | Default |
| --- | --- | --- |
| `QUEUE_CONNECTION` | The default connection | `database` |
| `DB_QUEUE_CONNECTION`, `DB_QUEUE_TABLE`, `DB_QUEUE` | The `database` connection's database connection, table, and default queue | The default database connection, `jobs`, and `default` |
| `REDIS_QUEUE_CONNECTION`, `REDIS_QUEUE` | The `redis` connection's Redis connection and default queue | `default` and `default` |
| `DB_QUEUE_FAILED_CONNECTION`, `DB_QUEUE_FAILED_TABLE` | Where [failed jobs](#failed-jobs) are stored | The default database connection and `FailedJobs` |

The [Amazon SQS](#amazon-sqs) and [Laravel Cloud](#laravel-cloud) connections have their own environment variables.

<a name="drivers"></a>
### Drivers

Laravel includes several built-in queue drivers:

| Driver | Behavior |
| --- | --- |
| `database` | Stores jobs in a [table](#the-jobs-table) on one of your [database connections](database.md) |
| `redis` | Stores jobs in [Redis](#redis). Requires the `redis` feature |
| `sqs` | Pushes jobs to [Amazon SQS](#amazon-sqs) queues. Requires the `sqs` feature |
| `cloud` | Pushes jobs to [Laravel Cloud's managed queues](#laravel-cloud). Requires the `sqs` feature |
| `sync` | Runs each job immediately in the current process and returns any error from dispatch |
| `discard` | Discards dispatched jobs without running them |

The `sync` driver is useful during local development when you don't want to run a separate worker, and Laravel uses it by default in tests. To disable queued work entirely, set `QUEUE_CONNECTION=discard`.

<a name="the-jobs-table"></a>
### The jobs table

The `database` driver stores queued jobs in a `jobs` table and moves permanently [failed jobs](#failed-jobs) to a `FailedJobs` table so you can inspect and retry them later. New applications create both tables, along with the [job batch](#job-batches) tables, in their `create_jobs_table` migration, which holds only the `queue.Tables(tx)` macro:

```go
// database/migrations/0001_01_01_000002_create_jobs_table.go
func CreateJobsTable(ctx context.Context, tx db.Transaction) error {
    return queue.Tables(ctx, tx)
}
```

Run your migrations before dispatching jobs:

```shell
laravel migrate
```

If you customize `DB_QUEUE_TABLE` or `DB_QUEUE_FAILED_TABLE`, replace the macro with the migration it stands for and change the table names to match:

```go
// database/migrations/0001_01_01_000002_create_jobs_table.go
package migrations

import (
    "context"
    "github.com/deonthomasgy/laravel-go/framework/db"
    "github.com/deonthomasgy/laravel-go/framework/schema"
)

func Migrate(ctx context.Context, tx db.Transaction) error {
    err := schema.Create(ctx, tx, "jobs", func(table *schema.Blueprint) {
        table.ID()
        table.String("queue").Index()
        table.LongText("payload")
        table.Integer("attempts").Default(0)
        table.Timestamp("reserved_at").Nullable()
        table.Timestamp("available_at")
        table.Timestamp("created_at")
    })
    if err != nil { return err }

    err = schema.Create(ctx, tx, "failed_jobs", func(table *schema.Blueprint) {
        table.ID()
        table.String("job_id").Length(36).Unique()
        table.String("connection")
        table.String("queue")
        table.LongText("payload")
        table.LongText("error")
        table.Timestamp("failed_at")

        table.Index([]string{"connection", "queue", "failed_at"})
    })
    if err != nil { return err }

    err = schema.Create(ctx, tx, "job_batches", func(table *schema.Blueprint) {
        table.String("id").Length(36).Primary()
        table.String("name").Nullable()
        table.Integer("total_jobs")
        table.Integer("pending_jobs")
        table.Integer("failed_jobs")
        table.LongText("options")
        table.Timestamp("created_at")
        table.Timestamp("cancelled_at").Nullable()
        table.Timestamp("finished_at").Nullable()
    })
    if err != nil { return err }

    return schema.Create(ctx, tx, "job_batch_jobs", func(table *schema.Blueprint) {
        table.String("batch_id").Length(36)
        table.String("job_id").Length(36)
        table.String("status").Length(16)

        table.Primary([]string{"batch_id", "job_id"})
    })
}
```

Permanently failed jobs are written to `FailedJobs` regardless of which queue driver you use, except on [Laravel Cloud](#laravel-cloud), where managed queues store failed jobs in the Laravel Cloud dashboard so you can inspect, retry, or delete them there instead. If you prefer to discard failed jobs instead of storing them, set `queue.failed` to `queue.Discard` in [your queue configuration](#defining-your-own-connections):

```go
// config/queue.go
queue.Failed = queue.FailedJobsDiscard
```

<a name="redis"></a>
### Redis

To store queued jobs in Redis, enable Laravel's `redis` feature in `go.mod`, configure a [Redis connection](redis.md), and set `QUEUE_CONNECTION=redis`:

```toml
require github.com/deonthomasgy/laravel-go v0.1.0
```

Store queued jobs in a separate Redis database from your [cache](cache.md), since flushing the cache clears every key in that database. By default, the `default` Redis connection uses database 0 and the `cache` connection uses database 1. If your `REDIS_URL` specifies a database number, both connections share it, so you should configure a dedicated Redis connection for queues. Because Laravel does not prefix queue keys, separate applications should use their own Redis servers.

<a name="blocking"></a>
#### Blocking

By default, an idle worker sleeps for `--sleep` seconds before polling for new jobs. With `BlockFor`, the worker instead blocks on Redis for up to that duration and claims a job the moment one is pushed. Configure `BlockFor` in [your queue configuration](#defining-your-own-connections):

```go
cfg.AddConnection("redis", queue.RedisConfig{
    URL:      env.Get("REDIS_URL"),
    BlockFor: 5 * time.Second,
})
```

`BlockFor` is not supported on a Redis Cluster.

<a name="amazon-sqs"></a>
### Amazon SQS

To use [Amazon SQS](https://aws.amazon.com/sqs/) for your queues, enable Laravel's `sqs` feature in `go.mod` and set `QUEUE_CONNECTION=sqs`:

```toml
require github.com/deonthomasgy/laravel-go v0.1.0
```

You can configure the `sqs` connection using these environment variables:

| Variable | Description | Default |
| --- | --- | --- |
| `AWS_DEFAULT_REGION` | The AWS region | The region resolved by the AWS SDK, such as `AWS_REGION` |
| `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `AWS_SESSION_TOKEN` | AWS credentials | Credentials resolved by the AWS SDK, such as a container's IAM role |
| `SQS_PREFIX` | Base URL for your queues, such as `https://sqs.us-east-1.amazonaws.com/123456789012` | Look up each queue's URL by name |
| `SQS_SUFFIX` | Suffix appended to every queue name, such as `-production` | None |
| `SQS_QUEUE` | The connection's default queue | `default` |
| `AWS_ENDPOINT_URL_SQS` | Custom SQS endpoint, such as a local emulator | AWS's endpoint for the region |
| `SQS_OVERFLOW_ENABLED`, `SQS_OVERFLOW_STORE` | Stores payloads that exceed SQS limits in a cache store | Off, using the default cache store |

Each queue name maps directly to an SQS queue. With the prefix and suffix above, the `emails` queue resolves to `https://sqs.us-east-1.amazonaws.com/123456789012/emails-production`. Because Laravel does not create SQS queues automatically, create them in AWS first. To enable long polling so idle workers wait for new jobs efficiently, configure each queue's receive message wait time in AWS up to 20 seconds.

You may dispatch jobs with delays longer than SQS's 15-minute limit; Laravel holds them until they are due. Because failed jobs from SQS are written to the [`FailedJobs` table](#the-jobs-table), the `sqs` driver requires a database feature unless you discard failed jobs.

<a name="fifo-queues"></a>
#### FIFO queues

Any queue name ending in `.fifo` is treated as an SQS FIFO queue, processing jobs within each message group one at a time in dispatch order. When `SQS_SUFFIX` is set, Laravel inserts it before `.fifo`, so `orders.fifo` becomes `orders-production.fifo`. Use `OnGroup` to assign a message group; jobs dispatched without one share a single group:

```go
func Ship(request *httpx.Request) *httpx.Response {
    orderID := request.Params["order_id"]
    order, err := models.OrderOrFail(request.Context(), orderID)
    if err != nil { return httpx.JSONError(err, 500) }

    err = queue.Dispatch(request.Context(), ShipOrder{OrderID: order.ID}).
        OnQueue("orders.fifo").
        OnGroup(fmt.Sprintf("customer-%d", order.CustomerID))

    if err != nil { return httpx.JSONError(err, 500) }

    return httpx.Redirect("back")
}
```

SQS FIFO queues drop any job whose deduplication ID matches another job dispatched within the last five minutes. By default, Laravel generates a unique ID for each dispatch so duplicate dispatches run separately. To deduplicate jobs instead, pass your own `DeduplicationID`:

```go
queue.Dispatch(ctx, ShipOrder{OrderID: orderID}).
    OnQueue("orders.fifo").
    DeduplicationID(fmt.Sprintf("ship-order-%d", orderID))
```

SQS FIFO queues do not support per-message delays, so dispatch delayed jobs to a standard queue.

<a name="large-payloads"></a>
#### Large payloads

SQS messages are limited to 1 MiB, and dispatching a larger job returns an error. To support larger payloads, set `SQS_OVERFLOW_ENABLED=true`. Oversized payloads are then stored in your [cache](cache.md) store while the SQS message carries only the cache key. Set `SQS_OVERFLOW_STORE` to choose a specific store, or omit it to use your default store. Make sure you use a shared cache store such as `database` or `redis` so all workers can read the payload.

<a name="laravel-cloud"></a>
### Laravel Cloud

On [Laravel Cloud](https://cloud.laravel.com), managed queues provide fully managed, auto-scaling queue infrastructure with zero AWS setup. Because managed queues scale automatically to absorb sudden bursts of jobs, you don't need to provision SQS queues, manage IAM credentials, or size queue servers yourself. Applications with managed queues receive a preconfigured `cloud` connection automatically; enable the `sqs` feature and set `QUEUE_CONNECTION=cloud` to use it as your default connection.

Managed queues are backed by SQS, so they support all [`sqs` driver](#amazon-sqs) features, including [FIFO queues](#fifo-queues) and [large payloads](#large-payloads). You can enable payload overflow from Laravel Cloud's queue settings or with `CLOUD_QUEUE_OVERFLOW_ENABLED` and `CLOUD_QUEUE_OVERFLOW_STORE`. The Laravel Cloud dashboard tracks each job's progress and stores permanently failed jobs instead of writing them to your `FailedJobs` table, allowing you to inspect, retry, or delete failed jobs directly from the dashboard.

<a name="defining-your-own-connections"></a>
### Defining your own connections

When you need an additional connection, such as a `reports` connection that stores its jobs in a `report_jobs` table on the `reporting` database connection, create a `config/queue.go` [configuration file](configuration.md#config-files). Start from `queue.FromEnv` to inherit the default connections and add your own. Multiple connections may share the same driver with different settings:

```go
// config/queue.go
func Queue(env *config.Env) queue.Config {
    cfg := queue.FromEnv(env)

    cfg.AddConnection("reports", queue.DatabaseConfig{
        Connection: "reporting",
        Table:      "report_jobs",
        Queue:      "reports",
    })

    return cfg
}
```

Then add the file to `config/config.go`:

```go
// src/config/config.go
import "github.com/deonthomasgy/laravel-go/app/config/queue"
```

You may then dispatch jobs to the connection by name, as [Connections, queues, and delays](#connections-queues-and-delays) shows.

<a name="creating-jobs"></a>
## Creating jobs

A job is a struct that implements `Queueable`, paired with a `queue.Job` implementation containing its `handle` method. You can place jobs in any module, such as `src/jobs/`; Laravel discovers them automatically, so there is nothing to register.

For example, consider a podcast publishing application that processes each uploaded episode before publishing it. This job receives a podcast's ID and loads the `Podcast` model when it runs:

```go
// src/jobs/process_podcast.go
package jobs

import (
	"context"

	"github.com/deonthomasgy/laravel-go/app/models"
	"github.com/deonthomasgy/laravel-go/framework/queue"
)

type ProcessPodcast struct {
	PodcastID int64
}

func (j ProcessPodcast) Handle(ctx context.Context) error {
	// Process j.Podcast...
	return nil
}
```

Because queued jobs are serialized until a worker executes them, a job should carry plain data or [models](#models-in-jobs) rather than database connections or open file handles.

`handle` consumes `self` and returns `()` or `error`. Alongside `self`, it may accept [services](container.md) via `Inject<T>`, [config sections](configuration.md#your-own-config-sections) via `Section<T>`, and the current [`&Attempt`](#inside-a-job) in any order:

```go
type ProcessPodcast struct {
    PodcastID int64
}

func (j ProcessPodcast) Handle(ctx context.Context, processor *services.AudioProcessor) error {
    podcast, err := models.PodcastOrFail(ctx, j.PodcastID)
    if err != nil { return err }

    return processor.Process(ctx, podcast)
}
```

Each job executes in a fresh [application context](context.md), so helpers like `config`, `resolve`, URL generation, and `once` all work, though there is no HTTP request or session. Laravel propagates any [context values](context.md#adding-to-the-context) present at dispatch time, such as the active tenant, into the job's execution context.

<a name="models-in-jobs"></a>
### Models in jobs

Instead of storing an ID and loading the record yourself, a job may store models directly as fields. When dispatched, Laravel serializes only each model's primary key. Before `handle` runs, the worker reloads the model from the database so your job always works with fresh data:

```go
// src/jobs/process_podcast.go
package jobs

import (
	"context"

	"github.com/deonthomasgy/laravel-go/app/models"
)

type ProcessPodcast struct {
	Podcast models.Podcast
}

func (j ProcessPodcast) Handle(ctx context.Context) error {
	// Process j.Podcast...
	return nil
}
```

Pass the model directly when dispatching, as in `queue.Dispatch(ctx, ProcessPodcast{Podcast: podcast})`. `*models.Podcast` and `[]models.Podcast` fields also store keys and reload the models when the job runs. Relationships are not serialized, so load any relationships `handle` needs, such as `j.Podcast.Load(ctx, "Episodes")`.

If a model's row no longer exists when the job runs, the worker deletes the job without running it. For example, there's no reason to process a podcast that its author has since deleted, and retrying the job couldn't bring the record back anyway. The worker logs each job it deletes this way at the `info` level, naming the missing model and its keys, and the [`JobProcessed`](#events) event for the job reports the `MissingModels` outcome. For a `[]models.Podcast` field, the worker leaves out the deleted records and runs the job with the remaining models.

When the deleted job is part of a [chain](#job-chains), the rest of the chain doesn't run, and the [chain's `catch` callback](#chain-failures) isn't called, since no job failed. In a [batch](#job-batches), the job and the rest of its chain count as skipped, so the batch can still finish and run its `then` callbacks.

If a deleted record means something went wrong, such as a payment job whose invoice should never disappear, or a chain that must undo its earlier steps in `catch`, add `FailWhenMissingModels` to fail the job permanently with a `MissingModels` error instead:

```go
func (j ChargeInvoice) FailWhenMissingModels() bool {
    return true
}
```

Even when using `FailWhenMissingModels`, the failed job's `failed` hook does not run, since the worker can't load the job's models to pass to it.

<a name="job-names"></a>
### Job names

Laravel records each job's name in the queue payload and resolves the job type by that name when a worker executes it. By default, the name is the type's module path, such as `jobs.ProcessPodcast`. If you rename or move the struct, jobs already sitting on the queue will fail to resolve. To keep a job's identifier stable across refactors, assign an explicit name:

```go
func (j ProcessPodcast) Name() string {
    return "podcasts.process"
}
```

Jobs already on the queue retain the fields they were serialized with. When adding a new field, annotate it with `json:",omitempty"` so previously queued jobs still deserialize. When renaming a field, preserve the previous name with `json:"value"`:

```go
type TranscribeEpisode struct {
    EpisodeID         int64 `json:"podcast_id"`
    IncludeTimestamps bool  `json:"include_timestamps,omitempty"`
}
```

If you add a new model field to a job struct, wrap it in `*T` or `[]T` when using `json:",omitempty"`, since models themselves do not have a default value.

<a name="dispatching-jobs"></a>
## Dispatching jobs

Once you've defined a job, dispatch it by calling the `dispatch` method generated by `queue.Job` and awaiting it. By default, awaiting pushes the job onto your default queue connection. This handler creates a podcast and queues it for background processing:

```go
type NewPodcast struct {
    Title string `validate:"required,max=255"`
}

func Store(request *httpx.Request) *httpx.Response {
    var form NewPodcast
    if err := request.Validate(&form); err != nil { return httpx.JSONError(err, 422) }

    podcast, err := db.Create(request.Context(), &models.Podcast{Title: form.Title})
    if err != nil { return httpx.JSONError(err, 500) }

    queue.Dispatch(request.Context(), ProcessPodcast{Podcast: *podcast})

    return httpx.Redirect("/podcasts")
}
```

Awaiting `dispatch` returns the job's `JobId`, matching the ID exposed by `attempt.id()` and the [failed jobs](#failed-jobs) commands. You may dispatch jobs from route handlers, console commands, scheduled tasks, event listeners, or other jobs.

<a name="connections-queues-and-delays"></a>
### Connections, queues, and delays

Before awaiting a dispatch, you can specify a connection, choose a queue, or delay when the job becomes available:

```go
queue.Dispatch(ctx, ProcessPodcast{Podcast: podcast}).
    OnConnection("redis").
    OnQueue("podcasts").
    Delay(10 * time.Minute)
```

`delay` accepts a duration span, a `Timestamp`, or a `ZonedDateTime`. The `sync` connection ignores delays and runs the job immediately.

To route every dispatch of a job to a specific queue by default, set the [`queue` option](#job-options) on the job itself, such as `func (j ProcessPodcast) Queue() string { return "podcasts" }`. Calling `OnQueue` at dispatch time overrides that default.

<a name="database-transactions"></a>
### Database transactions

When you dispatch a job inside a [database transaction](database.md#transactions), Laravel waits until the transaction commits before pushing the job onto the queue, and discards it if the transaction rolls back. This ensures a worker never attempts to process a job before its database records are visible:

```go
db.Transaction(ctx, func(tx db.Transaction) error {
    podcast, err := db.Create(ctx, &models.Podcast{Title: form.Title})
    if err != nil { return err }

    return queue.Dispatch(ctx, ProcessPodcast{Podcast: *podcast})
})
```

Inside the transaction, `dispatch` returns the `JobId` immediately and pushes the job once the transaction commits. If pushing to the queue fails after commit, `db.Transaction` returns that error while the database changes remain committed, as described in [after-commit work](database.md#after-commit-work-from-business-logic). In that case, retry dispatching the job rather than rerunning the transaction.

[Events](events.md#database-transactions) dispatched inside a transaction also wait until the transaction commits before running.

<a name="synchronous-dispatching"></a>
### Synchronous dispatching

If you want to execute a job immediately within the current process instead of pushing it to a queue, call `DispatchSync`:

```go
queue.DispatchSync(ctx, ProcessPodcast{Podcast: podcast})
```

The job runs through its normal lifecycle, and `DispatchSync` returns any error produced by `handle`. Unlike `dispatch`, it executes immediately even inside an open database transaction, so the job sees uncommitted writes from that transaction.

<a name="dispatching-jobs-in-bulk"></a>
### Dispatching jobs in bulk

To enqueue many jobs at once, pass them to `queue.Bulk`. Laravel sends them in as few backend requests as possible rather than pushing each job individually:

```go
import "context"

func Example(ctx context.Context) any {
subscriberIDs, err := models.SubscriberQuery().
    Where("podcast_id", podcast.ID).
    PluckInt64("id")
if err != nil { return err }

var jobs []queue.Job
for _, id := range subscriberIDs {
    jobs = append(jobs, NotifySubscriber{
        PodcastID: podcast.ID,
        SubscriberID: id,
    })
}

queue.Bulk(ctx, jobs).OnQueue("notifications")

return nil
}
```

`queue.Bulk` accepts a single job, an iterator of jobs of the same type, or a tuple of jobs of different types, returning their `JobId`s in order. If pushing fails partway through, earlier jobs in the batch may already be queued. When you need to track a group of jobs together or run callbacks once they complete, use a [job batch](#job-batches) instead.

<a name="debounced-jobs"></a>
### Debounced jobs

When a job may be dispatched repeatedly in quick succession, you may only want the latest dispatch to execute. For example, if a post is edited three times in a few seconds, its search index only needs to be updated once. Configure `DebounceFor` on `queue.Job` and implement `DebounceID` to group dispatches that should supersede each other:

```go
type UpdateSearchIndex struct {
    PostID int64
}

func (j UpdateSearchIndex) DebounceFor() time.Duration { return 30 * time.Second }

func (j UpdateSearchIndex) DebounceID() any { return j.PostID }

func (j UpdateSearchIndex) Handle(ctx context.Context) error {
    // Update the post's search index...
    return nil
}
```

Each dispatch waits 30 seconds before becoming eligible to run. When its turn arrives, the worker discards it if a newer dispatch for the same post is still pending. `DebounceID` may return any type implementing `fmt.Stringer`; omitting it causes every dispatch of that job type to supersede earlier ones.

If edits arrive continuously, each dispatch would reset the window indefinitely. To cap the total delay, set `MaxWait`. Once the oldest pending dispatch reaches that age, the next dispatch runs immediately:

```go
func (j UpdateSearchIndex) MaxWait() time.Duration { return 2 * time.Minute }
```

Laravel tracks debounce state in your default [cache](cache.md) store, so make sure you use a shared store such as `database` or `redis`. Because the `sync` connection executes jobs immediately, it does not debounce dispatches.

<a name="job-options"></a>
## Retries and timeouts

By default, a job that returns an error or panics is attempted once and not retried. You can configure retries, backoff delays, and execution timeouts on `queue.Job`:

```go
func (j ProcessPodcast) Queue() string { return "podcasts" }
func (j ProcessPodcast) Tries() int { return 3 }
func (j ProcessPodcast) Backoff() []time.Duration { return []time.Duration{10 * time.Second, 1 * time.Minute} }
func (j ProcessPodcast) Timeout() time.Duration { return 2 * time.Minute }
```

With these options, a failing job waits 10 seconds before its second attempt and one minute before its third before failing permanently. When `backoff` is a list, each entry sets the wait before the corresponding retry, and the final duration repeats for any subsequent retries.

| Option | Description | Default |
| --- | --- | --- |
| `queue = "podcasts"` | Default queue when `OnQueue` is not specified at dispatch | The connection's default queue |
| `tries = 3` | Maximum number of attempts, including releases | `1` |
| `backoff = 30.seconds()` | Wait before retrying, or a list such as `[10.seconds(), 1.minutes()]` | No delay |
| `timeout = 2.minutes()` | Maximum duration for a single attempt | 60 seconds |
| `RetryFor(1 * time.Hour)` | Time window after dispatch during which the job may be retried, replacing `tries` | No limit |
| `MaxErrors(3)` | Maximum failed attempts before [stopping retries](#limiting-errors) | Governed by `tries` |
| `DebounceFor`, `MaxWait` | Deduplication window for [debounced jobs](#debounced-jobs) | Not debounced |
| `name = "podcasts.process"` | Stable [job name](#job-names) stored in the queue payload | The type's path |
| `FailWhenMissingModels` | Fails the job when [a model row is missing](#models-in-jobs) | Deletes the job |

Job options are attached to the job type, so updating them applies to jobs already sitting on the queue once you deploy the new code.

When a job exceeds its `timeout`, the worker cancels it at its next `` point and fails the attempt with a `JobTimedOut` error. Because Go futures can only be cancelled at `` points, move CPU-bound or blocking work into [`go func()`](tasks.md#blocking-work).

When an attempt fails and the job will be retried, the worker logs the error as a warning. Once a job fails permanently, the worker records it in the [failed jobs table](#failed-jobs), invokes its [`failed` hook](#handling-failures), and reports the error through your [error handler](errors.md#reporting-errors). A job with a `RetryFor` fails permanently as soon as its window would end before its next attempt, and the failed job keeps that attempt's error.

<a name="limiting-errors"></a>
### Limiting errors

A job that [releases itself](#releasing-deleting-and-failing) repeatedly, such as one waiting on an external rate limit, may need many attempts while still failing quickly if unexpected errors occur. Pair `RetryFor` with `MaxErrors` so the job can keep releasing within the time window while failing permanently after a set number of errors:

```go
func (j SyncContacts) RetryFor() time.Duration { return 1 * time.Hour }
func (j SyncContacts) MaxErrors() int { return 3 }
```

Workers track error counts in your default [cache](cache.md) store, so use a shared store such as `database` or `redis`.

<a name="inside-a-job"></a>
## Inside a job

A job's `handle` method may accept an `&Attempt` to inspect the current execution. `number()` returns the 1-based attempt count, and `id()` returns the job's `JobId`:

```go
func (j ProcessPodcast) Handle(ctx context.Context, attempt *queue.Attempt) error {
    logger.Info("processing podcast", "id", attempt.ID(), "run", attempt.Number())
    // ...
    return nil
}
```

You can also inspect the current job's metadata with `name()`, `connection()`, and `queue()`.

<a name="releasing-deleting-and-failing"></a>
### Releasing, deleting, and failing

`Attempt` also lets a job control its own lifecycle. For example, this job deletes itself if its podcast was archived, and releases itself back onto the queue if the audio upload is still in progress:

```go
func (j ProcessPodcast) RetryFor() time.Duration { return 1 * time.Hour }

func (j ProcessPodcast) Handle(ctx context.Context, attempt *queue.Attempt) error {
    if j.Podcast.Archived {
        attempt.Delete()
        return nil
    }

    if !j.Podcast.Uploaded {
        attempt.Release(30 * time.Second)
        return nil
    }

    // Process the uploaded podcast...
    return nil
}
```

- `release(delay)` pushes the job back onto its queue to run again after the given delay. Releases count toward `tries`, so jobs that release frequently should use `RetryFor` instead, as shown in [Limiting errors](#limiting-errors).
- `delete()` removes the job from the queue without retrying it.
- `fail(error)` fails the job permanently without further retries.

These instructions take effect when `handle` returns `Ok(())`. If `handle` returns an error, the attempt fails even if you called `release`. The one exception is a [rate limit](rate-limiting.md#outside-a-request) error: returning `TooManyAttempts` automatically releases the job back onto the queue until the rate limit allows it to run.

<a name="handling-failures"></a>
### Handling failures

When a job fails permanently, you may want to notify the user or clean up partial work. Add an asynchronous `failed` method alongside `handle` that accepts `error` along with any of the same injected arguments `handle` accepts:

```go
func (j ProcessPodcast) Tries() int { return 3 }

func (j ProcessPodcast) Handle(ctx context.Context) error {
    // Process the uploaded podcast...
    return nil
}

func (j ProcessPodcast) Failed(ctx context.Context, err error) error {
    podcast := j.Podcast
    return db.Update(ctx, &podcast, map[string]any{"failure": err.Error()})
}
```

`failed` receives a fresh instance deserialized from the stored payload, with any model fields reloaded, so in-memory mutations made during `handle` are not carried over.

<a name="job-middleware"></a>
## Job middleware

When multiple jobs share the same guard or rate-limiting logic, such as staying within a mail provider's sending limit or skipping unverified users, extract it into job middleware instead of repeating it in every `handle` method. To stop a job from overlapping with itself, build a middleware around a [cache lock](cache.md#atomic-locks).

<a name="defining-middleware"></a>
### Defining middleware

Job middleware is an asynchronous function registered with `queue.Middleware` from `framework/queue`. It receives `next` representing the remainder of the pipeline and returns `error`. For example, this middleware [rate limits](rate-limiting.md#outside-a-request) mail jobs to 14 per second across all workers, releasing any job over the limit back onto the queue until capacity is available:

```go
func MailRateLimit(next routing.Handler) routing.Handler {
    return func(request *httpx.Request) *httpx.Response {
        if err := ratelimit.Attempt(request.Context(), "mail", ratelimit.PerSecond(14)); err != nil {
            return httpx.JSONError(err, 429)
        }
        return next(request)
    }
}
```

`next(ctx, job)` executes the rest of the pipeline and returns its result, allowing your job middleware to run code before and after `handle`, or skip it altogether. Before `next`, a middleware function may accept any injected parameters that `handle` accepts, including `&Attempt` to release, delete, or fail the job.

To pass data from the job into a middleware function, such as a user ID, declare those parameters after `next`. Parameters before `next` are injected by Laravel, while parameters after `next` become arguments you pass when [assigning the middleware to a job](#assigning-middleware-to-jobs), such as `SkipUnverifiedUsers(j.UserID)`. For example, this middleware deletes the job when the user has not verified their email address:

```go
func SkipUnverifiedUsers(userID int64) queue.Middleware {
    return func(ctx context.Context, job queue.Job, next func() error) error {
        user, err := models.User.Find(ctx, userID)
        if err != nil || user == nil || user.EmailVerifiedAt == nil {
            queue.CurrentAttempt(ctx).Delete()
            return nil
        }
        return next()
    }
}
```

Middleware can also intercept errors returned by the job. For example, this middleware releases the job back onto the queue when `handle` fails rather than failing the attempt:

```go
func ReleaseOnError(ctx context.Context, job queue.Job, next func() error) error {
    if err := next(); err != nil {
        logger.Warn("releasing the job after an error", "error", err)
        queue.CurrentAttempt(ctx).Release(1 * time.Minute)
    }
    return nil
}
```

<a name="assigning-middleware-to-jobs"></a>
### Assigning middleware to jobs

To attach middleware to a job, add a `middleware` method to its `queue.Job` implementation taking `j` and returning a single middleware or a tuple of them. Pass any job-specific parameters in order:

```go
func (j SendNewsletter) Middleware() []queue.Middleware {
    return []queue.Middleware{
        SkipUnverifiedUsers(j.UserID),
        MailRateLimit,
    }
}
```

Job middleware executes in the order listed, so here `SkipUnverifiedUsers` runs first, wrapping `MailRateLimit`, which wraps `handle`.

To apply a middleware only when a condition is met, wrap it in an `*T`; Laravel skips any `nil` entries:

```go
func (j SendNewsletter) Middleware() []queue.Middleware {
    m := []queue.Middleware{SkipUnverifiedUsers(j.UserID)}
    if j.RetryErrors {
        m = append(m, ReleaseOnError)
    }
    return m
}
```

To share a set of middleware across multiple jobs, return a `MiddlewareGroup` from a helper function and return it from each job's `middleware` method:

```go
func MailGroup() []queue.Middleware {
    return []queue.Middleware{MailRateLimit, ReleaseOnError}
}

func (j SendNewsletter) Middleware() []queue.Middleware {
    return MailGroup()
}
```

A job's [`timeout`](#job-options) applies to its middleware and `handle` method together. Middleware runs wherever the job executes, including on the `sync` connection and in [test attempts](#testing-a-job).

<a name="job-chains"></a>
## Job chains

Job chaining lets you specify a sequence of jobs that run one after another. Each job is dispatched only after the previous job succeeds; if any job fails, the remaining jobs in the chain will not run. Pass the jobs to `queue.Chain` as a tuple and await it:

```go
func Publish(request *httpx.Request, podcast models.Podcast) *httpx.Response {
    queue.Chain(request.Context(), []queue.Job{
        ProcessPodcast{Podcast: podcast},
        OptimizePodcast{PodcastID: podcast.ID},
        ReleasePodcast{PodcastID: podcast.ID},
    })
    return httpx.Redirect("back")
}
```

`queue.Chain` also accepts a single job or an iterator of jobs of the same type, and you can append more jobs with `then` when constructing a chain dynamically:

```go
chain := queue.Chain(ctx, ProcessPodcast{Podcast: podcast})
if !podcast.Transcribed {
    chain = chain.Then(TranscribePodcast{PodcastID: podcast.ID})
}
chain.Then(ReleasePodcast{PodcastID: podcast.ID})
```

Each job retains its configured [options](#job-options), so it is retried on its own before the chain continues. A job that [releases itself](#releasing-deleting-and-failing) pauses the chain until it succeeds, while a job that deletes itself lets the chain continue. A job deleted because [a model's row is gone](#models-in-jobs) ends the chain without running subsequent jobs.

By default, each job in the chain uses its own connection and queue. To send every job in the chain to the same connection or queue, call `OnConnection` and `OnQueue`. Calling `delay` delays the first job in the chain:

```go
queue.Chain(ctx, []queue.Job{
    ProcessPodcast{Podcast: podcast},
    OptimizePodcast{PodcastID: podcast.ID},
}).
OnConnection("redis").
OnQueue("podcasts")
```

> [!NOTE]
> Design each job in a chain to be idempotent. If a job succeeds but the worker fails to enqueue the next job in the chain, the worker will retry the completed job.

<a name="adding-jobs-to-the-chain"></a>
### Adding jobs to the chain

A running job can add more jobs to its active chain through [`&Attempt`](#inside-a-job). `PrependToChain` inserts one or more jobs to run immediately next, while `AppendToChain` adds them to the end of the chain:

```go
func (j ProcessPodcast) Handle(ctx context.Context, attempt *queue.Attempt) error {
    // ...
    attempt.PrependToChain(TranscribePodcast{PodcastID: j.Podcast.ID})

    attempt.AppendToChain([]queue.Job{
        NotifyHosts{PodcastID: j.Podcast.ID},
        UpdatePodcastFeed{PodcastID: j.Podcast.ID},
    })
    return nil
}
```

Both methods accept a single job, a tuple of jobs of different types, or an iterator of jobs of the same type. When you pass multiple jobs to `PrependToChain`, they run in the order listed before any remaining jobs in the chain. Added jobs are only enqueued if the current job succeeds or deletes itself. If the current job wasn't part of a chain, adding jobs starts a new chain.

<a name="chain-failures"></a>
### Chain failures

When a job in a chain fails permanently, the remaining jobs do not run. To react to a chain failure, register a callback with `catch`:

```go
queue.Chain(ctx, []queue.Job{
    ProcessPodcast{Podcast: podcast},
    OptimizePodcast{PodcastID: podcast.ID},
}).Catch(PodcastFailed{PodcastID: podcast.ID})
```

Like a job, a callback is a struct implementing `Queueable` so Laravel can store it alongside the chain. Annotate its method set with `queue.Callback` and implement an asynchronous `catch` method that receives the failing error:

```go
type PodcastFailed struct {
    PodcastID int64
}

func (c PodcastFailed) Catch(ctx context.Context, err error) error {
    podcast, _ := models.PodcastOrFail(ctx, c.PodcastID)
    return db.Update(ctx, podcast, map[string]any{"failure": err.Error()})
}
```

The worker invokes `catch` immediately, before running the failed job's [`failed` hook](#handling-failures). Because callbacks run inline rather than as queued jobs, they are not retried; any error they return is reported to your error handler. If one of a callback's model rows has been deleted, the worker skips the callback, unless you add `FailWhenMissingModels` to its `queue.Callback` attribute to report a `MissingModels` error instead. For long-running or retryable cleanup, dispatch a job from the callback instead.

If you later [retry the failed job](#failed-jobs) and it succeeds, the chain resumes with the remaining jobs.

<a name="job-batches"></a>
## Job batches

Laravel's job batching lets you execute a group of jobs in parallel and then run callbacks once the entire batch has completed. For example, if a user uploads a CSV file of 300 contacts, you can split the import into three jobs of 100 rows each, process them concurrently across your workers, and mark the import complete once all three finish.

Pass the jobs to `queue.Batch` and await it. Here, `ImportCsv` is a job that imports a slice of rows:

```go
func Start(request *httpx.Request) *httpx.Response {
    importID := request.Params["import_id"]
    batchID, _ := queue.Batch(request.Context(), []queue.Job{
        ImportCsv{ImportID: importID, Rows: "1..100"},
        ImportCsv{ImportID: importID, Rows: "101..200"},
        ImportCsv{ImportID: importID, Rows: "201..300"},
    }).
    Name("Import CSV").
    Then(ImportFinished{ImportID: importID}).
    Catch(ImportFinished{ImportID: importID})

    return httpx.Redirect(fmt.Sprintf("/imports/%d/batches/%s", importID, batchID))
}
```

`queue.Batch` accepts an iterator of jobs of the same type or a tuple of jobs of different types. Awaiting dispatches every job and returns the batch's `BatchId`, which you can use to [inspect its progress](#inspecting-batches). Jobs in a batch may finish in any order. Call `OnConnection` and `OnQueue` to route every job in the batch to a specific connection and queue.

<a name="the-batches-tables"></a>
### The batches tables

Laravel tracks batch progress in two database tables, `job_batches` and `job_batch_jobs`. Your application's `create_jobs_table` migration creates them alongside the [jobs table](#the-jobs-table), so run your migrations before dispatching your first batch.

Batch records are stored on your default database connection regardless of which queue driver runs the jobs.

<a name="batch-callbacks"></a>
### Batch callbacks

You can register [callbacks](#chain-failures) for three points in a batch's lifecycle. The worker invokes the matching method on your callback:

| Method | Invoked when | Optional arguments |
| --- | --- | --- |
| `then` | Every job in the batch succeeds | `&Batch` |
| `catch` | The first job in the batch fails permanently | `&Batch` and `error` |
| `finally` | Every job has finished, whether it succeeded, failed, or was skipped | `&Batch` |

For example, this callback marks the `Import` model complete or records the failure reason:

```go
type ImportFinished struct {
	ImportID int64
}

func (c ImportFinished) Then(ctx context.Context) error {
	imported, _ := models.ImportOrFail(ctx, c.ImportID)
	return db.Update(ctx, imported, map[string]any{"completed": true})
}

func (c ImportFinished) Catch(ctx context.Context, err error) error {
	imported, _ := models.ImportOrFail(ctx, c.ImportID)
	return db.Update(ctx, imported, map[string]any{"failure": err.Error()})
}
```

The `&Batch` parameter reflects the batch's state at the moment the callback runs. You may call `then`, `catch`, and `finally` multiple times to register additional callbacks.

For a single-purpose callback, you can annotate an asynchronous function with `queue.Callback` instead. Owned parameters such as `importID` are stored with the batch, while framework parameters such as `&Batch` are injected when it runs:

```go
func LogImport(ctx context.Context, importID int64, batch *queue.Batch) {
	log.Info("import finished",
		"import_id", importID,
		"jobs", batch.TotalJobs(),
		"failed", batch.FailedJobs())
}

func Example(ctx context.Context, jobs []queue.Job, importID int64) {
	queue.Batch(ctx, jobs).Finally(func(ctx context.Context, b *queue.Batch) {
		LogImport(ctx, importID, b)
	})
}
```

<a name="chains-and-batches"></a>
### Chains and batches

A batch may contain [job chains](#job-chains). Each chain runs its jobs sequentially while running in parallel with the other items in the batch:

```go
queue.Batch(ctx, []queue.Job{
    queue.Chain(ctx, ReleasePodcast{PodcastID: 1}).Then(SendReleaseNotification{PodcastID: 1}),
    queue.Chain(ctx, ReleasePodcast{PodcastID: 2}).Then(SendReleaseNotification{PodcastID: 2}),
}).Then(ReleaseFinished{})
```

A batch can also be a step inside a chain. The chain advances once every job in the batch finishes:

```go
queue.Chain(ctx, FlushPodcastCache{}).
    Then(queue.Batch(ctx, []queue.Job{ReleasePodcast{PodcastID: 1}, ReleasePodcast{PodcastID: 2}})).
    Then(queue.Batch(ctx, []queue.Job{SendReleaseNotification{PodcastID: 1}, SendReleaseNotification{PodcastID: 2}}))
```

If the batch is cancelled, such as when one of its jobs fails, the outer chain stops as well.

<a name="adding-jobs-and-cancelling-batches"></a>
### Adding jobs and cancelling batches

A job inside a batch can dynamically add more jobs to its batch through [`&Attempt`](#inside-a-job). For a large import, your handler can dispatch a single starter job that splits the file in the background rather than building thousands of jobs during the HTTP request:

```go
type SplitImport struct {
	ImportID int64
}

func (j SplitImport) Handle(ctx context.Context, attempt *queue.Attempt) error {
	imported, _ := models.ImportOrFail(ctx, j.ImportID)

	var jobs []queue.Job
	for i := 0; i < imported.TotalRows; i += 100 {
		jobs = append(jobs, ImportCsv{ImportID: imported.ID, Rows: fmt.Sprintf("%d..%d", i+1, i+100)})
	}

	attempt.AddToBatch(jobs)
	return nil
}
```

The batch remains open until all added jobs finish as well. To cancel the batch from within a job, call `attempt.CancelBatch()`; workers skip any remaining pending jobs, and the batch's `then` callbacks will not run. Outside a job, cancel a batch with `queue.CancelBatch(ctx, batchID)`.

<a name="inspecting-batches"></a>
### Inspecting batches

Use `queue.FindBatch` to look up a batch by ID and report its progress. It returns `nil` if no matching batch exists:

```go
func Show(request *httpx.Request) *httpx.Response {
    batchID := request.Params["batch_id"]
    batch, err := queue.FindBatch(request.Context(), batchID)
    if err != nil { return httpx.Redirect("404") }

    return httpx.JSON(batch)
}
```

`Batch` implements `json.Marshaler`, so you can return it directly as JSON. It provides `progress` as a percentage from 0 to 100, along with `TotalJobs`, `PendingJobs`, `FailedJobs`, `IsFinished`, and `IsCancelled`.

<a name="batch-failures"></a>
### Batch failures

By default, when any job in a batch fails permanently, Laravel cancels the batch, invokes its `catch` callbacks, and skips the remaining jobs. To keep processing remaining jobs even if some fail, call `AllowFailures`:

```go
queue.Batch(ctx, jobs).AllowFailures().Catch(ImportFinished{ImportID: importID})
```

With `AllowFailures`, `catch` callbacks run on the first failure, while `then` callbacks run only after every failed job has been retried and succeeded. You can retry all failed jobs in a batch with `queue:retry-batch`. Batches without `AllowFailures` are cancelled on their first failure and cannot be retried this way:

```shell
laravel queue:retry-batch 0199f3c2-5b8d-7f3e-9a16-2d4b8e0c7f53
```

A retried job may add new jobs to a finished batch or resume its chain. In that case, the batch stays open until those jobs finish and then runs its `finally` callbacks again, so write `finally` callbacks to be idempotent.

<a name="pruning-batches"></a>
### Pruning batches

Completed batch records stay in the database until you prune them. `queue:prune-batches` removes batches that finished more than 24 hours ago. Pass `--hours` to keep them longer, and [schedule](scheduling.md) the command daily in `console/kernel.go`:

```go
func Schedule(s *schedule.Schedule) {
    s.Command("queue:prune-batches --hours=48").Daily()
}
```

Pass `--unfinished=N` to also prune unfinished batches older than `N` hours, or `--cancelled=N` for cancelled batches. Only prune unfinished batches you no longer plan to retry, since their callbacks will never run once deleted.

<a name="running-the-worker"></a>
## Running the worker

Start a queue worker with the `queue:work` command to begin processing queued jobs:

```shell
laravel queue:work
```

The worker runs continuously until you stop it, printing each job's name without the leading `app.`, its outcome, and its duration:

```text
◆ jobs/ProcessPodcast  412.4ms
▲ jobs/SendInvoice retrying  18.2ms
  the payment service timed out
```

Because workers are long-lived processes, they continue running the compiled binary they started with until restarted. During local development, you can use `npm run dev` instead of managing a separate worker terminal. It starts your web server, queue worker, and Vite dev server together, automatically rebuilding and restarting both the server and worker whenever your Go code or `.env` file changes:

```shell
npm run dev
```

<a name="worker-options"></a>
### Worker options

By default, the worker processes the default queue on your default connection. You can pass a specific connection name or list multiple queues in priority order. When listing multiple queues, the worker drains higher-priority queues before pulling from lower-priority ones:

```shell
laravel queue:work redis
laravel queue:work --queue=high,default
```

| Option | Description | Default |
| --- | --- | --- |
| `[connection]` | The queue connection to process | The default connection |
| `--queue=high,default` | Queues to process, in priority order | The connection's default queue |
| `--concurrency=4` | Number of jobs to process concurrently | `1` |
| `--sleep=3` | Seconds to wait before polling again when no jobs are available | `3` |
| `--max-jobs=1000` | Exit after processing this many jobs | No limit |
| `--max-time=3600` | Exit after running for this many seconds | No limit |
| `--stop-when-empty` | Exit once all monitored queues are empty | Off |

Before exiting, the worker finishes any jobs currently in flight.

Queue workers also run your application's [ticks](tasks.md#ticks) alongside the HTTP server. If a tick only applies to web requests (such as flushing counters buffered by HTTP handlers), restrict it with `.When(func(host foundation.Host) bool { return host.IsServer() })`.

<a name="worker-concurrency"></a>
### Worker concurrency

To process multiple jobs concurrently within a single worker process, pass `--concurrency`:

```shell
laravel queue:work --concurrency=8
```

Because concurrent jobs share one worker process, concurrency works best for I/O-bound jobs waiting on the network or database. Offload CPU-heavy or blocking work, such as image processing, to [`go func()`](tasks.md#blocking-work) so it does not stall other jobs. You may also run multiple worker processes across one or more servers; each job is claimed by only one worker.

<a name="running-workers-in-production"></a>
### Running workers in production

In production, run your queue workers under a process supervisor such as systemd or Supervisor so they restart automatically if they exit:

```ini
# /etc/systemd/system/app-worker.service
[Unit]
Description=Queue worker
After=network.target

[Service]
WorkingDirectory=/srv/app
ExecStart=/srv/app/app queue:work --concurrency=4
Restart=always
KillSignal=SIGTERM
TimeoutStopSec=150

[Install]
WantedBy=multi-user.target
```

When the worker receives `SIGTERM`, it stops claiming new jobs and waits for in-flight jobs to finish. Set your supervisor's stop timeout to more than twice your longest job's `timeout` so a job timing out on its final attempt still has time to run its `failed` hook.

If a worker is killed abruptly or its server crashes, another worker reclaims its in-flight jobs roughly a minute later. The interrupted run counts as one attempt.

<a name="laravel-cloud-workers"></a>
### Running workers on Laravel Cloud

When deploying to [Laravel Cloud](https://cloud.laravel.com) with [managed queues](#laravel-cloud), you don't need to configure systemd, Supervisor, or manually size worker clusters. Laravel Cloud continuously monitors your queues and scales worker concurrency automatically based on queue depth, job latency, and throughput.

During traffic spikes, Cloud spins up additional workers to drain backlogs before wait times build up. When your queues are idle, workers can scale down to zero so you aren't paying for idle compute between bursts. Workers also roll over automatically on every deployment, and the Laravel Cloud dashboard provides real-time visibility into queue depth, throughput, and failed jobs.

<a name="restarting-workers"></a>
### Restarting workers

Because workers keep running the binary they started with, restart them on every deploy. Running `queue:restart` signals all running workers to finish their current jobs and exit gracefully so your process supervisor can boot them with the new release:

```shell
laravel queue:restart
```

Restart signals are coordinated through your default [cache](cache.md) store, so use a shared store such as `database` or `redis`.

<a name="pausing-queues"></a>
### Pausing queues

To stop workers from claiming jobs from a specific queue without shutting the workers down, such as during maintenance, pause the queue. Specify `connection:queue`, or pass only the queue name to target the default connection:

```shell
laravel queue:pause database:emails
laravel queue:pause emails
```

Workers finish any jobs already running and leave new jobs on the paused queue untouched until you resume it with `queue:continue`:

```shell
laravel queue:continue database:emails
```

Pass `--all` to `queue:pause` or `queue:continue` to pause or resume every queue across all connections. Like `queue:restart`, pause state is shared through your default cache store.

<a name="counting-jobs"></a>
### Counting jobs

To monitor queue depth, call `sizes` on the queue manager, such as from a scheduled health check that alerts you when a queue backs up:

```go
sizes, _ := queue.Manager().Sizes(ctx, "database", "emails")
if sizes != nil {
    logger.Info("emails", "pending", sizes.Pending, "running", sizes.Reserved, "total", sizes.Total())
}
```

`pending` reports jobs ready to run, `delayed` reports jobs waiting out a delay, and `reserved` reports jobs currently being processed. `sizes` returns `nil` for drivers that do not support queue depth queries, and SQS counts are approximate.

<a name="failed-jobs"></a>
## Failed jobs

Things don't always go as planned. When a job fails permanently, Laravel records it in the `FailedJobs` table. Run `queue:failed` to inspect failed jobs, ordered with the most recent first:

```shell
laravel queue:failed
```

To retry a failed job, pass its ID to `queue:retry`, or pass `all` to retry every failed job. Retried jobs are pushed back onto their original connection and queue with a fresh attempt count:

```shell
laravel queue:retry 0199f3c2-5b8d-7f3e-9a16-2d4b8e0c7f53
laravel queue:retry all
```

To delete a single failed job, pass its ID to `queue:forget`. To clear the entire table, run `queue:flush`, or pass `--hours=48` to delete only jobs that failed more than 48 hours ago. You can schedule `queue:flush` to keep the table manageable:

```shell
laravel queue:forget 0199f3c2-5b8d-7f3e-9a16-2d4b8e0c7f53
laravel queue:flush --hours=48
```

To delete all pending jobs from a queue, run `queue:clear`:

```shell
laravel queue:clear redis --queue=emails
```

> [!NOTE]
> When using [Laravel Cloud managed queues](#laravel-cloud), permanently failed jobs are tracked in the Laravel Cloud dashboard rather than your database's `FailedJobs` table. You can inspect error details and payloads, retry individual or bulk failed jobs, and delete failed records directly from the dashboard without running CLI commands against your server.

<a name="events"></a>
## Events

Workers dispatch [events](events.md) in `framework/queue/events` as they process jobs. Listeners run in the job's context, inheriting any [context values](context.md) it was dispatched with or added during execution.

Both `JobProcessed` and `JobFailed` include an `event.job` field of type `JobInfo` describing the job: `id`, `name`, `connection`, `queue`, and the 1-based `attempt` number.

`JobProcessed` fires after every attempt with `event.duration` and `event.outcome`, which is one of `Succeeded`, `Released`, `Deleted`, `Debounced`, `MissingModels`, `Retrying`, or `Failed`. A job the worker deleted because [a model's row was deleted](#models-in-jobs) reports `MissingModels`, so you may count or alert on those jobs without failing them. For example, this listener logs a warning whenever a job takes longer than 30 seconds:

```go
func WarnAboutSlowJobs(event events.JobProcessed) error {
    if event.Duration > 30 * time.Second {
        logger.Warn("slow job", "job", event.Job.Name, "queue", event.Job.Queue, "duration", event.Duration)
    }
    return nil
}
```

`JobFailed` fires once a job fails permanently, after its `failed` hook has run. Because failed jobs are already reported to your [error handler](errors.md#reporting-errors), listen for `JobFailed` when you want custom alerting or metrics. Along with `event.job`, it provides `event.error`, which you can inspect with `errors.As(err, &target)` or `errors.As(err, &target)`:

```go
func NotifyOnJobFailure(event events.JobFailed) error {
    reason := "failed"
    if errors.Is(event.Error, queue.ErrTimedOut) {
        reason = "timed out"
    } else if errors.Is(event.Error, queue.ErrMissingModels) {
        reason = "lost its models"
    }

    logger.Error(fmt.Sprintf("job %s", reason), "id", event.Job.ID, "job", event.Job.Name, "error", event.Error)
    return nil
}
```

Common error types you can match on `event.error` include:

| Error type | Cause |
| --- | --- |
| `queue.ErrTimedOut` | The attempt exceeded the job's configured `timeout` |
| `queue.ErrMissingModels` | A model field's database record was deleted before a job with `FailWhenMissingModels` ran |
| `ratelimit.ErrTooManyAttempts` | A rate-limited job could not run before its `RetryFor` window expired |
| Application errors | Any error type returned from `handle` or passed to `attempt.fail(error)` |

The `sync` connection and `DispatchSync` do not dispatch these events.

<a name="writing-a-driver"></a>
## Writing a driver

Packages can support additional queue backends, such as Cloudflare Queues, by registering a custom driver. Implement `Driver` to push, reserve, and clear jobs, and `ReservedJob` to manage each reserved job's lease and completion. Laravel's worker handles retries, timeouts, and failed job recording automatically, renewing active reservations every `HEARTBEAT` against a `LEASE` duration so a driver only manages job storage and reservation.

Here is an example driver for Cloudflare Queues' HTTP pull API using Laravel's [HTTP client](http-client.md):

```go
type CloudflareDriver struct {
	settings CloudflareSettings
}

func (d *CloudflareDriver) Push(ctx context.Context, queue string, payload string, delay time.Duration) error {
	return client.BaseURL(fmt.Sprintf("https://api.cloudflare.com/.../%s", queue)).
		Token(d.settings.Token).
		Post("/messages").
		JSON(map[string]any{
			"body": payload,
			"delay_seconds": int(delay.Seconds()),
		}).
		Do(ctx)
}

func (d *CloudflareDriver) Reserve(ctx context.Context, queues []string) (queue.ReservedJob, error) {
	for _, q := range queues {
		var res Envelope[PullResult]
		err := client.BaseURL(fmt.Sprintf(".../%s", q)).Post("/messages/pull").JSON(map[string]any{
			"batch_size": 1,
			"visibility_timeout_ms": queue.LeaseDuration.Milliseconds(),
		}).BindJSON(&res).Do(ctx)

		if err == nil && len(res.Result.Messages) > 0 {
			msg := res.Result.Messages[0]
			return &CloudflareJob{driver: d, queue: q, payload: msg.Body, leaseID: msg.LeaseID}, nil
		}
	}
	return nil, nil
}

type CloudflareJob struct {
	driver  *CloudflareDriver
	queue   string
	payload string
	leaseID string
}

func (j *CloudflareJob) Payload() string { return j.payload }
func (j *CloudflareJob) Delete(ctx context.Context) error { return nil }
func (j *CloudflareJob) Release(ctx context.Context, delay time.Duration) error { return nil }
```

Return `queue.ReservationLost` from `renew`, `delete`, or `release` if the reservation lapsed and another worker claimed the job, signaling the current worker to stop touching it. You may also override `Driver.Bulk` for batched pushes, `Driver.Sizes` to report `QueueSizes`, and `ReservedJob.Fail` if your backend records failed jobs itself.

Register your driver by name in a service provider's `register` method:

```go
func (p *CloudflareServiceProvider) Register(app *foundation.Application) {
    app.Queue().Extend("cloudflare", func(app *foundation.Application, definition queue.Definition) (queue.Driver, error) {
        var settings CloudflareSettings
        definition.UnmarshalSettings(&settings)
        return &CloudflareDriver{settings: settings}, nil
    })
}
```

Then configure a [custom connection](#defining-your-own-connections) referencing that driver, passing any custom settings your driver expects:

```go
cfg.AddConnection("cloudflare", queue.CustomConfig("cloudflare").
    Queue("emails-queue-id").
    Settings(CloudflareSettings{
        AccountID: env.Get("CLOUDFLARE_ACCOUNT_ID"),
        Token:     env.Get("CLOUDFLARE_API_TOKEN"),
    }))
```

> [!NOTE]
> Laravel invokes your driver factory once per configured connection on first use and caches that instance for the lifetime of the application, sharing it across concurrent requests and workers. Drivers built on TCP protocols should hold a connection pool or reconnecting client internally, while drivers built on `framework/http/client` share Laravel's pooled HTTP client automatically.

<a name="testing"></a>
## Testing

When testing code that dispatches jobs, you typically want to verify that the right job was queued without executing it, and then test the job's logic independently.

In tests, Laravel routes all jobs to the `sync` connection by default, even when a job, chain, batch, or queued notification specifies another connection. Unless you fake the queue, dispatched jobs execute immediately. To test against a real queue backend, override `QUEUE_CONNECTION` in your test configuration.

<a name="faking-the-queue"></a>
### Faking the queue

Call `queue.Fake(app)` to intercept dispatched jobs without pushing or executing them, then assert against the returned fake:

```go
func TestUploadingPodcast(t *testing.T, app foundation.Application) {
    q := queue.Fake(app)

    app.Post("/podcasts").JSON(map[string]any{"title": "Episode 1"}).AssertRedirect()

    q.AssertPushed(ProcessPodcast{})
    q.AssertPushedTimes(ProcessPodcast{}, 1)
    q.AssertPushedWhere(func(j ProcessPodcast) bool {
        return j.Podcast.Title == "Episode 1" && j.Queue() == "default"
    })
}
```

The predicate receives the deserialized job along with `id()`, `connection()`, `queue()`, and `delay()`. `connection()` reflects the connection requested at dispatch, and `delay()` compares directly with duration spans such as `job.delay() == 10.minutes()`. You can also assert with `AssertNotPushed[T]()`, `AssertNotPushedWhere`, and `AssertNothingPushed()`.

The fake respects database transactions and records jobs only after commit. It also round-trips each job through serialization so serialization bugs fail your test immediately. Model fields such as `job.user` are preserved without relationships and do not require database access inside the predicate.

To fake only specific job types, or fake everything except certain jobs, chain `only` or `except`. Unfaked jobs dispatch normally:

```go
q := queue.Fake(app).Only(ProcessPodcast{})
q := queue.Fake(app).Except(SendInvoice{})
```

The fake remains active until its handle is dropped.

<a name="testing-a-job"></a>
### Testing a job

To test a job's `handle` method directly, execute a single attempt with `app.job(..)` and assert on the outcome. For example, this test verifies that `ProcessPodcast` releases itself when the upload has not finished:

```go
func TestReleased(t *testing.T, app foundation.Application) {
    podcast := db.Create(ctx, &models.Podcast{Uploaded: false})

    app.Job(ProcessPodcast{Podcast: *podcast}).
        AssertReleasedAfter(30 * time.Second)
}
```

The job runs through its [middleware](#job-middleware) as it would on a worker. Call `attempt(n)` to simulate a specific retry count for `attempt.number()`. Available outcome assertions include `AssertSucceeded`, `AssertReleased`, `AssertReleasedAfter`, `AssertDeleted`, `AssertFailed`, and `AssertFailedWith[E]()`. Test attempts run once without retrying or invoking `failed`.

<a name="testing-chains"></a>
### Testing chains

The [queue fake](#faking-the-queue) records each chain alongside its first job. Use `AssertChained` with a tuple of job types to verify the chain's order:

```go
q := queue.Fake(app)
app.Post("/orders/42/ship").AssertRedirect()
q.AssertChained([]any{ShipOrder{}, RecordShipment{}, UpdateInventory{}})
```

To inspect the payloads of subsequent jobs in the chain, call `Chain().Get(index)` inside `AssertPushedWhere`:

```go
q.AssertPushedWhere(func(j ShipOrder) bool {
    var next RecordShipment
    return j.Chain().Get(0, &next) && next.OrderID == 42
})
```

To test a job that [dynamically modifies its chain](#adding-jobs-to-the-chain), run it with [`app.job(..)`](#testing-a-job) and call `AssertChained` with a job type or tuple of job types:

```go
app.Job(ProcessPodcast{Podcast: podcast}).
    AssertSucceeded().
    AssertChained(TranscribePodcast{})
```

<a name="testing-batches"></a>
### Testing batches

The [queue fake](#faking-the-queue) intercepts dispatched batches without writing to the batch tables or executing their jobs. Assert on dispatched batches with `AssertBatched`:

```go
q := queue.Fake(app)
app.Post("/imports").JSON(map[string]any{"file": "contacts.csv"}).AssertRedirect()
q.AssertBatched(func(b *queue.Batch) bool {
    return b.Name == "Import CSV" && len(b.Jobs) == 3
})
```

Inside the predicate, you can also inspect `then()`, `catch()`, `finally()`, and `AllowsFailures()`. Call `queue.AssertNothingBatched()` to verify no batches were dispatched.

Because the fake does not execute batch callbacks, you can test callbacks directly with `app.callback`. By default, the callback receives a synthetic single-job batch, which you can customize with `TotalJobs`, `FailedJobs`, and related builders:

```go
app.Callback(ImportFinished{ImportID: 7}).TotalJobs(3).Then()
```

To test a job that adds jobs to its batch or cancels it, execute it with `app.Job(job).InBatch()` and assert with `AddedToBatch()` or `AssertBatchCancelled()`:

```go
import "context"

func Example(ctx context.Context) any {
res := app.Job(ImportCsv{Rows: "1-100"}).InBatch()
res.AssertSucceeded()

assert.Equal(t, 1, len(res.AddedToBatch()))
var next ImportCsv
assert.True(t, res.AddedToBatch().Get(0, &next) && next.Rows == "101-200")

app.Job(ImportCsv{Rows: "1-0"}).InBatch().AssertBatchCancelled()

return nil
}
```
