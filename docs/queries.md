> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Database: Query Builder

- [Introduction](#introduction)
- [Running queries](#running-queries)
    - [Retrieving rows](#retrieving-rows)
    - [Aggregates](#aggregates)
    - [Chunking and streaming](#chunking-and-streaming)
- [Select statements](#select-statements)
- [Conditions](#conditions)
    - [Comparing columns and values](#comparing-columns-and-values)
    - [Combining conditions](#combining-conditions)
    - [Lists and ranges](#lists-and-ranges)
    - [Subqueries and exists](#subqueries-and-exists)
    - [JSON columns](#json-columns)
    - [Dates](#dates)
    - [Full-text search](#full-text-search)
    - [Vector similarity](#vector-similarity)
- [Ordering, grouping, limit, and offset](#ordering-grouping-limit-and-offset)
- [Conditional clauses](#conditional-clauses)
- [Joins](#joins)
- [Unions](#unions)
- [Raw expressions](#raw-expressions)
- [Inserts](#inserts)
    - [Upserts](#upserts)
- [Updates](#updates)
- [Deletes](#deletes)
- [Connections and transactions](#connections-and-transactions)
    - [Pessimistic locking](#pessimistic-locking)
- [Debugging](#debugging)

<a name="introduction"></a>
## Introduction

Most database interactions come down to reading and writing rows: listing recent posts, counting orders, or archiving inactive records. The query builder lets you build these queries fluently in Go and decode typed rows back.

Laravel generates the SQL for your active database driver, binds all values as parameters, and runs the query across PostgreSQL, MySQL, MariaDB, and SQLite using the same connections, read replicas, and transactions as [raw queries](database.md#raw-queries). Because [models](models.md) build on the query builder, the reads, updates, and deletes on this page apply to model queries as well.

You may use `db.Table` to begin a query for a table. It returns a fluent query builder, allowing you to chain constraints onto the query before retrieving the results with `get`. For example, this handler lists the ten most recent active users:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/db"
	"github.com/deonthomasgy/laravel-go/framework/httpx"
)

type User struct {
	ID    int64  `db:"id" json:"id"`
	Name  string `db:"name" json:"name"`
	Email string `db:"email" json:"email"`
}

func Index(r *httpx.Request) *httpx.Response {
	var users []User
	err := db.Table("users").
		Where(db.Col("active").Eq(true).And(db.Col("votes").Gt(100))).
		OrderBy(db.Col("created_at").Desc()).
		Limit(10).
		Get(&users)

	if err != nil {
		return httpx.JSONError(err, 500)
	}

	return httpx.JSON(users)
}
```

A query is an ordinary Go value. You may store it, return it from a function, and clone it. Nothing reaches the database until you await a method such as `get`, `count`, or `update`, and running a query only borrows it, so one query can count rows and then fetch them:

```go
import "context"

func Example(ctx context.Context) any {
active := db.Table("users").Filter(db.Col("active").Eq(true))

total, err := active.Count(ctx)
var users []User
err = active.OrderBy("id").Limit(20).Get(ctx, &users)

return nil
}
```

<a name="running-queries"></a>
## Running queries

<a name="retrieving-rows"></a>
### Retrieving rows

`get` maps every row with [`db.FromRow`](database.md#mapping-rows-to-structs), so a query returns structs, or single values when it selects one column:

| Method | Returns |
| --- | --- |
| `Get(&v)` | Every row, as `[]T` |
| `First(&v)` | The first row, or `nil` |
| `Find(&v, id)` | The row whose `id` column equals `id`, or `nil` |
| `Sole(&v)` | The only matching row. Fails with a `404` when no row matches, and a `500` when several do |
| `Value(&v, column)` | One column of the first row, or `nil` |
| `Pluck(&v, column)` | One column of every row, as `[]T` |
| `exists()` | Whether any row matches |

Specify the row type with a type annotation or turbofish, such as `First(&user)`:

```go
import "context"

func Example(ctx context.Context) any {
var user User
found, err := db.Table("users").Find(ctx, &user, 42)

var email string
found, err = db.Table("users").
    Filter(db.Col("name").Eq("Taylor")).
    Value(ctx, &email, "email")

var titles []string
err = db.Table("posts").
    Filter(db.Col("featured").Eq(true)).
    Pluck(ctx, &titles, "title")

return nil
}
```

To turn a missing row into a `404` response, use `Abort` from the prelude:

```go
func Show(r *httpx.Request) *httpx.Response {
	id := r.Param("id")
	var user User
	found, err := db.Table("users").Find(&user, id)
	if err != nil || !found {
		return httpx.Abort(404)
	}

	return httpx.JSON(user)
}
```

You may also decode rows into a tuple, matching the selected columns in order. For example, you can select two columns as pairs and collect them into a `map`:

```go
type Pair struct {
	Name  string
	Title string
}

func Example(ctx context.Context) error {
	var results []Pair
	if err := db.Table("roles").
		Select("name", "title").
		Get(ctx, &results); err != nil {
		return err
	}

	titles := make(map[string]string)
	for _, row := range results {
		titles[row.Name] = row.Title
	}
	return nil
}
```

<a name="aggregates"></a>
### Aggregates

`count` returns a `u64`, and `avg` returns `*float64`. `min`, `max`, and `sum` are generic over the column's decoded type and return `*T` (for any type implementing [`db.Decode`](database.md#mapping-rows-to-structs)), returning `nil` when no rows match:

```go
import "context"

import "github.com/deonthomasgy/laravel-go/framework/numeric"
func Example(ctx context.Context) any {
users, err := db.Table("users").Count(ctx)

var highest int64
found, err := db.Table("users").Max(ctx, &highest, "votes")

var revenue numeric.Decimal
found, err = db.Table("orders").
    Filter(db.Col("status").Eq("paid")).
    Sum(ctx, &revenue, "total")

var rating float64
found, err = db.Table("reviews").Avg(ctx, &rating, "stars")

return nil
}
```

A `sum` of integers decodes into `i64` or `Decimal`, and a sum of decimals into `Decimal`. To count distinct values, select `db.Col("user_id").CountDistinct()`.

<a name="chunking-and-streaming"></a>
### Chunking and streaming

When you need to work through thousands of rows, you don't want them all in memory at once. `ChunkByID` returns a stream of pages of rows, ordered by an integer key. Each page starts after the last key of the previous one, so the loop may update or delete the rows it reads:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/db"
)

pages := db.Table("users").
	Where(db.Col("active").Eq(false)).
	ChunkByID(100, "id")

for pages.Next() {
	var users []User
	pages.Scan(&users)

	var ids []int64
	for _, user := range users {
		ids = append(ids, user.ID)
	}

	db.Table("users").
		Where(db.Col("id").In(ids)).
		Update(db.Values{"archived": true})
}
```

The query must select the key column. To iterate from highest to lowest key, pass `col("id").desc()` instead of `"id"`. `LazyByID` takes the same arguments and yields one row at a time while still querying one page at a time:

```go
newestFirst := db.Table("users").LazyByID(500, db.Col("id").Desc())

for newestFirst.Next() {
	var user User
	newestFirst.Scan(&user)
	fmt.Printf("%d: %s\n", user.ID, user.Name)
}
```

`chunk(size)` pages with a limit and an offset instead, so the query needs an `OrderBy`. Use it only when the loop doesn't change which rows match. `cursor` streams every row of one query and holds its connection until the stream ends.

<a name="select-statements"></a>
## Select statements

You may not always want to select every column from a database table. Use `select` to specify the columns you need (including optional `as` aliases), `AddSelect` to append more columns to an existing select clause, and `distinct` to return only unique rows:

```go
users := db.Table("users").
	Select("id", "users.name as author").
	AddSelect("email").
	Distinct()
```

An array holds items of one type. To mix names and expressions, pass a tuple:

```go
totals := db.Table("orders").
	Select("user_id", db.Col("total").Sum().Alias("lifetime_total")).
	GroupBy("user_id")
```

> [!WARNING]
> Although Laravel quotes every table and column name to prevent SQL injection, passing untrusted request input as a column name can still expose columns users shouldn't be able to read or sort by. Always validate user-supplied column names against an explicit allowlist before passing them to a query.

<a name="conditions"></a>
## Conditions

<a name="comparing-columns-and-values"></a>
### Comparing columns and values

`filter` restricts the query to rows matching a condition. Build conditions using `col` and a comparison method:

```go
db.Table("users").Where(db.Col("votes").Ge(100))
```

| Method | SQL |
| --- | --- |
| `eq`, `ne` | `=`, `<>` |
| `lt`, `le`, `gt`, `ge` | `<`, `<=`, `>`, `>=` |
| `like` | `like`, or `ilike` on PostgreSQL |
| `StartsWith`, `EndsWith`, `contains` | `like` with `%` and `_` escaped automatically |
| `LikeCaseSensitive` | `like`, or `glob` on SQLite |
| `In`, `NotIn` | `in (...)`, `not in (...)` |
| `IsNull`, `IsNotNull` | `is null`, `is not null` |
| `between` | `between ... and ...` |

The argument of a comparison is a value, so a string there is a bound parameter. To compare two columns, wrap the other column in `col` too:

```go
db.Table("posts").Where(db.Col("updated_at").Gt(db.Col("created_at")))
```

`like` matches a pattern, ignoring case with each database's default settings. For literal prefix, suffix, or substring matching against user input, use `StartsWith`, `EndsWith`, or `contains`, which escape `%`, `_`, and `\` automatically.

When case matters, such as for coupon codes, use `LikeCaseSensitive`. It distinguishes `SUMMER25` from `summer25` on every database regardless of the column's collation:

```go
db.Table("coupons").Where(db.Col("code").LikeCaseSensitive("SUMMER%"))
```

On SQLite, its pattern must be a value, such as a string, rather than another column.

`IsNull` and `IsNotNull` check for `NULL` and `NOT NULL`. Comparing with `nil` (such as an `*T` field) also writes `is null`:

```go
db.Table("users").Where(db.Col("email_verified_at").IsNotNull())
```

In SQL, `db.Col("team_id").Ne(2)` leaves out rows where `teamID` is `NULL`. When you want those rows included, use `IsDistinctFrom`, which treats `NULL` as a value of its own:

```go
import "context"

func Example(ctx context.Context) any {
var teamID *int64 = ptrInt64(2)

db.Table("users").Filter(db.Col("team_id").IsDistinctFrom(teamID))

return nil
}
```

For database-specific or custom operators that don't have a dedicated method, such as PostgreSQL's regex operator (`~*`), pass a [`db.Raw`](#raw-expressions) condition to `filter`:

```go
db.Table("users").Where(db.Raw("email ~* ?", pattern))
```

<a name="combining-conditions"></a>
### Combining conditions

Combine conditions with `&` for `and`, `|` for `or`, and `!` for `not`. Operator precedence matches SQL, so `a & b | c` evaluates as `(a and b) or c`, and you may wrap sub-expressions in parentheses to group conditions explicitly:

```go
import "time"

since, _ := time.Parse(time.RFC3339, "2026-10-01T00:00:00Z")

posts := db.Table("posts").
	Where(db.Col("published").Eq(true)).
	Where(
		db.Col("status").Eq("featured").
			Or(db.Col("votes").Ge(50).And(db.Col("created_at").Gt(since))),
	)
```

```sql
select * from "posts"
where "published" = $1
  and ("status" = $2 or ("votes" >= $3 and "created_at" > $4))
```

Multiple `filter` calls are combined with `and`, and each call is wrapped in its own parentheses in the generated SQL. Because each call is isolated this way, an `or` (`|`) inside one `filter` call will never bypass constraints added by another `filter` call.

A condition is a value, so you may name it, pass it to a function, and build it in a loop. `db.Any` and `db.All` combine a list of conditions, and `filter` skips `nil` values, which is handy when building search forms with optional filters:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/db"
	"github.com/deonthomasgy/laravel-go/framework/httpx"
)

type UserSearch struct {
	Role  *string `validate:"anyone"`
	Name  *string
	Email *string
}

func Index(r *httpx.Request, search UserSearch) *httpx.Response {
	var terms []db.Condition
	if search.Name != nil {
		terms = append(terms, db.Col("name").Contains(*search.Name))
	}
	if search.Email != nil {
		terms = append(terms, db.Col("email").Contains(*search.Email))
	}

	var users []User
	query := db.Table("users").
		When(search.Role != nil, func(q *db.Builder) {
			q.Where(db.Col("role").Eq(*search.Role))
		}).
		When(len(terms) > 0, func(q *db.Builder) {
			q.Where(db.Any(terms...))
		})

	err := query.Get(&users)
	if err != nil {
		return httpx.JSONError(err, 500)
	}

	return httpx.JSON(users)
}
```

The handler checks for an empty list before it filters, because `db.Any` of no conditions matches no rows, while an empty search form should show everyone. `db.All` of no conditions matches every row.

<a name="lists-and-ranges"></a>
### Lists and ranges

`In` and `NotIn` take an array, a `[]T`, a slice, or a reference to one. An empty `In` list matches no rows, and an empty `NotIn` list matches every row:

```go
ids := []int{3, 7, 42}

db.Table("users").Where(db.Col("id").In(ids))
db.Table("posts").Where(db.Col("status").NotIn("draft", "archived"))
```

`between` takes an inclusive range. Its bounds may be values or columns:

```go
db.Table("users").Where(db.Col("votes").Between(1, 100))
db.Table("patients").Where(db.Col("weight").Between(db.Col("min_weight"), db.Col("max_weight")))
```

<a name="subqueries-and-exists"></a>
### Subqueries and exists

You may pass another query directly into `In` to filter against a subquery's results, or pass a scalar subquery anywhere a comparison expects a value:

```go
userID := 42

following := db.Table("follows").
	Select("followed_id").
	Where(db.Col("follower_id").Eq(userID))

feed := db.Table("posts").Where(db.Col("user_id").In(following))

largest := db.Table("orders").Select(db.Col("total").Max())

biggestOrders := db.Table("orders").Where(db.Col("total").Eq(largest))
```

When you want to put a subquery or a plain value on the left side of a comparison, wrap it in `db.Expr`. For example, this query retrieves all users whose plan is named `"Pro"`:

```go
plan := db.Table("plans").
	Select("name").
	Where(db.Col("plans.id").Eq(db.Col("users.plan_id")))

proUsers := db.Table("users").Where(db.Expr(plan).Eq("Pro"))
```

To select a subquery's value as a column, give it a name with `alias`. For example, this query selects each user's name along with their total number of posts as `posts_count`:

```go
posts := db.Table("posts").
	Select(db.Col("*").Count()).
	Where(db.Col("posts.user_id").Eq(db.Col("users.id")))

users := db.Table("users").Select("name", posts.Alias("posts_count"))
```

If you want to keep all of the table's columns and append the subquery as an extra column, pass the subquery to `AddSelect`:

```go
users := db.Table("users").AddSelect(posts.Alias("posts_count"))
```

To sort rows by a subquery's value, call `asc` or `desc` on the subquery inside `OrderBy`. For example, this query lists users by their most recent login, starting with the user who logged in last:

```go
lastLogin := db.Table("logins").
	Select(db.Col("created_at").Max()).
	Where(db.Col("logins.user_id").Eq(db.Col("users.id")))

users := db.Table("users").OrderBy(lastLogin.Desc())
```

`db.Exists` matches rows for which a subquery returns at least one row, and you may reference the outer query's columns with `col`. For example, this query retrieves every user who has placed at least one order:

```go
customers := db.Table("users").
	Where(db.Exists(db.Table("orders").Where(db.Col("orders.user_id").Eq(db.Col("users.id")))))
```

<a name="json-columns"></a>
### JSON columns

Use `->` in a column name to read inside a JSON column, and `[n]` for an array element:

```go
db.Table("users").Where(db.Col("options->language").Eq("en"))
db.Table("users").Where(db.Col("options->languages[0]").Eq("en"))
db.Table("users").Where(db.Col("options->notifications->mentions").Eq(true))
```

Compare with the type the document holds: a number for a JSON number, and a string for a JSON string. On SQLite, `col("options->size").eq("3")` doesn't match `{"size": 3}`.

You may also query JSON arrays and object keys using `JSONContains`, `JSONHasKey`, and `JSONLength`. Like other conditions, `JSONContains` and `JSONHasKey` may be negated with `!`:

```go
db.Table("users").Where(db.Col("options->languages").JSONContains("en"))
db.Table("users").Where(db.Col("options->languages").JSONContains([]string{"en", "de"}))
db.Table("users").Where(db.Col("options->theme").JSONHasKey().Not())
db.Table("users").Where(db.Col("options->languages").JSONLength().Gt(1))
```

On PostgreSQL, MySQL, and MariaDB, `JSONContains` can also match partial JSON objects, such as `db.Col("options").JSONContains(map[string]any{"theme": "dark"})`. SQLite supports only single values and arrays of values, so passing a JSON object returns an error.

A selected JSON path decodes into a `string` when it holds text. PostgreSQL, MySQL, and MariaDB return extracted JSON numbers and booleans as text, whereas SQLite returns them as numbers (`1` or `0` for booleans), so compare non-text JSON values in a condition rather than selecting them directly.

<a name="dates"></a>
### Dates

You may extract part of a date or timestamp column using `date`, `time`, `year`, `month`, or `day` to filter or select by that component:

```go
import "github.com/deonthomasgy/laravel-go/framework/db"

halloween, _ := time.Parse("2006-01-02", "2026-10-31")

db.Table("orders").Where(db.Col("created_at").Date().Eq(halloween))
db.Table("orders").Where(db.Col("created_at").Year().Eq(2026))
```

Many date conditions compare with the current time, such as the invoices that are overdue or the orders placed today. `IsPast` and `IsFuture` compare a column with `foundation.Now()`. `IsToday`, `IsBeforeToday`, and `IsAfterToday` compare its date with today's date:

```go
db.Table("invoices").Where(db.Col("due_at").IsPast().And(db.Col("paid_at").IsNull()))
db.Table("orders").Where(db.Col("created_at").IsToday())
db.Table("events").Where(db.Col("starts_at").IsAfterToday())
```

Negate a condition with `!` to include the present: `db.Col("starts_at").IsFuture().Not()` matches events that start now or earlier, and `db.Col("due_at").IsBeforeToday().Not()` matches invoices due today or later. Rows with a `NULL` value in the date column are excluded even when the condition is negated.

These helpers evaluate against Laravel's application clock in UTC when the condition is built. When you need "today" in a specific user's timezone, query the range between the start and end of their day instead:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/foundation"
	"time"
)

start := foundation.Now().In("America/Chicago").StartOfDay()
end := start.Add(24 * time.Hour)

db.Table("orders").Where(db.Col("created_at").Ge(start).And(db.Col("created_at").Lt(end)))
```

<a name="full-text-search"></a>
### Full-text search

A `like` condition gets slow on large text columns and can't rank its matches. For a search box over articles or posts, use a full-text search instead. `db.Search(columns, terms)` is a condition that matches rows whose columns contain the search terms as words, not as an exact substring. It runs on PostgreSQL, MySQL, and MariaDB. Filtering by a search does not sort the results, so pass the same search to `OrderBy` if you want the most relevant matches first:

```go
search := db.Search([]string{"title", "body"}, "query builder")

articles := db.Table("articles").Where(search).OrderBy(search).Limit(10)
```

The columns need a full-text index on exactly the searched columns. Create it in a migration with [`table.FullText`](schema.md#creating-indexes), such as `table.FullText("title", "body")`.

You can customize how the database parses search terms by chaining a variety of methods on `db.Search`:

```go
search := db.Search([]string{"title", "body"}, `"query builder" -legacy`).
	Language("english").
	WebSearch()

articles := db.Table("articles").
	Select("title", search.Relevance().Alias("score")).
	Where(search).
	OrderBy(search).
	Limit(10)
```

| Method | Database | Description |
| --- | --- | --- |
| `websearch()` | PostgreSQL | Search engine syntax: quotes for a phrase, `or`, and `-` to exclude a word |
| `phrase()` | PostgreSQL | Match the words next to each other, in order |
| `language(name)` | PostgreSQL | Set the text search configuration (`english` by default) |
| `boolean()` | MySQL, MariaDB | Boolean mode: `+` before a required word, `-` before an excluded one, and `*` after a prefix |
| `expanded()` | MySQL, MariaDB | Expand the search with words from the best matches |
| `relevance()` | PostgreSQL, MySQL, MariaDB | Return the relevance score as an expression you may select |

A query that uses another database's method fails when it runs. PostgreSQL stems words, so "running" finds "run". MySQL doesn't, so search for `run*` with `boolean()` to match word beginnings.

> [!WARNING]
> MySQL's `boolean()` mode fails with a syntax error on ordinary input such as `taylor@example.com` or `C++`. Use it only for terms your application writes. For text from a search box, use the default mode on MySQL, or `websearch()` on PostgreSQL.

<a name="vector-similarity"></a>
### Vector similarity

Vector search finds rows by meaning rather than exact word matches. Store a vector embedding for each row, such as an embedding returned by an AI model, and query for the rows closest to a target embedding. Vector queries run on PostgreSQL with the [pgvector](https://github.com/pgvector/pgvector) extension and on MariaDB 11.7 or later.

To store an embedding, wrap it in `db.Vector`:

```go
import "github.com/deonthomasgy/laravel-go/framework/db"

embedding := []float32{0.12, -0.53, 0.88}

db.Table("documents").
	Insert(db.Values{ "title": "Napa Valley wineries", "embedding": db.Vector(embedding) })
```

`SimilarTo(column, embedding, minSimilarity)` filters to rows whose similarity to the embedding is at least `minSimilarity`, ordering the closest matches first. Cosine similarity ranges from -1 to 1. Vectors pointing in the same direction score 1, perpendicular vectors score 0, and vectors pointing in opposite directions score -1:

```go
import "context"

func Example(ctx context.Context) any {
var documents []Document
err := db.Table("documents").
    SimilarTo("embedding", embedding, 0.4).
    Limit(10).
    Get(ctx, &documents)

return nil
}
```

The embedding you search with must have as many dimensions as the column. For more control, `db.Col("embedding").CosineDistance(embedding)` is an expression you may select, filter, and order by. To read a stored vector back, decode it into `db.Vector`, which you may pass to `SimilarTo` as it is.

<a name="ordering-grouping-limit-and-offset"></a>
## Ordering, grouping, limit, and offset

The `OrderBy` method sorts query results by a given column. Passing a column name sorts in ascending order, or you may pass a `col` expression with `.asc()` or `.desc()` to choose the direction. You may chain multiple `OrderBy` calls to sort by more than one column:

```go
db.Table("users").OrderBy(db.Col("created_at").Desc()).OrderBy("name")
```

`latest` and `oldest` sort by a date column, newest or oldest first, which covers most feeds and activity logs:

```go
db.Table("logins").Latest("created_at").Limit(10)
```

Like `OrderBy`, `latest` and `oldest` also accept column expressions and raw SQL. For example, you might sort forum threads by their most recent reply, falling back to `created_at` when a thread has no replies yet:

```go
db.Table("threads").Latest(db.Raw("coalesce(last_reply_at, created_at)"))
```

To sort rows by a list of values in an order you choose, such as ticket statuses in the order your support team works through them, use `InOrderOf`. Rows whose value isn't in the list come last. The values may be strings, numbers, or enums that implementation `Enum`:

```go
db.Table("tickets").InOrderOf("status", []string{"escalated", "open", "pending"}).OrderBy("id")
```

You may use `db.Random()` to sort rows in random order:

```go
import "context"

func Example(ctx context.Context) any {
var quote string
found, err := db.Table("quotes").OrderBy(db.Random()).Value(ctx, &quote, "body")

return nil
}
```

To remove any existing `OrderBy` clauses from a query and optionally apply a new ordering, call `unordered`:

```go
import "context"

func Example(ctx context.Context) any {
query := db.Table("users").OrderBy("name")

var unorderedUsers []User
err := query.Clone().Unordered().Get(ctx, &unorderedUsers)

var reorderedUsers []User
err = query.Unordered().OrderBy("email").Get(ctx, &reorderedUsers)

return nil
}
```

The `GroupBy` and `having` methods may be used to group query results and filter the resulting groups. Repeat the aggregate expression in `having` rather than referencing its alias, because PostgreSQL does not allow column aliases in `HAVING` clauses:

```go
busyDays := db.Table("orders").
	Select(db.Col("created_at").Date().Alias("day"), db.Col("*").Count().Alias("orders")).
	GroupBy(db.Col("created_at").Date()).
	Having(db.Col("*").Count().Gt(100))
```

You may use `limit` and `offset` to restrict how many rows are returned or skip a given number of rows. The `ForPage(page, perPage)` method sets both at once using 1-based page numbers:

```go
db.Table("users").OrderBy("id").ForPage(3, 15) // limit 15 offset 30
```

To read the current page from the request and generate pagination links automatically, use `paginate` instead. To learn more, check out the [Pagination](pagination.md) guide.

<a name="conditional-clauses"></a>
## Conditional clauses

Sometimes you may want query clauses to apply only when a condition is met, such as filtering by an optional parameter from an incoming request. Use `when` to apply clauses when a boolean is true, and `WhenSome` to apply them when an `*T` contains a value:

```go
onlyVerified := true
perPage := db.Optional(uint64(25))

users := db.Table("users").
	When(onlyVerified, func(q *db.Builder) {
		q.Where(db.Col("email_verified_at").IsNotNull())
	}).
	WhenSome(perPage, func(q *db.Builder, val uint64) {
		q.Limit(val)
	})
```

When several queries share the same constraints, extract them into a helper function that accepts and returns a `db.Builder`:

```go
func Published(query *db.Builder) *db.Builder {
	return query.Filter(db.Col("published").Eq(true).And(db.Col("published_at").IsNotNull()))
}

func Example(ctx context.Context) error {
	posts := Published(db.Table("posts")).Latest("published_at").Limit(10)
	_, err := Published(db.Table("posts")).Filter(db.Col("user_id").Eq(42)).Count(ctx)
	_ = posts
	return err
}
```

<a name="joins"></a>
## Joins

You may join other tables to your query using `join`, `LeftJoin`, and `RightJoin`. Each method accepts a table name (with an optional alias) and a join condition built with the same condition API as `filter`. For example, this query joins orders with their users and any approved refunds:

```go
lines := db.Table("orders as o").
	Join("users as u", db.Col("u.id").Eq(db.Col("o.user_id"))).
	LeftJoin(
		"refunds as r",
		db.Col("r.order_id").Eq(db.Col("o.id")).And(db.Col("r.status").Eq("approved")),
	).
	Select("o.id", "u.email", "r.amount as refunded")
```

For a Cartesian product with no join condition, use `CrossJoin`:

```go
variants := db.Table("sizes").CrossJoin("colors")
```

You may also join against a subquery by giving it an alias with `db.Sub`. For example, this query joins each user with the timestamp of their most recent post:

```go
latest := db.Table("posts").
	Select("user_id", db.Col("created_at").Max().Alias("last_posted_at")).
	GroupBy("user_id")

authors := db.Table("users").
	Join(db.Sub(latest, "latest"), db.Col("latest.user_id").Eq(db.Col("users.id"))).
	Select("users.name", "latest.last_posted_at")
```

You may also pass `db.Sub` to `db.Table` to query directly from a implemented table.

<a name="unions"></a>
## Unions

You may combine the results of two or more queries using `db.Union` (which removes duplicate rows) or `db.UnionAll` (which keeps all rows). Any clauses you chain onto the union, such as `OrderBy`, `limit`, or `filter`, apply to the combined result set:

```go
noFirstName := db.Table("users").Where(db.Col("first_name").IsNull())
noLastName := db.Table("users").Where(db.Col("last_name").IsNull())

users := db.Union(noFirstName, noLastName).OrderBy("id")
```

Each query in the union may define its own ordering and limit. For example, this query returns the three largest orders alongside the three smallest:

```go
largest := db.Table("orders").OrderBy(db.Col("total").Desc()).Limit(3)
smallest := db.Table("orders").OrderBy("total").Limit(3)

extremes := db.UnionAll(largest, smallest)
```

The queries must select the same number of columns. When you combine model queries, such as `db.Union(Post.Query().Where(value), Post.Query().Where(value))`, the union returns models.

<a name="raw-expressions"></a>
## Raw expressions

Sometimes you may need to insert a SQL expression that the query builder does not directly model, such as a window function or custom arithmetic. Use `db.Raw` to embed raw SQL while binding Go variables safely with `{name}` (or spreading a list with `{...name}`), like [`db.Query`](database.md#captured-bindings). You may pass a raw expression wherever the builder expects a condition, value, selected column, ordering, or table:

```go
multiplier, minimum := 1.5, 1000
seasons := []int{2025, 2026}

ranked := db.Table("players").
	Select("name").
	AddSelect(db.Raw("rank() over (order by score desc)").Alias("position")).
	Where(db.Raw("score * ? > ?", multiplier, minimum)).
	Where(db.Raw("season in (?)", seasons)).
	OrderBy(db.Raw("score * ?", multiplier).Desc())
```

Raw orderings sort in ascending order by default, so chain `.desc()` on `db.Raw` instead of writing `DESC` inside the SQL string.

You may combine `db.Raw` conditions with other conditions using `&`, `|`, and `!`. For example, this query retrieves popular posts that are not drafts:

```go
views := 1000

popular := db.Table("posts").Where(db.Raw("views > ?", views).And(db.Col("draft").Eq(false)))
```

When you need to construct raw SQL dynamically at runtime, wrap the string in `AssertSqlSafe` after verifying that it contains no untrusted user input. Laravel embeds the string verbatim without parameter bindings:

```go
latest := true
function := "min"
if latest {
	function = "max"
}

db.Table("posts").Select(
	db.Raw(fmt.Sprintf("%s(created_at)", function)).Alias("at"),
)
```

<a name="inserts"></a>
## Inserts

The write methods below operate directly on database tables via `db.Table`. If you are working with models, use [`Create`, `insert`, and `upsert`](models.md#creating-models) instead so Laravel checks columns and manages timestamps automatically.

Use `insert` with the `db.Values` macro to insert a new row into a table. Write each column as a `column: value` pair, using a quoted string key when a column name is not a valid Go identifier:

```go
db.Table("users").
	Insert(db.Values{
		"name":  "Taylor",
		"email": "taylor@example.com",
		"votes": 0,
	})
```

To insert multiple rows in a single statement, pass an array or `[]T` of `Values` rows that all specify the same columns. The `insert` method returns the number of inserted rows:

```go
db.Table("users").
	Insert([]db.Values{
		{"name": "Taylor", "votes": 0},
		{"name": "Abigail", "votes": 3},
	})
```

When the rows come from a dynamic collection such as a `[]T`, map each item into `Values` and collect into a `[]T`:

```go
func Example(ctx context.Context) error {
	emails := []string{"taylor@example.com", "abigail@example.com", "jess@example.com"}

	var rows []db.Values
	for _, email := range emails {
		rows = append(rows, db.Values{"email": email, "subscribed": true})
	}

	return db.Table("subscribers").Insert(ctx, rows)
}
```

Because each value is sent as a bound parameter, very large batch inserts can hit your database's parameter limit (65,535 on PostgreSQL and MySQL, and 32,766 on SQLite). For large imports, iterate in chunks (such as `chunks of rows`) and run a separate `insert` for each chunk.

If the table has an auto-incrementing ID, use `InsertGetID` to insert a row and immediately retrieve its generated key, passing the key column name as the second argument (on MySQL, this must be the table's auto-increment column):

```go
import "context"

func Example(ctx context.Context) any {
var id int64
err := db.Table("users").InsertGetID(ctx, &id, db.Values{"name": "Taylor"}, "id")

return nil
}
```

To skip rows that would violate a unique constraint, use `InsertOrIgnore`:

```go
db.Table("users").
	InsertOrIgnore([]db.Values{
		{"id": 1, "email": "taylor@example.com"},
		{"id": 2, "email": "abigail@example.com"},
	})
```

> [!WARNING]
> `InsertOrIgnore` may suppress errors other than duplicate keys. For example, MySQL may substitute a default for an invalid value and insert the row. Use `insert` when invalid input must fail the write.

To insert rows directly from the results of another query, use `InsertUsing`. The target column names are populated in the same order as the subquery's selected columns:

```go
inactive := db.Table("users").Select("id", "email").Where(db.Col("active").Eq(false))

db.Table("archived_users").InsertUsing([]string{"user_id", "email"}, inactive)
```

<a name="upserts"></a>
### Upserts

The `upsert` method inserts rows that do not yet exist and updates matching rows that already do. The first argument provides the rows to insert, the second lists the unique columns that identify existing records, and the third lists the columns to update when a matching row is found:

```go
db.Table("flights").
	Upsert(
		[]db.Values{
			{"departure": "Oakland", "destination": "San Diego", "price": 99},
			{"departure": "Chicago", "destination": "New York", "price": 150},
		},
		[]string{"departure", "destination"},
		[]string{"price"},
	)
```

On PostgreSQL and SQLite, the identifying columns must have a unique index. MySQL and MariaDB ignore the list of identifying columns and detect conflicts using every primary or unique index on the table.

When you need to compute updated values from the existing row rather than replacing them outright, pass `Values` as the third argument and reference the incoming values with `db.Excluded(column)`. Qualify existing columns with the table name so PostgreSQL can distinguish them from incoming values. For example, this upsert increments a page's view count when the path already exists:

```go
db.Table("page_views").
	Upsert(
		db.Values{"path": "/", "views": 1},
		[]string{"path"},
		db.Values{"views": db.Col("page_views.views").Add(db.Excluded("views"))},
	)
```

<a name="updates"></a>
## Updates

Use `update` with `db.Values` to modify rows matching your query constraints. It returns the number of affected rows, and each value may be either a literal or a column expression:

```go
db.Table("users").
	Where(db.Col("id").Eq(1)).
	Update(db.Values{"votes": db.Col("votes").Add(1), "name": "Taylor"})
```

For updating numeric columns such as counters or balances, the query builder provides `increment` and `decrement`:

```go
db.Table("users").Where(db.Col("id").Eq(1)).Increment("votes", 5)
```

To update a single field inside a JSON column without overwriting the rest of the document, use `->` syntax in the column key. The parent key along the path must already exist:

```go
db.Table("users").Where(db.Col("id").Eq(1)).Update(db.Values{"options->theme": "dark"})
```

If you want to update an existing record or insert it if no matching record exists, use `UpdateOrInsert`. The first `Values` argument defines the attributes used to locate an existing row, and the second provides the values to update or insert:

```go
db.Table("users").
	UpdateOrInsert(
		db.Values{"email": "taylor@example.com"},
		db.Values{"name": "Taylor", "votes": 2},
	)
```

Because `UpdateOrInsert` checks for a matching row before writing, two concurrent requests may both insert. Prefer [`upsert`](#upserts) when you need atomic conflict handling.

Table-level updates and deletes cannot include joins, `having`, unions, ordering, or limits. If you need to constrain a write using those clauses, filter by a subquery such as `db.Col("id").In(db.Table(value))` instead. [Model queries](models.md#deleting-models) wrap the query in a subquery for you automatically, so they support joins, ordering, and limits directly.

<a name="deletes"></a>
## Deletes

Use `delete` to remove rows matching your query constraints; it returns the number of deleted rows. To remove every row from a table and reset its auto-increment counter, call `truncate`:

```go
db.Table("users").Where(db.Col("votes").Lt(10)).Delete()

db.Table("sessions").Truncate()
```

On PostgreSQL, `truncate` also truncates tables with foreign keys that reference the target table. On SQLite, Laravel deletes the rows and resets the counter in one transaction, so any guards registered with `BeforeStartingTransaction` apply.

<a name="connections-and-transactions"></a>
## Connections and transactions

Queries run against your default database connection unless you select another configured connection with `connection`:

```go
signups, err := db.Table("events").
	Connection("reporting").
	Where(db.Col("kind").Eq("signup")).
	Count()
```

Inside a `db.Transaction` callback, every query builder call on that connection automatically runs within the transaction so all statements commit or roll back together:

```go
from, to, amount := int64(1), int64(2), int64(25)

db.Transaction(func(tx *db.Tx) error {
	tx.Table("accounts").Where(db.Col("id").Eq(from)).Decrement("balance", amount)
	tx.Table("accounts").Where(db.Col("id").Eq(to)).Increment("balance", amount)
	tx.Table("transfers").Insert(db.Values{"from_id": from, "to_id": to, "amount": amount})
	return nil
})
```

When a connection is configured with [read and write replicas](database.md#read-and-write-connections), read queries use a replica automatically. To force a specific query to read from the primary writer instead, chain `UseWriteConnection()` onto the query.

<a name="pessimistic-locking"></a>
### Pessimistic locking

When two concurrent requests read and update the same row, such as an account balance, one write can silently overwrite the other. Inside a transaction, you can prevent race conditions with `LockForUpdate` (which blocks other transactions from modifying or locking the selected rows until your transaction ends) or `SharedLock` (which allows other reads while preventing modifications):

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/db"
	"github.com/shopspring/decimal"
)

id, amount := int64(1), decimal.NewFromInt(25)

db.Transaction(func(tx *db.Tx) error {
	var balance decimal.Decimal
	found, err := tx.Table("accounts").
		Where(db.Col("id").Eq(id)).
		LockForUpdate().
		Value(&balance, "balance")
	if err != nil || !found {
		return db.Abort(404)
	}

	if balance.GreaterThanOrEqual(amount) {
		tx.Table("accounts").Where(db.Col("id").Eq(id)).Decrement("balance", amount)
	}
	return nil
})
```

Locking queries always run against the primary writer connection. SQLite does not support row-level locks, but because it permits only one writer at a time, you can safely retry contested transactions with [`db.TransactionWithAttempts`](database.md#retrying-concurrency-failures).

By default, a locking query waits until conflicting locks are released. Call `SkipLocked()` to omit rows locked by other transactions, which is useful when multiple workers claim jobs from a shared table, or call `NoWait()` to fail immediately when a row is locked. On MySQL, both methods require MySQL 8.0 or later; on MariaDB, `SkipLocked` requires MariaDB 10.6 or later:

```go
import "context"

func Example(ctx context.Context) any {
var nextID int64
found, err := db.Table("exports").
    Filter(db.Col("started_at").IsNull()).
    OrderBy("id").
    SkipLocked().
    Value(ctx, &nextID, "id")

return nil
}
```

<a name="debugging"></a>
## Debugging

To inspect the SQL and bound parameters a query will send to the database without executing it, call `ToSQL`:

```go
sql, err := db.Table("users").Where(db.Col("votes").Gt(100)).ToSQL()

// sql.String() == `select * from "users" where "votes" > $1` (On PostgreSQL)
```

Every executed query is also dispatched to your [query listeners](database.md#query-diagnostics).
