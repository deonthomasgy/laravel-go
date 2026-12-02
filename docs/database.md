> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Database

- [Introduction](#introduction)
- [Configuration](#configuration)
    - [Drivers](#drivers)
    - [SQLite](#sqlite)
    - [Defining more connections](#defining-more-connections)
    - [Time precision](#time-precision)
    - [Driver options](#typed-options-and-session-policy)
- [Running queries](#raw-queries)
    - [Running a select query](#running-a-select-query)
    - [Running insert, update, and delete statements](#running-insert-update-and-delete-statements)
    - [Binding values](#captured-bindings)
    - [Mapping rows to structs](#mapping-rows-to-structs)
    - [Returning inserted IDs and rows](#typed-and-bulk-returning-writes)
    - [JSON columns](#json-collections-and-identifiers)
    - [Enums, UUIDs, and IP addresses](#enums-and-ip-addresses)
    - [Dates and timestamps](#dates-and-timestamps)
    - [Decimals](#decimals)
    - [Streaming results](#scalars-streaming-and-multiple-results)
    - [Handling errors](#metadata-errors-and-escaping)
- [Transactions](#transactions)
    - [Handling deadlocks](#retrying-concurrency-failures)
    - [After-commit work](#after-commit-work-from-business-logic)
    - [Managing a transaction yourself](#managing-a-transaction-yourself)
- [Using multiple connections](#driver-neutral-connections)
    - [Scoped default connections](#scoped-default-connections)
    - [Adding connections at runtime](#laziness-and-dynamic-connections)
- [Read and write connections](#read-and-write-connections)
    - [Preventing stale reads across requests](#preventing-stale-database-reads)
- [Listening for queries](#query-diagnostics)
- [Native database/sql access](#native-sqlx-access)
- [Testing](#testing)

<a name="introduction"></a>
## Introduction

Almost every modern web application interacts with a database. Built on [database/sql](https://github.com/launchbadge/sqlx), Laravel provides first-party support for PostgreSQL, MySQL, MariaDB, and SQLite, whether you are working with raw SQL via `database.Query`, the fluent [query builder](queries.md), or [models](models.md).

Most of your application's queries will go through models and the query builder. This guide walks through configuring your database connections, working with transactions and read replicas, and writing raw SQL when a query is clearest in SQL itself. To create and modify tables, see [migrations](migrations.md).

<a name="configuration"></a>
## Configuration

Database settings live in `config/database.go`. New applications define a single `postgres` connection by default. Configure the default connection name with `DB_CONNECTION` and its connection string with `DATABASE_URL`:

```ini
DB_CONNECTION=postgres
DATABASE_URL=postgres://postgres@127.0.0.1/laravel
```

Laravel selects the driver from the URL scheme: `postgres://`, `mysql://`, `mariadb://`, or `sqlite:`. Although MySQL and MariaDB share a wire protocol, their SQL syntax differs in places, so use `mariadb://` for MariaDB servers so the query builder generates MariaDB-compatible SQL.

<a name="drivers"></a>
### Drivers

Each database driver is enabled via a Go feature on `laravel-go` so your application only compiles the drivers it uses. New applications enable `database-postgres` in `go.mod`. To switch drivers or add another database engine, update the feature list in `go.mod`:

```toml
require github.com/deonthomasgy/laravel-go v0.1.0
```

| Feature | Databases |
| --- | --- |
| `database-postgres` | PostgreSQL |
| `database-mysql` | MySQL and MariaDB |
| `database-sqlite` | SQLite |

Without a driver feature, the `github.com/deonthomasgy/laravel-go/framework/database` module doesn't exist, and the database session, cache, and queue drivers can't run.

<a name="sqlite"></a>
### SQLite

SQLite keeps the entire database in a single file with no separate server to run, making it convenient for local development and small applications. To use it instead of PostgreSQL, replace `database-postgres` with `database-sqlite` in `go.mod`, then configure your `.env` file:

```ini
DB_CONNECTION=sqlite
DATABASE_URL=sqlite://storage/app/database.sqlite?mode=rwc
```

The path is relative to your application's root directory. `mode=rwc` creates the file on first use, provided the parent directory already exists.

You may also set SQLite's [`journal_mode`](https://www.sqlite.org/pragma.html#pragma_journal_mode), [`synchronous`](https://www.sqlite.org/pragma.html#pragma_synchronous), and `busy_timeout` (in milliseconds) in the URL. Options you leave out keep their defaults. For example, the `wal` journal mode lets reads continue while another connection writes:

```ini
DATABASE_URL=sqlite://storage/app/database.sqlite?mode=rwc&journal_mode=wal&synchronous=normal
```

<a name="defining-more-connections"></a>
### Defining more connections

When your application talks to more than one database, such as a separate reporting database, register additional named connections in `config/database.go`. Start from `database.ConfigFromEnv(env)` so your default connection continues to read `DB_CONNECTION`, `DATABASE_URL`, `DB_MAX_CONNECTIONS`, `DB_TIME_PRECISION`, and the [read and write](#read-and-write-connections) variables from the environment:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/config"
    "github.com/deonthomasgy/laravel-go/framework/database"
)

func RegisterDatabase(env *config.Config) database.Config {
    dbConfig := database.ConfigFromEnv(env)

    dbConfig.AddConnection(
        "reporting",
        database.NewConnectionConfig(env.Get("REPORTING_DATABASE_URL")).
            MaxConnections(20),
    )

    return dbConfig
}
```

By default, each connection maintains a pool of up to 10 open connections. Under heavy concurrency, you can raise the default connection's pool size with `DB_MAX_CONNECTIONS`, keeping the combined total across all application instances below your database server's connection limit:

```ini
DB_MAX_CONNECTIONS=20
```

For additional connections, chain `MaxConnections` on `ConnectionConfig`, as shown on `reporting` above. Queries wait up to 30 seconds to acquire a connection from the pool before returning an error. To adjust pool timeouts, call `AcquireTimeout`, `IdleTimeout`, or `MaxLifetime` on `ConnectionConfig`, such as `.AcquireTimeout(5 * time.Second)`.

Laravel opens connection pools lazily on the first query, so an unreachable database does not prevent your application from booting unless your own boot hooks query it.

To run a query on a named connection, see [Using multiple connections](#driver-neutral-connections).

<a name="time-precision"></a>
### Time precision

By default, each database connection stores timestamps, date-times, and times with microsecond precision (6 fractional digits of seconds), matching the maximum precision supported by PostgreSQL and MySQL. Before sending a time value to the database, Laravel truncates it to the connection's precision rather than letting the database round it, and the [schema builder's](schema.md#column-types) time columns use the same precision by default. That way, a row written at `time.Now()` is never rounded forward into the future, so a query for records up to `time.Now()` always finds it.

To store whole seconds instead, or any other precision from `0` to `6`, set `DB_TIME_PRECISION` in your `.env` file:

```ini
DB_TIME_PRECISION=0
```

For additional connections, chain `TimePrecision` on `ConnectionConfig` in `config/database.go`:

```go
dbConfig.AddConnection(
    "legacy",
    database.NewConnectionConfig("mysql://app@10.0.0.5/legacy").TimePrecision(0),
)
```

When customizing a column with `.precision(n)` in a migration, give it at least the connection's precision. A column with less precision than its connection causes the database to round incoming values instead of truncating them, while a column with higher precision still only receives values truncated to the connection's precision.

> [!NOTE]
> If you change `DB_TIME_PRECISION` in an application that has already run migrations, write a new migration to update your existing time columns with `.precision(n).change()`.

<a name="typed-options-and-session-policy"></a>
### Driver options

For TLS, Unix sockets, or other settings that don't fit in a URL, build the connection in `config/database.go` from database/sql's options for your driver. `initialize` runs SQL each time the pool opens a new connection:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/config"
    "github.com/deonthomasgy/laravel-go/framework/database"
    "github.com/deonthomasgy/laravel-go/framework/database/postgres"
)

func RegisterDatabase(env *config.Config) database.Config {
    dbConfig := database.ConfigFromEnv(env)

    pgConfig := database.PostgresConfig(
        postgres.NewOptions().
            Host("db.internal").
            Username("app").
            Database("app").
            SSLMode(postgres.SSLRequire),
    ).Initialize("SET search_path TO app, public")

    dbConfig.AddConnection("postgres", pgConfig)

    return dbConfig
}
```

`database.MysqlConfig`, `database.MariadbConfig`, and `database.SqliteConfig` accept the same builder options. When replacing the default connection with driver options, chain `MaxConnections` or `TimePrecision` directly on the `ConnectionConfig` if you need a custom pool size or time precision.

<a name="raw-queries"></a>
## Running queries

Once your connection is configured, you may run queries with the `database.Query` macro. Write your SQL as usual, and wrap any Go variable in braces. The macro binds each one as a query parameter, so a variable can never inject SQL. This handler finds a user by the ID in the URL, and responds with a `404` when there's no such user:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/database"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "strconv"
)

func Show(request *httpx.Request) *httpx.Response {
    id, _ := strconv.ParseInt(request.Params["id"], 10, 64)

    user, err := database.Query("SELECT id, name FROM users WHERE id = ?", id).
        SelectOne(request.Context())
    if err != nil {
        return httpx.JSONError(404, "User not found")
    }

    name := user.GetString("name")
    return httpx.Text(name)
}
```

The macro runs the query on your default connection. It doesn't check the SQL against your schema when you compile, so a misspelled column is an error when the query runs, not a compile error.

<a name="running-a-select-query"></a>
### Running a select query

`select` returns every matching row, and `SelectOne` returns the first, if there is one. Read a row's columns with `GetJSON`, by name or by zero-based position:

```go
import "github.com/deonthomasgy/laravel-go/framework/database"

active := true

users, err := database.Query("SELECT id, name FROM users WHERE active = ?", active).
    Select(ctx)
if err != nil {
    return err
}

for _, user := range users {
    name := user.GetString("name")
}
```

Most of the time you'll want rows as structs instead, as [Mapping rows to structs](#mapping-rows-to-structs) shows. When a query returns a single value, such as a count, `scalar` returns it directly. It returns `nil` when there's no row:

```go
import "context"

func Example(ctx context.Context) any {
var count int64
_ = database.Query("SELECT COUNT(*) FROM users").Scalar(ctx, &count)

return nil
}
```

When calling a stored procedure that returns multiple result sets, use `SelectResultSets` to collect each set in order and read its `rows`:

```go
accountID := 42

sets, err := database.Query("CALL account_summary(?)", accountID).
    SelectResultSets(ctx)
if err != nil {
    return err
}

for _, row := range sets[0].Rows {
    balance := row.GetInt64("balance")
}

for _, row := range sets[1].Rows {
    invoiceID := row.GetInt64("id")
}
```

<a name="running-insert-update-and-delete-statements"></a>
### Running insert, update, and delete statements

Use the `insert`, `update`, and `delete` methods to execute write statements against the database. Both `update` and `delete` return the number of rows affected by the query:

```go
import "github.com/deonthomasgy/laravel-go/framework/database"

name, email := "Taylor", "taylor@example.com"

database.Query("INSERT INTO users (name, email) VALUES (?, ?)", name, email).
    Insert(ctx)

updated, err := database.Query("UPDATE users SET votes = 100 WHERE name = ?", name).
    Update(ctx)

deleted, err := database.Query("DELETE FROM users WHERE votes < 10").
    Delete(ctx)
```

To get the new row's ID back, see [Returning inserted IDs and rows](#typed-and-bulk-returning-writes). For statements that return nothing, such as `DROP TABLE`, use `statement`:

```go
database.Query("DROP TABLE users").Statement(ctx)
```

To run multiple statements separated by semicolons, use `unprepared`. Because it sends the SQL directly as written without preparing it, it cannot bind values and returns an error if the query contains any captured variables:

```go
database.Query(`
    CREATE TABLE audit_logs (id INTEGER PRIMARY KEY, message TEXT);
    CREATE INDEX audit_logs_message_index ON audit_logs (message);
`).Unprepared(ctx)
```

<a name="captured-bindings"></a>
### Binding values

A capture may name a variable or a field, such as `{email}`, `{user.id}`, or `{form.address.city}`. The macro borrows each one, so you can keep using your variables afterward. It accepts only names and fields, so compute anything else, such as a method call, into a variable first.

To match against a list, spread a `[]T`, array, or slice with `{...name}`. It binds one parameter per item:

```go
import "github.com/deonthomasgy/laravel-go/framework/database"

roles := []string{"admin", "editor"}

users, err := database.Query("SELECT * FROM users WHERE role IN (?)", roles).
    Select(ctx)
```

An empty list returns an error without running the query, so check for one first when the list comes from input. Place captures outside SQL quotes and comments, and write a literal brace as `&#123;&#123;` or `&#125;&#125;`.

<a name="bulk-row-expansion"></a>
#### Inserting many rows

To insert a collection in one statement, expand it with `{...users(name, email)}`. The expansion writes one parenthesized row per item, binding the fields you list:

```go
import "github.com/deonthomasgy/laravel-go/framework/database"

type NewUser struct {
	Name  string
	Email string
}

func Example(ctx context.Context) error {
	users := []NewUser{
		{Name: "Taylor", Email: "taylor@example.com"},
		{Name: "Jess", Email: "jess@example.com"},
	}

	result, err := database.Query("INSERT INTO users (name, email) VALUES ?", users).Insert(ctx)
	if err != nil {
		return err
	}
	_ = result.RowsAffected()
	return nil
}
```

Put the expansion directly after `VALUES`, without parentheses around it. Each field is a parameter, and PostgreSQL and MySQL allow 65,535 parameters in one query, while SQLite allows 32,766. Insert a larger collection in chunks.

<a name="mapping-rows-to-structs"></a>
### Mapping rows to structs

To map rows into your own structs, implementation `database.Row` and call `SelectTo` or `SelectOneTo`. Fields map to columns by name, and ``db:"value"` tag` maps a field to a column with another name:

```go
import "github.com/deonthomasgy/laravel-go/framework/database"

type Subscriber struct {
	ID       int64   `db:"id"`
	Email    string  `db:"email_address"`
	Nickname *string `db:"nickname"`
}

func Example(ctx context.Context) error {
	id := 42

	var sub Subscriber
	if err := database.Query("SELECT id, email_address, nickname FROM subscribers WHERE id = ?", id).
		SelectOneAs(ctx, &sub); err != nil {
		return err
	}

	var subscribers []Subscriber
	return database.Query("SELECT id, email_address, nickname FROM subscribers").
		SelectAs(ctx, &subscribers)
}
```

Mapping ignores extra columns. A missing column, or a NULL in a field that isn't an `*T`, returns an error. To read one column from every row, map each row to the column's type:

```go
import "context"

func Example(ctx context.Context) any {
var ids []int64
_ = database.Query("SELECT id FROM users WHERE active").SelectAs(ctx, &ids)

return nil
}
```

``db:"value,json"` tag` decodes a JSON column into any field that implements `Deserialize`. On an `*T` field, both SQL NULL and JSON `null` read as `nil`:

```go
type User struct {
    ID          int64           `db:"id"`
    Roles       []string        `db:"roles,json"`
    Preferences json.RawMessage `db:"preferences,json"`
}
```

To map a column into a single-field wrapper struct, implementation `Newtype`, which the [prelude](prelude.md) imports. The struct then binds and decodes as the value it wraps, so it works as a `FromRow` field and as a [model](models.md) column:

```go
import "github.com/deonthomasgy/laravel-go/framework/database"

type Email string

type Subscriber struct {
    ID    int64 `db:"id"`
    Email Email `db:"email"`
}
```

For custom conversions, such as parsing an IANA timezone name from a text column into a `TimeZone`, implement `database.Scanner`. `index` is the column's zero-based position in the row, which you can pass to `row.Get` to read the underlying database value:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/database"
    "github.com/deonthomasgy/laravel-go/framework/time/tz"
)

type UserTimeZone struct {
    tz.TimeZone
}

func (u *UserTimeZone) Scan(value any) error {
    name, ok := value.(string)
    if !ok {
        return database.ErrInvalidType
    }
    zone, err := tz.Get(name)
    if err != nil {
        return err
    }
    u.TimeZone = zone
    return nil
}
```

<a name="typed-and-bulk-returning-writes"></a>
### Returning inserted IDs and rows

To retrieve the ID of a newly inserted row, call `InsertReturningID`. Include a `RETURNING id` clause on PostgreSQL and SQLite; on MySQL and MariaDB, omit the clause and Laravel automatically reads the auto-increment ID:

```go
import "context"

import "github.com/deonthomasgy/laravel-go/framework/database"
func Example(ctx context.Context) any {
name := "Taylor"

var id *int64
_ = database.Query("INSERT INTO users (name) VALUES (?) RETURNING id", name).InsertReturningID(ctx, &id)

return nil
}
```

To get whole rows back from a write, write a `RETURNING` clause and use one of the returning methods. The `To` methods map the rows with `database.Row`:

```go
import "context"

func Example(ctx context.Context) any {
type User struct {
    ID   int64  `db:"id"`
    Name string `db:"name"`
}

id, name := 42, "Taylor Otwell"

var user User
_ = database.Query("UPDATE users SET name = ? WHERE id = ? RETURNING id, name", name, id).
    UpdateReturningAs(ctx, &user)

return nil
}
```

| Statement | First row, as `*T` | Every row, as `[]T` |
| --- | --- | --- |
| `INSERT` | `InsertReturningTo` | `InsertReturningAllTo` |
| `UPDATE` | `UpdateReturningTo` | `UpdateReturningAllTo` |
| `DELETE` | `DeleteReturningTo` | `DeleteReturningAllTo` |

Each method also has a raw variant without the `To` suffix, such as `InsertReturning` or `UpdateReturningAll`, which returns `AnyRow` values you can read with `GetJSON`:

```go
row, err := database.Query("UPDATE users SET name = ? WHERE id = ? RETURNING id, name", name, id).
    UpdateReturning(ctx)
if err == nil && row != nil {
    updatedName := row.GetString("name")
}
```

PostgreSQL and SQLite support `RETURNING` on `INSERT`, `UPDATE`, and `DELETE`, MariaDB supports it on `INSERT` and `DELETE`, and MySQL does not support `RETURNING`.

<a name="json-collections-and-identifiers"></a>
### JSON columns

To store a custom Go type as JSON, implementation `database.JSON` alongside encoding/json's traits. Bind it in queries as a standard parameter and read it back with `GetJSON` or as a `FromRow` field:

```go
import (
	"context"

	"github.com/deonthomasgy/laravel-go/framework/database"
	"github.com/deonthomasgy/laravel-go/framework/httpx"
)

type Preferences struct {
	Theme         string `json:"theme"`
	Notifications bool   `json:"notifications"`
}

func Example(ctx context.Context) error {
	id := 42
	prefs := Preferences{Theme: "dark", Notifications: true}

	if err := database.Query("UPDATE users SET preferences = ? WHERE id = ?", database.JSON(prefs), id).Update(ctx); err != nil {
		return err
	}

	row, err := database.Query("SELECT preferences FROM users WHERE id = ?", id).SelectOne(ctx)
	if err != nil {
		return httpx.JSONError(404, "Not Found")
	}

	var preferences Preferences
	row.Scan("preferences", database.JSON(&preferences))
	return nil
}
```

A `[]T` or other collection captured as `{roles}` binds as a single JSON value, while `{...roles}` spreads it into one parameter per item. PostgreSQL and MySQL store JSON in native JSON columns, and SQLite stores it as text.

<a name="enums-and-ip-addresses"></a>
### Enums, UUIDs, and IP addresses

To store an enum without fields as text, implementation `Enum`, which the [prelude](prelude.md) imports. It uses the same names as encoding/json, so ``json:"snake_case"` tag` and ``json:"name"` tag` decide what's stored:

```go
import "github.com/deonthomasgy/laravel-go/framework/database"

type Status string

const (
	StatusPendingReview Status = "pending_review"
	StatusActive        Status = "active"
)

func Example(ctx context.Context) error {
	id := 42
	status := StatusPendingReview
	return database.Query("UPDATE posts SET status = ? WHERE id = ?", status, id).Update(ctx)
}
```

This stores `status_pending_review`. Reading a string that matches no variant returns an error. For enums whose variants hold data, implementation `database.JSON` instead and store them in a JSON column such as `table.JSON("payment_method")` or `table.JSONB("payment_method")`:

```go
import "github.com/deonthomasgy/laravel-go/framework/database"

type PaymentMethod struct {
	Type  string `json:"type"`
	Last4 string `json:"last4,omitempty"`
}

func Example(ctx context.Context) error {
	id := 42
	method := PaymentMethod{Type: "card", Last4: "4242"}
	return database.Query("UPDATE orders SET payment_method = ? WHERE id = ?", database.JSON(method), id).Update(ctx)
}
```

For UUIDs and ULIDs, use `uuid.UUID` and `ulid.ULID`. A `Uuid` binds as a native UUID on PostgreSQL and as text on other databases, and a `Ulid` always binds as text. `IpAddr` binds as text too, so store it in a text column, as the schema builder's `ip_address` column does:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/database"
    "github.com/deonthomasgy/laravel-go/framework/str"
    "net"
)

id := str.UUID()
traceID := str.ULID()
ipAddress := net.ParseIP("203.0.113.7")

database.Query("INSERT INTO logins (id, trace_id, ip_address) VALUES (?, ?, ?)", id, traceID, ipAddress).
    Insert(ctx)
```

<a name="dates-and-timestamps"></a>
### Dates and timestamps

Dates and times use the types in [`github.com/deonthomasgy/laravel-go/framework/time`](time.md):

```go
import (
	"context"
	"time"

	"github.com/deonthomasgy/laravel-go/framework/database"
	"github.com/deonthomasgy/laravel-go/framework/time/civil"
)

func Example(ctx context.Context) error {
	id := 42
	shipsOn, _ := civil.ParseDate("2026-11-20")
	paidAt := time.Now()

	if err := database.Query("UPDATE orders SET ships_on = ?, paid_at = ? WHERE id = ?", shipsOn, paidAt, id).Update(ctx); err != nil {
		return err
	}
	row, err := database.Query("SELECT ships_on, paid_at FROM orders WHERE id = ?", id).SelectOne(ctx)
	if err != nil {
		return err
	}

	var paidAtOut *time.Time
	row.Scan("paid_at", &paidAtOut)
	return nil
}
```

| Go type | What it holds | PostgreSQL | MySQL | SQLite |
| --- | --- | --- | --- | --- |
| `time.Date` | A calendar date | `DATE` | `DATE` | Text |
| `time.Time` | A time of day | `TIME` | `TIME` | Text |
| `time.DateTime` | A date and time, without a timezone | `TIMESTAMP` | `DATETIME` | Text |
| `time.Timestamp` | An instant | `TIMESTAMPTZ` or `TIMESTAMP` | `TIMESTAMP` or `DATETIME` | Text |

Laravel stores times in UTC, so a `Timestamp` field reads the schema builder's `timestamps()` columns on every database, even though some of those columns have no timezone.

<a name="decimals"></a>
### Decimals

For exact decimals such as prices or account balances, use `numeric.Decimal` rather than floating-point numbers:

```go
import (
	"context"

	"github.com/deonthomasgy/laravel-go/framework/database"
	"github.com/shopspring/decimal"
)

func Example(ctx context.Context) error {
	id := 42
	subtotal, _ := decimal.NewFromString("149.99")
	tax, _ := decimal.NewFromString("12.37")
	total := subtotal.Add(tax).Round(2)

	if err := database.Query("UPDATE orders SET total = ? WHERE id = ?", total, id).Update(ctx); err != nil {
		return err
	}
	row, err := database.Query("SELECT total FROM orders WHERE id = ?", id).SelectOne(ctx)
	if err != nil {
		return err
	}

	var totalOut decimal.Decimal
	row.Scan("total", &totalOut)
	return nil
}
```

`Decimal` supports standard arithmetic (`+`, `-`, `*`, `/`), comparisons, and rounding helpers such as `.round(2)` and `.Round(2)`. Borrow operands like `&subtotal + &tax` when you want to reuse them afterward.

`Decimal` maps to `NUMERIC` on PostgreSQL, `DECIMAL` on MySQL, and `NUMERIC` or text on SQLite. Parse decimals from strings rather than floats so they preserve every digit. Because SQLite has no native exact decimal type and stores fractional `NUMERIC` values as floating-point numbers (roughly 15 digits of precision), store higher-precision decimals in a text column on SQLite.

<a name="scalars-streaming-and-multiple-results"></a>
### Streaming results

`select` loads every matching row into memory at once, which can exhaust memory when processing large tables such as a full subscriber list. To process rows one at a time, call `each` with an asynchronous closure; iteration stops immediately on the first error:

```go
import "github.com/deonthomasgy/laravel-go/framework/database"

database.Query("SELECT email FROM subscribers").Each(ctx, func(row database.Row) error {
    email := row.GetString("email")

    // Send the newsletter...

    return nil
})
```

`each` keeps a connection from the pool until it finishes, so keep slow work out of the closure. The closure can't change variables outside it. To collect rows, keep a running total, or stop early, use `cursor`, which returns a stream of rows:

```go
import "context"

import "github.com/deonthomasgy/laravel-go/framework/database"
func Example(ctx context.Context) any {
cursor, err := database.Query("SELECT id, email FROM subscribers ORDER BY id").Cursor(ctx)
var sent int

for cursor.Next() {
    var email string
    cursor.Scan("email", &email)

    // Send the newsletter...

    sent++
}

return nil
}
```

To map each streamed row directly into a struct implementing `database.Row`, use `CursorTo`:

```go
import "github.com/deonthomasgy/laravel-go/framework/database"

type Subscriber struct {
	ID    int64  `db:"id"`
	Email string `db:"email"`
}

func Example(ctx context.Context) {
	cursor, _ := database.Query("SELECT id, email FROM subscribers ORDER BY id").CursorAs(ctx, Subscriber{})

	for cursor.Next() {
		var subscriber Subscriber
		cursor.ScanAs(&subscriber)
		logger.Info("Processing subscriber", "id", subscriber.ID, "email", subscriber.Email)
	}
}
```

<a name="metadata-errors-and-escaping"></a>
### Handling errors

Query failures return standard `error` values, so propagating them by returning the error from a handler produces a `500` response. Each error message includes the database error, connection name, driver, and SQL query, such as `no such table: subscribers (Connection: primary, Driver: SQLite, SQL: INSERT INTO subscribers (email) VALUES (?))`. Bound values are omitted from the message, and the error tracks the call site that built the query. To handle specific constraint failures, such as a duplicate email address, inspect the error with `database.IsUniqueViolation`:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/database"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/validation"
)

type SubscribeRequest struct {
    Email string `validate:"required,email"`
}

func Subscribe(request *httpx.Request) *httpx.Response {
    var input SubscribeRequest
    if err := validation.Validate(request, &input); err != nil {
        return httpx.JSONError(422, err)
    }

    err := database.Query("INSERT INTO subscribers (email) VALUES (?)", input.Email).Insert(request.Context())
    if err != nil {
        if database.IsUniqueViolation(err) {
            // Already subscribed...
        } else {
            return httpx.JSONError(500, err)
        }
    }

    return httpx.RedirectBack()
}
```

Laravel provides helpers to classify common database errors across PostgreSQL, MySQL, MariaDB, and SQLite:

| Helper | Matches |
| --- | --- |
| `database.IsUniqueViolation(err)` | Unique or primary key constraint violation |
| `database.IsForeignKeyViolation(err)` | Foreign key constraint violation |
| `database.IsCheckViolation(err)` | `CHECK` constraint violation |
| `database.IsLostConnection(err)` | Dropped connection, server restart, or failed-over read-only primary |

<a name="transactions"></a>
## Transactions

When transferring funds between two accounts, both updates must succeed or fail together. Use `database.Transaction` to run an asynchronous closure inside a database transaction on the default connection; Laravel commits automatically when the closure returns `Ok` and rolls back on error:

```go
import "github.com/deonthomasgy/laravel-go/framework/database"

from, to, amount := int64(1), int64(2), int64(25)

database.Transaction(ctx, func(tx database.Queryable) error {
    _, err := database.QueryWith(tx, "UPDATE accounts SET balance = balance - ? WHERE id = ?", amount, from).Update(ctx)
    if err != nil { return err }

    _, err = database.QueryWith(tx, "UPDATE accounts SET balance = balance + ? WHERE id = ?", amount, to).Update(ctx)
    return err
})
```

The closure may borrow your variables and return a value, which `database.Transaction` returns after the commit:

```go
orderID, err := database.TransactionReturning(ctx, func(tx database.Queryable) (int64, error) {
    id, err := database.QueryWith(tx, "INSERT INTO orders (user_id, total) VALUES (?, ?) RETURNING id", userID, total).
        InsertReturningID(ctx)
    if err != nil { return 0, err }

    _, err = database.QueryWith(tx, "INSERT INTO order_items (order_id, sku) VALUES (?, ?)", id, sku).Insert(ctx)
    return id, err
})
```

To run a transaction on another connection, call `transaction` on that connection: `database.Connection("reporting").Transaction(ctx, func(tx database.Queryable) { value })`.

Inside the closure, every query on the transaction's connection joins the transaction, even queries that don't go through `tx`. A helper function can run a plain `database.Query` or a model query and still see uncommitted rows, and its writes roll back with yours. The database session, cache, and queue stores, the `unique` and `exists` [validation rules](validation.md#database-records), and awaited listeners all participate in the active transaction.

Calling `database.Transaction` inside another transaction's closure creates a savepoint. When the inner closure fails, only its writes roll back, and the outer transaction carries on. A function may wrap its own writes in `database.Transaction`, and it works the same whether or not you call it inside your transaction.

A few queries behave differently inside a transaction:

- A query from a task started with `go func()` fails, because the task could outlive the transaction. Await the work inside the transaction instead, or start it after the commit.
- To write something that must survive a rollback, such as an audit entry, run it on `database.DefaultConnection().OutsideTransaction()`.
- On MySQL and SQLite, a query inside an `each` closure fails, because the cursor holds the transaction's connection. Read the rows with `select` first.
- MySQL commits the transaction when it runs a statement that changes a table, such as `CREATE TABLE`, so keep schema changes out of transactions.

<a name="retrying-concurrency-failures"></a>
### Handling deadlocks

Under high concurrency, two transactions can deadlock and cause the database to abort one of them. `TransactionWithAttempts` retries the closure automatically when a deadlock or MySQL/SQLite lock wait timeout occurs, up to the total number of attempts specified:

```go
import "github.com/deonthomasgy/laravel-go/framework/database"

id := int64(42)

database.TransactionWithAttempts(ctx, 3, func(tx database.Queryable) error {
    _, err := database.QueryWith(tx, "UPDATE accounts SET balance = balance + 1 WHERE id = ?", id).Update(ctx)
    return err
})
```

Each attempt runs a fresh copy of the closure, so the closure must be `Clone`. It may borrow your variables, but not change them. Other errors, such as a constraint violation, don't retry. Keep side effects that can't run twice, such as sending an email, out of the closure, and register them as [after-commit work](#after-commit-work-from-business-logic) instead.

<a name="after-commit-work-from-business-logic"></a>
### After-commit work

Some work should happen only once the data it describes is committed, such as sending an order confirmation. `database.AfterCommit` registers that work from anywhere inside a transaction, without passing the transaction around. This function records an order, and logs it once the order is committed:

```go
import "github.com/deonthomasgy/laravel-go/framework/database"

func PlaceOrder(ctx context.Context, userID, total int64) error {
	_, err := database.Query("INSERT INTO orders (user_id, total) VALUES (?, ?)", userID, total).Insert(ctx)
	if err != nil {
		return err
	}

	return database.AfterCommit(ctx, func() error {
		logger.Info("Order placed", "user_id", userID)
		return nil
	})
}

func Example(ctx context.Context) error {
	return database.Transaction(ctx, func(tx *database.Tx) error {
		return PlaceOrder(database.WithTx(ctx, tx), 1, 4999)
	})
}
```

When no transaction is active, the callback runs immediately. If the transaction rolls back, Laravel discards it. Inside a nested savepoint, the callback waits until the outermost transaction commits.

The callback runs after the connection is released, so it may query the committed data. Its closure must own what it captures, which is why the example uses `func()`. If the callback fails, `database.Transaction` returns an `AfterCommitError`, while the committed data remains saved.

After-commit callbacks are held in memory, so they are lost if the process stops before they run. For durable follow-up work, [dispatch a queued job](queues.md) instead. Jobs dispatched inside a transaction automatically wait for the commit, and so do [events](events.md#database-transactions), except for listeners marked `at dispatch`.

<a name="managing-a-transaction-yourself"></a>
### Managing a transaction yourself

`database.Transaction` commits and rolls back for you, and it's the right choice for most code. When you need to decide yourself when to commit or roll back, call `database.Begin`, or `begin` on a connection. Calling `begin` on a transaction creates a savepoint:

```go
import "github.com/deonthomasgy/laravel-go/framework/database"

tx, _ := database.Begin(ctx)

database.QueryWith(tx, "INSERT INTO notes (body) VALUES ('Keep this note')").Insert(ctx)

sp, _ := tx.Begin(ctx)
database.QueryWith(sp, "INSERT INTO notes (body) VALUES ('Discard this note')").Insert(ctx)

sp.Rollback(ctx)
tx.Commit(ctx)
```

Dropping a transaction you haven't committed rolls it back. Queries that don't go through the transaction, and `database.AfterCommit`, join it only inside `tx.Scope(func(tx database.Queryable) { value })`.

<a name="driver-neutral-connections"></a>
## Using multiple connections

`database.Query` runs on your default connection. To run a query on another, look the connection up by name with `database.Connection` and pass it before the SQL:

```go
import "github.com/deonthomasgy/laravel-go/framework/database"

reporting := database.Connection("reporting")
month := "2026-10"

totals, _ := database.QueryWith(reporting, "SELECT region, SUM(total) FROM sales WHERE month = ? GROUP BY region", month).
    Select(ctx)
```

`database.DefaultConnection()` returns the default connection. Connection handles are cheap to clone and do not open a pool until the first query runs. Because Laravel does not translate raw SQL across database engines, you can match on `connection.driver()` when writing database-specific SQL:

```go
import "github.com/deonthomasgy/laravel-go/framework/database"

func Example(ctx context.Context) error {
	connection := database.Default()
	var version string

	switch connection.Driver() {
	case database.Postgres:
		return database.Query(connection, "SELECT version()").Scalar(ctx, &version)
	case database.MySQL, database.MariaDB:
		return database.Query(connection, "SELECT VERSION()").Scalar(ctx, &version)
	case database.SQLite:
		return database.Query(connection, "SELECT sqlite_version()").Scalar(ctx, &version)
	default:
		return nil
	}
}
```

<a name="scoped-default-connections"></a>
### Scoped default connections

Some applications keep each tenant in its own database, so every query in a request must go to that tenant's connection. `database.UsingConnection` changes the default connection while a future runs, for every query inside it, including the query builder's and your models':

```go
import "github.com/deonthomasgy/laravel-go/framework/database"

database.UsingConnection(ctx, "tenant_42", func(ctx context.Context) error {
    count, _ := database.Query("SELECT COUNT(*) FROM projects").Scalar(ctx).Int64()

    // ...

    return nil
})
```

The default goes back to the previous one when the future finishes. Tasks you start with `go func()` inherit the override, but raw the Go runtime tasks don't.

<a name="laziness-and-dynamic-connections"></a>
### Adding connections at runtime

You can register and remove named connections at runtime by injecting `DatabaseManager`. Calling `AddConnection` registers a connection lazily without opening its pool until the first query runs, and `RemoveConnection` unregisters it and closes its pool once active queries finish:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/database"
)

func ConnectShard(manager *database.DatabaseManager, shard string, url string) {
    manager.AddConnection(shard, database.NewConnectionConfig(url))
}

func DisconnectShard(manager *database.DatabaseManager, shard string) {
    manager.RemoveConnection(shard)
}
```

Registered connections remain in `DatabaseManager` until removed, so keep the number of named connections bounded. For one-off or temporary connections, such as importing from a customer-supplied database, call `database.connect` instead to create an unregistered connection whose pool closes automatically when the handle drops:

```go
import "github.com/deonthomasgy/laravel-go/framework/database"

func ImportFrom(manager *database.DatabaseManager, url string) (int64, error) {
    external, _ := manager.Connect(database.NewConnectionConfig(url))

    count, _ := database.QueryWith(external, "SELECT COUNT(*) FROM customers").
        Scalar(ctx).Int64()

    return count, nil
}
```

<a name="read-and-write-connections"></a>
## Read and write connections

As your traffic grows, you may want to send `SELECT` statements to read replicas and every write to your primary database. List your replicas' hosts in `DB_READ_HOSTS`, separated by commas:

```ini
DATABASE_URL=postgres://app:secret@primary.internal/app
DB_READ_HOSTS=replica-1.internal,replica-2.internal:5433
DB_STICKY=true
```

Each replica connects with `DATABASE_URL`'s credentials, database, and options, and changes only the host, and the port when you give one. Laravel picks a replica at random for each new connection.

Sometimes a replica needs its own credentials, such as a read-only user, or a different database name. For that replica, list its full URL instead of its host, and Laravel uses the URL as written. You may mix both forms in one list:

```ini
DATABASE_URL=postgres://app:secret@primary.internal/app
DB_READ_HOSTS=replica-1.internal,postgres://reader:secret@replica-2.internal/app
```

If your provider gives the primary its own URL, such as a writer endpoint that fails over to a new primary, set it in `DB_WRITE_URL`. Writes and transactions then use `DB_WRITE_URL`, while host-only replicas still take their credentials, database, and options from `DATABASE_URL`:

```ini
DATABASE_URL=postgres://app:secret@db.internal/app
DB_WRITE_URL=postgres://app:secret@writer.db.internal/app
DB_READ_HOSTS=reader-1.db.internal,reader-2.db.internal
```

Every URL on a connection must use the same database driver, so you can't pair a PostgreSQL writer with MySQL replicas. Tests that refresh the database still create their databases from `DATABASE_URL`.

These variables configure the default connection. To give another connection replicas, or to configure them in code, give the connection a `read` endpoint, and optionally a `write` endpoint, in `config/database.go`:

```go
import "github.com/deonthomasgy/laravel-go/framework/database"

dbConfig.AddConnection(
    "reporting",
    database.NewConnectionConfig("postgres://app:password@reporting/app").
        Read(database.EndpointHosts("reporting-replica-1", "reporting-replica-2")).
        Sticky(true),
)
```

`database.EndpointHosts` keeps the connection's credentials, database, and options, and changes only the host. To connect with other credentials, use `database.EndpointURL(url)` instead. To read a list in the same format as `DB_READ_HOSTS` from a variable of your own, use `env.GetEndpoint("REPORTING_READ_HOSTS")`.

When you configure the default connection in code and call `ApplyEnv`, each of these variables that's set replaces the setting it names, and the connection keeps the settings whose variables aren't set.

Laravel routes each query by the method that runs it. `select`, `SelectOne`, `scalar`, and cursors read from a replica. Writes, the returning methods, and every query in a transaction use the writer: `DB_WRITE_URL` when it's set, and `DATABASE_URL` otherwise. Raw queries, the query builder, and models all follow these rules.

Replicas can lag briefly behind the writer. With `sticky` enabled, once a request, queued job, or console command writes to the connection, subsequent reads use the writer for the remainder of that request, job, or command so it always reads its own writes. To force a single query onto the writer, such as reading a row written by another request, call `UseWriteConnection`:

```go
import "github.com/deonthomasgy/laravel-go/framework/database"

id := int64(42)

order, _ := database.Query("SELECT * FROM orders WHERE id = ?", id).
    UseWriteConnection().
    SelectOne(ctx)
```

To send every read to the writer for the rest of the request, call `UseWriteConnectionWhenReading(true)` on the connection.

<a name="preventing-stale-database-reads"></a>
### Preventing stale reads across requests

If a user updates a post and then reloads the page, a read replica may still show the old title. The `sticky` option ends when the update request ends. To send the user's next requests to the writer while replicas catch up, append `PreventStaleDatabaseReads` to the `web` middleware group in `app.go`:

```go
import "github.com/deonthomasgy/laravel-go/framework/database/middleware"

app.WithMiddleware(func(m *routing.Router) {
    m.Web(func(web *routing.RouteGroup) {
        web.Append(middleware.PreventStaleDatabaseReads())
    })
})
```

For two seconds after a write to the default connection, the middleware sends reads on that connection to the writer for requests in the same session. If your replicas need more time, pass a duration instead:

```go
import "time"

web.Append(middleware.PreventStaleDatabaseReadsWithTimeout(5 * time.Second))
```

The middleware must run after `StartSession`. When you use the database session driver, Laravel loads the session from the writer even before the middleware runs. Reads from other sessions and on other connections keep their usual routing.

<a name="query-diagnostics"></a>
## Listening for queries

To see each query your application runs, such as to log slow ones, register a listener with `database.Listen`. Do it in a `booted` callback in `app.go`, or in a service provider's `boot` method:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/database"
    "github.com/deonthomasgy/laravel-go/framework/logging"
    "time"
)

app.Booted(func() {
    database.Listen(func(q database.QueryEvent) {
        if q.Elapsed > 500*time.Millisecond {
            logging.Warn("Slow query",
                "connection", q.Connection,
                "sql", q.SQL,
                "elapsed", q.Elapsed,
                "location", q.Location,
            )
        }
    })
})
```

The listener receives a `QueryInfo` for every successful query across all connections, including the begins, commits, rollbacks, and savepoints of [transactions](#transactions), exposing `connection`, `sql`, `elapsed`, `location`, and `bindings`. Each entry in `query.bindings` provides the parameter's Go `TypeName` while leaving `value` as `nil` by default so passwords and tokens stay out of your logs.

<a name="native-sqlx-access"></a>
## Native database/sql access

When you need something Laravel doesn't wrap, such as a type only one database has, use database/sql directly. Laravel re-exports it as `database.Raw`. `database.DefaultConnectionFor` and `database.ConnectionFor` return a connection for one driver, whose queries bind values with `bind` and return database/sql's own rows:

```go
import "context"

import (

    "database/sql"
    "github.com/deonthomasgy/laravel-go/framework/database"
)
func Example(ctx context.Context) any {
conn := database.DefaultConnectionFor(database.Postgres)

rows, _ := conn.QueryContext(ctx, "SELECT name FROM users WHERE tags @> $1", []string{"beta"})
defer rows.Close()

var names []string
for rows.Next() {
    var name string
    rows.Scan(&name)
    names = append(names, name)
}

return nil
}
```

PostgreSQL numbers its placeholders `$1`, `$2`, and so on, while MySQL and SQLite use `?`. For database/sql's own query functions, check out a native connection from the pool with `acquire`. It goes back to the pool when you drop it, so drop it as soon as you're done:

```go
import "context"

func Example(ctx context.Context) any {
native, _ := connection.Acquire(ctx)

var count int64
_ = native.QueryRowContext(ctx, "SELECT count(*) FROM users").Scan(&count)

return nil
}
```

In a transaction that you begin on such a connection, run database/sql queries on `tx.native()` instead, so they join the transaction.

Queries you run on a native connection skip Laravel's query listeners and sticky reads. After writing through one on a sticky connection, call `connection.SetRecordModificationState(true)`.

<a name="testing"></a>
## Testing

Tests that touch the database need tables to query and a clean slate each time. New applications call [`RefreshDatabase`](testing.md#refreshing-the-database) in `testing.go` so each test starts from your migrations and rolls back when it ends. For a complete overview of database assertions, seeding, and refreshing the database in tests, see [testing the database](testing.md#testing-the-database).
