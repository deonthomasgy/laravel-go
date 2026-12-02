> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Authorization

- [Introduction](#introduction)
- [Writing policies](#writing-policies)
    - [Policy responses](#denying-with-a-message)
    - [Abilities without a record](#abilities-without-a-record)
    - [Guests](#guests)
    - [Allowing administrators everything](#before)
    - [Asynchronous checks](#asynchronous-checks)
- [Checking abilities](#checking-abilities)
    - [Authorizing via Auth or Request](#checking-the-current-user)
    - [Passing more arguments](#passing-more-arguments)
    - [Authorizing a form](#authorizing-a-form)
    - [Checking types other than users](#checking-types-other-than-users)
- [Sharing abilities with the frontend](#sharing-abilities-with-the-frontend)
    - [In views](#sharing-abilities-in-views)
    - [With Inertia](#sharing-abilities-with-inertia)
- [Testing](#testing)

<a name="introduction"></a>
## Introduction

While [authentication](authentication.md) identifies who the current user is, authorization determines which actions they are permitted to perform. For example, in a blog application, any user may read a published post, while only its author may edit or delete it.

Laravel organizes authorization rules into policies. Each policy is a struct whose methods define abilities (such as `update` or `delete`) for a specific model or resource. Because you pass the policy method itself when checking an ability, misspelled names or mismatched model types are caught at compile time:

```go
if err := auth.Authorize(ctx, user, policies.Post.Update, post); err != nil {
    return err
}
```

<a name="writing-policies"></a>
## Writing policies

Define a policy by annotating an method set with ``policy:"..."``, typically on a unit struct named after the model. Each method accepts the user first, followed by the model (if applicable), and returns whether the action is allowed.

For example, suppose each `Post` model stores the author's `UserID`. This policy (placed in `internal/policies/post.go`, or directly alongside the model in `internal/models/post.go`) allows only the author to update or delete a post:

```go
package policies

import (
    "github.com/deonthomasgy/laravel-go/framework/policy"
    "github.com/deonthomasgy/laravel-go/internal/models"
)

type postPolicy struct{}

var Post postPolicy

func (p postPolicy) Update(user *models.User, post *models.Post) bool {
    return user.ID == post.UserID
}

func (p postPolicy) Delete(user *models.User, post *models.Post) bool {
    return user.ID == post.UserID
}
```

If you define a policy alongside its model in `internal/models/post.go`, re-export it from `internal/models/models.go`:

```go
// internal/models/models.go
package models

// In Go, models are typically grouped in one package or sub-packages.
// Exporting Post, PostFactory, PostPolicy, User, UserFactory happens via uppercase naming.
```

If you prefer keeping policies in their own `src/policies` directory, declare the `policies` module in `cmd/app/main.go` (as [adding your own modules](structure.md#adding-your-own-modules) describes) and re-export each policy from `internal/policies/policies.go`:

```go
// internal/policies/policies.go
package policies

// Exported policies are accessed via the package members.
var Post postPolicy
```

Name each method after the action it allows. The usual names are `ViewAny`, `view`, `create`, `update`, `delete`, `restore`, and `ForceDelete`, but you may add any ability your application needs.

Because ``policy:"..."`` treats every function in the block as an ability, place shared helper functions in a separate method set without ``policy:"..."``:

```go
func (p postPolicy) Update(user *models.User, post *models.Post) bool {
    return p.owns(user, post)
}

func (p postPolicy) Delete(user *models.User, post *models.Post) bool {
    return p.owns(user, post)
}

func (p postPolicy) owns(user *models.User, post *models.Post) bool {
    return user.ID == post.UserID
}
```

<a name="denying-with-a-message"></a>
### Policy responses

A policy method returning `false` denies the action with a `403` status and the default message "This action is unauthorized." To return a custom denial message instead, return an `Access` response using `policy.Allow()` and `policy.Deny("value")`:

```go
import "github.com/deonthomasgy/laravel-go/framework/policy"

func (p postPolicy) Update(user *models.User, post *models.Post) *policy.Access {
    if user.ID == post.UserID {
        return policy.Allow()
    }

    return policy.Deny("You do not own this post.")
}
```

When you want to hide whether a record exists from unauthorized users (such as another team's private project), return `policy.DenyAsNotFound()`, which responds with a `404` status instead of `403`:

```go
func (p projectPolicy) View(user *models.User, project *models.Project) *policy.Access {
    if user.TeamID == project.TeamID {
        return policy.Allow()
    }

    return policy.DenyAsNotFound()
}
```

If you need a different HTTP status code altogether, call `policy.DenyWithStatus(value)`, which responds with that status code and its standard reason phrase:

```go
policy.DenyWithStatus(401)
```

<a name="abilities-without-a-record"></a>
### Abilities without a record

Some abilities don't involve a record yet, such as creating a post. Their methods take only the user. This one lets users create posts once they've verified their email:

```go
func (p postPolicy) Create(user *models.User) bool {
    return user.EmailVerifiedAt != nil
}
```

Abilities that don't involve a specific model, such as viewing an admin dashboard, go in their own policy. For example, suppose your users have an `IsAdmin` column:

```go
package policies

import "github.com/deonthomasgy/laravel-go/internal/models"

type adminPolicy struct{}

var Admin adminPolicy

func (p adminPolicy) ViewDashboard(user *models.User) bool {
    return user.IsAdmin
}
```

<a name="guests"></a>
### Guests

By default, a policy method accepting `*User` automatically denies guests without running. To evaluate guests explicitly, accept `*models.User`, which receives `nil` for unauthenticated visitors. For example, suppose posts have a `published` column so anyone may view published posts while only authors may view drafts:

```go
func (p postPolicy) View(user *models.User, post *models.Post) bool {
    return post.Published || (user != nil && user.ID == post.UserID)
}
```

<a name="before"></a>
### Allowing administrators everything

Sometimes you may have administrators who are permitted to perform every action a policy covers. Rather than check `IsAdmin` in every method, add a `before` method. It takes the user and returns an `*bool`:

```go
func (p postPolicy) Before(user *models.User) *bool {
    if user.IsAdmin {
        b := true
        return &b
    }
    return nil
}
```

The `before` method executes automatically before every other method in the policy:

- Returning a non-nil value immediately grants permission without running the requested ability method.
- Returning a non-nil value immediately denies permission.
- Returning `nil` falls through to the requested ability method (such as `update` or `delete`) so it can decide for itself.

Because `before` receives `*User`, it is skipped for unauthenticated guests, allowing guest-accessible methods that accept `*models.User` to evaluate guests directly.

If your `before` check needs to know which ability is being evaluated (for example, allowing administrators everything except permanently deleting posts), accept the method's name as a second `string` parameter:

```go
func (p postPolicy) Before(user *models.User, ability string) *bool {
    if ability == "ForceDelete" {
        return nil
    }

    if user.IsAdmin {
        b := true
        return &b
    }
    return nil
}
```

<a name="asynchronous-checks"></a>
### Asynchronous checks

When an authorization check needs to query the database, make the policy method `asynchronous` and return `error`. For example, this policy allows authors to delete a post only while it has no comments:

```go
import (
    "context"
    "github.com/deonthomasgy/laravel-go/framework/policy"
    "github.com/deonthomasgy/laravel-go/internal/models"
)

func (p postPolicy) Delete(ctx context.Context, user *models.User, post *models.Post) (*policy.Access, error) {
    if user.ID != post.UserID {
        return policy.Deny("You do not own this post."), nil
    }

    exists, err := models.Comments().Where("post_id", post.ID).Exists(ctx)
    if err != nil {
        return nil, err
    }

    if exists {
        return policy.Deny("You can't delete a post with comments."), nil
    }

    return policy.Allow(), nil
}
```

If an asynchronous policy method returns an `Err` (such as from a failed database query), Laravel fails the request with a `500` server error rather than treating it as an authorization denial.

<a name="checking-abilities"></a>
## Checking abilities

Once your policy is defined, check abilities in your handlers using `authorize` or `can` on your user type, passing the policy method followed by any additional arguments.

In a handler, extract the signed-in user with `Authenticated<User>` and resolve the target model via [route model binding](models.md#route-model-binding):

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/auth"
    "github.com/deonthomasgy/laravel-go/framework/inertia"
    "github.com/deonthomasgy/laravel-go/internal/policies"
)

func Edit(request *httpx.Request) *httpx.Response {
    user := auth.User(request)
    post := request.Param("post") // Type assertion/binding omitted for brevity

    if err := auth.Authorize(request.Context(), user, policies.Post.Update, post); err != nil {
        return httpx.JSONError(err, 403)
    }

    return inertia.Render(request, "Posts/Edit", map[string]any{"post": post})
}

func Show(request *httpx.Request) *httpx.Response {
    user := auth.User(request)
    post := request.Param("post")

    canDelete := auth.Can(request.Context(), user, policies.Post.Delete, post)

    return inertia.Render(request, "Posts/Show", map[string]any{
        "post":      post,
        "canDelete": canDelete,
    })
}
```

`authorize` returns an error when denied so `?` aborts the handler with the [configured status and message](#denying-with-a-message), while `can` returns a `bool` so you can branch on it yourself.

Both methods come from the `Authorizable` trait imported by the [prelude](prelude.md) and automatically implemented for every `Authenticatable` model.

For abilities that do not take a model or any additional arguments beyond the user (such as `policies.Post.Create`), pass `()` as the second argument:

```go
func Create(request *httpx.Request) *httpx.Response {
    user := auth.User(request)

    if err := auth.Authorize(request.Context(), user, policies.Post.Create, nil); err != nil {
        return httpx.JSONError(err, 403)
    }

    return inertia.Render(request, "Posts/Create", nil)
}
```

<a name="checking-the-current-user"></a>
### Authorizing via Auth or Request

When a route is accessible to guests as well as signed-in users, call `can` or `authorize` on `Auth<User>` or `Request`:

```go
func Show(request *httpx.Request) *httpx.Response {
    user := auth.User(request)
    post := request.Param("post")

    if err := auth.Authorize(request.Context(), user, policies.Post.View, post); err != nil {
        return httpx.JSONError(err, 403)
    }

    // ...
}

func Create(request *httpx.Request) *httpx.Response {
    if err := auth.AuthorizeRequest(request, policies.Post.Create, nil); err != nil {
        return httpx.JSONError(err, 403)
    }

    // ...
}
```

Guests receive a `403` from `authorize` and `false` from `can` unless the policy method accepts [`*models.User`](#guests).

<a name="passing-more-arguments"></a>
### Passing more arguments

A policy method may accept up to three additional arguments after the user when a decision depends on multiple models. For example, suppose an author may move a post into a `Category` only if that category is unlocked:

```go
package policies

import "github.com/deonthomasgy/laravel-go/internal/models"

func (p postPolicy) MoveTo(user *models.User, post *models.Post, category *models.Category) bool {
    return user.ID == post.UserID && !category.Locked
}
```

Pass two or three arguments as a tuple, in the method's order:

```go
err := auth.Authorize(ctx, user, policies.Post.MoveTo, post, category)
```

<a name="authorizing-a-form"></a>
### Authorizing a form

A [form type](validation.md#authorizing-the-request) can authorize the incoming request automatically using ``authorize:"value"``, so your handler does not need to call `authorize` itself. When the policy method expects a model (such as `Post` on a `/posts/{post}` route), pass `route("post")` to resolve that route parameter and pass the model to the policy:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/internal/policies"
)

type UpdatePost struct {
    Title string `validate:"required,max:255" authorize:"PostPolicy.Update,route:post"`
}

func Update(request *httpx.Request, input UpdatePost) *httpx.Response {
    // Only users who may update the post get here, with a valid title...

    return httpx.Redirect().Back()
}
```

`Valid<UpdatePost>` checks `policies.Post.Update` for the current user before it validates the input. A user who may not update the post gets the denial's response, not validation errors.

For an ability without a record, leave out the arguments, as in ``authorize:"PostPolicy.Create"``. List several records in the method's order, as in `authorize:"PostPolicy.MoveTo,route:post,route:category"`.

<a name="checking-types-other-than-users"></a>
### Checking types other than users

A policy may decide abilities for a type other than your user, such as a team whose plan limits how many projects it has. Implement `Authorizable` for the type with an empty method set, and write the policy with the type first:

```go
package policies

import "github.com/deonthomasgy/laravel-go/internal/models"

type projectPolicy struct{}

var Project projectPolicy

func (p projectPolicy) Create(team *models.Team) bool {
    return team.ProjectsCount < team.ProjectLimit
}
```

Then check the team as you would a user, such as in a handler for the route `/teams/{team}/projects`:

```go
func Store(request *httpx.Request, team *models.Team) *httpx.Response {
    if err := auth.Authorize(request.Context(), team, policies.Project.Create, nil); err != nil {
        return httpx.JSONError(err, 403)
    }

    // ...
}
```

Every method of a policy takes the same type first. To check abilities for both users and teams, write a policy for each.

<a name="sharing-abilities-with-the-frontend"></a>
## Sharing abilities with the frontend

Your pages often need to know what the user may do, so they can hide an **Edit** button from someone who cannot edit. Check the abilities on the server and pass the results to your views or Inertia pages.

<a name="sharing-abilities-in-views"></a>
### In views

For server-rendered [views](views.md), evaluate the abilities in your handler and pass them through `data!`:

```go
func Show(request *httpx.Request) *httpx.Response {
    user := auth.User(request)
    post := request.Param("post")

    can := map[string]bool{
        "update": auth.Can(request.Context(), user, policies.Post.Update, post),
        "delete": auth.Can(request.Context(), user, policies.Post.Delete, post),
    }

    return httpx.HTML("posts.show", map[string]any{
        "post": post,
        "can":  can,
    })
}
```

Then branch on those booleans in your template:

```html
{% if can.update %}
    <a href="/posts/{{ post.id }}/edit">Edit</a>
{% endif %}
```

For abilities that every template needs, share them for the current request with [`view.Share`](views.md#sharing-data-with-all-views) inside a middleware.

<a name="sharing-abilities-with-inertia"></a>
### With Inertia

With [Inertia](inertia.md), pass the checked abilities as props:

```go
func Show(request *httpx.Request) *httpx.Response {
    user := auth.User(request)
    post := request.Param("post")

    can := map[string]bool{
        "update": auth.Can(request.Context(), user, policies.Post.Update, post),
        "delete": auth.Can(request.Context(), user, policies.Post.Delete, post),
    }

    return inertia.Render(request, "Posts/Show", map[string]any{
        "post": post,
        "can":  can,
    })
}
```

For abilities that every page needs, such as whether the user may create posts, return them from your Inertia middleware's [`share`](inertia.md#shared-data) method, in `src/http/middleware`:

```go
func (m *HandleInertiaRequests) Share(request *httpx.Request) map[string]any {
    user := auth.User(request)

    return map[string]any{
        "auth": map[string]any{
            "user": user,
            "permissions": map[string]any{
                "post": map[string]any{
                    "create": auth.Can(request.Context(), user, policies.Post.Create, nil),
                },
            },
        },
    }
}
```

A hidden button does not protect an endpoint, so the handler for the action must still call `authorize`.

<a name="testing"></a>
## Testing

To test a handler's authorization, send requests as different users with [`ActingAs`](authentication.md#testing), and check each response:

```go
func TestOnlyTheAuthorMayUpdateAPost(t *testing.T) {
	app := foundation.New()

	author := models.UserFactory.Create(map[string]any{
		"Name":     "Taylor",
		"Email":    "taylor@laravel.com",
		"Password": "password",
	})

	other := models.UserFactory.Create(map[string]any{
		"Name":     "Abigail",
		"Email":    "abigail@laravel.com",
		"Password": "password",
	})

	post := models.PostFactory.Create(map[string]any{
		"UserID":    author.ID,
		"Title":     "Hello",
		"Published": true,
	})

	testing.Request(app, "PUT", "/posts/"+post.ID).
		ActingAs(other).
		JSON(map[string]any{"title": "Goodbye"}).
		AssertStatus(403).
		AssertJSON("message", "You do not own this post.")

	testing.Request(app, "PUT", "/posts/"+post.ID).
		ActingAs(author).
		JSON(map[string]any{"title": "Goodbye"}).
		AssertStatus(302)
}
```

A policy method is an ordinary function, so a unit test may also call it directly with records you build in the test, as in `policies.Post.Update(user, post)`. `before` runs in a direct call too.
