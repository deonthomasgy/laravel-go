> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# SMS

- [Introduction](#introduction)
- [Configuration](#configuration)
    - [Telnyx](#telnyx)
    - [Adding senders](#adding-senders)
- [Sending messages](#sending-messages)
    - [Phone numbers](#phone-numbers)
    - [Queueing messages](#queueing-messages)
- [Testing](#testing)

<a name="introduction"></a>
## Introduction

Text messages reach users who aren't looking at their email, which makes them a good fit for sign-in codes and urgent alerts. The `sms` module sends text messages through [Telnyx](https://telnyx.com) in production, and writes them to your log in development.

When you want to reach users on more than one channel, such as an email and a text message about the same paid invoice, send a [notification](notifications.md#sms-messages) instead. Notifications send their text messages with the configuration on this page.

<a name="configuration"></a>
## Configuration

Laravel reads its SMS configuration from these environment variables:

| Variable | Sets | Default |
| --- | --- | --- |
| `SMS_SENDER` | The default sender | `log` |
| `SMS_FROM` | The number, short code, or sender ID that messages come from | None |
| `SMS_QUEUE_CONNECTION`, `SMS_QUEUE` | Where [queued messages](#queueing-messages) go | The default queue connection and queue |

By default, Laravel uses the `log` sender so new applications never send real text messages until you configure Telnyx. It logs each recipient at `info` and the message body at `debug`. To view message bodies locally, such as sign-in codes during development, raise the log level for SMS:

```ini
LOG_LEVEL=info,laravelgo/sms=debug
```

<a name="telnyx"></a>
### Telnyx

Create an API key in the Telnyx portal, then select the `telnyx` sender:

```ini
SMS_SENDER=telnyx
SMS_FROM=+15555550100
TELNYX_KEY=KEY0123
```

Telnyx needs to know which number a message comes from, so set `SMS_FROM`, `TELNYX_MESSAGING_PROFILE_ID`, or both. With only a messaging profile, Telnyx picks a number from the profile's number pool.

`send` returns once Telnyx accepts a message, but a carrier may still refuse to deliver it. US carriers, for example, block messages from numbers that aren't registered for 10DLC. You'll find those failures in the message's status in the Telnyx portal, not in an error from `send`.

<a name="adding-senders"></a>
### Adding senders

If your application needs a second Telnyx account or messaging profile, such as separating on-call alerts from customer messages, register a named sender in `app/app.go`:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/foundation"
    "github.com/deonthomasgy/laravel-go/framework/sms/telnyx"
)

foundation.New(func(app *foundation.Application) {
    app.Configure(func(config *config.Config) {
        key := config.Env("TELNYX_ALERTS_KEY", "")

        config.SMS.AddSender("alerts", telnyx.New(key).
            MessagingProfileID("40017f8e-49bd-4f6a-a7a2-9c1b5d7a2f61").
            From("+15555550150"))
    })
})
```

A sender's `from` number replaces `SMS_FROM` for its messages, falling back to `SMS_FROM` when unset. Setting a number [on the message itself](#sending-messages) overrides both.

To send through the `alerts` sender, name it with `sender`. It works with `send` and `queue`:

```go
import "github.com/deonthomasgy/laravel-go/framework/sms"

err := sms.To("+15555550123").Sender("alerts").Send(ctx, "The deploy finished.")
```

<a name="sending-messages"></a>
## Sending messages

To send a text message, pass the recipient's number to `sms.To` and the body to `send`. For example, suppose your application has an `Order` [model](models.md) and a nullable `phone` column on `users`:

```go
import (
    "fmt"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/sms"
)

func Ship(request *httpx.Request) *httpx.Response {
    id := request.Param("id")
    order, err := Order.FindOrFail(request.Context(), id)
    if err != nil {
        return httpx.JSONError(err, 500)
    }

    customer, err := User.FindOrFail(request.Context(), order.UserID)
    if err != nil {
        return httpx.JSONError(err, 500)
    }

    // Ship the order...

    if customer.Phone != "" {
        err := sms.To(customer.Phone).Send(request.Context(), fmt.Sprintf("Order #%v has shipped.", order.ID))
        if err != nil {
            return httpx.JSONError(err, 500)
        }
    }

    return httpx.Redirect().Back()
}
```

`send` waits for the provider to accept the message. To send from a number other than `SMS_FROM`, pass an `sms.Message`:

```go
import "github.com/deonthomasgy/laravel-go/framework/sms"

err := sms.To("+15555550123").
    Send(ctx, sms.NewMessage("Your order shipped.").From("+15555550199"))
```

Laravel validates the recipient and body before calling Telnyx, so an invalid number or empty message fails immediately at the `send` call. Messages are not automatically truncated: Telnyx splits long messages into multiple segments and bills per segment (up to 160 characters for GSM text, or 70 characters when emoji or non-GSM characters are included), so keep alerts and verification codes concise.

<a name="phone-numbers"></a>
### Phone numbers

Recipient phone numbers must be in E.164 format with a leading `+` and country code, such as `+15555550123`. `sms.To` accepts `string`, `string`, or `PhoneNumber` and strips formatting characters such as spaces, dashes, dots, and parentheses (so `+1 (555) 555-0123` is valid).

Numbers without a country code (such as `555-0123`) fail validation because national numbers are ambiguous across countries, so store user phone numbers in E.164 format when collected.

<a name="queueing-messages"></a>
### Queueing messages

Sending SMS synchronously during a request adds external network latency and ties the request's success to Telnyx availability. Call `queue` instead to deliver messages through a [queue worker](queues.md#running-the-worker) with automatic retries on failure. Before awaiting, you may delay delivery or pick a specific queue:

```go
import (
    "time"
    "github.com/deonthomasgy/laravel-go/framework/sms"
)

err := sms.To("+15555550123").
    Queue("Your order shipped.").
    Delay(5 * time.Minute).
    OnQueue("sms").
    Dispatch(ctx)
```

The job holds the message encrypted with your application key, so you may queue sign-in codes. Like every job, it waits for the current [database transaction](queues.md#database-transactions) to commit, and a rollback discards it. A retry doesn't text the customer twice, because every attempt sends Telnyx the same idempotency key.

<a name="testing"></a>
## Testing

You don't want your test suite texting real phones. `sms.Fake()` records messages instead of sending them, and checks each one as a real send would, so an invalid number still fails the test:

```go
import (
    "fmt"
    "strings"
    "testing"
    "github.com/deonthomasgy/laravel-go/framework/foundation"
    "github.com/deonthomasgy/laravel-go/framework/sms"
    "github.com/deonthomasgy/laravel-go/framework/testing"
)

func TestCustomersHearWhenTheirOrderShips(t *testing.T) {
    app := foundation.App()
    user := User.Create(map[string]any{
        "name":     "Taylor",
        "email":    "taylor@laravel.com",
        "password": "password",
        "phone":    "+15555550123",
    })
    order := Order.Create(map[string]any{"user_id": user.ID, "total": 2500})
    s := sms.Fake()

    testing.Post(app, fmt.Sprintf("/orders/%v/ship", order.ID)).
        AssertRedirect()

    s.AssertSentWhere(func(message *sms.Message) bool {
        return message.To == "+15555550123" && strings.Contains(message.Text, "has shipped")
    })
}
```

The fake counts `send` as sent and `queue` as queued, and has assertions for each:

| Method | Asserts or returns |
| --- | --- |
| `AssertSentWhere(predicate)`, `AssertQueuedWhere(predicate)` | A sent, or queued, message matches the predicate |
| `AssertSentTimes(count)`, `AssertQueuedTimes(count)` | Exactly `count` messages were sent, or queued |
| `AssertNothingSent()` | No message was sent or queued |
| `sent()`, `queued()` | Each sent, or queued, message, in order |

The predicate receives the message, with `to()`, `from()`, and `text()`. A queued message also has `connection()`, `queue()`, and `delay()`, so you may check where its job would go:

```go
sms.AssertQueuedWhere(func(message *sms.Message) bool {
    return message.Queue == "sms" && message.Delay == 5*time.Minute
})
```
