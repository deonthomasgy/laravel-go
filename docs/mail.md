> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Mail

- [Introduction](#introduction)
- [Configuration](#configuration)
    - [Mailers](#mailers)
    - [Resend](#resend)
        - [Templates and topics](#transport-options)
    - [Amazon SES](#amazon-ses)
    - [Failing over](#failing-over)
    - [Defining your own mailers](#defining-your-own-mailers)
- [Writing mailables](#writing-mailables)
    - [Building the message yourself](#building-the-message-yourself)
- [Mail views](#mail-views)
    - [Mail components](#mail-components)
    - [Plain text versions](#plain-text-versions)
    - [Customizing the layout](#customizing-the-layout)
    - [Customizing the components](#customizing-the-components)
    - [Previewing mail](#previewing-mail)
- [Sending mail](#sending-mail)
    - [Recipients](#recipients)
    - [Queueing mail](#queueing-mail)
    - [Sending in the background](#sending-in-the-background)
- [Attachments](#attachments)
    - [Inline images](#inline-images)
- [Tracing and logging](#tracing-and-logging)
- [Writing a transport](#writing-a-transport)
- [Testing](#testing)

<a name="introduction"></a>
## Introduction

Sending transactional email such as order confirmations and password resets should be clean and predictable. With `mail`, you represent each type of email as a mailable struct whose fields populate an email [view](views.md), and deliver it through Resend, Amazon SES, or a custom transport.

Laravel does not bundle an SMTP transport out of the box, though applications and packages may add one by [writing a custom transport](#writing-a-transport).

<a name="configuration"></a>
## Configuration

The mail configuration names the default mailer, the sender, and the mailers themselves. To get started, set these variables in `.env`:

| Variable | Sets | Default |
| --- | --- | --- |
| `MAIL_MAILER` | The default mailer | `log` |
| `MAIL_FROM_ADDRESS`, `MAIL_FROM_NAME` | The sender of every email that doesn't set its own | `hello@example.com`, named after `APP_NAME` |
| `MAIL_QUEUE_CONNECTION`, `MAIL_QUEUE` | Where [queued email](#queueing-mail) goes | The default queue connection and queue |
| `MAIL_LOGO_URL` | The image in the [email header](#mail-views) | None, so the header shows `APP_NAME` |

<a name="mailers"></a>
### Mailers

Each mailer sends email through a transport:

| Transport | Description |
| --- | --- |
| `resend` | Sends through [Resend's API](#resend). |
| `ses` | Sends through [Amazon SES](#amazon-ses). Requires the `ses` feature. |
| `log` | Writes each email to the application log instead of sending. |
| `failover` | Tries mailers in order until one succeeds when [failing over](#failing-over). |

The `log` mailer is the default, so a new application sends nothing until you choose a provider. Keep it for local development. It logs each email's sender, recipients, subject, and plain-text body at `info`, and the HTML body at `debug`, so you can read what your application would have sent.

To send one email through a mailer other than the default, such as the `ses` mailer, start with `mail.Mailer` instead of `mail.To`:

```go
mail.Mailer("ses").To(customer).Send(ctx, NewOrderShipped(order))
```

<a name="resend"></a>
### Resend

[Resend](https://resend.com) needs only an API key and no Go feature, so it's the shortest path from the `log` mailer to real email. Set `RESEND_API_KEY` to your API key, and select the mailer:

```ini
MAIL_MAILER=resend
RESEND_API_KEY=re_123
```

<a name="transport-options"></a>
#### Templates and topics

Resend can store an email's design as a hosted template, and lets recipients unsubscribe by topic. `with` adds an option that only the `resend` transport reads:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/mail"
    "github.com/deonthomasgy/laravel-go/framework/mail/resend"
    "github.com/deonthomasgy/laravel-go/framework/view"
)

mail.NewMessage().
    Subject("Welcome to Acme").
    With(
        resend.NewTemplate("welcome").
            Variable("CTA_LINK", "https://acme.test/start"),
    )

mail.NewMessage().
    Subject("What's new in October").
    View(view.Render("mail.changelog", view.Data{ "month": "October" })).
    With(resend.NewTopic("product-updates"))
```

A Resend template supplies the body, so the first message has no `view`, `html`, or `text`. Other transports ignore Resend's options, so a template email fails on SES, which has no body to send.

<a name="amazon-ses"></a>
### Amazon SES

To send through Amazon SES, enable Laravel's `ses` feature in your `go.mod`:

```toml
require github.com/deonthomasgy/laravel-go v0.1.0
```

The `ses` mailer reads `AWS_DEFAULT_REGION`, `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, and `AWS_SESSION_TOKEN`. Without them, it uses the AWS SDK's defaults, such as a server's IAM role. `SES_CONFIGURATION_SET` sends every email with that configuration set:

```ini
MAIL_MAILER=ses
AWS_DEFAULT_REGION=us-east-1
SES_CONFIGURATION_SET=transactional
```

<a name="failing-over"></a>
### Failing over

When your provider has an outage, a failover mailer sends through a backup. The built-in `failover` mailer tries `resend`, then `ses`, and logs a warning when one fails before moving on to the next. To use it, select it as your default mailer:

```ini
MAIL_MAILER=failover
```

To fail over in a different order, or between other mailers, [define your own](#defining-your-own-mailers) `failover` mailer:

```go
m.AddMailer("failover", mail.FailoverConfig([]string{"ses", "resend"}))
```

<a name="defining-your-own-mailers"></a>
### Defining your own mailers

When you need another mailer beyond the defaults, such as a second Resend account for marketing email, create a `config/mail.go` [configuration file](configuration.md#config-files). Start from `mail.ConfigFromEnv`, which already includes the mailers above, and add yours:

```go
// config/mail.go
package config

import (
    "github.com/deonthomasgy/laravel-go/framework/config"
    "github.com/deonthomasgy/laravel-go/framework/mail"
    "github.com/deonthomasgy/laravel-go/framework/mail/resend"
)

func Mail(env *config.Env) mail.Config {
    m := mail.ConfigFromEnv(env)

    m.AddMailer("marketing", resend.New(env.RequireString("RESEND_MARKETING_KEY")))

    return m
}
```

Then add the file to `config/config.go`:

```go
package mail
```

You may then send through the mailer by name, as in `mail.Mailer("marketing")`.

<a name="writing-mailables"></a>
## Writing mailables

A mailable is a struct representing one kind of email, typically placed in `mail.go`. Derive `Mailable` to expose its fields directly to its email view. For example, suppose your application has an `Order` [model](models.md):

```go
import "github.com/deonthomasgy/laravel-go/framework/mail"

type OrderShipped struct {
    mail.Mailable `mail:"subject=Your order has shipped"`
    Order Order
    URL   string
}
```

The email's view is named after the struct in kebab case, so `OrderShipped` renders `resources/views/mail/order-shipped.html`. The view reads each field by its name, as in `&#123;&#123; order.id &#125;&#125;`, so each field's type must implement `json.Marshaler`.

By default, `mail.Mailable` renders that view as the email's HTML body and automatically generates a matching [plain-text version](#plain-text-versions) from it, ensuring mail clients and spam filters receive both formats without you having to maintain two separate templates.

You can customize the subject, HTML view, and plain-text view using options in `mail tag`. If you omit `subject`, Laravel converts the struct name into words (such as `"Order Shipped"`). Subject strings may also interpolate struct fields using `{field}` placeholders, and `view` overrides the default template path:

```go
type OrderShipped struct {
    mail.Mailable `mail:"subject=Order #{OrderID} has shipped,view=mail.shipped"`
    OrderID int64
    URL     string
}
```

If you prefer to write a dedicated plain-text template instead of using the generated text body, pass `text` alongside `view` (or specify `text` on its own to send a plain-text-only email):

```go
type OrderShipped struct {
    mail.Mailable `mail:"subject=Your order has shipped,view=mail.shipped,text=mail.shipped-text"`
    Order Order
    URL   string
}
```

When a mailable needs computed fields (such as a route URL or a formatted total), define a constructor on the struct so callers do not have to build those values every time they send the email. Because you construct the mailable inside your handler or job, the constructor has access to `route!`, `config.Config()`, and the current request context:

```go
func NewOrderShipped(order Order) (*OrderShipped, error) {
    url, err := routing.URL("orders.show", order)
    if err != nil { return nil, err }

    return &OrderShipped{Order: order, URL: url}, nil
}
```

You can also annotate struct fields to set recipients and attachments directly on the mailable. `to tag`, `cc tag`, `bcc tag`, and `reply_to tag` accept any type that converts into [recipients](#recipients) while keeping the field available in your template, whereas `attach tag` attaches an [`Attachment`](#attachments) without passing it to the template:

```go
import "github.com/deonthomasgy/laravel-go/framework/mail"

type InvoicePaid struct {
    mail.Mailable
    User  User            `mail:"to"`
    Total string
    PDF   mail.Attachment `mail:"attach"`
}
```

<a name="building-the-message-yourself"></a>
### Building the message yourself

For tags, headers, or a message that changes with its data, implement `Mailable` yourself. Its `build` method returns the `Message` to send:

```go
import (
    "fmt"
    "github.com/deonthomasgy/laravel-go/framework/mail"
    "github.com/deonthomasgy/laravel-go/framework/view"
)

type OrderShipped struct {
    Order Order
}

func (m *OrderShipped) Build() (*mail.Message, error) {
    url, err := routing.URL("orders.show", m.Order)
    if err != nil { return nil, err }

    return mail.NewMessage().
        Subject(fmt.Sprintf("Order #%d has shipped", m.Order.ID)).
        View(view.Render("mail.order-shipped", view.Data{ "order": m.Order, "url": url })).
        Tag("category", "shipping"), nil
}
```

`Message` is a builder with these methods:

| Method | Sets |
| --- | --- |
| `from` | The sender, instead of `MAIL_FROM_ADDRESS`. |
| `ReplyTo` | Addresses that replies go to. |
| `to`, `cc`, `bcc` | Recipients, added to the recipients the send names. |
| `subject` | The subject. |
| `view` | The HTML body, and a text body generated from the same view. |
| `html`, `text` | The HTML or plain text body on its own, from a `View` or a string. |
| `attach` | An [attachment](#attachments). |
| `embed` | An [inline image](#inline-images). |
| `header` | A custom header, such as `List-Unsubscribe`. |
| `tag` | A name and a value that the provider stores with the email, for filtering and webhooks. |
| `with` | An option for one provider, such as a [Resend template](#transport-options). |

`build` borrows `m` so the [mail fake](#testing) can retain the mailable for assertions in tests. Pass fields by reference (such as `.To(m.User)` and `.Text(m.Summary)`), and clone owned values when needed (such as `.attach(self.pdf.clone())`, since `Attachment` shares its underlying bytes cheaply).

Because `Message` itself implements `Mailable`, you may send quick one-off emails without defining a dedicated struct:

```go
import "github.com/deonthomasgy/laravel-go/framework/mail"

mail.To("ops@example.com").
    Send(ctx, mail.NewMessage().Subject("Import finished").Text("The nightly import finished."))
```

<a name="mail-views"></a>
## Mail views

Mail views are standard [views](views.md) stored in `resources/views`. Extending `mail.message` wraps your email in Laravel's default responsive layout, complete with a branded header (displaying your logo or `APP_NAME` linked to `APP_URL`) and footer. Place your email's body inside the `content` block:

```html
<!-- resources/views/mail/order-shipped.html -->
{% extends "laravelgo/mail.message" %}
{% import "laravelgo/mail.components" as mail %}

{% block content %}
    <h1>Your order shipped</h1>
    <p>
        Thanks for shopping with us! We've packed up order #{{ order.id }} and handed it
        to the carrier.
    </p>
    <p>
        Use the tracking link below for the latest updates. It may take a few hours for
        the first scan to appear.
    </p>

    {% call mail.panel() %}
        <strong>Estimated delivery</strong><br>
        {{ order.eta }}
    {% endcall %}

    {{ mail.button("Track your order", url) }}
{% endblock %}
```

Mail views render without the current request, so they don't receive the session, validation errors, or data shared with `view.Share`.

To show your logo in the header, set `MAIL_LOGO_URL` to a public URL. Use a PNG 64 pixels tall and at most 400 pixels wide, because Gmail and Outlook don't show SVG images.

<a name="mail-components"></a>
### Mail components

![An order-shipped email with an estimated delivery date range and a Track your order button](images/mail-order-shipped.webp)

Laravel's built-in mail components give your emails a clean, modern design that looks great out of the box and works well for most applications, saving you from wrestling with email HTML and inline styles. Import the [macro components](templates.md#components-with-macros) from `mail.components` in each view that uses them, as shown above:

| Component | Shows |
| --- | --- |
| `mail.button(label, url, color="primary", align="left")` | A link styled as a button: black, or white with a border when `color` is `"secondary"`. `align` also takes `"center"` and `"right"` |
| `{% call mail.panel() %}..{% endcall %}` | A box that sets content apart |
| `{% call mail.table() %}..{% endcall %}` | A wrapper for an HTML `<table>` |
| `{% call mail.subcopy() %}..{% endcall %}` | Fine print below the body. Put it in the `subcopy` block |
| `mail.header(name, url, logo=none)` | The header row that `mail.message` shows |
| `{% call mail.footer() %}..{% endcall %}` | The footer row that `mail.message` shows |

`mail.message` has these blocks:

| Block | Holds | Default |
| --- | --- | --- |
| `content` | The email's body | Empty |
| `subcopy` | Fine print, such as the button's URL | Empty |
| `header` | The header row | `mail.Header(appName, appURL, logo)` |
| `footer` | The footer row | `© &#123;&#123; app_name &#125;&#125;. All rights reserved.` |
| `head` | Extra tags in `<head>` | Empty |

Every mail view can read `appName`, `appURL`, and `mailLogo`, from `APP_NAME`, `APP_URL`, and `MAIL_LOGO_URL`.

<a name="plain-text-versions"></a>
### Plain text versions

Some people read email as plain text, and spam filters trust an email more when it has a text body. `view` generates a text body for every email by rendering the template with simplified component markup and converting that HTML into plain text. The order email above becomes:

```text
Acme: https://acme.test

Your order shipped
==================

Order #42 is on its way.

    Arriving Friday

Track your order: https://acme.test/orders/42/track

© Acme. All rights reserved.
```

During the second render, the `mailText` variable is true, so your own views may leave out markup that has no place in text, as in `{% if not mailText %}<img src="value" alt="">{% endif %}`. To write the text body yourself, pass a view or a string to `text`, or set the `text` option on a implemented mailable.

<a name="customizing-the-layout"></a>
### Customizing the layout

To give every email the same footer, header, or extra CSS, write your own base view. Extend `mail.message` and override its blocks:

```html
<!-- resources/views/mail/base.html -->
{% extends "laravelgo/mail.message" %}
{% import "laravelgo/mail.components" as mail %}

{% block footer %}
    {% call mail.footer() %}
        Acme Inc. · <a href="{{ url('/settings/email') }}">Email preferences</a>
    {% endcall %}
{% endblock %}

{% block head %}
    <style>.content h1 { font-size: 20px; }</style>
{% endblock %}
```

Then extend your base view instead of `mail.message`:

```html
<!-- resources/views/mail/order-shipped.html -->
{% extends "mail.base" %}
{% import "laravelgo/mail.components" as mail %}

{% block content %}
    <h1>Your order shipped</h1>

    {{ mail.button("Track your order", url) }}
{% endblock %}
```

The generated text body uses your blocks too. CSS in the `head` block may restyle headings, paragraphs, links, lists, and tables. It can't change the components' colors, because some mail clients ignore `<style>` blocks, so the components set their styles inline. To change those, [copy the components](#customizing-the-components).

<a name="customizing-the-components"></a>
### Customizing the components

To change the components or the frame itself, copy the framework's view from its `resources/views/mail/` directory into `resources/views/vendor/laravel/mail/`, keep the file name, and edit your copy. Laravel uses your copy in place of its own:

| Framework view | Your copy |
| --- | --- |
| `mail.components` | `resources/views/vendor/laravel/mail/components.html` |
| `mail.message` | `resources/views/vendor/laravel/mail/message.html` |
| `mail.layout` | `resources/views/vendor/laravel/mail/layout.html` |

A copy of `components.html` replaces every component, so keep the ones you don't change. In a component, `{% if mailText %}` chooses the markup of the text render.

<a name="previewing-mail"></a>
### Previewing mail

While designing an email, you can preview it directly in your browser without sending it. Structs implementing `Mailable` implement `IntoResponse` automatically, so a development route can return a mailable directly:

```go
func Preview(order Order) (*OrderShipped, error) {
    return NewOrderShipped(order)
}
```

`Message` and `Email` also implement `IntoResponse`. For a mailable that implements `Mailable` manually (without `mail.Mailable`), pass it to `mail.Render` and return the rendered `Email`:

```go
import "github.com/deonthomasgy/laravel-go/framework/mail"

func Preview(ctx context.Context, order Order) (string, error) {
    m, err := NewOrderShipped(order)
    if err != nil { return "", err }
    return mail.Render(ctx, m)
}
```

Both render the email's HTML body when present, or fall back to its plain-text body for text-only emails.

<a name="sending-mail"></a>
## Sending mail

To send a mailable, specify its recipients with `mail.To` and call `queue`, `send`, or `SendBackground`. Most handlers should `queue` email so HTTP responses don't wait on the mail provider and queue workers can retry transient failures:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/mail"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
)

func Ship(ctx context.Context, r *httpx.Request) *httpx.Response {
    id := r.Param("id")
    order, err := models.OrderQuery().With("User").FindOrFail(ctx, id)
    if err != nil { return httpx.JSONError(err, 404) }

    // Ship the order...
    shipped, _ := NewOrderShipped(order)
    mail.To(order.User).Queue(ctx, shipped)

    return httpx.Redirect().Back()
}
```

Sending takes ownership of the mailable. To keep using a value after you send it, give the mailable a clone, as in `NewOrderShipped(order)`.

All three delivery methods render and validate the email immediately before returning, so template errors or invalid addresses surface at the call site before anything reaches your mail provider:

- **`queue`** pushes the rendered email onto your [queue](#queueing-mail), returning immediately while queue workers deliver it with automatic retries that survive crashes and deploys.
- **`send`** delivers the email synchronously and waits for the provider's response, which is useful inside a console command or a background job that already handles retries:

```go
mail.To(order.User).Send(ctx, NewOrderShipped(order))
```

- **`SendBackground`** spawns an in-process task to deliver the email without waiting on the provider or requiring a queue worker, though it will not retry or survive a restart.

If a mailable already defines its recipient using `to tag`, you can skip `mail.To` altogether and pass the mailable straight to `mail.Queue`, `mail.Send`, or `mail.SendBackground`:

```go
mail.Queue(ctx, &InvoicePaid{ User: user, Total: total, PDF: pdf })
```

<a name="recipients"></a>
### Recipients

`to`, `cc`, and `bcc` accept a `string`, a `string`, an `(email, name)` pair, an `Address`, or an array, `[]T`, or slice of them. To send to your users directly, implement `From<&User> for Address` once, such as in `models/user.go`:

```go
import "github.com/deonthomasgy/laravel-go/framework/mail"

func UserToAddress(user *User) mail.Address {
    return mail.NewAddress(user.Email).WithName(user.Name)
}
```

Once implemented, you can pass `*User` (as well as loaded relationships like `&order.user` or `&team.members`, plain email strings, `(email, name)` pairs, or collections of them) to `to`, `cc`, and `bcc`:

```go
mail.To(user)
mail.To(order.User)
mail.To("Taylor Otwell <taylor@laravel.com>")
mail.To([]string{"taylor@laravel.com", "james@laravel.com"})
mail.To(user).Cc("sales@example.com").Bcc("audit@example.com")
```

The same conversion covers [`Authenticated<User>`](authentication.md#retrieving-the-logged-in-user), so handlers can send directly to the signed-in user. For example, suppose your application defines a `Welcome` mailable:

```go
import "github.com/deonthomasgy/laravel-go/framework/mail"

func ResendWelcome(ctx context.Context, user *User) (string, error) {
    mail.To(user).Queue(ctx, &Welcome{})
    return "We've sent the welcome email again.", nil
}
```

<a name="queueing-mail"></a>
### Queueing mail

`queue` sends the email from a [queue worker](queues.md#running-the-worker), which retries it when the provider fails. Before you await it, you may delay the email and choose where its job goes. In the `ship` handler above:

```go
import "time"

mail.To(order.User).
    Queue(ctx, NewOrderShipped(order)).
    Delay(10 * time.Minute).
    OnConnection("redis").
    OnQueue("mail")
```

Laravel renders the email when you queue it, and encrypts it with your application key, so password reset links and other secrets are safe in the queue. Like every job, the email waits for the current [database transaction](queues.md#database-transactions) to commit, and a rollback discards it.

The email's content is fixed when you queue it, so a delayed email shows the order as it was then. When an email must show data as of sending, dispatch a [job](queues.md) of your own that loads the data and calls `send`:

```go
import "github.com/deonthomasgy/laravel-go/framework/mail"

type SendDeliveryUpdate struct {
    OrderID int64
}

func (j SendDeliveryUpdate) Handle(ctx context.Context) error {
    order, err := models.OrderQuery().
        With("User").
        FindOrFail(ctx, j.OrderID)
    if err != nil { return err }

    return mail.To(order.User).Send(ctx, NewOrderShipped(order))
}
```

<a name="sending-in-the-background"></a>
### Sending in the background

If you want to send an email without waiting for your mail provider and without running a queue worker, call `SendBackground`. Unlike `send` and `queue`, `SendBackground` is synchronous (no `ctx` needed) because it renders the email immediately and hands off delivery to an in-process background task:

```go
mail.To(order.User).SendBackground(NewOrderShipped(order))
```

If called inside a database transaction, the background send waits until the transaction commits before delivering the email, and any delivery errors are reported automatically. Because background tasks are not persisted, they are not retried on failure and will not survive a process restart or deploy, so use [`queue`](#queueing-mail) for email that must be delivered reliably.

<a name="attachments"></a>
## Attachments

To attach files to a implemented mailable, add an `Attachment` field registered with `attach tag` (or chain `.attach(..)` when [building a `Message` manually](#building-the-message-yourself)):

```go
import "github.com/deonthomasgy/laravel-go/framework/mail"

type InvoicePaid struct {
	Number  int64
	Invoice mail.Attachment `mail:"attach"`
	Terms   mail.Attachment `mail:"attach"`
}

func SendInvoice(ctx context.Context, user *models.User, number int64, pdf []byte) error {
	return mail.To(user).Queue(ctx, &InvoicePaid{
		Number:  number,
		Invoice: mail.AttachmentFromBytes(pdf, fmt.Sprintf("Invoice-%d.pdf", number)),
		Terms:   mail.AttachmentFromPath("resources/terms.pdf"),
	})
}
```

An email's attachments may total up to 25 MiB. You can chain `.name(..)` and `.ContentType()` on any `Attachment` to override the filename and MIME type shown to the recipient (by default, the name comes from the path or URL and the MIME type is inferred from the extension).

#### Attaching files from disk or URLs

Use `mail.AttachmentFromPath` to attach a file shipped with your application (relative to the application base path), or `mail.AttachmentFromURL` to attach a remote file over HTTPS. Both read the file when the email is sent:

```go
terms := mail.AttachmentFromPath("resources/terms.pdf")

guide := mail.AttachmentFromURL("https://acme.test/guides/onboarding.pdf").
    Name("Onboarding.pdf").
    ContentType("application/pdf")
```

#### Attaching in-memory bytes and uploads

Use `mail.AttachmentFromBytes` when you already have the file's contents in memory (such as a generated `[]byte` or `string`), or `mail.AttachmentFromUpload` to attach an [uploaded file](requests.md#files), such as the `receipt` field of a validated form:

```go
invoice := mail.AttachmentFromBytes(pdf, fmt.Sprintf("Invoice-%d.pdf", number))

receipt, err := mail.AttachmentFromUpload(form.Receipt)
```

#### Attaching files from storage

Use `mail.AttachmentFromStorage` (for your default [storage disk](filesystem.md)) or `mail.AttachmentFromStorageDisk` to attach a file stored on disk or S3.

Whereas `FromBytes` and `FromUpload` serialize the full file bytes into a queued email's job payload, storage attachments store only the file path and read the file when the worker sends the email. For queued emails with large files, store the upload on a shared disk first and attach it with `FromStorageDisk`:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/mail"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
)

type ContractReceived struct {
    Contract mail.Attachment `mail:"attach"`
}

type StoreContract struct {
    Contract httpx.UploadedFile `validate:"required,mimes:pdf"`
}

func Store(ctx context.Context, r *httpx.Request) *httpx.Response {
    var form StoreContract
    if err := r.Validate(&form); err != nil { return httpx.Redirect().Back().WithErrors(err) }

    path, _ := form.Contract.Store("mail-attachments").Disk("s3").Do(ctx)

    mail.To(r.User()).Queue(ctx, &ContractReceived{
        Contract: mail.AttachmentFromStorageDisk("s3", path).Name("Contract.pdf"),
    })

    return httpx.Redirect().Back()
}
```

Because `store` generates a random filename, chain `.name(..)` so the recipient sees a friendly filename. Make sure the file remains on disk until the email and any retries complete; clean up old attachments with a storage lifecycle rule or a [scheduled task](scheduling.md).

<a name="inline-images"></a>
### Inline images

To show an image inside the email, rather than as an attachment, `embed` it under a content ID. The HTML body, or a mail view, shows it with a `cid:` URL:

```go
import "github.com/deonthomasgy/laravel-go/framework/mail"

mail.NewMessage().
    Subject("Welcome to Acme").
    Embed("logo", mail.AttachmentFromPath("resources/images/logo.png")).
    HTML(`<img src="cid:logo" alt="Acme"><p>Thanks for signing up.</p>`)
```

<a name="tracing-and-logging"></a>
## Tracing and logging

Laravel [traces](tracing.md) each email in a `mail.render` span and a `mail.send` span. The spans carry the mailable's type, the mailer, and IDs, but not addresses, subjects, or bodies. A queued email's job continues the trace of the code that queued it. Each successful send also writes a `debug` line under the `mail` target, as [Framework log lines](logging.md#framework-log-lines) describes.

<a name="writing-a-transport"></a>
## Writing a transport

To deliver email through another provider, implement the `mail.Transport` trait. For example, this Postmark transport uses Laravel's [HTTP client](http-client.md) so you can test it cleanly with the HTTP fake:

```go
import (
    "context"
    "strings"
    "github.com/deonthomasgy/laravel-go/framework/mail"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
)

type PostmarkTransport struct {
    Token string
}

type Accepted struct {
    ID string `json:"MessageID"`
}

func (t *PostmarkTransport) Send(ctx context.Context, email *mail.Email) (*mail.SentMessage, error) {
    var accepted Accepted
    err := httpx.Client().Post("https://api.postmarkapp.com/email").
        Header("X-Postmark-Server-Token", t.Token).
        JSON(map[string]any{
            "From":     email.From().String(),
            "To":       strings.Join(email.To(), ","),
            "Subject":  email.Subject(),
            "HtmlBody": email.HTML(),
            "TextBody": email.Text(),
        }).
        Do(ctx).
        ScanJSON(&accepted)

    if err != nil { return nil, err }
    return mail.NewSentMessage(accepted.ID), nil
}
```

The transport receives an email that Laravel has already rendered and validated. Return provider errors from `send` so queue workers retry failed deliveries. A `4xx` response from `EnsureSuccessful`, other than `408`, `409`, or `429`, fails the email immediately without retrying because repeating the request would receive the same rejection.

Register the transport driver and add a mailer for it in `app.go`. The driver factory runs lazily on the mailer's first send (if you are shipping a reusable transport as a package, register it inside a [service provider](packages.md#service-providers) instead):

```go
// app.go
import (
	"github.com/deonthomasgy/laravel-go/framework/foundation"
	"github.com/deonthomasgy/laravel-go/framework/mail"
)

type PostmarkConfig struct {
	Token string
}

func Configure() {
	foundation.New().Configure(func(config *config.Config, env *config.Env) {
		config.Set("postmark", PostmarkConfig{
			Token: env.Get("POSTMARK_TOKEN", ""),
		})

		mail.Config(config).AddMailer("postmark", mail.CustomConfig("postmark"))
	}).WithServices(func(app *foundation.Application) {
		app.Mail().Extend("postmark", func(app *foundation.Application) (mail.Transport, error) {
			cfg := app.Config().Get("postmark").(PostmarkConfig)
			return &PostmarkTransport{Token: cfg.Token}, nil
		})
	})
}
```

Then select the mailer and supply its token in `.env`:

```ini
MAIL_MAILER=postmark
POSTMARK_TOKEN=pm_123
```

A custom transport may also define provider-specific options (like Resend's templates and topics) by implementing `TransportOption`:

```go
type MessageStream string

func (s MessageStream) Name() string {
    return "postmark.message_stream"
}
```

Attach the option when building a `Message` with `with`, then read it inside your transport's `send` method using `email.option`:

```go
// When building the message...
mail.NewMessage().
    Subject("Product updates").
    View(view.Render("mail.updates", view.Data{})).
    With(MessageStream("broadcast"))

// Inside PostmarkTransport.Send...
stream := "outbound"
if opt, ok := email.Option(MessageStream("")).(MessageStream); ok {
    stream = string(opt)
}
```

<a name="testing"></a>
## Testing

When you test code that sends email, you want to know which email it sent and to whom, without reaching a provider. `mail.Fake()` records email instead of sending it. The fake keeps each mailable with the email it rendered, so your assertions can check the mailable's fields as well as the views. It also reads each file attached with `FromPath` or `FromStorage`, so a template error or a missing attachment fails the test, even for an email you queue:

```go
import (
	"context"
	"fmt"
	"testing"

	"github.com/deonthomasgy/laravel-go/framework/foundation"
	"github.com/deonthomasgy/laravel-go/framework/mail"
	"github.com/deonthomasgy/laravel-go/framework/testing"
)

func TestShippingAnOrderEmailsTheCustomer(t *testing.T) {
	app := foundation.New()
	user := models.CreateUser(ctx, User{Name: "Taylor", Email: "taylor@laravel.com"})
	order := models.CreateOrder(ctx, Order{UserID: user.ID, Total: 2500})

	m := mail.Fake(app)

	tester := testing.New(app)
	tester.Post(fmt.Sprintf("/orders/%d/ship", order.ID)).AssertRedirect()

	m.AssertQueuedWhere(func(queued *mail.QueuedMessage) bool {
		return queued.Mailable.(*OrderShipped).Order.ID == order.ID &&
			queued.HasTo("taylor@laravel.com")
	})
}
```

`send` and `SendBackground` count as sent, and `queue` counts as queued:

| Method | Asserts or returns |
| --- | --- |
| `AssertSent`, `AssertQueued` | A mailable of type `T` was sent, or queued, at least once |
| `AssertSentWhere`, `AssertQueuedWhere` | A sent, or queued, email of type `T` matches the predicate |
| `AssertSentTimes`, `AssertQueuedTimes` | A mailable of type `T` was sent, or queued, exactly `count` times |
| `AssertNotSent` | No mailable of type `T` was sent or queued |
| `AssertNothingSent` | No email was sent or queued |
| `Sent`, `Queued` | Each sent, or queued, email of type `T` with its mailable, in order |

The predicate passed to `AssertSentWhere` or `AssertQueuedWhere` receives the recorded email, which provides `subject()`, `html()`, `text()`, `HasTo`, `HasCc`, `HasBcc`, and `mailable()` to inspect both the rendered message and the original mailable's fields:

```go
m.AssertSentWhere(func(sent *mail.SentMessage) bool {
    return sent.HasTo("taylor@laravel.com") &&
        sent.HasCc("sales@example.com") &&
        sent.Subject() == "Your order has shipped" &&
        strings.Contains(sent.HTML(), "Track your order") &&
        sent.Mailable.(*OrderShipped).Order.ID == order.ID
})
```

For a queued email, the predicate can also verify which queue connection, queue name, and delay were configured via `connection()`, `queue()`, and `delay()`:

```go
m.AssertQueuedWhere(func(queued *mail.QueuedMessage) bool {
    return queued.Connection() == "redis" &&
        queued.Queue() == "mail" &&
        queued.Delay() == 10 * time.Minute
})
```

To test a mailable on its own without going through a route, render it with `mail.Render` and inspect the returned `Email`:

```go
email, _ := mail.Render(ctx, NewOrderShipped(order))

assert.Equal(t, email.Subject(), "Your order has shipped")
assert.Contains(t, email.Text(), "Order #42 is on its way.")
```
