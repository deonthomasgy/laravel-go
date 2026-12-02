> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Dates and Time

- [Introduction](#introduction)
- [The current time](#the-current-time)
    - [Timezones](#timezones)
- [Formatting dates](#formatting-dates)
    - [Dates in views](#dates-in-views)
- [Date arithmetic](#date-arithmetic)
    - [Comparing dates](#comparing-dates)
    - [The time between dates](#the-time-between-dates)
- [Lengths of time](#lengths-of-time)
- [Parsing dates](#parsing-dates)
- [Storing dates](#storing-and-serializing-dates)
- [Testing](#testing)

<a name="introduction"></a>
## Introduction

Web applications constantly work with dates and timestamps, from displaying when a post was published to expiring invitations and trials. Laravel re-exports the [Go time package](https://pkg.go.dev/time) date and time library as `github.com/deonthomasgy/laravel-go/framework/time`, so you do not need to add a separate dependency. Go time package handles timezone conversions, daylight saving transitions, and calendar-aware arithmetic (so adding one month to January 31 lands on the end of February).

Most application code works with three types:

| Type | Use it for |
| --- | --- |
| `ZonedDateTime` | A moment paired with a timezone, used for formatting and calendar calculations (`time.Now()` returns one). |
| `Timestamp` | A timezone-independent instant, ideal for database storage and comparisons. |
| `time.Time` | A calendar date without a time of day, such as a birthday. |

The `Dates` trait in `github.com/deonthomasgy/laravel-go/framework/time` adds convenience helpers such as `Before(time.Now())`, `plus`, `minus`, `DiffInDays`, and `format` to all three types, and is included in the [prelude](prelude.md).

<a name="the-current-time"></a>
## The current time

`time.Now()` returns the current time as a `ZonedDateTime` in UTC. You may call it anywhere in your application, such as in a handler or a job:

```go
now := time.Now()

now.Year()             // 2026
now.Format("2006-01-02") // 2026-10-05
now.Weekday().String()  // Monday
```

Always read the time with `time.Now()`, not Go time package's `time.Now()` or the standard library's `time.Now()`, so your [tests](#testing) can move the clock. For today's date without a time, call `time.Now()`, which returns a `time.Time` in UTC.

<a name="timezones"></a>
### Timezones

Laravel has no application-wide timezone setting. Its clock, time travel in tests, and [scheduled tasks](scheduling.md#timezones) all use UTC. Keep your dates in UTC while you calculate and store them, and convert them with `In(loc)` when you show a user their local time:

```go
loc, _ := time.LoadLocation("America/Chicago")
chicago := time.Now().In(loc)
```

Go time package includes the IANA time zone database, so names such as `America/Chicago` work even on a server that doesn't have one installed.

<a name="formatting-dates"></a>
## Formatting dates

To show a date, call `format` with `strftime`'s `%` directives:

```go
import "github.com/deonthomasgy/laravel-go/framework/time"

now := time.Now()

now.Format("January 2, 2006")   // October 5, 2026
now.Format("Jan 2, 15:04")      // Oct 5, 14:30
now.Format("Monday, 3:04 PM")   // Monday, 2:30 PM
now.Format("2006-01-02")        // 2026-10-05
```

Go time package's documentation lists [every directive](https://pkg.go.dev/time/latest/jiff/fmt/strtime/). `format` panics on an invalid format, so cover the formats you write with a test. A `Timestamp` formats in UTC, so convert it with `In(loc)` first to show a user's local time.

<a name="dates-in-views"></a>
### Dates in views

In [templates](templates.md), the `date` filter formats a date with the same directives, and the `ForHumans` filter formats a relative time string matching [`ForHumans`](#the-time-between-dates) in Go. Without a format, `date` renders dates like `October 5, 2026`. Dates display in UTC unless you pass a `tz`:

```html
<time datetime="{{ post.created_at }}">{{ post.created_at|date }}</time>   {# October 5, 2026 #}
{{ post.created_at|date("%b %-d, %H:%M") }}                               {# Oct 5, 14:30 #}
{{ post.created_at|date(tz="America/Chicago") }}                          {# October 5, 2026 #}
{{ post.created_at|for_humans }}                                           {# 3 minutes ago #}
```

<a name="date-arithmetic"></a>
## Date arithmetic

To find the date a week from now or three days ago, call `plus` or `minus` with a span. Each returns a new date and leaves the original as it was. `ToSpan`, which the prelude also imports, builds spans from integers in any unit:

```go
import "github.com/deonthomasgy/laravel-go/framework/time"

now := time.Now()

now.AddDate(0, 0, 7)              // plus 1 week
now.AddDate(0, 0, -3)             // minus 3 days
now.Add(2*time.Hour + 30*time.Minute)
now.AddDate(0, 1, 0)              // plus 1 month
```

Days, weeks, and months follow the date's timezone, so adding a day across a daylight saving change preserves the same time of day. For spans from user input, use Go time package's `Add` and `Sub` instead, which return an error rather than panicking when the computed date falls outside the years -9999 to 9999.

To move a date to the start or end of a period, such as to count the orders placed today, use these Go time package methods. Each returns a `(value, error)`:

```go
import "github.com/deonthomasgy/laravel-go/framework/time"

now.StartOfDay()
now.EndOfDay()
now.FirstOfMonth()
now.LastOfMonth()
now.Round(time.Minute)
```

<a name="comparing-dates"></a>
### Comparing dates

To check whether a date has passed, use `Before(time.Now())`, or `After(time.Now())` for one that hasn't come yet. Both compare with `time.Now()`. This handler sends users to the billing page once their 30-day trial is over:

```go
func Show(r *httpx.Request) *httpx.Response {
    user := auth.User(r)

    if user.CreatedAt.AddDate(0, 0, 30).Before(time.Now()) {
        return httpx.Redirect("/billing")
    }

    return httpx.HTML("dashboard", map[string]any{
        "name": user.Name,
    })
}
```

The other checks are `IsToday`, `IsTomorrow`, `IsYesterday`, `IsWeekend`, and `IsWeekday`. They use a `ZonedDateTime`'s own timezone, and UTC for a `Timestamp`. Just after midnight UTC, it's still yesterday in Chicago, so convert the date before you ask about a user's day:

```go
loc, _ := time.LoadLocation("America/Chicago")
time.IsToday(user.CreatedAt.In(loc))
```

To compare two dates, use operators such as `<` and `==`, or `IsSameDay` and `IsBetween` (`IsBetween` is inclusive of both endpoints):

```go
startsAt := time.Now()
endsAt := startsAt.AddDate(0, 0, 7)

if invoice.PaidAt.Before(invoice.DueAt) {
    // Paid before the due date...
}

if time.IsSameDay(event.StartsAt, event.EndsAt) {
    // Single-day event...
}

if time.IsBetween(time.Now(), startsAt, endsAt) {
    // Promotion is currently active...
}
```

<a name="the-time-between-dates"></a>
### The time between dates

To show how many days a trial has left, count the whole days until it ends with `DiffInDays`. `DiffInHours`, `DiffInMinutes`, and `DiffInSeconds` count the other units. The result is negative when the other date is earlier:

```go
trialEndsAt := user.CreatedAt.AddDate(0, 0, 30)

daysLeft := time.DiffInDays(time.Now(), trialEndsAt)
```

For a span broken across several units, such as 2 hours and 30 minutes, use Go time package's `until` and `since`. Pass a `(Unit, &date)` tuple when you want to specify the largest unit in the span:

```go
import "github.com/deonthomasgy/laravel-go/framework/time"

elapsed := finishedAt.Sub(startedAt)

elapsed.Hours()   // 2
elapsed.Minutes() // 30 (total minutes)

remaining := time.Until(deadline)

int(remaining.Hours() / 24) // 4
int(remaining.Hours()) % 24 // 6
```

`ForHumans` formats a date as a human-readable relative string:

```go
time.ForHumans(user.CreatedAt)                  // 3 minutes ago
time.ForHumans(user.CreatedAt.AddDate(0, 0, 30)) // in 4 weeks
time.ForHumans(time.Now())                       // today
```

In a table or activity feed, use `CompactForHumans` to shorten the unit while keeping `ago` or `in`:

```go
time.CompactForHumans(user.CreatedAt) // 3m ago
```

<a name="lengths-of-time"></a>
## Lengths of time

Whenever a Laravel API accepts a duration, such as a cache TTL or a job delay, pass a span like `10.minutes()`. For example, this caches the user count for ten minutes:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/cache"
    "time"
)

count := User.Query().Count()

cache.Put(r.Context(), "users:count", count, 10*time.Minute)
```

Job delays and temporary URL expirations also accept an explicit target date such as `time.Now().EndOfDay()`.

When Laravel stores or exposes a configured duration (such as your session lifetime), it uses `ExactDuration`. You may compare it directly against a span (such as `lifetime > 1.hour()`), and it dereferences to `time.Duration` for standard library or third-party APIs. To assign one in [configuration](configuration.md), call `.into()` on a span in `app.go`:

```go
foundation.New(func(app *foundation.Application, config *config.Config) {
    config.Session.Lifetime = 2 * time.Hour
})
```

<a name="parsing-dates"></a>
## Parsing dates

When dates arrive as strings from a form, API, or file, call `parse` with the target type:

```go
import "time"

timestamp, _ := time.Parse(time.RFC3339, "2026-10-05T19:30:00Z")
zoned, _ := time.Parse("2006-01-02T15:04:05-07:00", "2026-10-05T14:30:00-05:00")
date, _ := time.Parse("2006-01-02", "2026-10-05")
```

To construct a date from individual calendar components, such as a meeting scheduled for 2:30 PM in Chicago, start from `time.Date`:

```go
loc, _ := time.LoadLocation("America/Chicago")
meeting := time.Date(2026, 10, 5, 14, 30, 0, 0, loc)
```

Request [input](requests.md#retrieving-input) deserializes directly into these types. In a [validated form](validation.md#calendar-dates), a `time.Time` field validates calendar dates and a `Timestamp` field validates [timestamps with a UTC offset](validation.md#date-times). For custom formats, apply [`Format`](validation.md#date-formats) to a `string` field and parse it with `time.Parse("02/01/2006", input)`.

<a name="storing-and-serializing-dates"></a>
## Storing dates

Store instants such as a post's `CreatedAt` as `Timestamp`, and convert them to `ZonedDateTime` when formatting for a user's local timezone. `Timestamp` maps to the columns created by [`timestamps()`](schema.md#column-types) and `SoftDeletes()`, while `time.Time` maps to `date` columns:

```go
type Post struct {
	Title       string
	PublishedOn *time.Date
	CreatedAt   time.Timestamp
}

func Example(ctx context.Context) error {
	var recent []Post
	return db.Table("posts").
		Where("created_at", ">", time.Now().Minus(time.Days(7))).
		Get(&recent)
}
```

By default, Laravel stores timestamps with microsecond precision (6 fractional digits) and truncates outgoing values to that precision before writing them to the database. You can customize this with `DbTimePrecision`; see [time precision](database.md#time-precision) in the database guide for details.

Go time package's types support encoding/json. A `Timestamp` serializes as RFC 3339 text, such as `"2026-10-05T19:30:00Z"`, so it round-trips through JSON and [Inertia](inertia.md) props. To learn how each database engine stores dates and timestamps, check out [dates and timestamps](database.md#dates-and-timestamps) in the database guide.

<a name="testing"></a>
## Testing

To test code that depends on the time, such as the trial in [Comparing dates](#comparing-dates), move the application's clock forward with `travel` instead of waiting:

```go
func TestDashboardRedirectsToBillingAfterTrial(t *testing.T) {
    app := foundation.New(configure)
    user := models.Create(models.User{
        Name:     "Taylor Otwell",
        Email:    "taylor@laravel.com",
        Password: "password",
    })

    app.Travel(31 * 24 * time.Hour)

    testing.Get("/dashboard").
        ActingAs(user).
        AssertRedirect("/billing")
}
```

For additional clock helpers and details on freezing time between calls, check out [time travel](testing.md#time-travel) in the testing guide.
