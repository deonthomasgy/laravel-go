> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Views

- [Introduction](#introduction)
- [Creating and rendering views](#creating-and-rendering-views)
    - [Nested view directories](#nested-view-directories)
    - [Determining if a view exists](#determining-if-a-view-exists)
    - [Rendering a view to a string](#rendering-a-view-to-a-string)
- [Passing data to views](#passing-data-to-views)
    - [Sharing data with all views](#sharing-data-with-all-views)
    - [Passing markup](#passing-markup)
- [Rendering fragments](#rendering-fragments)
- [Reloading and deploying views](#reloading-views)
- [Views from packages](#views-from-packages)
- [Other template engines](#other-template-engines)
- [Testing views](#testing-views)

<a name="introduction"></a>
## Introduction

Returning entire HTML documents as strings from your route handlers isn't practical. Views separate your HTML into dedicated files under `resources/views`, leaving your handlers focused on loading the data a page needs.

Laravel's views are [templates](templates.md) written in [Jinja](https://jinja.palletsprojects.com) syntax, and every value they render is HTML-escaped automatically. For example, a simple greeting view in `resources/views/greeting.html` looks like this:

```html
<!-- resources/views/greeting.html -->

<html>
    <body>
        <h1>Hello, {{ .name }}</h1>
    </body>
</html>
```

New Laravel applications build most of their UI with [Inertia](inertia.md) and React, which is the best fit for interactive web applications. Views are still useful whenever you want server-rendered HTML pages (including with tools like [HTMX](https://htmx.org)), as well as for Inertia's [root view](inertia.md#the-root-view) and HTML [emails](mail.md).

> [!NOTE]
> Looking for details on template syntax such as loops, layouts, filters, and components? Check out the [templates guide](templates.md).

<a name="creating-and-rendering-views"></a>
## Creating and rendering views

To create a view, place a file with the `.html` extension in `resources/views`, then return it from a handler with the `view` function:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/view"
)

func Show(request *httpx.Request) *httpx.Response {
    return view.Make("greeting", map[string]any{"name": "James"})
}
```

The first argument is the view's name (its path inside `resources/views` without the `.html` extension), and the second argument is the data to pass to the template. For a view that needs no data, pass `()` as in `view("about", ())`.

If a view doesn't exist or references a variable that wasn't passed to it, Laravel responds with a `500` error. In [debug mode](errors.md#debug-mode), the error page points directly to the template's file and line.

For a static page that needs no handler logic or data of its own, register it directly with [`route.view("/about", "about")`](routing.md#view-and-inertia-routes).

<a name="nested-view-directories"></a>
### Nested view directories

Views may be organized into subdirectories under `resources/views`. Use "dot" notation to reference nested views, so `resources/views/admin/profile.html` is rendered as `admin.profile`:

```go
view.Make("admin.profile", map[string]any{"name": "Taylor"})
```

Templates reference other nested views using the same dot notation, such as `{% extends "layouts.app" %}`.

<a name="determining-if-a-view-exists"></a>
### Determining if a view exists

To check whether a view exists before rendering it, call `view.Exists`. It checks both your application's views and views registered by [packages](#views-from-packages):

```go
if view.Exists("admin.profile") {
    // ...
}
```

<a name="rendering-a-view-to-a-string"></a>
### Rendering a view to a string

Sometimes you need a view's rendered HTML as a string rather than an HTTP response, such as when saving a generated report to [file storage](filesystem.md). Call `render()` to produce an `Html` value, then convert it to a `string` with `string(value)`:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/view"
    "github.com/deonthomasgy/laravel-go/framework/storage"
)

func Store(request *httpx.Request) *httpx.Response {
    html, err := view.Make("reports.summary", map[string]any{
        "month":  "October",
        "orders": 42,
    }).Render()
    if err != nil {
        return httpx.JSONError(err, 500)
    }

    err = storage.Disk("local").Put(request.Context(), "reports/october.html", html)
    if err != nil {
        return httpx.JSONError(err, 500)
    }

    return httpx.Redirect("/reports")
}
```

<a name="passing-data-to-views"></a>
## Passing data to views

Use the `data!` macro to pass variables to a view. List a local variable to pass it under its own name, or use `name => value` to give it a custom key. Each entry becomes a template variable, so the view below can loop over `users` and render `&#123;&#123; title &#125;&#125;`:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/view"
    "github.com/deonthomasgy/laravel-go/app/models"
)

func Index(request *httpx.Request) *httpx.Response {
    users, err := models.UserAll(request.Context())
    if err != nil {
        return httpx.JSONError(err, 500)
    }

    return view.Make("users.index", map[string]any{
        "users": users,
        "title": "Users",
    })
}
```

You may also pass any struct that implements `json.Marshaler`, and each struct field becomes a variable in the template. Defining a struct is especially helpful when multiple handlers render the same view, because the compiler verifies that every handler supplies all required fields:

```go
type UserList struct {
    Title string        `json:"title"`
    Users []models.User `json:"users"`
}

func Index(request *httpx.Request) *httpx.Response {
    users, err := models.UserAll(request.Context())
    if err != nil {
        return httpx.JSONError(err, 500)
    }

    return view.Make("users.index", UserList{
        Title: "Users",
        Users: users,
    })
}
```

<a name="sharing-data-with-all-views"></a>
### Sharing data with all views

When every view in your application needs the same value, such as your support email address, share it globally inside `view.Configure` in `app/app.go`:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/foundation"
    "github.com/deonthomasgy/laravel-go/framework/view"
    "github.com/deonthomasgy/laravel-go/framework/config"
)

func Configure() *foundation.ApplicationBuilder {
    return foundation.New(func(app *foundation.Application, cfg *config.Config) {
        // ...
        view.Share("support_email", cfg.Get("mail.from.address"))
    })
}
```

A package may share data with all views by calling `app.views().share(...)` inside its service provider's `register` method.

For data that varies per request, such as the logged-in user, call `view.Share` inside a [middleware](middleware.md). Only views rendered during that request receive the shared value:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/routing"
    "github.com/deonthomasgy/laravel-go/framework/view"
)

func ShareUser(next routing.Handler) routing.Handler {
    return func(request *httpx.Request) *httpx.Response {
        user := request.User()

        view.Share("user", user)

        return next(request)
    }
}
```

When the same variable name is defined in more than one place, Laravel uses the data passed directly to `view(...)` first, then data shared for the current request, and finally data shared globally with all views.

<a name="passing-markup"></a>
### Passing markup

Because templates escape every value they output, raw HTML built in your handler would appear as literal text. When you want to render trusted HTML markup, such as a post body converted from Markdown with the [`markdown`](https://github.com/yuin/goldmark) package, wrap it in `view.HTML` and pass it with `WithHTML`:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/view"
    "github.com/deonthomasgy/laravel-go/app/models"
    "github.com/deonthomasgy/laravel-go/framework/markdown"
)

func Show(request *httpx.Request, post models.Post) *httpx.Response {
    body := view.HTML(markdown.ToHTML(post.Body))

    return view.Make("posts.show", map[string]any{"post": post}).WithHTML("body", body)
}
```

`markdown.ToHTML` escapes any raw HTML inside the Markdown input, so this example is safe even for user-authored posts.

> [!WARNING]
> Never pass untrusted user input directly to `view.HTML` without escaping or sanitizing it first. Unescaped HTML is rendered as written and can allow cross-site scripting (XSS) attacks.

<a name="rendering-fragments"></a>
## Rendering fragments

Sometimes a request only needs one section of a page, such as updating a search results list as the user types. Instead of duplicating markup in a second template, render a single named block from the existing view. For example, this view wraps its list in a `results` block:

```html
<!-- resources/views/users/index.html -->

{% extends "layouts.app" %}

{% block content %}
    <form method="GET" action="/users">
        <input type="search" name="q">
        <button type="submit">Search</button>
    </form>

    <ul id="results">
        {% block results %}
            {% for user in users %}
                <li>{{ user.name }}</li>
            {% endfor %}
        {% endblock %}
    </ul>
{% endblock %}
```

Call `fragment` on the `View` to render only the `results` block:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/view"
    "github.com/deonthomasgy/laravel-go/app/models"
)

func Results(request *httpx.Request) *httpx.Response {
    q := request.Query("q")
    users, err := models.UserQuery().Where("name", "like", "%"+q+"%").Get(request.Context())
    if err != nil {
        return httpx.JSONError(err, 500)
    }

    return view.Make("users.index", map[string]any{"users": users}).Fragment("results")
}
```

If a single handler serves both full page loads and partial updates, call `FragmentIf` to render only the block when a condition is true:

```go
func Index(request *httpx.Request) *httpx.Response {
    q := request.Query("q")
    users, err := models.UserQuery().Where("name", "like", "%"+q+"%").Get(request.Context())
    if err != nil {
        return httpx.JSONError(err, 500)
    }

    partial := request.Query("fragment") == "results"

    return view.Make("users.index", map[string]any{"users": users}).FragmentIf(partial, "results")
}
```

Now `/users?q=Alice` renders the full page, while `/users?q=Alice&fragment=results` renders only the `results` block for your JavaScript to swap into `#results`.

<a name="reloading-views"></a>
## Reloading and deploying views

In [debug mode](configuration.md#debug-mode), Laravel reloads templates from disk on every render so your edits appear immediately when you refresh the browser. Outside debug mode, Laravel compiles each view the first time it is rendered and caches it until the application restarts.

Because your application reads views from `resources/views` at runtime rather than baking them into the binary, include `resources/views` alongside your compiled binary under your application's [base path](configuration.md#the-base-path) when deploying to your own servers. If you deploy to [Laravel Cloud](https://laravel.com/cloud), this is handled for you automatically.

<a name="views-from-packages"></a>
## Views from packages

A [package](packages.md) that provides pages or emails ships its own templates by embedding them in the binary with `embed.FS`, then registering them under a namespace via `app.views()` in its service provider:

```go
import (
    "embed"
    "github.com/deonthomasgy/laravel-go/framework/foundation"
    "github.com/deonthomasgy/laravel-go/framework/view"
)

//go:embed resources/views
var views embed.FS

type BillingServiceProvider struct{}

func (s BillingServiceProvider) Register(app *foundation.Application) {
    view.Namespace("billing", views)
}
```

Package views are referenced with a `"namespace/"` prefix, so `"billing/invoice"` resolves to the package's `resources/views/invoice.html`. To override a package's view in your application, place your customized template at `resources/views/vendor/billing/invoice.html`, which Laravel checks before falling back to the package's embedded copy.

`namespace` also accepts a directory path if you want to keep some of your application's own views outside `resources/views`, such as `views.namespace("mail", "resources/mail")` inside `view.Configure`.

<a name="other-template-engines"></a>
## Other template engines

Laravel renders `.html` templates with [Go template engine](https://pkg.go.dev/text/template). To support another file extension such as `.md`, implement `view.Engine` and register it in a service provider:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/foundation"
    "github.com/deonthomasgy/laravel-go/framework/view"
    "github.com/deonthomasgy/laravel-go/framework/markdown"
)

type MarkdownEngine struct{}

func (e MarkdownEngine) Render(path string, data any) (string, error) {
    source, err := view.ReadTemplate(path)
    if err != nil {
        return "", err
    }
    return markdown.ToHTML(source), nil
}

type MarkdownServiceProvider struct{}

func (s MarkdownServiceProvider) Register(app *foundation.Application) {
    view.Engine("md", MarkdownEngine{})
}
```

Any view with that extension is then rendered by your engine, so `view("about", ())` renders `resources/views/about.md`.

<a name="testing-views"></a>
## Testing views

In your [HTTP tests](testing.md), you may assert which view a response rendered and inspect the data passed to it:

```go
import (
    "testing"
    "github.com/deonthomasgy/laravel-go/framework/testing"
    "github.com/deonthomasgy/laravel-go/app/models"
)

func TestUsersPageListsUsers(t *testing.T) {
    app := testing.GetApp()

    models.UserCreate(app.Context(), models.User{
        Name:     "Taylor",
        Email:    "taylor@laravel.com",
        Password: "password",
    })

    resp := testing.Get(app, "/users")

    resp.AssertViewIs("users.index")
    resp.AssertViewHas("users.0.name", "Taylor")
    resp.AssertViewWhere("users", func(users []models.User) bool {
        return len(users) == 1
    })
}
```

`AssertViewHas`, `AssertViewMissing`, `AssertViewPresent`, and `AssertViewWhere` support "dot" notation and inspect the data passed directly to `view(...)` (not data [shared](#sharing-data-with-all-views) globally). To assert on the rendered HTML output itself, use `AssertSee`.
