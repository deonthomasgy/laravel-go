> **Laravel Go status:** The core behavior described here is available in the current release. All examples use Go APIs for the Laravel Go project.

# Error Handling

- [Introduction](#introduction)
- [Debug mode](#debug-mode)
- [Returning errors](#returning-errors)
    - [Defining your own errors](#defining-your-own-errors)
    - [Errors with their own status](#errors-with-their-own-status)
    - [Adding context](#adding-context)
- [HTTP errors](#http-errors)
    - [Aborting when a condition holds](#aborting-when-a-condition-holds)
    - [Headers](#headers)
- [Invalid input](#invalid-input)
- [Failures and expected outcomes](#failures-and-expected-outcomes)
    - [Reporting and carrying on](#reporting-and-carrying-on)
    - [Panics](#panics)
- [Error pages](#error-pages)
- [Customizing the error handler](#customizing-the-error-handler)
    - [Reporting errors](#reporting-errors)
    - [Ignoring errors by type](#ignoring-errors-by-type)
    - [Rendering errors](#rendering-errors)
    - [Adjusting every error response](#adjusting-every-error-response)
    - [Keeping input out of old input](#keeping-input-out-of-old-input)
    - [Errors from packages](#errors-from-packages)
    - [Inspecting errors](#inspecting-errors)
- [Testing errors](#testing-errors)

<a name="introduction"></a>
## Introduction

When you create a new Laravel project, error handling is already configured for you. Whenever a handler returns an error, such as when a requested post doesn't exist or a database query fails, Laravel converts it into an HTTP response: JSON for API clients and an error page for browsers. When an error is a server [failure](#failures-and-expected-outcomes), Laravel also logs it so you can investigate what went wrong.

Whenever you need to customize how your application reports or renders errors, configure the error handler with `WithErrors` in `app.go`.

<a name="debug-mode"></a>
## Debug mode

The `APP_DEBUG` environment variable controls how much detail Laravel exposes when a server failure occurs. When `APP_DEBUG=true`, browsers receive a detailed debug page showing the error, where it happened, its chain of causes, and the incoming request, while JSON responses include the error's type, file, and line.

When `APP_DEBUG=false`, Laravel replaces failure messages with `"Server Error"` so internal messages written for your logs never leak to users. The only exception is a failure raised intentionally for clients with `AbortWith`, such as `httpx.AbortWith(503, "We're upgrading. Back in a minute.")`, which includes that message in JSON responses.

New applications enable debug mode in `.env` for local development:

```ini
APP_DEBUG=true
```

> [!WARNING]
> Always set `APP_DEBUG` to `false` in production. The debug page exposes stack traces, request data, and internal error messages to your users.

<a name="returning-errors"></a>
## Returning errors

Handlers and middleware that can fail return `error`. Using `?`, any type that implements `error` converts automatically into `error`, as does an `error` from a library. Unless the error specifies a status code, Laravel responds with `500 Internal Server Error`:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/httpx"
	"github.com/deonthomasgy/laravel-go/app/models"
)

func Show(req *httpx.Request) *httpx.Response {
	id := req.Param("id")
	user, err := models.User{}.FindOrFail(id)
	if err != nil {
		return httpx.Abort(404)
	}

	return httpx.JSON(user)
}
```

If the database query fails, `FindOrFail` returns a `500` error. If no user matches the given ID, it returns a `404` because `ModelNotFound` carries a [status of `404`](#errors-with-their-own-status).

When you want to return a one-off error without defining a custom error type, create one from a message with `errors.New`:

```go
import (
	"errors"
	"strings"
)

func HeaderRow(contents string) (string, error) {
	lines := strings.SplitN(contents, "\n", 2)
	if len(lines) == 0 || lines[0] == "" {
		return "", errors.New("the import file has no header row")
	}

	return lines[0], nil
}
```

Laravel treats this error as a `500` [failure](#failures-and-expected-outcomes), logging the message while showing `"Server Error"` to users outside debug mode. If you want the message returned to the client instead, use `httpx.AbortWith(500, message)`.

<a name="defining-your-own-errors"></a>
### Defining your own errors

An error type is any struct or enum that implements `error`. New applications include the [standard errors package](https://pkg.go.dev/errors) package, which implements the implementation for you. The `Error() string` attribute defines the error's message and may interpolate fields by name or position:

```go
import (
	"fmt"
	"io"
)

type PaymentError struct {
	Kind   string
	Reason string
	Amount uint64
	Err    error
}

func (e *PaymentError) Error() string {
	switch e.Kind {
	case "Declined":
		return fmt.Sprintf("The card was declined: %s", e.Reason)
	case "BelowMinimum":
		return fmt.Sprintf("The amount %d is below the minimum", e.Amount)
	case "Receipt":
		return fmt.Sprintf("The receipt couldn't be saved: %v", e.Err)
	default:
		return "Payment error"
	}
}
```

Adding `custom error wrapping` lets `?` convert the inner error into your variant automatically, so an `error` becomes `PaymentError{Kind: "Receipt"}` and keeps the original `error` as its cause:

```go
import "os"

func SaveReceipt(path string, contents string) error {
	err := os.WriteFile(path, []byte(contents), 0644)
	if err != nil {
		return &PaymentError{Kind: "Receipt", Err: err}
	}

	return nil
}
```

<a name="errors-with-their-own-status"></a>
### Errors with their own status

To associate an HTTP status code with an error type, such as `409 Conflict` for a double booking, implementation `Status` and add `Status() int`. Returning that error from a handler by returning the error then responds with that status:

```go
type BookingConflict struct{}

func (e BookingConflict) Error() string {
	return "This time slot is already booked"
}

func (e BookingConflict) Status() int {
	return 409
}
```

On an enum, you may give each variant its own status. Any variant without a `Status() int` attribute defaults to `500`:

```go
import "fmt"

type PaymentError struct {
	Kind   string
	Reason string
	Amount uint64
	Err    error
}

func (e *PaymentError) Error() string {
	switch e.Kind {
	case "Declined":
		return fmt.Sprintf("The card was declined: %s", e.Reason)
	case "BelowMinimum":
		return fmt.Sprintf("The amount %d is below the minimum", e.Amount)
	default:
		return e.Err.Error()
	}
}

func (e *PaymentError) Status() int {
	switch e.Kind {
	case "Declined":
		return 402
	case "BelowMinimum":
		return 422
	default:
		return 500
	}
}
```

The status may be a numeric code such as `402` or a `StatusCode` constant such as `402`.

You can't implementation `Status` on an error type defined in another package. Instead, map its status inside `WithErrors` in `app.go`. Mapping a type there also overrides a implemented status, such as one from a package:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/foundation"
	"github.com/deonthomasgy/laravel-go/framework/errors"
	"github.com/deonthomasgy/laravel-go/framework/database/sql"
)

foundation.New(func(app *foundation.Application) {
	app.WithErrors(func(handler *errors.Handler, config *errors.Config) {
		handler.Status((*sql.Error)(nil), 503)
	})
})
```

To assign a status to a single error at the point you return it, wrap it with `httpx.Error`:

```go
return httpx.Error(409, BookingConflict{})
```

<a name="adding-context"></a>
### Adding context

Low-level errors such as `"No such file or directory"` rarely explain what your application was doing when they happened. To attach context for your logs, call `context` or `fmt.Errorf` on any `(value, error)`. The `ErrorContext` trait is included in the [prelude](prelude.md):

```go
import (
	"fmt"
	"os"
)

licenseBytes, err := os.ReadFile("license.txt")
if err != nil {
	return fmt.Errorf("the license can't be read: %w", err)
}
license := string(licenseBytes)

post, err := Post{}.FindOrFail(id)
if err != nil {
	return fmt.Errorf("the post `%s` can't be loaded: %w", id, err)
}
```

The context becomes the outer message and the original error becomes its cause, so your logs read ``the post `42` can't be loaded: no such table: posts``. The error keeps its original type, caller location, and status code, so a `404` with context is still a `404` and JSON logs still report the underlying error type rather than `error`.

Context is meant for developers, not end users. Laravel logs and reports it and displays it on the [debug page](#debug-mode), but omits it from normal responses so you can safely include IDs or tenant names. A `404` with context still responds with `"Not Found"`. To customize the message users see, customize your [error pages](#error-pages).

<a name="http-errors"></a>
## HTTP errors

Sometimes a handler needs to stop and return an HTTP status directly, such as `404 Not Found` or `403 Forbidden`. The `abort!` macro returns from the handler immediately using the status code and optional message you provide. For example, if your `User` model has a `banned` field, this handler hides profiles of banned users:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/httpx"
	"github.com/deonthomasgy/laravel-go/app/models"
)

func Show(req *httpx.Request) *httpx.Response {
	user, err := models.User{}.FindOrFail(req.Param("id"))
	if err != nil {
		return httpx.Abort(404)
	}

	if user.Banned {
		return httpx.Abort(404)
	}

	return httpx.JSON(user)
}
```

The status may be a number or a `StatusCode`, and the optional message accepts `format!` arguments:

```go
httpx.Abort(403)

httpx.AbortWith(409, fmt.Sprintf("The name `%s` is taken.", user.Name))
```

To turn an `nil` into an HTTP error, call `if err != nil { return httpx.Abort(404) }`. Its `OrAbort` trait is included in the [prelude](prelude.md):

```go
user, err := User{}.Find(id)
if err != nil {
	return httpx.Abort(404)
}
```

<a name="aborting-when-a-condition-holds"></a>
### Aborting when a condition holds

You may abort conditionally with `AbortIf` (which fails when the condition is `true`) and `AbortUnless` (which fails when it's `false`). For example, if your `Post` model has a `UserID` field, this handler allows only the post's author to edit it:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/httpx"
	"github.com/deonthomasgy/laravel-go/framework/view"
	"github.com/deonthomasgy/laravel-go/app/models"
)

func Edit(req *httpx.Request) *httpx.Response {
	user := req.Context().Value("user").(*models.User)
	post, err := models.Post{}.FindOrFail(req.Param("id"))
	if err != nil {
		return httpx.Abort(404)
	}

	if post.UserID != user.ID {
		return httpx.Abort(403)
	}

	return view.Render("posts.edit", view.Data{"post": post})
}
```

For reusable permission checks across multiple handlers, a [policy](authorization.md) is usually clearer than repeating conditions in each handler.

<a name="headers"></a>
### Headers

Any error may carry response headers, such as `Retry-After` on a `429 Too Many Requests` response, and Laravel includes them whether the error renders as JSON or HTML. The `abort` and `AbortWith` functions build an `Error` without returning it immediately, so you may attach headers before returning:

```go
return httpx.Abort(429).WithHeader("retry-after", "60")
```

<a name="invalid-input"></a>
## Invalid input

Validation rules catch most invalid input before your handler runs. When your handler discovers a problem that rules can't express, such as an email address that has already been invited, return an `InvalidInput` error with a message for each invalid field using the `invalid!` macro:

```go
import "github.com/deonthomasgy/laravel-go/framework/validation"

return validation.Invalid(map[string]string{
	"email": "That email is already invited.",
})
```

Laravel treats `InvalidInput` as a failed [validation](validation.md#adding-errors-after-validation). For browser form submissions, Laravel redirects back to the form with the errors and old input. For API requests, Laravel responds with `422 Unprocessable Content` and a JSON payload listing each field's errors:

```json
{
    "message": "That email is already invited.",
    "errors": {
        "email": ["That email is already invited."]
    }
}
```

To learn more about defining validation rules and returning validation errors, check out the [validation guide](validation.md).

<a name="failures-and-expected-outcomes"></a>
## Failures and expected outcomes

Laravel handles errors differently depending on their HTTP status code:

- **Failures** have a `5xx` server status, such as `500` or `503`. Laravel reports them by logging the error and passing it to your [reporters](#reporting-errors), and hides their internal message from users unless you raised the error with `AbortWith`.
- **Expected outcomes** have any non-`5xx` status, usually a `4xx` client status such as `404`, `403`, or `422`. Laravel doesn't report them. JSON responses include the error's message, while HTML error pages display its status.

<a name="reporting-and-carrying-on"></a>
### Reporting and carrying on

Sometimes a failure shouldn't break the entire request. For example, a product page can still render without its recommendations, even though you want to know that the recommendation service is down. Call `errors.Report` to log and report the error while your handler continues.

This handler fetches recommendations with the [HTTP client](http-client.md). If the request fails, it reports the error and renders the page with an empty list:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/httpx"
	"github.com/deonthomasgy/laravel-go/framework/http/client"
	"github.com/deonthomasgy/laravel-go/framework/view"
	"github.com/deonthomasgy/laravel-go/framework/errors"
	"github.com/deonthomasgy/laravel-go/app/models"
)

func Show(req *httpx.Request) *httpx.Response {
	product, err := models.Product{}.FindOrFail(req.Param("id"))
	if err != nil {
		return httpx.Abort(404)
	}

	var recommendations []any
	resp, err := client.Get(fmt.Sprintf("https://recommendations.example.com/products/%s", req.Param("id")))
	if err == nil && resp.IsSuccessful() {
		resp.JSON(&recommendations)
	} else if err != nil {
		errors.Report(err)
	}

	return view.Render("products.show", view.Data{
		"product":         product,
		"recommendations": recommendations,
	})
}
```

`errors.Report` logs the error with the request's [context](logging.md#adding-context) and passes it to your reporters. It skips expected outcomes, so `errors.Report(httpx.Abort(404))` does nothing.

<a name="panics"></a>
### Panics

If a handler panics, Laravel catches the panic, [logs](logging.md#errors-and-panics) the file and line where it happened, and renders a `500` response while your application continues serving other requests. Even so, return `(value, error)` errors for failures you anticipate and reserve panics for bugs.

<a name="error-pages"></a>
## Error pages

Requests that [want JSON](requests.md#content-negotiation), along with every request to a route in the `api` group, receive errors as JSON, such as `{ "message": "Not Found" }`. All other requests receive an HTML error page.

In JSON responses, `"message"` comes from the error that set the status code, whether passed to `abort!` or `AbortWith`, or defined with `Error() string` on an error type that [implements `Status`](#errors-with-their-own-status):

```go
httpx.AbortWith(404, "That post doesn't exist.")
```

For example, returning `BookingConflict` (`409`) produces `"This time slot is already booked"`, even if you attached internal context. A missing model produces `ModelNotFound`'s message naming the model and key, while server failures return `"Server Error"` unless debug mode is enabled or you used `AbortWith`.

HTML error pages display the status code and reason phrase, such as `"404 Not Found"` or `"419 Page Expired"`, whether debug mode is on or off. A `403` page displays the error's message instead so a [policy's denial](authorization.md#denying-with-a-message) can explain why access was refused. When debug mode is on, server failures render the debug page instead.

To customize your error pages, create a [view](views.md) named after the status code, such as `resources/views/errors/404.html`. You may also create fallback views at `errors/4xx.html` and `errors/5xx.html` for any status without a dedicated view. Each view receives `status` and `message`:

```html
{% extends "layouts.app" %}

{% block content %}
    <h1>{{ status }}</h1>
    <p>{{ message }}</p>
{% endblock %}
```

If your application uses [Inertia](inertia.md), you may render errors with a frontend page component instead. Return the component's name from your `HandleInertiaRequests` middleware's `ErrorPage` method. The component receives an `error` prop holding `status` and `message`, along with your shared props. New applications include an `Error` page component you can customize:

```go
import "github.com/deonthomasgy/laravel-go/framework/inertia"

func (m *HandleInertiaRequests) ErrorPage() string {
	return "Error"
}
```

To learn more about setting titles and other metadata on error pages, check out the head metadata guide's section on [error pages](head.md#error-pages).

<a name="customizing-the-error-handler"></a>
## Customizing the error handler

To customize how your application reports and renders errors, call `WithErrors` in `app.go`. Its closure receives the `Errors` builder and your application's configuration, so you may conditionally register reporters when an error tracker's key is configured:

```go
foundation.New(func(app *foundation.Application) {
	app.WithErrors(func(handler *errors.Handler, config *errors.Config) {
		// ...
	})
})
```

<a name="reporting-errors"></a>
### Reporting errors

Laravel logs every server failure automatically. To also send failures of a specific type to an external service, register a reporter for that type inside `WithErrors`:

```go
handler.Report(func(err *PaymentError) {
	// Send the error to your error tracker...
})
```

To report every failure regardless of its type, use `ReportAll`. Its closure receives `error`, which you may [inspect](#inspecting-errors):

```go
handler.ReportAll(func(err error) {
	// Send every failure to your error tracker...
})
```

If your error tracker integrates with `tracing`, such as Sentry, you don't need a custom reporter. Laravel logs every failure at the `error` level, so [adding the tracker's tracing layer](logging.md#sentry) captures them automatically.

<a name="ignoring-errors-by-type"></a>
### Ignoring errors by type

To keep expected failures out of your logs and reporters, ignore their type with `DontReport`. For example, an application that already retries failed calls to a partner API might ignore [HTTP client](http-client.md) errors:

```go
import "github.com/deonthomasgy/laravel-go/framework/http/client"

handler.DontReport((*client.Error)(nil))
```

Ignored errors still render responses as usual.

<a name="rendering-errors"></a>
### Rendering errors

To render a specific error type your own way, register a renderer with `render`. Your closure receives the error, the request, and the error's status code, and returns `*httpx.Response`. Returning `nil` falls back to Laravel's default rendering.

Laravel sends whatever response your renderer returns, so include the status code or the response will be `200 OK`. Check `req.WantsJSON()` when your renderer serves both API clients and browsers. For example, this renderer returns the decline reason as JSON for API clients and renders an [Inertia page](inertia.md#rendering-an-error-as-a-page) for browsers:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/httpx"
	"github.com/deonthomasgy/laravel-go/framework/inertia"
)

handler.Render(func(err *PaymentError, req *httpx.Request) *httpx.Response {
	if err.Kind != "Declined" {
		return nil
	}

	if req.WantsJSON() {
		return httpx.JSONError(402, map[string]string{
			"message": err.Error(),
			"reason":  err.Reason,
		})
	}

	return inertia.Render(req, "Billing/CardDeclined", inertia.Props{
		"reason": err.Reason,
	})
})
```

<a name="adjusting-every-error-response"></a>
### Adjusting every error response

To modify every rendered error response, register a callback with `respond`. It receives the rendered `Response`, the error, and the request, and returns the response to send. For example, this responder prevents browsers and proxies from caching error pages:

```go
handler.Respond(func(res *httpx.Response, err error, req *httpx.Request) {
	res.WithHeader("cache-control", "no-store")
})
```

If your application uses Inertia, you may also use `respond` to redirect users back to their form with a message when a `419` page-expired error occurs. To learn more, check out the Inertia guide's section on [expired pages](inertia.md#expired-pages).

<a name="keeping-input-out-of-old-input"></a>
### Keeping input out of old input

When an invalid form redirects back, Laravel flashes the submitted fields to the session as [old input](validation.md#errors-and-old-input). Laravel never flashes `password`, `password_confirmation`, or `current_password`. To exclude additional sensitive fields, list them with `DontFlash`, using "dot" notation for nested fields:

```go
handler.DontFlash([]string{"ssn", "card.number", "card.cvc"})
```

<a name="errors-from-packages"></a>
### Errors from packages

Packages configure their own errors through `app.errors()` in their service provider's `register` method, using the same `Errors` builder as `WithErrors`. Your application's `WithErrors` runs after every service provider, so your status mappings override a package's for the same error type, and your renderers run first (returning `nil` falls back to the package's renderer). To learn more about registering errors in a package, check out the package development guide's section on [errors](packages.md#errors).

<a name="inspecting-errors"></a>
### Inspecting errors

Inside reporters, responders, and tests, you may inspect a `error` with these methods:

| Method | Returns |
| --- | --- |
| `status()` | Its status code, such as `402`. |
| `AssertError((*PaymentError)(nil))` | Whether it's a `PaymentError`. |
| `err.(*PaymentError)` | The underlying `PaymentError`, if it is one. |
| `chain()` | Its context messages, followed by the error and its causes. |
| `location()` | Where it was created, such as `orders.go:42`. |

<a name="testing-errors"></a>
## Testing errors

In [HTTP tests](testing.md), each response retains the error it was rendered from, so you may assert directly on error types rather than matching HTML text. Use `AssertError` to check the rendered error's type, `AssertReported` and `AssertNotReported` to check whether a specific error type was reported (including via `errors.Report`), and `AssertNothingReported` to verify that no failures were reported at all:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/testing"
	"github.com/deonthomasgy/laravel-go/framework/http/client"
	"testing"
)

func TestDeclinedCardIsAPaymentError(t *testing.T) {
	app := testing.NewApp()

	app.Post("/checkout").
		AssertStatus(402).
		AssertError((*PaymentError)(nil)).
		AssertNothingReported()
}

func TestProductsShowWithoutRecommendations(t *testing.T) {
	app := testing.NewApp()
	product := models.Product{Name: "Desk lamp"}.Create()

	client.Fake(map[string]client.Response{
		"recommendations.example.com/*": client.FailedConnection(),
	})

	app.Get(fmt.Sprintf("/products/%d", product.ID)).
		AssertStatus(200).
		AssertReported((*client.Error)(nil))
}
```
