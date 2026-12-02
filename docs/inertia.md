> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Inertia

- [Introduction](#introduction)
- [The Inertia middleware](#the-inertia-middleware)
- [The root view](#the-root-view)
    - [Using another root view](#using-another-root-view)
- [Rendering pages](#rendering-pages)
    - [Props](#props)
    - [Deferred props](#deferred-props)
    - [Load when visible](#load-when-visible)
    - [Lazy and other props](#lazy-deferred-and-other-props)
- [Shared data](#shared-data)
- [Links and prefetching](#links-and-prefetching)
    - [Prefetching](#prefetching)
- [Forms](#forms)
    - [Validation errors](#validation-errors)
    - [Flash data](#flash-data)
    - [Redirects](#redirects)
- [Polling](#polling)
- [Live props](#live-props)
    - [Set up the client](#set-up-the-client)
    - [Listen on one channel](#listen-on-one-channel)
    - [Throttle refreshes](#throttle-refreshes)
    - [Broadcast new values](#broadcast-new-values)
- [Error pages](#error-pages)
    - [Rendering an error as a page](#rendering-an-error-as-a-page)
    - [Expired pages](#expired-pages)
- [History encryption](#history-encryption)
- [Asset versioning](#asset-versioning)
- [Server-side rendering](#server-side-rendering)
- [Testing pages](#testing-pages)
    - [Scoping assertions](#scoping-assertions)
    - [Testing partial reloads](#testing-partial-reloads)

<a name="introduction"></a>
## Introduction

Building a single-page application usually means maintaining two separate applications: a JSON API on the server and a frontend client that manages routing and data fetching. [Inertia](https://inertiajs.com) lets you skip the API. You define routes and handlers as you would for server-rendered views, and each handler renders a React, Vue, or Svelte page component with the props it needs.

For example, a handler in `internal/app/http/handlers/posts.go` loads a post and passes it to the `Posts/Show` component:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/inertia"
    "github.com/deonthomasgy/laravel-go/app/models"
)

func Show(post models.Post) *inertia.Page {
    return inertia.Render("Posts/Show", map[string]any{
        "post": post,
    })
}
```

Your React component in `resources/js/pages/Posts/Show.tsx` receives `post` directly as a prop:

```tsx
type Post = {
    id: number;
    title: string;
    body: string;
};

export default function Show({ post }: { post: Post }) {
    return (
        <article>
            <h1>{post.title}</h1>
            <p>{post.body}</p>
        </article>
    );
}
```

Inertia support is built into Laravel via the `inertia` Go feature, which is enabled by default. New Laravel applications come pre-configured with React, TypeScript, Tailwind, and Vite Plus, and register the Inertia middleware for you, so you can start [rendering pages](#rendering-pages) right away.

> [!NOTE]
> This guide covers how Inertia integrates with Laravel and its most common features. For complete details on client-side features such as persistent layouts, manual visits, scroll management, and Vue or Svelte adapters, check out the [Inertia documentation](https://inertiajs.com/docs/v3).

<a name="the-inertia-middleware"></a>
## The Inertia middleware

You configure Inertia in your application's `HandleInertiaRequests` middleware inside `src/http/middleware`. It implements the `inertia.Middleware` trait, whose methods all have defaults so you only override what you need. By default, new applications share the application's name with every page and render errors using the `Error` page component:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/config"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/inertia"
)

type HandleInertiaRequests struct{}

func (h HandleInertiaRequests) Share(request *httpx.Request) (map[string]any, error) {
    return map[string]any{
        "name": config.Get("app.name"),
    }, nil
}

func (h HandleInertiaRequests) ErrorPage() string {
    return "Error"
}
```

The trait's other methods customize the [root view](#using-another-root-view) and [asset version](#asset-versioning), and `configure` adjusts settings such as [history encryption](#history-encryption).

New applications register `HandleInertiaRequests` on the `web` [middleware group](middleware.md#middleware-groups) in `cmd/api/main.go`:

```go
middleware.Web(func(web routing.Route) {
    web.Append(inertia.NewMiddleware(HandleInertiaRequests{}))
})
```

Inertia works only on routes that run `HandleInertiaRequests`. Calling `inertia.Render` on a route outside the `web` group, such as an `api` route, returns a server error.

<a name="the-root-view"></a>
## The root view

A user's first visit to your application receives a full HTML document called the root view, which bootstraps your frontend and mounts the page. Subsequent visits fetch only the next page's JSON data. By default, the root view is `resources/views/app.html`:

```html
<!DOCTYPE html>
<html lang="en">
    <head>
        <meta charset="utf-8">
        {{ vite_react_refresh() }}
        {{ vite("resources/js/app.tsx", "resources/js/pages/" ~ page.component ~ ".tsx") }}
        {{ inertia_head }}
    </head>
    <body>
        {{ inertia }}
    </body>
</html>
```

| In the root view | What it renders |
| --- | --- |
| `&#123;&#123; inertia &#125;&#125;` | The root element where Inertia mounts the page. |
| `&#123;&#123; inertia_head &#125;&#125;` | The page's [head metadata](head.md#in-inertia-pages). |
| `&#123;&#123; page &#125;&#125;` | The page object containing `component`, `props`, `url`, and `version`. |
| `&#123;&#123; vite(...) &#125;&#125;` | The asset tags for your Vite entry points. |
| `&#123;&#123; ViteReactRefresh() &#125;&#125;` | React Fast Refresh while Vite's development server is running. |

The root view is a standard [view](views.md). It has access to data [shared with every view](views.md#sharing-data-with-all-views) and may extend a layout. To pass data only to the root view for a single response without sending it as an Inertia prop, chain `WithViewData` onto `render`:

```go
inertia.Render("Dashboard", nil).WithViewData("theme", "dark")
```

Outside [debug mode](configuration.md#debug-mode), Laravel caches the root view and Vite's manifest on startup, so restart your application after rebuilding your frontend assets.

<a name="using-another-root-view"></a>
### Using another root view

To render a different template as your root view, override `RootView` on `HandleInertiaRequests` and pass the view's name to `page.view`:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/inertia"
    "github.com/deonthomasgy/laravel-go/framework/view"
)

func (h HandleInertiaRequests) RootView(page *inertia.RootPage) (*httpx.Response, error) {
    return view.View("layouts.inertia").Render()
}
```

<a name="rendering-pages"></a>
## Rendering pages

To render an Inertia page from a handler, call `inertia.Render` with the page component's name and its props:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/inertia"
    "github.com/deonthomasgy/laravel-go/app/models"
)

func Show(user models.User) *inertia.Page {
    return inertia.Render("Users/Show", map[string]any{
        "user": user,
    })
}
```

Page components live in `resources/js/pages`, so `"Users/Show"` renders `resources/js/pages/Users/Show.tsx`.

If a page needs no props beyond your [shared data](#shared-data), pass `()` as the second argument to `inertia.Render("Dashboard", nil)`. If the page doesn't need a handler at all, register it directly with [`route.inertia("/about", "About")`](routing.md#view-and-inertia-routes).

<a name="props"></a>
### Props

Build props with the `props!` macro, which works like `data!` for views. It accepts local variables by name as well as `name => value` pairs. Quote keys that aren't valid Go identifiers, such as dot-notation paths for nested props:

```go
inertia.Render("Users/Show", map[string]any{
    "user":            user,
    "can_edit":        true,
    "auth.permissions": []string{"edit"},
})
```

Keys keep the exact casing you write, so `can_edit` stays `can_edit`. If your frontend expects camelCase, write `"canEdit": can_edit`. A variable listed by itself is borrowed so you can keep using it afterward, while a `name => value` pair takes ownership unless you pass `&value`.

You may include props conditionally using `if`, `else if`, `else`, and `if let` blocks inside `props!`:

```go
props := map[string]any{
    "user": user,
}

if user.IsAdmin {
    props["can_edit"] = true
}

if user.Team != nil {
    props["team"] = user.Team
}

inertia.Render("Users/Show", props)
```

A prop inside a false `if` block is omitted completely rather than sent as `null` (unlike an `nil` value). If a conditional expression returns a prop helper such as `inertia.Once` on one branch and `null` on the other, use `nil` so both branches have the same `Prop` type:

```go
inertia.Render("Users/Show", map[string]any{
    "user": func() any {
        if user != nil {
            return inertia.Once(func() any { return user })
        }
        return nil
    }(),
})
```

If you prefer typed structs, you may pass any `json.Marshaler` struct to `inertia.Render` instead of `props!`:

```go
type ShowProps struct {
	User    models.User `json:"user"`
	CanEdit bool        `json:"can_edit"`
}

func Example(r *httpx.Request, user models.User) *httpx.Response {
	return inertia.Render(r, "Users/Show", ShowProps{User: user, CanEdit: true})
}
```

Every prop is sent to the browser and visible to anyone inspecting the page. Send only what the page needs and mark private model fields with ``json:"-"``. `PasswordHash` and `RememberToken` don't implement `json.Marshaler`, so they can never be exposed in props by accident.

<a name="deferred-props"></a>
### Deferred props

When a page includes expensive data that shouldn't delay the initial page render, such as a user's posts or dashboard analytics, wrap it in `inertia.Defer`. Inertia omits the prop from the first response and fetches it automatically in a background request right after the page mounts:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/inertia"
    "github.com/deonthomasgy/laravel-go/app/models"
)

func Show(user models.User) *inertia.Page {
    userID := user.ID

    return inertia.Render("Users/Show", map[string]any{
        "user": user,
        "posts": inertia.Defer(func() any {
            return models.PostQuery().Where("user_id", userID).Get()
        }),
    })
}
```

Because prop callbacks run after your handler returns, they can't borrow local variables from the handler. Capture owned values with `func()`, copying or cloning anything the handler also needs (such as `userID` above).

On the frontend, wrap the deferred content in Inertia's `<Deferred>` component and pass a `fallback` element to display while the prop is loading:

```tsx
import { Deferred } from "@inertiajs/react";

type User = { id: number; name: string };
type Post = { id: number; title: string };

export default function Show({ user, posts }: { user: User; posts?: Post[] }) {
    return (
        <div>
            <h1>{user.name}</h1>

            <Deferred data="posts" fallback={<div>Loading posts...</div>}>
                <ul>
                    {posts?.map((post) => (
                        <li key={post.id}>{post.title}</li>
                    ))}
                </ul>
            </Deferred>
        </div>
    );
}
```

By default, all deferred props on a page are fetched together in a single follow-up request. To fetch slower props in a separate parallel request, assign them to a named group with `.group(...)`. You may also chain `.rescue()` so a failing prop doesn't prevent the other props in the request from loading:

```go
props := map[string]any{
"posts": inertia.Defer(func() any {
	return models.Post().Where("user_id", userID).Get()
}).Group("posts").Rescue(),
}
```

<a name="load-when-visible"></a>
### Load when visible

Sometimes a section further down the page, such as comments or related items, doesn't need to be loaded unless the user actually scrolls to it. Pair `inertia.Optional` on the server with Inertia's `<WhenVisible>` component on the frontend:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/inertia"
    "github.com/deonthomasgy/laravel-go/app/models"
)

func Show(post models.Post) *inertia.Page {
    postID := post.ID

    return inertia.Render("Posts/Show", map[string]any{
        "post": post,
        "comments": inertia.Optional(func() any {
            return models.CommentQuery().Where("post_id", postID).Get()
        }),
    })
}
```

On the frontend, `<WhenVisible>` watches the element with an `IntersectionObserver` and automatically requests the `comments` prop once it enters the viewport:

```tsx
import { WhenVisible } from "@inertiajs/react";

export default function Show({ post, comments }: { post: Post; comments?: Comment[] }) {
    return (
        <article>
            <h1>{post.title}</h1>
            <p>{post.body}</p>

            <WhenVisible data="comments" fallback={<div>Loading comments...</div>}>
                <ul>
                    {comments?.map((comment) => (
                        <li key={comment.id}>{comment.body}</li>
                    ))}
                </ul>
            </WhenVisible>
        </article>
    );
}
```

You may pass a pixel `buffer` prop, such as `buffer={500}`, to start loading the data before the user scrolls all the way to the element.

<a name="lazy-deferred-and-other-props"></a>
### Lazy and other props

Beyond deferred props, Inertia provides prop helpers that control when each prop is evaluated and how the client updates it during partial reloads (such as `router.reload({ only: ['posts'] })` when a user changes a filter):

| Prop | Behavior |
| --- | --- |
| `inertia.Lazy(func() any { return value })` | Evaluated only when the prop is included in the response. |
| `inertia.Optional(value)` | Sent only when a partial reload explicitly requests it. |
| `inertia.Always(value)` | Included in every response, even partial reloads that didn't ask for it. |
| `inertia.Merge(value)` | Appended to the existing prop value on the client, such as in "load more" lists. |
| `inertia.Once(value)` | Resolved once and cached on the client. Chain `.until(7.days())` to expire it after a span of time, or `.FreshIf(cond)` to force a refresh conditionally. |
| `inertia.ScrollWith(func() any { return value })` | Wraps a [paginator](pagination.md#infinite-scroll) for Inertia's `<InfiniteScroll>` component (`inertia.Scroll(paginator)` wraps one you already fetched). |

You may chain `.when(condition, |prop| ..)` on any prop to apply modifiers conditionally. Any prop callback may return `error` and use `?`. Laravel handles callback errors as it does handler errors, so `panic` works inside callbacks as well.

<a name="shared-data"></a>
## Shared data

Some data belongs on every page, such as the logged-in user shown in your navigation bar. Rather than passing it from every handler, return it from `HandleInertiaRequests.Share` so every page receives it alongside its own props. Because `share` is asynchronous and returns `error`, it may query the database and use `?`. Keep shared data lean, since every Inertia response carries it.

To share the logged-in user, call [`request.user()`](authentication.md#retrieving-the-logged-in-user). Pages receive `null` for guests:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/inertia"
    "github.com/deonthomasgy/laravel-go/app/models"
)

func (h HandleInertiaRequests) Share(request *httpx.Request) (map[string]any, error) {
    user := request.User()

    return map[string]any{
        "auth": map[string]any{"user": user},
    }, nil
}
```

`share` runs on every request before your handler. If a shared prop is expensive to compute or may be modified by your handler (such as a shopping cart count stored in the session), wrap it in [`inertia.Lazy`](#lazy-deferred-and-other-props) so Inertia evaluates it when the page renders after your handler returns. Because a lazy callback can't borrow `request`, clone the `Session` handle (which shares the request's session data) and move it into the closure:

```go
func (h HandleInertiaRequests) Share(request *httpx.Request) (map[string]any, error) {
    session := request.Session()

    return map[string]any{
        "cartCount": inertia.Lazy(func() any {
            return len(session.Get("cart").([]string))
        }),
    }, nil
}
```

Because `share` reads the authenticated user before your handler runs, always redirect after logging a user in or out so the next page receives the updated user.

<a name="links-and-prefetching"></a>
## Links and prefetching

To navigate between pages without triggering a full browser reload, use Inertia's `<Link>` component in place of standard `<a>` tags:

```tsx
import { Link } from "@inertiajs/react";

export default function Navigation() {
    return (
        <nav>
            <Link href="/dashboard">Dashboard</Link>
            <Link href="/posts">Posts</Link>
            <Link href="/logout" method="post" as="button">
                Log out
            </Link>
        </nav>
    );
}
```

When a link uses a method other than `GET` (such as `POST` or `DELETE`), pass `as="button"` so Inertia renders a `<button>` element instead of an anchor tag.

<a name="prefetching"></a>
### Prefetching

To make navigation feel instantaneous, add the `prefetch` prop to any `<Link>`. By default, Inertia prefetches the destination page's data when the user hovers over the link for more than 75 milliseconds and caches the response briefly so clicking the link renders immediately:

```tsx
import { Link } from "@inertiajs/react";

<Link href="/dashboard" prefetch>
    Dashboard
</Link>
```

To prefetch a page as soon as the link mounts rather than waiting for hover, pass `prefetch="mount"`. You may also customize how long the prefetched response is cached with `cacheFor`:

```tsx
<Link href="/dashboard" prefetch="mount" cacheFor="1m">
    Dashboard
</Link>
```

Because a user might hover over a link without clicking it, you can check [`request.prefetch()`](requests.md#content-negotiation) in your Go handler to skip side effects such as incrementing a page view counter.

<a name="forms"></a>
## Forms

Inertia's `<Form>` component and `useForm` hook submit standard HTTP requests to your Laravel handlers without triggering a full browser reload. Your handler validates the input, saves the data, and returns a redirect, and Inertia updates the page (or displays validation errors) automatically.

For most forms, Inertia's `<Form>` component works like a standard HTML `<form>` while exposing `errors`, `processing`, and other state through a render prop:

```tsx
import { Form } from "@inertiajs/react";

export default function CreatePost() {
    return (
        <Form action="/posts" method="post">
            {({ errors, processing }) => (
                <>
                    <div>
                        <input type="text" name="title" placeholder="Title" />
                        {errors.title && <p>{errors.title}</p>}
                    </div>

                    <div>
                        <textarea name="body" placeholder="Write your post..." />
                        {errors.body && <p>{errors.body}</p>}
                    </div>

                    <button type="submit" disabled={processing}>
                        {processing ? "Publishing..." : "Publish"}
                    </button>
                </>
            )}
        </Form>
    );
}
```

When you need programmatic control over form state, such as modifying fields dynamically or resetting values after submission, use the `useForm` hook instead:

```tsx
import { useForm } from "@inertiajs/react";

export default function CreatePost() {
    const { data, setData, post, processing, errors } = useForm({
        title: "",
        body: "",
    });

    function submit(event: React.FormEvent) {
        event.preventDefault();
        post("/posts");
    }

    return (
        <form onSubmit={submit}>
            <div>
                <input
                    type="text"
                    value={data.title}
                    onChange={(event) => setData("title", event.target.value)}
                />
                {errors.title && <p>{errors.title}</p>}
            </div>

            <div>
                <textarea
                    value={data.body}
                    onChange={(event) => setData("body", event.target.value)}
                />
                {errors.body && <p>{errors.body}</p>}
            </div>

            <button type="submit" disabled={processing}>
                Publish
            </button>
        </form>
    );
}
```

On the server, your handler validates the submission with `Valid<T>`, saves the record, and returns a redirect:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/validation"
    "github.com/deonthomasgy/laravel-go/app/models"
)

type NewPost struct {
    Title string `validate:"required,max=255"`
    Body  string `validate:"required"`
}

func Store(request *httpx.Request) *httpx.Response {
    var input NewPost
    if err := validation.Validate(request, &input); err != nil {
        return httpx.JSONError(err)
    }

    user := request.User()
    post := models.Create(models.Post{
        User:  user,
        Title: input.Title,
        Body:  input.Body,
    })

    return httpx.Redirect().ToRoute("posts.show", post.ID)
}
```

If validation fails, Laravel redirects back automatically and populates `errors` on the page so `<Form>` and `useForm` display each field's error right away while keeping the user's input intact.

> [!NOTE]
> To learn more about file uploads, resetting fields, dirty state, and other client-side form options, check out the [Inertia forms documentation](https://inertiajs.com/docs/v3/the-basics/forms).

<a name="validation-errors"></a>
### Validation errors

Validate form submissions using [typed validation](validation.md) with `Valid<T>` or `validation.Validate(request, &input)`. When validation fails, Laravel redirects back automatically and populates the page's `errors` prop so Inertia's form helpers display each field's error.

If your handler detects an error that validation rules didn't catch, such as a name that is already taken, return it with `invalid!`, which redirects back and populates the `errors` prop automatically:

```go
import "github.com/deonthomasgy/laravel-go/framework/validation"

return validation.Invalid(map[string]string{"name": "This name is already in use."})
```

<a name="flash-data"></a>
### Flash data

After saving a form, you'll often want to show a toast or confirmation banner on the next page. Call `inertia.Flash`, which works like [session flash data](session.md#flash-data) but delivers the value in the page's `flash` field rather than its props, so the message doesn't reappear when the user navigates with their browser's back button:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/inertia"
)

func Store(request *httpx.Request) *httpx.Response {
    // Create the user...

    inertia.Flash(request, "toast", "User created!")

    return httpx.Redirect().Back()
}
```

The flashed value may be any type that serializes to JSON. To flash data onto a page you are rendering directly, chain `flash` onto `inertia.Render`:

```go
inertia.Render("Users/Index", map[string]any{"users": users}).Flash("toast", "Welcome back!")
```

If you'd like to flash a message and redirect in a single chain, take `Inertia` as a handler argument:

```go
import "github.com/deonthomasgy/laravel-go/framework/httpx"

func Update(request *httpx.Request) *httpx.Response {
    // Update the user...

    return httpx.Inertia(request).Flash("toast", "User updated!").Back()
}
```

In your React layout, read flashed values from `usePage().flash`. Inertia types flash values as `unknown` by default, so check that `toast` is a string before rendering it:

```tsx
import { usePage } from '@inertiajs/react';
import type { ReactNode } from 'react';

export default function Layout({ children }: { children: ReactNode }) {
    const { toast } = usePage().flash;

    return (
        <main>
            {typeof toast === 'string' && <div role="status">{toast}</div>}
            {children}
        </main>
    );
}
```

<a name="redirects"></a>
### Redirects

Redirect from Inertia handlers using [`Redirect`](responses.md#redirects) as usual. After a `PUT`, `PATCH`, or `DELETE` request, Laravel automatically converts `302` redirects into `303` so the browser follows the redirect with a `GET` request.

Because an Inertia XHR visit can't follow a redirect to another domain, return `inertia.Location` when redirecting to an external URL (such as a Stripe checkout page) or when you want to force a full page reload:

```go
import "github.com/deonthomasgy/laravel-go/framework/inertia"

func Billing() *inertia.LocationResponse {
    return inertia.Location("https://billing.stripe.com/p/session/test_123")
}
```

<a name="polling"></a>
## Polling

When a page needs to stay up to date on a regular interval without setting up WebSockets, use Inertia's `usePoll` hook. Pass the polling interval in milliseconds, and Inertia automatically reloads the page on that schedule and stops polling when the component unmounts:

```tsx
import { usePoll } from "@inertiajs/react";

export default function Dashboard({ stats }: { stats: Stats }) {
    usePoll(5000);

    return <div>Active users: {stats.activeUsers}</div>;
}
```

To refresh only specific props on each poll, pass partial reload options as the second argument. You may also destructure `start` and `stop` to control polling manually:

```tsx
import { usePoll } from "@inertiajs/react";

export default function Notifications({ notifications }: { notifications: Notification[] }) {
    const { start, stop } = usePoll(
        5000,
        { only: ["notifications"] },
        { autoStart: false },
    );

    return (
        <div>
            <button onClick={start}>Start polling</button>
            <button onClick={stop}>Stop polling</button>
        </div>
    );
}
```

<a name="live-props"></a>
## Live props

Some pages display values that change while the user is viewing them, such as an order's status or an unread notification count. A live prop automatically refreshes whenever the page receives a matching [broadcast event](broadcasting.md). By default, Inertia's client triggers a partial reload for that prop so it receives the latest value from your handler.

To make a prop live, pass `inertia.On(event)` to its `live` method. The prop listens on every channel that the event broadcasts on:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/inertia"
    "github.com/deonthomasgy/laravel-go/app/models"
)

// @Event
// broadcast(private = "orders.{order_id}")
type OrderUpdated struct {
    OrderID int64 `json:"order_id"`
}

func Show(request *httpx.Request) *inertia.Page {
    orderID := request.Param("order_id").Int64()

    return inertia.Render("Orders/Show", map[string]any{
        "order": inertia.Lazy(func() any { return models.OrderFind(orderID) }).
            Live(inertia.On(OrderUpdated{OrderID: orderID})),
    })
}
```

`inertia.On` only inspects the event's channel names and event name; it doesn't dispatch the event. To refresh a prop in response to multiple events, call `.live(...)` once for each event. Live props may also be `defer`, `optional`, `once`, or `always`, though `merge` props can't be live.

<a name="set-up-the-client"></a>
### Set up the client

Live props require Inertia's frontend client `3.11` or later and a transport passed to the `live` option of `createInertiaApp`. When using Reverb with React, [install and configure Echo](broadcasting.md#installing-echo), then pass the `echo()` transport in `resources/js/app.tsx`:

```js
import { createInertiaApp } from '@inertiajs/react';
import { echo } from '@inertiajs/react/echo';
import { configureEcho } from '@laravel/echo-react';

configureEcho({
    broadcaster: 'reverb',
    namespace: false,
});

createInertiaApp({
    live: echo(),
    // ...
});
```

Inertia subscribes and unsubscribes automatically as users navigate between pages. Private and presence channels require channel authorization; to learn more, check out the broadcasting guide's section on [authorizing subscriptions](broadcasting.md#authorizing-subscriptions).

To test live props locally, configure [broadcasting](broadcasting.md#configuration) to use Reverb and run `laravel reverb:start` alongside your application and queue worker. To learn more about running the local server, check out the [WebSockets guide](websockets.md).

<a name="listen-on-one-channel"></a>
### Listen on one channel

By default, a live prop listens on every channel its event broadcasts on. If `OrderUpdated` broadcasts on both `orders.42` and `orders`, the prop would refresh whenever any order changes. To listen on a single specific channel, or to subscribe without constructing an event value, use `inertia.OnChannel`:

```go
props := map[string]any{
"orders": inertia.Defer(func() any { return models.AllOrders() }).
	Live(inertia.OnChannel(broadcast.Private("orders"))),
}
```

`OnChannel` uses the event name generated by ``event:"..."``. If your event overrides `BroadcastAs` manually, use `inertia.On` with an event instance instead.

<a name="throttle-refreshes"></a>
### Throttle refreshes

By default, Inertia's client refreshes each live prop at most once per second. To change that interval for a specific prop, chain `.throttle(...)` with a duration. Events received during the interval are coalesced into a single refresh:

```go
props := map[string]any{
"orders": inertia.Defer(func() any { return models.AllOrders() }).
	Live(inertia.OnChannel(broadcast.Private("orders"))).
	Throttle(5 * time.Second),
}
```

<a name="broadcast-new-values"></a>
### Broadcast new values

By default, every open tab listening for an event sends a partial reload request back to your server, which can create a spike of traffic if a dashboard is open in thousands of browsers at once. To push updated prop values directly inside the broadcast payload instead, implement `BroadcastProps` in a [custom `Broadcast` implementation](broadcasting.md#custom-broadcasts), keyed by prop name:

```go
import (
    "fmt"
    "github.com/deonthomasgy/laravel-go/framework/broadcast"
)

type OrderUpdated struct {
    OrderID uint64 `json:"order_id"`
    Status  string `json:"status"`
}

func (e OrderUpdated) BroadcastOn() ([]broadcast.Channel, error) {
    return []broadcast.Channel{broadcast.Private(fmt.Sprintf("orders.%d", e.OrderID))}, nil
}

func (e OrderUpdated) BroadcastProps() (any, error) {
    return map[string]any{
        "order": map[string]any{"id": e.OrderID, "status": e.Status},
    }, nil
}
```

Inertia's client updates those props directly in the browser without making an extra HTTP request.

Inertia's client sends the page's socket ID on every request, so dispatching the event with `broadcast.Event(event).ToOthers()` skips refreshing the tab that triggered the change. To learn more about broadcast dispatch options, check out the broadcasting guide's section on [dispatch options](broadcasting.md#dispatch-options).

> [!WARNING]
> Every subscriber on a channel receives the exact same broadcast payload. Only broadcast prop values that every subscriber is allowed to see, and let per-user data refresh via a normal partial reload.

<a name="error-pages"></a>
## Error pages

When an error occurs or a visitor requests a missing URL, you usually want the error page to match your application's layout. Return a component name from `HandleInertiaRequests.ErrorPage` to render errors with that Inertia component:

```go
func (h HandleInertiaRequests) ErrorPage() string {
    return "Error"
}
```

Your `Error` component receives an `error` prop holding the error's `status` and `message` (matching the message shown on built-in [error pages](errors.md#error-pages)) along with your shared props. Treat shared props as optional inside `Error`, because any shared prop that fails to resolve is omitted from the error page. API requests that want JSON still receive JSON, and server failures in [debug mode](errors.md#debug-mode) still display the debug page.

On routes that run `HandleInertiaRequests`, this component replaces HTML [error views](errors.md#error-pages). Because an unmatched URL doesn't run route middleware, new applications end `internal/routes/web.go` with `router.Fallback(func(r *httpx.Request) *httpx.Response { return httpx.Abort(404) })` so `404` pages render through your Inertia `Error` component as well.

<a name="rendering-an-error-as-a-page"></a>
### Rendering an error as a page

To render a specific error type with a dedicated Inertia page, such as a declined-card page with a link to update billing details, register an error [renderer](errors.md#rendering-errors) in `cmd/api/main.go` and render the page through `request.inertia()`:

```go
type CardDeclined struct {
	Code string
}

func (e CardDeclined) Error() string { return "Your card was declined." }

func Configure() {
	foundation.Configure().WithErrors(func(handler *errors.Handler, app *foundation.Application) {
		handler.Status(402, func(err *CardDeclined, r *httpx.Request, status int) *httpx.Response {
			if r.WantsJSON() {
				return httpx.JSON(status, map[string]any{
					"message": err.Error(),
					"code":    err.Code,
				})
			}

			return inertia.Render(r, "Billing/CardDeclined", inertia.Props{"code": err.Code}).
				ToResponse(status)
		})
	})
}
```

`request.inertia()` returns `nil` on routes that don't run `HandleInertiaRequests`, so `?` falls back to Laravel's default error rendering on those routes.

<a name="expired-pages"></a>
### Expired pages

A request that fails [CSRF protection](csrf.md#how-laravel-protects-your-application) receives a `419 Page Expired` response. Modern browsers on HTTPS pass origin verification, but on plain HTTP or older browsers a user whose session expired while a form was open gets a `419`. Because CSRF protection runs before `HandleInertiaRequests`, Laravel renders the built-in `419` page and Inertia's client displays it in a modal over the form.

For a smoother experience, redirect the user back to their form with a notice by registering a [responder](errors.md#adjusting-every-error-response) in `cmd/api/main.go`:

```go
app.WithErrors(func(handler *errors.Handler) {
    handler.Respond(func(response *httpx.Response, err error, request *httpx.Request) *httpx.Response {
        if response.Status() == 419 && request.Header("X-Inertia") != "" {
            return httpx.Redirect().Back().
                Status(303).
                With("status", "The page expired. Please try again.")
        }

        return response
    })
})
```

Keep both the `X-Inertia` header check and the `303` status code:

- Checking `X-Inertia` limits the redirect to Inertia visits so JSON clients still receive a `419` JSON response and cross-site form submissions still receive an error page.
- Returning `303` instructs the browser to follow the redirect with a `GET` request. Because `HandleInertiaRequests` hasn't run yet, Laravel hasn't converted `302` to `303` for `PUT`, `PATCH`, or `DELETE` requests, and a `302` would repeat the original request method.

Because `HandleInertiaRequests` hasn't run yet, use `Redirect().With` to store the notice as [session flash data](session.md#flash-data). To display the notice, read `status` from the session in `HandleInertiaRequests.Share`. The destination page receives the notice as `props.status`, not in its `flash` field:

```go
func (h HandleInertiaRequests) Share(request *httpx.Request) (map[string]any, error) {
    return map[string]any{
        "status": request.Session().Get("status"),
    }, nil
}
```

<a name="history-encryption"></a>
## History encryption

Inertia caches each page's props in the browser's history state so the back button can restore previous pages instantly without a server request. After a user logs out, however, someone pressing the back button could still see private pages from their session. To prevent this, enable history encryption in `HandleInertiaRequests.Configure`:

```go
func (h HandleInertiaRequests) Configure(config *inertia.Config) {
    config.EncryptHistory(true)
}
```

Then call `inertia.ClearHistory(request)` when the user [logs out](authentication.md#logging-out). Inertia discards its encryption key so the browser's back button can no longer decrypt previously visited pages.

If you only want to encrypt specific pages, leave `configure` unchanged and chain `.EncryptHistory(true)` onto `inertia.Render`:

```go
inertia.Render("Billing/Invoices", map[string]any{"invoices": invoices}).EncryptHistory(true)
```

History encryption relies on the browser's Web Crypto API, which is available only over HTTPS and on `localhost`.

<a name="asset-versioning"></a>
## Asset versioning

When you deploy new frontend assets, users with your application already open are still running older JavaScript. Inertia detects a version mismatch on their next visit and performs a full page reload so they pick up the new assets automatically.

By default, Laravel computes the asset version by hashing your Vite build manifest. If you'd like to supply your own asset version, override `version` on `HandleInertiaRequests`:

```go
func (h HandleInertiaRequests) Version() string {
    return os.Getenv("APP_VERSION")
}
```

<a name="server-side-rendering"></a>
## Server-side rendering

Without server-side rendering, a visitor's initial page load receives an empty root container until the browser downloads and executes your JavaScript bundle. Server-side rendering (SSR) renders that initial HTML on the server so browsers and search engines receive the complete markup immediately.

SSR is disabled by default. Enable it in `.env`:

```ini
INERTIA_SSR=true
```

During local development, Vite renders your pages on demand. In production, build the SSR bundle with `npm run build:ssr` and run the SSR server alongside your Laravel binary with `node bootstrap/ssr/app.js`. Make sure the bundle exists before starting your application, because outside debug mode Laravel checks for it only once on startup.

If the SSR server is unreachable or a page fails to render, Laravel falls back to normal client-side rendering automatically.

> [!NOTE]
> If you deploy to [Laravel Cloud](https://laravel.com/cloud), Cloud can build and run your Inertia SSR server for you automatically with no extra server management.

<a name="testing-pages"></a>
## Testing pages

In your [HTTP tests](testing.md), call `AssertInertia()` on a test response to assert against the rendered page component and props:

```go
import "github.com/deonthomasgy/laravel-go/framework/testing"

func TestUserPage(t *testing.T, app *foundation.Application) {
    testing.Get(app, "/users/1").
        AssertInertia().
        Component("Users/Show").
        Has("user").
        Equals("user.name", "Taylor").
        Missing("user.password")
}
```

Prop paths support "dot" notation, such as `user.name` or `users.0.name`. Calling `component(...)` also verifies that a matching page file exists in `resources/js/pages`, so a misspelled component name fails the test.

| Assertion | Asserts |
| --- | --- |
| `component(name)`, `url(url)`, `version(version)` | The page's component, URL, or asset version. |
| `has(path)`, `missing(path)` | That a prop exists, or doesn't. |
| `HasAny([]string{"value"})` | That at least one of the listed props exists. |
| `equals(path, value)` | A prop's value (objects match regardless of key order). |
| `satisfies(path, \|value: T\| ..)` | That a prop deserializes as `T` and satisfies the closure, such as `\|views: u64\| views > 10`. |
| `contains(path, item)` | That a list item or object value equals `item` in full. For partial checks, use `satisfies`. |
| `HasCount(path, count)`, `HasCountIn(path, 1, 3)` | How many items a list or object prop contains. |
| `deferred(group, &[..])` | The props deferred in a group. |
| `flash(path, value)`, `HasFlash(path)`, `MissingFlash(path)` | The page's flash data. |
| `scope(path, ..)`, `first(path, ..)`, `each(path, ..)` | Props inside a nested object or list item, as [Scoping assertions](#scoping-assertions) shows below. |

<a name="scoping-assertions"></a>
### Scoping assertions

To assert on a nested object, scope into it with `scope`. Paths inside the closure are relative to the scoped prop. Use `first` to scope into the first item of a list, and `each` to assert on every item in a list:

```go
testing.Get(app, "/posts").
    AssertInertia().
    HasCount("posts", 2).
    First("posts", func(post *testing.Assert) {
        post.Equals("title", "Hello").
            Satisfies("views", func(views uint64) bool { return views > 10 }).
            Scope("author", func(author *testing.Assert) { author.Equals("name", "Taylor") })
    }).
    Each("posts", func(post *testing.Assert) { post.Has("id").Missing("author.email") })
```

A scoped closure fails if any prop inside the scoped object goes unasserted, catching unexpected props that slip onto a page. Call `etc()` at the end of a scope when you want to allow remaining props without asserting on each of them.

<a name="testing-partial-reloads"></a>
### Testing partial reloads

To test how a page behaves during a [partial reload](#lazy-deferred-and-other-props), reload the asserted page directly. `ReloadOnly` requests only the specified props (matching `router.reload({ only: [..] })`), `ReloadExcept` requests every prop except the listed ones, and `reload` reloads the entire page. Each reload reuses the original request's headers, cookies, and authenticated user:

```go
page := testing.Get(app, "/posts/1").AssertInertia()

page.Missing("reviews")

page.ReloadOnly([]string{"reviews"}).HasCount("reviews", 3)

page.ReloadExcept([]string{"reviews"}).Has("post").Missing("reviews")
```

To simulate the browser fetching [deferred props](#deferred-props) after the initial render, call `LoadDeferredProps`, or call `LoadDeferredGroups` to load only specific deferred groups:

```go
page := testing.Get(app, "/dashboard").AssertInertia()

page.Missing("stats").Deferred("default", []string{"stats"})

page.LoadDeferredProps().Has("stats.visits")

page.LoadDeferredGroups([]string{"sidebar"}).Has("teams")
```
