> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Notifications

- [Introduction](#introduction)
- [Writing notifications](#writing-notifications)
    - [Mail messages](#mail-messages)
    - [SMS messages](#sms-messages)
    - [Slack messages](#slack-messages)
- [Notifiables](#notifiables)
- [Sending notifications](#sending-notifications)
    - [Queueing notifications](#queueing-notifications)
- [Choosing channels for each notifiable](#choosing-channels)
- [Package channels](#package-channels)
    - [Sending through a package channel](#sending-through-a-package-channel)
    - [Writing a channel](#writing-a-channel)
- [Testing](#testing)

<a name="introduction"></a>
## Introduction

When a customer pays an invoice, you might email them, send a text message, and post the payment to their team's Slack channel. A notification describes that event once and builds a message for each channel, and Laravel delivers those messages to every user or team you specify.

Laravel delivers notifications over email, SMS, Slack, and [custom package channels](#package-channels) such as Discord. Email uses [mail](mail.md) and text messages use [SMS](sms.md), inheriting the configuration and queues from those guides, so configure each channel you plan to use first.

Keep notifications short and informational. To send one email with its own layout and attachments, such as an order receipt, send a [mailable](mail.md) directly.

<a name="writing-notifications"></a>
## Writing notifications

Each notification is a struct holding the data its messages need, paired with an method set registered with `notification.Notification`. Define a `mail`, `sms`, or `slack` method for each channel the notification supports, typically in a module such as `internal/notifications/notifications.go`.

For example, suppose your application has an `Invoice` [model](models.md) and an `InvoicePaidEmail` [mailable](#mail-messages). This notification alerts a user when their invoice is paid:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/mail"
	"github.com/deonthomasgy/laravel-go/framework/notification"
)

type InvoicePaid struct {
	Invoice Invoice
}

func (n InvoicePaid) ToMail(user *User) mail.Mailable {
	return &InvoicePaidEmail{Name: user.Name, InvoiceID: n.Invoice.ID}
}

func (n InvoicePaid) ToSMS(user *User) string {
	return fmt.Sprintf("Invoice #%d is paid. Thanks!", n.Invoice.ID)
}
```

Each method's second argument is the notifiable that receives the message, here a `*User`. Every method in one method set takes the same notifiable type. To send the notification to teams too, write a second `notification.Notification` implementation whose methods take `*Team`, as the [Slack example](#slack-messages) does.

Channel methods are synchronous, so load any related models or data you need before sending the notification. Because Laravel calls these methods in the handler or job that dispatches the notification, route URLs, configuration, and [context values](context.md) are available directly. If a channel method can fail (such as when generating a route URL), return a `error` instead; any error aborts the send before any messages are delivered.

A notification owns its data, as a [mailable](mail.md#writing-mailables) does, so the [fake](#testing) can keep it for your tests. When you still need a value after sending, clone it into the notification, as in `InvoicePaid { invoice: invoice.clone() }`.

<a name="mail-messages"></a>
### Mail messages

`mail` returns the email one notifiable receives. It may be a implemented mailable, a mailable that [builds its message itself](mail.md#building-the-message-yourself), or a `Message`. `InvoicePaidEmail` is a implemented mailable, which renders `resources/views/mail/invoice-paid-email.html` with its `name` and `InvoiceID`:

```go
import "github.com/deonthomasgy/laravel-go/framework/mail"

type InvoicePaidEmail struct {
	Name      string
	InvoiceID int64
}

func (m *InvoicePaidEmail) Subject() string {
	return fmt.Sprintf("Invoice #%d is paid", m.InvoiceID)
}
```

Laravel automatically attaches the notifiable's email address as the recipient, so the mailable does not need to specify `to`. To learn more about views, subjects, and attachments, check out the [Mail](mail.md#writing-mailables) guide.

<a name="sms-messages"></a>
### SMS messages

`sms` returns the text as a `string` or a `string`, which goes out from your `SMS_FROM` number. To send from another number, return an `sms.Message` instead:

```go
import "github.com/deonthomasgy/laravel-go/framework/sms"

func (n InvoicePaid) ToSMS(user *User) *sms.Message {
	return sms.NewMessage(fmt.Sprintf("Invoice #%d is paid.", n.Invoice.ID)).From("+15555550199")
}
```

<a name="slack-messages"></a>
### Slack messages

`slack` returns a [`slack.Message`](slack.md#writing-messages), with blocks such as sections and buttons. Slack messages usually go to a team's channel rather than to one user. For example, suppose your application has a `Team` model with a `SlackChannelID` column:

```go
import (
	"fmt"
	"github.com/deonthomasgy/laravel-go/framework/routing"
	"github.com/deonthomasgy/laravel-go/framework/slack"
)

func (n InvoicePaid) ToSlack(team *Team) (*slack.Message, error) {
	url := routing.URL("invoices.show", n.Invoice)
	amount := fmt.Sprintf("$%.2f", float64(n.Invoice.Total)/100.0)

	return slack.NewMessage(fmt.Sprintf("Invoice #%d is paid", n.Invoice.ID)).
		Section(slack.NewSection("Invoice paid.").Field("Amount", amount)).
		Actions(slack.NewButtonLink("View invoice", url)), nil
}
```

The message goes to the team's [Slack route](#notifiables). To set up your Slack app and handle button clicks, check out the [Slack guide](slack.md).

<a name="notifiables"></a>
## Notifiables

A notifiable is a type that receives notifications, such as `User` or `Team`. For each channel it supports, implement `ReceivesMail`, `ReceivesSms`, or `ReceivesSlack` to provide its email address, phone number, or [Slack route](slack.md#routing-notifications). Suppose your users table has a nullable `phone` column:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/mail"
	"github.com/deonthomasgy/laravel-go/framework/slack"
	"github.com/deonthomasgy/laravel-go/framework/sms"
)

func (u *User) RouteNotificationForMail() *mail.Address {
	return mail.NewAddress(u.Email, u.Name)
}

func (u *User) RouteNotificationForSMS() *sms.PhoneNumber {
	if u.Phone == "" {
		return nil
	}
	return sms.NewPhoneNumber(u.Phone)
}

func (t *Team) RouteNotificationForSlack() *slack.Route {
	if t.SlackChannelID == "" {
		return nil
	}
	return slack.Channel(t.SlackChannelID)
}
```

When one of these methods returns `nil`, the send skips that channel for that notifiable without an error. A user who signed up without a phone number still gets the email.

A notifiable needs an implementation for every channel its notifications build. Sending `InvoicePaid` to a type without `ReceivesSms` doesn't compile.

<a name="sending-notifications"></a>
## Sending notifications

To send a notification, specify its recipients with `notification.To`, then call `queue` or `send`. Most handlers should [queue](#queueing-notifications) notifications so HTTP responses don't wait on external providers. This handler charges an invoice and notifies the customer:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/httpx"
	"github.com/deonthomasgy/laravel-go/framework/notification"
)

func Pay(r *httpx.Request) *httpx.Response {
	id := r.Param("id")
	invoice, err := models.Invoice().With("User").FindOrFail(r.Context(), id)
	if err != nil {
		return httpx.JSONError(err, 404)
	}

	// Charge the invoice...

	err = notification.To(invoice.User).Queue(r.Context(), InvoicePaid{Invoice: invoice})
	if err != nil {
		return httpx.JSONError(err, 500)
	}

	return httpx.Redirect().Back()
}
```

`send` delivers messages immediately and waits for each provider to accept them. `to` accepts a reference to a single notifiable, a slice or `[]T` of notifiables, a `[]T` of references, an [`Authenticated<User>`](authentication.md#retrieving-the-logged-in-user), or a loaded [relationship](model-relationships.md#eager-loading) such as `&invoice.user` or `&team.members`. To notify multiple teams at once:

```go
teams, _ := models.Team().All(ctx)

notification.To(teams).Send(ctx, WeeklySummary{Report: report})
```

When a single notification implements `notification.Notification` for more than one notifiable type, Go can't infer the target type from `[]T`, `&Authenticated<T>`, or a loaded relationship wrapper. In that case, pass a slice or dereference the wrapper instead:

```go
teams, _ := models.Team().All(ctx)

notification.To(teams).Send(ctx, InvoicePaid{Invoice: invoice})
```

<a name="queueing-notifications"></a>
### Queueing notifications

`queue` sends the messages from a [queue worker](queues.md#running-the-worker), which retries each message when its provider fails, so start a worker before you queue notifications. Before you await `queue`, you may delay the messages and choose the queue their jobs go to:

```go
import "time"

notification.To(user).
	Queue(ctx, InvoicePaid{Invoice: invoice}).
	Delay(5 * time.Minute).
	OnQueue("notifications")
```

`queue` dispatches one job for each notifiable and channel, as [queued mail](mail.md#queueing-mail) and [queued SMS](sms.md#queueing-messages) do. Three users and two channels make six jobs, and a failed text message retries only that text message, never the email.

Without `OnConnection` and `OnQueue`, email jobs use `MAIL_QUEUE_CONNECTION` and `MAIL_QUEUE`, text message jobs use `SMS_QUEUE_CONNECTION` and `SMS_QUEUE`, and Slack and package channel jobs use the default connection and queue.

If you queue a notification inside a [database transaction](database.md#transactions), Laravel waits to dispatch the jobs until the transaction commits. If the transaction rolls back, the queued notifications are discarded so users are never notified about changes that were not saved.

<a name="choosing-channels"></a>
## Choosing channels for each notifiable

By default, a notification is delivered on every channel defined in its `notification.Notification` block. However, you may want to let individual users opt in or out of specific channels, or decide which channels to use based on the notification's data. To control delivery per recipient, add a `channels` method to your notification. For example, suppose your users table has an `SMSAlerts` column configured on a settings page:

```go
import "github.com/deonthomasgy/laravel-go/framework/notification"

func (n InvoicePaid) Via(user *User) []string {
	channels := []string{"mail"}

	if user.SMSAlerts && n.Invoice.Total >= 10000 {
		channels = append(channels, "sms")
	}

	return channels
}
```

`channels` runs once for each notifiable, before Laravel builds any message. It can't wait or fail, so it can't query the database. Load what it needs onto the notifiable or the notification before you send.

<a name="package-channels"></a>
## Package channels

Your users may want notifications where Laravel has no channel, such as Discord. A package can add that channel, and your notifications build its messages next to their email and text messages.

<a name="sending-through-a-package-channel"></a>
### Sending through a package channel

To send through a package channel, annotate a method in your `notification.Notification` implementation with `Via` and the channel type. For example, suppose a `discord_notifications` package provides a `Discord` channel sending a `DiscordMessage` to a webhook URL:

```go
import "github.com/deonthomasgy/discord-notifications"

func (n InvoicePaid) ToDiscord(user *User) discord.Message {
	return discord.NewMessage(fmt.Sprintf("Invoice #%d is paid.", n.Invoice.ID))
}
```

The notifiable implements `Receives<Discord>`, whose `route` method returns the destination value defined by the package. Suppose your users table has a nullable `DiscordWebhookURL` column:

```go
func (u *User) RouteNotificationForDiscord() string {
	return u.DiscordWebhookURL
}
```

As with built-in channels, a package channel is included by default whenever `RouteNotificationForDiscord` returns `Some`. If your notification defines a [`channels`](#choosing-channels) method to select channels per recipient, include the package channel by passing its channel type to `channels.add`:

```go
func (n InvoicePaid) Via(user *User) []string {
	channels := []string{"mail"}

	if user.DiscordAlerts {
		channels = append(channels, "discord")
	}

	return channels
}
```

Passing a channel type to `channels.add` is type-checked: the code will only compile if the notification defines a `Via("discord")` method and the notifiable implements `Receives<Discord>`.

<a name="writing-a-channel"></a>
### Writing a channel

A channel is a unit struct with `notification.Channel` on its method set. The method set holds an asynchronous `send` function that takes a route and a message, and returns once the provider accepts the message. This is the Discord channel the package would provide:

```go
import (
	"context"
	"errors"
	"github.com/deonthomasgy/laravel-go/framework/http/client"
)

type Discord struct{}

type DiscordMessage struct {
	Content string `json:"content"`
}

func NewDiscordMessage(content string) DiscordMessage {
	return DiscordMessage{Content: content}
}

func (c Discord) Name() string {
	return "discord"
}

func (c Discord) Send(ctx context.Context, webhookURL string, message DiscordMessage) error {
	_, err := client.Post(webhookURL).JSON(message).EnsureSuccessful(ctx)
	return err
}

func (c Discord) Check(message DiscordMessage) error {
	if len([]rune(message.Content)) > 2000 {
		return errors.New("a Discord message holds at most 2,000 characters")
	}

	return nil
}
```

`send`'s argument types become the channel's route and message types. Both must implement `json.Marshaler` and `Deserialize`, because a queued job stores them. `send` runs in the application's context, so it may read configuration and resolve services, such as a [config section](configuration.md#your-own-config-sections) that holds an API token.

The optional `check` function runs on each message as the notification builds it. A message the provider would refuse then fails in the code that sends it, and in your tests, rather than on the queue worker. Use it for limits the provider documents, such as Discord's 2,000 characters.

When you queue a notification for a custom channel, Laravel records the channel's `name` in the queued job payload so workers know which channel's `send` function to invoke. If you omit `name`, Laravel defaults to the struct's full Go module path (such as `discord.DiscordChannel`).

Giving your channel an explicit `name` decouples queued jobs from your module layout. That way, if you later move the struct to another module or rename it, jobs already sitting in the queue continue to run without failing:

```go
func (c DiscordWebhook) Name() string {
	return "discord"
}

func (c DiscordWebhook) Send(ctx context.Context, webhookURL string, message DiscordMessage) error {
	// ...
}
```

<a name="testing"></a>
## Testing

Most tests should check that your code sent a notification, not that a provider delivered it. `notification.Fake()` records notifications instead of sending them. The fake still builds and renders each message as a real send would, so a template error or an invalid phone number fails the test:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/foundation"
	"github.com/deonthomasgy/laravel-go/framework/notification"
	"github.com/deonthomasgy/laravel-go/framework/testing"
)

func TestPayingAnInvoiceNotifiesTheCustomer(t *testing.T) {
	app := foundation.New(Config)
	user := models.User().Create(ctx, map[string]any{
		"name":     "Taylor",
		"email":    "taylor@laravel.com",
		"password": "password",
	})

	invoice := models.Invoice().Create(ctx, map[string]any{"user_id": user.ID, "total": 120000})

	notifications := notification.Fake(app)

	testing.Post(fmt.Sprintf("/invoices/%d/pay", invoice.ID)).AssertRedirect()

	notifications.AssertSentTo(user, func(n InvoicePaid, sent notification.SentNotification) bool {
		return n.Invoice.ID == invoice.ID && sent.SMS() == nil
	})
}
```

Every `SentNotification` passed to a predicate exposes the original notification via `notification()`, along with `queued()` to check whether it was queued rather than sent synchronously. You can also inspect the rendered email with `mail()` or the mailable struct that built it with `Mailable()`:

```go
notifications.AssertSentTo(user, func(n InvoicePaid, sent notification.SentNotification) bool {
	return sent.Queued() &&
		sent.Mail() != nil && sent.Mail().Subject() == fmt.Sprintf("Invoice #%d is paid", invoice.ID) &&
		sent.Mailable().(*InvoicePaidEmail).Name == user.Name
})
```

Each channel accessor returns `nil` when that channel was skipped for the notifiable (for example, Taylor above has no phone number, so `sent.sms()` is `nil`). When an SMS was sent, use `sms()` to inspect the message:

```go
notifications.AssertSentTo(user, func(n InvoicePaid, sent notification.SentNotification) bool {
	return sent.SMS() != nil && strings.Contains(sent.SMS().Text(), "Thanks!")
})
```

For Slack and custom package channels, pass the channel type to `Message()` to inspect the built message:

```go
import (
	"github.com/deonthomasgy/discord-notifications"
	"github.com/deonthomasgy/laravel-go/framework/notification"
)

notifications.AssertSentTo(team, func(n InvoicePaid, sent notification.SentNotification) bool {
	msg := sent.Message("slack").(*slack.Message)
	return msg != nil && strings.Contains(msg.Text(), fmt.Sprintf("Invoice #%d", invoice.ID))
})

notifications.AssertSentTo(user, func(n InvoicePaid, sent notification.SentNotification) bool {
	msg := sent.Message("discord").(*discord.Message)
	return msg != nil && strings.Contains(msg.Content, fmt.Sprintf("Invoice #%d", invoice.ID))
})
```

The fake has these assertions:

| Method | Asserts or returns |
| --- | --- |
| `AssertSent()` | A notification of type `T` was sent or queued at least once |
| `AssertSentTo(notifiable)` | A notification of type `T` was sent or queued to this notifiable |
| `AssertSentTo(notifiable, predicate)` | A notification of type `T` to this notifiable matches the predicate |
| `AssertNotSentTo(notifiable)` | No notification of type `T` was sent or queued to this notifiable |
| `AssertSent(predicate)` | A notification of type `T`, for one notifiable, matches the predicate |
| `AssertSentTimes(count)` | Notifications of type `T` reached exactly `count` notifiables |
| `AssertNotSent()` | No notification of type `T` was sent or queued |
| `AssertNothingSent()` | No notification was sent or queued |
| `Sent()` | Each `SentNotification` of type `T` with its notification, in order |

The fake records both sent and queued notifications; use `Sent.Queued()` to distinguish between them.

While the notification fake is active, notifications do not reach the [mail fake](mail.md#testing) or [SMS fake](sms.md#testing). Without it, those fakes record notification messages alongside regular emails and text messages.
