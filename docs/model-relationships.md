> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Database: Model Relationships

- [Introduction](#introduction)
- [Declaring relationships](#declaring-relationships)
    - [Has one and has many](#has-one-and-has-many)
    - [Belongs to](#belongs-to)
    - [Belongs to many](#belongs-to-many)
    - [Has one of many](#has-one-of-many)
    - [Has one through and has many through](#has-many-through)
    - [Filtered relationships](#filtered-relationships)
- [Querying related models](#querying-related-models)
- [Filtering by related rows](#filtering-by-related-rows)
    - [Filtering by the number of related rows](#filtering-by-the-number-of-related-rows)
- [Eager loading](#eager-loading)
    - [Nested eager loading](#nested-eager-loading)
    - [Constraining eager loads](#constraining-eager-loads)
    - [Counting related rows](#counting-related-rows)
    - [Sums, extremes, averages, and existence](#other-aggregate-functions)
    - [Loading into models you already have](#loading-into-models-you-already-have)
    - [Reading loaded relationships](#reading-loaded-relationships)
- [Creating and updating related models](#creating-related-models)
- [Attaching and syncing join rows](#attaching-and-syncing-join-rows)
- [Defining join-row models](#defining-join-row-models)
    - [Accessing join-row attributes](#accessing-join-row-attributes)
    - [Querying join rows directly](#querying-join-rows-directly)
    - [Filtering and ordering by join-row columns](#filtering-by-join-row-columns)
    - [Writing join-row columns](#writing-join-row-columns)
- [Polymorphic relationships](#polymorphic-relationships)
    - [Declaring polymorphic relationships](#declaring-polymorphic-relationships)
    - [Loading polymorphic relationships](#loading-polymorphic-relationships)
    - [Filtering by the model a relationship refers to](#filtering-polymorphic-relationships)
    - [Writing polymorphic relationships](#writing-polymorphic-relationships)
    - [Many-to-many polymorphic relationships](#many-to-many-polymorphic-relationships)
- [Serializing relationships](#serializing-relationships)

<a name="introduction"></a>
## Introduction

Tables are often related to each other: a blog post has an author and many comments. Relationships let you declare these connections on your [models](models.md) once, then load, filter, and create related models without writing join queries by hand.

A relationship is a field on a model registered with an attribute such as `orm:"belongs_to"` or `orm:"has_many"`. For example, this `Post` belongs to a user and has many comments:

```go
// models/post.go
package models

import (
	"time"
	"github.com/deonthomasgy/laravel-go/framework/orm"
)

type Post struct {
	ID          int64      `json:"id"`
	UserID      int64      `json:"user_id"`
	Title       string     `json:"title"`
	Votes       int64      `json:"votes" orm:"default:0"`
	PublishedAt *time.Time `json:"published_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`

	User     *User      `orm:"belongs_to"`
	Comments []*Comment `orm:"has_many"`
}
```

Once a relationship is declared, you can eager-load it when querying the model:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/httpx"
	"github.com/deonthomasgy/laravel-go/framework/inertia"
	"github.com/deonthomasgy/laravel-go/framework/orm"
)

func Show(request *httpx.Request) *httpx.Response {
	id := request.ParamInt("id")
	post, err := orm.Query[Post]().
		With("User", "Comments").
		FindOrFail(id)

	if err != nil {
		return httpx.JSONError(err, 404)
	}

	return inertia.Render(request, "Posts/Show", map[string]any{
		"post": post,
	})
}
```

Relationships are never lazy-loaded behind the scenes. Load the relationships you need up front with `with` (or query them directly through methods such as `post.comments()`), preventing accidental N+1 queries by design.

<a name="declaring-relationships"></a>
## Declaring relationships

Annotate a model field with the relationship attribute and its matching wrapper type (such as `orm:"belongs_to"` with `BelongsTo<User>` or `orm:"has_many"` with `HasMany<Comment>`). Relationship fields are not database columns, and queries return them unloaded by default until you request them through [eager loading](#eager-loading).

<a name="has-one-and-has-many"></a>
### Has one and has many

A `orm:"has_many"` relationship connects a parent model to any number of child records. For example, a user has many posts where each post's `UserID` column stores the user's primary key. By default, Laravel expects the foreign key on the child table to match the parent struct's snake-case name plus `ID` (`UserID` for `User`, `BlogPostID` for `BlogPost`):

```go
// models/user.go
package models

import "github.com/deonthomasgy/laravel-go/framework/orm"

type User struct {
	orm.Authenticatable
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
	// Other fields...

	Posts []*Post `orm:"has_many"`
}
```

A `orm:"has_one"` relationship follows the same naming convention when at most one related row exists per parent, such as a `Profile` with a `UserID` column. Wrap the target type in `*T` (`*Profile`) whenever a record may not exist, because loading a non-optional `HasOne<Profile>` fails if no profile is found:

```go
type Example struct {
Profile model.HasOne[Profile] `rel:"profile"`
}
```

If the foreign key or parent key uses a non-default column name, override them with `foreign_key` and `local_key`. For example, this matches posts whose `author_email` column equals the user's `email`:

```go
type Example struct {
AuthoredPosts model.HasMany[Post] `rel:"authored_posts" foreign_key:"author_email" local_key:"email"`
}
```

<a name="belongs-to"></a>
### Belongs to

A `orm:"belongs_to"` relationship is the inverse of `orm:"has_one"` and `orm:"has_many"`, linking a foreign key column on the current model to another model's primary key. By convention, Laravel appends `ID` to the field name, so `user` reads `UserID`:

```go
import "github.com/deonthomasgy/laravel-go/framework/orm"

type Post struct {
	ID       int64  `json:"id"`
	UserID   int64  `json:"user_id"`
	EditorID *int64 `json:"editor_id"`

	User   *User `orm:"belongs_to"`
	Editor *User `orm:"belongs_to"`
}
```

Use `*User` whenever the foreign key is nullable (like `EditorID` above) or the referenced record might not exist, since eager loading a non-optional `BelongsTo<User>` returns an error if the parent row is missing.

If your table uses non-standard column names, specify them explicitly. `foreign_key` is the column on this model, and `owner_key` is the referenced column on the related model. Here, `author` matches the post's `author_email` column against the user's `email` column:

```go
type Example struct {
Author model.BelongsTo[User] `rel:"author" foreign_key:"author_email" owner_key:"email"`
}
```

<a name="belongs-to-many"></a>
### Belongs to many

Many-to-many relationships connect models in both directions through an intermediate join table. For example, a post may have many tags, and each tag may belong to many posts:

```go
// models/post.go
package models

import "github.com/deonthomasgy/laravel-go/framework/orm"

type Post struct {
	ID int64 `json:"id"`
	// ...

	Tags []*Tag `orm:"belongs_to_many"`
}
```

```go
// models/tag.go
package models

type Tag struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}
```

By default, Laravel determines the join table name by joining both models' snake-case names in alphabetical order with an underscore (so `Post` and `Tag` use `post_tag`), and expects foreign key columns named after each model plus `ID` (`PostID` and `TagID`).

Create the join table in a [migration](migrations.md), adding a unique index on the pair of foreign keys so the same tag cannot be attached to a post twice:

```go
// database/migrations/2026_11_07_120000_create_post_tag_table.go
import "github.com/deonthomasgy/laravel-go/framework/db"

func Migrate(tx *db.Tx) error {
	return tx.Schema().Create("post_tag", func(table *db.Table) {
		table.ForeignID("post_id").Constrained().CascadeOnDelete()
		table.ForeignID("tag_id").Constrained().CascadeOnDelete()

		table.Unique("post_id", "tag_id")
	})
}
```

To customize the join table or column names, pass them as attribute arguments:

```go
type Example struct {
Roles model.BelongsToMany[Role] `rel:"roles" table:"role_user" foreign_join_key:"member_id" related_join_key:"role_id"`
}
```

<a name="has-one-of-many"></a>
### Has one of many

When a model has many related rows, you often need easy access to a single standout record, such as a user's most recent order. Declare a `orm:"has_one,latest_of_many"` relationship alongside the `orm:"has_many"` relationship:

```go
// models/user.go
package models

import "github.com/deonthomasgy/laravel-go/framework/orm"

type User struct {
	ID int64 `json:"id"`
	// ...

	Orders      []*Order `orm:"has_many"`
	LatestOrder *Order   `orm:"has_one,latest_of_many"`
}
```

`latest_of_many` selects the order with the largest primary key, while `oldest_of_many` selects the smallest. Declare the field as `*Order` unless every user is guaranteed to have an order.

To order by a timestamp or other column instead of the primary key, pass the column to `latest_of_many` or `oldest_of_many`:

```go
type Example struct {
LatestOrder model.HasOne[Order] `rel:"latest_order" latest:"placed_at"`
}
```

To select a record by the largest or smallest value of a column, such as a user's largest order by price, use `of_many` with `max` or `min`:

```go
type Example struct {
LargestOrder model.HasOne[Order] `rel:"largest_order" of_many:"price,max"`
}
```

Ties are broken by the larger primary key for `max` and `latest_of_many`, and by the smaller primary key for `min` and `oldest_of_many`. Rows where the ordering column is `NULL` are excluded. `orm:"morph_one"` and `orm:"has_one_through"` accept the same options, such as `orm:"morph_one:Imageable,latest_of_many"`.

A has-one-of-many relationship works like any other `orm:"has_one"` with `with`, `WithCount`, and `HasWhereMorph`. Conditions apply specifically to the single selected row, so this query finds users whose latest order is pending rather than users who have any pending order:

```go
waiting, err := orm.Query[User]().
	HasWhere("LatestOrder", func(q *orm.Builder[Order]) {
		q.Where("status", "pending")
	}).
	With("LatestOrder").
	Get()
```

[Constrained eager loads](#constraining-eager-loads) also apply after the row is chosen: `user.LatestOrder().Where(value)` picks the latest order first and loads it only if it satisfies the filter. If you want the latest order *among* rows matching a condition (such as the latest paid order), declare a [`filter`](#filtered-relationships) on the relationship attribute so the filter runs before the selection.

<a name="has-many-through"></a>
### Has one through and has many through

A through relationship reaches distant rows via an intermediate model. For example, suppose a project has many environments and each environment has many deployments. Even though `deployments` does not reference `projects` directly, a project can query all of its deployments through its environments:

```go
// models/project.go
package models

import "github.com/deonthomasgy/laravel-go/framework/orm"

type Project struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`

	Environments []*Environment `orm:"has_many"`
	Deployments  []*Deployment  `orm:"has_many_through:Environments,Deployments"`
}
```

```go
// models/environment.go
package models

type Environment struct {
	ID        int64  `json:"id"`
	ProjectID int64  `json:"project_id"`
	Name      string `json:"name"`

	Deployments []*Deployment `orm:"has_many"`
}
```

`orm:"has_many_through"` references two existing relationships: the parent's relationship to the intermediate model, followed by the intermediate model's relationship to the target model. Both steps may be `orm:"has_one"`, `orm:"has_many"`, `orm:"morph_one"`, or `orm:"morph_many"` (excluding [has-one-of-many](#has-one-of-many) relationships). Because keys are inherited from those two relationships, through attributes take no key options.

`orm:"has_one_through"` follows the same pattern when at most one related row exists, such as reaching a car's owner through a mechanic's car:

```go
type Example struct {
Car      model.HasOne[Car]        `rel:"car"`
CarOwner model.HasOneThrough[Owner] `rel:"car_owner" through:"Car" relationship:"Owner"`
}
```

To pick one of many rows through the intermediate model, such as a project's latest deployment across all environments, place the [`latest_of_many`](#has-one-of-many) option directly on `orm:"has_one_through"` rather than referencing a `latest_of_many` relationship as the second step:

```go
type Example struct {
LatestDeployment model.HasOneThrough[Deployment] `rel:"latest_deployment" through:"Environments" relationship:"Deployments" latest:"true"`
}
```

A through relationship queries and eager-loads like `orm:"has_many"` or `orm:"has_one"`: `project.deployments` reads loaded deployments, `project.deployments()` builds a query, and `project.Deployments()` works with `with`, `has`, and `WithCount`. Because the query joins the intermediate table, you may also filter on its columns (for example, fetching only deployments in the production environment):

```go
deployments, err := project.Deployments().
	Where("environments.name", "production").
	Get()
```

A through relationship is read-only because it cannot determine which intermediate environment should own a new deployment. Create deployments through their environment instead, such as `create!(environment.deployments() { .. })`. Attempting to create through `project.deployments()` fails before inserting anything and returns an error naming `environment.Deployments()`.

<a name="filtered-relationships"></a>
### Filtered relationships

Sometimes you want a named relationship that exposes only a subset of related rows, such as a user's published posts or admin roles. Pass a `filter` condition to the relationship attribute alongside the unfiltered relationship:

```go
// models/user.go
package models

import "github.com/deonthomasgy/laravel-go/framework/orm"

type User struct {
	ID int64 `json:"id"`
	// ...

	Posts          []*Post `orm:"has_many"`
	PublishedPosts []*Post `orm:"has_many,filter:published"`
}
```

A filtered relationship behaves like any `orm:"has_many"`: `user.PublishedPosts()`, `with`, `WithCount`, `has`, `HasWhereMorph`, and `DoesntHaveWhereMorph` all restrict themselves to matching rows automatically. For example, this query retrieves every user with at least one published post along with those published posts:

```go
authors, err := orm.Query[User]().
	Has("PublishedPosts").
	With("PublishedPosts").
	Get()
```

The `filter` expression uses typed columns as in `query().filter(...)`, so column names and value types are verified at compile time. You may combine conditions with `&` or call a [scope](models.md#scopes) such as `filter:published`. Every relationship attribute except `orm:"morph_to"` supports `filter`.

#### Filtering join-row columns

On `orm:"belongs_to_many"`, `filter` may also constrain columns on the [join row](#defining-join-row-models). For example, this relationship returns only roles where the user's `role_user` membership has `level = "admin"`:

```go
type Example struct {
AdminRoles model.BelongsToMany[Role] `rel:"admin_roles" filter:"memberships.level=admin" pivot:"Membership"`
}
```

#### Creating and updating through filtered relationships

When you create records through a filtered relationship, Laravel automatically populates any columns constrained with `eq` so the inserted row satisfies the filter:

```go
// Automatically sets `approved` to `true`...
comment, err := orm.CreateRelated(post, "ApprovedComments", map[string]any{"body": "Thanks!"})

// Automatically sets `level` to `"admin"` on the join row...
err = user.AdminRoles().Attach(role)
```

Non-equality filters such as `PublishedAt != nil` are not populated automatically, so a post created via `user.PublishedPosts()` remains a draft unless you set `PublishedAt` yourself.

On a filtered `orm:"belongs_to_many"` relationship, write methods (`detach`, `sync`, `toggle`, and `UpdatePivot`) affect only join rows matching the filter, leaving other roles untouched:

```go
// Replaces only the user's admin roles, leaving non-admin roles intact...
err := user.AdminRoles().Sync(input.RoleIDs)
```

Because a user has only one `role_user` row per role, calling `attach` on a role the user already holds at another level violates the unique index. To promote an existing membership instead, update the join row through the unfiltered relationship:

```go
user.Roles().UpdatePivot(role, map[string]any{"level": "admin"})
```

#### Combining filters with other relationships

You may combine `filter` with [has-one-of-many](#has-one-of-many) and [through relationships](#has-many-through):

```go
type Example struct {
// Selects the latest published post...
LatestPublishedPost model.HasOne[Post] `rel:"latest_published_post" latest:"true" filter:"published_at_is_not_null"`

// Fetches comments only on the user's published posts...
PublishedComments model.HasManyThrough[Comment] `rel:"published_comments" through:"PublishedPosts" relationship:"Comments"`
}
```

[Nested route bindings](models.md#nested-models) scoped through a filtered relationship also resolve only matching rows.

<a name="querying-related-models"></a>
## Querying related models

Calling a relationship as a method returns a query builder already scoped to that parent model. For example, `user.posts()` returns a `*orm.Builder[Post]` restricted to that user's posts, supporting every [query builder](queries.md) clause. This handler returns the signed-in user's drafts, newest first:

```go
func Drafts(request *httpx.Request) *httpx.Response {
	user := auth.User[User](request)
	drafts, err := user.Posts().
		WhereNull("published_at").
		OrderByDesc("created_at").
		Get()

	if err != nil {
		return httpx.JSONError(err, 500)
	}

	return httpx.JSON(drafts)
}
```

Counting and deleting related rows follow the same pattern:

```go
count, err := user.Posts().Count()

user.Posts().Where("votes", "<", -10).Delete()
```

Because Laravel wraps each `filter` call in its own parentheses, combining conditions with `|` still restricts results to that user's posts: `user.Posts().Where(orm.Where("votes", ">", 100).Or("title", "Hello"))` will never match another user's post.

On a `orm:"belongs_to_many"` relationship, the method returns `[]*T`, which exposes both [join-table writes](#attaching-and-syncing-join-rows) and shortcuts like `get()` and `count()`. To chain additional query clauses such as `filter` or `OrderBy`, call `query()` first:

```go
post, err := orm.Query[Post]().FindOrFail(1)

tags, err := post.Tags().OrderBy("name").Get()
```

<a name="filtering-by-related-rows"></a>
## Filtering by related rows

You can filter a model query based on whether related records exist using `has`, `HasWhereMorph`, `DoesntHave`, and `DoesntHaveWhereMorph`:

```go
authors, err := orm.Query[User]().Has("Posts").Get()

popular, err := orm.Query[User]().
	HasWhere("Posts", func(q *orm.Builder[Post]) {
		q.Where("votes", ">", 10)
	}).Get()

lurkers, err := orm.Query[User]().DoesntHave("Posts").Get()

unrecognized, err := orm.Query[User]().
	DoesntHaveWhere("Posts", func(q *orm.Builder[Post]) {
		q.Where("votes", ">", 10)
	}).Get()
```

`WhereHas("Posts")` produces the same check as a composable `*orm.Condition`, allowing you to combine it with `|`, `&`, and `!` or nest it inside `HasWhereMorph`. For example, these queries find users who either have a post or a `@laravel.com` address, and users who have at least one post with comments:

```go
users, err := orm.Query[User]().
	WhereHas("Posts").
	OrWhere("email", "like", "%@laravel.com").
	Get()

commented, err := orm.Query[User]().
	HasWhere("Posts", func(q *orm.Builder[Post]) {
		q.WhereHas("Comments")
	}).Get()
```

`WhereHasMorph` builds the condition form of `HasWhereMorph` so you can combine it with `|` or other filters. For example, this finds users who either have a post with more than 10 votes or a `@laravel.com` address:

```go
users, err := orm.Query[User]().
	Where(func(q *orm.Builder[User]) {
		q.WhereHas("Posts", func(pq *orm.Builder[Post]) {
			pq.Where("votes", ">", 10)
		}).OrWhere("email", "like", "%@laravel.com")
	}).Get()
```

<a name="filtering-by-the-number-of-related-rows"></a>
### Filtering by the number of related rows

When checking for at least one related row isn't enough (such as a leaderboard listing authors with three or more posts), use `user.Posts().Count()` and compare it against a number:

```go
prolific, err := orm.Query[User]().
	Has("Posts", ">=", 3).
	Get()
```

To count only related rows matching a condition, use `Has("Posts", func(q *orm.Builder[Post]) { q.Where(value) }, ">=", 3)`. For example, this finds users who have at least three posts with more than 10 votes:

```go
popular, err := orm.Query[User]().
	HasWhere("Posts", func(q *orm.Builder[Post]) {
		q.Where("votes", ">", 10)
	}, ">=", 3).Get()
```

Because count comparisons return a standard `*orm.Condition`, you can combine them with `|` or nest them inside `HasWhereMorph`. These queries find users who have either exactly one post or a `@laravel.com` address, and users who have a post with at least five comments:

```go
users, err := orm.Query[User]().
	Has("Posts", "=", 1).
	OrWhere("email", "like", "%@laravel.com").
	Get()

discussed, err := orm.Query[User]().
	HasWhere("Posts", func(q *orm.Builder[Post]) {
		q.Has("Comments", ">=", 5)
	}).Get()
```

You may also pass a relationship count to `OrderBy` to sort models by how many related records they have. For example, this retrieves the ten users with the most posts:

```go
busiest, err := orm.Query[User]().
	WithCount("Posts").
	OrderByDesc("posts_count").
	Limit(10).
	Get()
```

Relationship counts support `eq`, `ne`, `lt`, `le`, `gt`, `ge`, and `between` with whole numbers.

<a name="eager-loading"></a>
## Eager loading

Suppose you list 25 posts alongside each author's name. Querying each post's author inside the loop would run 26 queries: one for the posts and one per author. Eager loading reduces this to two queries. Pass a relationship to `with` to load it across every model returned by the query:

```go
posts, err := orm.Query[Post]().With("User").Get()

for _, post := range posts {
	fmt.Printf("%s by %s\n", post.Title, post.User.Name)
}
```

Laravel runs the `posts` query first, then runs a single query to fetch all referenced users and populates each post's `user` field. To eager-load multiple relationships at once, pass them as a tuple (one query runs per relationship):

```go
posts, err := orm.Query[Post]().
	With("User", "Comments").
	Get()
```

<a name="nested-eager-loading"></a>
### Nested eager loading

To eager-load relationships of related models, chain `with` on the relationship descriptor. For example, this loads every user's posts along with each post's comments and tags:

```go
users, err := orm.Query[User]().
	With("Posts.Comments", "Posts.Tags").
	Get()
```

<a name="constraining-eager-loads"></a>
### Constraining eager loads

To filter, sort, or limit the related records fetched during eager loading, pass a closure to the relationship's `query` method. For example, this loads each user's three most recent published posts:

```go
users, err := orm.Query[User]().
	WithConstrained("Posts", func(q *orm.Builder[Post]) {
		q.WhereNotNull("published_at").
			OrderByDesc("published_at").
			Limit(3)
	}).Get()
```

`limit` and `offset` inside an eager load apply per parent record rather than globally, so every user receives up to three posts. Always include an `OrderBy` when limiting an eager load so the selection is deterministic.

You may chain `with` and `query` in either order and nest constraints at multiple levels. For example, this loads each user's three most recent published posts along with only the approved comments on those posts:

```go
users, err := orm.Query[User]().
	WithConstrained("Posts", func(q *orm.Builder[Post]) {
		q.WhereNotNull("published_at").
			OrderByDesc("published_at").
			Limit(3).
			WithConstrained("Comments", func(cq *orm.Builder[Comment]) {
				cq.Where("approved", true)
			})
	}).Get()
```

<a name="counting-related-rows"></a>
### Counting related rows

To retrieve the number of related records without loading the records themselves, call `WithCount` on the query and read the result with `count()` on the relationship field:

```go
posts, err := orm.Query[Post]().WithCount("Comments").Get()

for _, post := range posts {
	fmt.Printf("%s has %d comments\n", post.Title, post.CommentsCount)
}
```

Pass a constrained relationship to count only a subset of related rows. For example, this counts each post's approved comments:

```go
posts, err := orm.Query[Post]().
	WithCountConstrained("Comments", func(q *orm.Builder[Comment]) {
		q.Where("approved", true)
	}).Get()
```

<a name="other-aggregate-functions"></a>
### Sums, extremes, averages, and existence

Alongside counts, Laravel can compute sums, averages, minimums, and maximums over a related model's columns without loading the related rows. For example, an author directory can fetch each user's total post votes and most recent publication timestamp by calling `WithSum`, `WithMax`, `WithMin`, or `WithAvg` and reading the value from the matching method on the relationship field:

```go
users, err := orm.Query[User]().
	WithSum("Posts", "votes").
	WithMax("Posts", "published_at").
	Get()

for _, user := range users {
	votes := user.PostsSumVotes
	latest := user.PostsMaxPublishedAt
}
```

The return type depends on the aggregate and column type:

| Method | Columns | Return type |
| --- | --- | --- |
| `sum(column)` | Numeric columns | `i64` for integers, `f64` for floats, `Decimal` for decimals (`0` when no related rows exist) |
| `avg(column)` | Numeric columns | `*float64` |
| `max(column)`, `min(column)` | Numbers, text, dates, and times | `*T` for the column's inner type |

Use `WithExists` to check whether any related row exists and read the boolean via `exists()`. Like `WithCount`, it accepts a single relationship or a tuple:

```go
users, err := orm.Query[User]().
	WithExists("Posts", "Profile").
	Get()

writers := 0
for _, user := range users {
	if user.PostsExists {
		writers++
	}
}
```

Constrained relationships work with every aggregate method, and you may also aggregate [join-row columns](#defining-join-row-models) such as `WithMax("Roles", "expires_at")`. A single relationship field can store multiple computed aggregates simultaneously (for example, both `WithCount("Posts")` and `WithSum("Posts", "votes")`).

Because model queries hydrate every column of the model, they do not expose `select` or `Select`. These relationship aggregate methods cover most summary views; for arbitrary custom projections, query [`orm.Table`](queries.md#retrieving-rows) into a struct implementing `orm.FromRow`.

<a name="loading-into-models-you-already-have"></a>
### Loading into models you already have

When you already hold a model (such as one injected via [route model binding](models.md#route-model-binding)) or a `[]T` of models, call `load` with any relationship or tuple accepted by `with`:

```go
func Show(user *models.User) *httpx.Response {
	user.Load("Posts.Comments")

	return inertia.Render(nil, "Users/Show", map[string]any{
		"user": user,
	})
}
```

```go
users, _ := orm.Query[User]().Get()
users.Load("Posts", "Profile")
```

You may also constrain `load` with `.query(..)`, as shown in [constrained eager loads](#constraining-eager-loads):

```go
user.LoadConstrained("Posts", func(q *orm.Builder[Post]) {
	q.WhereNotNull("published_at").
		OrderByDesc("published_at").
		Limit(5)
})
```

`load` always executes its query and replaces any previously loaded values. When some models may already have a relationship loaded, use `LoadMissingMorph` instead. For example, if a helper renders posts with their authors and some callers have already eager-loaded `"User"`, `LoadMissingMorph` queries only the missing authors and skips the query altogether when every post already has one:

```go
func RenderFeed(posts []*models.Post) *httpx.Response {
	posts.LoadMissing("User")

	return inertia.Render(nil, "Posts/Feed", map[string]any{
		"posts": posts,
	})
}
```

Nested relationships also skip already-loaded relations at each level. This loads posts for users that haven't loaded them yet, then loads comments for every post missing them, including posts that were already loaded:

```go
users.LoadMissing("Posts.Comments")
```

#### Loading counts and aggregates

`LoadCount` counts related rows on models you already hold, mirroring `WithCount` on queries. `LoadExists`, `LoadSum`, `LoadMax`, `LoadMin`, and `LoadAvg` also work on single models and `[]T` slices. This handler shows a user from route model binding with their post count and total votes:

```go
func Show(user *models.User) *httpx.Response {
	user.LoadCount("Posts")
	user.LoadSum("Posts", "votes")

	return inertia.Render(nil, "Users/Show", map[string]any{
		"user": user,
	})
}
```

You may also call these loaders on an already-loaded relationship field, for example counting each post's comments after loading a user's posts:

```go
user.Load("Posts")
user.Posts.LoadCount("Comments")
```

Having a count from [`WithCount`](#counting-related-rows) does not mark the relationship itself as loaded, so `LoadMissingMorph` will still load the related models. Constraints passed to `LoadMissingMorph` apply only to models that do not yet have the relationship loaded; models that already hold loaded records keep them unchanged unless you call `load`.

<a name="reading-loaded-relationships"></a>
### Reading loaded relationships

Once loaded, a relationship field dereferences directly to its underlying value (`User` for `BelongsTo<User>`, `&[Comment]` for `HasMany<Comment>`):

```go
post, _ := orm.Query[Post]().With("User", "Comments").FindOrFail(1)

author := post.User.Name
count := len(post.Comments)

for _, comment := range post.Comments {
	// ...
}
```

Accessing a relationship that has not been loaded panics with a message naming the missing eager load:

```text
Post.Comments isn't loaded; add `.With(Post.Comments)` to the query
```

When a relationship might or might not have been loaded, check `RelationLoaded()` or read it safely with `GetLoaded()`, which returns `any` without panicking:

```go
if post.RelationLoaded("User") {
	fmt.Printf("Author: %s\n", post.User.Name)
}

if comments, ok := post.GetLoaded("Comments"); ok {
	fmt.Printf("%d comments loaded\n", len(comments.([]*Comment)))
}
```

If you loaded a relationship rather than calling `WithCount` or `WithExists`, `post.comments.count()` and `post.comments.exists()` still work by inspecting the loaded records. Reading any other aggregate (such as `sum`, `max`, `min`, or `avg`) that was not requested panics with the exact call to add, such as ``add `WithMax("Posts", "votes")` to the query``.

<a name="creating-related-models"></a>
## Creating and updating related models

To insert a child record belonging to an existing parent, pass the parent's relationship query to `Create`. Laravel populates the foreign key (`PostID`) automatically:

```go
func Store(request *httpx.Request) *httpx.Response {
	post := request.Input[Post]()
	user := auth.User[User](request)

	orm.CreateRelated(post, "Comments", map[string]any{
		"body": "First!",
		"User": user,
	})

	return httpx.Redirect().Back()
}
```

Relationship creates also accept a [fill struct](models.md#fill-structs) (`create!(post.comments() { ..input })`) or a list of records:

```go
comments, err := orm.CreateManyRelated(post, "Comments", []map[string]any{
	{"body": "One", "User": user},
	{"body": "Two", "User": user},
})
```

On a `orm:"belongs_to_many"` relationship, `Create` inserts both the new related model and its linking row in the join table:

```go
tag, err := orm.CreateRelated(post, "Tags", map[string]any{"name": "Go"})
```

When you need to build the insert dynamically, call `post.comments().create()` for a pre-populated create builder, or `CreateMany` to insert a list of builders or fill structs inside one transaction:

```go
comment, err := post.Comments().Create(map[string]any{
	"body": "Nice post!",
	"User": user,
})

tags, err := post.Tags().CreateMany([]map[string]any{
	{"name": "Go"},
	{"name": "Laravel"},
})
```

You may also insert a parent and its related models in a single `Create` call by nesting a struct literal for the relationship field. All inserts run in one transaction and hydrate the relationship in memory:

```go
post, err := orm.Create[Post](map[string]any{
	"title": "Hello",
	"User": map[string]any{
		"name":     "Abigail",
		"email":    "abigail@laravel.com",
		"password": "secret",
	},
})
```

To learn more about nested and batched creates, check out [Creating related models together](models.md#creating-related-models-together).

To reassign a `orm:"belongs_to"` relationship to a different parent (such as transferring a post to another author), assign the new parent model inside `update!`:

```go
orm.Update(post, map[string]any{"User": user})
```

Laravel updates `UserID` in the database and refreshes `post.user` in memory so you can read it immediately without another query.

<a name="attaching-and-syncing-join-rows"></a>
## Attaching and syncing join rows

Unlike one-to-many relationships where a foreign key lives directly on the child table, many-to-many relationships store their links in an intermediate join table (such as `post_tag` connecting `posts` and `tags`). Rather than inserting and deleting rows in that join table manually, Laravel provides helper methods directly on your `orm:"belongs_to_many"` relationship for attaching, detaching, syncing, toggling, and updating join rows.

To link one or more related records to a model, pass a model, a primary key, or an array, `[]T`, or slice of either to `attach`:

```go
post.Tags().Attach(golang)
post.Tags().Attach([]*Tag{golang, release})
post.Tags().Attach([]int64{1, 2})
```

To remove links from the join table without deleting the related models themselves, call `detach`. It accepts the same arguments as `attach` and returns the number of removed join rows:

```go
post.Tags().Detach(release)
post.Tags().Detach([]int64{1, 2})
```

When a form submits the complete set of related records a model should have, such as the tags selected when editing a post, use `sync`. It attaches any IDs that are not yet linked and detaches any existing links omitted from the list:

```go
type PostTags struct {
	TagIDs []int64 `json:"tag_ids"`
}

func Update(post *Post, request *httpx.Request) *httpx.Response {
	input := request.Validated[PostTags]()
	post.Tags().Sync(input.TagIDs)

	return httpx.Redirect().Back()
}
```

If you want to flip the link state for a set of records, detaching any that are currently linked and attaching any that are not, call `toggle`:

```go
post.Tags().Toggle([]*Tag{golang, release})
```

Both `sync` and `toggle` return a `orm.SyncChanges` struct listing the `attached`, `detached`, and `updated` keys:

```go
changes := post.Tags().Sync([]int64{2, 3})

if len(changes.Attached) > 0 {
	// Notify followers of the new tags...
}
```

To set extra columns on join rows as you link them, pair each model or key with `map[string]any`. `attach` and `toggle` write those columns on newly inserted rows, while `sync` updates them on every retained row as well:

```go
post.Tags().AttachWithPivot(golang, map[string]any{"pinned": true})

post.Tags().SyncWithPivot(map[any]map[string]any{
	release.ID: {"pinned": true},
	golang.ID:    {"pinned": false},
})
```

To update extra columns on an existing join row without attaching or detaching any records, call `UpdatePivot`:

```go
post.Tags().UpdatePivot(golang, map[string]any{"pinned": true})
```

To read these columns back with the related models and have the compiler check their names and types, describe them in a [join row](#defining-join-row-models).

<a name="defining-join-row-models"></a>
## Defining join-row models

A join table often holds more than the two foreign keys. For example, a user's role may expire via an `ExpiresAt` column on `role_user`. To read extra join columns alongside related models, define a struct registered with `Pivot` containing a field for each column:

```go
// models/membership.go
package models

import "time"

type Membership struct {
	Level     string     `json:"level"`
	ExpiresAt *time.Time `json:"expires_at"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}
```

List only the join-table columns you care about. By convention, the table name is the snake-case struct name (such as `role_user` for `RoleUser`); use `orm:"pivot:value"` to specify a different table name. Field types, `orm:"column:value"`, `orm:"default:value"`, and `CreatedAt` / `UpdatedAt` timestamps work like model fields, and `Pivot` automatically implements `Clone`, `Debug`, and `json.Marshaler` so join attributes [serialize under a `join` key](#serializing-relationships).

When defining the relationship on the model, pass the join-row struct as the second type parameter on both sides of the relationship (the relationship automatically inherits the table name from the join row):

```go
// models/user.go
package models

import "github.com/deonthomasgy/laravel-go/framework/orm"

type User struct {
	ID int64 `json:"id"`
	// ...

	Roles []*Role `orm:"belongs_to_many,pivot:Membership"`
}
```

```go
// models/role.go
package models

import "github.com/deonthomasgy/laravel-go/framework/orm"

type Role struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`

	Users []*User `orm:"belongs_to_many,pivot:Membership"`
}
```

<a name="accessing-join-row-attributes"></a>
### Accessing join-row attributes

Eager loading populates each item of `user.roles` as a `[]*Role`, which dereferences to `Role` and exposes the join-table attributes on `.join`:

```go
func Show(user *models.User) *httpx.Response {
	user.Load("Roles")

	var adminUntil *time.Time
	for _, role := range user.Roles {
		if role.Name == "admin" {
			adminUntil = role.Pivot.Membership.ExpiresAt
			break
		}
	}

	return inertia.Render(nil, "Users/Show", map[string]any{
		"user":        user,
		"admin_until": adminUntil,
	})
}
```

Because `Joined<Role, Membership>` dereferences to `Role`, role fields and methods work directly on it, `&Joined<Role, Membership>` passes anywhere `&Role` is expected, and relationship writes accept it directly:

```go
role := user.Roles[0]
fmt.Printf("%s (%s)\n", role.Name, role.Pivot.Membership.Level)

AuditRole(role)

user.Roles().Detach(role)
```

<a name="querying-join-rows-directly"></a>
### Querying join rows directly

To query a user's roles together with their join rows without hydrating them onto `user` (for example, when paginating a long list), call `joined()` on the relationship, chain optional clauses with `query`, and finish with `get`, `first`, `paginate`, `SimplePaginate`, or `cursor`. For example, this query paginates the user's roles 15 at a time, ordered by when each membership was created, and returns each `Role` paired with its `Membership` join row:

```go
roles, err := user.Roles().
	WithPivot().
	OrderByPivot("created_at", "desc").
	Paginate(15)
```

`find` and `FindOrFail` fetch a single attached model along with its join row by primary key, with `find` returning `nil` if the records are not linked:

```go
role, _ := user.Roles().WithPivot().Find(2)
expiresAt := role.Pivot.Membership.ExpiresAt
```

Calling `user.roles().get()` directly continues to return plain `Role` models without join rows.

<a name="filtering-by-join-row-columns"></a>
### Filtering and ordering by join-row columns

`Pivot` generates typed column constants (such as `ExpiresAt`) that work in any query joining the join table: relationship queries, constrained eager loads, `HasWhereMorph`, `DoesntHaveWhereMorph`, and `WithCount`. You may define reusable query scopes and instance methods directly on the join-row struct:

```go
func (m Membership) ScopeCurrent(q *model.Builder[Membership]) {
	q.Where(func(sq *model.Builder[Membership]) {
		sq.WhereNull("expires_at").OrWhere("expires_at", ">", time.Now())
	})
}

func (m Membership) IsCurrent() bool {
	return m.ExpiresAt == nil || m.ExpiresAt.After(time.Now())
}

func Example(ctx context.Context, user User) {
	model.Query[User](ctx).WithQuery("Roles", func(q *model.Builder[Role]) {
		q.WherePivotScope(Membership{}.ScopeCurrent).
			OrderByPivot("created_at", "desc")
	}).FindOrFail(1)

	model.Query[User](ctx).
		HasWhere("Roles", func(q *model.Builder[Role]) {
			q.Where("name", "admin").WherePivotScope(Membership{}.ScopeCurrent)
		}).
		Get()

	model.Query[User](ctx).
		DoesntHaveWhere("Roles", func(q *model.Builder[Role]) {
			q.WherePivotScope(Membership{}.ScopeCurrent)
		}).
		Get()
}
```

Once `user.roles` is loaded, `Current()` lets you filter expired roles in memory:

```go
func Example(user User) []string {
	var expired []string
	for _, role := range user.Roles.Value() {
		if !role.Pivot.(*Membership).IsCurrent() {
			expired = append(expired, role.Name)
		}
	}
	return expired
}
```

To check whether a user holds an active role without loading all of their roles (for instance inside an authorization policy), filter the relationship query and call `exists`:

```go
isAdmin, _ := user.Roles().
	Where("name", "admin").
	WherePivot(func(q *orm.Builder[Membership]) {
		q.WhereNull("expires_at").OrWhere("expires_at", ">", time.Now())
	}).Exists()
```

`latest`, `oldest`, `pluck`, and `value` accept join-row columns as well:

```go
newest, _ := user.Roles().
	OrderByPivot("created_at", "desc").
	Pluck("name")
```

<a name="writing-join-row-columns"></a>
### Writing join-row columns

To populate join-table columns in `attach`, `sync`, `toggle`, or `UpdatePivot` with compile-time type checking, pair each related model with `joined!`. Standard Go field shorthand works here as well:

```go
type GrantRole struct {
	Level string `json:"level"`
}

func Grant(user *User, role *Role, request *httpx.Request) *httpx.Response {
	input := request.Validated[GrantRole]()

	user.Roles().AttachWithPivot(role, map[string]any{
		"level":      input.Level,
		"expires_at": time.Now().AddDate(0, 0, 30),
	})

	return httpx.Redirect().Back()
}
```

#### Syncing and updating join rows

Pass an array of pairs to `sync`, or pass the related model and `joined!` values to `UpdatePivot`:

```go
user.Roles().SyncWithPivot(map[int64]map[string]any{
	1: {"level": "owner", "expires_at": nil},
	2: {"level": "member", "expires_at": time.Now().AddDate(0, 0, 7)},
})

user.Roles().UpdatePivot(role, map[string]any{"expires_at": nil})
```

When syncing a dynamic list of roles with join-row values, collect the pairs into a `[]T` before passing them to `sync`:

```go
syncData := make(map[int64]map[string]any)
for _, r := range input.Roles {
	syncData[r.ID] = map[string]any{
		"level":      r.Level,
		"expires_at": r.ExpiresAt,
	}
}

user.Roles().SyncWithPivot(syncData)
```

#### Partial updates with fill structs

For partial updates such as `PATCH` forms, define a [fill struct](models.md#fill-structs) targeting the join row with [`Sometimes`](models.md#updating-only-the-fields-a-request-sends) fields and spread `..input` at the end of `joined!` so omitted fields keep their existing values:

```go
type EditMembership struct {
	Level     *string    `json:"level"`
	ExpiresAt **time.Time `json:"expires_at"`
}

func Update(user *User, role *Role, request *httpx.Request) *httpx.Response {
	input := request.Validated[EditMembership]()
	user.Roles().UpdatePivot(role, input)

	return httpx.Redirect().Back()
}
```

#### Building join-row values dynamically

When the join columns to write depend on runtime logic, call `orm.PivotValues` for a fluent builder with column setters and `.fill(input)`, which can be passed anywhere `joined!` is accepted:

```go
values := orm.PivotValues(input)

if role.Name == "admin" {
	values["expires_at"] = time.Now().AddDate(0, 0, 30)
}

user.Roles().UpdatePivot(role, values)
```

#### Creating and attaching in a transaction

To create a new role and attach it with join-row columns atomically, wrap both writes in a [transaction](database.md#transactions):

```go
role, err := db.Transaction(func(tx *db.Tx) (any, error) {
	role, err := orm.Create[Role](map[string]any{"name": "Billing"})
	if err != nil { return nil, err }

	err = user.Roles().AttachWithPivot(role, map[string]any{"level": "owner"})
	return role, err
})
```

<a name="polymorphic-relationships"></a>
## Polymorphic relationships

Sometimes one model can attach to multiple parent types, such as users commenting on both blog posts and videos. Rather than creating separate `comments` tables, a polymorphic relationship stores every comment in one table, recording each parent's type and key.

The `comments` table holds a type column and a key column for the parent. The schema builder's `morphs` helper adds both columns and indexes the pair:

```go
tx.Schema().Create("comments", func(table *db.Table) {
	table.ID()
	table.Text("body")
	table.Morphs("commentable")
	table.Timestamps()
})
```

`morphs("commentable")` adds a string `CommentableType` column and a big integer `CommentableID` column. Use `Morphs("value")` or `UlidMorphs("value")` when parents use UUID or ULID keys, and the `Nullable` variants when the parent is optional.

<a name="declaring-polymorphic-relationships"></a>
### Declaring polymorphic relationships

First, list every parent model a comment can attach to in an enum marked `orm:"morph_name"`, where each variant holds one model:

```go
// models/comment.go
package models

import (
	"time"
	"github.com/deonthomasgy/laravel-go/framework/orm"
)

type Comment struct {
	ID              int64     `json:"id"`
	Body            string    `json:"body"`
	CommentableType string    `json:"commentable_type"`
	CommentableID   int64     `json:"commentable_id"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`

	Commentable any `orm:"morph_to"`
}
```

A `orm:"morph_to"` field reads the two columns named after it (`CommentableType` and `CommentableID`). If the parent is optional, wrap both columns and the relationship (`any`) in `*T`.

The type column stores each model's morph name, defaulting to the struct's snake-case name (`post` for `Post`, `blog_post` for `BlogPost`). To customize the stored name (for example, to preserve existing values in the database), annotate the model with `orm:"morph_name:value"`:

```go
type Video struct {
	orm.Model `orm:"morph_name:clip"`
	// ...
}
```

The `orm:"morph_name"` enum defines the complete set of allowed parents: `MorphType<Commentable>` only decodes and writes names listed in the enum (`post` and `clip`), and all models in the enum must share the same primary key type and distinct morph names. If you later rename a model struct, keep its original database identifier with `orm:"morph_name:value"`.

Next, declare the inverse relationship on each parent model by pointing `orm:"morph_many"` or `orm:"morph_one"` at the child's `orm:"morph_to"` descriptor (typos or unlisted parents fail at compile time):

```go
// models/post.go
package models

import "github.com/deonthomasgy/laravel-go/framework/orm"

type Post struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`

	Comments []*Comment `orm:"morph_many:Commentable"`
	Image    *Image    `orm:"morph_one:Commentable"`
}
```

`orm:"morph_many"` and `orm:"morph_one"` mirror `orm:"has_many"` and `orm:"has_one"`, filtering by the parent's morph type automatically so a video's comments never appear under a post sharing the same ID:

```go
post, _ := orm.Query[Post]().
	With("Comments", "Image").
	FindOrFail(id)

recent, _ := post.Comments().
	OrderByDesc("created_at").
	Limit(10).
	Get()
```

If the parent key uses a non-default column name, pass `local_key`:

```go
type Example struct {
Comments model.MorphMany[Comment] `rel:"comments" morph:"commentable" local_key:"uuid"`
}
```

On `orm:"morph_one"`, you may also use [`latest_of_many`](#has-one-of-many) and the other `of_many` options to pick a single standout record:

```go
type Example struct {
LatestImage model.MorphOne[Image] `rel:"latest_image" morph:"imageable" latest:"true"`
}
```

<a name="loading-polymorphic-relationships"></a>
### Loading polymorphic relationships

Load a `orm:"morph_to"` relationship with `with` as you would a `orm:"belongs_to"`. The loaded field dereferences to the morph enum, so you can `match` on it to handle each parent type:

```go
func Index() *httpx.Response {
	comments, _ := orm.Query[Comment]().
		With("Commentable").
		OrderByDesc("created_at").
		Limit(50).
		Get()

	for _, comment := range comments {
		switch parent := comment.Commentable.(type) {
		case *Post:
			_ = parent.Title
		case *Video:
			_ = parent.Name
		}
	}

	return inertia.Render(nil, "Comments/Index", map[string]any{"comments": comments})
}
```

Loading a non-optional `MorphTo<Commentable>` fails if a comment points to a deleted parent; use `any` if orphaned records are possible.

To eager-load nested relationships specific to each parent variant, chain `WithMorph` for each target model (relationships belonging to models outside the morph enum fail to compile). The example below loads every comment along with its parent, eager-loading the `user` relationship for posts and the `channel` and `tags` relationships for videos:

```go
comments, _ := orm.Query[Comment]().
	WithMorph("Commentable", map[string][]string{
		"Post":  {"User"},
		"Video": {"Channel", "Tags"},
	}).Get()
```

You may also customize the query for a specific parent type using `WithMorphConstrained`:

```go
comments, _ := orm.Query[Comment]().
	WithMorphConstrained("Commentable", "Post", func(q *orm.Builder[Post]) {
		q.With("User").WithCount("Comments")
	}).Get()
```

`load` and `LoadMissingMorph` accept the same descriptors when eager-loading onto models you have already retrieved, and `comment.commentable().first()` fetches a single comment's parent on demand:

```go
// Eager-load missing parents onto an existing collection...
comments.LoadMissingMorph("Commentable", map[string][]string{
	"Post": {"User"},
})

// Fetch a single comment's parent on demand...
parent, _ := comment.Commentable().First()
```

Because `orm:"morph_to"` points to one record, passing it to `WithCount` fails to compile; use `has` instead.

<a name="filtering-polymorphic-relationships"></a>
### Filtering by the model a relationship refers to

`Has("Commentable")` matches comments whose parent exists, while `DoesntHave` matches comments whose parent is missing. To filter on a specific parent type's columns, narrow the relationship with `Of("Post")`. Both `HasWhereMorph` and `DoesntHaveWhereMorph` restrict the query to comments belonging to that parent type (comments on videos are excluded):

```go
// Comments on posts whose title mentions Go...
aboutGo, _ := orm.Query[Comment]().
	HasWhereMorph("Commentable", "Post", func(q *orm.Builder[Post]) {
		q.Where("title", "like", "%Go%")
	}).Get()

// Comments on posts whose title does not mention Go...
otherPosts, _ := orm.Query[Comment]().
	DoesntHaveWhereMorph("Commentable", "Post", func(q *orm.Builder[Post]) {
		q.Where("title", "like", "%Go%")
	}).Get()
```

To match across multiple parent types in one query, combine `WhereHasMorph` conditions with `|`. The example below retrieves every comment that belongs either to a post whose title contains `"Go"` or to a video whose name contains `"Go"`:

```go
aboutGo, _ := orm.Query[Comment]().
	Where(func(q *orm.Builder[Comment]) {
		q.WhereHasMorph("Commentable", "Post", func(pq *orm.Builder[Post]) {
			pq.Where("title", "like", "%Go%")
		}).OrWhereHasMorph("Commentable", "Video", func(vq *orm.Builder[Video]) {
			vq.Where("name", "like", "%Go%")
		})
	}).Get()
```

To filter comments belonging to a specific model instance, use `is(&post)`. It matches both `CommentableType` and `CommentableID`, preventing collisions with a video sharing the same ID:

```go
comments, _ := orm.Query[Comment]().WhereMorph("Commentable", post).Get()
```

Calling `post.comments()` queries the same rows from the parent side.

To filter solely by parent type without a model instance, compare the type column against `orm.MorphType`:

```go
// Comments belonging to videos...
videoComments, _ := orm.Query[Comment]().
	Where("commentable_type", orm.MorphType[Video]()).
	Get()

// Comments belonging to any parent type except posts...
nonPostComments, _ := orm.Query[Comment]().
	Where("commentable_type", "!=", orm.MorphType[Post]()).
	Get()
```

<a name="writing-polymorphic-relationships"></a>
### Writing polymorphic relationships

Creating a comment through its parent's relationship populates both the type and ID columns automatically:

```go
comment, err := orm.CreateRelated(post, "Comments", map[string]any{"body": "Great post!"})
```

You may also assign any model in the morph enum directly to the `orm:"morph_to"` field in `Create` or `update!`:

```go
comment, _ := orm.Create[Comment](map[string]any{
	"body": "Great video!",
	"Commentable": video,
})

orm.Update(comment, map[string]any{"Commentable": post})
```

Laravel hydrates `comment.commentable` with the assigned model immediately, so reading it requires no extra query.

Nested creation works like `orm:"has_many"`: creating a post with inline comments populates `post.comments` as well as each comment's `commentable` field:

```go
post, err := orm.Create[Post](map[string]any{
	"title": "Hello",
	"User":  user,
	"Comments": []map[string]any{
		{"body": "First!"},
		{"body": "Second!"},
	},
})
```

The `Post` inside each comment's `commentable` field does not carry its own loaded relationships, so `post.comments` is unloaded there. [Factory `has` calls](factories.md#has-one-and-has-many) hydrate `commentable` as well, whereas `post.comments().create()` returns only the comment's columns until you load `Commentable`.

You may also pass a `Create` builder or a [factory](factories.md#parents-in-a-definition) to a `orm:"morph_to"` field, inserting the parent first inside the same transaction:

```go
func (f CommentFactory) Definition(fake *faker.Faker) map[string]any {
	return map[string]any{
		"body":        fake.Sentence(),
		"commentable": PostFactory().Create(),
	}
}

func Example(ctx context.Context) {
	model.Create(model.Query[Comment](ctx), map[string]any{
		"body":        "First!",
		"commentable": model.Query[Video](ctx).Create(map[string]any{"name": "Premiere"}),
	})
}
```

<a name="many-to-many-polymorphic-relationships"></a>
### Many-to-many polymorphic relationships

Tags are a classic example of a polymorphic many-to-many relationship: posts and videos can share tags, and each tag can be applied to many posts and videos. One `taggables` join table stores every link, using `morphs("taggable")` to create the two polymorphic columns (`TaggableType` and `TaggableID`) alongside `TagID`:

```go
tx.Schema().Create("taggables", func(table *db.Table) {
	table.ForeignID("tag_id")
	table.Morphs("taggable")
	table.Timestamps()
})
```

Because a join table has no standalone model for `orm:"morph_to"`, its [join row](#defining-join-row-models) holds a `MorphKey<Taggable>` field that bundles the `TaggableType` and `TaggableID` columns into a single `(type, id)` pair:

```go
// models/tag.go
package models

import "github.com/deonthomasgy/laravel-go/framework/orm"

type Tag struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`

	Posts  []*Post  `orm:"morphed_by_many:Taggable"`
	Videos []*Video `orm:"morphed_by_many:Taggable"`
}
```

On each taggable model, declare `orm:"morph_to_many"` pointing at the same `MorphKey` field:

```go
// models/post.go
package models

import "github.com/deonthomasgy/laravel-go/framework/orm"

type Post struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`

	Tags []*Tag `orm:"morph_to_many:Taggable,pivot:Tagging"`
}
```

The relationship inherits the join table name from `Tagging` and expects the related key column to be `TagID` (override it with `related_join_key` on `orm:"morph_to_many"` or `foreign_join_key` on `orm:"morphed_by_many"`). On `Tag`, declare one `orm:"morphed_by_many"` field per taggable model type.

Polymorphic many-to-many relationships support the same query and write methods as [`orm:"belongs_to_many"`](#belongs-to-many), automatically scoping every query and write by `TaggableType` so syncing a video's tags never touches a post's tags:

```go
post.Tags().Sync([]int64{golang.ID, laravel.ID})
video.Tags().Attach(golang)

tag, _ := model.Create(post.Tags(), map[string]any{"name": "Tutorial"})
```

Because `post.Tags()` includes `Tagging` in its field type (`MorphToMany<Tag, Tagging>`), each loaded tag exposes its join-table row on `.join`, where you can read timestamps, any extra join columns, or the morph pair through `morph()` and `key()`:

```go
post, _ := orm.Query[Post]().With("Tags").FindOrFail(1)

for _, tag := range post.Tags {
	name := tag.Name
	taggedAt := tag.Pivot.Tagging.CreatedAt
	morphType := tag.Pivot.Tagging.TaggableType
	morphID := tag.Pivot.Tagging.TaggableID
}
```

If you do not need to read join-table columns when iterating over tags, you may leave `Tagging` out of the field type and write `MorphToMany<Tag>` (or `MorphedByMany<Post>` on `Tag`):

```go
type Video struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`

	Tags []*Tag `orm:"morph_to_many:Taggable"`
}
```

With `MorphToMany<Tag>`, iterating `&video.tags` yields plain `Tag` models without `.join`. Because the `orm:"morph_to_many:Taggable"` attribute still points to `Tagging`, Laravel continues to populate join-table timestamps automatically and still accepts [`joined!`](#writing-join-row-columns) values when writing extra columns.

<a name="serializing-relationships"></a>
## Serializing relationships

When a model is serialized to JSON (for example, in a `Json` response or Inertia props), loaded relationships appear under their field names, while unloaded relationships are omitted automatically so responses only contain data you explicitly loaded:

```go
func Show(user *models.User) *httpx.Response {
	user.Load("Posts")

	return httpx.JSON(user)
}
```

That handler returns a JSON response containing the user along with its loaded `posts` array:

```json
{
    "id": 1,
    "name": "Taylor",
    "posts": [
        {
            "id": 1,
            "user_id": 1,
            "title": "Hello"
        }
    ]
}
```

Related models follow the same [serialization rules](models.md#serializing-models) as top-level models, so any fields marked `json:"-"` or `json:"-"` on a related model are also omitted from the response. If a model specifies `json:"value"`, relationship and aggregate keys follow the same casing rule (for example, `blogPosts`, `blogPostsCount`, and `blogPostsSumVotes`).

#### Serializing aggregates

Loaded relationship aggregates appear alongside the model's columns with suffixes such as `_count`, `_exists`, `_sum`, and `_max` (for example, `PostsCount`, `PostsSumVotes`, and `PostsMaxPublishedAt`):

```go
user, _ := orm.Query[User]().
	WithCount("Posts").
	FindOrFail(1)
```

```json
{
    "id": 1,
    "name": "Taylor",
    "posts_count": 1
}
```

#### Omitting loaded relationships

To serialize a model without any loaded relationships or aggregates, call `WithoutRelations()`, which returns a copy containing only the model's columns:

```go
return httpx.JSON(user.WithoutRelations())
```

```json
{
    "id": 1,
    "name": "Taylor"
}
```

#### Serializing join rows

When a relationship includes a [join row](#defining-join-row-models), each related model serializes with its join attributes nested under `join`:

```json
{
    "id": 1,
    "name": "Taylor",
    "roles": [
        {
            "id": 2,
            "name": "admin",
            "join": {
                "level": "owner",
                "expires_at": null,
                "created_at": "2026-11-10T09:00:00Z",
                "updated_at": "2026-11-10T09:00:00Z"
            }
        }
    ]
}
```

#### Serializing polymorphic relationships

A loaded `orm:"morph_to"` relationship serializes directly as its underlying model without an enum wrapper tag; the type column (`CommentableType`) indicates which model the nested object represents:

```go
func Show(comment *models.Comment) *httpx.Response {
	comment.Load("Commentable")

	return httpx.JSON(comment)
}
```

For a comment belonging to a `Video`, that handler returns:

```json
{
    "id": 4,
    "body": "Great video!",
    "commentable_type": "video",
    "commentable_id": 1,
    "commentable": {
        "id": 1,
        "name": "Intro"
    }
}
```

For a polymorphic many-to-many relationship that includes a join row (such as `MorphToMany<Tag, Tagging>`), the join row's `MorphKey` field serializes as an object containing `type` and `id`:

```go
func Show(post *models.Post) *httpx.Response {
	post.Load("Tags")

	return httpx.JSON(post)
}
```

```json
{
    "id": 1,
    "title": "Hello",
    "tags": [
        {
            "id": 1,
            "name": "Go",
            "join": {
                "taggable": {
                    "type": "post",
                    "id": 1
                },
                "created_at": "2026-11-10T09:00:00Z",
                "updated_at": "2026-11-10T09:00:00Z"
            }
        }
    ]
}
```
