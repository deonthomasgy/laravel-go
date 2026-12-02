> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Database: Models

- [Introduction](#introduction)
- [Declaring models](#declaring-models)
    - [Table and column names](#table-and-column-names)
    - [Primary keys](#primary-keys)
    - [Defining fields](#defining-fields)
    - [Timestamps](#timestamps)
    - [Enum columns](#enum-columns)
    - [JSON columns](#json-columns)
    - [Values over several columns](#values-over-several-columns)
- [Retrieving models](#retrieving-models)
    - [Filtering with typed columns](#filtering-with-typed-columns)
    - [Aggregates](#aggregates)
    - [Comparing with subqueries](#comparing-with-subqueries)
    - [Paginating results](#paginating-results)
    - [Scopes](#scopes)
    - [Chunking and streaming](#chunking-and-streaming)
    - [Ordering results](#ordering-results)
    - [Comparing models](#comparing-models)
- [Route model binding](#route-model-binding)
    - [Customizing the key](#customizing-the-key)
    - [Nested models](#nested-models)
- [Creating models](#creating-models)
    - [Fill structs](#fill-structs)
    - [Required columns](#required-columns)
    - [Creating related models together](#creating-related-models-together)
    - [Building a create in steps](#building-a-create-in-steps)
    - [Finding or creating models](#finding-or-creating-models)
    - [Inserting many rows](#inserting-many-rows)
    - [Replicating models](#replicating-models)
- [Updating models](#updating-models)
    - [Updating only the fields a request sends](#updating-only-the-fields-a-request-sends)
    - [Incrementing a column](#incrementing-a-column)
    - [Building an update in steps](#building-an-update-in-steps)
    - [Updating many rows](#updating-many-rows)
    - [Reloading from the database](#reloading-from-the-database)
- [Deleting models](#deleting-models)
- [Serializing models](#serializing-models)
- [Hooks](#hooks)
- [Events](#events)
    - [Muting events](#muting-events)
    - [Which writes run hooks and events](#which-writes-run-hooks-and-events)
- [Testing](#testing)

<a name="introduction"></a>
## Introduction

Laravel includes a built-in object-relational mapper (ORM) for working with your database using typed Go structs. Each database table has a corresponding model that lets you query, insert, update, and delete records while checking column names, relationships, and types at compile time.

A model is a Go struct registered with `laravel:"model"`, where each field maps to a column and each instance represents a row. Models build on the same [query builder](queries.md) used for raw tables, and use the `Create` and `update!` macros to write changes safely.

Before getting started, [configure a database connection](database.md#configuration) and create the model's table with a [migration](migrations.md). Models live in `src/models/`, one file per model, alongside the included `User` model:

```go
// models/post.go
import (
	"time"
	"github.com/deonthomasgy/laravel-go/framework/database"
)

type Post struct {
	ID          int64     `laravel:"primary"`
	UserID      int64     `laravel:"column:user_id"`
	Title       string    `laravel:"column:title"`
	Body        *string   `laravel:"column:body"`
	Votes       int64     `laravel:"column:votes;default:0"`
	Views       int64     `laravel:"column:views;default:0"`
	PublishedAt *time.Time `laravel:"column:published_at"`
	CreatedAt   time.Time `laravel:"column:created_at"`
	UpdatedAt   time.Time `laravel:"column:updated_at"`

	User *database.BelongsTo[User] `laravel:"rel:user"`
}
```

`default tag` marks a column that has a database default (such as `votes` and `views`), allowing you to omit those fields in `Create` and receive the database-assigned value back. The `user` field is not a database column; it defines a [relationship](model-relationships.md#belongs-to) to the user who authored the post.

You can query a model directly from a route handler:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/inertia"
	"github.com/deonthomasgy/laravel-go/framework/database"
	"github.com/deonthomasgy/laravel-go/framework/httpx"
)

func Index(r *httpx.Request) *httpx.Response {
	posts, err := database.Query[models.Post](r.Context()).
		Where("votes", ">", 100).
		WhereNotNull("published_at").
		OrderByDesc("published_at").
		Get()

	if err != nil {
		return httpx.JSONError(500, err.Error())
	}

	return inertia.Render(r, "Posts/Index", inertia.Props{ "posts": posts })
}
```

`Post.Votes` and `Post.PublishedAt` are [typed columns](#filtering-with-typed-columns). Because each column carries its Go type, comparing `Post.Votes` against a string fails at compile time rather than failing at runtime.

<a name="declaring-models"></a>
## Declaring models

Apply `laravel:"model"` to a struct with named [fields](#defining-fields). Each field's Go type determines how its column is read and written, and nullable columns are wrapped in `*T`.

The `laravel:"model"` macro implements `Clone`, `Debug`, and `json.Marshaler` automatically, so you do not need to implementation them yourself. To control which fields appear in JSON and Inertia responses, check out [Serializing models](#serializing-models).

<a name="table-and-column-names"></a>
### Table and column names

Laravel infers table, primary key, and column names by convention, so most models require no overrides:

| Convention | Rule | Override |
| --- | --- | --- |
| Connection | The default connection | `laravel:"connection:directory"` |
| Table | The struct's name in snake case, made plural: `BlogPost` is `blog_posts`, and `Category` is `categories` | `laravel:"table:people"` |
| Key | The `id` field | `laravel:"primary"` on another field |
| Column | The field's name | `laravel:"column:is_admin"` on the field |
| Route key | The key | `laravel:"route_key:slug"` |

```go
type Person struct {
	UUID  string `laravel:"primary;column:uuid;table:people;connection:directory;route_key:slug"`
	Slug  string `laravel:"column:slug"`
	Admin bool   `laravel:"column:is_admin"`
}
```

`laravel:"model"` generates associated functions and methods such as `query`, `find`, `create`, `update`, and `delete`, so a struct field cannot reuse those names. If a table has a column named `query`, name the Go field something else and annotate it with `laravel:"column:query"`.

<a name="primary-keys"></a>
### Primary keys

Laravel determines how new primary keys are generated from the key field's type. Most tables use an auto-incrementing `i64` key assigned by the database:

| Key type | New keys |
| --- | --- |
| `i64`, `i32`, and the other integer types | Assigned by the database, such as with the auto-incrementing column created by `table.id()` |
| `Uuid` | `create` generates a time-ordered version 7 UUID |
| `Ulid` | `create` generates a ULID |
| `string` | Must be provided explicitly when creating the model |

<a name="defining-fields"></a>
### Defining fields

Each field on a model struct corresponds to a column in its database table. Wrap nullable columns in `*T`, and annotate columns that have a database default value with `default tag` so you can omit them when creating records.

For example, an `Invoice` model might combine numbers, exact decimals, calendar dates, IP addresses, and timestamps:

```go
import (
	"time"
	"github.com/deonthomasgy/laravel-go/framework/database/numeric"
)

type Invoice struct {
	ID         string           `laravel:"primary"`
	Number     string
	Subtotal   numeric.Decimal
	Paid       bool             `laravel:"default:false"`
	DueOn      *time.Time
	BilledFrom *string          // Using IP string representation
	CreatedAt  time.Time
	UpdatedAt  time.Time
}
```

Laravel supports the following field types out of the box (any of them may be wrapped in `*T` for nullable columns):

| Go type | Import | Column kind |
| --- | --- | --- |
| `i8`, `i16`, `i32`, `i64` | Prelude | Signed integers |
| `u8`, `u16`, `u32`, `u64`, `usize` | Prelude | Unsigned integers |
| `f32`, `f64` | Prelude | Floating-point numbers |
| `Decimal` | `numeric.Decimal` | Exact [decimals](database.md#decimals) (money, rates) |
| `bool` | Prelude | Booleans |
| `string` | Prelude | Text / `VARCHAR` |
| `[]byte` | Prelude | Binary / `BLOB` / `BYTEA` |
| `Timestamp` | `time.Time` | Timestamps (`TIMESTAMPTZ` / `TIMESTAMP`) |
| `time.Time`, `time.Time`, `time.Time` | `time` | Calendar dates, times, and datetimes |
| `Uuid`, `Ulid` | `str` | UUIDs and ULIDs |
| `IpAddr`, `Ipv4Addr`, `Ipv6Addr` | `net` | IP addresses |
| `Json<T>`, `any`, `laravel:"json"` | `database` | [JSON columns](#json-columns) |
| `type MyEnum string` | Prelude | [Enum columns](#enum-columns) |
| `Vector` | `[]float64` | Vector embeddings (`pgvector` / MariaDB) |
| `Encrypted<T>` | `crypt.Encrypted` | [Encrypted columns](encryption.md#encrypting-model-columns) |
| `PasswordHash` | `hash.PasswordHash` | Hashed passwords |
| `RememberToken` | `auth.Token` | Authentication remember tokens |

<a name="timestamps"></a>
### Timestamps

If your model defines `created_at` and `updated_at` fields (as `Timestamp` or `*time.Time` to match [`table.timestamps()`](schema.md#column-types)), Laravel populates both automatically on `Create` and refreshes `updated_at` on every update. If you explicitly pass a timestamp during a create or update, Laravel preserves your value, which is useful when importing historical records. Laravel truncates model timestamps to the connection's [time precision](database.md#time-precision) so they match what the database stores.

Model query methods (`update`, `increment`, and `decrement`) also maintain `updated_at`. Bulk `insert` calls and raw [`database.Table`](queries.md) queries do not set timestamps automatically, so supply them explicitly when needed.

<a name="enum-columns"></a>
### Enum columns

To store a Go enum in a text column, implementation `Enum` alongside `Clone`, `Debug`, `json.Marshaler`, and `Deserialize`. Laravel stores each variant using its encoding/json name (such as `"pro"` with ``json:"field_name"``):

```go
// models/customer.go
type Plan string

const (
	PlanFree Plan = "free"
	PlanPro  Plan = "pro"
)

type Customer struct {
	ID    int64
	Email string
	Plan  Plan
}
```

Enum columns work with typed queries and writes, such as `Where("plan", PlanPro)` and `customer.Update(ctx, map[string]any{"plan": PlanPro})`. To store an enum whose variants carry data, implementation [`laravel:"json"`](#json-columns) and store it in a JSON column instead.

<a name="json-columns"></a>
### JSON columns

When a column stores structured JSON data, such as user preferences or integration settings, define a Go struct for the shape and implementation `laravel:"json"` alongside `Clone`, `Debug`, `json.Marshaler`, and `Deserialize`. Back the column with `table.json(..)` or `table.jsonb(..)` in your migration:

```go
// models/user.go
import "github.com/deonthomasgy/laravel-go/framework/database"

type Preferences struct {
	Theme         string `json:"theme"`
	Notifications bool   `json:"notifications"`
}

type User struct {
	ID          int64
	Email       string
	Preferences Preferences `laravel:"json"`
}
```

If you don't need a dedicated struct, fields may also use `[]T`, `map[string]any`, or `any`.

When creating a model with a `laravel:"json"` field, pass a variable or wrap an inline struct literal in parentheses inside `Create` so it isn't parsed as a nested [related model](#creating-related-models-together):

```go
preferences := Preferences{
	Theme:         "light",
	Notifications: true,
}

user, err := database.Create(ctx, &User{Email: "taylor@laravel.com", Preferences: preferences})
```

To replace the whole JSON value, pass the updated struct to `update!`:

```go
user.Preferences.Theme = "dark"
err := database.Update(ctx, user, map[string]any{"preferences": user.Preferences})
```

To update a single nested key in place without replacing the entire JSON document, call `UpdateValues` with `map[string]any` and arrow notation (`column->key`). Calling `UpdateValues` on a model writes the change in SQL and reloads the model in place, while calling it on a query updates all matching rows in a single statement:

```go
import "github.com/deonthomasgy/laravel-go/framework/database"

err := user.UpdateValues(ctx, map[string]any{"preferences->theme": "dark"})

database.Query[User](ctx).
	Where("id", user.ID).
	UpdateValues(map[string]any{"preferences->notifications": false})
```

You can also filter models by JSON keys directly on the typed column with `path`, separating nested keys with `->` and indexing arrays with `[n]`, or check JSON array membership and length with `WhereJsonContains` and `WhereJsonLength`:

```go
darkModeUsers, err := database.Query[User](ctx).
	Where("preferences->theme", "dark").
	Get()

emailSubscribers, err := database.Query[User](ctx).
	Where("preferences->notifications->email", true).
	Where("preferences->languages[0]", "en").
	Get()
```

To learn more about JSON path expressions, `WhereJsonContains`, and `WhereJsonLength`, check out the [query builder's JSON columns section](queries.md#json-columns).

<a name="values-over-several-columns"></a>
### Values over several columns

When a value spans multiple columns, such as a price with an amount and currency that you want to sum and index separately, implementation `laravel:"embed"` on a struct holding those columns and mark the model field `laravel:"embed"`:

```go
// models/order.go
type Money struct {
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
}

type Order struct {
	ID       int64
	Total    Money `laravel:"embed"`
	Refunded Money `laravel:"embed;prefix:refunded_"`
}
```

By default, Laravel prefixes each embedded column with the model's field name, so `total` maps to `total_amount` and `total_currency`, and `refunded` maps to `refunded_amount` and `refunded_currency`. Pass `laravel:"embed;prefix:"` to use the embedded struct's field names without a prefix. The embedded struct should implementation `Clone`, `Debug`, `json.Marshaler`, and `Deserialize` alongside `laravel:"embed"`, and each of its fields must be a valid column type.

Passing a single `Money` value populates all of its underlying columns across `Create`, `update!`, [fill structs](#fill-structs), and query updates. Wrap a struct literal in parentheses inside `Create` so it is not parsed as a nested related model:

```go
usd := func(amount int64) Money { return Money{Amount: amount, Currency: "USD"} }

order, err := database.Create(ctx, &Order{
	Total:    usd(1500),
	Refunded: Money{Amount: 0, Currency: "USD"},
})

err = database.Update(ctx, order, map[string]any{"refunded": usd(500)})
```

`Order.Total` exposes a typed column for each embedded field, allowing you to filter or pluck individual sub-columns, or compare the entire embedded value at once with `eq` and `ne`:

```go
largeOrders, err := database.Query[Order](ctx).
	Where("total_amount", ">", 1000).
	Get()

currencies, err := database.Query[Order](ctx).
	Pluck("total_currency")

price := Money{Amount: 1500, Currency: "USD"}

matching, err := database.Query[Order](ctx).Where("total", price).Get()
others, err := database.Query[Order](ctx).Where("total", "!=", price).Get()
```

Updates only write the sub-columns that actually changed, and JSON serialization represents the field as a nested object (such as `"total": { "amount": 1500, "currency": "USD" }`).

<a name="retrieving-models"></a>
## Retrieving models

Once you have declared a model and migrated its table, you can retrieve all records from the table using `all`:

```go
posts, err := database.All[models.Post](ctx)
```

For filtering, ordering, limits, or [pagination](pagination.md), begin a query with `database.Query[Post](ctx)`, which wraps the [query builder](queries.md) for the model's table, and finish it with `get`:

```go
posts, err := database.Query[models.Post](ctx).
	WhereNotNull("published_at").
	OrderByDesc("published_at").
	Limit(10).
	Get()
```

To retrieve a single model by its primary key, call `find`, which returns `*Post`:

```go
post, err := database.Find[models.Post](ctx, 1)
```

If you'd rather fail with a `404` response when no matching row exists, use `FindOrFail`. It returns a `ModelNotFound` error that Laravel automatically converts into a `404` response (rendering ``No query results for model `Post` with the key `1`.`` for JSON clients or a 404 error page for browsers):

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/httpx"
	"github.com/deonthomasgy/laravel-go/framework/database"
)

func Show(r *httpx.Request) *httpx.Response {
	id := r.Param("id")
	// Returns a 404 response automatically via middleware if error is Not Found
	post, err := database.Query[models.Post](r.Context()).FindOrFail(id)
	if err != nil {
		return httpx.JSONError(404, "Post not found")
	}

	return httpx.JSON(post)
}
```

When a model's ID comes directly from a route parameter like this, you'll usually let [route model binding](#route-model-binding) load the model and return the `404` for you automatically.

To retrieve multiple models by their primary keys in a single query, pass a list of keys to `FindMany`:

```go
posts, err := database.FindMany[models.Post](ctx, []any{1, 2, 3})
```

To retrieve the first model matching a condition, use `Where("title", "value").First()`, or chain `first` or `FirstOrFail` onto a query. Like `FindOrFail`, `FirstOrFail` responds with a `404` when no row matches:

```go
post, err := database.Query[models.Post](ctx).Where("title", "Hello").First()

post, err = database.Query[models.Post](ctx).
	Where("votes", ">", 100).
	OrderByDesc("published_at").
	First()

post, err = database.Query[models.Post](ctx).
	Where("slug", slug).
	FirstOrFail()
```

When you already have a collection of models and need their primary keys, call `Keys()` on the slice or `[]T` to extract them in order:

```go
users, err := database.Query[User](ctx).
	OrderBy("name").
	Limit(10).
	Get()

posts, err := database.Query[Post](ctx).
	WhereIn("user_id", users.Keys()).
	Get()
```

To retrieve a single column's values without hydrating full models, pass a typed column to `pluck` (returning `[]T`) or `value` (returning `*T`). Both infer the column's exact Go type automatically:

```go
titles, err := database.Query[Post](ctx).
	OrderBy("title").
	Pluck("title")

title, err := database.Query[Post](ctx).
	Where("id", 1).
	Value("title")
```

> [!NOTE]
> Because hydrating a model requires every column, model queries always select all columns and do not expose `select` or `Select`. To include computed values from related records, such as each post's comment count, use [`WithCount` and other relationship aggregates](model-relationships.md#counting-related-rows). To select only a subset of columns into a custom struct, use [`database.Table`](queries.md#retrieving-rows) instead.

<a name="filtering-with-typed-columns"></a>
### Filtering with typed columns

`laravel:"model"` generates a typed column constant for every field on your struct, such as `Post.Title` and `Post.Votes`. Each column provides type-checked comparison methods like `eq`, `ne`, `lt`, `gt`, `WhereIn`, and `WhereNull`, so comparing a column against the wrong type fails at compile time:

```go
posts, err := database.Query[Post](ctx).
	Where("user_id", user.ID).
	Where("votes", ">=", 10).
	WhereNotNull("published_at").
	Get()

selected, err := database.Query[Post](ctx).
	WhereIn("id", []int{1, 2, 3}).
	Where("title", "!=", "Draft").
	Get()
```

Each comparison accepts an owned value, a reference, or another column of the same type; `string` columns also accept `string`, and `*T` columns accept `T`. Combine conditions with `&`, `|`, and `!`:

```go
posts, err := database.Query[Post](ctx).
	Where("title", "like", "Laravel%").
	Where("votes", ">=", 10).
	WhereColumn("updated_at", ">", "created_at").
	OrderByDesc("votes").
	Get()
```

Here are all of the comparison and ordering methods available on typed columns:

| Method | Columns | SQL |
| --- | --- | --- |
| `eq`, `ne`, `lt`, `le`, `gt`, `ge` | Every column | `=`, `<>`, `<`, `<=`, `>`, `>=` |
| `WhereIn(col, vals)`, `WhereNotIn(col, vals)` | Every column | `in (...)`, `not in (...)`. An empty `WhereIn` matches no rows, an empty `WhereNotIn` matches every row, and a [subquery](#comparing-with-subqueries) matches the rows it returns |
| `between(low, high)` | Every column | `between ... and ...` |
| `WhereNull()`, `WhereNotNull()` | `*T` columns | `is null`, `is not null` |
| `like(pattern)` | `string` and `*string` columns | `like`, where `%` and `_` are wildcards |
| `Where(col, "like", pat)` | `string` and `*string` columns | Case-sensitive `like` across all databases |
| `Where(col, "like", pat + "%")`, `Where(col, "like", "%" + pat)`, `contains` | `string` and `*string` columns | `like`, where `%` and `_` in the text match only themselves |
| `IsPast()`, `IsFuture()` | `Timestamp` and `*time.Time` columns | `<` or `>` the [current time](queries.md#dates) |
| `IsToday()`, `IsBeforeToday()`, `IsAfterToday()` | `Timestamp` and `*time.Time` columns | The column's date `=`, `<`, or `>` today's date in UTC |
| `asc()`, `desc()` | Every column | An ordering |

You may also pass typed columns anywhere the query builder expects a column, including `OrderBy`, `pluck`, and `GroupBy("user_id")`.

When you need a SQL condition that typed columns do not model, combine them with `database.Raw()`:

```go
import "github.com/deonthomasgy/laravel-go/framework/database"

posts, err := database.Query[Post](ctx).
	Where("votes", ">", 100).
	WhereRaw("extract(dow from created_at) = 1").
	Get()
```

<a name="aggregates"></a>
### Aggregates

Model queries support the same aggregate methods as [`database.Table`](queries.md#aggregates), including `count`, `exists`, `sum`, `avg`, `min`, and `max`:

```go
publishedCount, err := database.Query[Post](ctx).WhereNotNull("published_at").Count()

hasDrafts, err := database.Query[Post](ctx).WhereNull("published_at").Exists()

totalVotes, err := database.Query[Post](ctx).Sum("votes")
averageVotes, err := database.Query[Post](ctx).Avg("votes")
topVotes, err := database.Query[Post](ctx).Max("votes")
```

<a name="comparing-with-subqueries"></a>
### Comparing with subqueries

Sometimes the value you want to compare against lives in another table or requires an aggregate across rows. For example, you might list the posts written by anyone who has commented on a featured post, or the posts with more votes than the site's average. Rather than loading those values first, call `Select` on a model query to narrow it to a single column or aggregate expression, and pass it to `WhereIn` or any comparison so the database runs it as a subquery:

```go
commented := database.Query[Comment](ctx).
	Join("posts", "posts.id", "=", "comments.post_id").
	Where("posts.featured", true).
	Select("comments.user_id")

posts, err := database.Query[Post](ctx).
	WhereIn("user_id", commented).
	Get()

average := database.Query[Post](ctx).SelectRaw("avg(votes)")

popular, err := database.Query[Post](ctx).
	Where("votes", ">", average).
	Get()
```

You may pass any typed column, column aggregate (`count`, `CountDistinct`, `sum`, `avg`, `min`, `max`), or `database.Table` query selecting a single column.

<a name="paginating-results"></a>
### Paginating results

When displaying a long list of models, call `paginate` on a model query to return a single page of records along with page links and totals:

```go
posts, err := database.Query[Post](ctx).
	WhereNotNull("published_at").
	OrderByDesc("published_at").
	Paginate(15)
```

You may also call `SimplePaginate` for previous/next pagination without a total count query, or `CursorPaginate` for cursor-based pagination on large datasets. To learn more about rendering pagination links, infinite scroll, and customizing page URLs, check out the [pagination guide](pagination.md).

<a name="scopes"></a>
### Scopes

If you find yourself reusing the same filter across queries, such as popular or published posts, you can define a scope as an associated function on your model returning `func(*Builder) *Builder`, then pass it to `filter`:

```go
import "github.com/deonthomasgy/laravel-go/framework/database/db"

func Popular() db.Condition {
	return db.Where(Post.Votes, ">", 100)
}

func IsPublished() db.Condition {
	return db.WhereNotNull(Post.PublishedAt)
}

func Example(ctx context.Context) error {
	_, err := Post.Query(ctx).
		Where(Popular()).
		Where(IsPublished()).
		Get()
	return err
}
```

Because `laravel:"model"` defines a typed column constant for every field, give scopes distinct names from column fields (such as `IsPublished` rather than `published_at`).

Scopes may also accept parameters, such as filtering posts by a specific author:

```go
func (p Post) By(user *User) db.Condition {
	return db.Where(Post.UserID, "=", user.ID)
}

func Example(ctx context.Context, user *User) error {
	_, err := Post.Query(ctx).
		Where(Post.By(user)).
		Where(IsPublished()).
		Get()
	return err
}
```

If a reusable scope needs to apply ordering, limits, or eager loads in addition to filters, accept and return `Builder<Self>`, and chain it onto any query with `scope`:

```go
import "github.com/deonthomasgy/laravel-go/framework/database/db"

func Trending(query *db.Builder[Post]) *db.Builder[Post] {
	return query.Where(Post.Votes, ">", 10).OrderByDesc(Post.Votes).Limit(10)
}

func Example(ctx context.Context) error {
	_, err := Post.Query(ctx).
		Where(IsPublished()).
		Scope(Trending).
		Get()
	return err
}
```

<a name="chunking-and-streaming"></a>
### Chunking and streaming

When a console command or background job needs to process tens of thousands of models, loading them all into memory at once is impractical. Instead, stream models in pages with `ChunkById`, which paginates by primary key so it remains safe even if your loop updates or deletes rows as it goes:

```go
import "github.com/deonthomasgy/laravel-go/framework/database"

err := database.Query[Post](ctx).Where("votes", 0).ChunkById(100, func(posts []Post) error {
	for _, post := range posts {
		if err := post.Delete(ctx); err != nil {
			return err
		}
	}
	return nil
})
```

`LazyById` yields the same paged results one model at a time, and `chunk` paginates using the query's own `OrderBy` clause. Use `ChunkByIdDesc` or `LazyByIdDesc` to walk primary keys from highest to lowest. All of these chunked methods eager-load any [relationships](model-relationships.md#eager-loading) requested with `with` for each page. By contrast, `cursor` streams individual rows over a single query and therefore cannot eager-load relationships.

<a name="ordering-results"></a>
### Ordering results

To sort model queries, pass a typed column to `OrderBy` (ascending by default, or call `.desc()` for descending order). Chaining multiple `OrderBy` calls adds tie-breakers in order:

```go
posts, err := database.Query[Post](ctx).
	OrderByDesc("votes").
	OrderBy("title").
	Get()
```

For sorting by a timestamp column, `latest` orders newest first and `oldest` orders oldest first:

```go
posts, err := database.Query[Post](ctx).Latest().Limit(10).Get()
```

Sometimes you need to sort rows in a custom domain order rather than alphabetically or numerically. For example, a support queue should display urgent tickets before high-priority tickets, even though `"urgent"` sorts after `"high"` alphabetically:

```go
// models/ticket.go
type Priority string

const (
	PriorityLow    Priority = "low"
	PriorityMedium Priority = "medium"
	PriorityHigh   Priority = "high"
	PriorityUrgent Priority = "urgent"
)

type Ticket struct {
	ID        int64
	Priority  Priority
	CreatedAt time.Time
}
```

Use `InOrderOf` to sort rows according to the position of their column value in a list. Any rows whose value is not in the list appear last:

```go
tickets, err := database.Query[Ticket](ctx).
	InOrderOf("priority", []any{PriorityUrgent, PriorityHigh}).
	OrderBy("created_at").
	Get()
```

This query returns urgent tickets first, followed by high-priority tickets, and then low and medium tickets together (ordered oldest first within each group). Because `InOrderOf` is type-checked against the column, `[]any{PriorityUrgent}` compiles while `["urgent"]` does not.

<a name="comparing-models"></a>
### Comparing models

To check whether two model instances represent the same database record, such as checking whether a comment's author also wrote the post, call `is` or `Isnot`. Loaded `laravel:"rel:belongs_to"` and `laravel:"rel:has_one"` relationships support both methods directly:

```go
post, err := database.Query[Post](ctx).
	With("User").
	With("Comments.User").
	FindOrFail(id)

for _, comment := range post.Comments {
	fromAuthor := comment.User.Is(post.User)
}
```

`is` compares only the models' primary keys and database connections, so a user loaded from an `archive` connection is not considered equal to a user with the same key on the default connection, while a model whose other columns were updated still matches its original record. If you want value-level comparison across every field (for example in tests), implementation `PartialEq` and use `==`. When a `laravel:"rel:belongs_to"` relationship is not loaded, compare the foreign key directly (`post.UserID == user.ID`).

<a name="route-model-binding"></a>
## Route model binding

Routes that inspect or modify a model typically include its key in the URL, such as `/posts/42`. Instead of querying the post manually, declare it as a handler parameter. Laravel resolves the model from the route parameter matching the struct name in snake case: `{post}` for `Post`, or `{post}` for `BlogPost`:

```go
// routes/web.go
router.Get("/posts/{post}", posts.Show)
```

```go
import "github.com/deonthomasgy/laravel-go/framework/inertia"

func Show(r *httpx.Request, post models.Post) *httpx.Response {
	return inertia.Render(r, "Posts/Show", inertia.Props{ "post": post })
}
```

Laravel matches the parameter against the model's primary key or configured `route_key`. A missing record or an unparseable value, such as `/posts/hello` for an `i64` key, returns a `404` response automatically.

You may also pass a model directly to `route!` and `redirect!` in place of its raw key:

```go
// "/posts/42", or "/posts/hello-world" with route_key = "slug"
return httpx.Redirect(r, "posts.show", post.ID)
```

When a route binds two parameters of the same model type, such as `/users/{user}/friends/{friend}`, extract one as `user: User` and resolve the other with `r.Model("friend")`.

<a name="customizing-the-key"></a>
### Customizing the key

Sometimes a single route should resolve a model by a different column. For example, a public blog route might look up posts by `slug` while admin routes continue using the primary key. Specify the column name after a colon in the route parameter while still extracting `post: Post` in the handler:

```go
// routes/web.go
router.Get("/blog/{post:slug}", blog.Show)
router.Get("/admin/posts/{post}", admin.Posts.Show)
```

Laravel parses the route segment using that column's Go type, which must be text, an integer, a UUID, or a ULID. Naming a field that does not exist on the model fails with a `500` error naming the unknown field.

URL generation respects each route's parameter syntax automatically, so passing the same `Post` generates the right URL for both routes:

```go
httpx.Route("blog.show", post.Slug)         // "http://localhost/blog/hello-world"
httpx.Route("admin.posts.show", post.ID)   // "http://localhost/admin/posts/42"
```

If every route should bind a model by the same column, set `route_key` on `laravel:"model"` instead as shown in [Table and column names](#table-and-column-names).

<a name="nested-models"></a>
### Nested models

A route can nest one model under another, such as `/users/{user}/blog/{post:slug}`. When the child parameter uses a [custom key](#customizing-the-key) like `{post:slug}`, Laravel scopes the post to that user automatically. A request for another user's post returns `404`, allowing two users to each own a post with the slug `hello-world`:

```go
func Show(r *httpx.Request, user User, post Post) *httpx.Response {
	return inertia.Render(r, "Posts/Show", inertia.Props{"user": user, "post": post})
}

func RegisterRoutes(router *routing.Router) {
	router.Get("/users/{user}/blog/{post:slug}", Show)
}
```

When the child parameter binds by primary key (as in `/users/{user}/posts/{post}`), Laravel binds it independently by default. To require that the child belong to the parent, call `ScopeBindings` on the route or nested [`resource!`](routing.md#nested-resources):

```go
router.Get("/users/{user}/posts/{post}", posts.Show).ScopeBindings()

router.Resource("users.posts", posts.Controller{}).ScopeBindings()
```

To enable scoped bindings for an entire group of routes, call `ScopeBindings` before `group`:

```go
router.ScopeBindings().Group(func(r *routing.Router) {
	r.Get("/users/{user}/posts/{post}", posts.Show)
	r.Get("/teams/{team}/members/{user}", members.Show)
})
```

Laravel resolves the scoped child through a [relationship](model-relationships.md) connecting the two models. First, it looks for a relationship on the parent matching the pluralized child parameter name (such as `User.Posts` for `{post}`), supporting `laravel:"rel:has_one"`, `laravel:"rel:has_many"`, `laravel:"rel:belongs_to_many"`, and [through relationships](model-relationships.md#has-many-through). With `ScopeBindings`, `/teams/{team}/members/{user}` matches only members of that team, and `/projects/{project}/deployments/{deployment}` matches only deployments belonging to that project's environments. If the parent has no matching relationship name, Laravel falls back to the child's `laravel:"rel:belongs_to"` relationship pointing to the parent, or to the sole relationship between the two models. [Has-one-of-many](model-relationships.md#has-one-of-many) relationships such as `LatestOrder` are never used to scope bindings, and [filtered relationships](model-relationships.md#filtered-relationships) such as `admins` never shadow an unfiltered relationship such as `members`.

The parent parameter is the parameter immediately preceding the child, named after its model (such as `{user}` for `User`). You may also name the parent parameter after a `laravel:"rel:belongs_to"` relationship on the child, such as `{author}` when `Post` declares an `author` relationship:

```go
type Post struct {
	ID       int64
	AuthorID int64
	Title    string
	Author   *database.BelongsTo[User] `laravel:"rel:author"`
}
```

```go
router.Get("/authors/{author}/posts/{post}", posts.Show).ScopeBindings()
```

In this handler, extract `post: Post` and look up the author with `r.Model("author")`.

If two models share multiple relationships and none matches the parameter names, Laravel responds with a `500` error listing the ambiguous relationships. If no relationship exists between the two models, the child binds without scoping.

To disable automatic scoping on a route with a custom key, call `WithoutScopedBindings` on the route or group:

```go
router.Get("/users/{user}/blog/{post:slug}", blog.Show).WithoutScopedBindings()
```

A route-level call overrides its group's setting, so an individual route inside a `ScopeBindings` group can opt out with `WithoutScopedBindings` and vice versa.

<a name="creating-models"></a>
## Creating models

`Create` inserts a row and returns the stored model populated with its generated key, [timestamps](#timestamps), and database defaults. This handler creates a post for the logged-in user:

```go
import "github.com/deonthomasgy/laravel-go/framework/database"

func Store(r *httpx.Request) *httpx.Response {
	user := auth.User(r)
	post, err := database.Create(r.Context(), &models.Post{Title: "My first post", UserID: user.ID})

	return httpx.Redirect(r, "posts.show", post.ID)
}
```

Each field sets the column of the same name, and any omitted columns receive `NULL` or their database default. Shorthand field syntax works as in standard Go struct literals, and a [`laravel:"rel:belongs_to"` relationship](model-relationships.md#belongs-to) accepts the related model so `user: &user` populates `user_id`.

Each field accepts a value of its column's type or a reference to clone from, along with common conversions: `string` for `string`, `T` for `*T`, `time.Now()` for `Timestamp`, and a plain-text password or [`Password`](hashing.md#password-fields) for `PasswordHash`, which Laravel hashes with [`hash.Make`](hashing.md) before storing. If a value does not match the column, the compiler error lists the accepted types.

<a name="fill-structs"></a>
### Fill structs

When creating models from request input, a client can submit fields your form never rendered. Allowing arbitrary fields to populate a model would let an attacker send `is_admin=1` and escalate their privileges.

A fill struct explicitly lists the columns a request is allowed to write. Annotate it with `struct {value}` to target the model and implementation `Deserialize`, [`Validate`](validation.md), and `Fill`, then spread `..input` at the end of `Create`:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/database"
	"github.com/deonthomasgy/laravel-go/framework/validation"
)

type NewPost struct {
	Title string `validate:"required,max:255"`
	Body  string `validate:"required"`
}

func Store(r *httpx.Request) *httpx.Response {
	user := auth.User(r)
	var input NewPost
	if err := validation.Make(r, &input); err != nil { /* handle */ }

	post, err := database.Create(r.Context(), &models.Post{
		UserID: user.ID,
		Title:  input.Title,
		Body:   input.Body,
	})

	return httpx.Redirect(r, "posts.show", post.ID)
}
```

Because a fill struct only writes the fields you declare on it, columns like `user_id` cannot be tampered with by the client. Define a dedicated fill struct for each form containing only the fields that form is allowed to modify. Explicit fields placed before `..input` override values from `input`, matching Go's struct update syntax.

Two field attributes customize how a field maps to the model:

- `laravel:"column:nickname"` maps the form field to a differently named column on the model.
- `laravel:"-"` excludes the field from the model write, which is useful for extra inputs like `tag_ids` that you handle separately.

If you need to keep using `input` after creating the model, such as reading a `laravel:"-"` field, borrow it with `..&input` instead. For example, this handler creates a post and then attaches tags through a [`laravel:"rel:belongs_to_many"` relationship](model-relationships.md#belongs-to-many):

```go
type NewPost struct {
	Title  string  `validate:"required,max:255"`
	TagIDs []int64 `validate:"max:10,exists:tags,id"`
}

func Store(r *httpx.Request) *httpx.Response {
	user := auth.User(r)
	var input NewPost
	if err := validation.Make(r, &input); err != nil { /* handle */ }

	post, err := database.Create(r.Context(), &models.Post{UserID: user.ID, Title: input.Title})

	post.Tags().Attach(r.Context(), input.TagIDs)

	return httpx.Redirect(r, "posts.show", post.ID)
}
```

`update!(post { ..&input })` and the builder's `fill(&input)` accept a borrowed reference as well.

When building partial-update endpoints that only submit changed fields, wrap optional form fields in `Sometimes<T>`. To learn more, check out [Updating only the fields a request sends](#updating-only-the-fields-a-request-sends).

To learn more about `struct {value}` structs, validation rules, authorization, and custom error messages, check out the [validation guide](validation.md#validation-quickstart).

<a name="fill-structs-outside-a-request"></a>
#### Fill structs outside a request

When a fill struct doesn't come from an HTTP request, such as a domain struct used by a console command or background job, implementation `Fill` directly with `Fill`, and add `Validate` if you also want to check its fields with [`validate`](validation.md#validating-outside-a-request):

```go
type PublishPost struct {
	Title string `validate:"required,max=255"`
	Body  string `validate:"required"`
}

func Publish(ctx context.Context, author *User, input PublishPost) (*Post, error) {
	if err := validator.Validate(input); err != nil {
		return nil, err
	}

	return model.Create(ctx, &Post{
		User:  author,
		Title: input.Title,
		Body:  input.Body,
	})
}
```

<a name="required-columns"></a>
### Required columns

Every non-nullable column is required unless it carries `default tag`, is a generated primary key, or is a managed timestamp. If you omit a required column in `Create`, compilation fails with a message listing the missing fields:

```text
panic: can't create a `Post` without `UserID` and `Title`
```

When a required column is supplied dynamically by a fill struct, a [`creating` hook](#hooks), or a relationship builder such as `user.posts()`, Laravel defers the check until runtime and returns an error before executing the insert if anything is missing. You may also opt out of the compile-time check explicitly by ending the fields with `..`, as shown in [`FirstOrCreate`](#finding-or-creating-models).

<a name="creating-related-models-together"></a>
### Creating related models together

Passing a struct literal for a relationship field inside `Create` inserts that related record automatically. Laravel inserts `laravel:"rel:belongs_to"` parents before the main row, and inserts `laravel:"rel:has_one"`, `laravel:"rel:has_many"`, `laravel:"rel:belongs_to_many"`, and their [polymorphic](model-relationships.md#polymorphic-relationships) counterparts afterward:

```go
post, err := database.Create(ctx, &Post{
	Title: "Hello",
	User:  &User{Name: "Abigail", Email: "abigail@laravel.com", Password: "secret"},
})
```

To insert multiple models of the same type at once, pass a bracketed list to `Create`, which returns a `[]T` of the created models in order:

```go
posts, err := database.CreateMany(ctx, []Post{
	{Title: "One", UserID: user.ID},
	{Title: "Two", UserID: user.ID},
})
```

Both forms wrap all inserts in a single transaction so any failure rolls everything back. The returned models already have their newly created relationships hydrated in memory, so reading `post.user` above requires no extra query, and child models created alongside a parent already hold that parent in their `laravel:"rel:belongs_to"` or `laravel:"rel:morph_to"` field.

<a name="building-a-create-in-steps"></a>
### Building a create in steps

When the columns to set depend on runtime conditions, use the builder returned by `database.Query[Post](ctx).New()` instead of `Create`. It exposes a setter for every column and relationship, plus `.fill(input)` as the builder equivalent of `..input`. This version of the `store` handler publishes the post immediately if the author's email is verified:

```go
func Store(r *httpx.Request) *httpx.Response {
	user := auth.User(r)
	var input NewPost
	validation.Make(r, &input)

	builder := database.Query[Post](r.Context()).New().
		Set("user_id", user.ID).
		Fill(input)

	if user.EmailVerifiedAt != nil {
		builder.Set("published_at", time.Now())
	}

	post, err := builder.Save()

	return httpx.Redirect(r, "posts.show", post.ID)
}
```

<a name="finding-or-creating-models"></a>
### Finding or creating models

Sometimes you want to retrieve an existing record matching a condition, or insert it if no match exists (such as looking up a user by email). Pass a condition and a `Create` expression or fill struct to `FirstOrCreate`:

```go
user, err := database.FirstOrCreate[User](ctx,
	map[string]any{"email": email},
	map[string]any{"name": name, "password": password},
)
```

When inserting a new row, Laravel automatically copies any `eq` values combined with `&` from the lookup condition, so you do not need to repeat `email` inside `Create` (the trailing `..` tells `Create` that the condition supplies it). Non-equality clauses such as `gt` or `|` are used only for the lookup.

`UpdateOrCreate` accepts the same arguments, but updates the matching row with the provided values if it already exists instead of returning it unchanged:

```go
user, err := database.UpdateOrCreate[User](ctx,
	map[string]any{"email": "taylor@laravel.com"},
	map[string]any{"name": "Taylor Otwell", "password": "secret"},
)
```

When you need to know whether the record was newly created or already existed (for example, to send a welcome email only on creation), chain `WasCreated()` before awaiting. It returns `result.Model` or `result.Model`:

```go
import "github.com/deonthomasgy/laravel-go/framework/mail"

result, err := database.FirstOrCreateWithResult[User](ctx,
	map[string]any{"email": email},
	map[string]any{"name": name, "password": password},
)

if result.WasCreated() {
	mail.To(result.Model).Queue(&Welcome{User: result.Model})
}

user := result.Model
```

If another concurrent request inserts the row between the lookup and the insert, the losing request resolves to `Found`, ensuring the welcome email is sent only once.

Add a unique index on the lookup columns (such as `email`) so concurrent requests cannot insert duplicate rows. With a unique index in place, Laravel catches the constraint violation from the losing insert and fetches the winning row automatically.

<a name="inserting-many-rows"></a>
### Inserting many rows

When importing a large batch of records, inserting them one by one with `Create` is slow and you rarely need every hydrated model back. Use `insert` with the `row!` macro (or a list of [fill structs](#fill-structs)) to write all rows in a single SQL statement and return the number of inserted rows:

```go
import "github.com/deonthomasgy/laravel-go/framework/database"

inserted, err := database.Insert[User](ctx, []map[string]any{
	{"email": "taylor@laravel.com", "name": "Taylor", "password": "secret"},
	{"email": "abigail@laravel.com", "name": "Abigail", "password": "secret"},
})
```

When inserting a dynamic list of records, such as rows parsed from a CSV, map each item with a single-row `row!(User { .. })` instead:

```go
import "context"

func Example(ctx context.Context) any {
var rows []User
for _, item := range imports {
	rows = append(rows, User{
		Email: item.Email,
		Name: item.Name,
		Password: item.Password,
	})
}

inserted, err := User.Insert(ctx, rows)

return nil
}
```

`insert` still sets timestamps and hashes `PasswordHash` columns automatically. `row!` verifies required columns at compile time, while fill structs are validated before the statement executes.

<a name="upserts"></a>
When some incoming rows may already exist, use `upsert` to insert new rows and update existing ones in a single statement. Pass the rows, the unique columns that identify existing records, and the columns to update on conflict:

```go
rows := []map[string]any{
	{"email": "taylor@laravel.com", "name": "Taylor Otwell", "password": "secret"},
	{"email": "jess@laravel.com", "name": "Jess", "password": "secret"},
}

affected, err := database.Upsert[User](ctx, rows, []string{"email"}, []string{"name"})
```

Because typed columns carry their Go type, Go arrays only accept columns of the same type. When matching on or updating columns with different types (such as a `string` and an `*time.Time`), pass a tuple instead:

```go
// Go uses slices for column definitions in upserts
database.Upsert[Post](ctx, posts, []string{"id"}, []string{"votes", "views"})

database.Upsert[User](ctx, users, []string{"email"}, []string{"name", "email_verified_at"})
```

When a user with a matching email already exists, `upsert` updates only `name` and `updated_at` while leaving all other columns untouched. PostgreSQL and SQLite require a unique index on the identifying columns. MySQL and MariaDB detect conflicts using every primary or unique index on the table, as with the [query builder's `upsert`](queries.md#upserts).

Because `insert` and `upsert` write rows without hydrating models, they do not run [hooks](#hooks), dispatch [events](#events), or create nested related models (pass an existing parent such as `user: &user` instead).

<a name="replicating-models"></a>
### Replicating models

When you want to create a new record that shares most of its attributes with an existing model, such as duplicating a shipping address as a billing address, spread `..shipping.replicate()` at the end of `Create` and override only the fields that differ:

```go
shipping, err := database.Create(ctx, &Address{
	Kind:     "shipping",
	Line1:    "123 Example Street",
	City:     "Victorville",
	State:    "CA",
	Postcode: "90001",
})

billing, err := database.Create(ctx, shipping.Replicate().Set("kind", "billing"))
```

The new row receives a fresh primary key and timestamps, and any fields before `..shipping.replicate()` override the copied columns. Loaded relationships from `shipping` are not copied because related rows such as orders remain linked to the original row; [load them](model-relationships.md#loading-into-models-you-already-have) on the new model when needed. A create builder also accepts the copy via `.fill(shipping.replicate())`.

To exclude specific columns from the copy so they fall back to their database defaults or `NULL`, chain `.except(...)` with an array (for columns of one type) or a tuple (for mixed types). For example, this handler duplicates a flight without copying its last flight time or pilot:

```go
func Duplicate(r *httpx.Request, flight models.Flight) *httpx.Response {
	copy, err := database.Create(r.Context(),
		flight.Replicate().Except("last_flown_at", "last_pilot_id"),
	)

	return httpx.Redirect(r, "flights.show", copy.ID)
}
```

<a name="updating-models"></a>
## Updating models

`update!` modifies an existing model and writes only the columns that changed along with `updated_at`. For example, this handler resolves a post via [route model binding](#route-model-binding) and updates it from a validated form:

```go
type EditPost struct {
	Title string `validate:"required,max:255"`
}

func Update(r *httpx.Request, post *models.Post) *httpx.Response {
	var input EditPost
	validation.Make(r, &input)

	post.Update(r.Context(), map[string]any{
		"published_at": time.Now(),
		"title":        input.Title,
	})

	return httpx.Redirect(r, "posts.show", post.ID)
}
```

Field assignments follow the same rules as `Create`: passing `nil` clears an `*T` column, and passing a related model to a `laravel:"rel:belongs_to"` field such as `user: &other` updates `user_id`. After awaiting, `post` reflects the updated values in memory. If no field values actually changed, Laravel skips the query, hooks, and events completely.

To update multiple records in a single query, check out [Updating many rows](#updating-many-rows).

<a name="updating-only-the-fields-a-request-sends"></a>
### Updating only the fields a request sends

An `*T` field writes `NULL` when omitted from the request. This matches HTML forms, which submit every field and send empty text inputs as `null`. A JSON `PATCH` request or an Inertia form sending only changed fields omits untouched fields, so an `*T` field would clear those columns.

To distinguish omitted fields from explicit `null` values, declare those fields as `Sometimes<T>`. Omitted fields decode as `nil` and are skipped by `..input`, preserving their existing column values, while submitted fields decode as `present`. For a `*T` field, an explicit `null` decodes as `Present(None)` and clears the column. For example, assuming `users` has a nullable `bio` column:

```go
type EditProfile struct {
	Name *string `validate:"required,max:255"`
	Bio  *string `validate:"max:1000"`
}

func Update(r *httpx.Request) *httpx.Response {
	user := auth.User(r)
	var input EditProfile
	validation.Make(r, &input)

	user.Update(r.Context(), input)

	return httpx.RedirectBack(r)
}
```

With this form, sending `{"name": "Taylor"}` updates `name` without touching `bio`, whereas sending `{"bio": null}` clears `bio` without touching `name`.

Validation skips any `Sometimes` field omitted from the request, so `required` on `name` means the value cannot be empty when it is present. To learn more about validation rules and helper methods such as `present()`, check out [Fields a request may leave out](validation.md#fields-a-request-may-leave-out).

`Create` also skips missing `Sometimes` fields so their columns receive database defaults. Omit `Sometimes` on fields that a creation form must always supply.

<a name="incrementing-a-column"></a>
### Incrementing a column

Counters such as a post's view count are frequently updated by concurrent requests. Using `+=` or `-=` inside `update!` emits an atomic database update (such as `views = views + 1`) so concurrent increments never overwrite each other, and updates the in-memory model afterward:

```go
post.Increment(ctx, "views", 1)
post.Decrement(ctx, "votes", 1)
```

`+=` and `-=` work on integer, floating-point, and `Decimal` columns. You may also call `post.Increment(ctx, "views", 1)` or `post.Decrement(ctx, "votes", 1)` directly.

<a name="building-an-update-in-steps"></a>
### Building an update in steps

Just as `database.Query[Post](ctx).New()` builds an insert dynamically, `post.update()` returns a builder exposing a setter for every column along with `fill`, `increment`, and `decrement`. For example, this code updates a post from a form and clears `published_at` when saving it as a draft:

```go
update := post.NewUpdate().Fill(input)

if input.Draft {
	update.Set("published_at", nil)
}

err := update.Save(ctx)
```

Because an `*T` column's setter accepts multiple optional types, annotate `nil` with its inner type (such as `nil`).

<a name="updating-many-rows"></a>
### Updating many rows

When you need to apply the same change to every record matching a query, such as publishing all of a user's drafts, pass the query to `update!` instead of a single model to execute one bulk `UPDATE` statement without loading rows into memory:

```go
func PublishDrafts(r *httpx.Request) *httpx.Response {
	user := auth.User(r)

	database.Query[Post](r.Context()).
		Where("user_id", user.ID).
		WhereNull("published_at").
		Update(map[string]any{"published_at": time.Now()})

	return httpx.RedirectBack(r)
}
```

`update!` returns the number of affected rows. Fields work like single-model updates, so misspelled columns and mismatched types fail to compile, and `views += 1`, `..input`, and `user: &editor` all work. Laravel also updates `updated_at` automatically unless you set it explicitly:

```go
database.Query[Post](ctx).Where("user_id", oldAuthor.ID).Update(map[string]any{"user_id": newAuthor.ID})

database.Query[Post](ctx).WhereNotNull("published_at").Increment("views", 1)
```

Because bulk query updates never instantiate models, they do not run [hooks](#hooks) or dispatch [events](#events). When listeners must receive events for each changed record, load the models and update them individually.

You may also pass a relationship query to `update!`, including `laravel:"rel:belongs_to_many"` relationships, or build a bulk update dynamically with `update()`, `increment`, and `decrement`:

```go
post.Tags().Update(ctx, map[string]any{"featured": true})

database.Query[Post](ctx).
	WhereNull("published_at").
	Update(map[string]any{"published_at": time.Now()})

database.Query[Post](ctx).
	WhereNotNull("published_at").
	Increment("views", 1)
```

For writes that typed setters cannot express, such as updating a single JSON path or computing a column from another column in SQL, call `UpdateValues` with `map[string]any`. Your query's filters, table, connection, and `updated_at` timestamp still apply, though column names and value types are not checked at compile time:

```go
database.Query[Post](ctx).
	Where("votes", ">", 100).
	UpdateValues(map[string]any{
		"options->theme": "dark",
		"score": database.Raw("votes * 2"),
	})
```

Models also provide `UpdateValues`, which updates the row and reloads it like [`refresh`](#reloading-from-the-database) so the model reflects database-written columns:

```go
post.UpdateValues(ctx, map[string]any{"options->theme": "dark"})
```

<a name="reloading-from-the-database"></a>
### Reloading from the database

If another request, listener, or bulk query updates a record after you loaded it, use `fresh` to fetch a brand-new `*Post` from the database (returning `nil` if the row was deleted), or `refresh` to reload the existing model and any [loaded relationships](model-relationships.md#eager-loading) in place:

```go
latest, err := post.Fresh(ctx)

err = post.Refresh(ctx)
```

<a name="deleting-models"></a>
## Deleting models

Call `delete` on a model to remove its row from the database. Because `delete` consumes the model by value, Go prevents you from accidentally using the deleted model afterward:

```go
err := post.Delete(ctx)
```

If you already know the primary keys of the records to delete, such as IDs selected in a bulk action, pass them to `destroy`. It loads each model before deleting it so [hooks](#hooks) and [events](#events) still run, and returns the number of deleted records:

```go
deleted, err := database.Destroy[Post](ctx, []any{1, 2, 3})
```

To delete matching rows directly in SQL without loading them, call `delete` on a query. It returns the number of deleted rows and, like [bulk updates](#updating-many-rows), skips hooks and events:

```go
deleted, err := database.Query[Post](ctx).Where("votes", 0).Delete()
```

Note that calling `post.tags().delete()` on a `laravel:"rel:belongs_to_many"` relationship deletes the `Tag` rows themselves; to only unlink tags from the post, call [`detach`](model-relationships.md#attaching-and-syncing-join-rows) instead.

Model query deletes also support `OrderBy` and `limit`, making it easy to prune old rows in bounded batches. For example, this query deletes the 1,000 oldest posts:

```go
deleted, err := database.Query[Post](ctx).Oldest().Limit(1000).Delete()
```

[Bulk updates](#updating-many-rows) support `OrderBy` and `limit` as well. For example, this query publishes the ten oldest drafts:

```go
drafts := database.Query[Post](ctx).WhereNull("published_at").Oldest().Limit(10)

drafts.Update(map[string]any{"published_at": time.Now()})
```

<a name="serializing-models"></a>
## Serializing models

Because `laravel:"model"` implements `json.Marshaler` automatically, you can return models directly from JSON endpoints (`Json(post)`) or pass them to Inertia pages (`props! { post }`) and views (`data! { post }`). By default, every column on your struct is included in the serialized output.

To hide a column from serialized responses, such as an internal note or billing identifier, annotate it with `json:"-"` (or `json:"-"` if the model also implements `Deserialize`):

```go
type User struct {
	ID            int64
	Name          string
	Email         string
	Password      hash.PasswordHash `json:"-"`
	RememberToken *auth.Token       `json:"-"`
	ApiSecret     *crypt.Encrypted  `json:"-"`
	InternalNotes *string           `json:"-"`
}
```

Sensitive wrapper types (`PasswordHash`, `RememberToken`, and `Encrypted<T>`) deliberately do not implement `json.Marshaler`, and `laravel:"model"` rejects them at compile time unless they are marked `json:"-"`, preventing secrets from leaking to the frontend by accident.

A few fields are skipped automatically without any attribute:

- **Unloaded relationships:** `BelongsTo`, `HasOne`, `HasMany`, and other relationship fields are omitted from JSON unless you eager-load them with `with` (and relationship aggregates such as `posts_count` appear only when requested with `WithCount`).
- **Framework metadata:** Internal fields added by `laravel:"model"`, such as the database connection the record was loaded from, are always skipped.

Standard encoding/json attributes also work on models: use `json:"name"` on a column, `json:"camelCase"` on the struct (which renames columns, loaded relationships, and relationship aggregates), or `omitempty` to omit `nil` values. Derive `Deserialize` on a model only when you need to deserialize it back from JSON, such as when storing it in the [cache](cache.md).

When an endpoint needs a different JSON shape than your model, such as exposing extra fields only to administrators or including computed properties, define a dedicated response struct implementing `json.Marshaler` and return it with `Json`:

```go
type PublicProfile struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func (u User) ToPublic() PublicProfile {
	return PublicProfile{ID: u.ID, Name: u.Name}
}

func Show(r *httpx.Request, user models.User) *httpx.Response {
	return httpx.JSON(user.ToPublic())
}
```

<a name="hooks"></a>
## Hooks

Some invariants should apply to every write of a model regardless of where it originates, such as keeping an article's slug in sync with its title or preventing edits to locked articles. Model hooks run before a model write executes and may mutate the pending values or return an error to abort the operation. Annotate the model with `laravel:"hooks"` and implement `Hooks`. Every method has a default no-op implementation, so implement only the hooks you need:

```go
func (a *Article) Creating(ctx context.Context) error {
	if a.Title != "" {
		a.Slug = str.Slug(a.Title)
	}
	return nil
}

func (a *Article) Updating(ctx context.Context, changes database.Changes) error {
	if changes.Changed("title") {
		if a.Locked {
			return httpx.Abort(409)
		}
		a.Slug = str.Slug(a.Title)
	}
	return nil
}

func (a *Article) Deleting(ctx context.Context) error {
	if a.Locked {
		return httpx.Abort(409)
	}
	return nil
}
```

| Hook | Receives | Runs |
| --- | --- | --- |
| `creating` | A `Draft` of the columns about to be inserted | Before an insert |
| `updating` | The model with its changes, and the `Changes` | Before an update. The update also writes the changes the hook makes to the model |
| `deleting` | The model | Before the delete |

Because no model instance exists before an insert, `creating` receives a `Draft` instead of `*Self`. Call `draft.get(column)` to inspect a pending column value (returning `*T`) and `draft.set(column, value)` to modify it. Implementing both `creating` and `updating` keeps `slug` in sync when a record is inserted and whenever its title changes.

<a name="events"></a>
## Events

After each single-model write, Laravel dispatches a `Created<M>`, `Updated<M>`, or `Deleted<M>` [event](events.md) from `database`. Register a listener to react to model writes without coupling side effects to your handlers, such as sending a welcome email whenever a new user signs up:

```go
// listeners/send_welcome_email.go
func SendWelcomeEmail(event events.Created[models.User]) error {
	user := event.Model
	// Send the welcome email...
	return nil
}
```

Every model event exposes the affected record on `event.model`. Inside a [transaction](database.md#transactions), model event listeners wait until the transaction commits and are skipped if it rolls back, preventing emails from going out for failed sign-ups. To run a listener synchronously inside the transaction instead so its own database writes roll back together, annotate it with [`events.Listen`](events.md#running-listeners-in-the-transaction).

`Updated` events also include `event.changes`, detailing which columns changed during the update:

```go
func VerifyNewEmail(event events.Updated[models.User]) error {
	if event.Changes.Changed("email") {
		previous := event.Changes.Old("email").(string)
		// Notify...
	}
	return nil
}
```

Use `changes.new(column)` to inspect the updated value, or iterate over `changes` to receive each changed column's name alongside its previous and new values (useful for writing audit logs).

To handle an event asynchronously on a queue worker, mark the listener [`events.Queue`](events.md#queued-listeners). Laravel serializes only the model's key and reloads the record when the job runs. In a queued listener, `changes` tracks changed column names without their values, so inspect it with `changes.has(column)` or `changes.columns()`. Queued listeners cannot subscribe to `Deleted` because the record no longer exists in the database. [Queued jobs](queues.md#models-in-jobs) serialize and reload models using the same key-based lookup.

<a name="muting-events"></a>
### Muting events

To perform a write without dispatching model events (for example, inside a seeder that shouldn't send emails), chain `quietly()` on a create or update, or call `DeleteQuietly()`:

```go
database.CreateQuietly(ctx, &Post{Title: "Hello", UserID: user.ID})
post.UpdateQuietly(ctx, map[string]any{"views": database.Raw("views + 1")})
post.DeleteQuietly(ctx)
```

To mute model events across multiple operations, wrap the asynchronous block in `database.WithoutEvents`. Model hooks still execute inside the block, so implemented fields such as slugs are still populated:

```go
database.WithoutEvents(ctx, func(ctx context.Context) error {
	database.Create(ctx, &User{Name: "Taylor", Email: "taylor@laravel.com"})
	database.Create(ctx, &User{Name: "Abigail", Email: "abigail@laravel.com"})
	return nil
})
```

<a name="which-writes-run-hooks-and-events"></a>
### Which writes run hooks and events

Hooks and events run only for writes that operate on model instances. Bulk query writes, `insert`, and `upsert` modify rows directly in SQL without hydrating models, so they skip both:

| Write | Hooks | Event |
| --- | --- | --- |
| `Create`, `create`, lists, related models, and creates through a relationship | `creating` for each row | `Created` for each row |
| `FirstOrCreate` and `UpdateOrCreate` | `creating` on insert, `updating` on update | `Created` on insert, `Updated` on update |
| `update!`, `update`, `increment`, and `decrement` | `updating` | `Updated` |
| `delete` and `destroy` | `deleting` | `Deleted` for each model |
| `insert`, `upsert`, `UpdateValues`, and `update!`, `update`, and `delete` on a query | None | None |

<a name="testing"></a>
## Testing

In your tests, seed records with [factories](factories.md), exercise your routes, and verify database state with the [database assertions](testing.md#database-assertions). Enable [`RefreshDatabase`](testing.md#refreshing-the-database) so every test runs against a clean migrated schema:

```go
// tests/posts_test.go
func TestUsersCanDeleteTheirPosts(t *testing.T) {
	app := foundation.New()
	user := factory.Create[User](ctx)
	post := factory.For("User", user).Create[Post](ctx)

	app.ActingAs(user).Delete(fmt.Sprintf("/posts/%d", post.ID)).
		AssertRedirect().
		AssertModelMissing(post)
}
```

Because auto-increment sequences continue incrementing across tests, assert against the keys returned by the models you created rather than hard-coded IDs like `1`.

To learn more about database assertions, refreshing and seeding test databases, and testing model events, check out the [testing guide's database testing section](testing.md#testing-the-database).
