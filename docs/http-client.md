> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# HTTP Client

- [Introduction](#introduction)
- [Making requests](#making-requests)
    - [Responses](#responses)
    - [Request data](#request-data)
    - [Attaching files](#attaching-files)
    - [Headers](#headers)
    - [Authentication](#authentication)
    - [Base URLs and reusable requests](#base-urls-and-reusable-requests)
    - [URL parameters](#url-parameters)
    - [Timeouts](#timeouts)
    - [Retries](#retries)
    - [Error handling](#error-handling)
- [Concurrent requests](#concurrent-requests)
- [Streaming responses](#streaming-responses)
    - [Server-sent events](#server-sent-events)
- [Configuring the client](#configuring-the-client)
    - [Transport options](#transport-options)
    - [Dedicated clients](#dedicated-clients)
- [Logging](#logging)
- [Testing](#testing)
    - [Faking responses](#faking-responses)
    - [Response sequences](#response-sequences)
    - [Fake callbacks](#fake-callbacks)
    - [Faking streamed responses](#faking-streamed-responses)
    - [Inspecting requests](#inspecting-requests)
    - [Stray requests](#stray-requests)

<a name="introduction"></a>
## Introduction

Laravel provides an expressive HTTP client built on [net/http](https://pkg.go.dev/net/http) for making outgoing requests to external APIs and web services. It comes with sensible timeouts, configurable retries, and first-class error handling, and lets you fake outgoing responses in tests so your suite never touches the network.

All client functions and types live in the `github.com/deonthomasgy/laravel-go/framework/http/client` module.

<a name="making-requests"></a>
## Making requests

Start a request with `get`, `post`, `put`, `patch`, `delete`, or `head`, chain any options, and await it:

```go
import "github.com/deonthomasgy/laravel-go/framework/http/client"

response, err := client.Get("https://example.com/users")
```

Awaiting sends the request and reads the entire response body. HTTP error statuses such as `404` or `500` still return `Ok(response)`; `?` fails only when the request could not be sent or timed out. To turn non-2xx statuses into errors automatically, see [error handling](#error-handling).

You may send requests from handlers, console commands, queued jobs, and listeners. Inside tasks you spawn yourself, use [`go func() { work() }()`](tasks.md#spawned-tasks) rather than `go func() { work() }()` so the task inherits your application's HTTP client context.

<a name="responses"></a>
### Responses

`Response` provides the following methods for inspecting the server's reply:

| Method | Returns |
| --- | --- |
| `status()` | The `StatusCode`, which compares directly with integers (`response.status() == 404`). |
| `successful()` | `true` for 2xx status codes. |
| `redirect()` | `true` for 3xx status codes. |
| `failed()` | `true` for 4xx or 5xx status codes. |
| `IsClientError()`, `IsServerError()` | `true` for 4xx or 5xx status codes respectively. |
| `header("x-name")` | The header value as `*string`. |
| `headers()` | All response headers as `&HeaderMap`. |
| `url()` | The final URL after following redirects. |
| `bytes()`, `text()` | The response body as `&Bytes` or `string`. |
| `JSON(&v)` | The body deserialized from JSON as `(T, error)`. |

Because the body is already buffered when the request resolves, `json()` and `text()` are synchronous. Decode JSON into your own struct or into `map[string]any` when you only need a few fields:

```go
import "github.com/deonthomasgy/laravel-go/framework/http/client"

type GitHubUser struct {
	Login string `json:"login"`
	Name  string `json:"name"`
}

func Example(ctx context.Context) error {
	var user GitHubUser
	if err := client.Get(ctx, "https://api.github.com/users/taylorotwell").UnmarshalJSON(&user); err != nil {
		return err
	}

	var raw map[string]any
	if err := client.Get(ctx, "https://api.github.com/users/taylorotwell").UnmarshalJSON(&raw); err != nil {
		return err
	}
	_ = raw["name"]
	return nil
}
```

<a name="request-data"></a>
### Request data

Use `json` to send any `json.Marshaler` value as a JSON request body:

```go
import "github.com/deonthomasgy/laravel-go/framework/http/client"

client.Post("https://example.com/users").
    JSON(map[string]any{ "name": "Steve", "role": "Network Administrator" })
```

Use `query` to append query string parameters from key-value pairs, a `json!` object, or a `json.Marshaler` struct (omitting `nil` fields automatically):

```go
import "github.com/deonthomasgy/laravel-go/framework/http/client"

type Search struct {
	Q    string  `json:"q"`
	Page uint32  `json:"page"`
	Sort *string `json:"sort"`
}

func Example(ctx context.Context) {
	client.Get(ctx, "https://example.com/users",
		client.WithQuery(map[string]string{"name": "Taylor", "role": "admin"}),
	)
	client.Get(ctx, "https://example.com/users",
		client.WithQuery(map[string]any{"name": "Taylor", "page": 2}),
	)
	client.Get(ctx, "https://example.com/search",
		client.WithQuery(Search{Q: "laravel", Page: 2, Sort: nil}),
	)
}
```

Because Go arrays require uniform element types, use `json!` or a `json.Marshaler` struct when mixing value types, or chain multiple `.query(..)` calls.

Use `form` to send URL-encoded form bodies, `body` to send a raw body with an explicit content type, or `BodyFile` to stream a file directly from disk without buffering it in memory:

```go
client.Post("https://example.com/users").
    Form(map[string]string{ "name": "Sara", "role": "Privacy Consultant" })

client.Put("https://example.com/notes/1").
    Body("Remember the milk.", "text/plain")

client.Put("https://example.com/backups/latest").
    BodyFile("storage/app/backup.zip", "application/zip")
```

<a name="attaching-files"></a>
### Attaching files

Send multipart file uploads with `attach`, passing the form field name and an `Attachment`. Any `form` fields are included alongside the attached files:

```go
import "github.com/deonthomasgy/laravel-go/framework/http/client"

client.Post("https://example.com/reports").
    Attach("report", client.NewAttachment().FromPath("storage/app/reports/q3.pdf")).
    Form(map[string]string{ "quarter": "Q3" })
```

`client.NewAttachment().FromPath` streams a file from disk, resolving relative paths against your application's base path. `client.NewAttachment().FromData(bytes, "avatar.png")` sends in-memory bytes under the given filename. Content types are inferred from the filename unless you override the filename or MIME type using `named` and `mime`:

```go
client.NewAttachment().
    FromPath("storage/app/exports/1234.tmp").
    Named("export.csv").
    Mime("text/csv")
```

You can also forward an incoming `UploadedFile` directly from a handler:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/http/client"
)

type StorePhoto struct {
    Photo httpx.UploadedFile `validate:"required,image"`
}

func Store(request *httpx.Request) *httpx.Response {
    var form StorePhoto
    if err := request.Validate(&form); err != nil {
        return httpx.Redirect().Back()
    }

    _, err := client.Post("https://storage.example.com/photos").
        Attach("photo", form.Photo).
        Send()

    if err != nil {
        return httpx.JSONError(err, 500)
    }

    return httpx.Redirect().Back()
}
```

Forward uploaded files inside the request handler itself rather than in a queued job or background task, because Laravel [cleans up temporary uploads](requests.md#keeping-uploaded-files) once the request completes.

<a name="headers"></a>
### Headers

Add individual headers with `header` or multiple headers at once with `headers`. Setting a header replaces any earlier header of the same name:

```go
import "github.com/deonthomasgy/laravel-go/framework/http/client"

client.Post("https://example.com/users").
    Headers(map[string]string{ "x-tenant": "acme", "x-locale": "en" }).
    Header("idempotency-key", "user-1234").
    JSON(map[string]any{ "name": "Taylor" })
```

Set the `Accept` header using `accept` or the `AcceptJSON` shorthand:

```go
client.Get("https://example.com/users").AcceptJSON()

client.Get("https://example.com/reports/monthly").
    Accept("text/csv")
```

<a name="authentication"></a>
### Authentication

You may authenticate outgoing requests using bearer tokens or HTTP basic authentication. To attach a bearer token to the request's `Authorization` header (`Authorization: Bearer <token>`), use the `token` method:

```go
import "github.com/deonthomasgy/laravel-go/framework/http/client"

response, err := client.Get("https://api.github.com/user").
    Token("your-token")
```

You may specify HTTP basic authentication credentials using the `BasicAuth` method, which Base64-encodes the username and password into an `Authorization: Basic` header:

```go
import "github.com/deonthomasgy/laravel-go/framework/http/client"

response, err := client.Get("https://example.com/user").
    BasicAuth("taylor@laravel.com", "secret")
```

For APIs that expect a custom authentication scheme or an API key header, pass the header directly with `header`:

```go
import "github.com/deonthomasgy/laravel-go/framework/http/client"

response, err := client.Get("https://api.example.com/events").
    Header("x-api-key", "your-api-key")
```

In production applications, keep API keys and tokens out of your source code by storing them in a [custom config section](configuration.md#your-own-config-sections) and injecting that section into your handler or service:

```go
// config/services.go
package config

type GitHub struct {
    Token string `env:"GITHUB_TOKEN,required"`
}
```

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/http/client"
    "github.com/deonthomasgy/laravel-go/framework/config"
)

func Show(request *httpx.Request, conf *config.Config) *httpx.Response {
    var github GitHub
    conf.Section(&github)

    response, err := client.Get("https://api.github.com/user").
        Token(github.Token)

    if err != nil {
        return httpx.JSONError(err, 500)
    }

    return httpx.Text(response.String())
}
```

Laravel automatically marks `Authorization`, `Proxy-Authorization`, and `Cookie` header values as sensitive so they are redacted from debug output.

<a name="base-urls-and-reusable-requests"></a>
### Base URLs and reusable requests

When calling the same API from multiple places, build a reusable `PendingRequest` template with `client.BaseURL`. Configure shared headers, tokens, and error handling once, then call `get`, `post`, and other verb methods with relative paths:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/http/client"
)

func github(conf GitHub) *client.PendingRequest {
    return client.BaseURL("https://api.github.com").
        Token(conf.Token).
        AcceptJSON().
        EnsureSuccessful()
}

func Show(request *httpx.Request) *httpx.Response {
    var conf GitHub
    request.Config().Section(&conf)
    gh := github(conf)

    var user any
    gh.Get("/user").JSON(&user)

    var repositories any
    gh.Get("/user/repos").
        Query(map[string]any{ "per_page": 100 }).
        JSON(&repositories)

    return httpx.JSON(map[string]any{
        "user": user,
        "repositories": repositories,
    })
}
```

<a name="url-parameters"></a>
### URL parameters

Avoid interpolating user input into URLs with `format!`, since values like `../admin` can alter the target path. Instead, use `{name}` placeholders and pass values via `URLParameters`, which percent-encodes each parameter as a single path segment:

```go
import "github.com/deonthomasgy/laravel-go/framework/http/client"

client.Get("https://api.github.com/repos/{owner}/{repo}").
    URLParameters(map[string]string{ "owner": "laravel", "repo": "framework" })
```

`URLParameters` accepts pairs or a `json.Marshaler` struct like `query`. Use `{+name}` to expand a parameter without path-segment encoding, such as a full base URL.

<a name="timeouts"></a>
### Timeouts

By default, requests wait up to 30 seconds for the full response and 10 seconds to establish a connection. Override the limit on a single request with `timeout`:

```go
import (
    "time"
    "github.com/deonthomasgy/laravel-go/framework/http/client"
)

client.Get("https://example.com").Timeout(3 * time.Second)
```

A timed-out request returns `client.ErrConnection` where `err.IsTimeout()` is `true`. To change defaults application-wide, [configure the client](#configuring-the-client).

<a name="retries"></a>
### Retries

If you would like the HTTP client to automatically retry a request when a connection or non-2xx error occurs, use the `retry` method. Pass the maximum number of attempts along with either a fixed delay or a `client.BackoffExponential` delay between attempts:

```go
import (
    "time"
    "github.com/deonthomasgy/laravel-go/framework/http/client"
)

client.Post("https://example.com/webhooks").
    JSON(map[string]any{ "event": "order.shipped" }).
    Retry(3, 100 * time.Millisecond)

client.Get("https://example.com").
    Retry(5, client.BackoffExponential(100 * time.Millisecond))
```

If every attempt fails, the client returns the final attempt's error.

When a `429` or `503` response includes a `Retry-After` header (either seconds or an HTTP date), Laravel waits at least that long before retrying, provided the wait fits within the request's [timeout](#timeouts) or `TotalTimeout`. If the requested delay exceeds the remaining budget, the client stops retrying immediately and returns the error so you can handle it or re-queue the work.

Because each attempt uses its own [timeout](#timeouts), multiple retries can exceed your handler's latency budget. Use `TotalTimeout` to cap the combined duration of all attempts and backoff delays:

```go
import (
    "time"
    "github.com/deonthomasgy/laravel-go/framework/http/client"
)

client.Get("https://api.github.com/users/taylorotwell").
    Timeout(2 * time.Second).
    Retry(5, client.BackoffExponential(200 * time.Millisecond)).
    TotalTimeout(5 * time.Second)
```

With `TotalTimeout(5 * time.Second)`, a 3-second `Retry-After` is honored when 3 seconds remain even though each individual attempt is capped at 2 seconds, while a 24-hour `Retry-After` fails immediately.

To retry only specific errors, pass a predicate to `RetryWhen` (attempts are 1-indexed):

```go
import (
    "time"
    "github.com/deonthomasgy/laravel-go/framework/http/client"
)

client.Get("https://example.com").
    Retry(3, 100 * time.Millisecond).
    RetryWhen(func(err error, attempt int) bool {
        return client.IsConnectionError(err)
    })
```

> [!WARNING]
> Retrying resends the same HTTP request. Only retry idempotent operations or requests protected by an idempotency key.

<a name="error-handling"></a>
### Error handling

By default, 4xx and 5xx responses return `Ok(response)`. Call `EnsureSuccessful` to convert any non-2xx status into `client.ErrStatus`:

```go
import "context"

import "github.com/deonthomasgy/laravel-go/framework/http/client"
func Example(ctx context.Context) any {
var user any
err := client.Get(ctx, "https://api.github.com/users/taylorotwell", client.EnsureSuccessful()).UnmarshalJSON(&user)

return nil
}
```

You may also call `resp.EnsureSuccessful()` after inspecting a response.

`error` classifies failures into four variants:

| Variant | Cause |
| --- | --- |
| `client.ErrConnection` | No response arrived (unreachable host, TLS failure, or timeout). |
| `client.ErrStatus` | Non-2xx status returned with `EnsureSuccessful` or `retry`. Call `error.response()` to inspect it. |
| `client.ErrDecode` | `json()` could not deserialize the body into the target type. |
| `client.ErrInvalid` | Request could not be constructed (invalid URL or header). |

Match on `error` to handle specific failure cases:

```go
import "github.com/deonthomasgy/laravel-go/framework/http/client"

resp, err := client.Get("https://api.github.com/users/taylorotwell").
    EnsureSuccessful().
    Send()

if err != nil {
    if client.IsTimeout(err) {
        // ...
    } else if client.IsStatusError(err) && resp.Status() == 404 {
        // ...
    } else {
        return err
    }
} else {
    // ...
}
```

When converted via `?` into `error` and returned from a handler, Laravel [reports](errors.md) the failure and responds with `500`, logging the URL and beginning of the response body:

```text
the HTTP request to https://api.example.com/users returned 404 Not Found: {"message":"Not found"}
```

<a name="concurrent-requests"></a>
## Concurrent requests

When you need responses from multiple independent endpoints, send them concurrently with [`errgroup.Group`](tasks.md#concurrent-operations) by calling `.send()` to obtain each request's future:

```go
import "context"

import (

    "golang.org/x/sync/errgroup"
    "github.com/deonthomasgy/laravel-go/framework/http/client"
)
func Example(ctx context.Context) any {
g, ctx := errgroup.WithContext(ctx)
var repository, release *client.Response

g.Go(func() (err error) {
    repository, err = client.Get(ctx, "https://api.github.com/repos/laravel/framework")
    return
})

g.Go(func() (err error) {
    release, err = client.Get(ctx, "https://api.github.com/repos/laravel/framework/releases/latest")
    return
})

err := g.Wait()

return nil
}
```

To bound concurrency across many requests, wrap them in a stream with `.buffered(limit)`, which preserves input order:

```go
import "github.com/deonthomasgy/laravel-go/framework/http/client"

orgs := []string{"laravel", "symfony", "go-lang"}
responses := make([]*client.Response, len(orgs))

// Using a simple worker pool or parallel loop
client.Pool(5).Map(orgs, func(org string) *client.Response {
    resp, _ := client.Get(ctx, "https://api.github.com/orgs/{org}",
        client.WithParams(map[string]string{ "org": org }),
    )
    return resp
})
```

<a name="streaming-responses"></a>
## Streaming responses

For large downloads or streaming APIs (such as AI chat completions), call `stream()` instead of awaiting the full body into memory. `stream()` resolves to a `StreamedResponse` as soon as response headers arrive.

Call `chunks()` to iterate over the response body one chunk of bytes at a time:

```go
import "github.com/deonthomasgy/laravel-go/framework/http/client"

stream, err := client.Get("https://example.com/exports/orders.csv").
    EnsureSuccessful().
    Stream()

defer stream.Close()
for {
    chunk, err := stream.Next()
    if err != nil { break }
    // Process chunk...
}
```

You can also pipe `chunks()` directly into [file storage](filesystem.md#streaming-large-files) without buffering the download in memory:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/http/client"
    "github.com/deonthomasgy/laravel-go/framework/storage"
)

stream, _ := client.Get("https://example.com/exports/orders.csv").
    EnsureSuccessful().
    Stream()

storage.Disk("local").WriteStream("exports/orders.csv", stream)
```

`StreamedResponse` exposes the same `status()`, `header()`, and status helpers as `Response`. Consume its body once using `chunks()` for raw bytes, `events()` for [server-sent events](#server-sent-events), or `Response()` to buffer the remainder into a regular `Response`.

While streaming, the request [timeout](#timeouts) applies per chunk read rather than to the entire stream, so active long-lived streams do not time out.

<a name="server-sent-events"></a>
### Server-sent events

Many AI and realtime APIs stream responses as [server-sent events](https://developer.mozilla.org/en-US/docs/Web/API/Server-sent_events/Using_server-sent_events). Calling `events()` yields each completed event, exposing `data()` and `json()`.

For example, this handler proxies a streaming OpenAI completion to the browser as an [`EventStream`](responses.md#event-streams) response:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/http/client"
    "github.com/deonthomasgy/laravel-go/framework/http/sse"
)

func Chat(request *httpx.Request) *httpx.Response {
    events, _ := client.Post("https://api.openai.com/v1/chat/completions").
        Token("key").
        JSON(map[string]any{
            "model": "gpt-6.2-sol",
            "stream": true,
            "messages": []any{map[string]string{"role": "user", "content": "Write a haiku about Go."}},
        }).
        EnsureSuccessful().
        Stream()

    return sse.Stream(func(sender *sse.Sender) error {
        for {
            event, err := events.NextEvent()
            if err != nil || event.Data == "[DONE]" { break }

            var delta any
            event.JSON(&delta)
            // Extract and send content...
            sender.Send(delta)
        }
        return nil
    })
}
```

<a name="configuring-the-client"></a>
## Configuring the client

All top-level helpers in `github.com/deonthomasgy/laravel-go/framework/http/client` (`client.Get`, `client.Post`, `client.BaseURL`, and so on) dispatch requests through a single shared `Client` managed by your application. Sharing one `Client` lets requests across your application reuse pooled TCP and TLS connections, default timeouts, and request hooks.

Out of the box, the shared client uses the following defaults:

| Setting | Default |
| --- | --- |
| `timeout` | 30 seconds |
| `ConnectTimeout` | 10 seconds |
| `UserAgent` | `Laravel-Go/<version>` |

To customize these defaults across your entire application, construct a `Client` and register it with `app.instance` inside `.WithServices` in `app.go`:

```go
import (
    "time"
    "github.com/deonthomasgy/laravel-go/framework/foundation"
    "github.com/deonthomasgy/laravel-go/framework/http/client"
)

func Configure(app *foundation.Application) {
    app.Instance(client.New().
        Timeout(10 * time.Second).
        ConnectTimeout(5 * time.Second).
        UserAgent("Acme/1.0").
        BeforeSending(func(req *client.Request) {
            req.Header("x-tenant", "acme")
        }).
        AfterResponse(func(resp *client.Response) {
            // log response
        }),
    )
}
```

Registering the client with `app.instance` (rather than a lazy `singleton`) ensures it is already available if other services send HTTP requests while your application boots.

Lifecycle hooks let you inspect or transform every outgoing request and response passing through a client. `BeforeSending` hooks run in the order they were registered before each request is dispatched, and `AfterResponse` hooks observe every response that comes back, including each retry attempt and faked responses in tests.

If a `BeforeSending` hook should only apply to a specific API, inspect `request.url()` before modifying the request:

```go
client := client.New().BeforeSending(func(req *client.Request) {
    if req.URL().Host == "api.example.com" {
        req.Token("secret")
    }
})
```

<a name="transport-options"></a>
### Transport options

When you need to configure the underlying `net/http` transport directly (such as adding custom CA certificates, configuring mutual TLS or an HTTP proxy, or changing the redirect policy), pass a closure to `ConfigureTransport`. The closure receives net/http's `ClientBuilder` and returns the configured builder.

Import net/http types from `net/http` so your code always matches the version of net/http bundled with Laravel:

```go
import "net/http"

client := client.New().ConfigureTransport(func(transport *http.Transport) {
    // configure transport
})
```

You may also call `ConfigureTransport` on an individual request instead of the shared `Client`. Doing so creates an isolated connection pool for that request without affecting any other requests in your application.

<a name="dedicated-clients"></a>
### Dedicated clients

Sometimes a single third-party integration needs its own `User-Agent`, stricter timeouts, custom TLS certificates, or a different redirect policy that you do not want applied to every outgoing request. In those cases, you can construct a dedicated `Client` and call `get`, `post`, `BaseURL`, and other request methods directly on it.

Because each `Client` maintains its own connection pool, avoid constructing a new one inside every request handler. Instead, wrap the dedicated `Client` in a [service](container.md), register it once in `app.go`, and inject it wherever it is needed:

```go
// services/reports.go
package services

import (
    "time"
    "github.com/deonthomasgy/laravel-go/framework/http/client"
)

type ReportsClient struct {
    http *client.Client
}

func NewReportsClient() *ReportsClient {
    return &ReportsClient{
        http: client.New().
            Timeout(60 * time.Second).
            UserAgent("Acme Reports/1.0"),
    }
}

func (c *ReportsClient) Monthly() (string, error) {
    resp, err := c.http.Get("https://reports.example.com/monthly").
        EnsureSuccessful().
        Send()

    if err != nil { return "", err }
    return resp.String(), nil
}
```

Register the service in `app.go`, then resolve it in a handler with `Inject`:

```go
// app.go
import "github.com/deonthomasgy/laravel-go/framework/foundation"

func Configure(app *foundation.Application) {
    app.Instance(services.NewReportsClient())
}
```

```go
func Show(reports *services.ReportsClient) (string, error) {
    return reports.Monthly()
}
```

Even when requests are sent through a dedicated `Client`, `client.Fake()` still intercepts them automatically in your [tests](#testing).

<a name="logging"></a>
## Logging

The HTTP client emits a `debug` log entry on the `github.com/deonthomasgy/laravel-go/framework/http/client` target for every outgoing request, recording the method, URL, status, and `time.Duration` (or failure reason). Enable it with `LOG_LEVEL=info`. Credentials and query strings are automatically stripped from logged URLs and error messages so API keys are never leaked.

When [distributed tracing](tracing.md#traces-across-services) is enabled, each attempt of a request creates a span of its own and sends its own W3C `traceparent` header, so a retried request shows one span per attempt.

<a name="testing"></a>
## Testing

<a name="faking-responses"></a>
### Faking responses

Call `client.Fake()` in your tests to intercept outgoing requests and return fake responses without touching the network. By default, every request receives an empty `200` response:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/http/client"
    "github.com/deonthomasgy/laravel-go/framework/testing"
)

func TestShowsGithubProfile(t *testing.T) {
    http := client.Fake()

    testing.Get("/profile").AssertStatus(200)

    http.AssertSentCount(1)
}
```

Keep the returned fake handle alive while exercising your application; dropping it restores live network requests. Each test's fake is isolated to its application, so concurrent tests never interfere.

Pass URL patterns to `.with(..)` to return custom responses. Patterns match anywhere in the URL and support `*` wildcards, matching in registration order. Responses can be status codes, strings, JSON values, or `client.Response()` builders:

```go
http := client.Fake().
    With("api.github.com/users/*", map[string]any{ "login": "taylorotwell" }).
    With("api.stripe.com/*", client.Response().
        Status(402).
        JSON(map[string]any{ "error": "card_declined" })).
    With("example.com/health", 503).
    With("*", "Hello World")
```

Simulate network failures with `client.FailedConnection()`, which returns `client.ErrConnection`:

```go
http := client.Fake().With("api.github.com/*", client.FailedConnection())
```

Faked requests still execute client hooks and retry logic, without sleeping between retries.

> [!NOTE]
> `client.Fake()` intercepts requests sent through `github.com/deonthomasgy/laravel-go/framework/http/client`. Third-party SDKs that create their own internal HTTP client bypass this fake.

<a name="response-sequences"></a>
### Response sequences

Return a sequence of different responses for the same URL pattern using `client.Sequence()`, which is useful for testing retries:

```go
http := client.Fake().With("api.github.com/*",
    client.Sequence().
        Push(client.FailedConnection()).
        Push(503).
        Push(map[string]any{ "login": "taylorotwell" }),
)
```

Once a sequence is exhausted, further requests fail with `client.ErrInvalid` unless you configure a fallback with `WhenEmpty`. Like `push`, `WhenEmpty` accepts any fake response value: a status code, string, JSON value, `client.Response()` builder, `client.FailedConnection()`, or a [callback closure](#fake-callbacks):

```go
http := client.Fake().With("api.github.com/*",
    client.Sequence().
        Push("Hello World").
        WhenEmpty(client.Response().Status(404)),
)
```

<a name="fake-callbacks"></a>
### Fake callbacks

When the fake response depends on the incoming request, pass a closure to `with`. The closure receives a `&Request` and may return any fake response value (a status code, string, JSON value, or `client.Response()` builder):

```go
http := client.Fake().With("api.example.com/*", func(req *client.Request) any {
    if req.HasHeader("authorization", "Bearer secret") {
        return 200
    }
    return 401
})
```

You can inspect any part of the outgoing request inside the callback using the same [`Request` methods](#inspecting-requests) available in assertions.

<a name="faking-streamed-responses"></a>
### Faking streamed responses

When code calls `stream()`, fake response bodies arrive line by line. For example, this test fakes an OpenAI server-sent events stream for the [chat handler](#server-sent-events):

```go
func TestChatStream(t *testing.T) {
    http := client.Fake().With("api.openai.com/*",
        client.Response().
            Header("content-type", "text/event-stream").
            Body("data: {\"choices\":[{\"delta\":{\"content\":\"Hel\"}}]}\n\ndata: {\"choices\":[{\"delta\":{\"content\":\"lo!\"}}]}\n\ndata: [DONE]\n\n"),
    )

    testing.Get("/chat").
        AssertStatus(200).
        AssertSee("data: Hel").
        AssertSee("data: lo!")
}
```

<a name="inspecting-requests"></a>
### Inspecting requests

The fake records every outgoing request while active, including retries. Use `AssertSent` to verify that at least one recorded request matches a predicate:

```go
http.AssertSent(func(req *client.Request) bool {
    return req.Method() == "POST" &&
           req.URL().String() == "https://example.com/users" &&
           req.HasHeader("x-tenant", "acme") &&
           req.Data()["name"] == "Taylor"
})

http.AssertNotSent(func(req *client.Request) bool {
    return strings.Contains(req.URL().Path, "/posts")
})
http.AssertSentCount(5)
http.AssertNothingSent()
```

`Request` exposes the full outgoing request inside both `AssertSent` predicates and [fake callbacks](#fake-callbacks):

| Method | Description |
| --- | --- |
| `method()` | The HTTP `Method` (`GET`, `POST`, etc.) |
| `url()` | The full resolved URL, including base URL and query string |
| `header(name)` | A header's text value as `*string` |
| `HasHeader(name, value)` | Whether the header was sent with the given value |
| `headers()` | All outgoing headers as a `HeaderMap` |
| `body()` | The raw body bytes (`&[u8]`) |
| `data()` | Parsed JSON, form, or multipart text fields as `map[string]any` |
| `JSON(&v)` | Deserializes a JSON body into a typed struct |
| `files()` | Attached multipart files (`&[SentFile]`) |
| `HasFile(name, fileName)` | Whether a multipart file was attached with the given field and filename |

For example, check multipart uploads with `HasFile`:

```go
http.AssertSent(func(req *client.Request) bool {
    return req.HasFile("report", "q3.pdf")
})
```

For custom assertions, `sent()` returns all recorded requests and `recorded()` returns `(Request, Response)` pairs:

```go
recorded := http.Recorded()
request, response := recorded[0].Request, recorded[0].Response

assert.Equal(t, 500, response.Status())
```

<a name="stray-requests"></a>
### Stray requests

Unmatched requests receive an empty `200` by default. Call `PreventStrayRequests` to fail any unexpected request with `client.ErrInvalid`:

```go
http := client.Fake().
    With("api.github.com/*", map[string]any{ "login": "taylorotwell" }).
    PreventStrayRequests()
```

To allow specific live hosts (such as a local test server) while still blocking all other stray requests, use `AllowStrayRequests`:

```go
http := client.Fake().
    With("api.github.com/*", map[string]any{ "login": "taylorotwell" }).
    AllowStrayRequests([]string{ "http://127.0.0.1:5000/*" })
```
