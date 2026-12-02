> **Laravel Go status:** The core behavior described here is available in the current release. All examples use Go APIs for the Laravel Go project.

# Handlers

- [Introduction](#introduction)
- [Writing handlers](#writing-handlers)
    - [Basic handlers](#basic-handlers)
    - [Handlers and routes](#handlers-and-routes)
- [Handler arguments](#handler-arguments)
    - [When a function can't handle requests](#when-a-function-cant-handle-requests)

<a name="introduction"></a>
## Introduction

Instead of writing all of your request handling as closures in your route files, you may organize it in handlers. A handler is an asynchronous function that handles a request, and related handlers live together in a module. For example, a `posts` module might hold the handlers that list, show, and create blog posts. Your application keeps these modules in the `src/http/handlers` directory.

<a name="writing-handlers"></a>
## Writing handlers

<a name="basic-handlers"></a>
### Basic handlers

A handler asks for what it needs through its arguments, and returns a [response](responses.md). For example, here's a `posts` module in `app/http/handlers/posts/posts.go`. Its `index` handler lists every post, `show` displays a single post, and `store` creates a post from a submitted form:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/inertia"
    "github.com/deonthomasgy/laravel-go/framework/orm"
    "github.com/deonthomasgy/laravel-go/app/models"
)

type NewPost struct {
    Title string `validate:"required,max=255"`
    Body  string `validate:"required"`
}

func Index(r *httpx.Request) *httpx.Response {
    posts, err := orm.All[models.Post](r.Context())
    if err != nil {
        return httpx.JSONError(err, 500)
    }

    return inertia.Render(r, "Posts/Index", inertia.Props{"posts": posts})
}

func Show(r *httpx.Request) *httpx.Response {
    // Assuming route model binding or explicit fetch
    post := r.Param("post")
    return inertia.Render(r, "Posts/Show", inertia.Props{"post": post})
}

func Store(r *httpx.Request) *httpx.Response {
    var input NewPost
    if err := r.Validate(&input); err != nil {
        return httpx.JSONError(err, 422)
    }

    post, err := orm.Create(r.Context(), &models.Post{
        Title: input.Title,
        Body:  input.Body,
    })
    if err != nil {
        return httpx.JSONError(err, 500)
    }

    return httpx.Redirect(r, "posts.show", httpx.Params{"post": post.ID})
}
```

Each handler takes only the arguments it needs, and Laravel provides them when the request comes in:

- `show` takes the [post that the route's URI names](models.md#route-model-binding), such as post 42 for `/posts/42`. If no post has that ID, Laravel responds with a `404` page, and `show` never runs.
- `store` takes the form's input after it has been [validated](validation.md). If the input is invalid, Laravel sends the user back to the form with the errors. Otherwise, `store` creates the post and redirects to the new post's page.

Each handler returns a `*httpx.Response`, so it may use `?` on any error. When a handler returns an error, Laravel [renders](errors.md) the error as a response, such as an error page.

Once you've written a module, declare it in `app/http/handlers/handlers.go`, so your route files can use its handlers:

```go
package posts
```

<a name="handlers-and-routes"></a>
### Handlers and routes

Once you've written a handler, point a route at it in a route file, such as `routes/web.go`. When a request matches the route's URI, Laravel builds the handler's arguments from the request and calls the handler:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/routing"
    "github.com/deonthomasgy/laravel-go/app/http/handlers/posts"
)

func RegisterRoutes(route routing.Router) {
    route.Get("/posts", posts.Index)
    route.Get("/posts/{post}", posts.Show)
    route.Post("/posts", posts.Store)
}
```

Since each route is identified by its handler, you link to a route by naming its handler. For example, `httpx.Redirect(r, "posts.show", httpx.Params{"post": post.ID})` returns the post's URL, such as `http://example.com/posts/42`. To learn more, check out the routing guide's section on [linking to routes](routing.md#routes-are-identified-by-their-handlers).

Some handlers should only run for certain users, such as a handler that creates posts, which only logged-in users should reach. To check the request before the handler runs, attach a [middleware](middleware.md) to the handler's route. For example, `Authenticate` redirects guests to your login page:

```go
import "github.com/deonthomasgy/laravel-go/framework/auth"

route.Post("/posts", posts.Store).Use(auth.Authenticate)
```

Many modules hold the same set of handlers: `index`, `create`, `store`, `show`, `edit`, `update`, and `destroy`, which list, create, show, change, and delete a model. Rather than register a route for each of them, you may register them all at once with `resource!(posts)`. To learn more, check out the routing guide's section on [resource routes](routing.md#resource-routes).

<a name="handler-arguments"></a>
## Handler arguments

A handler may take any number of arguments. Each argument is an extractor: a type that Laravel builds from the request before it calls your handler. If Laravel can't build an argument, it responds without calling the handler. For example, it responds with a `404` when a post doesn't exist, and redirects back to the form when the input is invalid.

These are the arguments handlers take most often:

| Argument | What it is |
| --- | --- |
| A model, such as `Post` | The model that the [route parameter](models.md#route-model-binding) named after it finds. |
| `Authenticated<User>` | The [logged-in user](authentication.md#retrieving-the-logged-in-user). It redirects guests to your login page. |
| `Auth<User>` | The [authentication](authentication.md) state, for logging users in and out, and for pages that guests see too. |
| `Valid<T>` | The request's input, [validated](validation.md) into `T`. |
| `Query<T>` | The [query string](requests.md#query-string-input), parsed into a `r.Query()` struct `T`. |
| `Request` | The [request](requests.md), with its input, its [session](session.md) through `request.session()`, and the logged-in user through `request.user()`. |
| `Session` | The request's [session](session.md), on routes in the `web` group. |
| `Params<T>` | The [route parameters](routing.md#route-parameters). |
| `Inject<T>` | A [service](container.md) from the container. |
| `Section<T>` | One of your own [configuration sections](configuration.md#your-own-config-sections). |
| `Inertia` | The request's [Inertia](inertia.md) state, for page options beyond `inertia.Render`. |

`Valid<T>` and `Request` both read the request's body, and a body can only be read once. So a handler may take only one of them, and it must be the handler's last argument. For example, this handler updates the logged-in user's profile. It takes the user first and the validated form last:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/orm"
    "github.com/deonthomasgy/laravel-go/framework/auth"
    "github.com/deonthomasgy/laravel-go/app/models"
)

type EditProfile struct {
    Name string `validate:"required,max=255"`
}

func Update(r *httpx.Request) *httpx.Response {
    user := auth.User[models.User](r)

    var input EditProfile
    if err := r.Validate(&input); err != nil {
        return httpx.JSONError(err, 422)
    }

    user.Name = input.Name
    if err := orm.Update(r.Context(), user); err != nil {
        return httpx.JSONError(err, 500)
    }

    return httpx.RedirectBack(r)
}
```

A handler may also take any Go's standard net/http package extractor. However, prefer Laravel's `Query<T>` and `Valid<T>` to Go's standard net/http package's `Query` and `Form` extractors. When the input is invalid, Go's standard net/http package's `Query` and `Form` respond with plain text and skip your application's [error handling](errors.md), so the user never sees their errors. With Laravel's `Query<T>`, `Valid<T>`, and `r.Validate`, forms get their errors back after a redirect, JSON clients get structured JSON errors, and query structs drop bad optional filters cleanly.

<a name="when-a-function-cant-handle-requests"></a>
### When a function can't handle requests

If a route's handler takes an argument Laravel can't build, or takes its arguments in the wrong order, the route fails to compile with the error "this function can't handle requests". The usual cause is an argument that reads the body, such as `Request`, placed before another argument. The error doesn't say which argument is wrong, so add `routing.Handler` to the handler to find out:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
)

func Update(r *httpx.Request) *httpx.Response {
    // Save the form, then redirect...
    panic("not implemented")
}
```

With `routing.Handler`, the compiler points at `Request` and says it can't come before the last argument. To fix the handler, move `request` after `session`. You may leave `routing.Handler` in place, because it only adds checks at compile time.
