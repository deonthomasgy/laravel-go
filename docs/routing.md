> **Laravel Go status:** The core behavior described here is available in the current release. All examples use Go APIs for the Laravel Go project.

# Routing

- [Basic routing](#basic-routing)
    - [The default route files](#the-default-route-files)
    - [Available router methods](#available-router-methods)
    - [Redirect routes](#redirect-routes)
    - [View and Inertia routes](#view-and-inertia-routes)
    - [Listing your routes](#listing-your-routes)
- [Route parameters](#route-parameters)
    - [Optional parameters](#optional-parameters)
    - [Restricting parameter values](#restricting-parameter-values)
    - [Models in route parameters](#records-in-route-parameters)
- [Linking to routes](#routes-are-identified-by-their-handlers)
- [Route groups](#route-groups)
    - [Prefixes](#prefixes)
    - [Middleware](#middleware)
    - [Domain routing](#domain-routing)
    - [Head metadata](#head-metadata)
- [Resource routes](#resource-routes)
    - [Register only some actions](#partial-resources)
    - [Nest a resource in its parent's module](#nested-resources)
    - [Mark a resource as single](#single-resources)
    - [Add middleware to some actions](#resource-middleware)
- [Fallback routes](#fallback-routes)
- [Form method spoofing](#form-method-spoofing)
- [Accessing the current route](#accessing-the-current-route)
- [CORS](#cors)
- [The health route](#the-health-route)

<a name="basic-routing"></a>
## Basic routing

When someone visits a page in your application or submits a form, Laravel looks at the request's method and URI, such as `GET /greeting`, and finds the route that matches it. The route tells Laravel which code should handle the request. The simplest route pairs a URI with a closure that returns the response:

```go
import "github.com/deonthomasgy/laravel-go/framework/routing"
import "github.com/deonthomasgy/laravel-go/framework/httpx"

func Routes(route *routing.Router) {
    route.Get("/greeting", func(r *httpx.Request) *httpx.Response {
        return httpx.Text("Hello World")
    })
}
```

A closure may also ask for what it needs through its arguments, and Laravel provides them when the request comes in. For example, a closure that takes a `User` receives the user whose ID is in the URI, so a request to `/users/1` returns the name of user 1. If no user has that ID, Laravel responds with a `404` page instead:

```go
import "github.com/deonthomasgy/laravel-go/app/models"

func Routes(route *routing.Router) {
    route.Get("/users/{user}", func(r *httpx.Request) *httpx.Response {
        user := r.Model("user").(*models.User)
        return httpx.Text(user.Name)
    })
}
```

Closures are handy for a quick page, but as your application grows, a route file full of them gets hard to read, since every page's logic sits in one place. So most routes point at a [handler](handlers.md) instead: an asynchronous function in its own module under `src/http/handlers`. The route file stays a short list of URIs, and each handler holds the code for one page. A handler's arguments are extractors, such as the [request](requests.md), a [service](container.md), or [route parameters](#route-parameters), and it returns a [response](responses.md):

```go
import "github.com/deonthomasgy/laravel-go/app/http/handlers/users"

func Routes(route *routing.Router) {
    route.Get("/users", users.Index)
    route.Get("/users/{user}", users.Show)
    route.Post("/users", users.Store)
}
```

<a name="the-default-route-files"></a>
### The default route files

A route file is a function that receives a `Router`. Your application keeps its route files in `src/routes` and registers them in `cmd/app/main.go`:

```go
foundation.New(func(app *foundation.Application) {
    app.WithRouting(func(router *routing.Router) {
        router.Web(web.Routes)
        router.Api(api.Routes)
    })
})
```

For most applications, you'll start by defining routes in `routes/web.go`. Routes registered with `web` run within the `web` [middleware group](middleware.md#middleware-groups), which provides sessions, encrypted cookies, and [CSRF protection](csrf.md).

If other applications, scripts, or services will call your application's API, define those routes in `routes/api.go`. Routes registered with `api` are stateless and run within the `api` middleware group. Laravel adds `/api` to the start of every URI in `routes/api.go`, so a `/users` route defined in that file responds to `/api/users`. You may change the prefix with `Prefix`:

```go
router.Prefix("/api/v1").Api(api.Routes)
```

To register a route file that runs neither group, use `routes`. Its routes get no session, no CSRF check, and no prefix, so you choose their middleware yourself:

```go
// cmd/app/main.go
app.WithRouting(func(router *routing.Router) {
    router.Web(web.Routes)
    router.Api(api.Routes)
    router.Routes(webhooks.Routes)
})
```

```go
// routes/webhooks.go
import (
    "github.com/deonthomasgy/laravel-go/framework/routing"
    "github.com/deonthomasgy/laravel-go/app/http/handlers/webhooks"
    "github.com/deonthomasgy/laravel-go/app/http/middleware"
)

func Routes(route *routing.Router) {
    route.Use(middleware.VerifyStripeSignature).Group(func(route *routing.Router) {
        route.Post("/webhooks/stripe", webhooks.Stripe)
    })
}
```

You may call `web`, `api`, and `routes` more than once, to split your routes across several files.

The closure's second argument is your application's configuration, so you may register some routes only in some environments:

```go
app.WithRouting(func(router *routing.Router, config *config.Config) {
    router.Web(web.Routes)

    if config.App.Debug {
        router.Web(debug.Routes)
    }
})
```

<a name="available-router-methods"></a>
### Available router methods

The router has a method for each HTTP verb:

```go
route.Get(uri, handler)
route.Post(uri, handler)
route.Put(uri, handler)
route.Patch(uri, handler)
route.Delete(uri, handler)
route.Options(uri, handler)
```

A `GET` route also responds to `HEAD`. To respond to several methods, use `on`. To respond to every method, use `any`:

```go
import "net/http"

route.On([]string{http.MethodGet, http.MethodPost}, "/search", search.Show)
route.Any("/webhooks/stripe", webhooks.Stripe)
```

<a name="redirect-routes"></a>
### Redirect routes

A route that only redirects to another URI doesn't need a handler. Use `redirect` for a `302`, or `Redirect` for a `301`:

```go
route.Redirect("/here", "/there", 302)
route.Redirect("/here", "/there", 301)
```

Redirects are especially handy when you rename part of your site. Say your blog's posts moved from `/posts` to `/articles`. Visitors and search engines still have the old links, so redirect them to the new ones. The destination may use the same parameters as the old URI:

```go
route.Redirect("/posts/{post}", "/articles/{post}", 301)
route.Redirect("/blog/{*slug}", "https://blog.example.com/{*slug}", 301)
```

The second redirect uses a wildcard parameter, `{*slug}`, which captures the rest of the path, slashes and all. So `/blog/2026/hello-world` redirects to `https://blog.example.com/2026/hello-world`, which is handy when you move a whole section of your site to another domain.

<a name="view-and-inertia-routes"></a>
### View and Inertia routes

Some pages have no logic behind them, such as an about page or a pricing page whose content lives entirely in its template. Writing a handler that only renders the page would add a function with nothing in it, so the route may render a [view](views.md) or an [Inertia](inertia.md) page itself. Use `view` with the view's name, or `inertia` with the name of the page component:

```go
route.View("/about", "about")
route.Inertia("/pricing", "Pricing")
```

The view receives only the data [shared with every view](views.md#sharing-data-with-all-views), and the page only your [shared props](inertia.md#shared-data). For more data, write a handler. These routes and redirect routes have no handler to [link to](#routes-are-identified-by-their-handlers), so link to them by their URI.

<a name="listing-your-routes"></a>
### Listing your routes

The `route:list` [console command](console.md) gives you an overview of every route your application defines:

```shell
laravel route:list
```

You may also add a few options to the command. `-v` shows each route's middleware, and `--json` prints the list as JSON for scripts and other tools. To see only some of your routes, filter the list by URI with `--path=admin`, or by handler with `--handler=users`.

<a name="route-parameters"></a>
## Route parameters

To capture a segment of the URI, such as a user's ID, define a route parameter in braces:

```go
route.Get("/users/{user}", users.Show)
route.Get("/posts/{post}/comments/{comment}", comments.Show)
```

Handlers receive parameters with the `Params` extractor, which parses each one into the type you give it, such as `u64` or `string`. Several parameters arrive as a tuple, in the order the URI names them:

```go
import "fmt"

func Show(r *httpx.Request) *httpx.Response {
    id := r.Param("id")
    return httpx.Text(fmt.Sprintf("User %s", id))
}

func ShowComment(r *httpx.Request) *httpx.Response {
    post := r.Param("post")
    comment := r.Param("comment")
    return httpx.Text(fmt.Sprintf("Comment %s on post %s", comment, post))
}
```

If a parameter doesn't parse into its type, such as `/users/taylor` for a `u64`, the request gets a `404` and your handler never runs.

A wildcard parameter, written as `{*path}`, captures the rest of the URI, including its slashes:

```go
route.Get("/files/{*path}", files.Show)
```

When several routes match a URI, Laravel compares them one segment at a time. A fixed segment such as `create` beats a parameter such as `{user}`, and a parameter beats a wildcard such as `{*path}`. So `/users/create` reaches a `/users/create` route even if you registered `/users/{user}` first.

<a name="optional-parameters"></a>
### Optional parameters

Add `?` to a parameter's name to make its segment optional. Optional parameters must come at the end of the URI:

```go
route.Get("/archive/{year?}/{month?}", archive.Show)
```

This route matches `/archive`, `/archive/2026`, and `/archive/2026/10`. Give each optional parameter an `*T` type, and choose defaults in your handler. This handler receives the parameters in a struct, which keeps them named and organized, so `params.year` can't be mixed up with `params.month`:

```go
import "fmt"

func Show(r *httpx.Request) *httpx.Response {
    year := r.Param("year")
    month := r.Param("month")

    if year != "" {
        return httpx.Text(fmt.Sprintf("Archive for %s, month %s", year, month))
    }
    return httpx.Text("All archives")
}
```

A tuple works too, and is shorter when you have one or two parameters. For example, `r.Param("year"), r.Param("month")` fits `/archive/{year}/{month?}`.

<a name="restricting-parameter-values"></a>
### Restricting parameter values

A parameter that doesn't parse into its type is a `404`, so the type you choose is also the parameter's constraint. To accept only a fixed set of values, such as the categories of a store, receive the parameter as an enum:

```go
func Show(r *httpx.Request) *httpx.Response {
    category := r.Param("category")
    switch category {
    case "movies":
        return httpx.Text("Movies")
    case "songs":
        return httpx.Text("Songs")
    case "paintings":
        return httpx.Text("Paintings")
    default:
        return httpx.JSONError(404, "Not Found")
    }
}
```

With this handler on `/categories/{category}`, `/categories/songs` reaches the handler and `/categories/podcasts` is a `404`.

<a name="records-in-route-parameters"></a>
### Models in route parameters

When a parameter holds a model's key, such as the post's ID in `/posts/{post}`, take the [model](models.md#route-model-binding) as a handler argument. Before your handler runs, Laravel automatically retrieves the post with that ID from your database and passes it in. If no post has that ID, Laravel responds with a `404`, and your handler never runs:

```go
import "github.com/deonthomasgy/laravel-go/app/models"

func Show(r *httpx.Request) *httpx.Response {
    post := r.Model("post").(*models.Post)
    return httpx.Text(post.Title)
}
```

To find the post by another field, such as its slug, name the field after a colon, as in `/blog/{post:slug}`. To learn more about finding models by something other than their ID, check out the models guide's section on [customizing the key](models.md#customizing-the-key).

To find a model outside a handler's arguments, such as in middleware, call `request.model` with the parameter's name:

```go
post := r.Model("post").(*models.Post)
```

A handler may take a model and other route parameters together. Take the model as its own argument, and the other parameters with `Params`. A struct works best here, because it only names the parameters you want and leaves out the model's. For example, for a route on `/posts/{post}/comments/{sort}`:

```go
import (
    "fmt"
    "github.com/deonthomasgy/laravel-go/app/models"
)

func Index(r *httpx.Request) *httpx.Response {
    post := r.Model("post").(*models.Post)
    sort := r.Query("sort")
    return httpx.Text(fmt.Sprintf("Comments on %s, sorted by %s", post.Title, sort))
}
```

<a name="routes-are-identified-by-their-handlers"></a>
## Linking to routes

You link to a route by its handler, the function you registered it with. In a handler or middleware, pass the handler and any parameters to `route!` or `redirect!` (both are in the [prelude](prelude.md)):

```go
url := routing.Route("users.show", 1) // http://localhost/users/1

response := httpx.Redirect(url, 302)
```

You may pass a model in place of its ID. Laravel fills the parameter with the model's route key, which is its ID unless you've [customized the key](models.md#customizing-the-key):

```go
url := routing.Route("posts.show", post) // http://localhost/posts/42

response := httpx.Redirect(url, 302)
```

For a route with several parameters, pass them in the order the URI names them, or pass them by name with `key = value`:

```go
// http://localhost/posts/42/comments/7
url := routing.Route("comments.show", post, comment)
```

Because your links point at handlers rather than URIs, you may change a route's URI without touching any code that links to it. If you rename or remove a handler, the compiler shows you every `route!` and `redirect!` call that still uses it.

If you need to generate a URL in a [template](templates.md#urls), pass `route` the handler's path, written the way `route:list` prints it, followed by the route's parameters:

```html
<a href="{{ route("posts.show", post) }}">{{ post.title }}</a>
```

To learn more about generating URLs, including adding query strings and creating signed URLs, check out the [URL generation documentation](urls.md).

<a name="route-groups"></a>
## Route groups

Route groups let many routes share attributes, such as a prefix or middleware, without repeating them on each route. You may also place a group inside another group. The inner group's prefix is added after the outer group's, and the inner group's routes run the middleware from both groups.

<a name="prefixes"></a>
### Prefixes

The `prefix` method adds a URI prefix to each route in the group. For example, you may want every admin route to start with `/admin`:

```go
route.Prefix("/admin").Group(func(route *routing.Router) {
    route.Get("/users", admin.Users.Index) // Matches "/admin/users"...
})
```

<a name="middleware"></a>
### Middleware

To assign [middleware](middleware.md) to every route in a group, call `middleware` before `group`. You may combine it with other attributes:

```go
import "github.com/deonthomasgy/laravel-go/framework/auth"

route.Prefix("/admin").Use(auth.Authenticate).Group(func(route *routing.Router) {
    route.Get("/", admin.Dashboard)
    route.Get("/reports", admin.Reports)
})
```

You may also assign middleware to a single route. Inside a group, the route runs its own middleware after the group's middleware. Here, every admin page requires a logged-in user, and the billing page also requires a verified email address:

```go
import "github.com/deonthomasgy/laravel-go/framework/auth"

route.Prefix("/admin").Use(auth.Authenticate).Group(func(route *routing.Router) {
    route.Get("/", admin.Dashboard)
    route.Get("/billing", admin.Billing).Use(auth.RequireVerifiedEmail)
})
```

Sometimes one route in a group shouldn't run one of the group's middleware. Call `WithoutMiddleware` on that route. This status page lives under `/admin`, but anyone may see it:

```go
route.Prefix("/admin").Use(auth.Authenticate).Group(func(route *routing.Router) {
    route.Get("/", admin.Dashboard)
    route.Get("/status", admin.Status).WithoutMiddleware(auth.Authenticate)
})
```

`WithoutMiddleware` also works on middleware from the `web` and `api` groups, such as CSRF protection, and on a whole group when you call it before `group`. To learn more, check out the middleware guide's section on [excluding middleware](middleware.md#excluding-middleware).

<a name="domain-routing"></a>
### Domain routing

Use `domain` to restrict a group to a host. A domain may capture a part of the host as a parameter, such as each customer's account in a multi-tenant application:

```go
route.Domain("admin.example.com").Group(func(route *routing.Router) {
    route.Get("/dashboard", admin.Dashboard)
})

route.Domain("{account}.example.com").Group(func(route *routing.Router) {
    route.Get("/users/{user}", users.Show)
})
```

The second group matches `acme.example.com/users/42`. Its handler receives the account from the domain along with the user from the path. Domain parameters come first:

```go
import "fmt"

func Show(r *httpx.Request) *httpx.Response {
    account := r.Param("account")
    user := r.Param("user")
    return httpx.Text(fmt.Sprintf("User %s on the %s account", user, account))
}
```

Routes with a domain take precedence over routes without one. Among routes with a domain, the first one registered wins, so register specific hosts before patterns such as `{account}.example.com`.

> [!WARNING]
> In production, Laravel only answers requests for the host in your `APP_URL` and its subdomains. If a domain route uses another domain, such as `example.org` when your `APP_URL` is `https://example.com`, add that domain to your [trusted hosts](middleware.md#trusting-hosts). Otherwise, Laravel rejects its requests with a `400`.

When you link to a route on one of these domains, pass the domain's parameters first, then the path's:

```go
url := routing.Route("users.show", "acme", 42) // http://acme.example.com/users/42
```

To learn more, check out the URL generation guide's section on [domain parameters](urls.md#domain-parameters).

<a name="head-metadata"></a>
### Head metadata

`WithHead` gives a route or a group its [head metadata](head.md), such as its title:

```go
import "github.com/deonthomasgy/laravel-go/framework/head"

route.Get("/", welcome.Show).WithHead(head.New().Title("Welcome"))

route.WithHead(head.New().Robots("none")).Prefix("/admin").Group(func(route *routing.Router) {
    route.Get("/dashboard", admin.Dashboard).WithHead(head.New().Title("Dashboard"))
})
```

When a route and its group both set the same tag, such as the title, Laravel uses the route's value. A handler can still change any tag for its own page by calling [`head.Merge`](head.md).

<a name="resource-routes"></a>
## Resource routes

Most applications have models that need the same set of create, read, update, and delete (CRUD) routes. A photo gallery, for example, needs a page that lists your photos, a form to upload a new one, a page that shows a single photo, and routes to edit and delete it. Registering those seven routes for every model gets repetitive, so Laravel can register them all at once. Write a module of [handlers](handlers.md) named after the actions, and register the module with `resource!`:

```go
import "github.com/deonthomasgy/laravel-go/app/http/handlers/photos"

func Routes(route *routing.Router) {
    route.Resource("photos", photos.Controller{})
}
```

Each public function in `photos` that has an action's name gets that action's route:

| Method | URI | Handler |
| --- | --- | --- |
| `GET` | `/photos` | `photos.Index` |
| `GET` | `/photos/create` | `photos.Create` |
| `POST` | `/photos` | `photos.Store` |
| `GET` | `/photos/{photo}` | `photos.Show` |
| `GET` | `/photos/{photo}/edit` | `photos.Edit` |
| `PUT`, `PATCH` | `/photos/{photo}` | `photos.Update` |
| `DELETE` | `/photos/{photo}` | `photos.Destroy` |

A module without `create` or `edit`, such as an API module, gets only the other routes.

The routes are ordinary routes, so their handlers may take the photo as a [model](#records-in-route-parameters). Laravel finds the photo by the `{photo}` parameter, or responds with a `404`, and you may link to the route with the model itself:

```go
// app/http/handlers/photos.go
import "github.com/deonthomasgy/laravel-go/app/models"

func (c PhotoController) Show(r *httpx.Request) *httpx.Response {
    photo := r.Model("photo").(*models.Photo)
    return httpx.Text(photo.Title)
}
```

```go
url := routing.Route("photos.show", photo) // http://localhost/photos/42
```

The resource's name comes from the module's name, with underscores written as dashes, so `blog_posts` routes `/blog-posts/{blog_post}`. The parameter is the singular of the name, so `photos` has `{photo}` and `categories` has `{category}`.

<a name="partial-resources"></a>
### Register only some actions

Sometimes you only want some of the resource's routes. Invoices, for example, may be listed and viewed but never edited, so you may list the actions you want, the same way you'd write a `use` declaration. When you want most of the actions, it's shorter to name the ones to leave out with `except`. Here, photos get every route except the `create` and `edit` forms:

```go
route.Resource("invoices", invoices.Controller{}).Only("index", "show")
route.Resource("photos", photos.Controller{}).Except("create", "edit")
```

<a name="nested-resources"></a>
### Nest a resource in its parent's module

Some resources only make sense inside another one. For example, every comment in a photo gallery is posted on a photo. You'd list the comments on photo 42 at `/photos/42/comments`, and show a single comment at `/photos/42/comments/7`. To nest a resource like this, put its handlers in a module inside the parent's module. The comment handlers live in `app/http/handlers/photos/comments.go`, declared from the photos module:

```go
// app/http/handlers/photos/controller.go
// (Standard Go package structure uses sub-packages or files)
```

Then register the nested module. Laravel builds each URI from both modules:

```go
route.Resource("photos.comments", comments.Controller{})
```

| Method | URI | Handler |
| --- | --- | --- |
| `GET` | `/photos/{photo}/comments` | `photos.comments.Index` |
| `GET` | `/photos/{photo}/comments/create` | `photos.comments.Create` |
| `POST` | `/photos/{photo}/comments` | `photos.comments.Store` |
| `GET` | `/photos/{photo}/comments/{comment}` | `photos.comments.Show` |
| `GET` | `/photos/{photo}/comments/{comment}/edit` | `photos.comments.Edit` |
| `PUT`, `PATCH` | `/photos/{photo}/comments/{comment}` | `photos.comments.Update` |
| `DELETE` | `/photos/{photo}/comments/{comment}` | `photos.comments.Destroy` |

Your handlers may take both the photo and the comment as models. Laravel looks up the photo from `{photo}` and the comment from `{comment}`:

```go
// app/http/handlers/photos/comments.go
import "github.com/deonthomasgy/laravel-go/app/models"

func (c CommentController) Show(r *httpx.Request) *httpx.Response {
    photo := r.Model("photo").(*models.Photo)
    comment := r.Model("comment").(*models.Comment)
    return httpx.Text(fmt.Sprintf("%s on %s", comment.Body, photo.Title))
}
```

Once a comment exists, its own ID is often enough to find it, without the photo's ID in front. If you'd like shorter URIs in that case, call `shallow`. The routes for a single comment then leave the photo out, while the routes for listing and creating comments keep it, since they need to know which photo the comments belong to:

```go
route.Resource("photos.comments", comments.Controller{}).Shallow()
```

| Method | URI | Handler |
| --- | --- | --- |
| `GET` | `/photos/{photo}/comments` | `photos.comments.Index` |
| `GET` | `/photos/{photo}/comments/create` | `photos.comments.Create` |
| `POST` | `/photos/{photo}/comments` | `photos.comments.Store` |
| `GET` | `/comments/{comment}` | `photos.comments.Show` |
| `GET` | `/comments/{comment}/edit` | `photos.comments.Edit` |
| `PUT`, `PATCH` | `/comments/{comment}` | `photos.comments.Update` |
| `DELETE` | `/comments/{comment}` | `photos.comments.Destroy` |

Not every folder of handlers is a parent resource. For example, if you keep your admin pages in `src/http/handlers/admin/`, `route.Resource("users", admin.Users)` would treat `admin` as a parent and route `/admin/{admin}/users`. In this situation, since `admin` isn't an actual resource, import the module and add the `/admin` prefix with a [group](#prefixes):

```go
import "github.com/deonthomasgy/laravel-go/app/http/handlers/admin/users"

route.Prefix("/admin").Group(func(route *routing.Router) {
    route.Resource("users", users.Controller{}) // /admin/users, /admin/users/{user}, ...
})
```

<a name="single-resources"></a>
### Mark a resource as single

Some resources aren't a list of things. Each user has exactly one profile, so there's no need for an ID in its URIs: `/profile` shows the logged-in user's profile, and `/profile/edit` shows the form to change it. To register a resource like this without an ID in its URIs, call `single`:

```go
route.Singleton("profile", profile.Controller{})
```

With `show`, `edit`, and `update` handlers in the `profile` module, these routes will be registered:

| Method | URI | Handler |
| --- | --- | --- |
| `GET` | `/profile` | `profile.Show` |
| `GET` | `/profile/edit` | `profile.Edit` |
| `PUT`, `PATCH` | `/profile` | `profile.Update` |

A single resource may have any action except `index`, since there's only one of it to list.

<a name="resource-middleware"></a>
### Add middleware to some actions

`resource!` returns the resource's routes, so you may add [middleware](middleware.md) to all of them with `middleware`, or to only some of their actions with `MiddlewareFor`. To keep some actions from running one of the group's middleware, call `WithoutMiddlewareFor`. In this example, anyone may browse the photos, but only a logged-in user with a verified email address may upload, change, or delete one:

```go
import "github.com/deonthomasgy/laravel-go/framework/auth"

route.Use(auth.Authenticate).Group(func(route *routing.Router) {
    route.Resource("photos", photos.Controller{}).
        MiddlewareFor([]string{"Store", "Update", "Destroy"}, auth.RequireVerifiedEmail).
        WithoutMiddlewareFor([]string{"Index", "Show"}, auth.Authenticate)
})
```

<a name="fallback-routes"></a>
## Fallback routes

Without a fallback, a request that matches no route gets a `404` page. The `fallback` method defines a route that handles those requests instead:

```go
route.Fallback(pages.NotFound)
```

Your application's fallback, `func(r *httpx.Request) *httpx.Response { return httpx.Error(404) }`, renders unknown pages with its Inertia [error page](errors.md#error-pages). A fallback in your web route file runs the `web` middleware group, like the file's other routes. A fallback handles only URIs under its group's prefix, so, for example, an API's fallback handles `/api/..` and your web fallback handles everything else.

<a name="static-files"></a>
Before a request reaches your fallback, Laravel serves a matching file from your `public` directory, if there is one.

<a name="form-method-spoofing"></a>
## Form method spoofing

HTML forms can only send `GET` and `POST` requests. To call a `PUT`, `PATCH`, or `DELETE` route from a form, add a hidden `_method` field. Laravel uses its value as the request method:

```html
<form action="/posts/1" method="POST">
    <input type="hidden" name="_method" value="DELETE">
    {{ csrf_field() }}
</form>
```

In a form that uploads files, put `_method` before your file inputs. [Inertia](inertia.md) and other JavaScript clients send real `PUT`, `PATCH`, and `DELETE` requests, so they don't need `_method`.

<a name="accessing-the-current-route"></a>
## Accessing the current route

Sometimes code other than the handler needs to know which route matched, such as [middleware](middleware.md) that only applies to some pages. To read a domain or path parameter from the request, call `request.route`. It gives you the parameter as a string, or `nil` when the route has no such parameter:

```go
if account := r.Param("account"); account != "" {
    logger.Info("Serving an account page", "account", account)
}
```

If you need the parameter as another type, such as a number, use `Param` with that type instead. Like a handler's `Params`, it responds with a `404` when the value doesn't fit the type:

```go
import "strconv"
userID, _ := strconv.ParseUint(r.Param("user"), 10, 64)
```

The `CurrentRoute` method returns the route that matched the request, and `RouteIs` tells you whether a given handler handles it:

```go
if route := r.CurrentRoute(); route != nil {
    route.URI()         // "/users/{user}"
    route.HandlerName() // "app.http.handlers.users.Show"
}

if r.RouteIs("users.show") {
    // ...
}
```

Global middleware run before routing, so `CurrentRoute()` returns `nil` there. Route middleware and handlers see the matched route.

<a name="cors"></a>
## CORS

When JavaScript on another domain calls your application, such as a single-page app calling your API, browsers first ask whether you allow it. Laravel answers these cross-origin resource sharing (CORS) requests for you, using the `cors` section of your [configuration](configuration.md). By default, any origin may call routes under `api/*`.

To change who may call your application, edit your application's `config/cors.go` [configuration file](configuration.md#config-files). This example adds a `webhooks/*` path, allows only `https://app.example.com`, and lets requests carry cookies:

```go
// config/cors.go
import "github.com/deonthomasgy/laravel-go/framework/config/cors"

func Cors() cors.Config {
    return cors.Config{
        Paths: []string{"api/*", "webhooks/*"},
        Methods: cors.Any,
        Origins: cors.Only("https://app.example.com"),
        OriginPatterns: []string{},
        Headers: cors.Any,
        ExposedHeaders: []string{},
        MaxAge: 0,
        Credentials: true,
    }
}
```

| Field | What it allows | Default |
| --- | --- | --- |
| `paths` | The paths that answer cross-origin requests, where `*` is a wildcard | `api/*` |
| `origins` | The origins that may call your application, where `*` is a wildcard: `https://*.example.com` | any |
| `OriginPatterns` | Regular expressions for other origins: `"https://pr-\\d+\\.preview\\.dev"` | none |
| `methods` | The methods they may use | any |
| `headers` | The request headers they may send | any |
| `ExposedHeaders` | The response headers their JavaScript may read | none |
| `MaxAge` | How long browsers may cache a preflight's answer | none |
| `credentials` | Whether requests may carry cookies | `false` |

<a name="the-health-route"></a>
## The health route

Your application answers health checks from load balancers and uptime monitors at `/up`, set in `cmd/app/main.go`:

```go
app.WithRouting(func(router *routing.Router) {
    router.Web(web.Routes)
    router.Api(api.Routes)
    router.Health("/up")
})
```

It responds with a `200` once your application has booted, and a `503` if it couldn't, such as when a package's boot check failed. It runs before any middleware, so probes by IP address work.

The health route doesn't check your database. If your application shouldn't serve requests while its database is down, query the database in a `booted` callback in `cmd/app/main.go`. If the query fails, the application doesn't start:

```go
import "github.com/deonthomasgy/laravel-go/framework/database"

foundation.New(func(app *foundation.Application) {
    app.Booted(func(ctx context.Context) error {
        _, err := db.Query(ctx, "SELECT 1")
        return err
    })
})
```
