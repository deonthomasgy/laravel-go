> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Head Metadata

- [Introduction](#introduction)
- [Rendering the head](#rendering-the-head)
    - [In views](#in-views)
    - [In Inertia pages](#in-inertia-pages)
- [Setting defaults](#setting-defaults)
    - [Titles](#titles)
    - [Error pages](#error-pages)
- [Metadata for routes](#metadata-for-routes)
- [Metadata for a page](#metadata-for-a-page)
    - [How layers combine](#how-layers-combine)
- [Open Graph and Twitter](#open-graph-and-twitter)
- [Icons, hints, and other tags](#icons-hints-and-other-tags)
- [Structured data](#structured-data)
- [Testing the head](#testing-the-head)

<a name="introduction"></a>
## Introduction

When someone discovers one of your products in a search result or shares a link in a chat, the title, description, and preview image come from the document's `<head>`. Because search crawlers and link previews read the initial HTML response before any JavaScript executes, those tags need to be rendered on the server. `head` builds document head metadata on the server for both [views](views.md) and [Inertia](inertia.md) pages.

You describe metadata with a `Head` value. Your application sets global defaults, routes may add static metadata, and handlers merge request-specific metadata before returning a response. For example, this handler sets a product's title and description from its model fields:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/head"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/view"
    "github.com/deonthomasgy/laravel-go/app/models"
)

func Show(r *httpx.Request, product models.Product) *httpx.Response {
    head.Merge(r.Context(), head.New().Title(product.Name).Description(product.Summary))

    return view.Render(r, "products.show", map[string]any{"product": product})
}
```

<a name="rendering-the-head"></a>
## Rendering the head

New applications already render head metadata in Inertia's root view. If you create a layout for server-rendered views, include the head helper there as well.

<a name="in-views"></a>
### In views

Call `head()` inside your layout's `<head>`, right after static tags such as `charset` and `viewport`:

```html
<!-- resources/views/layouts/app.html -->

<head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    {{ head() }}
</head>
```

Because the head renders alongside the view, call `head.Merge` before your handler returns. Load your stylesheets and scripts after `&#123;&#123; head() &#125;&#125;` with [`vite(..)`](templates.md#assets-with-vite).

<a name="in-inertia-pages"></a>
### In Inertia pages

Inertia's [root view](inertia.md#the-root-view) renders the head with `&#123;&#123; head() &#125;&#125;` instead of `head()`. Laravel also includes the page's tags in a `head` prop so Inertia's client updates the document head as users navigate between pages. New applications enable this with the `serverHead` option in `resources/js/app.tsx`:

```ts
createInertiaApp({
    serverHead: true,
    // ...
});
```

Leave out Inertia's client-side `title` callback, because Laravel already applies your [title template](#titles) on the server. Set titles, descriptions, and social tags with `head.Merge`, and reserve Inertia's `<Head>` component for tags the server doesn't render (if both set `<title>`, the client overwrites the title after hydration while crawlers still see the server's title).

A [partial reload](inertia.md#lazy-deferred-and-other-props), such as `router.reload({ only: ['reviews'] })`, omits the `head` prop so the page keeps its existing head tags while refreshing other props.

<a name="setting-defaults"></a>
## Setting defaults

Out of the box, Laravel appends your application's name to every page title, such as `About · Laravel`. Most applications also want a default description, canonical URL, and social tags on every page. Configure defaults inside `WithHead` in `app.go`:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/foundation"
    "github.com/deonthomasgy/laravel-go/framework/config"
    "github.com/deonthomasgy/laravel-go/framework/head"
)

foundation.New(func(app *foundation.Application, config *config.Config) {
    app.WithHead(func(h *head.Manager) {
        h.Defaults(
            head.New().
                Description("Build something great.").
                Canonical().
                OgType(head.OgWebsite).
                OgSiteName(config.App.Name).
                TwitterCard(head.TwitterSummaryLargeImage),
        )
    })
})
```

`canonical()` outputs a `<link rel="canonical">` tag for the current URL without its query string, so `/products?utm_source=news` and `/products` share one canonical URL. To preserve specific query parameters such as pagination, use `CanonicalWithQuery([]string{"page"})`. To point at a different URL altogether, use `CanonicalURL("/products/1")`.

<a name="titles"></a>
### Titles

Page titles are formatted through a title template where `%s` is replaced by the page's title. By default, the template is `%s · {app name}`, so `title("About")` renders `About · Laravel`. Pages without a title render your application's name alone, and a `title(...)` set in global defaults renders as written without the template.

To customize the template globally or for a route group (such as an admin area), call `TitleTemplate`. To bypass the template on a single page, use `ExactTitle`:

```go
head.New().TitleTemplate("%s | Laravel News")

head.New().ExactTitle("Laravel | The Go Web Framework")
```

<a name="error-pages"></a>
### Error pages

By default, every error page uses its HTTP status reason as its title, such as `Not Found · Laravel`. Since search engines shouldn't index error pages (and a `404` page benefits from a clearer description), configure error metadata inside `WithHead` using `errors` for all error pages and `error` for a specific status code:

```go
foundation.New(func(app *foundation.Application, config *config.Config) {
    app.WithHead(func(h *head.Manager) {
        h.Errors(head.New().Robots(head.NoIndex, head.Follow))

        h.Error(
            404,
            head.New().Description("The page you are looking for could not be found."),
        )
    })
})
```

Error metadata overrides any route or handler metadata and applies to [error views](errors.md#error-pages), the [Inertia error page](inertia.md#error-pages), and custom [renderers](errors.md#rendering-errors). Error pages omit the canonical link unless your error metadata sets one explicitly.

<a name="metadata-for-routes"></a>
## Metadata for routes

When a page's metadata is static, such as a contact page's title or a `robots` rule for an entire admin area, attach a `Head` directly to a route, route group, or resource route with `WithHead`:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/routing"
    "github.com/deonthomasgy/laravel-go/framework/head"
    "github.com/deonthomasgy/laravel-go/framework/view"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
)

func RegisterRoutes(router routing.Router) {
    router.Get("/contact", func(r *httpx.Request) *httpx.Response {
        return view.Render(r, "contact", nil)
    }).WithHead(head.New().Title("Contact Us").Description("Get in touch."))

    router.WithHead(head.New().Robots(head.None)).
        Prefix("/admin").
        Group(func(router routing.Router) {
            router.Get("/dashboard", admin.Dashboard).
                WithHead(head.New().Title("Dashboard"))
        })
}
```

When nested groups or a route set the same tag, Laravel uses the most specific value: the route's metadata overrides its group's, and an inner group's metadata overrides an outer group's.

<a name="metadata-for-a-page"></a>
## Metadata for a page

Most metadata depends on the current request, such as the name and photo of a specific product. Call `head.Merge` in a handler or middleware before the response renders. You may call `head.Merge` multiple times during a request, and later calls override earlier ones.

For example, this handler sets a product's Open Graph image from its `ImageURL` and `ImageAlt` columns, and hides unpublished drafts from search engines:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/head"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/view"
    "github.com/deonthomasgy/laravel-go/app/models"
)

func Show(r *httpx.Request, product models.Product) *httpx.Response {
    head.Merge(
        r.Context(),
        head.New().
            Title(product.Name).
            OgType(head.OgWebsite).
            OgImage(
                head.NewOgImage(product.ImageURL).
                    Alt(product.ImageAlt).
                    Size(1200, 630),
            ),
    )

    if product.PublishedAt == nil {
        head.Merge(r.Context(), head.New().HiddenFromRobots())
    }

    return view.Render(r, "products.show", map[string]any{"product": product})
}
```

Because `head.Merge` accepts anything that implements `Into<Head>`, you may implement `From<&Product> for Head` next to your model and pass a reference to the model directly in your handler:

```go
func HeadFromProduct(product *models.Product) *head.Head {
    return head.New().Title(product.Name).Description(product.Summary)
}
```

```go
func Show(r *httpx.Request, product models.Product) *httpx.Response {
    head.Merge(r.Context(), HeadFromProduct(&product))

    return view.Render(r, "products.show", map[string]any{"product": product})
}
```

<a name="how-layers-combine"></a>
### How layers combine

Laravel merges metadata from five layers, from lowest priority to highest:

1. Your application's name, used as the fallback title.
2. Global defaults registered with `head.defaults(...)` in `app.go`.
3. Metadata attached to route groups, followed by metadata attached directly to the route.
4. Each `head.Merge(other)` call made during the request, in the order called.
5. On error responses, the HTTP status reason as the title, followed by `head.errors(...)` and `head.error(status, ...)`.

For single-value tags such as `title` or `description`, the highest layer takes precedence while lower layers retain their other tags (so a route's description stays intact when a handler only sets the title). Repeatable tags such as alternate languages are combined unless a higher layer defines the same entry again. A page's Open Graph images, videos, or audio files replace those from the global defaults so a product's photo isn't rendered alongside your site's default social image.

<a name="open-graph-and-twitter"></a>
## Open Graph and Twitter

When someone shares a link on social media or in a chat app, link previews read the page's Open Graph and Twitter Card tags. With the [global defaults configured earlier](#setting-defaults), calling `head.Merge` in the `/products/1` handler:

```go
head.Merge(
    r.Context(),
    head.New().
        Title("Trail Running Shoes").
        Description("Lightweight waterproof shoes built for mountain trails.").
        OgImage(head.NewOgImage("/images/shoes.jpg").Alt("Trail Running Shoes")),
)
```

produces the following tags in the document's `<head>`:

```html
<title>Trail Running Shoes · Laravel</title>
<meta name="description" content="Lightweight waterproof shoes built for mountain trails.">
<link rel="canonical" href="https://example.com/products/1">
<meta property="og:type" content="website">
<meta property="og:site_name" content="Laravel">
<meta property="og:title" content="Trail Running Shoes · Laravel">
<meta property="og:description" content="Lightweight waterproof shoes built for mountain trails.">
<meta property="og:image" content="https://example.com/images/shoes.jpg">
<meta property="og:image:alt" content="Trail Running Shoes">
<meta name="twitter:card" content="summary_large_image">
<meta name="twitter:title" content="Trail Running Shoes · Laravel">
<meta name="twitter:description" content="Lightweight waterproof shoes built for mountain trails.">
<meta name="twitter:image" content="https://example.com/images/shoes.jpg">
<meta name="twitter:image:alt" content="Trail Running Shoes">
```

Once a page has any Open Graph tag, `og:title` and `og:description` fall back to the page's title and description automatically. Similarly, once a page has a Twitter tag (such as the default card), Twitter tags fall back to the Open Graph values. Any value you set explicitly with `OgTitle`, `OgDescription`, `TwitterTitle`, `TwitterDescription`, or `TwitterImage` always takes precedence over these fallbacks.

Relative image paths such as `/images/shoes.jpg` are automatically expanded to absolute URLs, since social crawlers require full URLs.

<a name="icons-hints-and-other-tags"></a>
## Icons, hints, and other tags

Browsers also read `<head>` for favicons, theme colors, resource preloads, and RSS or Atom feeds. Most applications configure these once in `head.defaults(...)` inside `WithHead`:

```go
h.Defaults(
    head.New().
        ThemeColor("#ffffff").
        ThemeColorFor(head.MediaDark, "#111827").
        Icon(head.NewIcon("/favicon.svg").Mime(head.ImageSvg)).
        AppleTouchIcon(head.NewIcon("/apple-touch-icon.png").Sizes("180x180")).
        Manifest("/site.webmanifest").
        Preconnect("https://fonts.bunny.net").
        Preload("/fonts/inter.woff2", head.PreloadFont).
        Alternate("fr", "https://example.com/fr/about").
        Feed(head.NewAtomFeed("/feed.atom").Title("Laravel Atom")).
        Meta("format-detection", "telephone=no").
        Link(
            head.NewLink("search", "/opensearch.xml").
                Attr("type", "application/opensearchdescription+xml"),
        ),
)
```

For any tag without a dedicated helper method, use `meta` or `link` as shown in the last two lines.

On paginated pages, pass your paginator to `paginated`. It keeps the paginator's page parameter (such as `page` or `cursor`) in the canonical URL and emits `<link rel="prev">` and `<link rel="next">` tags when neighboring pages exist:

```go
func Index(r *httpx.Request) *httpx.Response {
    products, err := models.Product().Query().OrderBy("id").Paginate(r, 15)
    if err != nil {
        return httpx.JSONError(err, 500)
    }

    head.Merge(r.Context(), head.New().Paginated(products))

    return view.Render(r, "products.index", map[string]any{"products": products})
}
```

If you build pagination links by hand instead of using a paginator, set `CanonicalWithQuery([]string{"page"})`, `PrevPage`, and `NextPage` directly.

<a name="structured-data"></a>
## Structured data

Search engines read JSON-LD structured data to display rich results, such as a product's price and stock status next to its search listing. Call `schema` on a `Head` to emit JSON-LD scripts. The `head/schema` module includes builders for `Article`, `BlogPosting`, `Product`, `Offer`, `Brand`, `Breadcrumbs`, `Faq`, `Organization`, `Person`, `WebPage`, and `WebSite`:

```go
head.Merge(
    r.Context(),
    head.New().
        Schema(
            head.NewProductSchema().Name("Running shoes").Offers(
                head.NewOfferSchema().
                    Price(49.99).
                    Currency("USD").
                    Availability(head.InStock),
            ),
        ).
        Schema(
            head.NewBreadcrumbsSchema().
                Item("Home", "https://example.com").
                Item("Shop", "https://example.com/shop"),
        ),
)
```

For any other schema.org type, build it dynamically with `Thing`, such as `head.NewSchema("Recipe").Set("name", "Pancakes")`. If you reuse a custom schema type across your application, implement `Schema` for a `json.Marshaler` struct:

```go
type JobPosting struct {
    Title string `json:"title"`
}

func (j JobPosting) SchemaType() string {
    return "JobPosting"
}
```

Omit empty fields rather than passing empty strings or `nil`. In [debug mode](configuration.md#debug-mode), a schema containing an empty value fails to render and reports the offending field path; in production, Laravel logs a warning and omits the schema.

<a name="testing-the-head"></a>
## Testing the head

In your [HTTP tests](testing.md#making-requests), call `AssertHead()` on a response to inspect either the `<head>` of an HTML view or the `head` prop of an Inertia page with the same assertions:

```go
func TestProductPagesHaveSocialTags(t *testing.T, app *foundation.Application) {
    app.Test().Get("/products/1").
        AssertHead().
        Title("Trail Running Shoes · Laravel").
        Meta("og:title", "Trail Running Shoes · Laravel").
        Link("canonical", "http://localhost/products/1").
        Schema("Product").
        Missing("robots")
}
```

| Assertion | What it checks |
| --- | --- |
| `title(text)` | That the head contains a single `<title>` with the given text. |
| `meta(name, content)` | That a `<meta>` tag with the given `name` or `property` has the expected content. |
| `link(rel, href)` | That a `<link>` tag has the given `rel` and URL. |
| `schema(type)` | That a JSON-LD schema has the given `@type`, such as `Product`. |
| `has(key)`, `missing(key)` | That a tag matching the key exists or is absent (such as `robots`, `og:title`, or `canonical`). |

To verify that a [partial reload](inertia.md#testing-partial-reloads) omits the `head` prop, reload the page and assert `missing("head")`:

```go
func TestReviewsReloadWithoutTheHead(t *testing.T, app *foundation.Application) {
    app.Test().Get("/products/1").
        AssertInertia().
        ReloadOnly([]string{"reviews"}).
        Missing("head")
}
```
