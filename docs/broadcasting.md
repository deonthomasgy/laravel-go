> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Broadcasting

- [Introduction](#introduction)
- [Configuration](#configuration)
- [Broadcasting events](#broadcasting-events)
    - [Channels](#channels)
    - [The payload](#the-payload)
    - [Custom broadcasts](#custom-broadcasts)
- [Authorizing subscriptions](#authorizing-subscriptions)
- [Receiving broadcasts](#receiving-broadcasts)
    - [Installing Echo](#installing-echo)
    - [Listening for events](#listening-for-events)
    - [Public and presence channels](#public-and-presence-channels)
    - [Client events](#client-events)
    - [Connection status](#connection-status)
- [Dispatch options](#dispatch-options)
- [One-off broadcasts](#one-off-broadcasts)
- [Queues and transactions](#delivery-and-transactions)
- [Testing](#testing)

<a name="introduction"></a>
## Introduction

In many modern web applications, WebSockets power realtime, live-updating user interfaces. When an order ships, a deploy finishes, or a teammate joins a room, your application can broadcast its [events](events.md) to the browser over a WebSocket connection instead of having the page poll your server for changes.

Imagine a customer keeping their order page open while the warehouse packs their shipment. When the order ships, your application dispatches an `OrderShipped` event, and its listeners email the tracking number. With broadcasting, the same event also reaches the customer's browser so the page displays the tracking number without a refresh.

Laravel publishes broadcast events to a [Reverb](https://reverb.laravel.com) server, which maintains your users' WebSocket connections. Each event is published to one or more named channels, and each page subscribes to the channels it needs using Laravel Echo or Inertia's [live props](inertia.md#live-props). Anyone may subscribe to a public channel. Your application authorizes subscriptions to private channels and presence channels, where presence channels also inform subscribers who else is currently subscribed.

<a name="configuration"></a>
## Configuration

The `BROADCAST_DRIVER` environment variable controls how Laravel publishes broadcasts:

| Connection | Behavior |
| --- | --- |
| `reverb` | Publishes events to a Reverb server. |
| `log` | Writes each broadcast's event name, channels, and payload to the log instead of publishing. New applications use this for local development. |
| `discard` | Drops all broadcasts without logging. Selected when `BROADCAST_DRIVER` is unset or empty. |

To broadcast events to a browser on your machine, you need a running Reverb server. For local development, Laravel includes one behind the `reverb` feature. Add `reverb` to the features your application already enables for `laravel-go` in `go.mod`:

```toml
// go.mod
module app

go 1.27

require github.com/deonthomasgy/laravel-go/framework v0.1.0
```

Next, switch `BROADCAST_DRIVER` to `reverb` and choose credentials in your `.env` file. The local Reverb server reads the same `REVERB_APP_ID`, `REVERB_APP_KEY`, and `REVERB_APP_SECRET` variables as the `reverb` broadcast connection, so values such as these work for local development without extra setup:

```ini
BROADCAST_DRIVER=reverb
REVERB_APP_ID=my-app
REVERB_APP_KEY=my-key
REVERB_APP_SECRET=my-secret
REVERB_HOST=localhost
REVERB_PORT=8080
REVERB_SCHEME=http
```

Keep `REVERB_APP_SECRET` on the server. The browser only needs the application key.

Start the local Reverb server with the `reverb:start` command:

```shell
go run . reverb:start
```

To learn more about configuring and running the local server, check out the [WebSockets guide](websockets.md). In production, use Laravel Cloud's managed [Reverb server](https://laravel.com/cloud/docs/resources/websockets) instead of running `reverb:start`.

Laravel delivers broadcasts through your [queue](queues.md). For events to reach the browser locally, your application, a [queue worker](queues.md#running-the-worker), and `laravel reverb:start` all need to be running. Because `laravel dev` starts your application, queue worker, and Vite, run `laravel reverb:start` in a separate terminal alongside `laravel dev`. You may choose a dedicated queue connection or queue name using `BROADCAST_QUEUE_CONNECTION` and `BROADCAST_QUEUE`, which default to your application's default queue connection and queue. If a broadcast needs to reach browsers without waiting for a worker, you may [publish it immediately](#delivery-and-transactions).

<a name="broadcasting-events"></a>
## Broadcasting events

Any [event](events.md#defining-events) can be broadcast by listing its channels in the `BroadcastOn()` attribute. For example, this `OrderShipped` event broadcasts on a private channel for its order:

```go
import (
	"fmt"
	"github.com/deonthomasgy/laravel-go/framework/broadcast"
)

type OrderShipped struct {
	OrderID        int64  `json:"order_id"`
	TrackingNumber string `json:"tracking_number"`
	InternalNote   string `json:"-"`
}

func (e OrderShipped) BroadcastOn() []broadcast.Channel {
	return []broadcast.Channel{
		broadcast.Private(fmt.Sprintf("orders.%d", e.OrderID)),
	}
}
```

Dispatch the event as you normally would, such as from the handler that marks the order as shipped:

```go
err := broadcast.Dispatch(ctx, OrderShipped{
	OrderID:        42,
	TrackingNumber: "TRACK-123",
	InternalNote:   "Packed by warehouse B",
})
```

This publishes an `OrderShipped` event to the `private-orders.42` channel with `OrderID` and `TrackingNumber` in its payload. Any [listeners](events.md#defining-listeners) registered for the event still run as usual.

<a name="channels"></a>
### Channels

Use `public`, `private`, or `presence` to choose each channel's visibility, and repeat them to broadcast on multiple channels. Each `{field}` placeholder is replaced with the value of that field on the event, including private fields. A [model](models.md) field formats as its route key so your [channel authorization callback](#authorizing-subscriptions) can bind the model again:

```go
import (
	"fmt"
	"github.com/deonthomasgy/laravel-go/framework/broadcast"
)

type OrderShipped struct {
	Order  models.Order `json:"order"`
	UserID int64        `json:"user_id"`
}

func (e OrderShipped) BroadcastOn() []broadcast.Channel {
	return []broadcast.Channel{
		broadcast.Private(fmt.Sprintf("orders.%v", e.Order.ID)),
		broadcast.Private(fmt.Sprintf("users.%d", e.UserID)),
		broadcast.Public("shipping"),
	}
}

func (e OrderShipped) BroadcastAs() string {
	return "order.shipped"
}
```

Use private channels for user-specific or order-specific updates, since anyone can subscribe to a public channel.

By default, an event broadcasts under its struct name, such as `OrderShipped`. You may override this with the `name` option. When [listening for events](#listening-for-events) in Echo, prefix any custom name containing dots with a leading dot, such as `'.order.shipped'`.

<a name="the-payload"></a>
### The payload

Laravel builds the broadcast payload from the event's `exported` fields and omits private and `exported(package)` fields. Every `exported` field included in the payload must implement `json.Marshaler`. You may also rename or exclude individual `exported` fields using attributes:

```go
type OrderShipped struct {
	OrderID        int64  `json:"order_id"`
	TrackingNumber string `json:"trackingNumber"` // Renamed
	Warehouse      string `json:"-"`              // Skipped
	InternalNote   string `json:"-"`              // Private/Internal
}

func (e OrderShipped) BroadcastOn() []broadcast.Channel {
	return []broadcast.Channel{
		broadcast.Private(fmt.Sprintf("orders.%d", e.OrderID)),
	}
}
```

In this example, `OrderID` and `trackingNumber` are sent to the browser, while `warehouse` and `InternalNote` are omitted.

Every subscriber on the channel receives the same payload, so only include data that every authorized subscriber is allowed to see.

<a name="custom-broadcasts"></a>
### Custom broadcasts

When the attribute isn't flexible enough, such as when you need a custom payload shape or want to broadcast only under certain conditions, mark the event with `broadcast.Channel` and implement the `Broadcast` trait. Implement `BroadcastOn` to return the channels, and optionally implement `BroadcastWith` for the payload, `BroadcastAs` for the event name, and `BroadcastWhen` to conditionally skip broadcasting:

```go
import (
	"fmt"
	"github.com/deonthomasgy/laravel-go/framework/broadcast"
)

type OrderUpdated struct {
	OrderID int64  `json:"order_id"`
	Status  string `json:"status"`
	Notify  bool   `json:"-"`
}

func (e OrderUpdated) BroadcastOn() []broadcast.Channel {
	return []broadcast.Channel{
		broadcast.Private(fmt.Sprintf("orders.%d", e.OrderID)),
	}
}

func (e OrderUpdated) BroadcastWith() any {
	return map[string]any{
		"id":     e.OrderID,
		"status": e.Status,
	}
}

func (e OrderUpdated) BroadcastWhen() bool {
	return e.Notify
}
```

`BroadcastWith` must return a JSON object. When `BroadcastWhen` returns `false`, Laravel skips the broadcast while still running the event's listeners. To push updated values to Inertia's live props, implement `json tags` as covered in the [Inertia guide](inertia.md#broadcast-new-values).

<a name="authorizing-subscriptions"></a>
## Authorizing subscriptions

Before a browser can subscribe to a private or presence channel, Echo sends an authorization request to your application to verify that the current user may listen. New applications register their channels in `routes/channels.go`, which `main.go` passes to `routing.channels` to serve Echo's requests at `POST /broadcasting/auth`. Each channel pairs a pattern with an authorization callback that accepts the same arguments as a [handler](handlers.md), such as `Authenticated<User>`, `Auth<User>`, `Inject<T>`, `Params`, and models.

For example, suppose your application has an `Order` [model](models.md) and each user has a `TeamID` column. The following channel definitions allow signed-in users to subscribe to their own orders and to their team's presence channel:

```go
import (
	"fmt"
	"github.com/deonthomasgy/laravel-go/framework/broadcast"
)

func RegisterChannels(router *broadcast.Router) {
	router.Private("orders.{order}", func(user *models.User, orderID int64) bool {
		return user.ID == GetOrder(orderID).UserID
	})

	router.Presence("teams.{team}", func(user *models.User, teamID int64) *broadcast.Member {
		if user.TeamID != teamID {
			return nil
		}

		return broadcast.NewMember(fmt.Sprint(user.ID), map[string]any{
			"id":   user.ID,
			"name": user.Name,
		})
	})
}
```

Extracting `Authenticated<User>` denies guests with a `403` response automatically without calling your callback or redirecting to a login page. If a channel needs to inspect optional authentication state instead, extract `Auth<User>`.

A private channel callback returns `true` to authorize the subscription or `false` to deny it. A presence channel callback returns a non-nil value with the member data visible to other subscribers on the channel, or `nil` to deny the subscription. Only include member fields that every subscriber on the channel may see.

Channel patterns omit the `private-` or `presence-` prefix, and each `{parameter}` matches a single dot-separated segment. Browsers cannot subscribe to any private or presence channel that has not been registered.

Callbacks bind models like handlers do, matching each [route parameter](models.md#route-model-binding) by name so `order: Order` reads `{order}`. As with nested routes, `teams.{team}.orders.{order}` scopes the order to that team. If no matching row exists or a parameter fails to parse, Laravel rejects the subscription with a `403` response without calling your callback:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/broadcast"
)

func RegisterChannels(router *broadcast.Router) {
	router.Private("teams.{team}.orders.{order}", func(user *models.User, team models.Team, order models.Order) bool {
		return user.TeamID == team.ID && order.UserID == user.ID
	})
}
```

New applications include a sample `example-channel` in `routes/channels.go` that returns `true`; replace it with your own channels.

> [!WARNING]
> Registering a channel does not require authentication on its own. A callback that returns `true` without checking the user allows guests to subscribe as well.

<a name="receiving-broadcasts"></a>
## Receiving broadcasts

In the browser, [Laravel Echo](https://github.com/laravel/echo) subscribes to channels and listens for events. Echo provides React hooks that integrate cleanly with Laravel's React frontend.

If a page only needs to reload or update its Inertia props when an event arrives, use [live props](inertia.md#live-props) instead of writing Echo listeners by hand.

<a name="installing-echo"></a>
### Installing Echo

Reverb speaks the Pusher protocol, so install Echo's React package alongside `laravel-echo` and `pusher-js`:

```shell
npm install @laravel/echo-react laravel-echo pusher-js
```

Echo reads the Reverb server's address from Vite's environment variables. Your application's `.env` file exposes these values to Vite so the browser can connect (sharing only the application key, never the secret):

```ini
VITE_REVERB_APP_KEY="${REVERB_APP_KEY}"
VITE_REVERB_HOST="${REVERB_HOST}"
VITE_REVERB_PORT="${REVERB_PORT}"
VITE_REVERB_SCHEME="${REVERB_SCHEME}"
```

Next, configure Echo once at the top of `resources/js/app.tsx`:

```js
import { configureEcho } from '@laravel/echo-react';

configureEcho({
    broadcaster: 'reverb',
    namespace: false,
});
```

By default, Echo prefixes event names with `App.Events`, which Laravel Go's events do not use. Setting `namespace: false` disables that prefix so you can listen for events by the exact name they broadcast with, such as `'OrderShipped'`.

Finally, rebuild your assets with `npm run build`, or run `laravel dev` during local development.

<a name="listening-for-events"></a>
### Listening for events

Call `useEcho` in a component with the channel name, event name, and a callback. Echo authorizes the private channel subscription automatically and leaves the channel when the component unmounts:

```js
import { useEcho } from '@laravel/echo-react';

export function OrderStatus({ order }) {
    useEcho(`orders.${order.id}`, 'OrderShipped', (event) => {
        console.log(event.tracking_number);
    });

    // ...
}
```

The callback receives the event's payload. To listen for multiple events on the same channel, pass an array of event names:

```js
useEcho(`orders.${order.id}`, ['OrderShipped', 'OrderCancelled'], (event) => {
    console.log(event.order_id);
});
```

In TypeScript, pass a type parameter to type the event payload:

```ts
type OrderShippedPayload = {
    order_id: number;
    tracking_number: string;
};

useEcho<OrderShippedPayload>(`orders.${order.id}`, 'OrderShipped', (event) => {
    console.log(event.tracking_number);
});
```

`useEcho` also returns helpers to pause listening, resume listening, or leave the channel early:

```js
const { stopListening, listen, leaveChannel } = useEcho(
    `orders.${order.id}`,
    'OrderShipped',
    (event) => {
        console.log(event.tracking_number);
    },
);

// Stop listening without leaving the channel...
stopListening();

// Start listening again...
listen();

// Leave the channel...
leaveChannel();
```

> [!WARNING]
> Even with `namespace: false`, Echo converts dots inside an event name into backslashes. Prefix any event name that contains dots with a leading dot, such as `'.order.shipped'` or `'.export.progress'`, so Echo uses the name as written.

<a name="public-and-presence-channels"></a>
### Public and presence channels

`useEcho` subscribes to private channels by default. To subscribe to a public channel, use `useEchoPublic`:

```js
import { useEchoPublic } from '@laravel/echo-react';

useEchoPublic('deploys', 'DeployFinished', (event) => {
    console.log(event.environment);
});
```

Presence channels also track who is currently subscribed. Subscribe with `useEchoPresence`, then attach `here`, `joining`, and `leaving` callbacks to the channel. `here` receives the list of members already present, while `joining` and `leaving` receive a single member as users arrive or depart. Each member object matches the `Member` payload returned by your channel authorization callback:

```js
import { useEffect, useState } from 'react';
import { useEchoPresence } from '@laravel/echo-react';

export function TeamMembers({ team }) {
    const [members, setMembers] = useState([]);
    const { channel } = useEchoPresence(`teams.${team.id}`);

    useEffect(() => {
        channel()
            ?.here((members) => setMembers(members))
            .joining((member) => setMembers((members) => [...members, member]))
            .leaving((member) =>
                setMembers((members) =>
                    members.filter((other) => other.id !== member.id),
                ),
            );
    }, [channel]);

    return members.map((member) => <span key={member.id}>{member.name}</span>);
}
```

<a name="client-events"></a>
### Client events

Sometimes a browser needs to notify other browsers directly without hitting your application server, such as showing a "typing" indicator. Send client events through Reverb with `whisper` and receive them with `listenForWhisper`. Client events work on private and presence channels:

```js
import { useEffect } from 'react';
import { useEchoPresence } from '@laravel/echo-react';

export function MessageBox({ team, user }) {
    const { channel } = useEchoPresence(`teams.${team.id}`);

    useEffect(() => {
        channel()?.listenForWhisper('typing', (event) => {
            console.log(`${event.name} is typing...`);
        });
    }, [channel]);

    const typing = () => channel()?.whisper('typing', { name: user.name });

    return <textarea onChange={typing} />;
}
```

<a name="connection-status"></a>
### Connection status

To display whether the browser is connected to Reverb, call `useConnectionStatus`. It returns `connected`, `connecting`, `reconnecting`, `disconnected`, or `failed`:

```js
import { useConnectionStatus } from '@laravel/echo-react';

export function ConnectionIndicator() {
    const status = useConnectionStatus();

    return <div>Connection: {status}</div>;
}
```

<a name="dispatch-options"></a>
## Dispatch options

Often, the browser that triggered an action already reflects the change and doesn't need to receive the broadcast. To exclude the current user's browser tab, dispatch the event with `broadcast.Event` and call `ToOthers`:

```go
broadcast.Event(OrderShipped{
	OrderID:        42,
	TrackingNumber: "TRACK-123",
	InternalNote:   "Packed by warehouse B",
}).ToOthers(request).Send(ctx)
```

`ToOthers` reads the socket ID from the request's `X-Socket-ID` header and excludes only that browser tab, leaving the user's other open tabs subscribed. If the request does not include a socket ID, `ToOthers` broadcasts to everyone.

To send the `X-Socket-ID` header automatically on every Inertia request (including pages without a [live prop](inertia.md#live-props)), register a socket ID resolver alongside `configureEcho` in `resources/js/app.tsx`:

```js
import { socketId } from '@inertiajs/react';
import { configureEcho, echo } from '@laravel/echo-react';

configureEcho({
    broadcaster: 'reverb',
    namespace: false,
});

socketId.resolveUsing(() => echo().socketId());
```

When making requests with `fetch`, read the socket ID from Echo's `useSocketId` hook and pass it in the `X-Socket-ID` header. Outside a request, such as inside a queued job, you may exclude a specific socket directly with `ExceptSocket("123.456")`.

`broadcast.Event` dispatches the event and runs its listeners like `dispatch`, with these additional options:

| Method | Effect |
| --- | --- |
| `ToOthers()` | Excludes the browser tab that sent the current request. |
| `ExceptSocket(id)` | Excludes the given socket ID. |
| `via(name)` | Publishes through the named broadcast connection. |
| `OnConnection(name)`, `OnQueue(name)` | Delivers the broadcast through the given queue connection or queue. |

<a name="one-off-broadcasts"></a>
## One-off broadcasts

Some messages don't warrant a dedicated event struct, such as progress updates from a long-running export. You may publish directly to a channel by passing an event name and payload. For example, a job exporting a report can broadcast its progress using its `ExportID`:

```go
broadcast.Private(fmt.Sprintf("exports.%d", exportID)).
	Send(ctx, "export.progress", map[string]any{"percent": 75})
```

`broadcast.Public`, `broadcast.Private`, and `broadcast.Presence` take the channel name without its prefix. `send` delivers through the queue as broadcast events do, while `SendNow` publishes immediately. Both support all of the [dispatch options](#dispatch-options). Because the event name above contains dots, listen for it in Echo with a leading dot: `'.export.progress'`.

One-off broadcasts do not dispatch an application event, so no listeners run.

<a name="delivery-and-transactions"></a>
## Queues and transactions

Dispatching a broadcast event prepares its channels and payload, then pushes a job onto your queue to publish them. If Reverb is temporarily unreachable, the job retries automatically. If Reverb rejects the broadcast, such as for an invalid `REVERB_APP_SECRET`, the job fails immediately with Reverb's error message. Inside a [database transaction](events.md#database-transactions), the broadcast waits until the transaction commits, and a rollback discards it so browsers never receive updates for rolled-back data.

To publish without using the queue, add `immediately` to the `broadcast` attribute. Dispatching then publishes right away and returns any Reverb error directly. Inside a transaction, the broadcast still waits for the commit, and `db.Transaction` returns any publish failure as an `AfterCommitError`:

```go
type OrderShipped struct {
	OrderID int64 `json:"order_id"`
}

func (e OrderShipped) BroadcastOn() []broadcast.Channel {
	return []broadcast.Channel{broadcast.Public("orders")}
}

func (e OrderShipped) BroadcastImmediately() bool {
	return true
}
```

Most applications should leave broadcasting on the queue so a Reverb outage doesn't fail incoming requests. Reach for `immediately` only when an update must reach browsers without waiting for a queue worker.

<a name="testing"></a>
## Testing

Call `broadcast.Fake()` in a test to record broadcasts in memory instead of publishing them. The event's listeners still run as normal:

```go
func TestShippingBroadcast(t *testing.T) {
	fake := broadcast.Fake()

	broadcast.Dispatch(ctx, OrderShipped{
		OrderID:        42,
		TrackingNumber: "TRACK-123",
		InternalNote:   "Packed by warehouse B",
	})

	fake.AssertBroadcasted(func(event OrderShipped, channels []broadcast.Channel, payload map[string]any) bool {
		return channels[0].Name() == "private-orders.42" &&
			payload["tracking_number"] == "TRACK-123" &&
			payload["internal_note"] == nil
	})
}
```

The broadcast fake also provides `AssertBroadcasted`, `AssertBroadcastedTimes`, `AssertNotBroadcasted`, and `AssertNothingBroadcasted`. To inspect a one-off broadcast, look it up by event name:

```go
records := fake.BroadcastsNamed("export.progress")

assert.Equal(t, records[0].Channels, []string{"private-exports.42"})
assert.Equal(t, records[0].Payload, map[string]any{"percent": 75})
```

An [event fake](events.md#testing-events) records the event without broadcasting it, so use `broadcast.Fake()` on its own when testing broadcasts.
