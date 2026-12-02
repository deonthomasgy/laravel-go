> **Laravel Go status:** The core behavior described here is available in the current release. All examples use Go APIs for the Laravel Go project.

# Middleware

- [Introduction](#introduction)
- [Defining middleware](#defining-middleware)
    - [Middleware arguments](#middleware-arguments)
    - [Middleware and responses](#middleware-and-responses)
- [Registering middleware](#registering-middleware)
    - [Global middleware](#global-middleware)
    - [Assigning middleware to routes](#assigning-middleware-to-routes)
    - [Middleware groups](#middleware-groups)
    - [Excluding middleware](#excluding-middleware)
    - [Ordering](#ordering)
- [Middleware parameters](#middleware-parameters)
- [Laravel's default middleware](#laravels-default-middleware)
    - [Customizing the defaults](#customizing-the-defaults)
    - [Trusting proxies](#trusting-proxies)
    - [Trusting hosts](#trusting-hosts)
    - [Security headers](#security-headers)
- [Limits](#limits)
    - [Body size](#body-size)
    - [Timeouts](#timeouts)
- [Rate limiting](#rate-limiting)
- [Cache headers](#cache-headers)
- [Tower layers](#tower-layers)

<a name="introduction"></a>
## Introduction

Middleware let you inspect and filter the HTTP requests that enter your application. For example, Laravel includes a middleware that checks whether the user is logged in. If they aren't, the middleware redirects them to your application's login page. If they are, the middleware lets the request continue on to your handler.

You may write middleware of your own for all kinds of tasks besides authentication. For example, a logging middleware might record every request your application receives, and another might add a header to every response. Laravel includes several middleware of its own, such as the ones that start the session and protect your forms from cross-site request forgery. Your own middleware usually live in your application's `src/http/middleware` directory.

<a name="defining-middleware"></a>
## Defining middleware

A middleware is an asynchronous function defined with `routing.Middleware`. It receives the request and `next`, which passes the request on to the rest of your application, and it returns the response. You may keep your middleware in `src/http/middleware`. For example, this middleware only lets a request through when it carries the right API token:

```go
func EnsureTokenIsValid(next routing.Handler) routing.Handler {
    return func(req *httpx.Request) *httpx.Response {
        if req.Header("x-api-token") != "my-secret-token" {
            return httpx.JSONError(403, "Forbidden")
        }

        return next(req)
    }
}
```

If the token doesn't match, the middleware stops the request with a `403` [error page](errors.md). Otherwise, `next(req)` passes the request deeper into your application, and the middleware returns the response that comes back. A middleware that never fails may return `Response` instead of `*httpx.Response`.

> [!NOTE]
> This example only reads a header. Laravel doesn't read a request's body until something asks for it, so a middleware that needs form or JSON input has to load the body first. To learn more, check out the requests guide's section on [input in middleware](requests.md#input-in-middleware).

<a name="middleware-arguments"></a>
### Middleware arguments

A middleware may ask for the same arguments a handler does, such as a [service](container.md), a [configuration section](configuration.md#your-own-config-sections), a [route parameter](routing.md#route-parameters), or the logged-in user. Put these arguments before `request`. For example, this middleware logs which user made each request:

```go
import (
    "log"
    "github.com/deonthomasgy/laravel-go/framework/auth"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/routing"
)

func LogUser(next routing.Handler) routing.Handler {
    return func(req *httpx.Request) *httpx.Response {
        if user, err := auth.User(req.Context()); err == nil && user != nil {
            log.Printf("Handling request for user: %d, path: %s", user.ID, req.URL.Path)
        }

        return next(req)
    }
}
```

Keep in mind that `LogUser` can only find the logged-in user after the session has started, and global middleware run before that happens. So instead of registering a middleware like this globally, attach it to your routes or add it to the `web` middleware group.

<a name="middleware-and-responses"></a>
### Middleware and responses

Some middleware do their work after the handler, such as adding a header to every response. Code before `next.run` runs before your handler, and code after it runs once the response is ready. For example, this middleware measures how long the request took, and adds a `Server-Timing` header to the response:

```go
import (
    "fmt"
    "time"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/routing"
)

func AddServerTiming(next routing.Handler) routing.Handler {
    return func(req *httpx.Request) *httpx.Response {
        start := time.Now()

        res := next(req)

        return res.WithHeader("server-timing", fmt.Sprintf("app;dur=%d", time.Since(start).Milliseconds()))
    }
}
```

<a name="registering-middleware"></a>
## Registering middleware

<a name="global-middleware"></a>
### Global middleware

To run a middleware on every HTTP request to your application, such as the `AddServerTiming` middleware above, append it to the global middleware in `app.go`:

```go
foundation.New(func(app *foundation.Application) {
    app.WithMiddleware(func(middleware *middleware.Manager, _ *config.Config) {
        middleware.Append(AddServerTiming)
    })
})
```

`append` adds the middleware to the end of the global middleware, and `prepend` adds it to the beginning. The closure's second argument is your application's configuration, so you may add a middleware only in some environments. For example, this adds the timing header only while debug mode is on:

```go
app.WithMiddleware(func(middleware *middleware.Manager, cfg *config.Config) {
    if cfg.GetBool("app.debug") {
        middleware.Append(AddServerTiming)
    }
})
```

<a name="assigning-middleware-to-routes"></a>
### Assigning middleware to routes

Most middleware belong on some routes rather than all of them. To assign middleware to a route or a [route group](routing.md#route-groups), call `middleware` in your route file:

```go
import "github.com/deonthomasgy/laravel-go/framework/auth"

route.Get("/profile", profile.Show).Use(auth.Authenticate)

route.Use(auth.Authenticate).Group(func(route routing.Router) {
    route.Get("/settings", settings.Show)
})
```

To assign several middleware at once, pass a tuple. Laravel runs them in the order you list them, so in this example, `Authenticate` makes sure the user is logged in before `RequireVerifiedEmail` checks their email address:

```go
import "github.com/deonthomasgy/laravel-go/framework/auth"

route.Get("/billing", billing.Show).Use(auth.Authenticate, auth.RequireVerifiedEmail)
```

<a name="middleware-groups"></a>
### Middleware groups

When several routes share the same set of middleware, such as billing pages that need a logged-in user with a verified email address, you may bundle the middleware into a `MiddlewareGroup`. Build the group in a function, then attach it to your routes as you would a single middleware:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/auth"
    "github.com/deonthomasgy/laravel-go/framework/routing"
)

func Verified() []routing.Middleware {
    return []routing.Middleware{auth.Authenticate, auth.RequireVerifiedEmail}
}

func RegisterRoutes(route routing.Router) {
    route.Prefix("/billing").Use(Verified()...).Group(func(route routing.Router) {
        // ...
    })
}
```

Laravel also has two groups of its own. Routes in `routes/web.go` run within the `web` group, and routes in `routes/api.go` run within the `api` group. To add a middleware to either group, call `web` or `api` in `app.go`. Here, every web page gets the timing header, and every API request must carry a valid token:

```go
app.WithMiddleware(func(middleware *middleware.Manager, _ *config.Config) {
    middleware.Web(func(web *middleware.Group) {
        web.Append(AddServerTiming)
    })

    middleware.Api(func(api *middleware.Group) {
        api.Prepend(EnsureTokenIsValid)
    })
})
```

<a name="excluding-middleware"></a>
### Excluding middleware

Sometimes a route shouldn't run one of its group's middleware. For example, Stripe can't send a CSRF token with its webhook requests, so your webhook route needs to skip the `web` group's CSRF protection. Call `WithoutMiddleware` with the middleware's type:

```go
import "github.com/deonthomasgy/laravel-go/framework/middleware"

route.Post("/webhooks/stripe", webhooks.Stripe).
    WithoutMiddleware(middleware.PreventRequestForgery)
```

If several routes need the same exception, such as all of your webhooks, call `WithoutMiddleware` before `group` instead. The routes in nested groups skip the middleware too:

```go
route.Prefix("/webhooks").
    WithoutMiddleware(middleware.PreventRequestForgery).
    Group(func(route routing.Router) {
        route.Post("/stripe", webhooks.Stripe)
        route.Post("/github", webhooks.Github)
    })
```

To exclude a middleware you wrote with `routing.Middleware`, name its function, as in `WithoutMiddleware(EnsureTokenIsValid)`.

`WithoutMiddleware` can't exclude a global middleware, because global middleware run before Laravel knows which route matched. To change a global middleware, [replace or remove](#customizing-the-defaults) it.

<a name="ordering"></a>
### Ordering

When a request reaches a route, its middleware run in this order:

1. The global middleware, which run on every request.
2. The `web` or `api` middleware group, depending on whether the route is defined in `routes/web.go` or `routes/api.go`.
3. Any middleware you assigned to a [route group](routing.md#route-groups) that contains the route. When groups are nested, the outer group's middleware run before the inner group's.
4. Any middleware attached directly to the route's definition, such as `route.get(..).middleware(Authenticate)`.

Within each step, middleware run in the order you added them. On the way out, they see the response in the reverse order.

Global middleware run before Laravel matches a route, so they also run for requests that match no route. They also run before the `web` group starts the session, so they can't see the session or the logged-in user. A middleware that needs either one belongs on your routes, or in the `web` group, where it runs after `StartSession`.

<a name="middleware-parameters"></a>
## Middleware parameters

Some middleware need a value from the route that uses them, such as the role a user must have to see a page. Put these parameters after `next`. For example, say each `User` has a `role`, and some routes are only for editors or admins:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/auth"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/routing"
)

type Role string

const (
    RoleEditor Role = "editor"
    RoleAdmin  Role = "admin"
)

func EnsureRole(role Role) routing.Middleware {
    return func(next routing.Handler) routing.Handler {
        return func(req *httpx.Request) *httpx.Response {
            user, _ := auth.User(req.Context())

            if user == nil || user.Role != role {
                return httpx.JSONError(403, "Forbidden")
            }

            return next(req)
        }
    }
}
```

To use `EnsureRole` on a route, call it with the role the route requires, such as `EnsureRole(RoleAdmin)`. You don't pass `auth`, `request`, or `next` yourself, because Laravel provides those when the request comes in. In this example, editors may update posts, but only admins may delete them:

```go
route.Put("/posts/{post}", posts.Update).Use(EnsureRole(RoleEditor))
route.Delete("/posts/{post}", posts.Destroy).Use(EnsureRole(RoleAdmin))
```

Laravel clones the parameters for each request, so their types must implement `Clone`.

<a name="laravels-default-middleware"></a>
## Laravel's default middleware

A new Laravel application comes with several middleware already registered. Some run on every request, such as the ones that trim whitespace from form input and answer cross-origin requests to your API. Others run only for routes in the `web` group, where they start the session, encrypt your cookies, and protect your forms from cross-site request forgery. You don't need to set any of them up yourself, but it helps to know what each one does. They run in the order listed:

| Middleware | Where | What it does |
| --- | --- | --- |
| Trusted proxies | Before all others | Removes `X-Forwarded-*` headers unless the request came through a [trusted proxy](#trusting-proxies). |
| `SecurityHeaders` | Global | Adds [security headers](#security-headers) to every response. |
| `TrustHosts` | Global | Rejects requests for [hosts your application doesn't serve](#trusting-hosts). |
| `HandleCors` | Global | Answers [cross-origin requests](routing.md#cors) to your API. |
| `SpoofMethods` | Global | Lets [HTML forms](routing.md#form-method-spoofing) send `PUT`, `PATCH`, and `DELETE` requests. |
| `TrimStrings` | Global | Trims whitespace from string input, except passwords. |
| `ConvertEmptyStringsToNull` | Global | Turns empty string input into `null`. |
| `EncryptCookies` | `web` | Encrypts the [cookies](cookies.md) you set, and decrypts them when they come back. |
| `StartSession` | `web` | Loads the [session](session.md) before the request and saves it after. |
| `PreventRequestForgery` | `web` | Rejects cross-site requests that change state, as [CSRF protection](csrf.md) explains. |

<a name="customizing-the-defaults"></a>
### Customizing the defaults

Sometimes a default middleware needs a different setting, or isn't needed at all. For example, you may want CSRF protection everywhere except your webhooks, keep a `secret` field from being trimmed, or keep empty strings as strings. `replace` swaps in a middleware configured differently, in the original's place, and `remove` takes one out. Both look through the global middleware and the `web` and `api` groups. If the middleware appears in more than one of them, such as in both the `web` and `api` groups, it's replaced or removed in each:

```go
import "github.com/deonthomasgy/laravel-go/framework/middleware"

app.WithMiddleware(func(m *middleware.Manager, _ *config.Config) {
    m.Replace(middleware.PreventRequestForgery, middleware.NewPreventRequestForgery(
        middleware.WithExcept("/webhooks/*"),
    ))
    m.Replace(middleware.TrimStrings, middleware.NewTrimStrings(
        middleware.WithExcept("secret"),
    ))
    m.Remove(middleware.ConvertEmptyStringsToNull)
})
```

Your `WithMiddleware` closure runs after every [package](packages.md#service-providers) adds its middleware, so you may use `replace` and `remove` on a package's middleware too.

<a name="trusting-proxies"></a>
### Trusting proxies

When your application runs behind a load balancer that terminates TLS, the load balancer describes the original request in `X-Forwarded-*` headers: the client's IP address, and whether it used HTTPS. Any client can send those headers, so Laravel ignores them unless the request came through a proxy you trust. Without a trusted proxy, `request.ip()` is your load balancer's address, and URLs start with `http://`.

List your load balancer's IP addresses or networks in `app.go`:

```go
app.WithMiddleware(func(middleware *middleware.Manager, _ *config.Config) {
    middleware.TrustProxies([]string{"10.0.0.0/8"})
})
```

If you don't know your load balancer's address, you may trust every proxy with `"*"`. The client's IP address is then the first one in `X-Forwarded-For`.

On [Laravel Cloud](https://laravel.com/cloud), you don't need to configure anything. Unless you list proxies yourself, Laravel trusts every proxy there.

> [!WARNING]
> Trust `"*"` only when your load balancer replaces any `X-Forwarded-For` header the client sent. Otherwise, the first address is whatever the client claims.

<a name="trusting-hosts"></a>
### Trusting hosts

Laravel builds absolute URLs, such as password reset links, from the request's host, so a forged `Host` header could point those links at another site. In production, Laravel answers only requests for the host in your `APP_URL` and its subdomains, and other hosts get a `400 Bad Request`. In the `local` and `testing` environments, it doesn't check hosts.

If your application also serves other hosts, list them. The list replaces the default, so include your `APP_URL`'s host too. `*.example.com` means every subdomain of `example.com`, but not `example.com` itself:

```go
app.WithMiddleware(func(middleware *middleware.Manager, _ *config.Config) {
    middleware.TrustHosts([]string{"example.com", "*.example.com", "example.org"})
})
```

<a name="security-headers"></a>
### Security headers

Laravel automatically adds two security headers to every response, including error pages and static files in `public/`, to protect your users against clickjacking and MIME-type sniffing:

| Header | What it does |
| --- | --- |
| `X-Frame-Options: SAMEORIGIN` | Prevents other sites from embedding your pages in an `<iframe>`, while still allowing framing from your own origin. |
| `X-Content-Type-Options: nosniff` | Tells browsers to honor the `Content-Type` header you send instead of guessing a response's type from its content. |

If a response already sets either header, Laravel keeps the value you provided. If your reverse proxy or CDN already manages security headers for you, you may disable `SecurityHeaders` globally with `middleware.Remove(middleware.SecurityHeaders)`.

Sometimes a specific page needs to be embedded on other sites, such as a public widget. Because `SecurityHeaders` is global middleware, an individual route can't skip it with `WithoutMiddleware`. Instead, move `SecurityHeaders` from the global stack into the `web` group (and `api` if you'd like API responses to keep the headers) in `app.go`:

```go
// app.go
import "github.com/deonthomasgy/laravel-go/framework/middleware"

app.WithMiddleware(func(m *middleware.Manager, _ *config.Config) {
    m.Remove(middleware.SecurityHeaders).
        Web(func(web *middleware.Group) {
            web.Prepend(middleware.SecurityHeaders)
        }).
        Api(func(api *middleware.Group) {
            api.Prepend(middleware.SecurityHeaders)
        })
})
```

Then exclude `SecurityHeaders` from the embeddable route in `routes/web.go`:

```go
// routes/web.go
route.Get("/widget", widget.Show).WithoutMiddleware(middleware.SecurityHeaders)
```

Keep in mind that moving `SecurityHeaders` out of global middleware means static files from `public/` and `404` responses for unmatched routes will no longer include these headers.

<a name="limits"></a>
## Limits

Every route limits how large a request's body may be, and how long handling the request may take. The defaults suit most routes, but some may need more room, such as a video upload or a large export. Each limit is a middleware, so you may set it globally, on a group, or on a single route. When you set the same limit in more than one place, Laravel uses the setting closest to the route.

<a name="body-size"></a>
### Body size

A body read into memory, such as JSON or a form, may be up to 2 MB. A multipart form, whose files stream to disk, may be up to 16 MB. A larger body gets a `413 Content Too Large` response before the route's middleware and handler run, even when nothing reads it. A form may also have at most 1,000 fields and upload at most 20 files, which you may raise with the `SERVER_MAX_INPUT_VARS` and `SERVER_MAX_FILE_UPLOADS` environment variables.

`LimitBody` sets the limit for bodies read into memory, and `LimitUploads` sets the limit for multipart forms:

```go
import "github.com/deonthomasgy/laravel-go/framework/middleware"

route.Post("/videos", videos.Store).Use(middleware.LimitUploads("500MB"))
route.Post("/imports", imports.Store).Use(middleware.LimitBody("10MB"))
```

Both have `bytes(..)` for an exact size, and `none()` to remove the limit, such as for a route that streams its body itself. To change the limits for every route, append them to the global middleware in `app.go`:

```go
app.WithMiddleware(func(m *middleware.Manager, _ *config.Config) {
    m.Append(middleware.LimitBody("8MB")).
      Append(middleware.LimitUploads("64MB"))
})
```

<a name="timeouts"></a>
### Timeouts

Handling a request may take up to 30 seconds. A slower request gets a `503 Service Unavailable` response. To give a route more time, set a `Timeout`:

```go
import (
    "time"
    "github.com/deonthomasgy/laravel-go/framework/middleware"
)

route.Get("/reports/export", reports.Export).Use(middleware.Timeout(2 * time.Minute))
```

`middleware.Timeout(0)` removes the limit, such as for a long poll. The timeout stops once your handler returns, so a [streamed response](responses.md#streamed-responses) may keep streaming past it.

<a name="rate-limiting"></a>
## Rate limiting

Some routes are easy to abuse, such as a contact form that sends you an email or an API endpoint that does expensive work. To protect them, you may limit how many requests each client can make by adding a `Throttle` middleware to the route. Once a client goes over the limit, Laravel responds with a `429 Too Many Requests` until enough time has passed. For example, this route accepts up to 60 messages a minute from each client:

```go
import "github.com/deonthomasgy/laravel-go/framework/middleware"

route.Post("/messages", messages.Store).Use(middleware.Throttle(60))
```

To learn more, including how to limit each user separately and how to choose a limit for each request, check out the [rate limiting documentation](rate-limiting.md).

<a name="cache-headers"></a>
## Cache headers

Some pages look the same to every visitor, such as a pricing page. To let browsers and CDNs cache a route's responses, add `CacheHeaders` to the route or a group. Its methods are the `Cache-Control` directives: `public`, `private`, `NoCache()`, `NoStore()`, `MustRevalidate()`, `immutable`, `MaxAge()`, and `SMaxAge()`. With `etag`, a browser that already has a response's contents gets a `304 Not Modified` without the body:

```go
import (
    "time"
    "github.com/deonthomasgy/laravel-go/framework/middleware"
)

route.Get("/pricing", pages.Pricing).
    Use(middleware.CacheHeaders().Public().MaxAge(5 * time.Minute).Etag())
```

`CacheHeaders` changes only successful responses to `GET` and `HEAD` requests, so error pages are never cached.

> [!WARNING]
> The `web` group sets cookies, such as the session cookie, on its responses, and shared caches shouldn't keep a response that sets cookies. Use `public` only on routes outside the `web` group, such as your API's.

<a name="tower-layers"></a>
## Tower layers

Laravel is built on Go's standard net/http package, so any Tower layer may be a middleware. Add the layer's package to your `go.mod`, such as `tower-http` with its `compression-gzip` feature, and wrap the layer with `layer`:

```go
import "github.com/deonthomasgy/laravel-go/framework/middleware"

app.WithMiddleware(func(m *middleware.Manager, _ *config.Config) {
    m.Append(middleware.Compression())
})
```

To remove a layer you added this way, name the layer's type, as in `middleware.Remove(middleware.Compression)`.
