> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Database: Pagination

- [Introduction](#introduction)
- [Basic usage](#basic-usage)
    - [Paginating query results](#paginating-query-results)
    - [Paginating models](#paginating-models)
    - [Cursor pagination](#cursor-pagination)
    - [Paginator methods](#paginator-methods)
    - [Customizing pagination URLs](#customizing-pagination-urls)
    - [Multiple paginators per page](#multiple-paginators-per-page)
    - [Fetching a specific page](#fetching-a-specific-page)
    - [Manually creating a paginator](#manually-creating-a-paginator)
- [Displaying pagination results](#displaying-pagination-results)
    - [Converting results to JSON](#converting-results-to-json)
    - [Rendering links in views](#rendering-links-in-views)
    - [Rendering links with Inertia](#rendering-links-with-inertia)
    - [Infinite scroll](#infinite-scroll)

<a name="introduction"></a>
## Introduction

Returning an entire database table in a single response quickly becomes impractical as your application grows. Laravel's paginator integrates directly with the [query builder](queries.md) and [models](models.md) with no extra setup. It reads the current page from the request's `page` query parameter, fetches only the rows for that page, and builds the links to the surrounding pages. You may return a paginator directly from an API handler, pass it to an Inertia page, or render its links inside a view.

<a name="basic-usage"></a>
## Basic usage

<a name="paginating-query-results"></a>
### Paginating query results

To paginate a query, call `paginate` with the number of items you want per page. Laravel calculates the limit and offset from the request's `page` query parameter. Always include an explicit `OrderBy` clause so rows stay on consistent pages across requests. For example, this handler returns 15 subscribers per page as JSON:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/db"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
)

type Subscriber struct {
    ID    int64  `db:"id" json:"id"`
    Email string `db:"email" json:"email"`
}

func Index(r *httpx.Request) *httpx.Response {
    subscribers, err := db.Table("subscribers").
        OrderBy("email").
        Paginate(r.Context(), 15)
    if err != nil {
        return httpx.JSONError(err, 500)
    }

    return httpx.JSON(subscribers)
}
```

In addition to returning a `Paginator` as JSON or passing it to a view, you may inspect the paginator directly in Go to access the current page's records, totals, and navigation URLs (check out [Paginator methods](#paginator-methods) for the full list):

```go
subscribers, _ := db.Table("subscribers").OrderBy("email").Paginate(r.Context(), 15)

for _, subscriber := range subscribers.Items() {
    fmt.Println(subscriber.Email)
}

page := subscribers.CurrentPage()
total := subscribers.Total()
nextURL := subscribers.NextPageURL()
```

Because `paginate` computes total page counts, it executes a second query to count all matching rows. If your UI only needs "Previous" and "Next" links, use `SimplePaginate` instead. It skips the count query on large tables and returns a `SimplePaginator`:

```go
subscribers, err := db.Table("subscribers").
    OrderBy("id").
    SimplePaginate(r.Context(), 15)
```

<a name="paginating-models"></a>
### Paginating models

You may also paginate model queries directly without specifying a row type, because the query is already typed to the model:

```go
import (
    "time"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
)

type Post struct {
    ID        int64     `db:"id"`
    Title     string    `db:"title"`
    Published bool      `db:"published"`
    CreatedAt time.Time `db:"created_at"`
}

func Index(r *httpx.Request) *httpx.Response {
    posts, err := PostQuery().
        Where("published", true).
        OrderByDesc("created_at").
        Paginate(r.Context(), 15)
    if err != nil {
        return httpx.JSONError(err, 500)
    }

    return httpx.JSON(posts)
}
```

Paginated model queries eager-load any relationships passed to [`with`](model-relationships.md), like `get`. If you want to transform each model before returning the paginator, such as into a smaller response struct, call `map`:

```go
import "context"

func Example(ctx context.Context) any {
type PostSummary struct {
    ID    int64  `json:"id"`
    Title string `json:"title"`
}

posts, _ := PostQuery().
    OrderByDesc("id").
    Paginate(r.Context(), 15)

summaryPaginator := posts.Map(func(post Post) PostSummary {
    return PostSummary{ID: post.ID, Title: post.Title}
})

return nil
}
```

<a name="cursor-pagination"></a>
### Cursor pagination

Offset-based pagination (`paginate` and `SimplePaginate`) skips rows with a SQL `OFFSET` clause. On deep pages, the database still has to scan and discard every skipped row, and if new records are inserted while a user is paging through results, rows shift downward and may appear twice across adjacent pages.

`CursorPaginate` avoids both issues by encoding the ordered column values of the last row into an opaque `cursor` query parameter so the next request resumes directly after that row. It returns a `CursorPaginator`:

```go
posts, err := PostQuery().
    OrderByDesc("created_at").
    OrderByDesc("id").
    CursorPaginate(r.Context(), 15)
```

For example, on page 500, `paginate` forces the database to scan and discard 7,485 rows:

```sql
SELECT * FROM posts ORDER BY created_at DESC, id DESC LIMIT 15 OFFSET 7485
```

By contrast, `CursorPaginate` queries directly for rows after the previous page's cursor, taking advantage of an index on the ordered columns. It fetches one extra row to determine whether another page exists:

```sql
SELECT * FROM posts
WHERE created_at < ? OR (created_at = ? AND id < ?)
ORDER BY created_at DESC, id DESC
LIMIT 16
```

We recommend cursor pagination for feeds, infinite scroll, and large tables. Because cursor pagination only provides previous and next links, use `paginate` when your UI requires numbered page links.

Order by a combination of columns that uniquely identifies every row, such as a timestamp followed by the primary key. Model queries without an `OrderBy` default to ordering by their primary key. Ordered columns must be non-nullable, and `db.Table` queries must select them so the paginator can construct the cursor from the final row.

<a name="paginator-methods"></a>
### Paginator methods

Every paginator (`Paginator`, `SimplePaginator`, and `CursorPaginator`) provides these methods:

| Method | Description |
| --- | --- |
| `items()`, `Items()` | Returns a slice (`&[T]`) or owned `[]T` of the items on the current page. |
| `PerPage()` | Returns the number of items per page. |
| `HasMorePages()` | Returns whether another page follows the current page. |
| `PreviousPageURL()`, `NextPageURL()` | Returns the URL for the previous or next page, or `nil` at either end. |
| `map(f)` | Transforms each item on the current page using the closure `f`. |
| `WithQueryString()`, `appends(query)`, `WithPath(path)` | Customizes the generated pagination URLs. |

Offset-based paginators (`Paginator` and `SimplePaginator`) also provide:

| Method | Description |
| --- | --- |
| `CurrentPage()` | Returns the current 1-based page number. |
| `url(page)` | Generates the URL for a given page number. |

`Paginator` (returned by `paginate`) adds methods based on the total row count:

| Method | Description |
| --- | --- |
| `total()` | Returns the total number of matching rows across all pages. |
| `LastPage()` | Returns the page number of the final page. |
| `OnEachSide(count)` | Sets how many page links appear on each side of the current page in `links`. |

`CursorPaginator` (returned by `CursorPaginate`) adds cursor helpers:

| Method | Description |
| --- | --- |
| `PreviousCursor()`, `NextCursor()` | Returns the encoded cursor for the previous or next page, or `nil` at either end. |
| `OnFirstPage()` | Returns whether the current page is the first page. |

<a name="customizing-pagination-urls"></a>
### Customizing pagination URLs

By default, pagination URLs inherit the current request path and append only the `page` parameter, such as `https://example.com/users?page=2`. Other query parameters are omitted, so navigating to page 2 drops active search or sort filters. Call `WithQueryString` to preserve the entire query string:

```go
users, _ := UserQuery().OrderBy("name").Paginate(r.Context(), 15)
users.WithQueryString()
```

To preserve only specific parameters, pass them to `appends`. It accepts key-value pairs such as `[("view", "grid")]` or a serializable struct such as your query filters, omitting `nil` fields. Using [`struct tags`](requests.md#query-string-input) ensures an invalid bookmark parameter such as `?sort=bogus` is ignored instead of failing the page:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/inertia"
)

type Filters struct {
    Search string `query:"search" validate:"max=100"`
    Sort   string `query:"sort" validate:"oneof=name newest"`
}

func Index(r *httpx.Request) *httpx.Response {
    var filters Filters
    r.BindQuery(&filters)

    query := UserQuery()
    if filters.Search != "" {
        query.Where("name", "like", "%"+filters.Search+"%")
    }

    users, _ := query.OrderBy("name").
        Paginate(r.Context(), 15)

    users.Appends(filters)

    return inertia.Render(r, "Users/Index", inertia.Props{
        "users": users,
    })
}
```

To build page URLs from another path, such as `https://example.com/admin/users?page=2`, call `WithPath`:

```go
users, _ := UserQuery().OrderBy("name").Paginate(r.Context(), 15)
users.WithPath("/admin/users")
```

<a name="multiple-paginators-per-page"></a>
### Multiple paginators per page

When rendering multiple paginated lists on the same page, assign each one a distinct query parameter with `PageName`, or `CursorName` for cursor pagination, and call `WithQueryString` so paginating one list preserves the other's position:

```go
users, _ := UserQuery().
    OrderBy("name").
    PageName("users").
    Paginate(r.Context(), 15)
users.WithQueryString()

posts, _ := PostQuery().
    OrderByDesc("id").
    PageName("posts").
    Paginate(r.Context(), 15)
posts.WithQueryString()
```

<a name="fetching-a-specific-page"></a>
### Fetching a specific page

By default, paginators read the page number or cursor from the request's query string. When the page comes from somewhere else, such as a JSON request body, pass it explicitly with `page` (or `cursor` for cursor pagination). Both accept an `*T`, falling back to the request query string when given `nil`:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/pagination"
)

type Search struct {
    Page int `json:"page"`
}

func SearchUsers(r *httpx.Request) *httpx.Response {
    var input Search
    r.BindJSON(&input)

    users, _ := UserQuery().OrderBy("id").Page(input.Page).Paginate(r.Context(), 15)

    return httpx.JSON(users)
}
```

<a name="manually-creating-a-paginator"></a>
### Manually creating a paginator

Sometimes items come from a source outside the query builder, such as raw SQL or an external API. Fetch one page of items yourself, then construct a `Paginator` from the page's items, total count, page size, and current page. `pagination.CurrentPage` reads the current page number from the request query string:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/db"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/pagination"
)

func Index(r *httpx.Request) *httpx.Response {
    page := pagination.CurrentPage(r)
    perPage := 15
    offset := (page - 1) * perPage

    var subscribers []Subscriber
    err := db.Select(r.Context(), &subscribers,
        "SELECT id, email FROM subscribers ORDER BY id LIMIT ? OFFSET ?",
        perPage, offset)
    if err != nil {
        return httpx.JSONError(err, 500)
    }

    var total int64
    db.Get(r.Context(), &total, "SELECT COUNT(*) FROM subscribers")

    return httpx.JSON(pagination.New(subscribers, total, perPage, page))
}
```

<a name="displaying-pagination-results"></a>
## Displaying pagination results

<a name="converting-results-to-json"></a>
### Converting results to JSON

Paginators implement `json.Marshaler`, encoding items under `data` alongside pagination metadata and URLs. Return a paginator directly with `Json`; page 2 of `paginate(15)` serializes as follows:

```json
{
    "current_page": 2,
    "data": [{ "id": 16, "name": "Taylor" }],
    "first_page_url": "https://example.com/users?page=1",
    "from": 16,
    "last_page": 3,
    "last_page_url": "https://example.com/users?page=3",
    "links": [
        { "url": "https://example.com/users?page=1", "label": "&laquo; Previous", "page": 1, "active": false },
        { "url": "https://example.com/users?page=1", "label": "1", "page": 1, "active": false },
        { "url": "https://example.com/users?page=2", "label": "2", "page": 2, "active": true },
        { "url": "https://example.com/users?page=3", "label": "3", "page": 3, "active": false },
        { "url": "https://example.com/users?page=3", "label": "Next &raquo;", "page": 3, "active": false }
    ],
    "next_page_url": "https://example.com/users?page=3",
    "path": "https://example.com/users",
    "per_page": 15,
    "prev_page_url": "https://example.com/users?page=1",
    "to": 30,
    "total": 45
}
```

When there are many pages, `links` includes the first two pages, three pages on each side of the current page, and the last two pages, inserting `{ "url": null, "label": "...", "active": false }` entries for any omitted gaps. Call `OnEachSide` on the paginator to adjust how many pages appear on each side of the current page:

```go
users, _ := UserQuery().
    OrderBy("name").
    Paginate(r.Context(), 15)
users.OnEachSide(1)
```

For example, on page 10 of 20 with `OnEachSide(1)`, the `links` array produces entries for `1`, `2`, `...`, `9`, `10`, `11`, `...`, `19`, and `20`:

```json
[
    { "url": "https://example.com/users?page=9", "label": "&laquo; Previous", "page": 9, "active": false },
    { "url": "https://example.com/users?page=1", "label": "1", "page": 1, "active": false },
    { "url": "https://example.com/users?page=2", "label": "2", "page": 2, "active": false },
    { "url": null, "label": "...", "active": false },
    { "url": "https://example.com/users?page=9", "label": "9", "page": 9, "active": false },
    { "url": "https://example.com/users?page=10", "label": "10", "page": 10, "active": true },
    { "url": "https://example.com/users?page=11", "label": "11", "page": 11, "active": false },
    { "url": null, "label": "...", "active": false },
    { "url": "https://example.com/users?page=19", "label": "19", "page": 19, "active": false },
    { "url": "https://example.com/users?page=20", "label": "20", "page": 20, "active": false },
    { "url": "https://example.com/users?page=11", "label": "Next &raquo;", "page": 11, "active": false }
]
```

`SimplePaginator` omits `LastPage`, `LastPageURL`, `links`, and `total` from its JSON output. `CursorPaginator` serializes `data`, `path`, `PerPage`, `NextCursor`, `NextPageURL`, `PreviousCursor`, and `PreviousPageURL`.

<a name="rendering-links-in-views"></a>
### Rendering links in views

In a [view](views.md), pass the paginator in your template data, such as `data! { users }`, then loop over its `links` array. Mark each label with the `safe` filter so the HTML entities in "Previous" and "Next" render properly:

```html
<nav>
    {% for link in users.links %}
        {% if link.url %}
            <a
                href="{{ link.url }}"
                {% if link.active %}aria-current="page"{% endif %}
            >{{ link.label | safe }}</a>
        {% else %}
            <span>{{ link.label | safe }}</span>
        {% endif %}
    {% endfor %}
</nav>
```

When multiple views render pagination links, you can extract this markup into a [template macro](templates.md#components-with-macros):

```html
<!-- resources/views/components/pagination.html -->

{% macro pagination(paginator) %}
    <nav>
        {% for link in paginator.links %}
            {% if link.url %}
                <a
                    href="{{ link.url }}"
                    {% if link.active %}aria-current="page"{% endif %}
                >{{ link.label | safe }}</a>
            {% else %}
                <span>{{ link.label | safe }}</span>
            {% endif %}
        {% endfor %}
    </nav>
{% endmacro %}
```

Then import and call the macro from any view:

```html
{% from "components.pagination" import pagination %}

{{ pagination(users) }}
```

<a name="rendering-links-with-inertia"></a>
### Rendering links with Inertia

Pass the paginator as a prop, such as `props! { users }`, and render its `links` with Inertia's `Link` component. The "Previous" and "Next" labels contain HTML entities, so render labels as HTML:

```tsx
import { Link } from '@inertiajs/react';

export default function Index({ users }) {
    return (
        <nav>
            {users.links.map((link, index) =>
                link.url ? (
                    <Link
                        key={index}
                        href={link.url}
                        className={link.active ? 'font-bold' : ''}
                        dangerouslySetInnerHTML={{ __html: link.label }}
                    />
                ) : (
                    <span key={index} dangerouslySetInnerHTML={{ __html: link.label }} />
                ),
            )}
        </nav>
    );
}
```

If you render pagination links on multiple pages, extract this into a reusable component (such as `<Pagination links={users.links} />`) so your pagination markup and styling stay in one place.

<a name="infinite-scroll"></a>
### Infinite scroll

A feed often reads better as one long list that grows as the user scrolls than as numbered pages. Inertia's `<InfiniteScroll>` component loads the next page when the user nears the end of the list. Pass the paginator through `inertia.ScrollWith`, which takes a callback that fetches the page:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/inertia"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
)

func Index(r *httpx.Request) *httpx.Response {
    return inertia.Render(r, "Posts/Index", inertia.Props{
        "posts": inertia.ScrollWith(func() any {
            p, _ := PostQuery().OrderByDesc("id").CursorPaginate(r.Context(), 15)
            return p
        }),
        "authors": inertia.Lazy(func() any {
            authors, _ := UserQuery().OrderBy("name").Get(r.Context())
            return authors
        }),
    })
}
```

To load the next page, the component requests only the `posts` prop. Because Inertia evaluates prop closures only for requested props, scroll requests execute the posts query while skipping the authors query.

`inertia.Scroll(posts)` wraps an already-fetched paginator. Because eagerly evaluated props run before Inertia inspects which props were requested, prefer `ScrollWith` whenever the page includes other props.

On the page, wrap the items in `<InfiniteScroll>` with `data` set to the prop's name, and optionally pass a `loading` prop to render an indicator while the next page is being fetched:

```tsx
import { InfiniteScroll } from '@inertiajs/react';

export default function Index({ posts }) {
    return (
        <InfiniteScroll data="posts" loading={() => <div>Loading more posts...</div>}>
            {posts.data.map((post) => (
                <article key={post.id}>{post.title}</article>
            ))}
        </InfiniteScroll>
    );
}
```

If you prefer a "Load more" button instead of automatic scrolling, add the `manual` prop and pass a `next` render prop receiving `loading`, `fetch`, and `hasMore`:

```tsx
import { InfiniteScroll } from '@inertiajs/react';

export default function Index({ posts }) {
    return (
        <InfiniteScroll
            data="posts"
            manual
            next={({ loading, fetch, hasMore }) =>
                hasMore ? (
                    <button onClick={fetch} disabled={loading}>
                        {loading ? 'Loading...' : 'Load more'}
                    </button>
                ) : null
            }
        >
            {posts.data.map((post) => (
                <article key={post.id}>{post.title}</article>
            ))}
        </InfiniteScroll>
    );
}
```

For additional options such as reverse scrolling, scroll buffers, and table layouts, check out [Inertia's infinite scroll documentation](https://inertiajs.com/docs/v3/data-props/infinite-scroll).
