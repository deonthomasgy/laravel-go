> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Processes

- [Introduction](#introduction)
- [Running processes](#running-processes)
    - [Failed processes](#failed-processes)
    - [Shell commands](#shell-commands)
- [Process options](#process-options)
    - [Working directory](#working-directory)
    - [Timeouts](#timeouts)
    - [Environment variables](#environment-variables)
    - [Input](#input)
- [Reading output while a process runs](#process-output)
- [Starting processes](#starting-processes)
    - [Reading output as it arrives](#reading-output-as-it-arrives)
    - [Waiting for output](#waiting-for-output)
    - [Signals and stopping](#signals-and-stopping)
- [Concurrent processes](#concurrent-processes)
- [Testing](#testing)
    - [Faking results](#faking-results)
    - [Faking failures](#faking-failures)
    - [Preventing stray processes](#preventing-stray-processes)
    - [Available assertions](#available-assertions)

<a name="introduction"></a>
## Introduction

Laravel's `process` module provides an expressive API for invoking external processes (such as `ffmpeg` or `git`) from your application. It captures stdout, stderr, and exit codes, enforces timeouts, terminates child processes if the calling request is cancelled, and lets you fake external commands in tests so your suite never depends on installed binaries.

<a name="running-processes"></a>
## Running processes

Use `process.Run` to execute a command and wait for it to finish. Pass arguments as an array so each item is passed directly to the program without invoking a shell:

```go
import "github.com/deonthomasgy/laravel-go/framework/process"

func Show(ctx context.Context) (string, error) {
    result, err := process.Run(ctx, []string{"git", "log", "-1", "--format=%h %s"})
    if err != nil {
        return "", err
    }

    return result.Output(), nil
}
```

Inspect the returned `ProcessResult` with these methods:

```go
result.Command()       // "git log -1 '--format=%h %s'"
result.Successful()    // exited with code 0
result.Failed()        // exited with another code, or was killed
result.ExitCode()      // 0 (int), or -1 when killed
result.Output()        // standard output, as text
result.ErrorOutput()   // standard error, as text
result.SeeInOutput("Merge")
result.SeeInErrorOutput("warning")
```

For programs that output binary data such as images, read raw bytes with `Output()` and `ErrorOutput()`.

<a name="failed-processes"></a>
### Failed processes

A non-zero exit code returns `Ok(result)` rather than an error. Some commands use non-zero exit codes during normal operation, such as `grep` returning `1` when no lines match. When a non-zero exit code should be treated as a failure, chain `EnsureSuccessful()` to convert it into a `ProcessFailed` error:

```go
import "github.com/deonthomasgy/laravel-go/framework/process"

result, err := process.Run(ctx, []string{"git", "pull"})
if err != nil {
    return err
}
if err := result.EnsureSuccessful(); err != nil {
    return err
}
```

`ProcessFailed` includes the command, exit code, and trailing output in its message so failures are clear in logs. Returning it from a handler produces a `500` response; inspect it directly with `errors.Is(err, process.ErrFailed)`.

`run` itself returns an error when the binary cannot be started (such as an `error` with `os.ErrNotExist` when the program is not installed) or when the process [times out](#timeouts) (`ProcessTimedOut`). You can inspect the returned `error` with `errors.As` to handle specific failures:

```go
import "context"

import (

    "errors"
    "os"
    "github.com/deonthomasgy/laravel-go/framework/process"
    "log/slog"
)
func Example(ctx context.Context) any {
result, err := process.Run("ffmpeg", "-i", "clip.mp4", "thumb.jpg")
if err == nil {
    return result.EnsureSuccessful()
}

var timedOut *process.TimedOutError
if errors.As(err, &timedOut) {
    slog.Warn("thumbnail generation timed out", "output", timedOut.Result().Output())

    return nil
}

if errors.Is(err, os.ErrNotExist) {
    slog.Error("ffmpeg is not installed")

    return nil
}

return err

return nil
}
```

<a name="shell-commands"></a>
### Shell commands

When you need shell features such as pipes, redirects, or globs, use `process.Shell` (`sh -c` on Unix, `cmd /C` on Windows):

```go
import "github.com/deonthomasgy/laravel-go/framework/process"

result, err := process.Shell("cat storage/logs/*.log | grep -c ERROR").Run(ctx)
```

> [!WARNING]
> Never interpolate untrusted input into a shell command. `process.Shell(fmt.Sprintf("convert %s thumbnail.png", name))` allows command injection. Pass user input as separate arguments to `process.New` instead, where it is never interpreted by a shell.

<a name="process-options"></a>
## Process options

Construct a `Process` builder to customize working directory, timeouts, environment variables, or standard input before calling `run`:

```go
import (
    "time"
    "github.com/deonthomasgy/laravel-go/framework/process"
)

result, err := process.New([]string{"bash", "import.sh"}).
    Path("scripts").
    Timeout(2 * time.Minute).
    Env("IMPORT_PATH", "storage/imports").
    Run(ctx)
```

<a name="working-directory"></a>
### Working directory

By default, processes run in your application's [base path](configuration.md#the-base-path). Call `path` to run the process in a different working directory. For example, passing `"frontend"` runs the process inside the `frontend` directory of your application's base path. You may also pass an absolute path to run the process in a directory outside your application:

```go
import "github.com/deonthomasgy/laravel-go/framework/process"

result, err := process.New([]string{"npm", "run", "build"}).
    Path("frontend").
    Run(ctx)

result, err = process.New([]string{"git", "status"}).
    Path("/tmp/builds").
    Run(ctx)
```

<a name="timeouts"></a>
### Timeouts

By default, Laravel terminates processes after 60 seconds and returns `ProcessTimedOut`. Adjust this limit with `timeout`, disable it with `forever()`, or set `IdleTimeout` to stop a process that produces no output for a given duration:

```go
import (
    "time"
    "github.com/deonthomasgy/laravel-go/framework/process"
)

process.New([]string{"bash", "import.sh"}).
    Timeout(10 * time.Minute).
    IdleTimeout(30 * time.Second).
    Run(ctx)
```

On `ProcessTimedOut`, `error.result()` exposes the output captured before termination and `errors.Is(err, process.ErrIdleTimeout)` tells you whether the idle timeout triggered.

<a name="environment-variables"></a>
### Environment variables

Processes inherit your application's environment, including variables loaded from `.env`. Use `env` or `envs` to set variables, and `RemoveEnv` to strip an inherited variable from the child process. Any variable passed to `env` or `envs` overwrites an existing or inherited variable with the same name:

```go
import "github.com/deonthomasgy/laravel-go/framework/process"

process.New([]string{"bash", "import.sh"}).
    Env("IMPORT_PATH", "storage/imports").
    Envs(map[string]string{"BATCH_SIZE": "500", "DRY_RUN": "1"}).
    RemoveEnv("AWS_SECRET_ACCESS_KEY").
    Run(ctx)
```

When invoking untrusted programs, prevent secrets like `"APP_KEY"` from leaking by calling `WithoutInheritingEnv()` and passing only the variables the program needs (typically including `PATH`):

```go
process.New([]string{"node", "render.js"}).
    WithoutInheritingEnv().
    Env("NODE_ENV", "production").
    Env("PATH", "/usr/local/bin:/usr/bin:/bin").
    Run(ctx)
```

<a name="input"></a>
### Input

Pass standard input to a process with `input`, which writes the bytes and closes stdin. Without `input`, stdin is immediately closed so programs never hang waiting for input:

```go
import "github.com/deonthomasgy/laravel-go/framework/process"

result, err := process.New([]string{"wc", "-l"}).
    Input("Taylor\nAbigail\n").
    Run(ctx)
```

<a name="process-output"></a>
## Reading output while a process runs

For long-running builds or imports (such as inside a [console command](console.md)), pass a callback to `OnOutput` to receive stdout and stderr chunks as they arrive:

```go
import (
    "fmt"
    "github.com/deonthomasgy/laravel-go/framework/process"
)

process.New([]string{"npm", "run", "build"}).
    OnOutput(func(output process.Output) {
        if output.IsStdout() {
            fmt.Print(output.Text())
        } else {
            fmt.Fprint(os.Stderr, output.Text())
        }
    }).
    Run(ctx)
```

Each chunk contains whatever bytes the OS delivered at once and may span partial or multiple lines; buffer and split on newlines yourself if you need line-by-line processing.

If a process writes large volumes of output that you do not want buffered in memory, chain `.quietly()`. `OnOutput` still receives every chunk while the final `ProcessResult` omits buffered output:

```go
import (
    "fmt"
    "github.com/deonthomasgy/laravel-go/framework/process"
)

process.New([]string{"pg_dump", "production"}).
    Quietly().
    OnOutput(func(output process.Output) {
        fmt.Print(output.Text())
    }).
    Run(ctx)
```

<a name="starting-processes"></a>
## Starting processes

To launch a process asynchronously while performing other work, call `start()` to obtain a `RunningProcess` handle, then await `wait()` when you need its `ProcessResult`:

```go
import "github.com/deonthomasgy/laravel-go/framework/process"

importProc, err := process.New([]string{"bash", "import.sh"}).Forever().Start()

// Perform other work while the import runs...

result, err := importProc.Wait(ctx)
if err == nil {
    err = result.EnsureSuccessful()
}
```

Call `id()` to inspect the OS process ID and `running()` to check whether the process is still active.

<a name="reading-output-as-it-arrives"></a>
### Reading output as it arrives

Call `chunks()` on a `RunningProcess` to consume its output as an asynchronous stream so you can `await` operations on each chunk as it arrives:

```go
import "github.com/deonthomasgy/laravel-go/framework/process"

importProc, err := process.New([]string{"bash", "import.sh"}).Forever().Start()
chunks := importProc.Chunks(ctx)

for output := range chunks {
    // Handle output.Text() or output.Bytes()...
}

result, err := importProc.Wait(ctx)
```

`chunks()` may only be called once per process. To react to cancellation or other events while streaming, poll the stream inside [`select`](tasks.md#concurrent-operations).

<a name="waiting-for-output"></a>
### Waiting for output

For background daemons or servers that keep running after startup, use `WaitUntil` to read output chunks until a predicate matches. It returns `true` when matched, or `false` if the process exited first:

```go
import (
    "strings"
    "github.com/deonthomasgy/laravel-go/framework/process"
)

server, err := process.New([]string{"node", "bootstrap/ssr/app.js"}).
    Forever().
    Start()

if !server.WaitUntil(ctx, func(output process.Output) bool {
    return strings.Contains(output.Text(), "Listening")
}) {
    result, _ := server.Wait(ctx)
    result.EnsureSuccessful()
}
```

Keep the match pattern short, since longer strings may be split across two output chunks.

<a name="signals-and-stopping"></a>
### Signals and stopping

Stop a running process gracefully with `Stop(timeout)`. On Unix, Laravel sends `syscall.SIGTERM` and force-kills the process if it has not exited when the grace period elapses; on Windows, it terminates the process immediately. Like `wait`, `stop` returns a `ProcessResult`:

```go
import (
    "time"
    "github.com/deonthomasgy/laravel-go/framework/process"
)

server, err := process.New([]string{"node", "bootstrap/ssr/app.js"}).
    Forever().
    Start()

// ...

result, err := server.Stop(10 * time.Second)
```

On Unix, send any [`Signal`](console.md#handling-signals) with `signal`:

```go
import "syscall"

server.Signal(syscall.SIGUSR2)
```

Dropping a `RunningProcess` or cancelling an in-flight `run`, `wait`, or `stop` future (for example, when an HTTP client disconnects) automatically terminates the child process and, on Unix, its spawned process group.

<a name="concurrent-processes"></a>
## Concurrent processes

Run multiple processes concurrently with [`concurrency.TryJoin`](tasks.md#concurrent-operations). If any process fails to start or times out, `TryJoin` returns that error and terminates the others:

```go
import (
    "fmt"
    "github.com/deonthomasgy/laravel-go/framework/process"
    "github.com/deonthomasgy/laravel-go/framework/concurrency"
)

results, err := concurrency.TryJoin(ctx, []func(context.Context) (*process.Result, error){
    func(c context.Context) (*process.Result, error) { return process.Run(c, []string{"bash", "import-users.sh"}) },
    func(c context.Context) (*process.Result, error) { return process.Run(c, []string{"bash", "import-posts.sh"}) },
})

fmt.Println(results[0].Output())
```

<a name="testing"></a>
## Testing

Call `process.Fake()` in your tests to record external commands without executing them. By default, every faked process succeeds with empty output:

```go
import (
    "testing"
    "github.com/deonthomasgy/laravel-go/framework/process"
    "github.com/deonthomasgy/laravel-go/framework/foundation"
)

func TestImportingRunsTheScript(t *testing.T, app foundation.Application) {
    processes := process.Fake()

    app.Post("/imports").AssertStatus(200)

    processes.AssertRan("bash import.sh")
}
```

Keep the returned fake handle alive while exercising your application; dropping it restores real process execution.

<a name="faking-results"></a>
### Faking results

Use `.with(pattern, result)` to fake commands matching a wildcard pattern (`*` matches any text) in registration order. Pass a string, a `process.Result()`, a `process.Sequence`, or a closure receiving `*Invocation`:

```go
import (
    "fmt"
    "strings"
    "github.com/deonthomasgy/laravel-go/framework/process"
)

processes := process.Fake().
    With("git rev-parse *", "a1b2c3\n").
    With("bash import.sh", process.Result().
        Output("Importing...\n").
        ErrorOutput("No such file\n").
        ExitCode(1)).
    With("ls *", process.Sequence([]string{"first\n", "second\n"})).
    With("wc -l", func(inv process.Invocation) *process.Result {
        input := inv.Input()
        lines := strings.Count(input, "\n")
        return process.Result().Output(fmt.Sprintf("%d\n", lines))
    })
```

Once a `process.Sequence` runs out of results, any additional matching command returns an error. When your code streams output with `OnOutput` or `chunks`, Laravel delivers faked output one line at a time.

<a name="faking-failures"></a>
### Faking failures

Simulate timeouts with `TimedOut()`, which fails with `ProcessTimedOut`, or startup failures with `FailedToStart(err)`, which fails with an `error`:

```go
import (
    "os"
    "github.com/deonthomasgy/laravel-go/framework/process"
)

processes := process.Fake().
    With("ffmpeg *", process.Result().Output("frame=120\n").TimedOut()).
    With("convert *", process.Result().FailedToStart(os.ErrNotExist)).
    With("rsync *", process.Sequence([]any{
        process.Result().TimedOut(),
        process.Result(),
    }))
```

Pairing a failure with a success in `process.Sequence` lets you test retry logic.

<a name="preventing-stray-processes"></a>
### Preventing stray processes

Call `PreventStrayProcesses` to fail any command that does not match an explicit `.with(..)` pattern:

```go
import "github.com/deonthomasgy/laravel-go/framework/process"

processes := process.Fake().
    With("git *", "").
    PreventStrayProcesses()
```

<a name="available-assertions"></a>
### Available assertions

While a process fake is active, Laravel records every command your application invokes so you can verify which processes ran, how many times they ran, and in what order. You can chain assertions directly on the handle returned by `process.Fake()`, passing either a command pattern or a closure for custom checks:

```go
import (
    "time"
    "github.com/deonthomasgy/laravel-go/framework/process"
)

processes := process.Fake()

// Exercise your application...

processes.
    AssertRan("git pull").
    AssertRanTimes("git pull", 1).
    AssertNotRan("git push").
    AssertRanInOrder([]string{"git pull", "bash import.sh"}).
    AssertRanWhere(func(p process.Invocation) bool {
        return p.Command() == "bash import.sh" &&
               p.Timeout() == 5 * time.Minute
    })

processes.AssertNothingRan()
```

`Invocation` exposes `command`, `program`, `arguments`, `path`, `timeout`, `env`, and `input`. Because command strings quote arguments containing spaces, such as `convert 'my photo.png' thumbnail.png`, compare `program()` and `arguments()` directly when checking exact argument lists:

```go
processes.AssertRanWhere(func(p process.Invocation) bool {
    return p.Program() == "convert" &&
           reflect.DeepEqual(p.Arguments(), []string{"my photo.png", "thumbnail.png"})
})
```
