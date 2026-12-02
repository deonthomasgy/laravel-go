> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Cache

- [Introduction](#introduction)
- [Configuration](#configuration)
    - [The database store](#the-database-store)
    - [The Redis store](#the-redis-store)
    - [Failing over](#failing-over)
    - [Defining your own stores](#defining-your-own-stores)
- [Using the cache](#using-the-cache)
    - [Retrieving items](#retrieving-items)
    - [Retrieve and store](#retrieve-and-store)
    - [Stale while revalidate](#stale-while-revalidate)
    - [Storing items](#storing-items)
    - [Counters](#counters)
    - [Removing items](#removing-items)
    - [Memoizing reads](#memoizing-reads)
- [Atomic locks](#atomic-locks)
    - [Managing locks](#managing-locks)
    - [Managing locks across processes](#managing-locks-across-processes)
    - [Refreshing locks](#refreshing-locks)
- [Logging](#logging)
- [Custom drivers](#custom-drivers)
- [Testing](#testing)

<a name="introduction"></a>
## Introduction

Some of the work your application performs can be slow or expensive, such as generating a multi-second report or calling a rate-limited external API. When that data doesn't change on every request, you can cache it for a period of time so subsequent requests read the stored value instead of repeating the work.

Laravel provides a single, unified API across every cache backend, allowing you to start with the in-memory store and move to a database or Redis without changing your application code. For example, this dashboard handler counts users at most once every 10 minutes:

```go
import (
	"context"
	"fmt"
	"time"

	"github.com/deonthomasgy/laravel-go/app/models"
	"github.com/deonthomasgy/laravel-go/framework/cache"
)

func Show(ctx context.Context) (string, error) {
	users, err := cache.Remember(ctx, "users:count", 10*time.Minute, func() (uint64, error) {
		return models.User().Query().Count(ctx)
	})
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("%d users", users), nil
}
```

<a name="configuration"></a>
## Configuration

The `CACHE_STORE` environment variable selects the default store used by the functions in `github.com/deonthomasgy/laravel-go/framework/cache`. Laravel includes several built-in stores:

| Store | Storage |
| --- | --- |
| `memory` | In each process's memory for the lifetime of the process. Laravel uses it when `CACHE_STORE` isn't set. |
| `database` | In a shared [database](database.md) table configured for [the database store](#the-database-store). |
| `redis` | In a shared [Redis](redis.md) server configured for [the Redis store](#the-redis-store). |
| `failover` | In the `database` store, falling back to `memory` when [failing over](#failing-over). |
| `discard` | Nowhere. Every read misses, effectively disabling caching. |

New applications use the `database` store, so every process and server shares cached data:

```ini
CACHE_STORE=database
```

The `memory` store works well when your application runs on a single server and doesn't need its cache to survive a restart.

`CACHE_PREFIX` is prepended to every cache key so multiple applications sharing a store don't collide. It defaults to a prefix implemented from your application's name, such as `my_app_cache_`.

<a name="the-database-store"></a>
### The database store

The `database` store keeps cached values in a `cache` table and [atomic locks](#atomic-locks) in a `cache_locks` table. New applications create both tables in their `create_cache_table` migration, which holds only the `cache.Migrations` macro:

```go
// database/migrations/0001_01_01_000001_create_cache_table.go
cache.Migrations(schema)
```

Run your migrations before using the `database` store:

```shell
go run . migrate
```

By default, the `database` store uses your default database connection. You may point it at another connection or table using `DB_CACHE_CONNECTION` and `DB_CACHE_TABLE`, and customize locks independently with `DB_CACHE_LOCK_CONNECTION` and `DB_CACHE_LOCK_TABLE`. If you rename a table, replace the macro with the migration it stands for and change the table names to match:

```go
// database/migrations/0001_01_01_000001_create_cache_table.go
import (
	"context"
	"github.com/deonthomasgy/laravel-go/framework/database/schema"
)

func Migrate(ctx context.Context, tx schema.Transaction) error {
	err := tx.Schema().Create("cache", func(table *schema.Blueprint) {
		table.String("key").Primary()
		table.MediumText("value")
		table.Timestamp("expiration").Index()
	})
	if err != nil {
		return err
	}

	return tx.Schema().Create("cache_locks", func(table *schema.Blueprint) {
		table.String("key").Primary()
		table.String("owner")
		table.Timestamp("expiration").Index()
	})
}
```

Laravel automatically prunes expired rows roughly once an hour, so no scheduled task is required. To prune expired entries immediately, run `cache:prune` (passing an optional store name to target a specific store):

```shell
go run . cache:prune
go run . cache:prune reports
```

> [!NOTE]
> Inside a [database transaction](database.md#transactions) on the store's connection, cache writes participate in the transaction and roll back if the transaction fails. To keep cache writes independent of your transactions, assign the cache store a separate connection via `DB_CACHE_CONNECTION`.

<a name="the-redis-store"></a>
### The Redis store

The `redis` store keeps cached values on the `cache` [Redis connection](redis.md#configuration) and locks on the `default` connection. It is also fully compatible with Valkey, including managed Laravel Valkey on [Laravel Cloud](https://laravel.com/cloud). After enabling Laravel's `redis` Go feature (covered in the [Redis guide](redis.md)), select the `redis` store in your `.env` file:

```ini
CACHE_STORE=redis
```

Use `REDIS_CACHE_CONNECTION` and `REDIS_CACHE_LOCK_CONNECTION` if you want to route values or locks to different Redis connections. Redis expires keys automatically, so no pruning is needed.

> [!WARNING]
> Flushing the `redis` store deletes every key in that connection's Redis database, regardless of prefix. Keep the `cache` connection on its own Redis database, as the default configuration does. When values and locks share a database (such as on a [cluster](redis.md#clusters)), a cached value and a lock with the same name share the same Redis key, so give them distinct names.

<a name="failing-over"></a>
### Failing over

If your primary cache store becomes unavailable, requests that read or write the cache will fail unless you configure failover. A `failover` store tries a list of stores in order, falling back to the next store whenever an operation fails. The built-in `failover` store tries `database` first, then `memory`:

```ini
CACHE_STORE=failover
```

To fail over between other stores, [define a custom `failover` store](#defining-your-own-stores):

```go
cacheConfig.AddStore("failover", cache.FailoverStore("redis", "database"))
```

Laravel logs a warning whenever a store starts failing. Values are not copied between stores during failover, and [atomic locks](#atomic-locks) never fail over: locks always target the first store in the list so locking fails cleanly while that store is down.

<a name="defining-your-own-stores"></a>
### Defining your own stores

Most applications only need the built-in stores. When you need an additional store, such as a dedicated table for cached reports, create a `config/cache.go` [configuration file](configuration.md#config-files) starting from `cache.FromEnv` and add your store:

```go
// config/cache.go
import (
	"github.com/deonthomasgy/laravel-go/framework/cache"
	"github.com/deonthomasgy/laravel-go/framework/config"
)

func Cache(env *config.Env) cache.Config {
	c := cache.FromEnv(env)

	c.AddStore("reports", cache.DatabaseStore().
		Connection("reporting").
		Table("report_cache"),
	)

	return c
}
```

Register the module in `config/config.go`:

```go
import "github.com/deonthomasgy/laravel-go/app/config/cache"
```

You can then access the store by name using `cache.Store("reports")`.

<a name="using-the-cache"></a>
## Using the cache

The top-level functions in `github.com/deonthomasgy/laravel-go/framework/cache` operate on your default cache store. To interact with another store, call `cache.Store` with the store's name; it returns a repository with the same methods:

```go
import "context"

import "github.com/deonthomasgy/laravel-go/framework/cache"
func Example(ctx context.Context) any {
var report string
ok, err := cache.Store("reports").Get(ctx, "monthly", &report)

return nil
}
```

You may use the cache from handlers, middleware, console commands, queued jobs, and anywhere else your application runs. If you spawn your own asynchronous task and want to access the cache inside it, use [`go func() { work() }()`](tasks.md#spawned-tasks) rather than `go func() { work() }()`.

<a name="retrieving-items"></a>
### Retrieving items

Use `cache.Get` to retrieve a value as the requested type. If the key is missing or expired, `get` returns `nil`. You may check whether a key exists using `cache.Has`:

```go
import "context"

import "github.com/deonthomasgy/laravel-go/framework/cache"
func Example(ctx context.Context) any {
var name string
ok, err := cache.Get(ctx, "user:42:name", &name)

if ok, _ := cache.Has(ctx, "user:42:name"); ok {
    // ...
}

return nil
}
```

To retrieve a value and immediately remove it from the cache, use `cache.Pull`:

```go
import "context"

func Example(ctx context.Context) any {
var token string
ok, err := cache.Pull(ctx, "invite:42", &token)

return nil
}
```

To fetch several keys in a single call, use `cache.Many`, which returns values in the same order as the requested keys:

```go
import "context"

func Example(ctx context.Context) any {
var names []string
err := cache.Many(ctx, []string{"user:1:name", "user:2:name"}, &names)

return nil
}
```

<a name="retrieve-and-store"></a>
### Retrieve and store

Frequently, you'll want to read an item from the cache and compute it when it's missing. `cache.Remember` handles both in one call: it returns the cached value if present, or runs your closure and stores the returned value for the given duration. For example, this caches published post titles for an hour:

```go
import "context"

import (

    "time"
    "github.com/deonthomasgy/laravel-go/framework/cache"
    "github.com/deonthomasgy/laravel-go/app/models"
)
func Example(ctx context.Context) any {
var titles []string
err := cache.Remember(ctx, "posts:titles", time.Hour, func() (any, error) {
    return models.Post().Query().
        WhereNotNull("published_at").
        Pluck(ctx, "title")
}, &titles)

return nil
}
```

Because the closure returns a `(T, error)`, you may use `?` inside it. If the closure returns an error, `remember` propagates the error without caching anything.

If several concurrent requests miss the cache at the same time, each runs the closure. When the work should only run once at a time, coordinate it with an [atomic lock](#atomic-locks).

<a name="stale-while-revalidate"></a>
### Stale while revalidate

With `remember`, the first request that sees an expired entry must wait while the closure recomputes it. For slow queries or API calls, `cache.Flexible` avoids that latency spike by serving the stale value immediately while refreshing it in the background. Pass both the fresh duration and the total grace duration:

```go
import "context"

import (

    "time"
    "github.com/deonthomasgy/laravel-go/framework/cache"
    "github.com/deonthomasgy/laravel-go/app/models"
)
func Example(ctx context.Context) any {
var count int64
err := cache.Flexible(ctx, "posts:count", 5*time.Minute, 10*time.Minute, func() (any, error) {
    return models.Post().Query().Count(ctx)
}, &count)

return nil
}
```

For the first 5 minutes, `flexible` returns the cached value directly. Between 5 and 10 minutes, it returns the stale value immediately while [managed background work](tasks.md#managed-background-work) recomputes the fresh value so the request doesn't block. After 10 minutes, the entry expires and the next request recomputes it inline like `remember`.

Because the closure may execute after the HTTP response is sent, move or clone any captured data into the closure.

<a name="storing-items"></a>
### Storing items

Use `cache.Put` to store a value for a given lifetime. Every cached item requires an expiration duration, so give values that rarely change a longer lifetime:

```go
import (
	"time"
	"github.com/deonthomasgy/laravel-go/framework/cache"
)

cache.Put(ctx, "user:42:name", "Taylor", 10*time.Minute)

cache.Put(ctx, "settings", map[string]any{"theme": "dark"}, 24*time.Hour)
```

Values are serialized as JSON, so you may store any type implementing `json.Marshaler` and read it back as any type implementing `Deserialize`. If `get` finds a stored value that cannot deserialize into the requested type, it returns an error rather than `nil`. By contrast, `remember` and `flexible` treat incompatible cached values as a miss and recompute them, so deploys that change a struct's shape recover gracefully.

Use `cache.Add` to store a value only if the key does not already exist. The check and write happen atomically, returning `true` if the value was stored and `false` if another request beat it:

```go
ok, err := cache.Add(ctx, "report:monthly:started", true, 10*time.Minute)
if ok {
	// This request generates the report...
}
```

Use `cache.PutMany` to store several key-value pairs with a shared lifetime, and `cache.Touch` to extend an existing key's lifetime without rewriting its value:

```go
cache.PutMany(ctx, map[string]any{
	"user:1:name": "Taylor",
	"user:2:name": "Abigail",
}, 10*time.Minute)

cache.Touch(ctx, "report:monthly", 30*time.Minute)
```

<a name="counters"></a>
### Counters

Use `cache.IncrementOrAdd` to increment an integer counter, creating it with the given initial amount and lifetime if it doesn't exist yet, and returning the new value. For example, this counts a client's requests within a one-minute window:

```go
import (
	"time"
	"github.com/deonthomasgy/laravel-go/framework/cache"
)

hits, err := cache.IncrementOrAdd(ctx, "hits:203.0.113.7", 1, time.Minute)
```

`cache.Increment` and `cache.Decrement` adjust an existing counter without changing its expiration, returning `nil` if the key does not exist:

```go
visits, err := cache.Increment(ctx, "visits", 1)
remaining, err := cache.Decrement(ctx, "credits", 1)
```

<a name="removing-items"></a>
### Removing items

Use `cache.Forget` to remove a single key, or `cache.Flush` to clear every entry in the store:

```go
import "github.com/deonthomasgy/laravel-go/framework/cache"

cache.Forget(ctx, "user:42:name")

cache.Flush(ctx)
```

You may also flush the default store, or a specific store by name, using the `cache:clear` command:

```shell
go run . cache:clear
go run . cache:clear reports
```

Each running process keeps a separate `memory` store, so `cache:clear` cannot clear the in-memory cache of a running web server. Restart the server to clear a `memory` store instead.

> [!WARNING]
> Flushing ignores `CACHE_PREFIX`. Flushing a `database` store empties the entire cache table, including entries written by other applications sharing that table.

<a name="memoizing-reads"></a>
### Memoizing reads

When a single request reads the same cache key multiple times, such as a configuration value needed across several components, `cache.Memo()` avoids redundant round trips to the store. It wraps the default store and keeps read results in memory for the remainder of the current request:

```go
import "context"

import "github.com/deonthomasgy/laravel-go/framework/cache"
func Example(ctx context.Context) any {
m := cache.Memo()

var theme string
m.Get(ctx, "settings:theme", &theme) // Reads the store...
m.Get(ctx, "settings:theme", &theme) // Served from memory...

return nil
}
```

To memoize another store, call `.memo()` on it, such as `cache.Store("reports").Memo()`. Writing or forgetting a key clears its memoized entry so the request always sees its own writes.

<a name="atomic-locks"></a>
## Atomic locks

Atomic locks allow you to coordinate distributed work so only one process executes a critical section at a time, such as generating an expensive report requested simultaneously by multiple users. Locks on the `database` and `redis` stores are shared across all processes and servers. Locks on the `memory` store only coordinate within a single process, and the `discard` store does not enforce locks.

<a name="managing-locks"></a>
### Managing locks

Call `cache.Lock` with a lock name and a maximum duration to hold the lock. Calling `acquire` attempts to claim the lock immediately and returns `true` if successful:

```go
import (
	"time"
	"github.com/deonthomasgy/laravel-go/framework/cache"
)

lock := cache.Lock("reports", 10*time.Second)

ok, err := lock.Acquire(ctx)
if ok {
	// Lock acquired for 10 seconds...

	lock.Release(ctx)
}
```

Alternatively, pass a closure to `get`. Laravel acquires the lock, runs your closure, and automatically releases the lock afterward, even if the closure returns an error. If another process already holds the lock, `get` returns `nil` without running the closure:

```go
val, err := cache.Lock("invoices", 2*time.Minute).Get(ctx, func() (any, error) {
	// Send the invoices...

	return nil, nil
})
```

If the lock is unavailable, you may instruct Laravel to wait for a given number of seconds using `block`. If the lock cannot be acquired before the timeout expires, `block` fails with a `LockTimeout` error, which Laravel renders as a `423 Locked` response if returned from a handler:

```go
import "context"

func Example(ctx context.Context) any {
var report string
err := cache.Lock("reports", 10*time.Second).
    Block(5*time.Second).
    Get(ctx, func() (any, error) {
        // Generate the report...
        return "...", nil
    }, &report)

return nil
}
```

To handle a timeout yourself, await `block` directly and check the error with `errors.Is(err, cache.ErrLockTimeout)`:

```go
import (
	"errors"
	"time"
	"github.com/deonthomasgy/laravel-go/framework/cache"
)

lock := cache.Lock("reports", 10*time.Second)

err := lock.Block(5 * time.Second).Acquire(ctx)
if err == nil {
	// Lock acquired after waiting up to 5 seconds...

	lock.Release(ctx)
} else if errors.Is(err, cache.ErrLockTimeout) {
	// Unable to acquire the lock...
} else {
	return err
}
```

When protecting a [database transaction](database.md#transactions) with a lock, acquire the lock before starting the transaction so the lock is released only after the transaction commits.

> [!WARNING]
> Locks acquired via `acquire` or by awaiting `block` must be released explicitly with `release`. Dropping a lock or panicking does not release it, so it remains held until its duration expires. Choose a duration longer than the protected work, or [refresh](#refreshing-locks) the lock as work progresses. Using `get` releases the lock automatically, even if the request is cancelled.

<a name="managing-locks-across-processes"></a>
### Managing locks across processes

Sometimes you need to acquire a lock in one process and release it in another, such as acquiring a lock in an HTTP handler and releasing it when a [queued job](queues.md) completes. Pass the lock's `owner` token to the job:

```go
import (
	"time"
	"github.com/deonthomasgy/laravel-go/framework/cache"
	"github.com/deonthomasgy/laravel-go/framework/httpx"
	"github.com/deonthomasgy/laravel-go/app/jobs"
	"github.com/deonthomasgy/laravel-go/framework/queue"
)

func Process(request *httpx.Request) *httpx.Response {
	podcastID := request.Params["podcast_id"]
	lock := cache.Lock("processing", 2*time.Minute)

	ok, err := lock.Acquire(request.Context())
	if err == nil && ok {
		owner := lock.Owner()

		queue.Dispatch(request.Context(), jobs.ProcessPodcast{PodcastID: podcastID, Owner: owner})
	}

	return httpx.Redirect().Back()
}
```

Inside the job, restore the lock with the owner token and release it:

```go
// app/jobs/process_podcast.go
package jobs

import (
	"context"
	"github.com/deonthomasgy/laravel-go/framework/cache"
)

type ProcessPodcast struct {
	PodcastID string
	Owner     string
}

func (j ProcessPodcast) Handle(ctx context.Context) error {
	// Process the podcast...

	lock, err := cache.RestoreLock(ctx, "processing", j.Owner)
	if err != nil {
		return err
	}
	return lock.Release(ctx)
}
```

To release a lock regardless of its current owner, call `ForceRelease`.

<a name="refreshing-locks"></a>
### Refreshing locks

For long-running tasks, acquire a short-lived lock and extend it as work progresses rather than guessing an overly long duration up front. `refresh` resets the lock's expiration to its original duration from the current time, returning `false` if the lock has already expired or is held by another owner:

```go
import (
	"time"
	"github.com/deonthomasgy/laravel-go/framework/cache"
)

lock := cache.Lock("yearly-reports", time.Minute)

ok, err := lock.Acquire(ctx)
if err == nil && ok {
	for month := 1; month <= 12; month++ {
		// Generate the month's report...

		lock.Refresh(ctx)
	}

	lock.Release(ctx)
}
```

Because a restored lock does not know its original duration, extend it with `RefreshFor(time.Minute)` instead.

<a name="logging"></a>
## Logging

The cache writes a `debug` [log line](logging.md#framework-log-lines) under the `github.com/deonthomasgy/laravel-go/framework/cache` target for every key it reads, writes, or removes. Each entry includes the store name and unprefixed key, without logging cached values. Enable these logs by raising the `github.com/deonthomasgy/laravel-go/framework/cache` log level:

```ini
LOG_LEVEL=info,laravelgo/cache=debug
```

| Message | Written when |
| --- | --- |
| `Cache hit` | A read finds a value. |
| `Cache missed` | A read finds no value. |
| `Cache key written` | A value is stored. |
| `Cache key forgotten` | A key is removed. |
| `Cache flushed` | A store is flushed. |

<a name="custom-drivers"></a>
## Custom drivers

To store cached values in a backend without a built-in driver, such as Memcached, implement the `cache.Store` trait. Your driver only needs to store and retrieve encoded strings by key; Laravel handles JSON serialization, key prefixes, durations, and logging for you:

```go
import (
	"context"
	"time"
)

type MemcachedStore struct {
	Server string
}

func (s *MemcachedStore) Get(ctx context.Context, key string) (string, error) {
	// Return the value stored under the key...
	panic("todo")
}

func (s *MemcachedStore) Put(ctx context.Context, key string, value string, ttl time.Duration) error {
	// Store the value under the key, and expire it after the TTL...
	panic("todo")
}

func (s *MemcachedStore) Add(ctx context.Context, key string, value string, ttl time.Duration) (bool, error) {
	// Store the value only if the key is missing...
	panic("todo")
}

func (s *MemcachedStore) Increment(ctx context.Context, key string, by int64) (int64, error) {
	// Add to an existing counter and return its new value...
	panic("todo")
}

func (s *MemcachedStore) Forget(ctx context.Context, key string) (bool, error) {
	// Delete the key, and return whether it existed...
	panic("todo")
}

func (s *MemcachedStore) Flush(ctx context.Context) error {
	// Delete every key...
	panic("todo")
}
```

Support for atomic locks and [rate limiting](rate-limiting.md) is optional. To support locks on your custom store, also implement `AcquireLock`, `ReleaseLock`, `ForceReleaseLock`, `RefreshLock`, and `LockOwner` on `Store`. To support rate limiting, implement `CompareAndSwap`:

```go
func (s *MemcachedStore) AcquireLock(ctx context.Context, name string, owner string, ttl time.Duration) (bool, error) {
	// Acquire the lock for `owner` until `ttl` elapses...
	panic("todo")
}

func (s *MemcachedStore) ReleaseLock(ctx context.Context, name string, owner string) (bool, error) {
	// Release the lock only if `owner` holds it...
	panic("todo")
}

func (s *MemcachedStore) ForceReleaseLock(ctx context.Context, name string) error {
	// Release the lock regardless of owner...
	panic("todo")
}

func (s *MemcachedStore) RefreshLock(ctx context.Context, name string, owner string, ttl time.Duration) (bool, error) {
	// Extend an unexpired lock held by `owner`...
	panic("todo")
}

func (s *MemcachedStore) LockOwner(ctx context.Context, name string) (string, error) {
	// Return the current owner if the lock is held...
	panic("todo")
}

func (s *MemcachedStore) CompareAndSwap(ctx context.Context, key string, current *string, new string, ttl time.Duration) (bool, error) {
	// Atomically store `new` only if the current value matches `current`...
	panic("todo")
}
```

Register your driver by name in `app.go`. Laravel invokes the factory lazily the first time your application accesses a store using that driver:

```go
foundation.New(func(app *foundation.Application) {
	app.Cache().Extend("memcached", func(app *foundation.Application, config cache.Config) (cache.Store, error) {
		return &MemcachedStore{
			Server: "127.0.0.1:11211",
		}, nil
	})
})
```

A package can register its driver inside its [service provider's](packages.md#service-providers) `register` method. Next, [define a store](#defining-your-own-stores) referencing your driver name and select it in `.env`:

```go
cacheConfig.AddStore("memcached", cache.CustomStore("memcached", settings))
```

```ini
CACHE_STORE=memcached
```

If multiple stores share one driver with different settings, such as two Memcached servers, attach per-store settings with `cache.CustomStore("memcached", settings)` and read them inside your factory via `config.Settings`.

<a name="testing"></a>
## Testing

Tests use the `memory` store by default, as described in [configuring your tests](testing.md#configuring-your-tests). Each test runs with an isolated application and starts with an empty cache, so you can interact with the cache directly inside your tests:

```go
import (
	"context"
	"github.com/deonthomasgy/laravel-go/framework/cache"
	"github.com/deonthomasgy/laravel-go/framework/foundation"
	"github.com/deonthomasgy/laravel-go/framework/testing"
	"testing" as go_testing
)

func TestReportsAreCached(t *go_testing.T, app *foundation.Application) {
	testing.Get(app, "/reports/monthly").AssertStatus(200)

	has, _ := cache.Has(context.Background(), "report:monthly")
	if !has {
		t.Fatal("Report was not cached")
	}
}
```

Cache expirations follow the application's clock, so you can test expiration behavior using [time travel](testing.md#time-travel) instead of sleeping.
