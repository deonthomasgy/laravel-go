> **Laravel Go status:** The core behavior described here is available in the current release. All examples use Go APIs for the Laravel Go project.

# Responses

- [Introduction](#introduction)
- [Creating responses](#creating-responses)
    - [Strings and JSON](#strings-and-json)
    - [HTML](#html)
    - [Inertia](#inertia)
    - [Created and no content](#created-and-no-content)
    - [Status codes and headers](#status-codes-and-headers)
    - [Cookies](#cookies)
- [Redirects](#redirects)
    - [Redirecting to routes](#redirecting-to-routes)
    - [Redirecting with flashed session data](#redirecting-with-flashed-session-data)
    - [Redirecting to the intended page](#redirecting-to-the-intended-page)
    - [Redirect status codes](#redirect-status-codes)
- [Files](#files)
    - [File downloads](#file-downloads)
    - [File responses](#file-responses)
    - [Downloads of generated content](#downloads-of-generated-content)
- [Streamed responses](#streamed-responses)
    - [Streamed JSON responses](#streamed-json-responses)
    - [Event streams](#event-streams)
- [Responses of your own](#responses-of-your-own)
- [Testing](#testing)

<a name="introduction"></a>
## Introduction

Every route and handler in your application returns an HTTP response to send back to the user's browser or API client. You rarely need to build an HTTP response by hand, because Laravel converts any value that implements `IntoResponse` into a full response.

Whether a handler returns plain text, JSON, a rendered view, a redirect, a file download, or a live stream, Laravel takes care of the status code, headers, and body for you.

<a name="creating-responses"></a>
## Creating responses

<a name="strings-and-json"></a>
### Strings and JSON

The most basic response is a string, which Laravel sends as plain text:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/routing"
)

func RegisterRoutes(router *routing.Router) {
    router.Get("/", func(r *httpx.Request) *httpx.Response {
        return httpx.Text("Hello World")
    })
}
```

When building an API or returning structured data, wrap any `json.Marshaler` value in `Json`. Laravel serializes the value and sets the `Content-Type` header to `application/json`:

```go
import "github.com/deonthomasgy/laravel-go/framework/httpx"

type Health struct {
    Status  string `json:"status"`
    Version string `json:"version"`
}

func HealthHandler(r *httpx.Request) *httpx.Response {
    return httpx.JSON(Health{
        Status:  "ok",
        Version: "1.0.0",
    })
}
```

For quick, ad-hoc JSON payloads where defining a struct feels like overkill, you may use `map[string]any` instead:

```go
import "github.com/deonthomasgy/laravel-go/framework/httpx"

func StatusHandler(r *httpx.Request) *httpx.Response {
    return httpx.JSON(map[string]any{
        "status":  "ok",
        "version": "1.0.0",
    })
}
```

Since [models](models.md) implement `json.Marshaler`, you may also return a model or a list of models wrapped in `Json`:

```go
import (
    "github.com/deonthomasgy/laravel-go/app/models"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
)

func Index(r *httpx.Request) *httpx.Response {
    users, err := models.User().All(r.Context())
    if err != nil {
        return httpx.JSONError(err, 500)
    }

    return httpx.JSON(users)
}
```

Any field marked ``json:"-"`` is left out of the JSON output. Your application's `User` model skips its `password` and `RememberToken` fields this way, so they aren't exposed in JSON responses.

<a name="html"></a>
### HTML

When you want to render an HTML page on the server, return a [view](views.md):

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/view"
)

func About(r *httpx.Request) *httpx.Response {
    return view.Render("about", map[string]any{
        "company": "Laravel",
    })
}
```

Sometimes you already have HTML that you trust, such as a terms of service page that your build step generates from Markdown. Wrap it in `httpx.HTML` to send it as HTML without escaping it:

```go
import "github.com/deonthomasgy/laravel-go/framework/httpx"

func Terms(r *httpx.Request) *httpx.Response {
    return httpx.HTML(termsHTML) // termsHTML embedded or read via fs.ReadFile
}
```

<a name="inertia"></a>
### Inertia

If you'd like to build your frontend in React, Vue, or Svelte without building and maintaining a separate API, you may return an [Inertia](inertia.md) response instead of a server-rendered view. Pass the name of your frontend page component and its props to `inertia.Render`:

```go
import (
    "github.com/deonthomasgy/laravel-go/app/models"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/inertia"
)

func Show(r *httpx.Request, post models.Post) *httpx.Response {
    return inertia.Render("Posts/Show", map[string]any{
        "post": post,
    })
}
```

To learn more about rendering Inertia pages, sharing data, and handling forms on the frontend, check out the [Inertia guide](inertia.md).

<a name="created-and-no-content"></a>
### Created and no content

When building a JSON API, you'll usually respond with `201 Created` after creating a resource and `204 No Content` after deleting one. Laravel provides `Created` to serialize a value as JSON with a `201` status, and `NoContent` to send an empty `204` response.

In this `posts` handler module, `NewPost` is the post's [fill struct](models.md#fill-structs), `store` creates the post for the logged-in user, and `destroy` deletes the post that the route names:

```go
import (
    "github.com/deonthomasgy/laravel-go/app/models"
    "github.com/deonthomasgy/laravel-go/framework/auth"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
)

type NewPost struct {
    Title string `validate:"required,max=255"`
    Body  string `validate:"required"`
}

func Store(r *httpx.Request) *httpx.Response {
    user := auth.User(r)
    input, err := httpx.Validate[NewPost](r)
    if err != nil {
        return httpx.JSONError(err, 422)
    }

    post, err := models.Post().Create(r.Context(), map[string]any{
        "user_id": user.ID,
        "title":   input.Title,
        "body":    input.Body,
    })
    if err != nil {
        return httpx.JSONError(err, 500)
    }

    return httpx.JSON(post, 201)
}

func Destroy(r *httpx.Request, post models.Post) *httpx.Response {
    if err := post.Delete(r.Context()); err != nil {
        return httpx.JSONError(err, 500)
    }

    return httpx.NoContent()
}
```

If you'd also like to tell the client where the new resource lives, attach a `Location` header with its URL. Calling `WithHeader` on `Created` turns it into a `Response`, so the handler returns `*httpx.Response`:

```go
func Store(r *httpx.Request) *httpx.Response {
    user := auth.User(r)
    input, _ := httpx.Validate[NewPost](r)

    post, _ := models.Post().Create(r.Context(), input)
    location := routing.Route("posts.show", post.ID)

    return httpx.JSON(post, 201).WithHeader("Location", location)
}
```

<a name="status-codes-and-headers"></a>
### Status codes and headers

Sometimes a handler needs to respond with a status code other than `200 OK`, such as `202 Accepted` after queuing a background export. To set a status code, return it in a tuple with your response body:

```go
import "github.com/deonthomasgy/laravel-go/framework/httpx"

func Export(r *httpx.Request) *httpx.Response {
    // Queue the export...

    return httpx.Text("Your export is being prepared.").WithStatus(202)
}
```

You may also change the status code of any response with `WithStatus`, passing either a `StatusCode` or a numeric status code. On `View` and `Page`, `WithStatus` keeps the concrete type:

```go
func Readiness(r *httpx.Request) *httpx.Response {
    return httpx.Text("Database unavailable").WithStatus(503)
}
```

To attach a header to any response, call `WithHeader`, or call `WithHeaders` to attach several headers at once. A header you attach replaces any existing header of the same name, including defaults such as a view's `Content-Type`:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/view"
)

func Feed(r *httpx.Request) *httpx.Response {
    return view.Render("feed", nil).WithHeader("Content-Type", "application/rss+xml")
}

func Show(r *httpx.Request) *httpx.Response {
    return view.Render("reports.show", nil).WithHeaders(map[string]string{
        "Cache-Control": "no-store",
        "X-Frame-Options": "DENY",
    })
}
```

When different branches of a handler return different kinds of responses, Go requires the handler to return a single type. Return `Response` and call `` on each branch. If the handler also uses `?`, return `*httpx.Response` and wrap each branch in `Ok(..)`:

```go
import "github.com/deonthomasgy/laravel-go/framework/httpx"

func Show(r *httpx.Request) *httpx.Response {
    report := map[string]any{"title": "Q3 Sales", "total": 1200}

    if r.WantsJSON() {
        return httpx.JSON(report)
    }

    return view.Render("reports.show", map[string]any{"report": report})
}
```

<a name="cookies"></a>
### Cookies

Sometimes a handler needs to store a small value in the user's browser, such as their preferred color theme. You may attach a cookie to any outgoing response with `WithCookie`, and expire a cookie early with `WithoutCookie`:

```go
import "github.com/deonthomasgy/laravel-go/framework/httpx"

func UpdateTheme(r *httpx.Request) *httpx.Response {
    return httpx.RedirectBack().WithCookie("theme", "dark")
}

func ForgetTheme(r *httpx.Request) *httpx.Response {
    return httpx.RedirectBack().WithoutCookie("theme")
}
```

To learn more about cookie lifetimes, attributes, and how Laravel encrypts cookies, check out the [cookies guide](cookies.md).

<a name="redirects"></a>
## Redirects

After saving a form or completing an action, you'll usually send the user to another page rather than render one directly. To redirect to a path or a full URL, such as a payment provider's checkout page, return `httpx.Redirect`. To send the user back to the page they came from, return `httpx.RedirectBack()`:

```go
import "github.com/deonthomasgy/laravel-go/framework/httpx"

func Dashboard(r *httpx.Request) *httpx.Response {
    return httpx.Redirect("/home/dashboard")
}

func Update(r *httpx.Request) *httpx.Response {
    // Save the user's settings...

    return httpx.RedirectBack()
}
```

You don't need to redirect back yourself when a submitted form is invalid. [Validation](validation.md#validation-responses) handles that for you by redirecting the user back to the form with the validation errors and their previous input.

<a name="redirecting-to-routes"></a>
### Redirecting to routes

To redirect to one of your application's routes, pass [its handler](routing.md#routes-are-identified-by-their-handlers) to `redirect!` (available in the [prelude](prelude.md)). Route parameters work as they do in [`route!`](urls.md#route-parameters): pass the handler alone when the route has no parameters, pass positional parameters such as a model, or pass named `key = value` pairs. This handler creates a post from the [`NewPost`](#created-and-no-content) form and redirects to the new post's page:

```go
func Store(r *httpx.Request) *httpx.Response {
    user := auth.User(r)
    input, _ := httpx.Validate[NewPost](r)

    post, _ := models.Post().Create(r.Context(), input)

    return httpx.RedirectToRoute("posts.show", post.ID)
}
```

To attach query parameters to a redirect, such as the active tab or a filter, pass named parameters directly or chain `WithQuery` with any `json.Marshaler` value (such as key-value pairs or a struct). To scroll the user to a specific section of the destination page, such as the comments section of a post, chain `WithFragment`. For example, this redirects to `/posts/42?tab=comments#reply`:

```go
httpx.RedirectToRoute("posts.show", post.ID).
    WithQuery(map[string]string{"tab": "comments"}).
    WithFragment("reply")
```

When you need a function rather than a macro, call `httpx.RedirectToRoute(name, params)` directly.

<a name="redirecting-with-flashed-session-data"></a>
### Redirecting with flashed session data

Redirecting to a new page and [flashing data to the session](session.md#flash-data) often go together, such as showing a banner that confirms a form was saved. To flash a value for the next request, chain `with` onto the redirect:

```go
func Update(r *httpx.Request) *httpx.Response {
    // Update the user's profile...

    return httpx.RedirectBack().WithSession("status", "Profile updated!")
}
```

The flashed value is available only for the next request. A view may read it with [`session("status")`](templates.md#session-data). Because `with` stores the value in the session, it only works on routes in the `web` middleware group.

When redirecting from an Inertia handler, use [`inertia.Flash`](inertia.md#flash-data) so the destination page receives the message in its `flash` field. An Inertia page can read a value from `WithSession` only if you pass it as a prop, for example by [sharing a session key](inertia.md#expired-pages).

<a name="redirecting-to-the-intended-page"></a>
### Redirecting to the intended page

When a guest visits a page that requires authentication, [`Authenticate`](authentication.md#redirecting-guests) stores that URL in the session and sends them to your login page. After they log in, `httpx.RedirectIntended` sends them on to the page they originally requested. If no intended URL was stored in the session, it falls back to the route you pass it:

```go
func Store(r *httpx.Request) *httpx.Response {
    // Log the user in...

    return httpx.RedirectIntended("dashboard.show")
}
```

<a name="redirect-status-codes"></a>
### Redirect status codes

By default, redirects respond with a `302 Found` status code. If you need a different status code, pass a number or a `StatusCode` to `status`, or call `permanent` for a `301 Moved Permanently` redirect:

```go
httpx.Redirect("/login").WithStatus(303)
httpx.Redirect("/new-home").Permanent()
```

If your application uses Inertia, Laravel [automatically turns `302` redirects into `303`](inertia.md#redirects) after `PUT`, `PATCH`, and `DELETE` requests, so you don't need to set the status yourself.

<a name="files"></a>
## Files

Some files shouldn't be publicly accessible, such as invoices and reports that only their owner should see. After checking that the user has access, you may return a file on disk from your handler as a `File`.

<a name="file-downloads"></a>
### File downloads

To prompt the user's browser to download a file, return `httpx.Download` with the file's path. The browser saves the file under its name on disk unless you specify another name with `name`:

```go
import "github.com/deonthomasgy/laravel-go/framework/httpx"

func Report(r *httpx.Request) *httpx.Response {
    return httpx.Download("storage/reports/q3.pdf", "Q3 Report.pdf")
}
```

<a name="file-responses"></a>
### File responses

To display a file directly in the browser instead of downloading it, such as an image or a PDF, return `httpx.File`:

```go
import (
    "fmt"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
)

func Invoice(r *httpx.Request) *httpx.Response {
    id := r.Param("id")
    return httpx.File(fmt.Sprintf("storage/invoices/%s.pdf", id))
}
```

For both `httpx.Download` and `httpx.File`, Laravel sets the `Content-Type` header from the file's extension and supports conditional and range requests, so browsers can cache the file and resume interrupted downloads. If the file doesn't exist on disk, Laravel responds with a `404`. Relative paths resolve against your application's [base path](configuration.md#the-base-path) rather than the process's working directory.

> [!WARNING]
> Never build a `File` path directly from untrusted user input, such as a raw filename from the request. A path containing `..` or a leading `/` could allow a user to read arbitrary files on disk. Use a typed ID, look up the path from your database, or serve files through a [filesystem disk](filesystem.md) instead.

If a file is stored without an extension, specify its content type explicitly with `WithHeader("Content-Type", "application/json")`:

```go
func Avatar(r *httpx.Request) *httpx.Response {
    id := r.Param("id")
    return httpx.File(fmt.Sprintf("storage/avatars/%s", id)).
        WithHeader("Content-Type", "image/png")
}
```

If you generated a temporary file on disk solely for this response, such as a one-off export, call `DeleteAfterSend` so Laravel removes the file once it's sent:

```go
func Export(r *httpx.Request) *httpx.Response {
    return httpx.Download("storage/exports/tmp-users.csv", "users.csv").
        DeleteAfterSend()
}
```

> [!NOTE]
> Laravel serves static files in your `public` directory without a route. Use `File` for private files that your routes decide whether to serve.

<a name="downloads-of-generated-content"></a>
### Downloads of generated content

Sometimes you want to offer generated content as a download, such as a CSV export, without writing a temporary file to disk first. Return a `Download` with the filename and contents, and Laravel sets the content type from the filename:

```go
import (
    "fmt"
    "strings"
    "github.com/deonthomasgy/laravel-go/app/models"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
)

func Export(r *httpx.Request) *httpx.Response {
    users, err := models.User().All(r.Context())
    if err != nil {
        return httpx.JSONError(err, 500)
    }

    var sb strings.Builder
    sb.WriteString("name,email\n")

    for _, user := range users {
        sb.WriteString(fmt.Sprintf("%s,%s\n", user.Name, user.Email))
    }

    return httpx.DownloadRaw("users.csv", sb.String())
}
```

For a large export, holding the entire file in memory isn't practical. Instead, pass a [stream](#streamed-responses) of chunks to `httpx.StreamDownload` when producing chunks can fail, such as reading rows with a model's `cursor`. Laravel sends each chunk as it's produced:

```go
import (
    "fmt"
    "github.com/deonthomasgy/laravel-go/app/models"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
)

func Export(r *httpx.Request) *httpx.Response {
    cursor := models.User().Query().Cursor(r.Context())

    return httpx.StreamDownload("users.csv", func(w io.Writer) error {
        for cursor.Next() {
            user := cursor.Current()
            fmt.Fprintf(w, "%s,%s\n", user.Name, user.Email)
        }
        return nil
    })
}
```

If your stream of chunks can't fail, use `httpx.StreamDownload` instead.

<a name="streamed-responses"></a>
## Streamed responses

Some responses take a while to produce, such as an AI model's reply that arrives token by token or the live output of a deployment. Instead of waiting until the entire response is ready, a streamed response sends each chunk to the client as soon as it's available.

To stream chunks from an asynchronous closure, return `httpx.Stream`. The closure starts running once your handler returns, and sends chunks with `sender.send`:

```go
import (
    "io"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
)

func Deploy(r *httpx.Request) *httpx.Response {
    return httpx.Stream(func(w io.Writer) error {
        for _, step := range []string{"Building", "Migrating", "Done"} {
            // Run the step...

            fmt.Fprintf(w, "%s\n", step)
        }
        return nil
    })
}
```

`sender.send` fails once the client disconnects, so `?` stops the closure cleanly. If the closure returns any other error, Laravel [reports](errors.md#reporting-errors) it and closes the response abruptly, so the client can tell the stream was cut short.

Streamed responses use `text/plain` by default. To send another content type, chain `WithHeader("Content-Type", "application/json")` onto the response:

```go
func Answer(r *httpx.Request) *httpx.Response {
    return httpx.Stream(func(w io.Writer) error {
        io.WriteString(w, "# Summary\n\n")
        io.WriteString(w, "Here is the streamed Markdown reply.")
        return nil
    }).WithHeader("Content-Type", "text/markdown")
}
```

> [!NOTE]
> Laravel saves the session after your handler returns and before it sends the response body. Make any [session](session.md) changes in the handler before returning the streamed response, not inside the producer closure.

If you already have an infallible `Stream` of bytes or strings (or build one with `stream!`), pass it directly to `httpx.Stream`. The `framework/httpx` module re-exports the stream utilities you'll need, including `StreamExt` for methods like `map` and `filter` and the `stream!` and `httpx.Stream` macros for building asynchronous streams with `yield`.

On the frontend, you may consume a streamed response with the `useStream` hook from `@laravel/stream-react` or `@laravel/stream-vue`. Install the package for your frontend:

```shell
npm install @laravel/stream-react
```

`useStream` sends a `POST` request, so register the route with `route.post` in `routes/web.go`, such as `router.Post("/deploy", deploys.Deploy)`. The hook reads the CSRF token from the `XSRF-TOKEN` cookie that the `web` group sets. Once you invoke `send`, the hook automatically appends each incoming chunk to `data`:

```tsx
import { useStream } from "@laravel/stream-react";

export default function Deploy() {
    const { data, isFetching, isStreaming, send } = useStream("/deploy");

    return (
        <div>
            <pre>{data}</pre>
            {isFetching && <p>Connecting...</p>}
            <button onClick={() => send({})} disabled={isStreaming}>
                Deploy
            </button>
        </div>
    );
}
```

<a name="streamed-json-responses"></a>
### Streamed JSON responses

When you need to return a large list as JSON, such as every user in your database, loading the entire list into memory at once can be slow and expensive. Instead, return a `JsonStream`, which serializes and sends each item as it arrives.

Use `httpx.JSONStream` with a stream that can fail, such as a model query's `cursor`, which reads one row at a time from the database. By default, `JsonStream` sends the items as a JSON array:

```go
import (
    "github.com/deonthomasgy/laravel-go/app/models"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
)

func Users(r *httpx.Request) *httpx.Response {
    return httpx.JSONStream(models.User().Query().Cursor(r.Context()))
}
```

If you'd rather wrap the array in a JSON object under a top-level key, chain `key` onto the stream:

```go
func Users(r *httpx.Request) *httpx.Response {
    return httpx.JSONStream(models.User().Query().Cursor(r.Context())).WithKey("users")
}
```

If the query fails part way, Laravel [reports](errors.md#reporting-errors) the error and ends the response abruptly, so the client sees incomplete JSON rather than a list that looks finished. If your stream can't fail, use `httpx.JSONStream` instead. To build a fallible stream yourself instead of using a query cursor, use `httpx.Stream` from `framework/httpx`, which lets you use `?` inside the stream body and `yield` each item as it becomes ready.

On the frontend, the `useJsonStream` hook from `@laravel/stream-react` or `@laravel/stream-vue` reads the streamed response and parses the JSON once the stream finishes:

```tsx
import { useJsonStream } from "@laravel/stream-react";

type User = {
    id: number;
    name: string;
    email: string;
};

export default function Users() {
    const { data, send } = useJsonStream<{ users: User[] }>("/users");

    return (
        <div>
            <ul>
                {data?.users.map((user) => (
                    <li key={user.id}>{user.name}</li>
                ))}
            </ul>
            <button onClick={() => send({})}>Load Users</button>
        </div>
    );
}
```

<a name="event-streams"></a>
### Event streams

When you want to push updates to a page as things happen on the server, such as live job progress or new tasks added to a list, return an `EventStream` to send server-sent events (`text/event-stream`). Pass an asynchronous closure to `httpx.EventStream`, call `sender.send(...)` for each event, and use `?` for errors. Each value you send may be text, `Json`, `Html`, or a view, and Laravel sends it as an `update` event by default:

```go
import (
    "time"
    "github.com/deonthomasgy/laravel-go/app/models"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
)

func Progress(r *httpx.Request, export models.Export) *httpx.Response {
    return httpx.EventStream(func(s *httpx.SSEWriter) error {
        for {
            s.Send(map[string]any{"percent": export.Percent})

            if export.Percent >= 100 {
                break
            }

            time.Sleep(1 * time.Second)

            updated, err := models.Export().Find(r.Context(), export.ID)
            if err != nil || updated == nil {
                break
            }
            export = *updated
        }
        return nil
    })
}
```

`sender.send` fails once the client disconnects, so `?` stops the closure cleanly. If the closure returns any other error, Laravel [reports](errors.md#reporting-errors) it and ends the stream without sending the final `</stream>` event.

If you'd like to give an event a custom name that the browser can listen for separately, wrap its data in an `Event`:

```go
s.SendEvent("export-progress", map[string]any{"percent": export.Percent})
```

If you already have an infallible `Stream`, such as a [Redis subscription](redis.md#pubsub) transformed with `(Go loop)`, pass it directly to `httpx.EventStream`.

On the frontend, the `useEventStream` hook from `@laravel/stream-react` or `@laravel/stream-vue` listens for `update` events and updates `message` as each one arrives:

```tsx
import { useEventStream } from "@laravel/stream-react";

export default function Progress() {
    const { message } = useEventStream("/progress");

    return <div>{message}</div>;
}
```

When the stream runs out of events, Laravel sends a final `update` event containing `</stream>` so the `@laravel/stream` hooks know the stream has finished. If you consume the stream manually with the browser's `EventSource` API, close the connection when `</stream>` arrives so the browser doesn't reconnect automatically:

```js
const source = new EventSource("/progress");

source.addEventListener("update", (event) => {
    if (event.data === "</stream>") {
        source.close();

        return;
    }

    console.log(event.data);
});
```

You may customize the final event with `EndWith`, or omit it with `WithoutEndEvent`:

```go
httpx.EventStream(provider).EndWith("done", "complete")

httpx.EventStream(provider).WithoutEndEvent()
```

While no events arrive, Laravel sends a comment every 15 seconds so proxies don't close the connection.

<a name="responses-of-your-own"></a>
## Responses of your own

If several handlers in your application return the same kind of response, you may wrap it in a type of your own that implements `IntoResponse`. For example, an API that queues background work might define an `Accepted` type that serializes a payload as JSON with a `202 Accepted` status:

```go
// Handlers return *httpx.Response directly in Laravel Go
func Accepted(data any) *httpx.Response {
    return httpx.JSON(data).WithStatus(202)
}
```

Handlers may now return `Accepted(job)` directly, and because `Accepted` implements `IntoResponse`, it also gains `WithHeader`, `WithHeaders`, `WithCookie`, and `WithoutCookie`.

<a name="testing"></a>
## Testing

To test the responses your routes return, send requests through the test `Application` and chain assertions onto the response. For example, these tests verify that `/feed` returns an RSS content type and that `/dashboard` redirects to `/home/dashboard`:

```go
import (
    "testing"
    "github.com/deonthomasgy/laravel-go/framework/foundation"
    "github.com/deonthomasgy/laravel-go/framework/testing"
)

func TestFeedIsRSS(t *testing.T) {
    app := foundation.TestApp()

    testing.Get(app, "/feed").
        AssertStatus(200).
        AssertHeader("Content-Type", "application/rss+xml")
}

func TestOldDashboardRedirects(t *testing.T) {
    app := foundation.TestApp()

    testing.Get(app, "/dashboard").AssertRedirect("/home/dashboard")
}
```

To learn more about asserting status codes, headers, cookies, redirects, and JSON responses, check out the testing guide's section on [available assertions](testing.md#available-assertions). If you'd like to inspect the page a redirect leads to, check out [following redirects](testing.md#following-redirects).
