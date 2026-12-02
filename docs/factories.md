> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Database: Model Factories

- [Introduction](#introduction)
- [Defining factories](#defining-factories)
    - [Where factories live](#where-factories-live)
    - [Parents in a definition](#parents-in-a-definition)
    - [Factory states](#factory-states)
- [Creating models with factories](#creating-models-with-factories)
    - [Overriding columns](#overriding-columns)
    - [Sequences](#sequences)
- [Factory relationships](#factory-relationships)
    - [Has one and has many](#has-one-and-has-many)
    - [Belongs to](#belongs-to)
    - [Belongs to many](#belongs-to-many)
    - [Recycling models](#recycling-models)
- [After creating callbacks](#after-creating-callbacks)
- [Inserting many rows](#inserting-many-rows)
- [Fake data](#fake-data)
    - [Unique values](#unique-values)
    - [Passwords](#passwords)
    - [Repeatable values](#repeatable-values)
- [Testing with factories](#testing-with-factories)

<a name="introduction"></a>
## Introduction

When testing your application or seeding your database, you often need realistic records to work with, such as a user and post for an authorization test or fifty users for a local demo. Spelling out every required column in every test adds boilerplate and makes adding a new required column break unrelated tests.

Model factories define sensible defaults for each model so your tests and seeders only specify the columns they care about:

```go
user, err := models.UserFactory().Create(ctx)
if err != nil {
    return err
}

posts, err := models.PostFactory().
    Count(3).
    For(models.PostUser, user).
    Create(ctx)
if err != nil {
    return err
}
```

New applications include a factory for the `User` model right below the model definition:

```go
// models/user.go
package models

import (
    "time"
    "github.com/deonthomasgy/laravel-go/framework/foundation"
    "github.com/deonthomasgy/laravel-go/framework/model"
)

type User struct {
    ID              int64      `db:"id"`
    Name            string     `db:"name"`
    Email           string     `db:"email"`
    EmailVerifiedAt *time.Time `db:"email_verified_at"`
    Password        string     `db:"password" json:"-"`
    RememberToken   *string    `db:"remember_token" json:"-"`
    CreatedAt       time.Time  `db:"created_at"`
    UpdatedAt       time.Time  `db:"updated_at"`
}

type UserFactory struct {
    model.Factory[User]
}

func (f UserFactory) Definition(fake *model.Faker) model.Attributes {
    return model.Attributes{
        "Name":              fake.Name(),
        "Email":             fake.Unique().Email(),
        "EmailVerifiedAt":   foundation.Now(),
        "Password":          "password",
    }
}

func (f UserFactory) Unverified() UserFactory {
    return f.State(func(user User, fake *model.Faker) model.Attributes {
        return model.Attributes{"EmailVerifiedAt": nil}
    })
}
```

A factory is a unit struct registered with `models.UserFactory()`, which generates `models.UserFactory()` on the model. Its `definition` method receives a `Faker` instance for generating [fake data](#fake-data) and returns the default attributes as a [`Create`](models.md#creating-models) expression. Additional methods on the factory define reusable [states](#factory-states).

Because `models.UserFactory().Create(ctx)` produces the same create builder as `create!(User { .. })`, model hooks, events, and [nested creates](models.md#creating-related-models-together) all run automatically. Each `create()` call executes inside a single transaction, so parent and child records commit or roll back together.

<a name="defining-factories"></a>
## Defining factories

<a name="where-factories-live"></a>
### Where factories live

Define each model's factory directly below its model struct (as `User` does) and re-export it from `models/`:

```go
// models/models.go
package models

// In Go, files in the same directory belong to the same package.
// Exported types User, UserFactory, Post, and PostFactory are available.
```

Keeping the factory next to the model means that when you add a new required column, the compiler error pointing to the factory is right in the same file.

Callers using `models.UserFactory()` only need to import `User`; exporting `UserFactory` allows helper functions and seeders to reference the factory type directly.

<a name="parents-in-a-definition"></a>
### Parents in a definition

Like any `Create` call, a factory definition must provide every required column without a database default, ensuring your factories stay in sync with your schema at compile time. For a `models.BelongsTo` relationship, you may assign another factory so each created post automatically gets its own author:

```go
// models/post.go
package models

import "github.com/deonthomasgy/laravel-go/framework/model"

type PostFactory struct {
    model.Factory[Post]
}

func (f PostFactory) Definition(fake *model.Faker) model.Attributes {
    return model.Attributes{
        "User":  UserFactory(),
        "Title": fake.Sentence(),
        "Body":  fake.Paragraph(),
    }
}
```

The parent user is inserted alongside the post in the same transaction. Whenever a caller supplies an existing user through an override, [`For`](#belongs-to), or [`has`](#has-one-and-has-many), Laravel skips the definition's `models.UserFactory()` completely.

[`models.MorphTo`](model-relationships.md#polymorphic-relationships) relationships also accept a factory, so a comment's definition may set `Commentable: models.PostFactory()` while an override like `models.CommentFactory().For("Commentable", video).Create(ctx)` attaches the comment to a video instead.

<a name="factory-states"></a>
### Factory states

Factory states let you define reusable modifications to a model's default attributes, such as a published post or a suspended user. Write each state as a method returning the receiver type that calls `self.state(...)`, passing a closure that receives the create builder and `Faker`:

```go
// models/post.go
package models

import (
    "time"
    "github.com/deonthomasgy/laravel-go/framework/foundation"
)

func (f PostFactory) Published() PostFactory {
    return f.State(func(post Post, fake *model.Faker) model.Attributes {
        return model.Attributes{"PublishedAt": foundation.Now()}
    })
}

func (f PostFactory) Scheduled() PostFactory {
    return f.State(func(post Post, fake *model.Faker) model.Attributes {
        return model.Attributes{"PublishedAt": fake.Future(7 * 24 * time.Hour)}
    })
}
```

States run after `definition` in the order you chain them, with later states overriding earlier values for the same column. Because the closure executes once per created row, capture any state parameter by value and pass it to the column setter by reference:

```go
func (f PostFactory) Titled(title string) PostFactory {
    return f.State(func(post Post, fake *model.Faker) model.Attributes {
        return model.Attributes{"Title": title}
    })
}
```

For a one-off tweak inside a test, call `state` inline:

```go
post, err := models.PostFactory().
    State(func(post models.Post, fake *model.Faker) model.Attributes {
        return model.Attributes{"Title": "Draft"}
    }).
    Create(ctx)
if err != nil {
    return err
}
```

<a name="creating-models-with-factories"></a>
## Creating models with factories

Call `create()` and await it to insert a model and return it, or chain `count(n)` before `create()` to insert multiple records and return a `[]T`:

```go
import "github.com/deonthomasgy/laravel-go/app/models"

user, err := models.UserFactory().Create(ctx)
if err != nil {
    return err
}

users, err := models.UserFactory().
    Unverified().
    Count(3).
    Create(ctx)
if err != nil {
    return err
}
```

Always call custom factory state methods before `count`. Calling `count` transitions the builder into `Many<User>`, which supports `state`, `sequence`, and relationship helpers, but not custom methods defined on `UserFactory` (so `models.UserFactory().Count(3).Unverified()` will not compile).

Model hooks and `Created` events fire for every created record. To suppress events when creating models, chain `quietly()`:

```go
users, err := models.UserFactory().Count(50).Quietly().Create(ctx)
if err != nil {
    return err
}
```

> [!NOTE]
> When running factories inside a [database seeder](seeding.md#muting-model-events), you can mute model events for the entire seeder using `seeder.WithoutEvents` instead of chaining `quietly()` on each call.

<a name="overriding-columns"></a>
### Overriding columns

To override specific attributes when creating a record, pass the factory to `Create`. Column names and value types are still checked at compile time:

```go
import "github.com/deonthomasgy/laravel-go/framework/model"

taylor, err := models.UserFactory().Create(ctx, model.Attributes{
    "Name":  "Taylor",
    "Email": "taylor@laravel.com",
})
if err != nil {
    return err
}
```

You may also chain column setters directly after `create()`, which pairs naturally with factory states:

```go
abigail, err := models.UserFactory().
    Unverified().
    Create(ctx, model.Attributes{"Name": "Abigail"})
if err != nil {
    return err
}
```

You can combine attribute overrides with [`has`](#has-one-and-has-many) to create related models at the same time:

```go
user, err := models.UserFactory().
    Create(ctx, model.Attributes{"Name": "Taylor"})
if err != nil {
    return err
}

err = user.Has(models.UserPosts, models.PostFactory().Count(3))
if err != nil {
    return err
}
```

To create multiple records with distinct overrides, pass a list to `Create`:

```go
users, err := models.UserFactory().CreateMany(ctx, []model.Attributes{
    {"Name": "Taylor"},
    {"Name": "Abigail"},
})
if err != nil {
    return err
}
```

<a name="sequences"></a>
### Sequences

Use `sequence` when an attribute should vary from one generated record to the next. The closure receives the create builder, `Faker`, and the zero-based row index. For example, this creates ten users with every second user verified:

```go
users, err := models.UserFactory().
    Count(10).
    Sequence(func(user models.User, fake *model.Faker, index int) model.Attributes {
        var verifiedAt *time.Time
        if index % 2 == 0 {
            now := foundation.Now()
            verifiedAt = &now
        }
        return model.Attributes{"EmailVerifiedAt": verifiedAt}
    }).
    Create(ctx)
if err != nil {
    return err
}
```

<a name="factory-relationships"></a>
## Factory relationships

<a name="has-one-and-has-many"></a>
### Has one and has many

Use `has` to create related child models for each parent record through a `models.HasOne` or `models.HasMany` relationship:

```go
user, err := models.UserFactory().
    Has(models.UserPosts, models.PostFactory().Published().Count(3)).
    Create(ctx)
if err != nil {
    return err
}

// Assuming user.Posts is loaded or accessible
assert.Equal(t, 3, len(user.Posts))
```

Laravel sets each child's foreign key to the new parent's ID and hydrates the relationship on the returned models automatically, so `user.posts` holds the three posts and each post's `user` holds the new user without extra queries. Children created through `models.MorphOne` or `models.MorphMany` also populate their `models.MorphTo` field automatically. You may nest `has` calls and combine them with `count` to build multi-level trees:

```go
users, err := models.UserFactory().
    Count(5).
    Has(
        models.UserPosts,
        models.PostFactory().
            Count(3).
            Has(models.PostComments, models.CommentFactory().Count(2)),
    ).
    Create(ctx)
if err != nil {
    return err
}
```

This creates 5 users, 15 posts, and 30 comments in one transaction. Passing a factory for the wrong model type, such as `Has(models.UserPosts, models.CommentFactory())`, fails to compile.

Because a [`models.HasOne`](model-relationships.md#has-one-and-has-many) relationship holds a single record (such as `Profile *models.Profile`), pass a single factory without `count`:

```go
user, err := models.UserFactory().
    Has(models.UserProfile, models.ProfileFactory()).
    Create(ctx)
if err != nil {
    return err
}
```

<a name="belongs-to"></a>
### Belongs to

Use `For` to associate created models with a shared parent through a `models.BelongsTo` relationship. It accepts either an existing model or another factory:

```go
user, err := models.UserFactory().Create(ctx)
if err != nil {
    return err
}

posts, err := models.PostFactory().
    Count(3).
    For(models.PostUser, user).
    Create(ctx)
if err != nil {
    return err
}

posts, err = models.PostFactory().
    Count(3).
    For(models.PostUser, models.UserFactory().Unverified()).
    Create(ctx)
if err != nil {
    return err
}
```

The first call associates all three posts with `user`. The second creates a single unverified user and assigns all three posts to that user. In both cases, the definition's default `User: models.UserFactory()` is skipped so no extra users are created.

`For` also supports [`models.MorphTo`](model-relationships.md#polymorphic-relationships) relationships with any target model or factory listed in the polymorphic enum:

```go
comments, err := models.CommentFactory().
    Count(3).
    For(models.CommentCommentable, video).
    Create(ctx)
if err != nil {
    return err
}

comments, err = models.CommentFactory().
    Count(3).
    For(models.CommentCommentable, models.PostFactory()).
    Create(ctx)
if err != nil {
    return err
}
```

The first argument must be a `models.BelongsTo` or `models.MorphTo` relationship descriptor on the model (such as `models.PostUser`), and passing a `Create` expression instead of a model or factory fails to compile. If a model has multiple relationships to the same target type, such as a category's `parent` and `children`, passing the wrong direction (`models.CategoryChildren`) panics with a message pointing to the fix.

<a name="belongs-to-many"></a>
### Belongs to many

When called on a `models.BelongsToMany` relationship, `has` either creates new related models and attaches them via the join table, or attaches existing models:

```go
post, err := models.PostFactory().
    Has(models.PostTags, models.TagFactory().Count(3)).
    Create(ctx)
if err != nil {
    return err
}

tags, err := models.TagFactory().Count(3).Create(ctx)
if err != nil {
    return err
}

posts, err := models.PostFactory().
    Count(5).
    Has(models.PostTags, tags).
    Create(ctx)
if err != nil {
    return err
}
```

The second call attaches the same three tags to every one of the five posts, with `post.tags` populated on each returned post. Just like [`attach`](model-relationships.md#attaching-and-syncing-join-rows), `has` accepts a single model, an array, a `[]T`, or a slice by value or by reference. To populate extra columns on the join table, pass a tuple containing the related models and [`database.Values`](queries.md#inserts):

```go
import "github.com/deonthomasgy/laravel-go/framework/database"

post, err := models.PostFactory().
    Has(models.PostTags, models.TagFactory().Count(2), database.Values{"pinned": true}).
    Create(ctx)
if err != nil {
    return err
}
```

If the join columns depend on each attached model's position, pass a closure receiving the zero-based index instead:

```go
post, err := models.PostFactory().
    Has(
        models.PostTags,
        tags,
        func(index int) database.Values { return database.Values{"pinned": index == 0} },
    ).
    Create(ctx)
if err != nil {
    return err
}
```

For relationships declared with a [typed join row](model-relationships.md#defining-join-row-models) such as `BelongsToMany<Role, Membership>`, pass the join attributes using `joined!`:

```go
import "github.com/deonthomasgy/laravel-go/framework/model"

user, err := models.UserFactory().
    Has(
        models.UserRoles,
        models.RoleFactory(),
        models.Membership{Level: "owner"},
    ).
    Create(ctx)
if err != nil {
    return err
}
```

Because the factory does not re-query typed join rows after inserting them, call `Load(models.UserRoles)` before reading join row fields.

`has` also works across [`models.MorphToMany` and `models.MorphedByMany`](model-relationships.md#many-to-many-polymorphic-relationships) relationships and populates the type column on each join row. Relationships declared with a join row, such as `MorphToMany<Tag, Tagging>`, do not hydrate the created tags automatically, so call `Load(models.PostTags)` before reading them.

<a name="recycling-models"></a>
### Recycling models

When a comment references both a post and a user, and the post also references a user, `models.CommentFactory().Create(ctx)` would normally create two separate users. `recycle` reuses an existing model across every factory in the create tree, including nested parents and children, wherever that model type would otherwise be created:

```go
user, err := models.UserFactory().Create(ctx)
if err != nil {
    return err
}

comments, err := models.CommentFactory().
    Count(3).
    Recycle(user).
    Create(ctx)
if err != nil {
    return err
}
```

Every comment and every post is now associated with `user`. `recycle` also reaches factories passed to `For`, so `models.CommentFactory().For(models.CommentPost, models.PostFactory()).Recycle(user)` creates one post for `user`. You may also pass a slice such as `&users` to pick one model at random for each parent.

You may also call `recycle` on a `Create` override:

```go
comment, err := models.CommentFactory().
    Recycle(user).
    Create(ctx, model.Attributes{"Body": "Thanks!"})
if err != nil {
    return err
}
```

<a name="after-creating-callbacks"></a>
## After creating callbacks

When creating a row requires extra work beyond its columns or direct relationships, use `AfterCreating` to run an asynchronous closure with each created model inside the factory's transaction. For example, the `admin` state below finds or creates a shared `"admin"` role and attaches it to every user created with `models.UserFactory().Admin()`:

```go
// models/user.go
package models

import (
    "context"
    "github.com/deonthomasgy/laravel-go/framework/database"
    "github.com/deonthomasgy/laravel-go/framework/model"
)

func (f UserFactory) Admin() UserFactory {
    return f.AfterCreating(func(ctx context.Context, user *User) error {
        role, err := RoleFirstOrCreate(ctx,
            database.Where("name", "=", "admin"),
            model.Attributes{"Name": "admin"},
        )
        if err != nil {
            return err
        }

        return user.Roles().Attach(ctx, role)
    })
}
```

The closure receives each model with any factory-created relationships already loaded. If the callback returns an error, the entire transaction rolls back and the error is returned to the caller.

<a name="inserting-many-rows"></a>
## Inserting many rows

When seeding thousands of rows that you do not need returned as hydrated models, call `insert()` instead of `create()`. It writes rows using batched multi-row `INSERT` statements and returns `()`:

```go
users, err := models.UserFactory().Count(10).Create(ctx)
if err != nil { return err }

posts, err := models.PostFactory().Count(50).Recycle(users).Create(ctx)
if err != nil { return err }

err = models.CommentFactory().
    Count(10000).
    Recycle(users).
    Recycle(posts).
    Insert(ctx)
if err != nil { return err }
```

`insert` sets timestamps automatically, but skips model hooks, events, and `AfterCreating` callbacks. Because it cannot create nested parent rows, supply existing parents via `recycle`, `For`, or explicit foreign keys in a state; otherwise the call returns an error before executing.

<a name="fake-data"></a>
## Fake data

Factory definitions, states, and sequences receive a `Faker` instance that generates realistic random values on every run:

| Method | Returns |
| --- | --- |
| `name()`, `FirstName()`, `LastName()`, `UserName()` | A person's name, or part of one |
| `email()` | An address at `example.com`, `example.org`, or `example.net`, which can't receive mail |
| `word()`, `words(5)`, `slug()`, `sentence()`, `paragraph()`, `paragraphs(3)` | Lorem ipsum text and hyphenated slugs |
| `number(1..=100)`, `decimal(1..=999, 2)`, `float(0.0..=5.0)` | An integer, `Decimal`, or `f64` in the range |
| `boolean(25)` | `true` 25% of the time |
| `pick(&["draft", "review", "live"])` | One of the items |
| `past(30.days())`, `future(1.week())`, `between(start, end)` | A `Timestamp` before, after, or between times |
| `PastDate(30 * 24 * time.Hour)`, `FutureDate(365 * 24 * time.Hour)`, `DateBetween(start, end)` | A `Date` before, after, or between calendar dates |
| `company()`, `StreetAddress()`, `city()`, `state()`, `PostalCode()`, `country()`, `CountryCode()`, `PhoneNumber()` | Address book data |
| `url()`, `ipv4()`, `ipv6()` | Web and network addresses reserved for examples and documentation |
| `uuid()`, `ulid()`, `alphanumeric(10)` | Identifiers |

<a name="unique-values"></a>
### Unique values

For columns with a unique index, such as `email`, chain `unique()` on `Faker` so generated values do not repeat within the running application:

```go
models.UserFactory().Create(ctx, model.Attributes{
    "Name":     fake.Name(),
    "Email":    fake.Unique().Email(),
    "Password": "password",
})
```

When a generated value repeats several times in a row, `unique()` appends a number, such as `ayla.hirthe.2@example.net`, so it never runs out. `unique().number(..)` and `unique().alphanumeric(..)` cannot append a suffix and panic once their range is nearly exhausted. Note that `unique()` only tracks values generated in memory, not existing rows already in the database table.

<a name="passwords"></a>
### Passwords

When a factory assigns a plain-text string to a `PasswordHash` column (such as `password: "password"`), Laravel caches the bcrypt hash per application so creating 1,000 test users computes only one hash instead of 1,000. Calls to `Create` outside a factory always compute a fresh hash.

<a name="repeatable-values"></a>
### Repeatable values

When a test fails on a fake value, you want the next run to fail on that value again. Tests defined with `func TestFeature(t *testing.T)` seed the application's faker from the test's name, so a test gets the same fake values each time it runs.

If you'd like repeatable values outside a test, such as in a seeder that builds a demo database, call `model.FakerSeed` with a seed of your own:

```go
import "github.com/deonthomasgy/laravel-go/framework/model"

model.FakerSeed(42)
```

<a name="testing-with-factories"></a>
## Testing with factories

In tests, use factories to set up your database state, send requests, and verify the result with [`testing.AssertModelExists`, `testing.AssertModelMissing`, and the other database assertions](testing.md#database-assertions):

```go
// tests/posts_test.go
package tests

import (
    "testing"
    "fmt"
    "github.com/deonthomasgy/laravel-go/framework/foundation"
    "github.com/deonthomasgy/laravel-go/framework/testing"
    "github.com/deonthomasgy/laravel-go/app/models"
)

func TestUsersCanDeleteTheirPosts(t *testing.T) {
    app := foundation.New(nil)
    ctx := foundation.Context()

    user, _ := models.UserFactory().Create(ctx)
    post, _ := models.PostFactory().For(models.PostUser, user).Create(ctx)

    testing.Request(app, "DELETE", fmt.Sprintf("/posts/%d", post.ID)).
        ActingAs(user).
        Send().
        AssertRedirect()

    testing.AssertModelMissing(t, post)
}
```

Because fake values vary on every test run, assert against values your test set explicitly or read them from the returned factory models (such as `user.email`).
