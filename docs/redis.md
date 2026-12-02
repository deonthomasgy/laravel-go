> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Redis

- [Introduction](#introduction)
- [Configuration](#configuration)
    - [Clusters](#clusters)
- [Running commands](#running-commands)
    - [Choosing a connection](#choosing-a-connection)
    - [Other commands and return types](#other-commands-and-return-types)
- [Pipelines and transactions](#pipelines-and-transactions)
    - [Lua scripts](#lua-scripts)
- [Pub / Sub](#pubsub)
- [Blocking commands](#blocking-commands)
- [Lost connections](#lost-connections)
- [Adding connections at runtime](#adding-connections-at-runtime)

<a name="introduction"></a>
## Introduction

[Redis](https://redis.io) is an open source, in-memory key-value store that supports strings, hashes, lists, sets, and sorted sets, making it a great fit for shared counters, leaderboards, and distributed locks across multiple application servers. Laravel provides named Redis connections, configured similarly to [database connections](database.md), on top of the [`redis`](https://github.com/redis/go-redis) package.

Redis support is enabled through the `redis` Go feature, which is off by default. Enable it in your `go.mod`:

```toml
require github.com/deonthomasgy/laravel-go v0.1.0
```

Without the feature, the `github.com/deonthomasgy/laravel-go/framework/redis` module is not compiled. Enabling it also allows the [cache](cache.md#the-redis-store), [sessions](session.md#redis-sessions), and [queues](queues.md#redis) to store their data in Redis.

<a name="configuration"></a>
## Configuration

Your application's Redis settings live in `config.redis`, which is also fully compatible with Valkey, including managed Laravel Valkey on [Laravel Cloud](https://laravel.com/cloud). It defines two connections: `default`, which most code uses, and `cache`, which the cache store uses. Both read the same environment variables, with defaults preconfigured for a local Redis server:

| Connection | URL | Default database |
| --- | --- | --- |
| `default` | `REDIS_URL`, or `redis://127.0.0.1:6379` | `REDIS_DB`, or 0 |
| `cache` | `REDIS_URL`, or `redis://127.0.0.1:6379` | `REDIS_CACHE_DB`, or 1 |

The cache uses its own database, so clearing the cache doesn't erase your application's data. A database in the URL, such as the `2` in `redis://redis.internal:6379/2`, applies to both connections instead, so leave it out unless you want them to share one.

The URL also holds the scheme, the host, and any credentials. `redis://` connects over TCP, `rediss://` over TLS, and `redis+unix:///run/redis.sock` over a Unix socket:

```ini
REDIS_URL=rediss://app:secret@redis.internal:6380
```

Percent-encode the characters that mean something in a URL, such as `@`, `:`, `/`, and `#`, so the password `p@ss` becomes `p%40ss`.

When you need an additional Redis connection beyond `default` and `cache`, create a `config/redis.go` [configuration file](configuration.md#config-files). Start from `redis.ConfigFromEnv`, which already includes those two connections, and add yours. This one adds a `reports` connection on database 2:

```go
// config/redis.go
package config

import (
	"github.com/deonthomasgy/laravel-go/framework/config"
	"github.com/deonthomasgy/laravel-go/framework/redis"
)

func Redis(env config.Env) redis.Config {
	cfg := redis.ConfigFromEnv(env)

	cfg.AddConnection("reports", redis.ConnectionConfig{
		URL: "redis://reports.internal:6379",
		DB:  2,
	})

	return cfg
}
```

Then add the file to `config/config.go`:

```go
// config/config.go
package config
```

By default, connections use a 1-second connect timeout and a 5-second response timeout. You can override either on `ConnectionConfig`, such as `ResponseTimeout: 10 * time.Second`.

> [!WARNING]
> Queue keys, such as `queues:{default}`, and the keys you store yourself have no application prefix. If your production and staging environments share a Redis server, give each its own databases with `REDIS_DB` and `REDIS_CACHE_DB`. Otherwise one environment's queue workers run the other's jobs.

<a name="clusters"></a>
### Clusters

If your application uses a [Redis Cluster](https://redis.io/docs/latest/operate/oss_and_stack/management/scaling/), list one or more seed nodes in `config/redis.go` and the client will discover the rest of the topology automatically:

```go
redis.AddConnection("sessions", redis.ClusterConfig([]string{
	"redis://10.0.0.1:6379",
	"redis://10.0.0.2:6379",
}))
```

Redis Cluster supports only database `0`. Multi-key commands and transactions require all involved keys to live in the same hash slot, so group related keys with a hash tag such as `{user:42}:name` and `{user:42}:email`. Cluster connections do not support [Pub / Sub](#pubsub) or [blocking commands](#blocking-commands).

<a name="running-commands"></a>
## Running commands

Call everyday Redis commands directly on `github.com/deonthomasgy/laravel-go/framework/redis` to run them against your default connection. For example, this handler increments a post's view counter and returns the updated count:

```go
import (
	"fmt"
	"github.com/deonthomasgy/laravel-go/framework/httpx"
	"github.com/deonthomasgy/laravel-go/framework/redis"
)

func View(req *httpx.Request) *httpx.Response {
	id := req.Params["id"]
	views, err := redis.Incr(req.Context(), fmt.Sprintf("post:%s:views", id), 1)
	if err != nil {
		return httpx.JSONError(err, 500)
	}

	return httpx.JSON(views)
}
```

Each helper returns a concrete Go type, such as `*string` for `Get`, `[]string` for `LRange`, `int` for `Incr`, `bool` for `Exists`, and `map[string]string` for `HGetAll`. Looking up a missing key returns `nil` or an empty collection rather than an error:

```go
redis.Set(ctx, "name", "Taylor", 0)

name, err := redis.Get(ctx, "name").Result()
names, err := redis.LRange(ctx, "names", 5, 10).Result()
```

Top-level helpers cover strings and keys (`Get`, `set`, `SetEx`, `SetNX`, `del`, `Exists`, `expire`, `ttl`, `Incr`, `decr`), hashes (`hget`, `hset`, `hdel`, `HGetAll`), lists (`lpush`, `rpush`, `lpop`, `rpop`, `LRange`, `llen`), sets (`sadd`, `srem`, `smembers`, `sismember`), and sorted sets (`zadd`, `zrem`, `zrange`, `zscore`). To run any other Redis command on the default connection, import `Commands` and call it on `redis.Connection("")`:

```go
import "github.com/deonthomasgy/laravel-go/framework/redis"

r := redis.Connection("")

names, err := r.MGet(ctx, "user:1:name", "user:2:name").Result()
token, err := r.GetDel(ctx, "invite:42").Result()
```

To expire a key automatically, pass a duration such as `5.minutes()` to `SetEx` or `expire`:

```go
redis.Expire(ctx, "name", 5 * time.Minute)
```

Because Redis values are stored as strings, serialize structured Go types yourself when storing them. For example, these handlers store and retrieve a user's preferences as JSON:

```go
import (
	"encoding/json"
	"fmt"
	"github.com/deonthomasgy/laravel-go/framework/httpx"
	"github.com/deonthomasgy/laravel-go/framework/redis"
)

type Preferences struct {
	Theme string `json:"theme"`
}

func Update(req *httpx.Request) *httpx.Response {
	id := req.Params["id"]
	var preferences Preferences
	if err := json.NewDecoder(req.Body).Decode(&preferences); err != nil {
		return httpx.JSONError(err, 400)
	}

	jsonStr, _ := json.Marshal(preferences)
	redis.Set(req.Context(), fmt.Sprintf("user:%s:preferences", id), jsonStr, 0)

	return httpx.JSON(nil)
}

func Show(req *httpx.Request) *httpx.Response {
	id := req.Params["id"]
	val, err := redis.Get(req.Context(), fmt.Sprintf("user:%s:preferences", id)).Result()
	if err == redis.Nil {
		return httpx.JSON(nil)
	}

	var prefs Preferences
	json.Unmarshal([]byte(val), &prefs)
	return httpx.JSON(prefs)
}
```

<a name="choosing-a-connection"></a>
### Choosing a connection

Call `redis.Connection("")` to access the default connection, or `redis.Connection(name)` to access another configured connection:

```go
import "github.com/deonthomasgy/laravel-go/framework/redis"

reports := redis.Connection("reports")

reports.HSet(ctx, "report:42", "status", "done")
reports.Expire(ctx, "report:42", 3600 * time.Second)
```

Lookups are cheap and return a lightweight handle to the shared connection, so look connections up wherever you need them rather than storing them on structs. Laravel waits until your first command to connect to Redis, so you won't see connection errors until a command actually runs.

<a name="other-commands-and-return-types"></a>
### Other commands and return types

To decode a reply into a different type, such as raw bytes, invoke the command through `redis.Commands`:

```go
import "context"

import "github.com/deonthomasgy/laravel-go/framework/redis"
func Example(ctx context.Context) any {
conn, _ := redis.Connection()

var avatar []byte
_ = conn.Get(ctx, "avatar:42").Scan(&avatar)

return nil
}
```

For commands without a typed helper method, build the command with `Command`, attach arguments with `Arg`, and await it. Annotate the expected return type, or bind the reply with `_` to ignore it:

```go
info, err := redis.Do(ctx, "CLIENT", "INFO").String()
```

<a name="pipelines-and-transactions"></a>
## Pipelines and transactions

When you need to send many commands to Redis at once, use `pipeline` to batch them into a single round trip instead of awaiting each command individually. Redis executes pipelined commands in order, though commands from other clients may interleave between them. For example, this pipeline resets the view counters of a thousand posts (calling `ignore` on each command so its reply is discarded):

```go
import "github.com/deonthomasgy/laravel-go/framework/redis"

_ = redis.Connection("").Pipeline(ctx, func(pipe redis.Pipeliner) {
	for id := 1; id <= 1000; id++ {
		pipe.Set(ctx, fmt.Sprintf("post:%d:views", id), 0, 0)
	}
})
```

When your commands must execute atomically without other clients interleaving between them, use `transaction` instead. It sends all commands in a single `MULTI` / `EXEC` block and returns their results as a tuple:

```go
func Example(ctx context.Context) error {
	var userVisits, totalVisits int64
	_, err := redis.Connection("").Transaction(ctx, func(tx redis.Pipeliner) error {
		tx.Incr(ctx, "user_visits")
		tx.Incr(ctx, "total_visits")
		return nil
	})
	return err
}
```

Because Redis executes every command in a transaction together after receiving the entire block, one command cannot inspect the result of an earlier command in the same transaction. Use a Lua script when you need conditional logic based on intermediate values.

<a name="lua-scripts"></a>
### Lua scripts

Lua scripts execute atomically on the Redis server while allowing you to read values and branch on the results. Pass the script to `Eval`, attach key names with `Key` (exposed as `KEYS` in Lua) and additional arguments with `Arg` (exposed as `ARGV`). For example, this script increments one counter and also increments a second counter once the first exceeds five:

```go
import "github.com/deonthomasgy/laravel-go/framework/redis"

counter, err := redis.Connection("").Eval(ctx, `
	local counter = redis.call("incr", KEYS[1])

	if counter > 5 then
		redis.call("incr", KEYS[2])
	end

	return counter
`, []string{"first-counter", "second-counter"}).Int64()
```

To learn more about writing Redis scripts, check out the [Redis Lua scripting documentation](https://redis.io/docs/latest/develop/programmability/eval-intro/).

<a name="pubsub"></a>
## Pub / Sub

Redis Pub / Sub lets one process broadcast messages to any number of listening processes. For example, a handler may publish an event when an order ships so every process subscribed to the `orders` channel receives it. Call `Publish` with any `json.Marshaler` value; strings and numbers are sent as plain text, while structs are serialized as JSON:

```go
import "context"

import (

	"github.com/deonthomasgy/laravel-go/framework/redis"
)
func Example(ctx context.Context) any {
type OrderShipped struct {
	ID int64 `json:"id"`
}

conn, _ := redis.Connection()
_ = conn.Publish(ctx, "orders", OrderShipped{ID: 42})
_ = conn.Publish(ctx, "news", "We're open")

return nil
}
```

Calling `subscribe` opens a dedicated connection and returns an asynchronous stream of incoming messages. Because a subscriber listens indefinitely until stopped, run it inside a [console command](console.md):

```go
import "github.com/deonthomasgy/laravel-go/framework/redis"

sub := redis.Connection("").Subscribe(ctx, "orders")
defer sub.Close()

for msg := range sub.Channel() {
	var order OrderShipped
	msg.ScanJSON(&order)

	// Handle the shipped order...
}
```

Each `Message` provides these methods:

| Method | Returns |
| --- | --- |
| `channel()` | The channel the message was published on |
| `pattern()` | The pattern it matched for a pattern subscription, or `nil` |
| `body()` | The raw message bytes as published |
| `text()` | The message payload as UTF-8 text |
| `ScanJSON(&val)` | The message payload deserialized from JSON |

You may pass a slice such as `&["orders", "refunds"]` to subscribe to multiple channels at once, or call `psubscribe("users.*")` to subscribe to every channel matching a glob pattern. Dropping the stream unsubscribes automatically.

If a subscription loses its connection, it attempts to reconnect for up to 30 seconds before ending the stream and exiting your `while let` loop. Because Redis does not buffer messages while a subscriber is disconnected, messages published during a reconnect are lost. For guaranteed delivery, use a [queue](queues.md) instead.

<a name="blocking-commands"></a>
## Blocking commands

By default, every request shares a single multiplexed connection per named Redis connection. Running a blocking command such as `BLPOP` on that shared connection would stall other requests waiting on it, and `WATCH` would interfere with other requests' transactions. Run blocking commands on a dedicated connection instead.

For example, this worker waits up to 5 seconds for an item on the `uploads` list, returning the list name and item or `nil` on timeout:

```go
import (
	"time"
	"github.com/deonthomasgy/laravel-go/framework/redis"
)

worker := redis.Connection("").Dedicated(ctx)

upload, err := worker.BLPop(ctx, 5 * time.Second, "uploads").Result()
```

`dedicated` opens a standalone connection to the same server and database with no response timeout and closes it when dropped. Dedicated connections do not reconnect automatically, so open a new one if an error occurs.

<a name="lost-connections"></a>
## Lost connections

When Redis restarts or fails over, Laravel automatically opens a fresh connection on the next command. Read commands such as `GET` that were in flight when the connection dropped are retried once, while write commands return an error because the server may already have executed them.

Some Redis servers and proxies close idle connections. If the server hasn't answered for over five seconds, Laravel sends a `PING` before the next command. If the connection is lost, Laravel opens a new one before sending the command.

<a name="adding-connections-at-runtime"></a>
## Adding connections at runtime

When a Redis connection's URL is not known until startup, such as a connection loaded from your database, you may add or replace connections inside a `booted` hook in `main.go`:

```go
import (
	"context"
	"github.com/deonthomasgy/laravel-go/framework/foundation"
	"github.com/deonthomasgy/laravel-go/framework/redis"
)

app.Booted(func(ctx context.Context, app *foundation.Application) error {
	redis.Invoke(app).AddConnection(
		"reports",
		redis.ConnectionConfig{URL: "redis://reports.internal:6379"},
	)

	return nil
})
```

You can also call `redis.Manager().AddConnection(value)` and `redis.Manager().RemoveConnection(value)` directly from handlers or console commands. Any requests already using a replaced or removed connection will finish normally, and the old connection closes once they're done. Because registered connections stay in memory until removed, be sure to call `RemoveConnection` when retiring dynamic connections such as per-tenant servers.
