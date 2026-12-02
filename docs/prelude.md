> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# The Prelude

- [Introduction](#introduction)
- [What the prelude includes](#what-the-prelude-includes)
- [Importing everything else](#importing-everything-else)
- [The testing prelude](#the-testing-prelude)

<a name="introduction"></a>
## Introduction

Most files in your application use the same handful of Laravel types: requests, responses, redirects, the router, and views. Instead of importing each one, you may import Laravel's prelude at the top of the file:

```go
import "github.com/deonthomasgy/laravel-go/framework/httpx"

type Rename struct {
    Name *string `json:"name"`
}

func Store(request *httpx.Request) *httpx.Response {
    var input Rename
    if err := request.BindJSON(&input); err != nil || input.Name == nil {
        return httpx.JSONError(422, "Unprocessable Entity")
    }

    // ...

    return httpx.Redirect().Back()
}
```

Most examples in these docs assume this import.

<a name="what-the-prelude-includes"></a>
## What the prelude includes

The prelude includes the types most handlers and route files use:

- `Request`, `Response`, `Redirect`, `Json`, `Query`, and `StatusCode`
- `Router` and `Params` for your routes
- `Session`, `Inject`, and `Application`
- `Valid` for [validated input](validation.md#validation-quickstart), and `Authenticated` for [the logged-in user](authentication.md#retrieving-the-logged-in-user)
- The `route!` and `redirect!` macros for [route URLs](urls.md#urls-for-routes) and [redirects](responses.md#redirecting-to-routes)
- The `view` function and `data!` macro for [views](views.md)
- The `Enum` and `Newtype` implements, for your own enums and single-field structs in [model columns](models.md#enum-columns) and [form fields](validation.md#enum-and-id-fields)

It also adds methods to types you already use:

- `context` and `context.WithValue` on results, for [adding error context](errors.md#adding-context)
- `httpx.Abort` on options
- `can` and `authorize` for [authorization](authorization.md#checking-abilities)
- `features` for [feature flags](feature-flags.md#checking-features)
- `validation.Unique` and `validation.Exists` for [database validation rules](validation.md#database-records)
- [string helpers](strings.md) such as `snake`, and [date helpers](time.md) such as `t.Before(time.Now())`
- Spans such as `5.minutes()`
- `httpx.WithCookie` and `httpx.WithoutCookie` on responses
- `load` on a list of models and `with` on a relation, for [eager loading](model-relationships.md#eager-loading)

These methods come from traits, so they only work in files that import the prelude. If the compiler says a method such as `httpx.Abort` doesn't exist, check the file's imports.

<a name="importing-everything-else"></a>
## Importing everything else

Import everything else from its own module, such as `foundation.ServiceProvider` or `view.View`. The first example in each section of these docs shows its imports, and the examples after it assume them.

The prelude leaves out Laravel's `(value, error)` and `Error` types so they don't replace Go's own. Write them as `*httpx.Response` and `error`, as the handler above does.

<a name="the-testing-prelude"></a>
## The testing prelude

In your tests, import the testing prelude instead. It includes everything in the prelude, plus what your tests need to exercise your application:

- `get`, `post`, and the other request methods, to send requests to your application
- `command`, to run your console commands
- `testing.AssertDatabaseHas` and the other database assertions
- The `json!` macro, for JSON request bodies and assertions

With that one import, a test can send a request and check what your application stored:

```go
import (
    "testing"
    "github.com/deonthomasgy/laravel-go/framework/foundation"
    ltesting "github.com/deonthomasgy/laravel-go/framework/testing"
)

func TestMessagesCanBePosted(t *testing.T, app *foundation.Application) {
    ltesting.Request(app, "POST", "/messages").
        JSON(map[string]any{"body": "Hello!"}).
        Send().
        AssertStatus(302)

    ltesting.AssertDatabaseHas(t, app, "messages", map[string]any{
        "body": "Hello!",
    })
}
```

When you're ready to write tests of your own, the [testing guide](testing.md) walks you through everything the test client can do, from acting as a logged-in user and checking your database to faking HTTP requests and traveling through time.
