> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Database: Schema Builder

- [Introduction](#introduction)
- [Tables](#tables)
    - [Creating tables](#creating-tables)
    - [Changing tables](#changing-tables)
    - [Renaming and dropping tables](#renaming-and-dropping-tables)
    - [Table options](#table-options)
- [Columns](#columns)
    - [Column types](#column-types)
    - [Column modifiers](#column-modifiers)
    - [Defaults](#defaults)
    - [Generated columns](#generated-columns)
    - [Changing columns](#changing-columns)
    - [Renaming and dropping columns](#renaming-and-dropping-columns)
- [Indexes](#indexes)
    - [Creating indexes](#creating-indexes)
    - [Renaming and dropping indexes](#renaming-and-dropping-indexes)
- [Foreign keys](#foreign-keys)
    - [Turning foreign key checks off](#turning-foreign-key-checks-off)
- [Check constraints](#check-constraints)
- [Vector columns](#vector-columns)
- [Changing large tables](#changing-large-tables)
- [Inspecting the schema](#inspecting-the-schema)

<a name="introduction"></a>
## Introduction

Every database engine uses slightly different DDL syntax for `CREATE TABLE` and `ALTER TABLE`, so raw schema SQL written for PostgreSQL may fail against the SQLite database used in local tests. Laravel's schema builder lets you define tables, columns, and indexes once in Go while generating database-specific SQL for PostgreSQL, MySQL, MariaDB, and SQLite.

Most schema changes live inside [migrations](migrations.md). You may call `schema()` on the migration's transaction to create or alter tables:

```go
// database/migrations/2026_10_27_143000_create_posts_table.go
import (
    "context"
    "github.com/deonthomasgy/laravel-go/framework/schema"
)

func Migrate(ctx context.Context, tx schema.Transaction) error {
    return tx.Schema().Create(ctx, "posts", func(table *schema.Blueprint) {
        table.ID()
        table.ForeignID("user_id").Constrained().CascadeOnDelete()
        table.String("title")
        table.String("slug").Unique()
        table.Text("body").Nullable()
        table.Timestamp("published_at").Nullable()
        table.Timestamps()

        table.Index([]string{"user_id", "published_at"})
    })
}
```

Each schema operation runs when you `ctx` it, so call `tx.schema()` again for each additional statement inside your migration's `migrate` function:

```go
if err := tx.Schema().DropIfExists(ctx, "drafts"); err != nil {
    return err
}
if err := tx.Schema().Rename(ctx, "articles", "posts"); err != nil {
    return err
}
```

To inspect the SQL a schema operation will execute without running it, call `ToSQL()` instead of awaiting it.

<a name="tables"></a>
## Tables

<a name="creating-tables"></a>
### Creating tables

To create a new database table, pass the table name and a closure to `create`. The closure receives a `Blueprint` instance that you may use to define the table's columns, indexes, and constraints:

```go
err := tx.Schema().Create(ctx, "flights", func(table *schema.Blueprint) {
    table.ID()
    table.String("name")
    table.String("airline")
    table.Timestamps()
})
if err != nil {
    return err
}
```

<a name="changing-tables"></a>
### Changing tables

To modify an existing table, call `alter` with the table name and a `Blueprint` closure. Defining columns inside `alter` adds them to the table, while methods such as `RenameColumn` and `DropColumn` modify existing columns:

```go
err := tx.Schema().Table(ctx, "users", func(table *schema.Blueprint) {
    table.Integer("votes").Default(0)
    table.RenameColumn("bio", "about")
    table.DropColumn("legacy_flags")
})
if err != nil {
    return err
}
```

SQLite cannot perform some alterations in place, such as changing a column type or adding a foreign key. For those operations, Laravel rebuilds the table automatically while preserving its rows and indexes.

<a name="renaming-and-dropping-tables"></a>
### Renaming and dropping tables

Use `rename` to rename an existing table, and `drop` or `DropIfExists` to remove a table and its data:

```go
if err := tx.Schema().Rename(ctx, "posts", "articles"); err != nil {
    return err
}
if err := tx.Schema().Drop(ctx, "articles"); err != nil {
    return err
}
if err := tx.Schema().DropIfExists(ctx, "drafts"); err != nil {
    return err
}
```

Calling `drop` returns an error if the table does not exist, while `DropIfExists` succeeds silently. Because renaming a table does not rename its existing indexes or foreign keys (such as `posts_user_id_foreign`), reference them by their original names if you drop them in a later migration.

<a name="table-options"></a>
### Table options

You may configure these table options inside `create`. MySQL and MariaDB honor all of them, while other databases ignore options they do not support:

| Method | Effect |
| --- | --- |
| `table.temporary()` | Creates a temporary table, which only this database session sees |
| `table.engine("InnoDB")` | Sets the MySQL and MariaDB storage engine |
| `table.charset("utf8mb4")` | Sets the MySQL and MariaDB default character set |
| `table.Collation("utf8mb4_unicode_ci")` | Sets the MySQL and MariaDB default collation |
| `table.comment("Blog posts")` | Adds a comment on PostgreSQL, MySQL, and MariaDB. It works in `alter` too |

<a name="columns"></a>
## Columns

<a name="column-types"></a>
### Column types

The schema builder provides methods for adding every common column type to your table blueprint. Unless noted with `()`, each method accepts the column's name:

| Method | Column |
| --- | --- |
| `id()` | An auto-incrementing big integer primary key named `id` |
| `increments`, `BigIncrements`, `MediumIncrements`, `SmallIncrements`, `TinyIncrements` | An auto-incrementing integer primary key of that size |
| `integer`, `BigInteger`, `MediumInteger`, `SmallInteger`, `TinyInteger` | An integer of that size |
| `float`, `double` | A floating-point number |
| `decimal(name, total, places)` | An exact decimal with `total` digits, `places` of them after the decimal point |
| `boolean` | A boolean |
| `char`, `string` | Text of up to 255 characters. Set another length with `.length(n)` |
| `TinyText`, `text`, `MediumText`, `LongText` | Longer text. Only MySQL and MariaDB distinguish the sizes |
| `enumeration(name, ["draft", "published"])` | Text restricted to the listed allowed values |
| `set(name, values)` | A MySQL and MariaDB `set` |
| `json`, `jsonb` | A JSON document. Only PostgreSQL distinguishes `jsonb` |
| `date`, `time`, `TimeTz` | A calendar date or a time of day. Only PostgreSQL stores the time zone of `TimeTz` |
| `DateTime` | A wall-clock date and time without a time zone, such as an appointment at 9:00 wherever it takes place |
| `timestamp` | A moment in time, which Laravel writes in UTC: `timestamp` on PostgreSQL, and `datetime` on MySQL, MariaDB, and SQLite |
| `timestamps()` | Nullable `CreatedAt` and `UpdatedAt` timestamps |
| `SoftDeletes()` | A nullable `deleted_at` timestamp |
| `year` | A year |
| `binary` | Binary data |
| `uuid`, `ulid` | A UUID or ULID |
| `ForeignID`, `ForeignUUID`, `ForeignULID` | A key of another table, ready for [a foreign key](#foreign-keys) |
| `IPAddress`, `MACAddress` | A network address, stored as text |
| `geometry`, `geography` | A spatial value. PostgreSQL needs the PostGIS extension |
| `vector(name, dimensions)` | A fixed-length embedding for [vector columns](#vector-columns) |
| `morphs`, `UUIDMorphs`, `ULIDMorphs`, and their `Nullable()` forms | `{name}_type` and `{name}_id` columns with an index on both |
| `RememberToken()` | A nullable `remember_token` of 100 characters |

Each column decodes into the same Go type across every supported database, whether you map it onto a [model](models.md) or a [`db.FromRow`](database.md#mapping-rows-to-structs) struct:

| Columns | Go type |
| --- | --- |
| `id`, `ForeignID`, and the integers | `i64`, or a smaller integer such as `i32` |
| `float`, `double` | `f64` |
| `decimal` | `decimal.Decimal` |
| `boolean` | `bool` |
| `char`, `string`, the text types, `enumeration`, `set`, and `MACAddress` | `string` |
| `json`, `jsonb` | `any`, or your own type in `db.JSON[T]` |
| `date` | `time.Time` |
| `time`, `TimeTz` | `time.Time` |
| `timestamps()`, `SoftDeletes()`, and the other date and time types | `time.Time`, or `time.Time` for a wall-clock time |
| `year` | `i32` |
| `binary` | `[]byte` |
| `uuid`, `ForeignUUID` | `uuid.UUID` |
| `ulid`, `ForeignULID` | `ulid.ULID` |
| `IPAddress` | `net.IP` |
| `vector` | `db.Vector` |

When a column is marked `.nullable()`, wrap its corresponding Go field type in `*T`.

<a name="column-modifiers"></a>
### Column modifiers

Columns are `NOT NULL` by default. Chain column modifiers to customize a column's definition:

```go
err := tx.Schema().Table(ctx, "users", func(table *schema.Blueprint) {
    table.String("nickname").Length(50).Nullable().Comment("Shown next to posts")
})
if err != nil {
    return err
}
```

| Modifier | Effect |
| --- | --- |
| `.nullable()` | Allows NULL |
| `.default(value)` | Sets a column's [default value](#defaults) when omitted on insert |
| `UseCurrent()` | Defaults a date or time column to the current time |
| `UseCurrentOnUpdate()` | On MySQL and MariaDB, sets a timestamp to the current time whenever its row changes |
| `StoredAs(expr)`, `VirtualAs(expr)` | Defines a [generated column](#generated-columns) |
| `.unsigned()` | Makes an integer unsigned on MySQL and MariaDB |
| `AutoIncrement()` | Makes an integer auto-incrementing, which also makes it the primary key |
| `StartingValue(1000)` | Sets the first value of an auto-incrementing column on PostgreSQL, MySQL, and MariaDB |
| `.length(n)` | Sets the length of a `string`, `char`, or `binary` column |
| `.precision(n)` | Sets the fractional digits of seconds for a time column (overriding the connection's [time precision](database.md#time-precision)), or sets the bits of a float |
| `.comment(text)` | Adds a comment on PostgreSQL, MySQL, and MariaDB |
| `.charset(name)`, `.collation(name)` | Sets a text column's character set on MySQL and MariaDB, or its collation |
| `.after(column)`, `.first()` | Places a new column on MySQL and MariaDB |
| `.invisible()` | Leaves the column out of `select *` on MySQL and MariaDB |
| `.instant()`, `Lock(schema.LockNone)` | On MySQL and MariaDB, alters [large tables](#changing-large-tables) without copying rows or blocking writes |
| `.primary()`, `.unique()`, `.index()`, `FullText()`, `SpatialIndex()` | Adds an [index](#indexes) on the column |

To place several new columns after a given column on MySQL and MariaDB, add them inside `table.after(column, |table| { .. })`, where each column is placed immediately after the previous column:

```go
table.After("password", func(table *schema.Blueprint) {
    table.String("address_line1")
    table.String("address_line2").Nullable()
    table.String("city")
})
```

<a name="defaults"></a>
### Defaults

Default values populate a column when an insert omits it. `.default` accepts either a literal value or a raw expression. Literal values such as `0`, `false`, or `"draft"` are escaped for the active database, while `db.Raw()` expressions are emitted verbatim:

```go
import "github.com/deonthomasgy/laravel-go/framework/db"

tx.Schema().Create(ctx, "flights", func(table *schema.Blueprint) {
    table.ID()
    table.String("status").Default("scheduled")
    table.Integer("seats").Default(180)
    table.Boolean("international").Default(false)
    table.JSON("movies").Default("[]")
    table.Date("booked_on").Default(db.Raw("current_date"))
})
```

A model reads a column's database default when you mark its field [``default:"value"``](models.md#table-and-column-names).

<a name="generated-columns"></a>
### Generated columns

Generated columns implementation their values automatically from other columns in the same row. Pass an expression built with `col` to `StoredAs` or `VirtualAs`:

```go
import "github.com/deonthomasgy/laravel-go/framework/schema"

tx.Schema().Create(ctx, "line_items", func(table *schema.Blueprint) {
    table.ID()
    table.Integer("price")
    table.Integer("quantity")
    table.Integer("total").StoredAs(schema.Col("price").Multiply(schema.Col("quantity")))
})
```

`StoredAs` computes and persists the value whenever a row is inserted or updated. `VirtualAs` computes the value on read and requires PostgreSQL 18 or later when used on PostgreSQL.

<a name="changing-columns"></a>
### Changing columns

To modify an existing column's type or attributes, redefine it inside `alter` and chain `.change()`:

```go
tx.Schema().Table(ctx, "users", func(table *schema.Blueprint) {
    table.String("name").Length(100).Nullable().Change()
})
```

Because `.change()` replaces the column's full definition, include every modifier the column should retain. Any modifier you omit is removed; for example, omitting `.nullable()` changes a nullable column back to `NOT NULL`.

When changing a column's type on PostgreSQL requires an explicit cast, chain `.using(...)` to convert existing values:

```go
import "github.com/deonthomasgy/laravel-go/framework/db"

table.Date("birthday").Change().Using(db.Raw("birthday::date"))
```

<a name="renaming-and-dropping-columns"></a>
### Renaming and dropping columns

Use `RenameColumn` and `DropColumn` inside `alter` to rename or remove existing columns on a table:

```go
tx.Schema().Table(ctx, "users", func(table *schema.Blueprint) {
    table.RenameColumn("bio", "about")
    table.DropColumn("legacy_flags", "legacy_notes")
})
```

`DropColumn` accepts either a single column name or a list of names. When you drop a column from a composite index, MySQL and MariaDB can keep the index on the remaining columns. Drop the index first if you want to remove it on every database.

You may also use `DropTimestamps`, `DropSoftDeletes`, `DropRememberToken`, and `DropMorphs` to remove the columns created by their corresponding helper methods.

<a name="indexes"></a>
## Indexes

<a name="creating-indexes"></a>
### Creating indexes

Indexes let the database locate matching rows without scanning the entire table, and unique indexes also prevent duplicate values. You may attach an index to a single column with a column modifier, or define composite indexes across multiple columns on the blueprint:

```go
tx.Schema().Create(ctx, "users", func(table *schema.Blueprint) {
    table.ID()
    table.String("email").Unique()
    table.ForeignID("team_id")
    table.Timestamps()

    table.Index([]string{"team_id", "created_at"})
})
```

| Method | Index |
| --- | --- |
| `primary(columns)` | The primary key |
| `unique(columns)` | A unique index |
| `index(columns)` | An index |
| `FullText(columns)` | A full-text index for [`db.Search`](queries.md#full-text-search), on PostgreSQL, MySQL, and MariaDB |
| `SpatialIndex(columns)` | A spatial index, except on SQLite |
| `VectorIndex(column)` | Cosine-distance index for [vector columns](#vector-columns) |

Laravel generates index names using the convention `{table}_{columns}_{kind}`, such as `users_email_unique` or `users_team_id_created_at_index`. You can specify a custom name with `.name(..)`:

```go
table.Unique([]string{"team_id", "email"}).SetName("users_team_email_unique")
```

To choose a specific index algorithm, such as `gin` for a PostgreSQL `jsonb` column, chain `.algorithm(..)`:

```go
table.Index("attributes").Algorithm("gin")
```

On PostgreSQL, full-text indexes use the `english` text search configuration by default. To use a different configuration, chain `.language("simple")` on the index and pass the same language to [`db.Search`](queries.md#full-text-search) so queries can use the index.

<a name="renaming-and-dropping-indexes"></a>
### Renaming and dropping indexes

To drop an index, pass either its explicit name or the list of indexed columns so Laravel can implementation its conventional name:

```go
tx.Schema().Table(ctx, "users", func(table *schema.Blueprint) {
    table.DropUnique([]string{"email"})
    table.DropIndex("users_team_id_created_at_index")
    table.RenameIndex("users_name_index", "users_display_name_index")
})
```

Alongside `DropIndex` and `DropUnique`, the blueprint provides `DropFullText`, `DropSpatialIndex`, `DropVectorIndex`, and `DropPrimary()` (which takes no arguments since a table has only one primary key).

<a name="foreign-keys"></a>
## Foreign keys

Foreign key constraints enforce referential integrity across tables. Calling `constrained` infers the referenced table from the column name, so `user_id` automatically references `id` on `users`:

```go
tx.Schema().Create(ctx, "posts", func(table *schema.Blueprint) {
    table.ID()
    table.ForeignID("user_id").Constrained().CascadeOnDelete()
})
```

Use `references` to target an explicit table, `.column(..)` to reference a column other than `id`, or `foreign` for composite keys. Chain column modifiers such as `.nullable()` before `constrained` or `references`, since those methods transition the builder to the foreign key constraint:

```go
table.ForeignID("author_id").Nullable().References("users").NullOnDelete()
table.ForeignUUID("team_uuid").References("teams").Column("uuid")
table.Foreign([]string{"order_number"}).References("orders").On([]string{"number"}).CascadeOnUpdate()
```

Configure delete and update actions with these methods:

| Method | Effect |
| --- | --- |
| `CascadeOnDelete()`, `CascadeOnUpdate()` | Deletes the row, or changes its key |
| `RestrictOnDelete()`, `RestrictOnUpdate()` | Refuses the change |
| `NullOnDelete()`, `NullOnUpdate()` | Sets the key to NULL |
| `NoActionOnDelete()`, `NoActionOnUpdate()` | Refuses the change, checked at the end of the statement |

Laravel generates foreign key names using the convention `{table}_{columns}_foreign` (such as `posts_user_id_foreign`), or you can specify a custom name with `.name(..)`. You may drop a foreign key by name or by its columns, or call `DropConstrainedForeignID` to drop both the constraint and its column in one step:

```go
table.DropForeign("posts_user_id_foreign")
table.DropForeign([]string{"user_id"})
table.DropConstrainedForeignID("author_id")
```

<a name="turning-foreign-key-checks-off"></a>
### Turning foreign key checks off

When truncating or seeding related tables, foreign key constraints can force an awkward execution order. `WithoutForeignKeyConstraints` runs your callback inside a transaction with foreign key checks disabled and restores them automatically when the transaction finishes, even if the callback returns an error. Call it on a connection's schema, such as in a seeder or console command:

```go
import "github.com/deonthomasgy/laravel-go/framework/db"

db.DefaultConnection().Schema().WithoutForeignKeyConstraints(ctx, func() error {
    if err := db.Table("posts").Truncate(ctx); err != nil {
        return err
    }
    return db.Table("users").Truncate(ctx)
})
```

On PostgreSQL and SQLite, all foreign key references must be valid again before the transaction commits. SQLite verifies every reference at commit time, while PostgreSQL only defers checks for foreign keys created with `.deferrable()`.

<a name="check-constraints"></a>
## Check constraints

Check constraints enforce a condition on every row written to a table, such as ensuring a product's price is never negative. The database rejects any insert or update that violates the constraint. Build the expression using the [query builder condition API](queries.md#conditions):

```go
import "github.com/deonthomasgy/laravel-go/framework/schema"

tx.Schema().Create(ctx, "products", func(table *schema.Blueprint) {
    table.ID()
    table.Decimal("price", 8, 2)
    table.Check("products_price_check", schema.Col("price").Gte(0))
})
```

To remove an existing check constraint, call `table.DropCheck("products_price_check")`.

<a name="vector-columns"></a>
## Vector columns

Vector columns store fixed-length embeddings for [vector similarity](queries.md#vector-similarity) queries. They are supported on PostgreSQL (with the `pgvector` extension) and MariaDB 11.7 or later. On PostgreSQL, install `pgvector` on the server, then call `EnsureVectorExtension` to enable it for your database. MariaDB has built-in vector support, so skip that call:

```go
import "github.com/deonthomasgy/laravel-go/framework/db"

if tx.Driver() == db.Postgres {
    tx.Schema().EnsureVectorExtension(ctx)
}

tx.Schema().Create(ctx, "documents", func(table *schema.Blueprint) {
    table.ID()
    table.String("title")
    table.Vector("embedding", 3).Index()
})
```

Use the number of dimensions your embedding model returns. This example uses the three-dimensional embedding from the [vector similarity example](queries.md#vector-similarity).

Chaining `.index()` directly on a `vector` column automatically creates a cosine-distance vector index (HNSW with `vector_cosine_ops` on PostgreSQL, or `VECTOR INDEX ... DISTANCE=cosine` on MariaDB). When adding a vector index to an existing column inside `alter`, call `table.VectorIndex("embedding")` instead of `table.index("embedding")`. MariaDB supports indexing at most one vector column per table, and the column must be `NOT NULL`.

<a name="changing-large-tables"></a>
## Changing large tables

A change that completes instantly on a new table can block a busy production table for minutes if the database rewrites rows or locks writes. Each database engine provides specific options to keep tables available during alterations.

On PostgreSQL, creating an index normally blocks writes to the table until the index finishes building. Chain `.online()` to emit `CREATE INDEX CONCURRENTLY` so writes can continue. Because PostgreSQL does not allow concurrent index creation inside a transaction, place it in a [non-transactional migration](migrations.md#running-a-migration-without-a-transaction) that accepts `&AnyConnection`. Other databases ignore `.online()`:

```go
import (
    "context"
    "github.com/deonthomasgy/laravel-go/framework/db"
)

func Migrate(ctx context.Context, conn db.Connection) error {
    return conn.Schema().Table(ctx, "users", func(table *schema.Blueprint) {
        table.Index("last_seen_at").Online()
    })
}
```

On MySQL and MariaDB, chaining `.instant()` adds, modifies, or drops a column by updating only table metadata without copying rows. Chaining `.lock(..)` on a column, index, or foreign key caps the locking level allowed for the statement: `schema.LockNone` permits concurrent reads and writes, while `schema.LockShared` permits concurrent reads. If the database cannot perform the operation under those constraints, the statement fails instead of copying or locking the table. Other databases ignore both options:

```go
import "github.com/deonthomasgy/laravel-go/framework/schema"

tx.Schema().Table(ctx, "orders", func(table *schema.Blueprint) {
    table.String("coupon").Nullable().Instant()
    table.Index("coupon").Lock(schema.LockNone)
})
```

<a name="inspecting-the-schema"></a>
## Inspecting the schema

You may inspect your database's existing tables, columns, and indexes from migrations or console commands:

```go
if ok, _ := tx.Schema().HasTable("flights"); !ok {
    // ...
}

if ok, _ := tx.Schema().HasColumn("users", "email"); ok {
    // ...
}
```

| Method | Returns |
| --- | --- |
| `HasTable(table)` | Whether the table exists |
| `HasColumn(table, column)`, `HasColumns(table, columns)` | Whether the table has the given column, or all of the given columns |
| `HasIndex(table, index)`, `HasUnique(table, index)` | Whether the table has an index or unique index with that name or on those columns |
| `HasView(view)` | Whether the view exists |
| `tables()`, `views()`, `types()` | The database's tables, views, and PostgreSQL types |
| `columns(table)`, `indexes(table)`, `ForeignKeys(table)` | The table's columns, indexes, and foreign keys |

Column type names and default expressions are returned in each database engine's native format, so they vary across PostgreSQL, MySQL, MariaDB, and SQLite.
