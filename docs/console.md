> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Console

- [Introduction](#introduction)
- [Writing commands](#writing-commands)
    - [Arguments and options](#arguments-and-options)
    - [Exit status](#exit-status)
    - [Command structs](#command-structs)
- [Registering commands](#registering-commands)
- [Writing output](#writing-output)
    - [Styled text](#styled-text)
    - [Quiet and verbose output](#quiet-and-verbose-output)
- [Prompting for input](#prompting-for-input)
    - [Validating answers](#validating-answers)
    - [Menus](#menus)
    - [Autocomplete and multiline answers](#autocomplete-and-multiline-answers)
    - [Running unattended](#running-unattended)
- [Showing progress](#showing-progress)
    - [Processing collections](#processing-collections)
    - [Running work with a spinner](#running-work-with-a-spinner)
- [Handling signals](#handling-signals)
    - [Long-running commands](#long-running-commands)
- [Background work](#background-work)
- [Testing commands](#testing-commands)

<a name="introduction"></a>
## Introduction

Not every task in your application begins with an HTTP request. You may need to import a CSV file nightly, prune stale drafts, or repair data in production. Console commands handle these tasks directly from your application's binary, with full access to your configuration, services, and models.

Running your application binary with no command starts the HTTP server. Passing a command name executes that command instead. While you develop, run commands through the [Laravel CLI](installation.md#installing-the-laravel-cli), which compiles your application and then runs the command you name. It shows the compiler's output only when the build fails:

```shell
laravel serve                # serve the application
laravel route:list           # run a command
laravel list                 # list every command
laravel help route:list      # show a command's help
```

In production, you run the binary you built with the same arguments, such as `./app migrate --force`.

Every command boots your application and executes inside an [application context](context.md), so `config`, `resolve`, URL helpers, and your [log channels](logging.md) work as they do in HTTP handlers. Because there is no incoming HTTP request, session and request helpers are not available.

<a name="writing-commands"></a>
## Writing commands

Beyond the built-in commands, you can write your own. New applications place each command in its own file under `src/console/`. Define a command by annotating an asynchronous function with `Command` and its name. Its parameters define the command's input, parsed into typed values by [flag](https://pkg.go.dev/flag/latest/flag/_derive/). For example, this command publishes a draft post:

```go
import (
    "context"
    "fmt"

    "github.com/deonthomasgy/laravel-go/framework/console"
    "github.com/deonthomasgy/laravel-go/framework/database/orm"
    "github.com/deonthomasgy/laravel-go/app/models"
)

// PublishPost publishes a draft post.
type PublishPost struct {
    ID    int64 `arg:"id" help:"The ID of the post to publish."`
    Force bool  `flag:"force" help:"Publish the post again if it's already published."`
}

func (c *PublishPost) Handle(ctx context.Context, console *console.Console) error {
    post, err := models.Post().FindOrFail(ctx, c.ID)
    if err != nil {
        return err
    }

    if post.PublishedAt != nil && !c.Force {
        console.Info(fmt.Sprintf("Post `%d` is already published.", c.ID))

        return nil
    }

    post.PublishedAt = orm.Now()
    if err := post.Save(ctx); err != nil {
        return err
    }

    console.Success(fmt.Sprintf("Post `%d` published.", c.ID))

    return nil
}
```

The function's doc comment becomes the description shown in `list` and `--help`, and each argument's doc comment documents that argument. Laravel [discovers command functions](#registering-commands) automatically, so you can run the command immediately:

```shell
laravel posts:publish 42 --force
laravel posts:publish --help
```

In addition to CLI arguments, a command may accept `*console.Console` for output and prompts, [services](container.md) via `Inject<T>`, [config sections](configuration.md#your-own-config-sections) via `Section<T>`, and `&Application`, in any order. These injected parameters are excluded from command-line parsing. For example, the included `inspire` command takes `Inject<Inspiring>` to retrieve its quotes.

<a name="arguments-and-options"></a>
### Arguments and options

A plain parameter like `id` above defines a positional argument. ``flag:"value"`` supports any of flag's [argument attributes](https://pkg.go.dev/flag/latest/flag/_derive/#arg-attributes), including `long` for named options, `short` for single-letter flags, and `default:""` for default values. This version of `posts:publish` accepts multiple IDs and a `--min-votes` option:

```go
import (
    "context"

    "github.com/deonthomasgy/laravel-go/framework/console"
)

// PublishPosts publishes draft posts.
type PublishPosts struct {
    IDs      []int64 `arg:"ids" required:"true" help:"The IDs of the posts to publish."`
    Force    bool    `flag:"force,f" help:"Publish posts that are already published again."`
    MinVotes int64   `flag:"min-votes" default:"0" placeholder:"VOTES" help:"Publish only the posts with at least this many votes."`
}

func (c *PublishPosts) Handle(ctx context.Context, console *console.Console) error {
    // ...

    return nil
}
```

Clap converts snake-case parameter names into kebab-case flags:

```shell
laravel posts:publish 3 7 12 -f --min-votes=10
```

Each parameter's Go type determines how flag parses it:

| Type | Command-line behavior |
| --- | --- |
| `i64`, `string`, `string`, and other parsed types | Required value. |
| `*T` | Optional value. |
| `bool` with ``flag:"value"`` | Boolean switch, such as `--force`. |
| `[]T` | Repeated value, such as `--tag go --tag laravel`. |
| Enum implementing `console.ValueEnum` with `enum:""` | One of the enum's variants, listed in `--help`. |
| Struct implementing `console.Args` with `embed` | Shared group of options reused across commands. |

Command-level attributes, such as aliases, follow the command name. Any of flag's [command attributes](https://pkg.go.dev/flag/latest/flag/_derive/#command-attributes) are supported:

```go
type PublishPost struct {
    // ...
}

func (c *PublishPost) Signature() string {
    return "posts:publish"
}

func (c *PublishPost) Aliases() []string {
    return []string{"publish"}
}
```

To implementation flag traits, import `flag` from `github.com/deonthomasgy/laravel-go/framework/console` rather than adding a separate `flag` dependency to your `go.mod`.

<a name="exit-status"></a>
### Exit status

A command returning `()` or `Ok(())` exits with status `0`. To return a specific exit code, return `u8` or `(int, error)`. For example, this command exits with status `1` if the post is already published:

```go
import (
    "context"
    "fmt"

    "github.com/deonthomasgy/laravel-go/framework/console"
    "github.com/deonthomasgy/laravel-go/framework/database/orm"
    "github.com/deonthomasgy/laravel-go/app/models"
)

// PublishPost publishes a draft post.
type PublishPost struct {
    ID int64 `arg:"id"`
}

func (c *PublishPost) Handle(ctx context.Context, console *console.Console) (int, error) {
    post, err := models.Post().FindOrFail(ctx, c.ID)
    if err != nil {
        return 1, err
    }

    if post.PublishedAt != nil {
        console.Error(fmt.Sprintf("Post `%d` is already published.", c.ID))

        return 1, nil
    }

    post.PublishedAt = orm.Now()
    if err := post.Save(ctx); err != nil {
        return 1, err
    }

    return 0, nil
}
```

If a command returns `Err` or panics, Laravel prints the error to stderr, reports it through your [error handler](errors.md#reporting-errors), and exits with status `1`. In the example above, `FindOrFail` returns an error when the post does not exist, so propagating it by returning the error handles missing records cleanly.

<a name="command-structs"></a>
### Command structs

If you prefer organizing a command's input in a struct, implementation `console.Parser` on the struct and place `console.Register` on the method set containing its `handle` method. The struct's fields define the CLI arguments, and `handle` accepts the same injected parameters as a command function:

```go
import (
    "context"
    "fmt"

    "github.com/deonthomasgy/laravel-go/framework/console"
    "github.com/deonthomasgy/laravel-go/framework/database/orm"
    "github.com/deonthomasgy/laravel-go/app/models"
)

// PublishPost publishes a draft post.
type PublishPost struct {
    ID int64 `arg:"id" help:"The ID of the post to publish."`
}

func (c *PublishPost) Handle(ctx context.Context, console *console.Console) error {
    post, err := models.Post().FindOrFail(ctx, c.ID)
    if err != nil {
        return err
    }

    post.PublishedAt = orm.Now()
    if err := post.Save(ctx); err != nil {
        return err
    }

    console.Success(fmt.Sprintf("Post `%d` published.", c.ID))

    return nil
}
```

Unlike command functions, command structs must be [registered explicitly](#registering-commands).

<a name="registering-commands"></a>
## Registering commands

Laravel automatically discovers and registers every `Command` function in your application's `app` package, regardless of which module it lives in, as long as the module is declared with `mod`.

Register [command structs](#command-structs) in `app/app.go` using `commands.add`:

```go
foundation.Configure().
    WithCommands(func(commands *console.Kernel, config *config.Config) {
        commands.Add(&PublishPost{})
    })
```

Registering a command with the same name replaces the previous definition, allowing your application to override package or framework commands. Packages register their commands through their [service provider](packages.md#commands).

To run console commands on a recurring schedule, configure them in the [task scheduler](scheduling.md).

<a name="writing-output"></a>
## Writing output

Commands write status messages and primary output to separate streams so piped output stays clean. Status messages go to stderr with colored markers:

```go
console.Info("Importing users...")
console.Warn("Skipping a duplicate.")
console.Error("Could not read users.csv.")
console.Step("Installing dependencies...")
console.Success("Imported.")
```

Primary output goes to stdout. Use `line` to print a plain line and `NewLine` to print a blank line:

```go
console.Line("Import complete.")
console.NewLine()
console.Line("Next steps...")
```

`table` also writes to stdout and wraps cells to fit the terminal width. Pass a header array and rows of matching length:

```go
import "context"

func Example(ctx context.Context) any {
users, err := models.User.All(ctx)
if err != nil {
	return err
}

var rows [][]string
for _, user := range users {
	rows = append(rows, []string{user.Name, user.Email})
}

c.Table([]string{"Name", "Email"}, rows)

return nil
}
```

To display a titled message block on stderr, such as post-install instructions, use `note`:

```go
console.Note("Next steps", "Review your configuration, then run the import.")
```

<a name="styled-text"></a>
### Styled text

To style parts of a line, use `markup`. Tags accept `fg`, `bg`, and `options` separated by semicolons, and `</>` closes the tag:

```go
import "github.com/deonthomasgy/laravel-go/framework/console"

console.Markup(
    "<fg=black;bg=cyan> Notice </> <fg=emerald-400;options=bold>Ready</>",
)

name, _ := console.Ask("What is your name?").Run(ctx)

console.Markup(fmt.Sprintf(
    "<fg=sky-400>Hello, %s.</>",
    console.EscapeMarkup(name),
))
```

Colors accept ANSI names such as `red`, [Tailwind CSS colors](https://tailwindcss.com/docs/colors) such as `emerald-400`, or hex codes such as `#ff8800`. Always wrap untrusted or user-supplied text with `EscapeMarkup` so `<` characters are not parsed as tags.

<a name="quiet-and-verbose-output"></a>
### Quiet and verbose output

Every command supports the global `--quiet` (`-q`) and `--verbose` (`-v`) flags. Repeat `-v` up to three times to increase detail:

```shell
laravel users:import -v
laravel users:import -vvv
laravel users:import --quiet
```

Write verbosity-gated messages using `verbose`, `VeryVerbose`, and `debug`. Each line prints only when the user passes that verbosity level or higher:

```go
console.Info("Importing users...")
console.Verbose("Reading users.csv")
console.VeryVerbose("Checking each user record")
console.Debug("Using the CSV importer")
```

| Flag | Output shown |
| --- | --- |
| `-q`, `--quiet` | `console.error` and command failures only. |
| None | Standard messages, output, and progress displays. |
| `-v` | Adds `verbose` lines. |
| `-vv` | Adds `VeryVerbose` lines. |
| `-vvv` | Adds `debug` lines. |

When computing diagnostic output is expensive, check the verbosity level before doing the work:

```go
if console.IsVerbose() {
    count, _ := models.User().Query().Count(ctx)

    console.Verbose(fmt.Sprintf("%d users before the import", count))
}
```

Use `IsVeryVerbose`, `IsDebug`, and `IsQuiet` to check the other levels.

<a name="prompting-for-input"></a>
## Prompting for input

When a command needs interactive input from the person running it, such as the name and email of a new user, use `ask` for text, `password` for hidden input, and `confirm` for yes-or-no questions:

```go
import (
    "context"

    "github.com/deonthomasgy/laravel-go/framework/console"
    "github.com/deonthomasgy/laravel-go/app/models"
)

// CreateUser creates a user.
type CreateUser struct{}

func (c *CreateUser) Handle(ctx context.Context, console *console.Console) error {
    name, _ := console.Ask("What is the user's name?").Required(true).Run(ctx)
    email, _ := console.Ask("What is their email address?").Required(true).Run(ctx)
    password, _ := console.Password("Choose a password").Required(true).Run(ctx)

    if !console.Confirm("Create the user?").Default(true).Run(ctx) {
        return nil
    }

    user := models.User{
        Name:     name,
        Email:    email,
        Password: password,
    }

    if err := user.Create(ctx); err != nil {
        return err
    }

    console.Success("User created.")

    return nil
}
```

`ask` and `password` return a `string`, while `confirm` returns a `bool`. You may provide a `default` that the user can accept by pressing Enter:

```go
queue, _ := console.Ask("Which queue?").Default("default").Run(ctx)
```

If the user presses Ctrl+C during a prompt, Laravel returns `console.ErrCancelled`. Propagating it by returning the error exits the command with status `130` without reporting an error.

<a name="validating-answers"></a>
### Validating answers

Passing `.required(true)` rejects empty answers. For custom validation rules, attach a `validate` closure that returns an error message when the input is invalid:

```go
email, _ := console.Ask("What is their email address?").
    Placeholder("you@example.com").
    Required(true).
    Validate(func(val string) error {
        if !strings.Contains(val, "@") {
            return errors.New("Enter an email address.")
        }
        return nil
    }).
    Run(ctx)

password, _ := console.Password("Choose a password").
    Required(true).
    Validate(func(val string) error {
        if len(val) < 8 {
            return errors.New("Use at least eight characters.")
        }
        return nil
    }).
    Run(ctx)
```

In an interactive terminal, validation errors re-prompt the user until they provide a valid answer. Because `validate` is synchronous, load any data it needs (such as existing emails) before displaying the prompt. `placeholder` renders dimmed hint text in an empty input without setting a default value.

<a name="menus"></a>
### Menus

Use `choice` to present a single-select menu navigated with arrow keys, and `multiselect` to allow toggling multiple options with the space bar. When given string options, `choice` returns a `string` and `multiselect` returns a `[]string`:

```go
queue, _ := console.Choice("Which queue?", []string{"default", "high"}).
    Default("default").
    Run(ctx)

roles, _ := console.Multiselect("Which roles?", []string{"admin", "editor", "viewer"}).
    Default([]string{"editor"}).
    Run(ctx)
```

Defaults match an option's value rather than its index. Chain `.searchable()` on either menu to let users filter options by typing, and `.required(true)` on `multiselect` to require at least one selection.

When you want an option's display label to differ from its returned value, pass `Choice` items. Each `Choice` can also include a hint and preserves your value's Go type, such as an enum:

```go
import "github.com/deonthomasgy/laravel-go/framework/console"

type Environment string

const (
	Production Environment = "production"
	Staging    Environment = "staging"
)

func Example(ctx context.Context, c *console.Console) error {
	env, err := c.Choice(ctx, "Which environment?", []console.Choice{
		console.NewChoice(Production, "Production").Hint("Live customer traffic"),
		console.NewChoice(Staging, "Staging").Hint("Testing environment"),
	}).
		Default(Staging).
		Do()
	return err
}
```

Defaults, validation callbacks, and scripted test answers all operate on the underlying choice values rather than their display labels.

<a name="autocomplete-and-multiline-answers"></a>
### Autocomplete and multiline answers

`ask` can suggest completions as the user types, using either a static list or a closure that receives the current input:

```go
language, err := c.Ask(ctx, "Which language?").
	Autocomplete([]string{"Go", "TypeScript", "Python"}).
	Do()

emails, _ := models.User.Query().Pluck(ctx, "email")

email, err := c.Ask(ctx, "Which user?").
	Choices(emails).
	Do()
if err != nil {
	return err
}

c.Info("Selected " + language + " for " + email)
```

Autocomplete suggestions do not restrict what the user may enter, so add `.validate(..)` if the input must match a known option. Keep autocomplete closures fast since they run on every keystroke.

For longer responses, chain `.multiline()`. Pressing Enter inserts a newline; pressing **Escape** previews the text and **Enter** submits it:

```go
description, _ := console.Ask("Describe your project").Multiline().Run(ctx)
```

<a name="running-unattended"></a>
### Running unattended

When a deploy script or cron job runs your command, nobody is present to answer interactive prompts. Pass `--no-interaction` (`-n`) to automatically answer every prompt with its default value. Laravel also enters non-interactive mode automatically when stdin is not attached to a terminal. Every prompt (including confirmations) must define a `.default(..)` in non-interactive mode, or the command fails with `console.ErrNonInteractive`.

Because `--quiet` does not disable prompts on its own, pass both flags for fully unattended runs:

```shell
laravel user:create --quiet --no-interaction
```

<a name="showing-progress"></a>
## Showing progress

When a command processes thousands of records, displaying a progress bar shows how far along the work is. Use a progress bar when you know the total number of items, or a spinner when the total is unknown. For example, this command deletes unpublished drafts while advancing a progress bar:

```go
import (
    "context"

    "github.com/deonthomasgy/laravel-go/framework/console"
    "github.com/deonthomasgy/laravel-go/app/models"
)

// PruneDrafts deletes every unpublished draft.
type PruneDrafts struct{}

func (c *PruneDrafts) Handle(ctx context.Context, console *console.Console) error {
    drafts, err := models.Post().Query().
        WhereNull("published_at").
        Get(ctx)
    if err != nil {
        return err
    }

    progress := console.Progress(uint64(len(drafts)), "Deleting drafts...")

    for _, draft := range drafts {
        draft.Delete(ctx)
        progress.Advance(1)
    }

    progress.Finish("Drafts deleted.")

    return nil
}
```

A spinner follows the same lifecycle without a total count:

```go
spinner := console.Spinner("Loading users...")

users, _ := models.User().All(ctx)

spinner.Finish("Users loaded.")
```

Call `message` to update the display's label and `hint` to render dimmed text underneath it. End any progress bar or spinner with `finish`, `cancel`, or `fail`. These methods only update the visual display; return an exit code or error from your command to control its exit status.

Because a progress display holds a mutable borrow of `Console` until finished, complete any interactive prompts before starting one.

<a name="processing-collections"></a>
### Processing collections

`ProgressEach` iterates over a collection, runs an asynchronous closure for each item, and advances the progress bar automatically, returning the collected outputs in order. Here is `posts:prune` written with `ProgressEach`:

```go
drafts, _ := models.Post().Query().
    WhereNull("published_at").
    Get(ctx)

console.ProgressEach(ctx, "Deleting drafts", drafts, func(ctx context.Context, draft *models.Post, progress *console.ProgressTask) error {
    progress.Message(fmt.Sprintf("Deleting %s", draft.Title))

    return draft.Delete(ctx)
})
```

The collection must have a known length (such as a `[]T`, array, or range). If any iteration returns an error, `ProgressEach` stops immediately and returns that error.

<a name="running-work-with-a-spinner"></a>
### Running work with a spinner

Use `spin` to show a spinner while an asynchronous closure executes and return its output:

```go
users, _ := console.Spin(ctx, "Loading users...", func(ctx context.Context) ([]*models.User, error) {
    return models.User().All(ctx)
})
```

If the closure returns an error, the spinner marks itself as failed and `spin` propagates the error.

To render multiple progress bars and spinners together under a shared heading, use `ProgressGroup`.

<a name="handling-signals"></a>
## Handling signals

The operating system sends your command a signal when someone presses Ctrl+C or when a process manager sends `SIGTERM`. By default, the command terminates immediately. To finish the current unit of work before exiting, call `console.TrapShutdown` and check `IsRequested` at a safe checkpoint. For example, this command deletes drafts in pages and stops after finishing the current page:

```go
import (
    "context"

    "github.com/deonthomasgy/laravel-go/framework/console"
    "github.com/deonthomasgy/laravel-go/app/models"
)

// PruneDrafts deletes every unpublished draft.
type PruneDrafts struct{}

func (c *PruneDrafts) Handle(ctx context.Context, console *console.Console) (int, error) {
    shutdown := console.TrapShutdown()

    pages := models.Post().Query().
        WhereNull("published_at").
        ChunkById(ctx, 100)

    for pages.Next() {
        drafts := pages.Items()
        for _, draft := range drafts {
            draft.Delete(ctx)
        }

        if shutdown.IsRequested() {
            console.Info("Stopped. Run the command again to delete the rest.")

            return 130, nil
        }
    }

    return 0, nil
}
```

`TrapShutdown` traps Ctrl+C (`console.SignalInterrupt`) on all platforms and `SIGTERM` (`console.SignalTerminate`) on Unix. Trapping a signal does not exit the command or change its exit status. Returning `Ok(130)` when interrupted follows the standard shell convention for Ctrl+C so calling scripts know the work did not finish.

The `Shutdown` handle returned by `TrapShutdown` is `Clone` and provides `wait`, so you can race an asynchronous operation against shutdown using `select`:

```go
import "github.com/deonthomasgy/laravel-go/framework/foundation"

select {
case err := <-syncFeeds():
    if err != nil {
        return err
    }
case <-shutdown.Wait():
    console.Info("Shutting down...")
}
```

To handle other signals, such as `console.SignalHangup` to reload configuration on Unix, register a callback with `console.trap`. Signal callbacks execute on the command's task while it awaits, so keep them brief and handle cleanup in your main loop:

```go
import "context"

import (

	"sync/atomic"
	"os/signal"
	"syscall"
	"github.com/deonthomasgy/laravel-go/framework/console"
)
func Example(ctx context.Context) any {
var reload atomic.Bool

c.Trap(syscall.SIGHUP, func(s console.Signal) {
	reload.Store(true)
})

return nil
}
```

`console.SignalInterrupt` handles Ctrl+C on all platforms. On Unix, you may also trap `Terminate`, `Hangup`, `Quit`, `User1`, and `User2`.

<a name="long-running-commands"></a>
### Long-running commands

Commands such as `serve`, `queue:work`, or a custom feed poller run indefinitely until stopped. By default, Laravel wraps each command in a `command` [span](logging.md#command-context) for its entire lifetime. On a command that never exits, that span stays open forever and groups all work into a single unfinished [trace](tracing.md). Add `LongRunning` to the attribute so the command runs without an enclosing span:

```go
import (
    "context"
    "time"
    "github.com/deonthomasgy/laravel-go/framework/console"
)

// WatchFeeds fetches new posts from every feed until stopped.
type WatchFeeds struct{}

func (c *WatchFeeds) Handle(ctx context.Context) error {
    for {
        feeds.Refresh(ctx)

        time.Sleep(5 * time.Minute)
    }
}
```

For a [command struct](#command-structs), write `console.Register("command", console.LongRunning())` on the method set.

If a long-running command keeps state in memory that needs periodic upkeep, such as counters you flush to the database, you may enable your application's [ticks](tasks.md#ticks) for that command by adding `WithTicks` (for example, `console.Register("feeds:watch", console.LongRunning(), console.WithTicks())`). Inside those ticks, the process host is `console.HostCommand("feeds:watch")`, and any tick defined with `RunOnShutdown` runs one final time when the command exits.

<a name="background-work"></a>
## Background work

Console commands and [scheduled callbacks](scheduling.md) can start [background work](tasks.md#managed-background-work) with `foundation.Background` or `event.DispatchBackground`, like HTTP handlers do. When the command returns, Laravel waits for in-flight background work to finish before exiting. For example, this command announces a post to a webhook in the background:

```go
import (
    "context"
    "fmt"
    "github.com/deonthomasgy/laravel-go/framework/console"
    "github.com/deonthomasgy/laravel-go/framework/http/client"
    "github.com/deonthomasgy/laravel-go/framework/foundation"
    "github.com/deonthomasgy/laravel-go/app/models"
)

// AnnouncePost announces a published post to the newsletter service.
type AnnouncePost struct {
    ID int64 `arg:"id"`
}

func (c *AnnouncePost) Handle(ctx context.Context, console *console.Console) error {
    post, err := models.Post().FindOrFail(ctx, c.ID)
    if err != nil {
        return err
    }
    title := post.Title

    foundation.Background(ctx, func(ctx context.Context) error {
        return client.Post("https://example.com/webhooks/announcements").
            JSON(map[string]any{ "post_id": post.ID, "title": post.Title }).
            EnsureSuccessful(ctx)
    })

    console.Success(fmt.Sprintf("Announcing `%s`.", title))

    return nil
}
```

Laravel waits up to `foundation.ServerShutdownTimeout` (20 seconds by default), and Ctrl+C or `SIGTERM` cuts the wait short. Background task failures are sent to your [error handler](errors.md#reporting-errors) without changing the command's exit status.

<a name="testing-commands"></a>
## Testing commands

To test a command, pass the command string (the part after `laravel`) to `app.command`:

```go
import (
    "testing"
    "github.com/deonthomasgy/laravel-go/framework/foundation"
    "github.com/deonthomasgy/laravel-go/app/models"
)

func TestItPublishesAPost(t *testing.T) {
    app := foundation.New(t)

    user := models.User{
        Name: "Taylor",
        Email: "taylor@laravel.com",
        Password: "password",
    }.Create(ctx)

    post := models.Post{
        Title: "My first post",
        UserID: user.ID,
    }.Create(ctx)

    app.Command(fmt.Sprintf("posts:publish %d", post.ID)).
        AssertSuccessful().
        AssertErrorOutputContains("published.")
}
```

The command executes in the test's process, and the returned assertion helper captures stdout and stderr separately. `line` and `table` output go to stdout (`AssertOutputContains`), while status messages, notes, and progress go to stderr (`AssertErrorOutputContains`). Use `AssertOutputMissing`, `AssertErrorOutputMissing`, and `AssertNoOutput` to check absent output, and `AssertExitCode` or `AssertFailed` to verify exit codes.

`app.command` splits the string using shell-like quoting without invoking a shell. To pass exact argument strings directly, use `app.CommandArgs("posts:publish", "42", "--force")`.

To test interactive prompts, script the answers in the order the command asks them before awaiting:

```go
func TestItCreatesAUser(t *testing.T) {
    app := foundation.New(t)

    app.Command("user:create").
        ExpectsQuestion("What is the user's name?", "Taylor").
        ExpectsQuestion("What is their email address?", "taylor@laravel.com").
        ExpectsPassword("Choose a password", "secret-password").
        ExpectsConfirmation("Create the user?", true).
        AssertSuccessful()
}
```

Use `ExpectsChoice` and `ExpectsMultiselect` for menus, passing the underlying choice values such as `EnvironmentStaging`. Once you script any answer, you must script every prompt the command asks; the test fails on an unused expectation, an unexpected prompt, or an answer rejected by validation. Without scripted answers, each prompt uses its default.

To test signal traps, send a simulated signal with `SendsSignal`:

```go
import "github.com/deonthomasgy/laravel-go/framework/console"

app.Command("posts:prune").
    SendsSignal(console.SignalInterrupt).
    AssertSuccessful()
```

Tests do not wait for a command's [background work](#background-work).

> [!WARNING]
> Commands execute their real side effects in tests. For example, running `key:generate` without `--show` modifies `.env` in your working directory. `serve` cannot run inside a test; test your routes with [HTTP tests](testing.md#making-requests) instead.
