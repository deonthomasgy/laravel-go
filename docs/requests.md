> **Laravel Go status:** The core behavior described here is available in the current release. All examples use Go APIs for the Laravel Go project.

# Requests

- [Introduction](#introduction)
- [Accessing the request](#accessing-the-request)
- [Request path, host, and method](#request-path-host-and-method)
- [Request headers](#request-headers)
- [Content negotiation](#content-negotiation)
- [Cookies](#cookies)
- [Input](#input)
    - [Retrieving input](#retrieving-input)
    - [Query string input](#query-string-input)
    - [The raw body and JSON](#the-raw-body-and-json)
    - [Old input](#old-input)
- [Files](#files)
    - [Retrieving uploaded files](#retrieving-uploaded-files)
    - [File names, types, and extensions](#file-names-types-and-extensions)
    - [Keeping uploaded files](#keeping-uploaded-files)
- [Typed, validated input](#typed-validated-input)
- [Input in middleware](#input-in-middleware)
    - [Transforming input](#transforming-input)

<a name="introduction"></a>
## Introduction

Laravel's `Request` type lets you work with the HTTP request your application is currently handling. Through it, you may read the request's URL, headers, and cookies, as well as the input and files the client submitted. For example, a sign-up form's handler might read the name and email address the user typed, and an API endpoint might read the JSON its client sent.

For most forms and API endpoints, you won't need the `Request` itself. Instead, you may describe the input you expect as a struct, and Laravel validates the input before your handler runs.

<a name="accessing-the-request"></a>
## Accessing the request

Sometimes a handler needs more than a form's fields, such as a header, a cookie, or the request's URL. To get the current request in a handler, take a `Request` argument:

```go
func Store(request *httpx.Request) *httpx.Response {
    locale := request.Header.Get("Accept-Language")
    if locale == "" {
        locale = "en"
    }

    // Store the user...

    return httpx.Redirect("users.index")
}
```

Laravel reads the request's body before your handler runs, so JSON and form input are ready to use. Because it reads the body, a `Request` argument must be the handler's last argument. If your handler also takes route parameters or other arguments, put them before the request:

```go
func Update(request *httpx.Request) *httpx.Response {
    id := request.Param("id")

    // Update the user with the given ID...

    return httpx.Redirect("users.index")
}
```

<a name="request-path-host-and-method"></a>
## Request path, host, and method

Your handlers will often need to know where a request was sent. For example, you might highlight the current page in your navigation based on the request's path, or build a link from its full URL. The request provides several methods for reading its path, URL, host, and method:

```go
import "net/http"

request.Path()       // "/users/1"
request.URL()        // "https://example.com/users/1", without the query string
request.FullURL()    // "https://example.com/users/1?tab=posts"
request.Origin()     // "https://example.com"
request.Host()       // "example.com"
request.IsSecure()   // Whether it was made over HTTPS
request.IP()         // The client's IP address, as a net.IP, such as 203.0.113.5

if request.Method == http.MethodPost {
    // ...
}
```

To check whether the path matches a pattern, use `resembles`. A `*` matches any part of the path, so `admin/*` matches `/admin/users` and `/admin/users/1`:

```go
if request.Resembles("admin/*") {
    // ...
}
```

If your application runs behind a load balancer, `ip`, `host`, and `IsSecure()` describe the load balancer's request to your application, not the client's original request. Once you [trust the load balancer as a proxy](middleware.md#trusting-proxies), they describe the client's request instead.

Sometimes you'll want to link to the current page with a different query string, such as for sorting a list or moving between pages. Use `FullURLWithQuery()` to add or replace query parameters, and `FullURLWithoutQuery()` to remove them. For example, on `https://example.com/users?page=2`:

```go
// "https://example.com/users?page=2&sort=name"
request.FullURLWithQuery(map[string]string{"sort": "name"})
request.FullURLWithoutQuery("page") // "https://example.com/users"
```

To learn more about reading a route parameter or checking which route matched the request, such as in a middleware, check out the routing guide's section on [accessing the current route](routing.md#accessing-the-current-route).

<a name="request-headers"></a>
## Request headers

To read a header the client sent, such as the `User-Agent` of the browser that made the request, use `header`. It returns `nil` when the client didn't send the header. If your API authenticates clients with tokens, `BearerToken()` reads the token from an `Authorization: Bearer` header:

```go
agent := request.Header.Get("User-Agent") // string
token := request.BearerToken()           // string
```

Sometimes you'll need every header the client sent, such as to log what a webhook provider sends you while you set up its integration. For that, use `headers`, which returns the request's `HeaderMap`. You may loop over the map to read each header's name and value. A header's value may contain bytes that aren't text, so convert it with `string(value)`, which fails for those values:

```go
for name, values := range request.Header {
    slog.Info("Webhook header",
        "header", name,
        "value", values[0],
    )
}
```

The map may also hold several values for one header name, such as when a client sends an `Accept` header more than once. To read all of them, use `Values()`:

```go
for _, value := range request.Header.Values("Accept") {
    // ...
}
```

<a name="content-negotiation"></a>
## Content negotiation

Sometimes one URL serves several kinds of clients, such as a browser that wants an HTML page and a script that wants JSON. Each client lists the types of response it can handle in its `Accept` header, and the request offers a few methods for reading that list.

To check whether the client accepts a type at all, use `accepts`. For example, before you offer a CSV export of a report, you might check that the client can receive CSV:

```go
if request.Accepts("text/csv") {
    // Offer the CSV export...
}
```

To respond in whichever format the client prefers, pass the types you offer to `prefers`. It follows the order and quality values in the client's `Accept` header, and returns `nil` when the client accepts none of your types. For example, this handler serves a documentation page as Markdown to AI agents that ask for Markdown, and as HTML to browsers:

```go
import "github.com/deonthomasgy/laravel-go/framework/httpx"

func Show(request *httpx.Request) *httpx.Response {
    markdown := "# Installation\n\nRun `go get github.com/deonthomasgy/laravel-go`."

    switch request.Prefers("text/html", "text/markdown") {
    case "text/markdown":
        return httpx.Text(markdown).WithHeader("Content-Type", "text/markdown")
    default:
        return httpx.HTML("docs.page", map[string]any{"markdown": markdown})
    }
}
```

If you only need to know whether the client wants JSON, use `WantsJSON()`. It returns `true` when the type the client prefers most is JSON, such as for an API client that sends `Accept: application/json`. For example, this handler returns the posts as JSON to API clients, and as a page to everyone else:

```go
import "github.com/deonthomasgy/laravel-go/framework/httpx"

func Index(request *httpx.Request) *httpx.Response {
    posts, err := models.PostAll(request.Context())
    if err != nil {
        return httpx.JSONError(err.Error(), 500)
    }

    if request.WantsJSON() {
        return httpx.JSON(posts)
    }

    return httpx.HTML("posts.index", map[string]any{"posts": posts})
}
```

Browsers and some frontend libraries, including Inertia, can load a page before the user clicks a link to it, so the page appears instantly when they do. These requests carry a `Sec-Purpose: prefetch` or `Purpose: prefetch` header, and `prefetch` returns `true` for them. The user may never see a prefetched page, so skip side effects such as counting a page view:

```go
if !request.Prefetch() {
    // Count the page view...
}
```

<a name="cookies"></a>
## Cookies

To read a cookie the browser sent, such as the color theme a user picked, use `cookie`. On routes in the `web` group, Laravel encrypts your cookies, so `cookie` returns the decrypted value. If the browser changed the cookie's value, `cookie` returns `nil`:

```go
theme := request.Cookie("theme") // string
```

To learn more about setting and deleting cookies, check out the cookies guide's section on [sending cookies](cookies.md#sending-cookies).

<a name="input"></a>
## Input

<a name="retrieving-input"></a>
### Retrieving input

To read input from a submitted form or JSON request body, define a struct for the fields your handler expects. Defining a struct keeps your handler focused on the fields it asks for and prevents query string parameters from bleeding into form or JSON payloads. When those fields need validation rules such as a maximum length, use [`Valid<T>`](#typed-validated-input). When you don't need validation rules, mark the struct with `struct tags` and deserialize the body directly with `parse`:

```go
type NewUser struct {
    Name      string `json:"name"`
    Email     string `json:"email"`
    Subscribe bool   `json:"subscribe" default:"false"`
}

func Store(request *httpx.Request) *httpx.Response {
    var user NewUser
    if err := request.Parse(&user); err != nil {
        return httpx.JSONError(err.Error(), 400)
    }

    // Store the user...

    return httpx.Redirect("users.index")
}
```

When reading HTML form submissions, `parse` automatically converts text fields into the types on your struct, such as turning `age=42` into a `u32` or a checked checkbox's `"on"` value into `true`. Because browsers omit unchecked checkboxes from form submissions, mark checkbox `bool` fields with ``default:""`` so they default to `false`. For optional fields that may be omitted or `null`, wrap the field's type in `*T`.

Nested form fields deserialize into nested structs and lists, as JSON objects and arrays do. So `address[city]` fills the `city` field of an `address` struct, and `items[0][sku]` fills the `sku` of the first item in an `items` list.

If the input doesn't fit your type, `parse` fails with an [`InvalidInput`](errors.md#invalid-input) error, which names every wrong field with a message such as "The email field is required." Laravel responds to this error as it does to failed validation: it redirects a browser back to the form, and gives other clients a `422` response. These are the same English messages Laravel's validation rules use. If you'd like to change a message, or give a field a friendlier name, use `Valid<T>` instead. To learn more, check out the validation guide's section on [custom messages and labels](validation.md#custom-messages-and-labels).

Laravel's default middleware trim whitespace from every input value except passwords, and turn empty strings into `null`. They do this for the query string and the body alike. To learn more about turning either one off or exempting a field, check out the middleware guide's section on [customizing the defaults](middleware.md#customizing-the-defaults).

<a name="query-string-input"></a>
### Query string input

A search or listing page usually reads its filters from the query string, such as `/products?status=archived&max_price=50`. Mark a struct with ``query:""`` and take a `Query<T>` argument in your handler. It reads only the query string, ignoring any body the request has, and parses text into dates, enums, numbers, and other typed fields:

```go
import (
    "fmt"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
)

type Status string

const (
    StatusActive   Status = "active"
    StatusArchived Status = "archived"
)

type ProductFilters struct {
    Q        string  `query:"q" default:""`
    Page     uint32  `query:"page" default:"1" validate:"min=1"`
    Status   *Status `query:"status"`
    MaxPrice *float64 `query:"max_price"`
    Since    *string  `query:"since"`
}

func Index(request *httpx.Request) *httpx.Response {
    var filters ProductFilters
    request.Query(&filters)

    maxPrice := 100.0
    if filters.MaxPrice != nil {
        maxPrice = *filters.MaxPrice
    }

    // List the products...

    return httpx.Text(fmt.Sprintf("Page %d for '%s' up to %.2f", filters.Page, filters.Q, maxPrice))
}
```

``query:""`` is lenient for every field with a fallback (`*T`, ``default:""``, or ``default:"value"``). When a user submits a blank search form (`?q=&page=`) or opens a stale bookmark (`?status=deleted&page=abc`), Laravel drops the bad parameter and uses `nil` or the field's default instead of failing the page. You may also attach ``validate:"required"`` rules, such as ``validate:"min=1"`` above, so `?page=0` falls back to `1`.

A field without `*T` or ``default:""`` is required, such as `code: string` on an OAuth callback. If a required parameter is missing, blank, or invalid, Laravel returns `400 Bad Request` with an [`InvalidInput`](errors.md#invalid-input) error. On a route in the `web` group, a browser receives an HTML error page rather than a redirect. Requests that expect JSON and all requests to routes in the `api` group receive a JSON response that lists each field's errors.

Because `Query<T>` doesn't read the request body, it may appear in any position in your handler's arguments, including before `Valid<T>` or `Request`. When your handler already takes `Request`, you may also call `request.Query(&filters)` directly.

<a name="the-raw-body-and-json"></a>
### The raw body and JSON

`Valid<T>` and `request.parse()` only read named fields, so they can't read a JSON body whose top level is an array or a single value, such as `[{"sku": "A"}]`. To deserialize the JSON body directly into a list or a single value, use `request.json()` instead:

```go
type Item struct {
    SKU      string `json:"sku"`
    Quantity uint32 `json:"quantity"`
}

func Import(request *httpx.Request) *httpx.Response {
    var items []Item
    if err := request.JSON(&items); err != nil {
        return httpx.JSONError(err.Error(), 400)
    }

    // Import the items...

    return httpx.Text(fmt.Sprintf("Imported %d items", len(items)))
}
```

If the body isn't JSON, `json` fails with a `400` error. If the JSON doesn't fit your type, it fails with a `422` error that names the field, such as "The 1.sku field is required." for a second item with no `sku`.

Sometimes you need the exact bytes the client sent, such as to verify the signature on a webhook from Stripe. For that, use `content`. It returns the body exactly as the client sent it, before Laravel parses it or trims any whitespace. For a JSON body, that's the JSON text, such as `{"name":"  Taylor  "}`. For a URL-encoded form, it's the encoded text, such as `name=++Taylor++`. A request without a body gives you an empty value. For a `multipart/form-data` body, `content` returns `nil`, because Laravel saves uploaded files to disk rather than keeping the body in memory:

```go
payload, err := request.Content()
if err != nil {
    return httpx.JSONError("Bad Request", 400)
}
signature := request.Header.Get("Stripe-Signature")
if signature == "" {
    return httpx.JSONError("Bad Request", 400)
}

// Verify the signature against the payload...
```

<a name="old-input"></a>
### Old input

When a form fails validation, Laravel flashes the form's input to the session, so you can fill the form back in with what the user typed. Your templates usually read this old input with `old`. To learn more, check out the validation guide's section on [displaying errors and old input](validation.md#errors-and-old-input).

If you'd like to read old input in a handler instead, call `old` on the request with the type you expect. It returns `nil` when the field is absent, when its value isn't the type you asked for, or when the request has no session:

```go
name := request.Old("name")
tags := request.OldSlice("tags")
```

To flash input yourself, such as after a check of your own fails, redirect back with the request's input:

```go
return httpx.RedirectBack(request).WithInput()
```

> [!NOTE]
> If your application uses [Inertia](inertia.md), you don't need old input. Inertia forms keep the user's input in the browser.

<a name="files"></a>
## Files

<a name="retrieving-uploaded-files"></a>
### Retrieving uploaded files

When a user uploads an avatar or attaches photos to a post, the files arrive in a `multipart/form-data` body. Receive each upload as an `UploadedFile` field on a [validated struct](validation.md#files) alongside the form's other fields, and place the file's validation rules directly on that field:

```go
import "github.com/deonthomasgy/laravel-go/framework/httpx"

type UpdateProfile struct {
    Name   string              `validate:"required,max=255"`
    Avatar *httpx.UploadedFile `validate:"image,max=2048"`
}

func Update(request *httpx.Request) *httpx.Response {
    var form UpdateProfile
    if err := request.Validate(&form); err != nil {
        return httpx.RedirectBack(request).WithInput().WithErrors(err)
    }

    if form.Avatar != nil {
        // ...
    }

    return httpx.RedirectBack(request)
}
```

Use `*httpx.UploadedFile` for a file the user may leave out. If the user doesn't choose a file before submitting the form, the field is `nil`. For a `multiple` file input named `photos[]`, use `[]*httpx.UploadedFile`, which holds the files in the order the user chose them.

By default, a form with uploads may be up to 16 MB, and may upload at most 20 files. If a route accepts larger files, give it a [`LimitUploads`](middleware.md#body-size) middleware of its own, such as `.Use(middleware.LimitUploads("100M"))`. To allow more files, set the `ServerMaxFileUploads` environment variable. A form over either limit gets a `413` response before your handler runs.

<a name="file-names-types-and-extensions"></a>
### File names, types, and extensions

An `UploadedFile` tells you about the file the user uploaded, such as its size and type:

```go
name := avatar.ClientName()          // "Taylor's photo.PNG"
size := avatar.Size()                // In bytes
contentType := avatar.ContentType()   // "image/png"
extension := avatar.Extension()      // "png"
```

Laravel determines `WithHeader("Content-Type", "application/json")` and `extension` by reading the first few bytes of the file, not by trusting the name the user gave it. Most formats, such as PNG images and PDFs, begin with a recognizable signature. Text formats, such as CSV and plain text files, don't have one, so both methods return `nil` for them. To accept a CSV upload, check its name with the `extensions` rule instead, as the validation guide's section on [files](validation.md#files) shows.

> [!WARNING]
> `ClientName()`, `ClientExtension()`, and `ClientContentType()` return what the user's browser claimed. Never trust them to decide what a file is, and never use the client name as a path.

Sometimes you'll want to read an uploaded file's contents yourself, such as to import the contacts in a CSV file. For a small file, `bytes` reads the whole file into memory. For example, this handler reads each row of an uploaded CSV:

```go
type ImportContacts struct {
    Contacts *httpx.UploadedFile `validate:"required,ext:csv,max=1024"`
}

func Import(request *httpx.Request) *httpx.Response {
    var form ImportContacts
    if err := request.Validate(&form); err != nil {
        return httpx.RedirectBack(request).WithErrors(err)
    }

    contents, _ := form.Contacts.ReadAll()
    for _, row := range strings.Split(string(contents), "\n") {
        // Import the contact...
    }

    return httpx.RedirectBack(request)
}
```

For a large file, you may not want to load it all into memory at once. Laravel saves each upload to a temporary file, and `path` returns where that file is, so you may pass it to a library that reads the file itself, such as a CSV parser:

```go
path := form.Contacts.Path() // string
```

<a name="keeping-uploaded-files"></a>
### Keeping uploaded files

Laravel saves each upload in a temporary directory, and deletes it once the request is done. To keep an upload, store it on one of your [filesystem disks](filesystem.md) with `store`. Pass the directory to store the file in, and Laravel gives the file a unique, randomly generated name:

```go
path, err := avatar.Store("avatars").Disk("public")
```

`store` returns the file's path on the disk, which you may save in your database to find the file again later. If you leave out `.disk(..)`, Laravel stores the file on your default disk.

If you'd like to choose the file's name yourself, use `StoreAs()` and pass the name after the directory:

```go
path, err := avatar.StoreAs("avatars", "profile.png").Disk("public")
```

To learn more about storing uploads, such as validating an upload first, check out the file storage guide's section on [file uploads](filesystem.md#file-uploads).

<a name="typed-validated-input"></a>
## Typed, validated input

To receive a form's fields or a JSON body as a type of your own, describe them in a struct defined with `struct tags`, and take a `Valid<T>` argument in your handler. For example, this handler receives a new user's name and email address:

```go
type NewUser struct {
    Name  string `validate:"required,max=100"`
    Email string `validate:"required,email"`
}

func Store(request *httpx.Request) *httpx.Response {
    var user NewUser
    if err := request.Validate(&user); err != nil {
        return httpx.RedirectBack(request).WithErrors(err)
    }

    // Store the user...

    return httpx.Redirect("users.index")
}
```

Your handler only runs when the input fits the struct and passes its rules. Otherwise, Laravel redirects a browser back to the form with the errors and the input the user typed, and an API client gets a `422` JSON response that lists the errors. `Valid<T>` reads the request's body, so it must be the handler's last argument. To learn more about the rules you may use, check out the [validation guide](validation.md).

<a name="input-in-middleware"></a>
## Input in middleware

[Middleware](middleware.md) receive a `Request` too. The request doesn't read its body until something asks for it, so a middleware won't see the fields of a form or JSON body at first. To read body input in a middleware, call `LoadInput()` first and then deserialize the fields you need with `parse`. For example, this middleware logs the email address of every login attempt:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/routing"
    "log/slog"
)

type LoginAttempt struct {
    Email *string `json:"email"`
}

func LogLoginAttempts(next routing.Handler) routing.Handler {
    return func(request *httpx.Request) *httpx.Response {
        request.LoadInput()

        var attempt LoginAttempt
        request.Parse(&attempt)
        slog.Info("Login attempt", "email", attempt.Email)

        return next(request)
    }
}
```

<a name="transforming-input"></a>
### Transforming input

Sometimes a middleware should change a field whenever it's read across every route, without forcing the body to load. For that, use `TransformInput()`. Laravel runs your transform on the query string and on the body's fields once the request reads them. Laravel's own `TrimStrings` and `ConvertEmptyStringsToNull` middleware work this way. For example, this middleware lowercases the `email` field:

```go
import (
    "strings"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/routing"
)

func LowercaseEmails(next routing.Handler) routing.Handler {
    return func(request *httpx.Request) *httpx.Response {
        request.TransformInput(func(input map[string]any) {
            if email, ok := input["email"].(string); ok {
                input["email"] = strings.ToLower(email)
            }
        })

        return next(request)
    }
}
```

If you only need to lowercase or uppercase specific fields on an input or query struct, you may annotate those fields directly with ``transform:"lowercase"`` or ``transform:"uppercase"`` instead of writing a middleware. To learn more, check out the validation guide's section on [transforming input fields](validation.md#transforming-input-fields).
