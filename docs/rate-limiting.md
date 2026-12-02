> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Rate Limiting

- [Introduction](#introduction)
    - [Cache configuration](#cache-configuration)
- [Throttling routes](#throttling-routes)
    - [How requests are counted](#how-requests-are-counted)
    - [Several limits](#several-limits)
    - [One limit for every client](#one-limit-for-every-client)
    - [Choosing a limit for each request](#choosing-a-limit-for-each-request)
    - [Responses](#responses)
- [Limiting your own code](#limiting-your-own-code)
    - [Counting only some attempts](#counting-only-some-attempts)
    - [Outside a request](#outside-a-request)
- [Testing](#testing)

<a name="introduction"></a>
## Introduction

Rate limiting lets you cap how often an action can occur within a given time window. For example, you might allow each user to post 60 messages per minute. Once a user exceeds that limit, Laravel rejects subsequent requests with a `429 Too Many Requests` response.

Rate limits also help protect your application from brute-force login attempts, keep high-volume API clients from degrading performance for other users, and keep background jobs within third-party API quotas.

<a name="cache-configuration"></a>
### Cache configuration

Laravel tracks rate limit attempts in your default [cache store](cache.md). The memory, database, and Redis stores all support rate limiting. Because the memory store is local to a single process and resets on restart, use it only for local development and tests. In production, use the database or Redis store so rate limit counters persist across deploys and are shared across all application servers.

<a name="throttling-routes"></a>
## Throttling routes

To limit how often clients can access a route, attach the `Throttle` middleware in your route file. For example, this route allows up to 60 messages per minute from each client:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/ratelimit"
	"github.com/deonthomasgy/laravel-go/framework/routing"
)

func RegisterRoutes(route *routing.Router) {
	route.Post("/messages", messages.Store).Use(ratelimit.Throttle(60))
}
```

Alongside `PerMinute`, `Throttle` offers `PerSecond`, `PerHour`, `PerDay`, and `per` with a custom span such as `ratelimit.Throttle(100, 5 * time.Minute)`. You can also construct a `Throttle` from a [`Limit`](#limiting-your-own-code) with `ratelimit.New(limit)`.

Limits do not reset all at once at the end of a window. Instead, Laravel uses a [token bucket](https://en.wikipedia.org/wiki/Token_bucket) algorithm: a client can burst through its allowance immediately and then regains capacity steadily over time. With a limit of 60 requests per minute, a client that sends 60 requests in a few seconds can make its next request roughly one second later, and one more each second after that.

Because `Throttle` is standard [middleware](middleware.md), you can apply it to route groups or middleware stacks. To rate limit every route in your API, append a throttle to the `api` middleware group in `main.go`:

```go
foundation.New(func(app *foundation.Application) {
	app.WithMiddleware(func(middleware *middleware.Collection) {
		middleware.API(func(api *middleware.Group) {
			api.Append(ratelimit.Throttle(60))
		})
	})
})
```

Routes configured with the same limit share a counter per client. For example, a client that sends 60 requests to `/messages` above has also exhausted its quota on any other route throttled at `PerMinute(60)`. To isolate a route under its own counter, give the throttle a bucket name:

```go
route.Post("/uploads", uploads.Store).Use(ratelimit.Throttle(60).Bucket("uploads"))
```

If a route sits inside multiple groups that each define a throttle, every throttle evaluates the request. To exclude a route from an inherited throttle, such as a health check endpoint polled by your monitoring service, use [`WithoutMiddleware`](middleware.md#excluding-middleware):

```go
route.Get("/status", status.Show).WithoutMiddleware(ratelimit.Throttle)
```

<a name="how-requests-are-counted"></a>
### How requests are counted

Throttles track a separate counter for each client. For authenticated users, Laravel keys the counter by user ID so all of their requests share one limit across devices and IP addresses. For guests, Laravel keys the counter by IP address as resolved by your [trusted proxies](middleware.md#trusting-proxies).

Laravel resolves the authenticated user from the session or from a [request guard](authentication.md#request-guards) such as an `ApiTokens` guard. Because request guards authenticate inside `auth.Authenticate`, attach `Throttle` after it so the throttle can identify the user rather than falling back to their IP address:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/auth"
	"github.com/deonthomasgy/laravel-go/framework/ratelimit"
)

route.Get("/api/me", users.Me).
	Use(auth.Authenticate("api_tokens")).
	Use(ratelimit.Throttle(60))
```

<a name="several-limits"></a>
### Several limits

Sometimes a single window isn't enough. For example, an export route might permit bursts of 10 exports per minute while capping total usage at 100 per day. Chain additional limits with `and`; a request is allowed only when it satisfies every limit:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/ratelimit"
	"github.com/deonthomasgy/laravel-go/framework/routing"
)

route.Prefix("/exports").
	Use(ratelimit.Throttle(10).And(ratelimit.PerDay(100))).
	Group(func(route *routing.Router) {
		// ...
	})
```

<a name="one-limit-for-every-client"></a>
### One limit for every client

Some limits protect your application globally rather than per user, such as capping total sign-ups per minute across all traffic. Call `global` to share one counter across every client, and assign a bucket name so it doesn't collide with other global throttles:

```go
route.Post("/signups", signups.Store).Use(ratelimit.Throttle(1000).Bucket("signups").Global())
```

<a name="choosing-a-limit-for-each-request"></a>
### Choosing a limit for each request

When the appropriate limit depends on the caller, such as offering higher API quotas on paid plans, write a [`routing.Middleware` function](middleware.md#defining-middleware) that constructs a `Throttle` dynamically and delegates to its `handle` method.

For example, suppose each `User` is a member of a `Team` whose plan sets `APIRequestsPerMinute`. This middleware calls `by` to share a per-team limit across all members of a signed-in user's team, and falls back to a lower per-IP limit for guests:

```go
import (
	"fmt"

	"github.com/deonthomasgy/laravel-go/framework/auth"
	"github.com/deonthomasgy/laravel-go/framework/httpx"
	"github.com/deonthomasgy/laravel-go/framework/ratelimit"
	"github.com/deonthomasgy/laravel-go/framework/routing"
	"github.com/deonthomasgy/laravel-go/app/models"
)

func ThrottleAPI(next routing.Handler) routing.Handler {
	return func(request *httpx.Request) *httpx.Response {
		user := auth.User(request)

		if user != nil {
			team, err := models.TeamFindOrFail(request.Context(), user.TeamID)
			if err != nil {
				return httpx.JSONError(err, 500)
			}

			return ratelimit.Throttle(team.APIRequestsPerMinute).
				By(fmt.Sprintf("team:%d", team.ID)).
				Handle(request, next)
		}

		return ratelimit.Throttle(10).Handle(request, next)
	}
}
```

Whereas `bucket` names the feature or group of routes being counted, `by` chooses who the counter tracks in place of the authenticated user or IP address, and `global` shares one counter across all clients. You may combine `bucket` and `by` to keep separate counters per feature for the same key, or to carry over a team's usage when their plan limit changes.

Then attach `ThrottleAPI` to your routes or route groups:

```go
import (
	"github.com/deonthomasgy/laravel-go/app/http/handlers/projects"
	"github.com/deonthomasgy/laravel-go/app/http/middleware"
	"github.com/deonthomasgy/laravel-go/framework/routing"
)

func RegisterRoutes(route *routing.Router) {
	route.Prefix("/api").Use(middleware.ThrottleAPI).Group(func(route *routing.Router) {
		route.Get("/projects", projects.Index)
		route.Post("/projects", projects.Store)
	})
}
```

<a name="responses"></a>
### Responses

Laravel includes two headers on every response from a throttled route indicating the configured limit and remaining attempts:

```text
X-RateLimit-Limit: 60
X-RateLimit-Remaining: 42
```

Requests that exceed the limit never reach your handler. Instead, Laravel returns a `429 Too Many Requests` response with a `Retry-After` header indicating how many seconds the client should wait before retrying.

Because the `429` response is produced from a `TooManyAttempts` [error](errors.md), Laravel renders JSON for API requests and an error page for browser requests. To render a custom response, such as an Inertia page showing the remaining wait time, register a renderer for `TooManyAttempts` in `main.go`. Laravel still attaches the rate limit headers automatically:

```go
import "github.com/deonthomasgy/laravel-go/framework/ratelimit"

foundation.New(func(app *foundation.Application) {
	app.WithErrors(func(errors *errors.Handler) {
		errors.Render(func(err *ratelimit.TooManyAttempts, request *httpx.Request, status int) *httpx.Response {
			seconds := err.RetryAfter().Seconds()
			if seconds < 1 {
				seconds = 1
			}

			return request.Inertia().
				Render("Errors/TooManyAttempts", map[string]any{"seconds": seconds}).
				Status(status)
		})
	})
})
```

<a name="limiting-your-own-code"></a>
## Limiting your own code

Not every rate limit belongs on an entire route. You might limit a user to sending 5 messages per minute inside a broader handler, or throttle calls to a third-party API from a background job. For these cases, call the functions in `ratelimit` directly. Each function accepts a key string identifying what you are limiting, such as `messages:` followed by the user's ID. Because each key tracks one counter, use distinct keys if you want to enforce multiple windows against the same action.

`attempt` records an attempt and checks whether it falls within the limit. It returns a nested result: the outer `(value, error)` reports cache errors, while the inner `(value, error)` returns `Ok(Quota)` when allowed or `Err(TooManyAttempts)` when throttled. In a handler, `??` unwraps both so a throttled call produces the same `429` response as `Throttle`:

```go
import (
	"fmt"
	"github.com/deonthomasgy/laravel-go/framework/httpx"
	"github.com/deonthomasgy/laravel-go/framework/ratelimit"
)

func Store(request *httpx.Request) *httpx.Response {
	user := auth.User(request)

	if err := ratelimit.Attempt(request.Context(), fmt.Sprintf("messages:%d", user.ID), ratelimit.PerMinute(5)); err != nil {
		return httpx.JSONError(err, 429)
	}

	// Send the message...

	return httpx.Redirect().Back()
}
```

<a name="counting-only-some-attempts"></a>
### Counting only some attempts

Sometimes only failed attempts should count against a limit. On a login form, for example, you want to throttle repeated wrong passwords without counting successful logins. Call `check` to verify remaining capacity without incrementing the counter, call `hit` only when an attempt fails, and call `clear` to reset the counter on success.

This login handler allows 5 failed attempts per minute per email address and IP address, clearing the counter once the user signs in:

```go
import (
	"fmt"
	"strings"
	"github.com/deonthomasgy/laravel-go/framework/auth"
	"github.com/deonthomasgy/laravel-go/framework/httpx"
	"github.com/deonthomasgy/laravel-go/framework/ratelimit"
)

type Login struct {
	Email    string `validate:"required,email"`
	Password string `validate:"required"`
}

func LoginHandler(request *httpx.Request) *httpx.Response {
	var input Login
	if err := request.Validate(&input); err != nil {
		return httpx.JSONError(err, 422)
	}

	limit := ratelimit.PerMinute(5)
	key := fmt.Sprintf("login:%s|%s", strings.ToLower(input.Email), request.IP())

	if err := ratelimit.Check(request.Context(), key, limit); err != nil {
		return httpx.JSONError(err, 429)
	}

	if err := auth.Attempt(request.Context(), input.Email, input.Password); err != nil {
		ratelimit.Hit(request.Context(), key, limit)
		return httpx.JSONError(err, 401)
	}

	ratelimit.Clear(request.Context(), key)

	return httpx.Redirect().Intended("dashboard.show")
}
```

The handler extracts [`ValidRequest`](validation.md#reading-the-request-with-the-input) instead of `Valid` so it has access to both the validated `Login` fields and the client's IP address on the underlying request.

<a name="outside-a-request"></a>
### Outside a request

Inside a [queued job](queues.md), propagating `TooManyAttempts` with `??` automatically releases the job back onto the queue until the rate limit allows it to run instead of failing the job. For example, this job stays within a mail provider's limit of 14 sends per second:

```go
import (
	"context"
	"time"
	"github.com/deonthomasgy/laravel-go/framework/ratelimit"
)

type SendNewsletter struct {
	UserID int64
}

func (j SendNewsletter) Options() queue.Options {
	return queue.Options{RetryFor: 1 * time.Hour}
}

func (j SendNewsletter) Handle(ctx context.Context) error {
	if err := ratelimit.Attempt(ctx, "newsletter", ratelimit.PerSecond(14)); err != nil {
		return err
	}

	// Send the newsletter...

	return nil
}
```

Because a rate-limited job may be released many times before running, configure `RetryFor` rather than a fixed `tries` count. If the next available slot falls past the job's `RetryFor` window, Laravel fails the job immediately with `TooManyAttempts` rather than letting it wait. To also cap genuine failures while allowing releases, configure `MaxErrors` as described in [limiting errors](queues.md#limiting-errors).

If you want custom behavior when a job hits a rate limit, such as deleting it, match on the inner result instead of using `??`:

```go
import "github.com/deonthomasgy/laravel-go/framework/queue"

func (j SendNewsletter) Handle(ctx context.Context, attempt *queue.Attempt) error {
	if err := ratelimit.Attempt(ctx, "newsletter", ratelimit.PerSecond(14)); err != nil {
		attempt.Delete()
		return nil
	}

	// Send the newsletter...

	return nil
}
```

<a name="testing"></a>
## Testing

Each test runs with an isolated application and in-memory cache, so rate limit counters never leak between tests. To verify that limits recover as time passes, [travel forward in time](testing.md#time-travel) instead of sleeping:

```go
import (
	"testing"
	"time"
	"github.com/deonthomasgy/laravel-go/framework/ratelimit"
	"github.com/deonthomasgy/laravel-go/framework/testing"
)

func TestMessagesAreThrottled(t *testing.T) {
	app := testing.NewApp()

	for i := 0; i < 60; i++ {
		app.Post("/messages").Send().AssertStatus(200)
	}

	app.Post("/messages").Send().
		AssertStatus(429).
		AssertHeader("X-RateLimit-Remaining", "0").
		AssertError(ratelimit.TooManyAttempts{})

	app.Travel(2 * time.Minute)

	app.Post("/messages").Send().AssertStatus(200)
}
```

Test requests originate from `127.0.0.1` by default. Use `WithIP` to simulate multiple guest clients, or `ActingAs` to test per-user limits:

```go
app.Post("/messages").WithIP("203.0.113.7").Send().AssertStatus(200)

app.Post("/messages").ActingAs(user).Send().AssertStatus(200)
```
