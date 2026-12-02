> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Slack

- [Introduction](#introduction)
- [Setting up a Slack app](#setting-up-a-slack-app)
- [Routing notifications](#routing-notifications)
    - [Posting to your own workspace](#posting-to-your-own-workspace)
    - [Posting to your users' workspaces](#posting-to-your-users-workspaces)
- [Writing messages](#writing-messages)
    - [Text and escaping](#text-and-escaping)
    - [Blocks](#blocks)
    - [Message options](#message-options)
    - [Slack's limits](#slacks-limits)
- [Buttons and menus](#buttons-and-menus)
    - [Receiving interactions](#receiving-interactions)
    - [Writing actions](#writing-actions)
    - [Menus](#menus)
    - [Replying to the user](#replying-to-the-user)
- [Testing](#testing)

<a name="introduction"></a>
## Introduction

Many teams already monitor Slack for deploys, payments, and operational alerts, making it a natural place to deliver notifications. Laravel can send [notifications](notifications.md) to Slack as [Block Kit](https://docs.slack.dev/block-kit) messages with sections, fields, images, and interactive buttons that trigger application code directly, such as refunding an invoice from a payment alert.

For example, suppose your application has a `Team` model. This notification alerts a team when their site is deployed:

```go
import (
	"fmt"
	"github.com/deonthomasgy/laravel-go/framework/slack"
)

type Deployed struct {
	Site   string
	Commit string
	URL    string
}

func (n Deployed) ToSlack(team *Team) *slack.Message {
	return slack.NewMessage(fmt.Sprintf("%s was deployed", n.Site)).
		Header("Deployment finished").
		Section(slack.Markdown(
			"Deployed `%s` to *%s*.",
			n.Commit,
			n.Site,
		)).
		Actions(slack.NewButton("View deployment").Link(n.URL).Primary())
}
```

Send it through `notifications.To(team).Send(deployed)` once you've [set up a Slack app](#setting-up-a-slack-app) and given the team a [Slack route](#routing-notifications).

<a name="setting-up-a-slack-app"></a>
## Setting up a Slack app

Before you send Slack messages, create a Slack app. The app is the bot that posts your messages, and its token goes in `SLACK_BOT_TOKEN`. To post to your own workspace, such as alerts for your team:

1. Open [Your Apps](https://api.slack.com/apps), select **Create New App**, then **From scratch**. Name the app and pick your workspace.
2. Open **OAuth & Permissions**. Under **Bot Token Scopes**, add `chat:write`.
3. Select **Install to Workspace**, then **Allow**.
4. Copy the **Bot User OAuth Token**, which starts with `xoxb-`, into `SLACK_BOT_TOKEN`.
5. Invite the app to each channel it posts to, by typing `/invite @YourApp` in the channel.

To post to any public channel without an invitation, add the `chat:write.public` scope too. Private channels always need the invitation.

When your messages include buttons or menus, also configure `SLACK_SIGNING_SECRET` for [receiving interactions](#receiving-interactions). Applications that post exclusively to customers' workspaces store per-workspace tokens and leave `SLACK_BOT_TOKEN` unset; configure those under [posting to your users' workspaces](#posting-to-your-users-workspaces).

<a name="routing-notifications"></a>
## Routing notifications

Notifiables implement `ReceivesSlack` to specify where their Slack messages are delivered.

<a name="posting-to-your-own-workspace"></a>
### Posting to your own workspace

Suppose your teams table has a nullable `SlackChannelID` column:

```go
import "github.com/deonthomasgy/laravel-go/framework/slack"

func (t *Team) SlackRoute() *slack.Route {
	if t.SlackChannelID != "" {
		return slack.RouteChannel(t.SlackChannelID)
	}
	return nil
}
```

When `SlackRoute` returns `nil`, as it does here for a team that hasn't picked a channel, the notifiable doesn't receive Slack messages.

`slack.RouteChannel` takes a channel ID, such as `C0123ABCDEF`, or a name, such as `#ops`. Prefer IDs, because they still work after someone renames the channel. You'll find a channel's ID at the bottom of its details in Slack. Passing a user ID, such as `U0123ABCDEF`, posts to that user's direct messages with your app once you enable the **Messages Tab** under **App Home** in your Slack app's settings.

If you don't need to pick channels dynamically or manage a bot token, you can route notifications to a Slack [incoming webhook](https://docs.slack.dev/messaging/sending-messages-using-incoming-webhooks) instead using `slack.RouteWebhook`. This is useful for letting customers paste a webhook URL into their notification settings, or for posting internal alerts without configuring `SLACK_BOT_TOKEN`:

```go
import "github.com/deonthomasgy/laravel-go/framework/slack"

func (t *Team) SlackRoute() *slack.Route {
	if t.SlackWebhookURL != "" {
		return slack.RouteWebhook(t.SlackWebhookURL)
	}
	return nil
}
```

Each incoming webhook is tied to the specific channel chosen when it was created in Slack, so Laravel posts every message directly to that channel. Unlike bot tokens, incoming webhooks cannot post to arbitrary channels or customize the sender's username and icon.

<a name="posting-to-your-users-workspaces"></a>
### Posting to your users' workspaces

A platform that notifies its customers, such as with deployment messages in each team's channel, needs its app in each customer's workspace. Each customer adds your app through Slack's OAuth flow, which gives your application a bot token for their workspace.

<a name="distributing-your-app"></a>
#### Distributing your app

1. In your app's settings, open **OAuth & Permissions**. Under **Redirect URLs**, add your callback URL, such as `https://example.com/slack/callback`. It must use HTTPS.
2. Add the bot token scopes your app needs, such as `chat:write` and `incoming-webhook`. With `incoming-webhook`, the person who adds the app picks a channel on Slack's consent screen.
3. Open **Manage Distribution** and activate public distribution. Other workspaces can then add your app without a listing in the Slack Marketplace.
4. Copy the **Client ID** and **Client Secret** from **Basic Information**, and add them to your `.env` file:

```ini
SLACK_CLIENT_ID=1234567890.1234567890
SLACK_CLIENT_SECRET=your-client-secret
```

Laravel reads both values into your `slack` configuration so `slack.AuthorizeURL` and `slack.Install` use them automatically.

<a name="adding-the-app-to-a-workspace"></a>
#### Adding the app to a workspace

Two handlers add the app: one that sends the customer to Slack, and one that Slack sends them back to. The first stores a random `state` in the session, and the second checks it, so another site can't connect its own workspace to your customer's team.

Suppose each user has a `TeamID` column and your `Team` model defines a nullable `SlackChannelID` column along with an [encrypted](encryption.md#encrypting-model-columns) `SlackBotToken *string` column. `slack.AuthorizeURL` builds Slack's consent screen URL with your client ID, the requested scopes, and the `state`. After the customer approves your app, `slack.Install` exchanges the code Slack sends back for the workspace's bot token and the channel the customer picked, and the callback stores both on the team:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/httpx"
	"github.com/deonthomasgy/laravel-go/framework/slack"
	"github.com/deonthomasgy/laravel-go/framework/support/str"
)

func Connect(r *httpx.Request) *httpx.Response {
	state := str.Random(40)

	r.Session().Put("slack_state", state)

	url, _ := slack.AuthorizeURL(state, []string{"chat:write", "incoming-webhook"})
	return httpx.Redirect(url)
}

type CallbackQuery struct {
	Code  string `query:"code"`
	State string `query:"state"`
}

func Callback(r *httpx.Request) *httpx.Response {
	var query CallbackQuery
	r.BindQuery(&query)

	state, _ := r.Session().Pull("slack_state").(string)
	if state != query.State {
		return httpx.JSONError("Invalid state", 403)
	}

	installation, err := slack.Install(r.Context(), query.Code)
	if err != nil {
		return httpx.JSONError(err.Error(), 500)
	}

	user := auth.User(r)
	team, _ := models.TeamFindOrFail(user.TeamID)

	var channelID string
	if installation.Webhook != nil {
		channelID = installation.Webhook.ChannelID
	}

	team.Update(map[string]any{
		"slack_channel_id": channelID,
		"slack_bot_token":  installation.BotToken,
	})

	return httpx.Redirect("/settings/notifications")
}
```

When the customer cancels, Slack sends them back with an `error` query parameter instead of a `code`, so the callback responds with a `400`.

Register both handlers in `routes.Web` for authenticated users so the session middleware is active. Assuming the handlers live in `handlers.SlackApp`:

```go
import "github.com/deonthomasgy/laravel-go/framework/routing"

func RegisterRoutes(route *routing.Router) {
	route.Use(middleware.Authenticate).Group(func(route *routing.Router) {
		route.Get("/slack/connect", slackapp.Connect)
		route.Get("/slack/callback", slackapp.Callback)
	})
}
```

Then link to the first route with an **Add to Slack** button on your team's settings page:

```html
<a href="/slack/connect">Add to Slack</a>
```

<a name="routing-to-an-installation"></a>
#### Routing to an installation

Once a team has connected their workspace, update your `ReceivesSlack` implementation to authenticate each notification with that team's own bot token rather than the global `SLACK_BOT_TOKEN`. Because `SlackBotToken` is an `crypt.Encrypted[string]` column, Laravel decrypts it automatically when the model loads, so you can pass it straight to `.token(...)`:

```go
import "github.com/deonthomasgy/laravel-go/framework/slack"

func (t *Team) SlackRoute() *slack.Route {
	if t.SlackChannelID == "" || t.SlackBotToken == "" {
		return nil
	}

	return slack.RouteChannel(t.SlackChannelID).Token(t.SlackBotToken)
}
```

Teams often want their messages in another channel later, such as one they pick on your settings page. Store that channel's ID in `SlackChannelID` instead, and ask the team to invite your app to the channel with `/invite @YourApp`. A public channel needs no invitation when the app has the `chat:write.public` scope.

<a name="writing-messages"></a>
## Writing messages

A notification's `slack` method returns a `slack.Message` initialized with fallback text. Slack displays this text in desktop and mobile notifications and exposes it to screen readers instead of blocks, so keep it aligned with your block content:

```go
import "github.com/deonthomasgy/laravel-go/framework/slack"

message := slack.NewMessage("Invoice #42 was paid by Taylor")
```

<a name="text-and-escaping"></a>
### Text and escaping

Slack reads `&`, `<`, and `>` as markup. For example, `<!channel>` notifies a whole channel, and `<https://example.com|click>` is a link. Laravel escapes these characters in every string you give a message, so a customer who names themselves `<!channel>` can't notify your whole channel. Slack's other formatting still works in strings, such as `*bold*`, `_italic_`, and `` `code` ``.

To send mentions, links, and dates, build `slack.Markdown`, which Laravel sends as it is:

| Function | Returns |
| --- | --- |
| `slack.Markdown("*%s* paid", name)` | Markdown formatted like `format!` that escapes interpolated arguments unless they are `Markdown` |
| `slack.Mention(userID)` | A mention that notifies the user, as in `<@U0123ABCDEF>` |
| `slack.Link(url, label)` | A link with an escaped label |
| `slack.Date(timestamp)` | A date and time that each reader sees in their own time zone |
| `slack.RawMarkdown(markup)` | Markup you write yourself, such as `<!here>` |

Combine them with `markdown!`:

```go
import (
	"time"
	"github.com/deonthomasgy/laravel-go/framework/slack"
)

text := slack.Markdown(
	"%s deployed %s at %s",
	slack.Mention("U0123ABCDEF"),
	slack.Link("https://forge.test", "forge.test"),
	slack.Date(time.Now()),
)
```

Never pass text that users wrote to `slack.RawMarkdown`.

<a name="blocks"></a>
### Blocks

![An invoice-paid Slack message with amount and plan fields, plus buttons to view the invoice and open billing](images/slack-invoice-paid.webp)

Chain block methods on `Message` to stack [Block Kit elements](https://docs.slack.dev/reference/block-kit/block-elements) in order from top to bottom:

```go
import "github.com/deonthomasgy/laravel-go/framework/slack"

message := slack.NewMessage("Invoice #42 was paid").
	Header("Invoice paid").
	Section(
		slack.NewSection("Taylor paid invoice *#42*.").
			Field("Amount", "$1,200").
			Field("Plan", "Pro").
			Accessory(slack.NewImage("https://example.com/avatars/taylor.png", "Taylor")),
	).
	Divider().
	Image("https://example.com/charts/revenue.png", "Revenue this month").
	Actions(
		slack.NewButton("View invoice").Link("https://example.com/invoices/42").Primary(),
		slack.NewButton("Billing").Link("https://example.com/billing"),
	).
	Context("Sent by Example")
```

| Method | Adds |
| --- | --- |
| `header(text)` | Large, bold, plain text |
| `section(section)` | A `Section`, or text for one |
| `divider()` | A line between blocks |
| `Image(url, altText)` | An image |
| `actions(elements)` | Buttons and menus side by side |
| `context(elements)` | Small text and images |
| `block(block)` | Any block, including a `map[string]any` for blocks without a builder, such as `RichText` |

A `Section` can contain markdown text, up to ten two-column fields, and a single accessory element (a button, menu, or image). `actions` and `context` accept an array of homogeneous elements, or a tuple when mixing element types (such as `.Context(slack.NewImage(avatarURL, "Taylor"), "Deployed by Taylor")`).

Use `slack.NewButton(label).Link(url)` to open a URL and `slack.NewButton(label).Action(action)` to trigger an [interactive action](#writing-actions). Chain `.primary()` for a green button, `.danger()` for a red button, and `.confirm("Refund $1,200?")` to require confirmation before firing the action.

> [!NOTE]
> To inspect a message's layout while designing it, print `message.BuilderURL()`, which opens Slack's Block Kit Builder preloaded with your blocks.

<a name="message-options"></a>
### Message options

Beyond blocks, `Message` supports options for threading and link previews: call `thread(ts)` to reply inside an existing thread, `ReplyBroadcast()` to also echo the reply to the channel, and `UnfurlLinks(false)` or `UnfurlMedia(false)` to disable automatic previews.

To post under another name or icon, such as a "Deploy bot" with a rocket, call `username(name)`, `IconEmoji(":rocket:")`, or `IconURL(url)`. These need the `chat:write.customize` scope, and webhooks ignore them:

```go
import "github.com/deonthomasgy/laravel-go/framework/slack"

slack.NewMessage("Deploy finished.").
	Thread(n.ThreadTS).
	UnfurlLinks(false).
	Username("Deploy bot").
	IconEmoji(":rocket:")
```

<a name="slacks-limits"></a>
### Slack's limits

Slack refuses messages over its Block Kit limits, such as 50 blocks a message, 3,000 characters of section text, and 75 characters in a button's label. Laravel checks each message against these limits before it sends anything, so a message over a limit fails in your tests rather than only in production.

When Slack refuses a message for another reason, the send fails with Slack's error, such as `ChannelNotFound` or `NotInChannel`.

<a name="buttons-and-menus"></a>
## Buttons and menus

Some messages ask for a response, such as a payment alert with a **Refund** button or an incident with a menu to set its priority. When someone clicks a button or picks from a menu, Slack sends a request to your application. Laravel checks that Slack signed the request, then runs the button's action, which may update the message or reply to the person who clicked.

<a name="receiving-interactions"></a>
### Receiving interactions

You only need to configure an interaction endpoint if your Slack messages include interactive action buttons (`slack.NewButton(value).Action`) or menus. If you only send one-way notifications or link buttons (`slack.NewButton(value).Link`), you can skip this setup.

1. Add a route for `slack.Interactions` to `routes.API`, whose routes skip CSRF protection:

    ```go
import "github.com/deonthomasgy/laravel-go/framework/slack"

func RegisterRoutes(route *routing.Router) {
	route.Post("/slack/interactions", slack.Interactions)
}
```

2. In your app's settings, open **Interactivity & Shortcuts** and turn on **Interactivity**. Set the **Request URL** to the route's URL, such as `https://example.com/api/slack/interactions`. If **Socket Mode** is enabled, turn it off under **Settings** first, because `slack.Interactions` receives requests over HTTP.
3. Copy the **Signing Secret** from **Basic Information** into `SLACK_SIGNING_SECRET`.

Slack expects a response within three seconds, so `slack.Interactions` queues each action and responds immediately. [Run a queue worker](queues.md#running-the-worker), or set `QUEUE_CONNECTION=sync` in development to execute actions synchronously during the request.

<a name="writing-actions"></a>
### Writing actions

An action is a serializable struct with `// slack.Action` on the method set defining its asynchronous `handle` method. Actions are discovered automatically by Laravel as long as their module is declared in `main.go`, so you can define an action right alongside the notification that renders its button (for example, in `src/notifications/`), or group them into a dedicated `src/slack/` module as your application grows.

For example, suppose your users table has nullable `SlackID` and `IsAdmin` columns, and your invoices table has a nullable `RefundedAt` column. This action refunds an invoice when an admin clicks its button:

```go
import (
	"context"
	"github.com/deonthomasgy/laravel-go/framework/slack"
	"time"
)

type Refund struct {
	InvoiceID int64 `json:"invoice_id"`
}

func (r Refund) Handle(ctx context.Context, interaction *slack.Interaction) error {
	user, _ := models.UserFirstWhere("slack_id", interaction.UserID())

	if user == nil {
		return interaction.Reply("Connect your Slack account to refund invoices.")
	}

	if !user.IsAdmin {
		return interaction.Reply("Only admins can refund invoices.")
	}

	invoice, _ := models.InvoiceFindOrFail(r.InvoiceID)
	invoice.Update(map[string]any{"refunded_at": time.Now()})

	message := slack.Markdown(
		"Invoice #%d refunded by %s",
		r.InvoiceID,
		slack.Mention(interaction.UserID()),
	)

	return interaction.Update(message)
}
```

Put the action in a button, and Slack sends it back with each click:

```go
import "github.com/deonthomasgy/laravel-go/framework/slack"

slack.NewButton("Refund").Action(Refund{InvoiceID: 42}).Danger().Confirm("Refund $1,200?")
```

`handle` takes `self`, and optionally an `&Interaction`, `Inject<T>` services, and `Section<T>` config sections. It returns `()` or `error`.

The message stores the action's fields, so keep them to IDs and load the rest in `handle`. Nobody can change the fields, because Slack signs each request, but anyone who can see the message can click the button. Always check in `handle` that the person who clicked may do what the action does, as `Refund` does above.

Because actions run as [queued jobs](queues.md), `// slack.Action` accepts the same options as [`// job.Job`](queues.md#job-options), such as `queue`, `tries`, and a stable `name`:

```go
func (Refund) ActionConfig() slack.ActionConfig {
	return slack.ActionConfig{
		Name:  "refund",
		Queue: "slack",
		Tries: 3,
	}
}

func (r Refund) Handle(ctx context.Context, interaction *slack.Interaction) error {
	// ...
	return nil
}
```

> [!NOTE]
> To populate a user's `SlackID`, most apps either look it up by email using Slack's [`users.lookupByEmail`](https://docs.slack.dev/reference/methods/users.lookupByEmail) Web API method (which requires the `users:read.email` bot scope) and cache the ID on the user, or store it when a user connects their Slack account via OAuth.

<a name="menus"></a>
### Menus

You can add interactive menus inside an `actions` block or attach one beside a section's text with `Section.Accessory`.

A `Select` displays a dropdown of up to 100 custom options bound to actions of the same type, dispatching the chosen option's action when selected. For example, suppose your application defines a `SetPriority` action with an `IncidentID` and a `Level` enum:

```go
import "github.com/deonthomasgy/laravel-go/framework/slack"

priority := slack.NewSelect("Set priority").
	Option("Low", SetPriority{IncidentID: 7, Level: "Low"}).
	Option("High", SetPriority{IncidentID: 7, Level: "High"})

slack.NewMessage("Incident #7 opened").Actions(priority)
```

When you want a compact "⋯" button instead of a full dropdown, use `Overflow` with up to five options. It pairs naturally with `Section.Accessory` for secondary actions:

```go
import "github.com/deonthomasgy/laravel-go/framework/slack"

menu := slack.NewOverflow().
	Option("Acknowledge", ManageIncident{IncidentID: 7, Action: "Acknowledge"}).
	Option("Close", ManageIncident{IncidentID: 7, Action: "Close"})

slack.NewSection("Incident *#7*: API latency spike").Accessory(menu)
```

To let someone pick from the workspace's users, use `UsersSelect` with the action to dispatch:

```go
import "github.com/deonthomasgy/laravel-go/framework/slack"

slack.NewMessage("Incident #7 opened").Actions(
	slack.NewUsersSelect("Assign to...", AssignIncident{IncidentID: 7}),
)
```

Inside your action's `handle` method, call `interaction.SelectedUser()` to read the chosen user's Slack ID:

```go
if userID := interaction.SelectedUser(); userID != "" {
	// Assign the incident...
}
```

Similarly, `ConversationsSelect` lets someone pick a Slack channel or conversation from the workspace, and `interaction.SelectedConversation()` returns the chosen conversation ID inside `handle`:

```go
import "github.com/deonthomasgy/laravel-go/framework/slack"

slack.NewMessage("Incident #7 opened").Actions(
	slack.NewConversationsSelect("Forward to channel...", ForwardIncident{IncidentID: 7}),
)
```

<a name="replying-to-the-user"></a>
### Replying to the user

`Interaction` responds through the response URL Slack includes with each interaction payload, so it does not require a bot token.

To send an ephemeral message visible only to the user who clicked the button or menu, call `reply`:

```go
interaction.Reply("Only admins can refund invoices.")
```

To replace the original message containing the button or menu, call `update`. Both `reply` and `update` accept plain text, `slack.Markdown`, or a full `slack.Message` with blocks:

```go
import "github.com/deonthomasgy/laravel-go/framework/slack"

interaction.Update(
	slack.NewMessage("Invoice #42 refunded").
		Section(slack.NewSection("Invoice *#42* has been refunded.")),
)
```

To remove the original message altogether, call `delete`:

```go
interaction.Delete()
```

Slack permits up to five replies per interaction within 30 minutes; after that window, send a regular notification instead.

<a name="testing"></a>
## Testing

In tests, you can verify that Slack notifications are sent with the expected content without posting to a real workspace. The [notification fake](notifications.md#testing) records Slack messages alongside other channels, and `ToSlack(team)` returns the built message:

```go
import (
	"fmt"
	"strings"
	"testing"
	"github.com/deonthomasgy/laravel-go/framework/foundation"
	"github.com/deonthomasgy/laravel-go/framework/notifications"
	"github.com/deonthomasgy/laravel-go/framework/slack"
)

func TestDeployingNotifiesTeam(t *testing.T, app *foundation.Application) {
	team := models.TeamCreate(models.Team{Name: "Forge", SlackChannelID: "C0123ABCDEF"})

	fake := notifications.Fake()

	app.Post(fmt.Sprintf("/teams/%d/deployments", team.ID)).AssertStatus(200)

	fake.AssertSentTo(team, func(n Deployed) bool {
		msg := n.ToSlack(team)
		return msg != nil && strings.Contains(msg.Text, "was deployed")
	})
}
```

A message over [Slack's limits](#slacks-limits) fails the test, as it would fail a real send. To check the JSON that Slack receives, fake the [HTTP client](http-client.md#testing) instead, and read the body of the request to `slack.com/api/chat.postMessage`.
