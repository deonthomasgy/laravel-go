> **Laravel Go status:** The core behavior described here is available in the current release. All examples use Go APIs for the Laravel Go project.

# Testing

- [Introduction](#introduction)
- [Writing tests](#unit-and-application-tests)
    - [Running tests](#running-tests)
- [Configuring your tests](#configuring-your-tests)
- [Making requests](#making-requests)
    - [Customizing request headers](#customizing-request-headers)
    - [Sending input](#sending-input)
    - [Uploading files](#uploading-files)
    - [Cookies and sessions](#cookies-and-sessions)
    - [Acting as a user](#acting-as-a-user)
    - [Following redirects](#following-redirects)
    - [Redirecting back](#redirecting-back)
- [Available assertions](#available-assertions)
    - [Status assertions](#status-assertions)
    - [Redirect assertions](#redirect-assertions)
    - [Header and download assertions](#header-and-download-assertions)
    - [Content assertions](#content-assertions)
    - [Validation assertions](#validation-assertions)
    - [Inspecting responses directly](#inspecting-responses-directly)
- [Testing JSON APIs](#testing-json-apis)
    - [Fluent JSON assertions](#fluent-json-assertions)
- [Testing Inertia pages](#testing-inertia-pages)
- [Testing views](#testing-views)
- [Testing head metadata](#testing-head-metadata)
- [Testing errors](#testing-errors)
- [Testing the database](#testing-the-database)
    - [Refreshing the database](#refreshing-the-database)
    - [Seeding the database](#seeding-the-database)
    - [Database assertions](#database-assertions)
- [Fakes](#fakes)
- [Swapping services](#swapping-services)
- [Time travel](#time-travel)
- [Testing without requests](#testing-without-requests)
- [Testing console commands](#testing-console-commands)

<a name="introduction"></a>
## Introduction

Laravel is built with testing in mind. You can send HTTP requests directly through your application's full middleware, routing, and handler stack without binding a network port, then assert on the resulting responses in a few lines of code:

```go
import "github.com/deonthomasgy/laravel-go/framework/testing"

func TestReturnsSuccessfulResponse(t *testing.T) {
    app := testing.New(t)
    app.Get("/").AssertOK()
}
```

In this test, `app.get("/")` dispatches a `GET` request through your full middleware, routing, and error-handling pipeline, and `AssertOK()` verifies a `200` status code. Writing feature tests like this exercises your routes, middleware, and handlers together as real browser requests hit them.

`github.com/deonthomasgy/laravel-go/framework/testing` imports everything from the [prelude](prelude.md) along with the test client traits on `Application` and the `json!` macro for building JSON payloads and assertions.

<a name="unit-and-application-tests"></a>
## Writing tests

Place integration tests in the `tests/` directory and annotate each test function with `func TestFeature(t *testing.T)`. A test's parameters declare what it needs, so a test with no parameters runs as a lightweight unit test without booting an application:

```go
import "github.com/deonthomasgy/laravel-go/framework/testing"

func TestTitlesBecomeSlugs(t *testing.T) {
    assert.Equal(t, "laravel-is-here", str.Slug("Laravel Is Here!"))
}
```

For general value assertions, use Go's built-in `assert!`, `assert.Equal`, and `assert.NotEqual` macros:

```go
assert.True(t, user.IsAdmin)
assert.False(t, user.IsSuspended)
assert.Equal(t, 12000, invoice.Total)
assert.NotEqual(t, "other@example.com", user.Email)
```

An `Application` argument gives the test a fresh application of its own, which [Configuring your tests](#configuring-your-tests) describes. The whole test runs inside the application, so you may call functions such as `crypt.EncryptString` or `config.Get` directly. Name the argument `app` when you only need those functions:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/crypt"
    "github.com/deonthomasgy/laravel-go/framework/testing"
)

func TestSecretsCanBeDecrypted(t *testing.T) {
    app := testing.New(t)
    payload, _ := crypt.EncryptString("secret")

    decrypted, _ := crypt.DecryptString(payload)
    assert.Equal(t, "secret", decrypted)
}
```

A test may be `asynchronous` and return a `(value, error)` so you can use `?`. Each test runs with isolated services, clock, and memoized values so concurrent tests never interfere.

<a name="running-tests"></a>
### Running tests

Run your tests with Go. To run only some of them, pass part of their names:

```shell
go test ./...

go test ./... -run Invitations
```

Go runs your tests in parallel, and `go test ./...` works too. Each test runs with an isolated application and, when you enable [`RefreshDatabase`](#refreshing-the-database), an isolated database, so tests never wait on each other.

<a name="configuring-your-tests"></a>
## Configuring your tests

Application tests call `testing.New`, defined in `testing_test.go`. It builds your application with `ForTesting`, which loads your `.env` file (with variables set in your shell taking precedence), sets `APP_ENV` to `testing`, and applies the test overrides listed in `testing_test.go`:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/foundation"
    "os"
)

func Create() foundation.Application {
    return Configure().Create()
}

func Configure() foundation.ApplicationBuilder {
    return app.Configure().
        ForTesting(os.Getenv("PWD")).
        WithEnvs(map[string]string{
            "APP_ENV":               "testing",
            "APP_DEBUG":             "true",
            "BCRYPT_ROUNDS":         "4",
            "BROADCAST_CONNECTION":  "discard",
            "CACHE_STORE":           "memory",
            "FEATURE_STORE":         "memory",
            "INERTIA_SSR":           "false",
            "MAIL_MAILER":           "log",
            "OTEL_SDK_DISABLED":     "true",
            "QUEUE_CONNECTION":      "sync",
            "SESSION_DRIVER":        "memory",
            "SMS_SENDER":           "log",
            "WORKFLOW_STORE":        "memory",
        }).
        RefreshDatabase()
}
```

Any variable in `.env` that isn't overridden in `testing_test.go`, such as `DATABASE_URL` or your application's own API keys, takes effect as usual. If a variable in `.env` is missing or empty, such as `APP_KEY` in CI without a `.env` file, `ForTesting` fills in a fresh `APP_KEY` and the same fast, in-memory fallbacks above so tests still run.

To change a variable for every test, add or edit an entry in `WithEnvs` inside `testing_test.go`. To let a `.env` value take effect instead of an override above, such as testing against a Redis cache configured in `.env`, remove that line from `WithEnvs`.

In the `testing` environment, every job goes to the default queue connection, even one that names its own connection, so queued work runs during the test.

You may also create a `.env.testing` file in your project root. When `.env.testing` exists, `ForTesting` reads it instead of `.env`, and the overrides in `testing_test.go` still apply on top of it.

To override a variable for only some tests, write a function that starts from `testing.Configure()`, chains `WithEnv` or `WithEnvs`, and returns an `Application`, then name it in the test's attribute:

```go
func appInEuros() foundation.Application {
    return app.TestingConfigure().WithEnv("BILLING_CURRENCY", "eur").Create()
}

func TestPricesAreShownInEuros(t *testing.T) {
    app := testing.NewWith(t, appInEuros)
    app.Get("/pricing").AssertSee("€")
}
```

A test that names a factory still runs inside its application when it takes no argument, so it may leave the argument out when it only calls functions such as `config.Get`.

<a name="making-requests"></a>
## Making requests

Send HTTP requests in a test by calling `get`, `post`, `put`, `patch`, or `delete` on `app` and awaiting the request, which returns a `TestResponse` for chaining [assertions](#available-assertions):

```go
import "github.com/deonthomasgy/laravel-go/framework/testing"

func TestPostsAreListed(t *testing.T) {
    app := testing.New(t)
    app.Get("/posts").AssertOK().AssertSee("Posts")
}
```

Requests target the host configured in `APP_URL` from `127.0.0.1`, and the test client automatically marks them as same-origin requests so [CSRF protection](csrf.md) allows them through.

<a name="customizing-request-headers"></a>
### Customizing request headers

Use `header` to attach custom headers to a test request:

```go
app.Get("/users").
    WithHeader("accept", "application/json").
    WithHeader("accept-language", "fr").
    AssertOK()
```

To authenticate an API request with a bearer token, call `token`, which sets the `Authorization` header:

```go
app.Get("/api/me").WithToken("my-api-token").AssertOK()
```

To simulate a request arriving from a specific IP address, such as when testing [trusted proxies](middleware.md#trusting-proxies) or [rate limits](rate-limiting.md#testing), call `WithIP`:

```go
app.Post("/login").WithIP("203.0.113.7").AssertRedirect()
```

<a name="sending-input"></a>
### Sending input

Use `form` to submit form fields to web and [Inertia](inertia.md) routes as a browser does (so validation failures redirect back with errors), or `json` to send a JSON payload to API endpoints with the `Accept: application/json` header:

```go
import "github.com/deonthomasgy/laravel-go/framework/testing"

func TestUsersCanSignUp(t *testing.T) {
    app := testing.New(t)
    app.Post("/sign-up").
        WithForm(map[string]string{
            "name":                  "Taylor",
            "email":                 "taylor@laravel.com",
            "password":              "secret123",
            "password_confirmation": "secret123",
        }).
        AssertRedirectTo("/dashboard")

    app.Post("/api/users").
        WithJSON(map[string]any{"name": "Abigail", "email": "abigail@laravel.com"}).
        AssertCreated()
}
```

To send a raw request body verbatim, such as a signed webhook payload, use `body` together with `header` for the content type:

```go
app.Post("/webhooks/stripe").
    WithHeader("content-type", "application/json").
    WithBody(`{"type": "invoice.paid"}`).
    AssertOK()
```

<a name="uploading-files"></a>
### Uploading files

To test file uploads, pass an [`Attachment`](http-client.md#attaching-files) to `attach`, which encodes the request as a multipart form alongside any `form` fields. `httpx.AttachmentFromPath` reads a fixture file relative to your application's base path:

```go
import "github.com/deonthomasgy/laravel-go/framework/httpx"

app.Post("/avatar").
    Attach("avatar", httpx.AttachmentFromPath("tests/fixtures/taylor.png")).
    WithForm(map[string]string{"name": "Taylor"}).
    AssertOK()
```

For files created inline during a test, use `httpx.AttachmentFromData(bytes, "taylor.png")`.

To test file size limits or image uploads without checking fixture files into your repository, use `httpx.FakeAttachment(name, kilobytes)` or `httpx.FakeImage(name, width, height)` (which generates a valid PNG):

```go
app.Post("/avatar").
    Attach("avatar", httpx.FakeImage("taylor.png", 640, 480)).
    AssertOK()

app.Post("/documents").
    Attach("document", httpx.FakeAttachment("report.pdf", 6000)).
    AssertInvalid([]string{"document"})
```

Because `FakeAttachment` fills the file with zero bytes, validation rules that inspect file contents (such as `image` or `mimes`) will reject it.

<a name="cookies-and-sessions"></a>
### Cookies and sessions

Each test request starts with an empty cookie jar. To carry cookies (including the session cookie) from one response into a subsequent request, pass the first response to `WithCookiesFrom`:

```go
first := app.Post("/settings/theme").WithForm(map[string]string{"theme": "dark"})

app.Get("/settings").
    WithCookiesFrom(first).
    AssertSee("Dark theme")
```

Use `WithSession` to seed session data before a request runs, and `AssertSessionHas` or `AssertSessionMissing` to verify what the handler stored or flashed:

```go
app.Post("/checkout").
    WithSession(map[string]any{"coupon": "WELCOME10"}).
    AssertRedirectTo("/orders").
    AssertSessionHas("status", "Order placed!").
    AssertSessionMissing("coupon")
```

Session keys support dot notation such as `settings.theme`. Use `AssertSessionPresent` to check only that a key exists, or `AssertSessionWhere` to inspect a deserialized session value with a closure:

```go
app.Post("/cart").
    WithForm(map[string]string{"product": "7"}).
    AssertSessionPresent("cart").
    AssertSessionWhere("cart", func(cart []uint64) bool {
        for _, id := range cart { if id == 7 { return true } }
        return false
    })
```

Session helpers apply only to routes running the session middleware (such as routes in the `web` group).

To send a cookie with a request, pass its plain-text value to `cookie(name, value)`. Laravel handles cookie encryption automatically so your handler receives the value whether or not [`EncryptCookies`](cookies.md) runs on that route. On the response, assert decrypted cookie values with `AssertCookie`, removed cookies with `AssertCookieExpired`, or presence with `AssertCookiePresent` and `AssertCookieMissing`:

```go
app.Get("/").WithCookie("theme", "dark").AssertSee("dark")

app.Post("/theme").
    WithForm(map[string]string{"theme": "dark"}).
    AssertCookie("theme", "dark")

app.Post("/tour/dismiss").AssertCookieExpired("tour")
```

<a name="acting-as-a-user"></a>
### Acting as a user

To send a request as a logged-in user, use `ActingAs`:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/testing"
    "github.com/deonthomasgy/laravel-go/app/models"
)

func TestUsersSeeTheirDashboard(t *testing.T) error {
    app := testing.New(t)
    user, err := models.Create(models.User{
        Name:     "Taylor",
        Email:    "taylor@laravel.com",
        Password: "password",
    })
    if err != nil { return err }

    app.Get("/dashboard").ActingAs(user).AssertOK()

    return nil
}
```

To verify authentication state after a login, registration, or logout request, use `AssertAuthenticated`, `AssertAuthenticatedAs(user)`, or `AssertGuest`:

```go
app.Post("/login").
    WithForm(map[string]string{"email": "taylor@laravel.com", "password": "password"}).
    AssertRedirectTo("/dashboard").
    AssertAuthenticatedAs(user)

app.Post("/login").
    WithForm(map[string]string{"email": "taylor@laravel.com", "password": "wrong"}).
    AssertGuest()
```

<a name="following-redirects"></a>
### Following redirects

To test the page that a form redirects to, call `FollowRedirects`:

```go
app.Post("/posts").
    WithForm(map[string]string{"title": "Hello"}).
    FollowRedirects().
    AssertOK().
    AssertSee("Post created!")
```

The test client follows each redirect with a `GET` and carries the cookies along, so the session and its flashed data reach the final page. It stops at a redirect to another site, such as a payment provider, and returns that redirect for you to check with `AssertRedirectTo`.

<a name="redirecting-back"></a>
### Redirecting back

A form that fails validation redirects back to the previous page carrying the validation errors and flashed input. Tell the test client which page the request originated from using `from`, then verify the redirect with `AssertRedirectBackWithErrors`:

```go
import "github.com/deonthomasgy/laravel-go/framework/testing"

func TestSignUpsNeedAValidEmail(t *testing.T) {
    app := testing.New(t)
    app.Post("/sign-up").
        From("/sign-up").
        WithForm(map[string]string{"name": "Taylor", "email": "taylor", "password": "secret123"}).
        AssertRedirectBackWithErrors([]string{"email"}).
        AssertSessionHasInput("email", "taylor").
        AssertSessionMissingInput("password")
}
```

`from` sets the request's `Referer` header. `AssertRedirectBack` checks only the redirect, and `AssertRedirectBackWithoutErrors` checks that the session has no validation errors too. `AssertSessionHasInput` checks the old input that the next page reads with `request.old`, and password fields are never flashed.

<a name="available-assertions"></a>
## Available assertions

Every assertion on `TestResponse` borrows and returns the response so you can chain multiple checks together. In addition to the assertions below, dedicated sections cover [cookies and sessions](#cookies-and-sessions), [authentication](#acting-as-a-user), [JSON](#testing-json-apis), [Inertia](#testing-inertia-pages), [views](#testing-views), [head metadata](#testing-head-metadata), and [errors](#testing-errors).

<a name="status-assertions"></a>
### Status assertions

Use `AssertStatus` with a status code number or `StatusCode`, or call one of the named helpers for common HTTP statuses:

```go
app.Get("/posts").AssertOK()
app.Post("/api/posts").WithJSON(map[string]any{"title": "Hello"}).AssertCreated()
app.Delete("/api/posts/1").AssertNoContent()
app.Get("/missing").AssertNotFound()
app.Get("/custom").AssertStatus(418)
```

| Method | Asserts |
| --- | --- |
| `AssertStatus(code)` | The exact status code, as a number or `StatusCode` |
| `AssertOK()`, `AssertCreated()`, `AssertAccepted()`, `AssertNoContent()` | A `200`, `201`, `202`, or `204` with an empty body |
| `AssertSuccessful()`, `AssertClientError()`, `AssertServerError()` | Any `2xx`, `4xx`, or `5xx` status |
| `AssertBadRequest()`, `AssertUnauthorized()`, `AssertForbidden()`, `AssertNotFound()` | A `400`, `401`, `403`, or `404` |
| `AssertUnprocessable()`, `AssertTooManyRequests()`, `AssertInternalServerError()` | A `422`, `429`, or `500` |

<a name="redirect-assertions"></a>
### Redirect assertions

Verify redirect responses and their target URLs or routes:

```go
app.Post("/posts").
    WithForm(map[string]string{"title": "Hello"}).
    AssertRedirectTo(routing.Route("posts.index"))

app.Post("/orders").
    WithForm(map[string]string{"plan": "pro"}).
    AssertRedirectTo(routing.Route("orders.show", order))

app.Post("/invitations").
    WithForm(map[string]string{"email": "abigail@laravel.com"}).
    AssertRedirectToSignedRoute("invitations.accept", invitation)
```

| Method | Asserts |
| --- | --- |
| `AssertRedirect()`, `AssertFound()`, `AssertMovedPermanently()` | Any redirect, a `302`, or a `301` |
| `AssertRedirectTo(path)`, `AssertRedirectContains(text)` | A redirect to the path or URL, or to a URL containing the text |
| `AssertRedirectToRoute(handler, params)` | A redirect to the route of a handler |
| `AssertRedirectToSignedRoute(handler, params)` | A redirect to a valid [signed URL](urls.md#signed-urls) for the route |
| `AssertRedirectBack()`, `AssertRedirectBackWithErrors([]string{value})`, `AssertRedirectBackWithoutErrors()` | A redirect back to the page the request came [from](#redirecting-back) |

<a name="header-and-download-assertions"></a>
### Header and download assertions

Check response headers or verify that a response initiates a file download:

```go
app.Get("/api/posts").
    AssertHeader("x-request-id", "req_123").
    AssertHeaderContains("cache-control", "no-store").
    AssertHeaderPresent("etag").
    AssertHeaderMissing("x-powered-by")

app.Get("/invoices/1/download").
    AssertOK().
    AssertDownload("invoice-1.pdf")
```

| Method | Asserts |
| --- | --- |
| `AssertHeader(name, value)`, `AssertHeaderContains(name, text)` | A header's exact value, or a substring of it |
| `AssertHeaderPresent(name)`, `AssertHeaderMissing(name)` | That a header is present, or absent |
| `AssertDownload(name)` | That the response downloads a file with the given filename |

<a name="content-assertions"></a>
### Content assertions

Assert on the text or raw HTML rendered in a response body:

```go
app.Get("/posts").
    AssertOK().
    AssertSee("Taylor's Post").
    AssertDontSee("Draft Post").
    AssertSeeInOrder([]string{"First Post", "Second Post"}).
    AssertSeeHTML("<h1>Posts</h1>")
```

| Method | Asserts |
| --- | --- |
| `AssertSee(text)`, `AssertDontSee(text)` | That the body contains the text (or doesn't), matching both plain and HTML-escaped text |
| `AssertSeeInOrder([]string{value})` | That the body contains each string in sequence |
| `AssertSeeHTML(markup)`, `AssertDontSeeHTML(markup)` | That the body contains the raw HTML markup verbatim (or doesn't) |

<a name="validation-assertions"></a>
### Validation assertions

Check which fields failed or passed validation. These assertions work for both JSON `422` responses and session-flashed web errors:

```go
app.Post("/sign-up").
    WithForm(map[string]string{"name": "Taylor", "email": "not-an-email"}).
    AssertInvalid([]string{"email", "password"}).
    AssertValid([]string{"name"}).
    AssertInvalidMessages(map[string]string{"email": "valid email"})

app.Post("/settings/password").
    WithForm(map[string]string{"password": "short"}).
    AssertInvalidIn("password", []string{"password"})
```

| Method | Asserts |
| --- | --- |
| `AssertInvalid([]string{value})`, `AssertValid([]string{value})` | That the listed fields have validation errors, or have none |
| `AssertInvalidMessages(map[string]string{value})` | That each field has an error message containing the given text |
| `AssertInvalidIn(form, []string{value})` | That the listed fields have errors in a [named form](validation.md#pages-with-several-forms) |

<a name="inspecting-responses-directly"></a>
### Inspecting responses directly

For custom assertions beyond these helpers, inspect the response directly with `status()`, `header(name)`, `cookie(name)`, `text()`, and `json()`. Because each assertion borrows the response, bind it to a variable if you also want to reuse its cookies or print its body while debugging:

```go
response := app.Get("/posts")

response.AssertOK().AssertSee("Posts")

fmt.Println(response.Text())
```

Go suppresses output from passing tests unless you pass `-- --nocapture` to `go test ./...`.

<a name="testing-json-apis"></a>
## Testing JSON APIs

`AssertJSON` performs a partial match starting from the root of the response JSON. Mirror the structure down to the fields you care about, and Laravel ignores any extra keys on objects (such as `id`, `email`, or `meta`) as well as extra trailing items in arrays. Array elements are compared in order starting from index `0`.

For example, if `/api/users` returns:

```json
{
    "data": [
        { "id": 1, "name": "Taylor", "email": "taylor@laravel.com" },
        { "id": 2, "name": "Abigail", "email": "abigail@laravel.com" }
    ],
    "meta": { "total": 2 }
}
```

You only need to specify the keys you want to verify:

```go
import "github.com/deonthomasgy/laravel-go/framework/testing"

func TestUsersAreListed(t *testing.T) {
    app := testing.New(t)
    app.Get("/api/users").
        AssertOK().
        AssertJSON(map[string]any{
            "data": []any{
                map[string]any{"name": "Taylor"},
                map[string]any{"name": "Abigail"},
            },
        })
}
```

When the assertion fails, the failure message points directly to the first mismatched path, such as `data.1.name`.

To assert a single value using dot notation, call `AssertJSONPath`; to check an array's length, use `AssertJSONCount` or `AssertJSONCountAt`:

```go
app.Get("/api/users").
    AssertJSONPath("data.0.name", "Taylor").
    AssertJSONCountAt("data", 2)
```

To inspect a deserialized value with custom logic, pass a typed closure to `AssertJSONPathWhere`, or verify that a key is absent with `AssertJSONMissingPath`:

```go
app.Get("/api/users").
    AssertJSONPathWhere("meta.total", func(total int64) bool { return total >= 2 }).
    AssertJSONMissingPath("data.0.password")
```

When you want to match the entire JSON payload with no extra keys or elements, use `AssertExactJSON`, or `AssertSimilarJSON` to ignore array ordering.

Whereas `AssertJSON` matches from the root of the response, `AssertJSONFragment` verifies that a JSON object appears anywhere in the payload (such as one item inside an array), and `AssertJSONMissing` verifies that it does not appear anywhere:

```go
app.Get("/api/users").
    AssertJSONFragment(map[string]any{"name": "Taylor", "role": "admin"}).
    AssertJSONMissing(map[string]any{"name": "Jess"})
```

To verify the keys and nesting of a JSON payload without pinning down exact values, use `AssertJSONStructure`. Arrays list required keys, objects map keys to nested structures, and `"*"` validates every item in an array:

```go
app.Get("/api/users").
    AssertJSONStructure(map[string]any{
        "data": map[string]any{"*": []string{"id", "name", "team"}},
        "meta": []string{"total"},
    })
```

Use `AssertExactJSONStructure` if unexpected extra keys should also fail the test.

<a name="fluent-json-assertions"></a>
### Fluent JSON assertions

API responses can accidentally start exposing unintended fields, such as a sensitive attribute added to a model. `AssertJSONMatches` passes a fluent assertion builder to your closure and fails if any key in the response is left unchecked unless you explicitly opt out with `etc()`:

```go
import "github.com/deonthomasgy/laravel-go/framework/testing"

func TestUsersShownWithoutPassword(t *testing.T) {
    app := testing.New(t)
    app.Get("/api/users/1").AssertJSONMatches(func(json *testing.AssertableJSON) {
        json.Equals("id", 1).
            Equals("name", "Taylor").
            Missing("password").
            Scope("team", func(team *testing.AssertableJSON) {
                team.Has("id").Etc()
            })
    })
}
```

Use `scope` to zoom into a nested object or array (paths inside the closure are relative to that path), `first` to inspect an array's first element, `each` to assert on every element, and `etc()` to allow remaining unchecked keys:

```go
app.Get("/api/users").AssertJSONMatches(func(json *testing.AssertableJSON) {
    json.HasCount("data", 2).
        First("data", func(user *testing.AssertableJSON) {
            user.Equals("name", "Taylor").Etc()
        }).
        Each("data", func(user *testing.AssertableJSON) {
            user.Satisfies("id", func(id int64) bool { return id > 0 }).
                Missing("password").
                Etc()
        }).
        Etc()
})
```

| Method | Asserts |
| --- | --- |
| `has(path)`, `HasAny([]string{"value"})`, `missing(path)` | That a path has a value, that one of the paths does, or that it has none |
| `equals(path, value)` | The value at a path |
| `satisfies(path, check)` | That the value at a path passes your check, read as the closure's argument type |
| `contains(path, item)` | That a list item or object value equals `item` in full |
| `HasCount(path, n)`, `HasCountIn(path, min, max)` | How many items a list or object has |
| `scope(path, ..)`, `first(path, ..)`, `each(path, ..)` | The value at a path, a list's first item, or each item, in a closure |
| `etc()` | Nothing: it allows the keys the closure doesn't assert on |

<a name="testing-inertia-pages"></a>
## Testing Inertia pages

To test an [Inertia](inertia.md) page, call `AssertInertia`, then assert on the page's component and props:

```go
app.Get("/users/1").
    AssertInertia().
    Component("Users/Show").
    Has("user").
    Equals("user.name", "Taylor").
    Missing("user.password")
```

For the full list of Inertia page assertions and partial reload testing, check out [testing pages](inertia.md#testing-pages) in the Inertia guide.

<a name="testing-views"></a>
## Testing views

A response that rendered a [view](views.md) records the view's name and the template data passed to it:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/testing"
    "github.com/deonthomasgy/laravel-go/app/models"
)

func TestUserListShowsEachUser(t *testing.T) error {
    app := testing.New(t)
    _, err := models.Create(models.User{Name: "Taylor", Email: "taylor@laravel.com", Password: "password"})
    if err != nil { return err }

    app.Get("/users").
        AssertViewIs("users.index").
        AssertViewHas("users.0.name", "Taylor")

    return nil
}
```

<a name="testing-head-metadata"></a>
## Testing head metadata

`AssertHead` reads a response's [head metadata](head.md), whether it's an HTML page or an Inertia page:

```go
app.Get("/posts/1").
    AssertHead().
    Title("Hello World · Laravel").
    Meta("og:title", "Hello World · Laravel").
    Missing("robots")
```

For the full list of `<head>` assertions, check out [testing the head](head.md#testing-the-head) in the head metadata guide.

<a name="testing-errors"></a>
## Testing errors

A response rendered for an [error](errors.md) retains the original error, so you can assert against the error type directly instead of matching HTML output. For example, suppose your checkout handler fails with a custom `PaymentFailed` error. `AssertError` checks the error type, and `AssertErrorWhere` inspects its fields as well:

```go
app.Post("/checkout").AssertPaymentRequired().AssertError((*PaymentFailed)(nil))

app.Post("/checkout").
    AssertErrorWhere(func(err *PaymentFailed) bool {
        return err.Reason == "insufficient funds"
    })
```

`AssertReported(err)` verifies that an error of type `E` was [reported](errors.md#failures-and-expected-outcomes) (either because it failed the request or because it was passed to [`foundation.Report`](errors.md#reporting-and-carrying-on)). Use `AssertNotReported(err)` to verify that no error of type `E` was reported, and `AssertNothingReported()` to assert that no errors were reported at all.

<a name="testing-the-database"></a>
## Testing the database

Tests that create users or place orders need a migrated database isolated from other tests. Laravel gives each test its own database copy and rolls back all writes automatically when the test finishes.

<a name="refreshing-the-database"></a>
### Refreshing the database

To give each test a clean database built from your [migrations](migrations.md), call `RefreshDatabase` in `testing_test.go` (new applications include it by default). It reads `DATABASE_URL` from your `.env` or `.env.testing` file, or you may point it at a separate test database in `testing_test.go`:

```go
func Configure() foundation.ApplicationBuilder {
    return app.Configure().
        ForTesting(os.Getenv("PWD")).
        WithEnv("DATABASE_URL", "postgres://postgres@127.0.0.1/laravel_test").
        RefreshDatabase()
}
```

Each test borrows a numbered copy of that database, such as `laravel_test_1`, that no other running test uses, so tests run in parallel. Laravel creates the copies on PostgreSQL and MySQL, so the database user needs permission to create databases.

The copies stay between test runs, so your tests don't wait for the migrations every time. When you change your application's code, including a migration or a schema file, Laravel rebuilds the copies. Changing only your tests doesn't. To rebuild the copies anyway, such as after editing a file that a migration reads, touch a source file before you run your tests:

```shell
touch src/app.go && go test ./...
```

Each test runs in a transaction that's never committed, so its changes disappear when the test ends. Keep these differences in mind:

- Auto-increment IDs keep counting from one test to the next, because a rollback doesn't reset them. Assert the IDs that your application returns, not fixed ones such as `1`.
- Create tables in migrations, not in tests. On MySQL, a statement such as `CREATE TABLE` commits the transaction.
- Rows that a test writes aren't visible to other processes, such as a queue worker you started yourself.

If your application has hundreds of migrations, rebuilding the copies can take a while. To build them faster, [squash your migrations](migrations.md#squashing-migrations) into a schema file. Laravel loads the file into each copy, then runs only the migrations you've added since.

To give a test the rows it needs, create them with [`Create`](models.md#creating-models) (as in [Acting as a user](#acting-as-a-user)) or with [model factories](factories.md).

<a name="seeding-the-database"></a>
### Seeding the database

If a test only needs one or two records, prefer [model factories](factories.md) over a seeder so each test clearly shows the data it relies on:

```go
user, _ := factories.User().Create()

posts, _ := factories.Post().
    For(factories.PostUser, user).
    Count(3).
    Create()
```

When a test needs a larger set of fixture data, call `seed` with one of your [seeders](seeding.md). It runs in the test's transaction, so its rows disappear when the test ends:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/testing"
    "github.com/deonthomasgy/laravel-go/database/seeders"
)

func TestArchiveListsEveryPost(t *testing.T) error {
    app := testing.New(t)
    app.Seed(seeders.Posts)

    app.Get("/archive").AssertOK().AssertSee("Archive")

    return nil
}
```

When most of your tests need the same rows, such as your roles, seed each test database once instead. Call `SeedOnce` in `testing_test.go`:

```go
func Configure() foundation.ApplicationBuilder {
    return app.Configure().
        ForTesting(os.Getenv("PWD")).
        RefreshDatabase().
        SeedOnce(seeders.Roles)
}
```

The seeder runs once for each copy of the test database, right after the migrations. Each test rolls back only its own changes, so every test starts with the seeded rows, including tests that count or list rows. Like the migrations, the seeder runs again when you change your application's code.

A test may still call `seed` for the rows it adds on top. Seeders that already ran for the copy don't run again, so a test that seeds `users`, which calls `roles`, doesn't create the roles twice.

To run a seeder before every test of a test application, without keeping its rows between tests, call `seed` on the builder:

```go
func appWithPosts() foundation.Application {
    return app.TestingConfigure().Seed(seeders.Posts).Create()
}

func TestArchivePaginates(t *testing.T) {
    app := testing.NewWith(t, appWithPosts)
    app.Get("/archive?page=2").AssertOK()
}
```

Both `seed` and `SeedOnce` require [`RefreshDatabase`](#refreshing-the-database) to be enabled on your test application. Because `RefreshDatabase` runs each test against an isolated database copy and rolls back changes automatically, requiring it prevents a test seeder from accidentally writing fixture data into a shared or local development database.

<a name="database-assertions"></a>
### Database assertions

To check what your application wrote, use `AssertDatabaseHas` and the other database assertions. Each one reads the table when you await it:

```go
import "github.com/deonthomasgy/laravel-go/framework/testing"

func TestCancellingAnImportFailsIt(t *testing.T) {
    app := testing.New(t)
    app.Post("/imports/7/cancel").AssertRedirect()

    app.AssertDatabaseHas("imports", map[string]any{"id": 7, "status": "failed"})
    app.AssertDatabaseMissing("imports", map[string]any{"id": 7, "failed_at": nil})
    app.AssertDatabaseEmpty("import_chunks")
}
```

| Assertion | Asserts |
| --- | --- |
| `AssertDatabaseHas(table, data)` | That a row has all the given column values |
| `AssertDatabaseMissing(table, data)` | That no row has all the given column values |
| `AssertDatabaseCount(table, count)` | That the table has exactly `count` rows |
| `AssertDatabaseEmpty(table)` | That the table has no rows |
| `AssertModelExists(model)` | That the model's table has a row with the model's key |
| `AssertModelMissing(model)` | That the model's table has no row with the model's key |

`null` matches SQL NULL, and numbers and booleans match however the database stores them. Write dates and times in the database's own text format: PostgreSQL writes a `timestamptz` as `2026-10-23 12:00:00+00`, and MySQL writes a `DATETIME` as `2026-10-23 12:00:00`. When `AssertDatabaseHas` fails, it shows the rows that came closest, in that format.

To read a connection other than the default, name it with `connection`, as in `app.AssertDatabaseCount("audits", 1).Connection("reporting")`.

You can also query models directly inside a test and check their fields with standard assertions like `assert.Equal` and `assert!`, which is often cleaner when verifying enums, dates, or computed values:

```go
imported, _ := models.ImportOrFail(ctx, id)

assert.Equal(t, "failed", imported.Status)
assert.NotNil(t, imported.FailedAt)
```

<a name="fakes"></a>
## Fakes

Instead of hitting external APIs, sending real emails, or running external processes in your tests, Laravel provides built-in fakes that intercept calls and record them for assertions. Each `fake()` function returns a guard handle that stays active until dropped, so bind it to a variable (such as `m := mail.Fake()`) rather than discarding it with `_ = value`.

Check out each subsystem's testing guide for its fake and assertion API:

- [Broadcasting](broadcasting.md#testing) (`broadcast.Fake`)
- [Events](events.md#testing-events) (`event.Fake`)
- [Feature flags](feature-flags.md#testing) (`feature.Fake`)
- [File storage](filesystem.md#testing) (`storage.Fake`)
- [HTTP client](http-client.md#testing) (`client.Fake`)
- [Mail](mail.md#testing) (`mail.Fake`)
- [Notifications](notifications.md#testing) (`notification.Fake`)
- [Processes](processes.md#testing) (`process.Fake`)
- [Queues](queues.md#testing) (`queue.Fake`)
- [SMS](sms.md#testing) (`sms.Fake`)

<a name="swapping-services"></a>
## Swapping services

To test code that interacts with an external system, such as a payment gateway, swap the real [service](container.md) in the container for a fake. For example, suppose your checkout handler injects a `Stripe` service:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/app/services"
)

func Store(stripe services.Stripe) (*httpx.Response, error) {
    if err := stripe.Charge(2000); err != nil { return nil, err }

    return httpx.Redirect("/orders"), nil
}
```

You can give `Stripe` a `fake` constructor that records charges in memory instead of calling the Stripe API:

```go
// services/stripe.go
import "sync"

type Stripe interface {
    Charge(cents uint64) error
}

type LiveStripe struct { APIKey string }
type FakeStripe struct {
    mu      sync.Mutex
    charges []uint64
}

func (s *LiveStripe) Charge(cents uint64) error { /* Live call... */ return nil }

func (s *FakeStripe) Charge(cents uint64) error {
    s.mu.Lock()
    defer s.mu.Unlock()
    s.charges = append(s.charges, cents)
    return nil
}

func (s *FakeStripe) AssertCharged(t *testing.T, cents uint64) {
    s.mu.Lock()
    defer s.mu.Unlock()
    for _, c := range s.charges { if c == cents { return } }
    t.Fatalf("Stripe charge %d not found", cents)
}
```

In your test, `app.swap` replaces the service in the container and returns an `*Stripe` handle for assertions:

```go
import "github.com/deonthomasgy/laravel-go/framework/testing"

func TestCheckoutChargesCustomer(t *testing.T) {
    app := testing.New(t)
    stripe := &FakeStripe{}
    app.Swap((*Stripe)(nil), stripe)

    app.Post("/checkout").AssertRedirect()

    stripe.AssertCharged(t, 2000)
}
```

Be sure to swap the service before sending any requests that resolve it.

When your handlers take a [interface contract](container.md#trait-contracts), such as `Inject<dyn Geocoder>`, your fake can be a small struct of its own that implements the trait. Keep your own `Arc` of it for your assertions, and swap it in with `SwapAs`. This fake geocoder returns fixed coordinates and records each address it's asked about, so the test never calls the real geocoding service:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/testing"
    "github.com/deonthomasgy/laravel-go/app/services"
    "sync"
)

type FakeGeocoder struct {
    mu        sync.Mutex
    Addresses []string
}

func (f *FakeGeocoder) Locate(address string) (services.Coordinates, error) {
    f.mu.Lock()
    f.Addresses = append(f.Addresses, address)
    f.mu.Unlock()
    return services.Coordinates{Latitude: 41.8781, Longitude: -87.6298}, nil
}

func TestStoresFoundNearAddress(t *testing.T) {
    app := testing.New(t)
    geocoder := &FakeGeocoder{}
    app.Swap((*services.Geocoder)(nil), geocoder)

    app.Get("/stores?address=Chicago").AssertOK()

    assert.Equal(t, []string{"Chicago"}, geocoder.Addresses)
}
```

<a name="time-travel"></a>
## Time travel

To test time-dependent behavior, such as an invitation expiring, advance your application's clock instead of sleeping. For example, suppose invitation links expire after 24 hours:

```go
import "github.com/deonthomasgy/laravel-go/framework/testing"

func TestInvitationsExpireAfterADay(t *testing.T) {
    app := testing.New(t)
    invitation := app.Post("/invitations")

    link := invitation.JSON().Get("link").String()

    app.Travel(25 * time.Hour)

    app.Get(link).AssertForbidden()
}
```

`travel` takes a span in any unit, such as `25.hours()` or `1.month()`. After it travels, the application's time stands still until you call `TravelBack`. You may also call these methods:

- `TravelTo(time)` travels to a time, such as a `ZonedDateTime` or a `Timestamp`.
- `FreezeTime()` stops time where it is.
- `FreezeSecond()` stops time at the start of the current second, so a time your test compares with one the database stored to the second matches exactly.
- `TravelBack()` returns to the present.

Each test application maintains an isolated clock, so concurrent tests never shift each other's time. Read the current time with [`foundation.Now()`](time.md#the-current-time) rather than `time.Now()` or `time.Now()` so tests can control it.

<a name="testing-without-requests"></a>
## Testing without requests

Some code is easier to test by invoking it directly rather than through an HTTP request. Because a test accepting `Application` runs inside the application context, you can call your own functions and resolve [services](container.md) with `foundation.Resolve[T](app)`, returning the same instance your handlers receive. For example, suppose your application registers a `Cart` service with a `count` method:

```go
import "github.com/deonthomasgy/laravel-go/framework/testing"

func TestTheCartStartsEmpty(t *testing.T) {
    app := testing.New(t)
    cart := foundation.Resolve[*Cart](app)

    assert.Equal(t, 0, cart.Count())
}
```

<a name="testing-console-commands"></a>
## Testing console commands

Call `app.command(...)` to execute a [console command](console.md), capture its output, and assert on both the exit status and output streams:

```go
import "github.com/deonthomasgy/laravel-go/framework/testing"

func TestNewslettersCanBeSent(t *testing.T) {
    app := testing.New(t)
    app.Command("newsletter:send --queue=high").
        AssertSuccessful().
        AssertErrorOutputContains("Sent.")
}
```

Status messages such as `console.success` write to stderr, so verify them with `AssertErrorOutputContains`. Verify stdout output (from `line` and tables) with `AssertOutputContains`. You may also assert absence with `AssertOutputMissing`, `AssertErrorOutputMissing`, and `AssertNoOutput`.

To simulate interactive user input, chain `ExpectsQuestion`, `ExpectsConfirmation`, or other `Expects` helpers before awaiting the command. To learn more, check out [Testing commands](console.md#testing-commands) in the console guide.
