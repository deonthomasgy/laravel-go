> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Feature Flags

- [Introduction](#introduction)
- [Configuration](#storage)
    - [The features table](#the-features-table)
- [Defining features](#defining-features)
    - [Stored names](#stored-names)
    - [Async features, services, and config](#services-and-config)
- [Rich values](#rich-values)
- [Checking features](#checking-features)
    - [Users](#users)
    - [Teams and other scopes](#teams-and-other-scopes)
    - [Guests](#guests)
    - [Application-wide features](#application-wide-features)
    - [Middleware](#middleware)
    - [Sharing features with pages](#sharing-features-with-pages)
    - [Eager loading](#eager-loading)
- [Updating values](#updating-values)
    - [Every scope at once](#every-scope-at-once)
    - [Purging features](#purging-features)
- [Flags by name](#flags-by-name)
- [Custom stores](#custom-stores)
- [Testing](#testing)

<a name="introduction"></a>
## Introduction

Feature flags let you roll out new functionality gradually without redeploying at each step. You can enable a new API for staff first, expand it to one customer in a hundred, and eventually turn it on for everyone. You can also run A/B experiments, such as showing each user one of three button colors and keeping the version that converts best.

In Laravel, a feature flag is a Go function that determines the initial value for a user, a team, or the entire application. Laravel stores that resolved value so the user receives a consistent experience on every subsequent request until you explicitly update or purge it.

<a name="storage"></a>
## Configuration

By default, Laravel persists feature values in your database so every server agrees on each user's flag state and values survive deployments. Configure feature storage with these environment variables:

| Variable | Default | Purpose |
| --- | --- | --- |
| `FEATURE_STORE` | `database` | `database`, `memory`, or the name of a [custom store](#custom-stores). |
| `DB_FEATURE_CONNECTION` | Default connection | Database connection used by the `database` store. |
| `DB_FEATURE_TABLE` | `features` | Table name used by the `database` store. |

The `memory` store keeps resolved values in each process's memory and discards them on restart. It is ideal for local development and tests, and is used automatically when your application has no database configured.

<a name="the-features-table"></a>
### The features table

The `database` store requires a `features` table, which is not created by default. Create it in a [migration](migrations.md#framework-tables) with `feature.Table(tx)`:

```go
// database/migrations/2026_01_01_000000_create_features_table.go
feature.Table(tx)
```

If you'd like to customize the table, such as using a different table name or adding a column, replace the macro with the migration it stands for and edit it:

```go
// database/migrations/2026_01_01_000000_create_features_table.go
import "github.com/deonthomasgy/laravel-go/framework/database"

func Migrate(tx *database.Tx) error {
    return tx.Schema().Create("features", func(table *database.Blueprint) {
        table.ID()
        table.String("name")
        table.String("scope")
        table.Text("value")
        table.Timestamps()
        table.Unique("name", "scope")
    })
}
```

Keep the unique index on `name` and `scope` so concurrent first-time checks for the same user always converge on a single stored value.

<a name="defining-features"></a>
## Defining features

Define a feature by annotating a function with `feature.Define`. Laravel discovers every `feature.Define` function automatically without manual registration, and you can organize them together in `internal/features/features.go`. The function receives the scope it evaluates for (typically `*User`) and returns whether the feature is active. For example, this flag enables a new API for staff and 1% of other users:

```go
// internal/features/features.go
import (
    "github.com/deonthomasgy/laravel-go/framework/feature"
    "github.com/deonthomasgy/laravel-go/framework/lottery"
    "github.com/deonthomasgy/laravel-go/app/models"
)

var NewAPI = feature.Define("new_api", func(user *models.User) bool {
    return user.IsStaff || lottery.Odds(1, 100).Draw()
})
```

The function runs once per user on their first check, and Laravel stores what it returns. Subsequent checks read the stored value directly without invoking the function again, so each user gets a single [lottery](lottery.md) draw and keeps that outcome.

`feature.Define` generates a unit struct with the same name as the function, which you pass when checking the feature. Misspelling a feature name fails at compile time.

> [!NOTE]
> Because `feature.Define` defines a unit struct with the function's name, writing `active, _ := feature.For(user).Active(ctx, NewAPI)` will not compile because Go treats `new_api` in the `let` pattern as the struct. Import the module instead and reference `features.NewAPI`.

<a name="stored-names"></a>
### Stored names

Laravel stores each flag under its function name unless you override it with `name`. Because renaming a function would orphan existing stored rows, preserve the original stored name when refactoring:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/feature"
    "github.com/deonthomasgy/laravel-go/app/models"
)

var NewServersAPI = feature.Define("new_api", func(user *models.User) bool {
    return user.IsStaff
})
```

You can also use `name` to give a flag a cleaner identifier for templates or admin pages, such as `purchase-button`.

<a name="services-and-config"></a>
### Async features, services, and config

A `feature.Define` function may be `asynchronous` and return a `error`, allowing it to query the database or external services. For example, this flag enables a new editor for authors with at least ten published posts:

```go
import (
    "context"
    "github.com/deonthomasgy/laravel-go/framework/feature"
    "github.com/deonthomasgy/laravel-go/app/models"
)

var NewEditor = feature.Define("new_editor", func(ctx context.Context, user *models.User) (bool, error) {
    count, err := models.Post().Query().
        Where("user_id", user.ID).
        WhereNotNull("published_at").
        Count(ctx)

    if err != nil {
        return false, err
    }

    return count >= 10, nil
})
```

If the function returns an error, the check propagates that error without storing anything, and the next check invokes the function again.

After the scope parameter, a flag function may also accept `Inject<T>` [services](container.md#in-handlers) and `Section<T>` [config sections](configuration.md#your-own-config-sections) in any order. Laravel resolves these only when the function runs on a scope's first check, so changing configuration later does not alter already-stored values.

<a name="rich-values"></a>
## Rich values

Not every feature is a simple boolean. For multi-variant experiments (such as testing three colors for a "Buy now" button), return `*T` where a non-nil value is active with that variant and `nil` is inactive. The value type must implement `json.Marshaler`, `Deserialize`, and `Clone`:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/feature"
    "github.com/deonthomasgy/laravel-go/app/models"
)

type ButtonColor string

const (
    ColorBlueSapphire ButtonColor = "blue-sapphire"
    ColorSeafoamGreen ButtonColor = "seafoam-green"
    ColorTartOrange   ButtonColor = "tart-orange"
)

var PurchaseButton = feature.Define("purchase-button", func(user *models.User) *ButtonColor {
    var color ButtonColor
    switch user.ID % 3 {
    case 0:
        color = ColorBlueSapphire
    case 1:
        color = ColorSeafoamGreen
    default:
        color = ColorTartOrange
    }
    return &color
})
```

Laravel stores rich values as JSON, such as `"seafoam-green"`. If a stored value can no longer be deserialized into the expected type (for example, after you remove an enum variant), Laravel re-runs the flag function and stores the new result.

<a name="checking-features"></a>
## Checking features

Every check pairs a feature with a scope, such as a user or a team. Call `.features()` on the scope (provided by the `HasFeatures` trait in the prelude), then call `active` or `value`.

<a name="users"></a>
### Users

User models support `.features()` automatically. In a handler, extract `Authenticated<User>` and call `active`:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/feature"
    "github.com/deonthomasgy/laravel-go/app/features"
)

func Index(r *httpx.Request) *httpx.Response {
    user := r.Context().Value("user").(*models.User)

    active, _ := feature.For(user).Active(r.Context(), features.NewAPI)
    if active {
        return servers.V2Index(r)
    }

    return servers.V1Index(r)
}
```

Use `value` to retrieve the typed result returned by the flag function, whether `bool` or a [rich value](#rich-values):

```go
val, _ := feature.For(user).Value(r.Context(), features.PurchaseButton)
if color, ok := val.(*features.ButtonColor); ok && color != nil {
    // Show the button in this color...
} else {
    // Don't show the button...
}
```

Laravel caches each resolved value in memory for the remainder of the current request, so checking the same feature multiple times for the same user queries the store only once. Subsequent requests read from the store again.

<a name="teams-and-other-scopes"></a>
### Teams and other scopes

To scope a feature to an entire team, such as a new billing page that every team member should see together, implement `HasFeatures` on your `Team` model. `FeatureKey` returns the stable identifier Laravel uses to store that team's values:

```go
import "github.com/deonthomasgy/laravel-go/framework/feature"

func (t *Team) FeatureKey() feature.ScopeKey {
    return feature.NewScopeKey("Team", t.ID)
}
```

Use a short, permanent scope kind such as `"Team"`. Changing the scope kind orphans previously stored values for that type.

A team-scoped flag function takes `*Team`. For example, this flag enables a new billing page for teams with 50 or more seats plus 1% of smaller teams:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/feature"
    "github.com/deonthomasgy/laravel-go/framework/lottery"
)

var BillingV2 = feature.Define("billing_v2", func(team *models.Team) bool {
    return team.Seats >= 50 || lottery.Odds(1, 100).Draw()
})
```

Check the feature directly on a loaded `Team`:

```go
active, _ := feature.For(team).Active(r.Context(), features.BillingV2)
if active {
    return httpx.Redirect(r, "/billing/v2")
}
```

Each flag is typed to its scope, so checking a team feature on a `User` fails to compile.

<a name="guests"></a>
### Guests

Flags that take `*User` evaluate to inactive for guests without running the function. To evaluate a flag for guests as well, accept `*models.User`. Laravel passes `nil` for guests, and all guests share a single stored value:

```go
var HolidayBanner = feature.Define("holiday_banner", func(user *models.User) bool {
    if user == nil {
        return true
    }
    return !user.IsStaff
})
```

In handlers accessible to both signed-in users and guests, extract `Auth<User>` and call `.features()` directly on the `*models.User` returned by `auth.user()` (when `nil`, Laravel evaluates the flag for a guest):

```go
func Home(r *httpx.Request) *httpx.Response {
    user := r.Context().Value("user").(*models.User)

    active, _ := feature.For(user).Active(r.Context(), features.HolidayBanner)
    if active {
        // Show the banner...
    }

    return httpx.HTML(r, "home", nil)
}
```

When you want to check or update the guest scope directly without an `*models.User`, call `feature.Guest()`.

<a name="application-wide-features"></a>
### Application-wide features

When a feature has a single value for everyone, such as a scheduled maintenance banner, define a `feature.Define` function with no scope parameter:

```go
var MaintenanceBanner = feature.Define("maintenance_banner", func() bool {
    return false
})
```

Check and update application-wide features using the top-level functions in `github.com/deonthomasgy/laravel-go/framework/feature`:

```go
active, _ := feature.Active(r.Context(), features.MaintenanceBanner)
if active {
    // ...
}
```

<a name="middleware"></a>
### Middleware

To restrict a route to users who have a feature enabled, attach `RequireFeature` middleware. When the feature is inactive, Laravel responds with `400 Bad Request`:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/routing"
    "github.com/deonthomasgy/laravel-go/framework/feature/middleware"
)

func RegisterRoutes(route *routing.Router) {
    route.Get("/api/servers", servers.Index).
        Use(middleware.RequireFeature(features.NewAPI))
}
```

To require multiple features, attach one `RequireFeature` per feature. To return a custom response when the feature is inactive, chain `.otherwise(..)` with a handler:

```go
route.Get("/servers", servers.Index).
    Use(middleware.RequireFeature(features.NewAPI).Otherwise(func(r *httpx.Request) *httpx.Response {
        return httpx.Redirect(r, "/upgrade")
    }))
```

`RequireFeature` supports user features and application-wide features. For team-scoped features, write custom [middleware](middleware.md) that resolves the team and calls `team.features().active(..)`.

<a name="sharing-features-with-pages"></a>
### Sharing features with pages

Frontend pages frequently need feature flags to show or hide UI elements. Calling `.all()` returns every feature defined for that scope type as a JSON object keyed by stored name, with inactive flags set to `false` and rich values serialized to JSON:

```json
{ "new_api": true, "purchase-button": "seafoam-green", "holiday_banner": false }
```

In an [Inertia](inertia.md) application, share this object from your middleware's [`share`](inertia.md#shared-data) method so every page receives it:

```go
// internal/http/middleware/handle_inertia_requests.go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/inertia"
    "github.com/deonthomasgy/laravel-go/framework/feature"
)

func (h *HandleInertiaRequests) Share(r *httpx.Request) (inertia.Props, error) {
    user, _ := r.Context().Value("user").(*models.User)
    features, err := feature.For(user).All(r.Context())
    if err != nil {
        return nil, err
    }

    return inertia.Props{
        "features": features,
    }, nil
}
```

For server-rendered [templates](templates.md), append `ShareFeatures` to your `web` middleware group in `main.go`:

```go
foundation.Configure().
    WithMiddleware(func(m *middleware.Collector) {
        m.Web(func(web *middleware.Group) {
            web.Append(middleware.ShareFeatures[*models.User]())
        })
    })
```

Templates can then call `feature(name)` with a flag's stored name. Passing an undefined flag name fails template rendering:

```jinja
{{ if feature "new_api" }}
    <a href="/api/docs">Try the new API</a>
{{ end }}

{{ if eq (feature "purchase-button") "tart-orange" }}
    <button class="bg-orange-500">Buy now</button>
{{ end }}
```

> [!WARNING]
> Hiding a link or button in the UI does not protect the route behind it. Always check the feature in the route's handler or guard it with [`RequireFeature`](#middleware).

<a name="eager-loading"></a>
### Eager loading

When rendering a list of scopes (such as a table of teams) and checking a feature on each, querying one by one causes an N+1 lookup against the store. Call `feature.Load` before the loop to fetch every scope's value in a single query:

```go
feature.Load(r.Context(), features.BillingV2, teams)

for _, team := range teams {
    active, _ := feature.For(team).Active(r.Context(), features.BillingV2)
    // ...
}
```

<a name="updating-values"></a>
## Updating values

You can update a scope's stored value programmatically (for example, granting a customer early access to a feature) from a handler, command, or job:

```go
feature.For(user).Activate(r.Context(), features.NewAPI)

feature.For(user).ActivateWith(r.Context(), features.PurchaseButton, features.ColorTartOrange)

feature.For(user).Deactivate(r.Context(), features.NewAPI)
feature.For(user).Forget(r.Context(), features.PurchaseButton)
```

Use `activate` for boolean flags and `ActivateWith` for rich-value flags. Calling `forget` deletes the stored row so the next check re-runs the flag function. For application-wide features, call the matching top-level functions such as `feature.Deactivate(ctx, features.MaintenanceBanner)`.

<a name="every-scope-at-once"></a>
### Every scope at once

Once a feature is ready for general release or an experiment has a winner, call `feature.Everyone()` to update every stored entry for that flag at once:

```go
feature.Everyone().Activate(r.Context(), features.NewAPI)

feature.Everyone().ActivateWith(r.Context(), features.PurchaseButton, features.ColorSeafoamGreen)
```

`activate`, `ActivateWith`, and `deactivate` only modify entries already stored in the database. Users who have never been checked will still receive the flag function's result on their first check, so update the function as well when finalizing a rollout. Calling `forget` deletes every stored entry so all scopes re-evaluate the function on their next check.

<a name="purging-features"></a>
### Purging features

Use the `feature:purge` command to delete stored feature rows from the store. Purging a feature that is still defined in your code causes it to be re-computed from its `feature.Define` function on the next check, while purging a removed feature cleans up its old rows:

```shell
go run main.go feature:purge new_api purchase-button
```

Running `feature:purge` with no names purges all stored features so every defined flag is re-evaluated. Pass `--except` to keep specific names, or pass `--except-defined` (for example, during deployment) to purge only flags that are no longer defined in your application:

```shell
go run main.go feature:purge --except-defined
```

<a name="flags-by-name"></a>
## Flags by name

An admin dashboard or API receives flag names as strings rather than compile-time `feature.Define` types. Call `feature.Find` to look up a flag by its stored name as an `AnyFlag` (returning `nil` if undefined). Every check and mutation method accepts `AnyFlag`, with rich values passed as JSON.

For example, this handler updates a flag for a user at `PUT /admin/users/{user}/flags` (protect the route with admin [authorization](authorization.md)):

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/feature"
)

type UpdateFlag struct {
    Name  string `validate:"required"`
    Value any
}

func Update(r *httpx.Request) *httpx.Response {
    user := r.Context().Value("user").(*models.User)
    var input UpdateFlag
    if err := r.Validate(&input); err != nil {
        return httpx.JSONError(r, 422, err)
    }

    flag, ok := feature.Find(input.Name)
    if !ok {
        return httpx.JSONError(r, 404, "Not Found")
    }

    if input.Value != nil {
        feature.For(user).ActivateWith(r.Context(), flag, input.Value)
    } else {
        feature.For(user).Deactivate(r.Context(), flag)
    }

    return httpx.NoContent(r)
}
```

The JSON value must deserialize into the flag's expected type (such as `"seafoam-green"` for `features.ColorSeafoamGreen`). An invalid JSON value returns a `422` response naming the flag without modifying the store. To list every flag defined in your application, call `feature.Defined()`.

<a name="custom-stores"></a>
## Custom stores

To persist feature flags in another backend, such as Redis or an external feature-flag service, implement `feature.Store`. Values are passed as JSON strings keyed by feature name and scope:

```go
import "github.com/deonthomasgy/laravel-go/framework/feature"

type RedisFeatureStore struct{}

func (s *RedisFeatureStore) GetMany(ctx context.Context, features []string, scopes []feature.ScopeKey) (feature.StoredValues, error) {
    // Read every pair's value in one round trip...
    panic("todo")
}

func (s *RedisFeatureStore) Add(ctx context.Context, f string, scope feature.ScopeKey, val string) (*string, error) {
    // Store the value unless the scope has one, returning any existing value...
    panic("todo")
}

func (s *RedisFeatureStore) Set(ctx context.Context, f string, scope feature.ScopeKey, val string) error {
    // Store the value, replacing any earlier one...
    panic("todo")
}

func (s *RedisFeatureStore) UpdateAll(ctx context.Context, f string, val string) error {
    // Replace every stored value of the feature...
    panic("todo")
}

func (s *RedisFeatureStore) Forget(ctx context.Context, f string, scope feature.ScopeKey) error {
    // Delete the scope's value...
    panic("todo")
}

func (s *RedisFeatureStore) Purge(ctx context.Context, features []string) error {
    // Delete every value of these features...
    panic("todo")
}

func (s *RedisFeatureStore) StoredNames(ctx context.Context) ([]string, error) {
    // Return the name of every feature that has a stored value...
    panic("todo")
}
```

`add` must check and insert atomically (such as an insert ignoring unique-key conflicts) so concurrent first-time checks agree on one value. Stores backed by a remote feature flag service can also implement `DefinedFor` to expose flags not declared in Go, which callers can look up via `user.features().find(name)`.

Register your custom store in `main.go` inside `WithServices`, then select it with `FEATURE_STORE=redis`:

```go
foundation.New(func(app *foundation.Application) {
    app.Features().Extend("redis", func(app *foundation.Application) (feature.Store, error) {
        return &RedisFeatureStore{}, nil
    })
})
```

Packages can register custom stores inside their [service provider's](packages.md#service-providers) `register` method via `app.features().extend(..)`.

<a name="testing"></a>
## Testing

Tests use the `memory` store by default, and each test runs with an isolated application starting from an empty store, so no `features` table is required.

Use `feature.Fake` to pin a feature's value across all scopes for the remainder of the test:

```go
import (
    "testing"
    "github.com/deonthomasgy/laravel-go/framework/feature"
    "github.com/deonthomasgy/laravel-go/framework/testing"
)

func TestNewAPIListsServers(t *testing.T) {
    app := testing.NewApp(t)

    feature.Fake(features.NewAPI, true)
    feature.Fake(features.PurchaseButton, features.ColorTartOrange)

    app.Get("/api/servers").AssertStatus(200)
}
```

To return different values per scope, call `feature.FakeUsing` with a closure taking the flag's scope parameter (such as `*User`):

```go
feature.FakeUsing(features.NewAPI, func(user *models.User) bool { return user.ID == 1 })
```

For features using a [lottery](lottery.md#testing), you can call `lottery.AlwaysWin()` or `lottery.AlwaysLose()`. In HTTP tests where a specific flag matters, prefer `feature.Fake` over `lottery.Fix`, because session garbage collection and `ShareFeatures` may consume fixed lottery draws before your handler runs.
