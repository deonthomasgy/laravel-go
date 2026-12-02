> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Lottery

- [Introduction](#introduction)
- [Drawing](#drawing)
- [Testing](#testing)

<a name="introduction"></a>
## Introduction

Sometimes you want code to run on only a fraction of your requests, such as logging extra diagnostics for 1 request in 100 or showing a feedback survey to 1 visitor in 20. `Lottery` decides whether an action runs based on the odds you specify. Laravel uses a lottery internally to prune expired [sessions](session.md#the-database-session-table) on 2 out of every 100 requests.

<a name="drawing"></a>
## Drawing

Define a lottery with `lottery.Odds(wins, outOf)` and call `draw()`, which returns `true` when the draw wins. You may draw anywhere in your application, such as inside a handler or middleware. For example, this dashboard handler shows a survey on 1 visit in 20:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/inertia"
    "github.com/deonthomasgy/laravel-go/framework/lottery"
)

func Show(user User) *inertia.Response {
    survey := lottery.Odds(1, 20).Draw()

    return inertia.Render("Dashboard", map[string]any{
        "user":   user,
        "survey": survey,
    })
}
```

Every call to `draw` is a new draw, so the same user sees the survey on some visits and not on others. When each user should get one draw and keep its result, such as when you roll a new feature out to 1 user in 10, draw inside a [feature flag](feature-flags.md#defining-features) instead. Laravel stores the flag's result for each user.

<a name="testing"></a>
## Testing

A random result makes a test flaky, so you may decide the result of every draw in a test. This test makes every draw win, so the dashboard always asks for feedback:

```go
import (
    "testing"
    "github.com/deonthomasgy/laravel-go/framework/lottery"
    "github.com/deonthomasgy/laravel-go/framework/foundation"
)

func TestTheDashboardAsksForFeedback(t *testing.T) {
    app := foundation.App()

    user := CreateUser(User{
        Name:     "Taylor",
        Email:    "taylor@laravel.com",
        Password: "password",
    })

    lottery.AlwaysWin()

    app.Get("/dashboard").
        ActingAs(user).
        AssertInertia().
        Equals("survey", true)
}
```

These functions decide every draw in the test's application, including the session cleanup draw and the draws in your feature flags:

```go
// Every draw wins, whatever its odds...
lottery.AlwaysWin()

// Every draw loses, whatever its odds...
lottery.AlwaysLose()

// The next draw wins, then one loses, then draws are random again...
lottery.Fix([]bool{true, false})

// Draws are random again...
lottery.DetermineResultsNormally()
```

Each test runs with an isolated application, so calling `AlwaysWin` in one test never affects draws in tests running in parallel.

`lottery.Fix` supplies predetermined results to draws in the order they occur across the application. In an HTTP test, session middleware draws for cleanup before your handler runs, and middleware such as [`ShareFeatures`](feature-flags.md#sharing-features-with-pages) may draw as well. To control a handler's draw reliably, use `AlwaysWin` or `AlwaysLose`, or use [`feature.Fake`](feature-flags.md#testing) to pin a specific feature flag.
