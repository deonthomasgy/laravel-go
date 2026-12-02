# Configuration

Laravel Go loads core configuration from environment variables and an optional `.env` file.

## Environment variables

| Variable | Default | Description |
| --- | --- | --- |
| `APP_NAME` | `Laravel Go` | Application name |
| `APP_ENV` | `production` | Application environment |
| `APP_DEBUG` | `false` | Enables debug behavior |
| `APP_ADDR` | `127.0.0.1:8000` | HTTP listen address |

Values already present in the process environment take precedence over `.env`. This makes it possible to inject configuration through a deployment platform without modifying the application's files.

## The `.env` file

A generated application contains this file:

```ini
APP_NAME="Laravel Go"
APP_ENV=local
APP_DEBUG=true
APP_ADDR=127.0.0.1:8000
```

The CLI creates `.env` from `.env.example` when generating an application. The `.env` file is ignored by Git because it may contain secrets.

## Loading configuration

Applications normally load configuration automatically through `foundation.New`:

```go
app := foundation.New(configure)
```

The framework package can also be used directly:

```go
configuration, err := config.Load(".")
```

## Production configuration

Set the environment explicitly in production:

```ini
APP_ENV=production
APP_DEBUG=false
```

Do not enable debug output for a public deployment.
