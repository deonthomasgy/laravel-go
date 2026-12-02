> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Workflows

- [Introduction](#introduction)
    - [How a run advances](#how-a-run-advances)
- [Setup](#setup)
    - [The workflow tables](#the-workflow-tables)
    - [Choosing a store](#choosing-a-store)
- [Defining workflows](#defining-workflows)
- [Starting runs](#starting-runs)
    - [Starting a run once](#starting-a-run-once)
    - [Attributes](#attributes)
    - [Deleting a run's data](#deleting-a-runs-data)
- [Steps](#steps)
    - [Retries and timeouts](#retries-and-timeouts)
    - [Permanent step failures](#permanent-step-failures)
    - [Parallel steps](#parallel-steps)
- [Rules for `handle`](#rules-for-handle)
    - [Changing a workflow with runs in flight](#changing-a-workflow-with-runs-in-flight)
- [Sleeping](#sleeping)
- [Waiting and resuming](#waiting-and-resuming)
    - [Early resumes](#early-resumes)
    - [Typed tokens](#typed-tokens)
    - [Resume URLs](#resume-urls)
    - [Inboxes](#inboxes)
- [Inspecting and cancelling runs](#inspecting-and-cancelling-runs)
    - [Commands](#commands)
- [Events](#events)
- [Writing a store](#writing-a-store)
- [Testing](#testing)
    - [Faking starts](#faking-starts)
    - [Running a workflow in a test](#running-a-workflow-in-a-test)
    - [Testing waits and resumes](#testing-waits-and-resumes)

<a name="introduction"></a>
## Introduction

Some processes in your application span days rather than seconds. Onboarding a new user might involve sending a welcome email, waiting three days, and sending getting-started tips if they haven't created a project yet. Implementing that flow with [queues](queues.md) alone requires chaining delayed jobs, tracking progress in status columns, and scheduling sweep commands for stalled users.

Workflows let you express that entire flow as a single asynchronous function. Laravel executes each step once, persists its result, and resumes execution across sleeps, external webhooks, deploys, and worker restarts:

```go
// internal/workflows/onboard_user.go
package workflows

import (
	"context"
	"time"

	"github.com/deonthomasgy/laravel-go/framework/workflow"
)

type OnboardUser struct {
	UserID int64
}

func (w OnboardUser) Handle(ctx context.Context, run *workflow.Run) error {
	_, err := run.Step(ctx, "send welcome email", func() (any, error) {
		return nil, w.sendWelcomeEmail()
	})
	if err != nil {
		return err
	}

	if err := run.Sleep(ctx, 3*24*time.Hour); err != nil {
		return err
	}

	count, err := run.Step(ctx, "count projects", func() (int, error) {
		return w.countProjects(), nil
	})
	if err != nil {
		return err
	}

	if count == 0 {
		_, err := run.Step(ctx, "send tips", func() (any, error) {
			return nil, w.sendTips()
		})
		if err != nil {
			return err
		}
	}

	return nil
}
```

<a name="how-a-run-advances"></a>
### How a run advances

Workflows run on your existing queue workers and connections, so there is no extra infrastructure to deploy. Each advance executes as a queued job: the worker invokes `handle` from the top, immediately replays any steps whose results are already stored, and runs the next unrecorded step.

When execution reaches a sleep, a wait, or a step retry backoff, the run suspends. The worker finishes the current job and schedules the next advance with the appropriate delay. No worker sits idle while a workflow sleeps, so a run waiting for two weeks consumes no resources in the meantime.

<a name="setup"></a>
## Setup

Workflows require a [queue worker](queues.md#running-the-worker) backed by a connection that supports delayed jobs, such as `database`, `redis`, or `sqs`.

<a name="the-workflow-tables"></a>
### The workflow tables

The `database` workflow store persists runs across five tables on your default database connection. Because new applications do not include these tables by default, add a [migration](migrations.md) that holds only the `workflow.Tables(tx)` macro before starting a workflow. The macro creates all five tables:

```go
// database/migrations/2026_01_01_000000_create_workflow_tables.go
import "github.com/deonthomasgy/laravel-go/framework/workflow"

workflow.Tables(tx)
```

If you'd like to change the tables, such as adding an index, replace the macro with the migration it stands for and edit it:

```go
// database/migrations/2026_01_01_000000_create_workflow_tables.go
package migrations

import (
	"context"
	"github.com/deonthomasgy/laravel-go/framework/db"
)

func Migrate(ctx context.Context, tx *db.Transaction) error {
	err := tx.Schema().Create("workflow_runs", func(table *db.Blueprint) {
		table.String("id").Length(36).Primary()
		table.String("workflow")
		table.LongText("input")
		table.LongText("context")
		table.String("connection")
		table.String("queue")
		table.String("status").Length(16)
		table.LongText("output").Nullable()
		table.Text("error").Nullable()
		table.Timestamp("wake_at").Nullable()
		table.Timestamp("leased_until").Nullable()
		table.String("lease_token").Length(36).Nullable()
		table.Timestamp("created_at")
		table.Timestamp("finished_at").Nullable()
		table.String("unique_key").Nullable().Unique()
		table.Boolean("purge_data").Default(false)

		table.Index([]string{"workflow", "id"})
		table.Index([]string{"status", "wake_at"})
		table.Index("finished_at")
	})
	if err != nil {
		return err
	}

	err = tx.Schema().Create("workflow_steps", func(table *db.Blueprint) {
		table.ID()
		table.String("run_id").Length(36)
		table.String("kind").Length(8)
		table.String("name")
		table.String("status").Length(16)
		table.Integer("tries")
		table.LongText("output").Nullable()
		table.Text("error").Nullable()
		table.Timestamp("wake_at").Nullable()
		table.Timestamp("started_at")
		table.Timestamp("finished_at").Nullable()

		table.Unique([]string{"run_id", "kind", "name"})
	})
	if err != nil {
		return err
	}

	err = tx.Schema().Create("workflow_waits", func(table *db.Blueprint) {
		table.String("token").Primary()
		table.String("run_id").Length(36)
		table.Integer("number").Nullable()
		table.Timestamp("resumed_at").Nullable()

		table.Index("run_id")
	})
	if err != nil {
		return err
	}

	err = tx.Schema().Create("workflow_resumes", func(table *db.Blueprint) {
		table.String("run_id").Length(36)
		table.String("token")
		table.BigInteger("number")
		table.LongText("value")
		table.Timestamp("created_at")

		table.Primary([]string{"run_id", "token", "number"})
	})
	if err != nil {
		return err
	}

	return tx.Schema().Create("workflow_attributes", func(table *db.Blueprint) {
		table.String("run_id").Length(36)
		table.String("name")
		table.String("value")

		table.Primary([]string{"run_id", "name"})
		table.Index([]string{"name", "value"})
	})
}
```

To store these tables on a separate database connection, set `DB_WORKFLOW_CONNECTION`.

<a name="choosing-a-store"></a>
### Choosing a store

By default, Laravel stores workflow runs in the `database` store, switching to the `memory` store in tests so workflow tests do not require database tables. Set `WORKFLOW_STORE` to choose a different store. Because the `memory` store loses all state when the process exits, never use it in production.

You can define additional stores in `internal/config/workflow.go`, such as a database store targeting another connection or a custom store provided by a package:

```go
// internal/config/workflow.go
package config

import (
	"github.com/deonthomasgy/laravel-go/framework/config"
	"github.com/deonthomasgy/laravel-go/framework/workflow/database"
)

func WorkflowConfig(env *config.Env) config.Workflow {
	wf := config.WorkflowFromEnv(env)

	wf.AddStore("database", database.NewStore().Connection("workflows"))

	return wf
}
```

<a name="defining-workflows"></a>
## Defining workflows

Like a [job](queues.md#creating-jobs), a workflow is a struct implementing `Queueable` paired with a `workflow.Handle` implementation. Place each workflow in its own file under `src/workflows/`.

The struct's fields form the workflow's input. Laravel persists them when the run starts and provides a fresh deserialized copy to `handle` on each advance. Model fields serialize only their primary keys and reload on every advance, so they always reflect the latest database state rather than the state when the run began. Only branch on mutable model columns inside a recorded step, and prefer storing IDs rather than models when rows may change while a run sleeps.

`handle` takes `self` and `&Run`, along with any `Inject<T>` services or `Section<T>` config sections in any order. It returns `(T, error)`, where `T` is `()` or any serializable output type.

`workflow.Handle` accepts two options:

| Option | Description |
| --- | --- |
| `name = "users.onboard"` | Stable identifier persisted for runs. Defaults to the type's module path |
| `queue = "workflows"` | Default queue for the run's jobs when `workflow.OnQueue` is not set at start |

In-flight runs resolve their workflow implementation by name, so renaming or moving a struct without an explicit `name` orphans active runs. Assign a stable `name` before deploying a workflow to production.

A workflow may also define a `failed` method that runs once when the run fails permanently. It receives `error` along with any `Inject<T>` services or `Section<T>` config sections, returning `()` or `error`, and Laravel reports any error it returns. Because `failed` restores the workflow from its stored input, it does not run if a model field's row was deleted. Listen for [`RunFailed`](#events) to observe every failure:

```go
type Checkout struct {
	OrderID int64
}

func (w Checkout) Handle(ctx context.Context, run *workflow.Run, payments *Payments) error {
	_, err := run.Step(ctx, "charge card", func() (any, error) {
		return nil, payments.Charge(w.OrderID)
	})
	return err
}

func (w Checkout) Failed(ctx context.Context, err error, slack *Slack) {
	slack.Alert(fmt.Sprintf("checkout %d failed: %v", w.OrderID, err))
}
```

<a name="starting-runs"></a>
## Starting runs

`workflow.Handle` generates a `start` method analogous to a job's `dispatch`. Awaiting it persists the run, queues its first advance, and returns the `RunId`:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/httpx"
	"github.com/deonthomasgy/laravel-go/framework/workflow"
)

func Store(ctx context.Context, user User) (*httpx.Response, error) {
	_, err := workflow.Start(ctx, OnboardUser{UserID: user.ID})
	if err != nil {
		return nil, err
	}

	return httpx.Redirect("/dashboard"), nil
}
```

You can route the run's jobs to a specific queue connection or queue, or delay when it starts. The connection and queue chosen at start apply for the entire lifetime of the run:

```go
runID, err := workflow.Start(ctx, OnboardUser{UserID: user.ID},
	workflow.OnConnection("redis"),
	workflow.OnQueue("workflows"),
	workflow.Delay(1*time.Hour),
)
```

Starting a workflow inside `db.Transaction` waits until the transaction commits and is discarded on rollback, as [dispatching a job](queues.md#database-transactions) does. Laravel captures the current [context values](context.md), such as the active tenant, and restores them on every advance.

<a name="starting-a-run-once"></a>
### Starting a run once

Duplicate form submissions or repeated webhooks can trigger the same workflow twice. To prevent duplicate runs, pass a uniqueness key to `unique`. If an active run already holds that key, `start` returns the existing run instead of creating a new one:

```go
import (
	"log/slog"
	"github.com/deonthomasgy/laravel-go/framework/httpx"
	"github.com/deonthomasgy/laravel-go/framework/workflow"
)

func Submit(request *httpx.Request) *httpx.Response {
	expenseID := request.Params["expense_id"]

	started, err := workflow.Start(request.Context(), ApproveExpense{ExpenseID: expenseID},
		workflow.Unique(fmt.Sprintf("expenses.%s", expenseID)),
	)
	if err != nil {
		return httpx.JSONError(err, 500)
	}

	if started.Status == workflow.StartedExisting {
		slog.Info("the expense is already waiting for approval", "run_id", started.RunID)
	}

	return httpx.Redirect("/expenses")
}
```

A unique start returns `workflow.StartedNew` or `workflow.StartedExisting`. Call `started.id()` when you want the `RunId` without matching on the variant. A run releases its key once it completes, fails, or is cancelled, so resubmitting an expense after rejection starts a new run. Inside `db.Transaction`, `start` returns `workflow.StartedPending` and checks uniqueness on commit.

<a name="attributes"></a>
### Attributes

Attributes attach searchable metadata to a run, such as its tenant or current stage. You can filter by them with `workflow:list --attribute` and inspect them via `workflow:show` or `run.Attributes()`. Set initial attributes when starting a run:

```go
runID, err := workflow.Start(ctx, OnboardUser{UserID: user.ID},
	workflow.Attribute("tenant", "acme"),
	workflow.Attribute("plan", "pro"),
)
```

You can also update attributes as the workflow progresses so operators can see a run's current phase without inspecting individual steps. Later assignments overwrite earlier values for the same name:

```go
run.Step(ctx, "charge card", func() (any, error) {
	return nil, w.chargeCard()
})
run.SetAttribute("phase", "shipping")
```

Attributes are persisted whenever an advance ends by sleeping, waiting, completing, or failing. Replays re-apply them in the same order without extra writes.

Keep attribute values short and non-sensitive, since they remain stored for the lifetime of the run.

<a name="deleting-a-runs-data"></a>
### Deleting a run's data

Workflow runs retain their input, step outputs, and final output until `workflow:prune` removes them. For workflows that handle sensitive data such as bank details, chain `workflow.PurgeWhenFinished()` to wipe those payloads as soon as the run completes, fails, or is cancelled:

```go
runID, err := workflow.Start(ctx, VerifyBankAccount{AccountID: accountID},
	workflow.PurgeWhenFinished(),
)
```

The run still retains its ID, status, attributes, and step names and timestamps, so `workflow:list` and `workflow:show` continue to display it with `<data deleted>` in place of its input. `run.Purged()` returns `true` and `output()` returns `nil`, so persist any needed workflow output inside a step. A purged run that failed cannot be retried.

<a name="steps"></a>
## Steps

`run.step(name, work)` executes `work` once and persists its result under `name`. The work can be any future returning `(T, error)` where `T` is serializable, such as an asynchronous method on the workflow struct or an inline asynchronous block:

```go
receipt, err := run.Step(ctx, "charge card", func() (*Receipt, error) {
	return w.chargeCard(), nil
})

total, err := run.Step(ctx, "total the order", func() (float64, error) {
	order, err := Order.FindOrFail(w.OrderID)
	if err != nil {
		return 0, err
	}
	return order.Total(), nil
})
```

Pass the future without awaiting it. Laravel awaits `work` only if the step has not been recorded yet; on subsequent advances, it returns the stored result immediately.

Step names identify recorded results across replays, appear in `workflow:show`, and let tests stub individual steps. Every step name must be unique within a run, so include a distinguishing index or key when calling steps in a loop:

```go
for _, day := range []int{1, 3, 7} {
	run.Sleep(ctx, time.Duration(day)*24*time.Hour)
	run.Step(ctx, fmt.Sprintf("send reminder %d", day), func() (any, error) {
		return nil, w.sendReminder(day)
	})
}
```

<a name="retries-and-timeouts"></a>
### Retries and timeouts

By default, a failing step is retried up to three times with backoffs of 10 seconds and 1 minute. Panics count as failed attempts. You can customize a step's retry count, backoff schedule, and timeout:

```go
receipt, err := run.Step(ctx, "charge card", func() (*Receipt, error) {
	return w.chargeCard(), nil
},
	workflow.Tries(5),
	workflow.Backoff([]time.Duration{10*time.Second, 1*time.Minute, 10*time.Minute}),
	workflow.Timeout(30*time.Second),
)
```

The run suspends during each backoff delay so no worker is tied up waiting. When `backoff` is a list, the final duration repeats for any remaining retries.

Some external failures tell you when to retry, such as an API returning a `Retry-After` header. Return `workflow.RetryAfter(when, err)` to override the step's backoff with a specific span or timestamp. The retry still counts toward the step's `tries`:

```go
import (
	"errors"
	"time"
	"github.com/deonthomasgy/laravel-go/framework/http/client"
	"github.com/deonthomasgy/laravel-go/framework/workflow"
)

var ErrCrmBusy = errors.New("the CRM is busy")

func (w *Workflow) SyncContacts(ctx context.Context) error {
	resp, err := client.Post("https://crm.example.com/contacts/sync")
	if err != nil {
		return err
	}

	if resp.StatusCode() == 429 {
		seconds := 60
		if retryAfter := resp.Header("retry-after"); retryAfter != "" {
			fmt.Sscanf(retryAfter, "%d", &seconds)
		}
		return workflow.RetryAfter(time.Duration(seconds)*time.Second, ErrCrmBusy)
	}

	return nil
}
```

If a worker crashes after a step completes external work but before Laravel records its result, the step will run again, so design steps to be idempotent. Inside a step, `workflow.CurrentStep(ctx)` returns the active step handle whose `key()` combines the run ID and step name deterministically across retries. Pass `step.key()` as an idempotency key to payment gateways or external APIs to prevent duplicate side effects:

```go
func (w *Workflow) ChargeCard(ctx context.Context) error {
	step := workflow.CurrentStep(ctx)

	_, err := client.Post("https://payments.example.com/charges",
		client.Header("Idempotency-Key", step.Key()),
		client.JSON(map[string]any{"order_id": w.OrderID}),
	)
	return err
}
```

You can also inspect `step.attempt()` to see the 1-based attempt number, such as when adjusting behavior on the final retry.

<a name="permanent-step-failures"></a>
### Permanent step failures

To fail a step immediately without retrying, such as when a card is declined by the bank, wrap the error with `workflow.Fatal(err)`:

```go
func (w *Workflow) ChargeCard(ctx context.Context) (*Receipt, error) {
	receipt, err := w.Gateway.Charge(w.OrderID)
	if err != nil {
		return nil, workflow.Fatal(err)
	}
	return receipt, nil
}
```

When a step exhausts its retries or returns `fatal`, `run.Step(ctx, value)` resolves to a `workflow.StepFailed` error containing the step name and final error. Propagating it by returning the error fails the run. On every subsequent replay, the step returns that recorded error so error handling and branching behave identically across replays.

You can express compensating transactions in plain Go. For example, a travel booking workflow can cancel the flight if booking the hotel fails:

```go
flight, err := run.Step(ctx, "book flight", func() (*Flight, error) {
	return w.bookFlight(), nil
})

if _, err := run.Step(ctx, "book hotel", func() (any, error) {
	return nil, w.bookHotel()
}); err != nil {
	run.Step(ctx, "cancel flight", func() (any, error) {
		return nil, w.cancelFlight(flight)
	})
	return err
}
```

`"cancel flight"` is a normal workflow step, so Laravel retries and records it like `"book flight"` and `"book hotel"`.

<a name="parallel-steps"></a>
### Parallel steps

Use `workflow.TryJoin` to run multiple steps concurrently on the current worker. If one step fails permanently, `workflow.TryJoin` cancels the remaining steps and returns that error:

```go
import "github.com/deonthomasgy/laravel-go/framework/workflow"

results, err := workflow.TryJoin(ctx,
	run.Step(ctx, "count projects", func() (int, error) { return w.countProjects(), nil }),
	run.Step(ctx, "count teammates", func() (int, error) { return w.countTeammates(), nil }),
)
```

To fan work out across multiple queue workers and wait for all of it to finish, [claim](#early-resumes) the completion token when you start the workflow so a fast batch can't finish before `run.WaitFor` runs, dispatch a [job batch](queues.md#job-batches) whose `finally` callback calls [`workflow.Resume`](#waiting-and-resuming) with whether the batch succeeded, and pause the workflow with `run.WaitFor`:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/queue"
	"github.com/deonthomasgy/laravel-go/framework/workflow"
)

func BatchFinished(ctx context.Context, token string, batch *queue.Batch) error {
	return workflow.Resume(ctx, token, batch.FailedJobs() == 0)
}

func (w OnboardUser) Handle(ctx context.Context, run *workflow.Run) error {
	token := fmt.Sprintf("imports.%s.done", w.ImportID)

	_, err := run.Step(ctx, "dispatch batch", func() (any, error) {
		jobs := make([]queue.Job, len(w.Chunks))
		for i, rows := range w.Chunks {
			jobs[i] = ImportCsv{Rows: rows}
		}

		return nil, queue.Batch(jobs).Finally(BatchFinished, token).Dispatch()
	})
	if err != nil {
		return err
	}

	succeeded, err := workflow.WaitFor[bool](ctx, run, token)
	if err != nil {
		return err
	}

	if !succeeded {
		return errors.New("one or more import jobs failed")
	}

	run.Step(ctx, "mark import complete", func() (any, error) {
		return nil, w.markComplete()
	})

	return nil
}
```

<a name="rules-for-handle"></a>
## Rules for `handle`

Because `handle` replays from the top on every advance, it must follow deterministic control flow. Laravel enforces what it can and fails the run with a descriptive error if a rule is violated:

- **Perform all I/O inside steps.** A database query or HTTP call outside a step may return different results on replay. If `handle` awaits anything other than an operation on `&Run`, the run fails and reports the last step it passed.
- **Branch only on workflow inputs and recorded step, sleep, or wait results.** Read the current time and random values inside steps. `run.id()` and `run.StartedAt()` are deterministic across replays and safe to call anywhere.
- **Keep step names and wait tokens unique within a run.** Reusing a step name or wait token fails the run, as does reading from the same inbox token through two separate `Inbox` handles.
- **Avoid `select` and spawning tasks around steps.** A cancelled branch stops mid-step and restarts on the next advance. To expire a wait after a duration, chain `.timeout(..)` on `run.WaitFor` instead of combining it with `run.sleep` in `select`.

<a name="changing-a-workflow-with-runs-in-flight"></a>
### Changing a workflow with runs in flight

Because workflows can sleep or wait for days, you will often deploy changes to a workflow while existing runs are still in flight. When a sleeping run wakes up, Laravel runs your newly deployed `handle` method and matches each `run.step` call against the step names already recorded for that run. That makes adding or removing steps safe in most cases, while renaming steps or changing stored return types requires extra care:

| Change | Effect on in-flight runs |
| --- | --- |
| Add a step | Runs the new step once reached |
| Remove a step | Ignores the previously recorded result |
| Rename a step | Executes it again under the new name, so avoid renaming steps with side effects |
| Change a step's output type | Fails naming the step unless stored JSON still deserializes; use ``json:",omitempty"`` and ``json:"alias_name"`` |
| Rewrite the flow | Introduce a new workflow struct and retain the old one until existing runs finish |

<a name="sleeping"></a>
## Sleeping

Call `run.sleep` to suspend a run for a duration, or `run.SleepUntil` to wait until a specific `Timestamp` or `ZonedDateTime`. Sequential sleeps are numbered automatically, appearing in `workflow:show` as `sleep 1`, `sleep 2`, and so on, though you may label any sleep with `named`:

```go
run.Sleep(ctx, 3*24*time.Hour)

run.Sleep(ctx, 1*time.Hour, workflow.Named("trial grace period"))

run.SleepUntil(ctx, w.TrialEndsAt)
```

Because sleeps are implemented as delayed queue jobs, they require a queue connection that supports delays. SQS FIFO queues do not support delays, and the `sync` connection executes jobs immediately, pausing at the first sleep until a test or `workflow:recover` advances the run.

<a name="waiting-and-resuming"></a>
## Waiting and resuming

`workflow.WaitFor[T](ctx, run, token)` suspends the run until another part of your application delivers a value via `workflow.Resume(ctx, token, value)`. For example, this workflow pauses until a manager approves or rejects an expense:

```go
type Decision struct {
	Approved bool
	Reason   string
}

func (w ApproveExpense) Handle(ctx context.Context, run *workflow.Run) error {
	run.Step(ctx, "ask the manager", func() (any, error) {
		return nil, w.askManager()
	})

	decision, err := workflow.WaitFor[Decision](ctx, run, fmt.Sprintf("expenses.%d.decision", w.ExpenseID))
	if err != nil {
		return err
	}

	if decision.Approved {
		_, err = run.Step(ctx, "pay out", func() (any, error) { return nil, w.payOut() })
	} else {
		_, err = run.Step(ctx, "notify the employee", func() (any, error) { return nil, w.reject(decision.Reason) })
	}
	return err
}
```

When the run reaches `run.WaitFor`, it claims ownership of `expenses.42.decision` until the run completes, fails, or is cancelled. In this example, the approval email links to a route whose handler resumes the waiting run:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/httpx"
	"github.com/deonthomasgy/laravel-go/framework/workflow"
)

func Approve(request *httpx.Request) *httpx.Response {
	expenseID := request.Params["expense_id"]
	resumed, err := workflow.Resume(request.Context(), fmt.Sprintf("expenses.%s.decision", expenseID), Decision{Approved: true})
	if err != nil {
		return httpx.JSONError(err, 500)
	}

	if resumed == workflow.ResumedNotFound {
		return httpx.Redirect("/expenses").WithHeader("X-Status", "This expense was already decided.")
	}

	return httpx.Redirect("/expenses")
}
```

`workflow.Resume` returns `workflow.ResumedDelivered` when an active run owns the token and receives the value, or `workflow.ResumedNotFound` when no active run owns it (storing nothing, so a duplicate click on an already-decided expense won't accidentally resume a future run). Inside `db.Transaction`, `workflow.Resume` defers delivery until commit and returns `workflow.ResumedPending`.

A wait token is an identifier, not a secret. Anyone who can reach the route can resume the run, so protect it with an authorization [policy](authorization.md) (for example, checking that the signed-in user manages the expense) or a [signed URL](urls.md#signed-urls).

Because a per-record token like `expenses.42.decision` always routes to whichever run for that expense is currently active, an approval page left open in an old tab could still decide a newer run. If a page should only resume the specific run that rendered it, include `run.id()` in the token and pass that token in the form or link (or use a [resume URL](#resume-urls), which embeds the token for you):

```go
token := fmt.Sprintf("expenses.%d.decision.%s", w.ExpenseID, run.ID())
decision, err := workflow.WaitFor[Decision](ctx, run, token)
```

Only one active run may own a given token at a time; if a second run calls `run.WaitFor` on a token already owned by another active run, the second run fails with an error naming the owner. Include the record's ID in your tokens, and use a [unique start](#starting-a-run-once) when a record should only have one active run at a time.

Chaining `.timeout(span)` changes the wait's return type to `*T`, yielding `nil` if the duration elapses before a resume arrives:

```go
decision, err := workflow.WaitFor[Decision](ctx, run, fmt.Sprintf("expenses.%d.decision", w.ExpenseID),
	workflow.Timeout(3*24*time.Hour),
)
```

To inspect the waiting run before resuming it (for example, to check its attributes), call `workflow.WaitingFor(ctx, token)`. It returns a non-nil value for the run currently suspended on that token, or `nil` if no run is waiting (including a run that has [claimed](#early-resumes) the token but hasn't reached `run.WaitFor` yet):

```go
waiting, err := workflow.WaitingFor(ctx, fmt.Sprintf("expenses.%s.decision", expenseID))
if err != nil {
	return err
}

if waiting != nil {
	// Check waiting.Attributes() before resuming...
}
```

<a name="early-resumes"></a>
### Early resumes

Sometimes a resume arrives before the workflow reaches `run.WaitFor`. For example, a step might ask a payment gateway to charge a card, and the gateway's webhook might hit your application before the step finishes and the workflow advances to `run.WaitFor`. Because no run owns the token yet, `workflow.Resume` returns `workflow.ResumedNotFound`.

To buffer early resumes for a run, claim the token when you start it. The run owns the token immediately, and any values sent before it reaches `run.WaitFor` are queued and delivered in order:

```go
runID, err := workflow.Start(ctx, ChargeOrder{OrderID: orderID},
	workflow.Claim(fmt.Sprintf("orders.%d.charged", orderID)),
)
```

Starting the run fails if another active run already owns the token. You may chain `claim` for each token the run will wait on.

If you don't know the token at start time, return a non-2xx status from your webhook handler when `workflow.Resume` returns `workflow.ResumedNotFound` so the provider retries once the run is waiting. [Webhook URLs](#webhook-urls) do this automatically by responding with `404 Not Found`. In a custom route handler, match on the result:

```go
func Charged(request *httpx.Request) *httpx.Response {
	orderID := request.Params["order_id"]
	var charge Charge
	if err := request.BindJSON(&charge); err != nil {
		return httpx.JSONError(err, 400)
	}

	outcome, err := workflow.Resume(request.Context(), fmt.Sprintf("orders.%s.charged", orderID), charge)
	if err != nil {
		return httpx.JSONError(err, 500)
	}

	if outcome == workflow.ResumedNotFound {
		return httpx.Response{StatusCode: 404}
	}
	return httpx.Response{StatusCode: 202}
}
```

<a name="typed-tokens"></a>
### Typed tokens

With string tokens, the workflow and the handler that resumes it are decoupled, so nothing stops a handler from sending the wrong type and causing a deserialization failure at runtime. Define a helper returning `workflow.Token[T]` so both sides share the same token string and payload type at compile time:

```go
func DecisionToken(expenseID int64) workflow.Token[Decision] {
	return workflow.NewToken[Decision](fmt.Sprintf("expenses.%d.decision", expenseID))
}
```

The workflow can then wait without specifying a turbofish, and the handler is type-checked against `Decision`:

```go
// In the workflow...
decided, err := run.WaitFor(ctx, DecisionToken(w.ExpenseID))

// In the route's handler...
workflow.Resume(ctx, DecisionToken(expenseID), Decision{Approved: true})
```

Plain strings remain supported wherever a token is accepted. `Token<T>` serializes as its underlying string, so you can store one on models or workflow structs.

<a name="resume-urls"></a>
### Resume URLs

When a route exists solely to resume a workflow, like the `approve` handler above, Laravel can generate signed URLs for you in two styles.

`workflow.ResumeURL(token, value)` returns a `ResumeUrl` representing a signed link that embeds a fixed payload, such as an "Approve" button in an email. `ResumeUrl` implements `fmt.Stringer` and `json.Marshaler`, so you can call `.String()` or pass it directly into a mailable, template, or JSON payload:

```go
token := fmt.Sprintf("expenses.%d.decision", w.ExpenseID)

run.Step(ctx, "email the manager", func() (any, error) {
	approvalURL, _ := workflow.ResumeURL(token, Decision{Approved: true})

	return nil, mail.To(w.ManagerEmail).Send(ApproveExpenseMail{
		ApprovalURL: approvalURL.Expires(3*24*time.Hour).String(),
	})
})

decision, err := workflow.WaitFor[Decision](ctx, run, token)
```

<a name="webhook-urls"></a>
#### Webhook URLs

`workflow.WebhookURL(token)` generates a signed callback URL that an external service can POST JSON to in order to resume your workflow. For example, in the step below, we send an uploaded receipt's URL along with a signed callback URL to an external receipt scanning service, then pause the workflow until the scanner POSTs back the scanned total in cents:

```go
token := fmt.Sprintf("expenses.%d.scan", w.ExpenseID)

run.Step(ctx, "request receipt scan", func() (any, error) {
	callbackURL, _ := workflow.WebhookURL(token)

	return nil, client.Post("https://scanner.example.com/scans",
		client.JSON(map[string]any{
			"receipt_url": w.ReceiptURL,
			"callback_url": callbackURL.String(),
		}),
	)
})

scan, err := workflow.WaitFor[Scan](ctx, run, token)
```

Webhook requests whose body is not valid JSON receive a `400` response while the run keeps waiting. By default, the workflow decodes the body as `T` during its next advance, failing the run if the schema does not match.

<a name="customizing-the-resume-response"></a>
#### Customizing the response

By default, Laravel serves these URLs automatically and responds with `202 Accepted` (or `404 Not Found` when no active run owns the token). To return a custom view, JSON payload, or redirect instead, chain `respond` with one of your route handlers and its parameters, and accept `workflow.Resume[T]` as the handler's final parameter:

```go
func Decided(request *httpx.Request, resume workflow.Resume[Decision]) *httpx.Response {
	expenseID := request.Params["expense_id"]
	approved := resume.Value.Approved
	alreadyDecided := resume.Outcome == workflow.ResumedNotFound

	return httpx.HTML("expenses.decided", map[string]any{
		"expense_id":      expenseID,
		"approved":        approved,
		"already_decided": alreadyDecided,
	})
}
```

```go
approvalURL, _ := workflow.ResumeURL("expenses.42.decision", Decision{Approved: true})
url := approvalURL.Expires(3*24*time.Hour).Respond(Decided, 42)
```

Extracting `Resume<T>` verifies the signature, resumes the workflow before your handler runs, and provides the decoded payload. Invalid or expired signatures return `403` without invoking the handler. `resume.outcome` is `workflow.ResumedNotFound` if no unfinished run owns the token, such as when a user clicks the link again after the run has finished. Routes that do not extract `Resume<T>` fail to compile with `respond`. Route middleware runs beforehand, so attaching `Authenticate` ensures only signed-in users can resume the run.

Because the signature only proves that Laravel generated the URL and not who opened it, anyone with the link can trigger it, including automated email link scanners. For sensitive approvals, protect the route with `Authenticate` or link to a confirmation page that calls `workflow.Resume` on form submission.

<a name="inboxes"></a>
### Inboxes

`run.WaitFor` waits for a single value, whereas `run.InboxFor[T](ctx, token)` lets a workflow receive multiple messages over time. Each call to `next()` suspends the run until another message arrives on that token, delivering messages in arrival order.

For example, suppose a large expense requires sign-off from two different managers. The workflow below notifies the approvers and loops over incoming `Vote` messages, rejecting the expense immediately if anyone votes no, approving it once two distinct managers vote yes, or expiring if five days pass between votes:

```go
import (
	"context"
	"time"
	"github.com/deonthomasgy/laravel-go/framework/workflow"
)

type Vote struct {
	ApproverID int64
	Approve    bool
}

type Outcome string
const (
	Approved Outcome = "Approved"
	Rejected Outcome = "Rejected"
	Expired  Outcome = "Expired"
)

type ApproveLargeExpense struct {
	ExpenseID int64
}

func (w ApproveLargeExpense) Handle(ctx context.Context, run *workflow.Run) (Outcome, error) {
	inbox := run.InboxFor[Vote](ctx, fmt.Sprintf("expenses.%d.votes", w.ExpenseID))

	run.Step(ctx, "ask the approvers", func() (any, error) { return nil, w.askApprovers() })

	approvers := make(map[int64]struct{})
	for {
		vote, err := inbox.Next(ctx, workflow.Timeout(5*24*time.Hour))
		if err != nil {
			return Expired, nil
		}

		if !vote.Approve {
			return Rejected, nil
		}

		approvers[vote.ApproverID] = struct{}{}

		if len(approvers) == 2 {
			return Approved, nil
		}
	}
}
```

Each approver's vote is delivered via `workflow.Resume(ctx, fmt.Sprintf("expenses.%d.votes", expenseID), vote)` in a route handler. The loop exits when your code returns or breaks, or when `.timeout(span)` elapses and `next()` returns `nil`.

Once a read times out, Laravel records that timeout so execution continues normally with any steps after the loop, and replays exit the loop at the same point even if late messages arrive afterward. Because the timeout applies per read, calling `next()` again after a timeout continues listening and receives any messages that arrive later without skipping them.

You can also build [resume and webhook URLs](#resume-urls) for an inbox token. Because every request appends another message, clicking a link twice sends two votes, so deduplicate by approver ID as the `HashSet` above does rather than counting raw messages.

The first `next()` claims the token for the run, as `run.WaitFor` does, and the inbox then delivers every message sent to the token, including messages that arrive while the run is busy with a step. To keep messages sent before the first read, [claim the token at the start](#early-resumes). Because messages replay on every advance, a run may read from a single inbox at most 1,000 times before failing.

<a name="inspecting-and-cancelling-runs"></a>
## Inspecting and cancelling runs

`workflow.Find` loads a run by ID, returning its status, steps, and output or error. `RunInfo` implements `json.Marshaler`, so a handler can return it directly as JSON for a progress page:

```go
func Show(request *httpx.Request) (*httpx.Response, error) {
	runID := request.Params["run_id"]
	run, err := workflow.Find(request.Context(), runID)
	if err != nil || run == nil {
		return httpx.Response{StatusCode: 404}, nil
	}

	return httpx.JSON(run), nil
}
```

`RunInfo` provides `status()`, `steps()` with attempt counts and timing, `run.Output()`, `error()`, `attributes()`, and `workflow.WaitingFor()`. On a wait record, `run.TimedOut()` distinguishes timed-out waits from resumed ones.

Call `workflow.Cancel(ctx, runID)` to stop an active run and dispatch `RunCancelled`, matching the `workflow:cancel` command. Any currently executing step finishes, and no further steps start. You can optionally attach a reason that appears in `workflow:show`, `run.Error()`, and the `RunCancelled` event:

```go
workflow.Cancel(ctx, runID, workflow.WithReason("the customer closed their account"))
```

`RunId` is a UUID that binds and decodes directly as a `uuid` database column, so you can store it on a model to track or inspect a run later. Add a `table.UUID("onboarding_run_id").Nullable()` column in your migration, then add a `RunId` field to your model:

```go
type User struct {
	ID               int64
	OnboardingRunID *workflow.RunID
}

func Example(ctx context.Context, user *User) error {
	runID, err := workflow.Start(ctx, &OnboardUser{UserID: user.ID})
	if err != nil {
		return err
	}
	if err := user.Update(map[string]any{"onboarding_run_id": runID}); err != nil {
		return err
	}

	if user.OnboardingRunID != nil {
		_, _ = workflow.Find(ctx, *user.OnboardingRunID)
	}
	return nil
}
```

<a name="commands"></a>
### Commands

| Command | Description |
| --- | --- |
| `workflow:list` | Lists runs, newest first. Filter with `--status=failed`, `--name=users.onboard`, and `--attribute tenant=acme` |
| `workflow:show {id}` | Displays a run's input, status, attributes, output or error, and each step's attempts, timing, and errors |
| `workflow:retry {id}` | Resumes a failed run from the failing step while keeping earlier recorded steps intact and resetting the step's retries |
| `workflow:cancel {id}` | Cancels active runs. Pass `--reason="..."` to record why |
| `workflow:recover` | Requeues runs whose sleep, timeout, retry, or resume is due without a pending wake-up job |
| `workflow:prune` | Removes runs finished more than 24 hours ago, with their steps and resume values. Customize retention with `--hours=72` |

Pass `--json` to `workflow:list` or `workflow:show {id}` for single-line JSON output suitable for scripts and dashboards.

When invoked without IDs, `workflow:cancel` targets unfinished runs matching `--status`, `--name`, and `--attribute`, capped at `--limit` which defaults to 50. It prompts for confirmation unless you pass `--force`:

```shell
go run main.go workflow:cancel --attribute tenant=acme --reason="the tenant closed their account"
```

Because wake-ups are scheduled as delayed queue jobs, a worker crash between persisting a run and enqueueing its wake-up, or a cleared queue, can leave a run stranded. [Schedule](scheduling.md) `workflow:recover` and `workflow:prune` in `internal/console/mod.go` to recover stranded runs and keep your workflow tables clean:

```go
func Schedule(s *schedule.Schedule) {
	s.Command("workflow:recover").EveryFiveMinutes()
	s.Command("workflow:prune").Daily()
}
```

<a name="events"></a>
## Events

Laravel dispatches [events](events.md) from `github.com/deonthomasgy/laravel-go/framework/workflow/events`: `RunCompleted` when a workflow finishes, `RunFailed` after a permanent failure and its `failed` hook, and `RunCancelled` with its `reason` when a run is cancelled. Failed runs are also reported to your error handler. Any [context values](context.md) captured when the run started, such as the active tenant, are restored before your [listeners](events.md#defining-listeners) execute so log entries include them automatically:

```go
func LogFailedWorkflow(ctx context.Context, event workflow.RunFailed) {
	slog.Error("A workflow run failed", "run_id", event.RunID, "error", event.Error)
}
```

Each time a run advances, Laravel creates a [tracing](tracing.md) span named after the workflow, such as `workflow users.onboard`. Each step attempt creates a child span, such as `step charge card`, recording the run ID, step name, and attempt number. Both spans are marked failed on error, and starting or resuming a run continues the caller's trace so the triggering HTTP request and the workflow's execution appear in the same trace.

<a name="writing-a-store"></a>
## Writing a store

To persist workflow runs in another backend, such as DynamoDB, implement `workflow.Store`. Laravel handles replay orchestration, step retries, serialization, and job dispatching, so a custom store only handles persistence and atomic coordination. Four operations must be atomic: claiming a run lease with a fresh `Lease` token, assigning token ownership to a single active run, numbering values appended to a token owner's queue, and matching a wait against a pending resume. Each write during an advance (`record`, `wait`, `StopWaiting`, `SetAttributes`, `renew`, and `release`) receives that `Lease` and must reject the write without mutating state if the lease is no longer active. When no active run owns a token, `resume` must discard the value rather than storing it:

```go
package dynamodb

import (
	"context"
	"time"
	"github.com/deonthomasgy/laravel-go/framework/workflow"
)

type Store struct {
	table string
	// DynamoDB client...
}

func (s *Store) Create(ctx context.Context, run workflow.NewRun) (workflow.Created, error) {
	return workflow.CreatedSaved, nil
}

func (s *Store) Claim(ctx context.Context, id string, lease time.Duration) (workflow.Claim, error) {
	return workflow.ClaimEnded, nil
}

func (s *Store) Record(ctx context.Context, id string, lease *workflow.Lease, entry workflow.Entry) (bool, error) {
	return true, nil
}

func (s *Store) Wait(ctx context.Context, id string, lease *workflow.Lease, token string, number uint32) (workflow.Waited, error) {
	return workflow.WaitedWaiting, nil
}

func (s *Store) StopWaiting(ctx context.Context, id string, lease *workflow.Lease, token string) (bool, error) {
	return true, nil
}

func (s *Store) Resume(ctx context.Context, token string, value string) (workflow.Delivery, error) {
	return workflow.DeliveryNotFound, nil
}

func (s *Store) Waiting(ctx context.Context, token string) (*string, error) {
	return nil, nil
}

func (s *Store) SetAttributes(ctx context.Context, id string, lease *workflow.Lease, attrs map[string]string) (bool, error) {
	return true, nil
}

func (s *Store) Renew(ctx context.Context, id string, lease *workflow.Lease, d time.Duration) (bool, error) {
	return true, nil
}

func (s *Store) Release(ctx context.Context, id string, lease *workflow.Lease, outcome workflow.Outcome, now time.Time) (bool, error) {
	return true, nil
}

func (s *Store) Find(ctx context.Context, id string) (*workflow.RunRecord, error) {
	return nil, nil
}

func (s *Store) Entries(ctx context.Context, id string) ([]workflow.Entry, error) {
	return nil, nil
}

func (s *Store) List(ctx context.Context, filter workflow.Filter) ([]workflow.RunRecord, error) {
	return nil, nil
}

func (s *Store) Cancel(ctx context.Context, id string, reason *string, now time.Time) (bool, error) {
	return false, nil
}

func (s *Store) Retry(ctx context.Context, id string, now time.Time) (bool, error) {
	return false, nil
}

func (s *Store) Overdue(ctx context.Context, now time.Time) ([]workflow.RunRecord, error) {
	return nil, nil
}

func (s *Store) Prune(ctx context.Context, before time.Time) (uint64, error) {
	return 0, nil
}
```

Register the store driver by name in `internal/app.go` or a package service provider:

```go
func (p DynamoWorkflowServiceProvider) Register(app *foundation.Application) {
	app.Workflow().Extend("dynamodb", func(app *foundation.Application, config map[string]any) (workflow.Store, error) {
		table := config["table"].(string)
		return Connect(table)
	})
}
```

Then configure a store using that driver and select it with `WORKFLOW_STORE=dynamodb`:

```go
// internal/config/workflow.go
func WorkflowConfig(env *config.Env) config.Workflow {
	wf := config.WorkflowFromEnv(env)

	wf.AddStore("dynamodb", config.Store("dynamodb", map[string]any{
		"table": "workflows",
	}))

	return wf
}
```

<a name="testing"></a>
## Testing

In tests, Laravel uses the `memory` workflow store and the `sync` queue connection by default, so workflow tests require neither database tables nor a running worker.

<a name="faking-starts"></a>
### Faking starts

When testing a route handler that only needs to verify a workflow was started, call `workflow.Fake()` to record starts without saving or executing them:

```go
func TestRegisteringStartsOnboarding(t *testing.T, app *foundation.Application) {
	wf := workflow.Fake()

	app.Post("/register").JSON(map[string]string{"email": "taylor@laravel.com"}).
		AssertRedirect()

	wf.AssertStarted(OnboardUser{})
	wf.AssertStartedWhere(OnboardUser{}, func(w OnboardUser) bool {
		return w.UserID == 1
	})
}
```

The fake also provides `wf.AssertStartedTimes(T{}, count)` and `wf.AssertNothingStarted()`, remaining active until its handle is dropped.

<a name="running-a-workflow-in-a-test"></a>
### Running a workflow in a test

`app.workflow(..)` starts a run and advances it until it completes or suspends. You can then move the clock with `app.travel` and call `run.advance()` to simulate a worker waking the run:

```go
func TestOnboardingSendsTips(t *testing.T, app *foundation.Application) {
	mail := mail.Fake()
	user := UserFactory.Create()

	run := app.Workflow(OnboardUser{UserID: user.ID})

	mail.AssertSent(Welcome{})
	run.AssertSleeping()

	app.Travel(3 * 24 * time.Hour)
	run.Advance()

	mail.AssertSent(GettingStartedTips{})
	run.AssertCompleted()
}
```

Additional assertions on the returned run include `run.AssertCompleted()`, `run.AssertCompletedWith(value)`, `run.AssertFailed()`, `run.AssertFailedWith(message)`, `run.AssertRetrying(name)`, `run.AssertStepRan(name)`, `run.AssertStepNotRan(name)`, and `run.AssertStepTries(name, count)`.

Because steps are named, you can stub a step's output directly in a test without faking the underlying service:

```go
run := app.Workflow(Checkout{OrderID: 1}).
	WithStep("charge card", Receipt{ID: "re_1"})
```

Stubbed steps record as completed with zero attempts, so `run.AssertStepTries("charge card", 0)` verifies the stub was used.

<a name="testing-waits-and-resumes"></a>
### Testing waits and resumes

When a workflow pauses at `run.WaitFor` or `run.InboxFor`, assert the wait token with `run.AssertWaitingFor(token)`, then call `run.resume(token, value)` to deliver a payload and advance the run immediately. Both methods accept either a plain string or a [typed `Token<T>`](#typed-tokens):

```go
func TestApprovedExpensesArePaidOut(t *testing.T, app *foundation.Application) {
	token := DecisionToken(42)
	run := app.Workflow(ApproveExpense{ExpenseID: 42})

	run.AssertWaitingFor(token)

	run.Resume(token, Decision{Approved: true}).
		AssertStepRan("pay out").
		AssertCompleted()
}
```

For [inboxes](#inboxes), call `run.resume` once for each incoming message in order:

```go
token := "expenses.42.votes"
run := app.Workflow(ApproveLargeExpense{ExpenseID: 42})
	run.AssertWaitingFor(token)

run.Resume(token, Vote{ApproverID: 1, Approve: true}).
	AssertWaitingFor(token)

run.Resume(token, Vote{ApproverID: 2, Approve: true}).
	AssertCompletedWith(Approved)
```

To test an [early resume](#early-resumes) arriving before the run reaches `run.WaitFor`, claim the token when starting the test run:

```go
run := app.Workflow(ChargeOrder{OrderID: 42}).
	Claim("orders.42.charged")
```

To test a wait's `.timeout(..)` branch, travel past the timeout and call `run.advance()` without resuming:

```go
run := app.Workflow(ApproveExpense{ExpenseID: 42})
app.Travel(4 * 24 * time.Hour)
run.Advance().AssertCompleted()
```
