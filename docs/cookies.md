> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Cookies

- [Introduction](#introduction)
- [Reading cookies](#reading-cookies)
- [Sending cookies](#sending-cookies)
    - [Cookie attributes](#cookie-attributes)
    - [Deleting cookies](#deleting-cookies)
- [Cookies and encryption](#cookies-and-encryption)
    - [Excluding cookies from encryption](#excluding-cookies-from-encryption)
- [Testing](#testing)

<a name="introduction"></a>
## Introduction

Cookies let your application store small pieces of data in a visitor's browser and read them back on later requests, such as their preferred color theme or whether they dismissed a product tour. You read incoming cookies from the `Request` and attach outgoing cookies to the response your handler returns.

Routes in the `web` middleware group automatically encrypt and sign cookies so visitors can't read or tamper with them. Routes outside the `web` group, such as those in `routes/api.go`, send cookies unencrypted. For data that should stay on your server, use the [session](session.md) instead.

<a name="reading-cookies"></a>
## Reading cookies

To retrieve a cookie from an incoming request, call `cookie` on the `Request`. It returns `string`, or `nil` if the browser didn't send that cookie:

```go
import (
    "fmt"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
)

func Show(request *httpx.Request) *httpx.Response {
    theme := "light"
    if c, err := request.Cookie("theme"); err == nil {
        theme = c.Value
    }

    return httpx.Text(fmt.Sprintf("Your theme is %s", theme))
}
```

On routes in the `web` middleware group, `request.cookie(...)` automatically returns the decrypted value. If a cookie's value was modified by the client and fails decryption, `cookie` returns `nil`.

<a name="sending-cookies"></a>
## Sending cookies

To attach a cookie to an outgoing response, call `WithCookie`. Passing a `(name, value)` tuple creates a session-scoped cookie that lasts until the user closes their browser:

```go
func Update(request *httpx.Request) *httpx.Response {
    return httpx.Text("Saved").WithCookie(&http.Cookie{Name: "theme", Value: "dark"})
}
```

Every response type supports `WithCookie`, including redirects, views, and `Json`. For example, a handler that redirects after updating settings may attach the cookie directly to the `Redirect`:

```go
func Update(request *httpx.Request) *httpx.Response {
    return httpx.Redirect("/settings").WithCookie(&http.Cookie{Name: "theme", Value: "dark"})
}
```

Attaching a cookie replaces any cookie already on the response with the same name, path, and domain. [Middleware](middleware.md) may also attach cookies to the response returned by `next(request)`.

<a name="cookie-attributes"></a>
### Cookie attributes

To give a cookie a lifetime or customize its attributes, build a `Cookie` instead of passing a tuple. Lifetimes are passed as a [span](time.md), such as `30.days()`:

```go
import (
    "net/http"
    "time"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
)

func Update(request *httpx.Request) *httpx.Response {
    return httpx.Text("Saved").
        WithCookie(&http.Cookie{Name: "theme", Value: "dark", MaxAge: 30 * 24 * 3600}).
        WithCookie(&http.Cookie{Name: "cookie_consent", Value: "accepted", MaxAge: 10 * 365 * 24 * 3600}).
        WithCookie(&http.Cookie{Name: "embed", Value: "1", SameSite: http.SameSiteNoneMode, Secure: true})
}
```

| Method | Attribute | Effect |
| --- | --- | --- |
| `MaxAge` | `Max-Age` | Keeps the cookie for this long. |
| `expires(time)` | `Expires` | Keeps the cookie until a time, such as `time.Now().Truncate(24 * time.Hour).Add(24 * time.Hour)`. |
| `forever()` | `Max-Age` | Keeps the cookie for 400 days, the longest that browsers allow. |
| `path(path)`, `domain(domain)` | `Path`, `Domain` | Where the browser sends the cookie. |
| `secure(bool)` | `Secure` | Sends the cookie only over HTTPS. |
| `HttpOnly` | `HttpOnly` | Hides the cookie from JavaScript. Pass `false` to let scripts read it. |
| `SameSite` | `SameSite` | Whether the browser sends the cookie with requests from other sites: `Lax`, `Strict`, or `nil`. |

Unless you override them, new cookies inherit the `Path`, `Domain`, `Secure`, and `SameSite` defaults from your [session configuration](session.md#configuration), and have `HttpOnly` enabled. Those defaults are safe for most cookies, so you'll usually only need to set a lifetime.

<a name="deleting-cookies"></a>
### Deleting cookies

To remove a cookie from the browser, call `WithoutCookie` on the response. Laravel sends an expired cookie in its place so the browser deletes it:

```go
func Dismiss(request *httpx.Request) *httpx.Response {
    return httpx.Text("Dismissed").WithoutCookie("tour")
}
```

If the cookie was originally set with a custom path or domain, the browser only deletes it when the removal cookie specifies the same path and domain. In that case, pass a `Cookie` with those attributes:

```go
httpx.Text("Dismissed").WithCookie(&http.Cookie{Name: "tour", Value: "", Path: "/admin", MaxAge: -1})
```

<a name="cookies-and-encryption"></a>
## Cookies and encryption

The `EncryptCookies` middleware runs first in the `web` [middleware group](middleware.md#middleware-groups) and encrypts every outgoing cookie using your application's [encryption key](encryption.md#configuration). When the browser sends those cookies back on subsequent requests, `EncryptCookies` decrypts them before your handler runs. If a cookie fails decryption because a visitor tampered with it, `EncryptCookies` discards it and `request.cookie(...)` returns `nil`.

> [!WARNING]
> `EncryptCookies` encrypts only the cookies on responses that pass back through it. A middleware that runs outside the `web` group, such as a global middleware, sends its cookies unencrypted.

<a name="excluding-cookies-from-encryption"></a>
### Excluding cookies from encryption

Sometimes JavaScript or another application needs to read a cookie, such as a script that applies the visitor's color theme before the page renders. To exclude specific cookies from encryption, replace `EncryptCookies` inside `WithMiddleware` in `main.go`:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/foundation"
    "github.com/deonthomasgy/laravel-go/framework/middleware"
)

foundation.New(func(app *foundation.Application) {
    app.WithMiddleware(func(m *middleware.Collection) {
        m.Replace(middleware.EncryptCookies(middleware.EncryptCookiesConfig{
            Except: []string{"theme"},
        }))
    })
})
```

For JavaScript to read the cookie in the browser, also disable `HttpOnly` when you attach it:

```go
httpx.Text("Saved").WithCookie(&http.Cookie{Name: "theme", Value: "dark", HttpOnly: false})
```

> [!WARNING]
> Only exclude cookies that don't contain sensitive data. Visitors can read and modify an unencrypted cookie, so always treat its value as untrusted input.

<a name="testing"></a>
## Testing

In tests, send an incoming cookie with `cookie`, and assert outgoing cookies with `AssertCookie` and `AssertCookieExpired`. Both work with plain values, so you don't need to encrypt or decrypt cookies yourself:

```go
import (
    "testing"
    "github.com/deonthomasgy/laravel-go/framework/testing"
    "github.com/deonthomasgy/laravel-go/framework/foundation"
)

func TestThemeCanBeChanged(t *testing.T, app *foundation.Application) {
    testing.Get(app, "/").WithCookie("theme", "dark").Run().AssertSee("Your theme is dark")

    testing.Post(app, "/theme").Run().AssertCookie("theme", "dark")

    testing.Post(app, "/tour/dismiss").Run().AssertCookieExpired("tour")
}
```

To learn more about carrying cookies from one response to the next request with `WithCookiesFrom`, check out the testing guide's section on [cookies and sessions](testing.md#cookies-and-sessions).
