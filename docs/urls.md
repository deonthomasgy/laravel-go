> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# URL Generation

- [Introduction](#introduction)
- [Configuration](#configuration)
- [URLs for routes](#urls-for-routes)
    - [Route parameters](#route-parameters)
    - [Domain parameters](#domain-parameters)
    - [Models and your own types](#models-and-your-own-types)
- [URLs for paths](#urls-for-paths)
    - [Package assets](#package-assets)
- [The current URL](#the-current-url)
- [Signed URLs](#signed-urls)
    - [Validating signed route requests](#validating-signed-route-requests)
    - [Responding to invalid signed routes](#responding-to-invalid-signed-routes)

<a name="introduction"></a>
## Introduction

The `url` module provides helpers for generating absolute URLs to your application's routes, paths, and package assets. For example, when you build an API response that links to a post's comments, or send a customer an email with an unsubscribe link, `url` builds the full URL using the right scheme and host.

You may also generate signed URLs that protect route and query parameters from tampering, or expire automatically after a period of time.

<a name="configuration"></a>
## Configuration

During an HTTP request, generated URLs use the scheme and host that the request arrived with. Outside of a request, such as in a [queued job](queues.md) or a [console command](console.md), Laravel uses the `APP_URL` environment variable instead. Make sure to set `APP_URL` to your application's public URL in production so links sent from background jobs don't point to `http://localhost`:

```ini
APP_URL=https://example.com
```

<a name="urls-for-routes"></a>
## URLs for routes

You may generate a URL to any of your application's routes by passing its handler function to `route!` (available in the [prelude](prelude.md)). Because links reference the handler directly, every generated URL updates automatically if you change the route's URI, and renaming or removing a handler produces a compile-time error instead of a broken link.

For example, given a route registered as `router.Get("/users/{user}", users.Show)`, you may generate the URL for user `1` like this:

```go
import "github.com/deonthomasgy/laravel-go/framework/url"

url, err := url.Route("users.show", 1) // "http://example.com/users/1"
```

`route!` returns a `error` because the handler might not be registered on a route, or a required parameter might be missing. In a handler, `?` turns that failure into an [error](errors.md) response. When you need a function rather than a macro, such as inside generic code, call `url.Route(handler, params)` directly.

In a template, pass the handler's path as a string instead, such as `&#123;&#123; route("users.show", user) &#125;&#125;`. To learn more about generating links in views, check out the templates guide's section on [URLs](templates.md#urls). If you'd like to redirect the user to a route from a handler, return [`redirect!`](responses.md#redirecting-to-routes), which accepts the same parameters.

<a name="route-parameters"></a>
### Route parameters

When a route has no parameters, pass its handler alone. For routes with `{placeholders}`, pass positional arguments in order:

```go
url.Route("home.show")           // "http://example.com"
url.Route("users.show", 1)       // "http://example.com/users/1"
url.Route("comments.show", 1, 2) // "http://example.com/posts/1/comments/2"
```

You may also pass parameters by name with `key = value`. Named parameters may mix models, numbers, and strings in the same call, and any named parameter that doesn't match a route placeholder is appended to the URL's query string:

```go
// "http://example.com/users?page=2"
url.Route("users.index", map[string]any{"page": 2})

// "http://example.com/users/1?tab=posts"
url.Route("users.show", map[string]any{"user": 1, "tab": "posts"})
```

For query parameter names that aren't Go identifiers, quote the key, such as `url.Route("users.index", map[string]any{"utm-source": "newsletter"})`.

To omit trailing [optional parameters](routing.md#optional-parameters), leave them out or pass `nil`. Passing `nil` lets you forward `*T` values that your handler received directly to `route!`. For a route at `/archive/{year?}/{month?}`:

```go
url.Route("archive.show")           // "http://example.com/archive"
url.Route("archive.show", 2026, 10) // "http://example.com/archive/2026/10"
url.Route("archive.show", 2026)     // "http://example.com/archive/2026"
```

<a name="domain-parameters"></a>
### Domain parameters

When a route is defined inside a [domain group](routing.md#domain-routing), `route!` builds the URL's host from that domain. You must always pass the domain's parameters explicitly, because Laravel never infers them from the current request. Positional parameters fill the domain placeholders first, followed by the path placeholders.

For example, given a route at `/users/{user}` inside a `{account}.example.com` group:

```go
// "http://acme.example.com/users/42"
url.Route("users.show", "acme", 42)

// "http://acme.example.com/users/42"
url.Route("users.show", map[string]any{"account": "acme", "user": 42})
```

<a name="models-and-your-own-types"></a>
### Models and your own types

Since you'll often generate links for a [model](models.md), you may pass a reference to the model itself as a route parameter. Laravel automatically extracts the model's primary key, its custom `RouteKey`, or the specific column named in the route's placeholder (such as `slug` for `{post:slug}`).

For example, this API handler returns a post along with the URL to its comments:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/url"
)

func Show(request *httpx.Request) *httpx.Response {
    post := request.Item // Assume post model is bound to request

    commentsURL, _ := url.Route("comments.index", post)

    return httpx.JSON(map[string]any{
        "title":        post.Title,
        // "http://example.com/posts/42/comments"
        "comments_url": commentsURL,
    })
}
```

Strings, integers, UUIDs, and ULIDs all work as route parameters out of the box. If you'd like to pass a custom type of your own, such as an enum, implement the `RouteParam` trait:

```go
type Category string

const (
	Engineering Category = "engineering"
	Design      Category = "design"
	Product     Category = "product"
)

func (c Category) String() string {
	return string(c)
}

func Example() error {
	// "http://example.com/articles/engineering"
	_, err := url.Route("articles.by_category", Engineering)
	return err
}
```

<a name="urls-for-paths"></a>
## URLs for paths

Sometimes you need an absolute URL for a path that isn't backed by a route handler, such as a static file in your `public` directory. Pass the path to `url.To`, and Laravel prepends your application's scheme and host. If you pass a full URL such as `https://laravel.com`, `url.To` returns it unchanged:

```go
import "github.com/deonthomasgy/laravel-go/framework/url"

url := url.To("/about") // "http://example.com/about"
```

<a name="package-assets"></a>
### Package assets

A [package](packages.md#assets) may serve its own CSS, JavaScript, and images. To generate the URL for one of those files, call `url.VendorAsset` with the package's asset namespace and the file's path. Laravel appends a hash of the file to the query string so browsers automatically fetch a fresh copy whenever the file changes:

```go
// "http://example.com/vendor/inspire/inspire.css?id=34b6aba934cd2bfe"
url := url.VendorAsset("inspire", "inspire.css")
```

<a name="the-current-url"></a>
## The current URL

To read the URL of the incoming request in a handler, call `url` or `FullURL` on the `Request`. To read the last page the user visited, call `PreviousURL` on the [session](session.md):

```go
import "github.com/deonthomasgy/laravel-go/framework/httpx"

func Show(request *httpx.Request) *httpx.Response {
    current := request.URL()                         // "http://example.com/users"
    withQuery := request.FullURL()                   // "http://example.com/users?page=2"
    previous := request.Session().PreviousURL()      // "http://example.com/dashboard"

    // ...
    return nil
}
```

To learn more about building a link to the current page with query parameters added or removed, check out the requests guide's section on [request path, host, and method](requests.md#request-path-host-and-method).

<a name="signed-urls"></a>
## Signed URLs

Some links act on the user's behalf without asking them to log in, such as an unsubscribe link in a newsletter. Because the route is publicly accessible, you need to verify that nobody tampered with the user ID or other parameters in the URL. A signed URL appends a cryptographic `signature` hash to the query string so Laravel can detect if any part of the URL has been modified.

To create a signed URL to a route, call `url.SignedRoute`, which accepts the same parameters as `url.Route`:

```go
import "github.com/deonthomasgy/laravel-go/framework/url"

// "http://example.com/unsubscribe/1?signature=…"
url, err := url.SignedRoute("newsletter.unsubscribe", 1)
```

If the link should expire after a period of time, such as a temporary invoice download, use `url.TemporarySignedRoute`. Pass a duration from now (such as `30.minutes()`) or a specific [moment](time.md) when the link should stop working:

```go
import (
    "time"
    "github.com/deonthomasgy/laravel-go/framework/url"
)

url, err := url.TemporarySignedRoute("invoices.download", 30*time.Minute, 42)
```

Laravel signs URLs using your application's `APP_KEY`, so signing fails if `APP_KEY` isn't set. Signed URLs also reserve the `signature` and `expires` query parameters, so avoid using those names for your own route or query parameters.

<a name="validating-signed-route-requests"></a>
### Validating signed route requests

To reject requests without a valid signature, assign the `ValidateSignature` [middleware](middleware.md#assigning-middleware-to-routes) to the route in your route file. It responds with a `403` when the signature is missing, invalid, or expired:

```go
import "github.com/deonthomasgy/laravel-go/framework/middleware"

router.Get("/unsubscribe/{user}", newsletter.Unsubscribe).
    Use(middleware.ValidateSignature())
```

If you'd rather verify the signature manually inside a handler, call `HasValidSignature` on the `Request`:

```go
import "github.com/deonthomasgy/laravel-go/framework/httpx"

func Unsubscribe(request *httpx.Request) *httpx.Response {
    if !request.HasValidSignature() {
        return httpx.JSONError("Invalid signature", 403)
    }

    // Unsubscribe the user...

    return httpx.Redirect(request, "/")
}
```

> [!WARNING]
> The signature covers the URL, not the request body. Read signed values from route parameters, or from the query string with [`Query<T>`](requests.md#query-string-input) or `request.query()`, never from `Valid<T>` or `request.parse()`.

Some email providers automatically append tracking parameters, such as `utm_source`, to links in outgoing emails, which invalidates the signature. To allow specific query parameters on a single route, pass them to `middleware.ValidateSignature(middleware.WithIgnoreParams("utm_source"))`:

```go
router.Get("/unsubscribe/{user}", newsletter.Unsubscribe).
    Use(middleware.ValidateSignature(middleware.WithIgnoreParams("utm_source", "utm_campaign")))
```

To ignore tracking parameters on every signed URL across your application, list them in the `APP_SIGNED_URL_IGNORE` environment variable instead. `request.HasValidSignature()` ignores these parameters as well:

```ini
APP_SIGNED_URL_IGNORE=utm_source,utm_campaign,fbclid
```

Because ignored parameters aren't covered by the signature, anyone can modify them, so never trust their values.

If your application runs behind a load balancer that terminates TLS, [trust the load balancer](middleware.md#trusting-proxies). Otherwise every request appears to arrive over `http`, and a URL signed for `https` fails its signature check.

<a name="responding-to-invalid-signed-routes"></a>
### Responding to invalid signed routes

When someone opens a signed link that has expired or been modified, Laravel responds with a generic `403` error page. The underlying error is an `InvalidSignature`, which distinguishes between `url.ErrSignatureExpired` for a temporary link that has run out and `url.ErrSignatureInvalid` for a missing or invalid signature.

To render a custom response, such as offering to send a fresh link when one expires, register an error [renderer](errors.md#rendering-errors) in `main.go`:

```go
import (
    "errors"
    "github.com/deonthomasgy/laravel-go/framework/url"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
)

app.Configure(func(options *foundation.Options) {
    options.ErrorHandler = func(err error, request *httpx.Request) *httpx.Response {
        if errors.Is(err, url.ErrSignatureExpired) {
            return httpx.Text("This link has expired. Please request a new one.", 403)
        }

        return nil
    }
})
```
