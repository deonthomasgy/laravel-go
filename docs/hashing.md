> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Hashing

- [Introduction](#introduction)
- [Configuration](#configuration)
- [Basic usage](#basic-usage)
    - [Hashing passwords](#hashing-passwords)
    - [Storing hashes](#storing-hashes)
    - [Verifying that a password matches a hash](#verifying-that-a-password-matches-a-hash)
    - [Determining if a password needs to be rehashed](#determining-if-a-password-needs-to-be-rehashed)

<a name="introduction"></a>
## Introduction

The `hash` module hashes your users' passwords with bcrypt. Bcrypt is a great choice for passwords because you can tune how long a hash takes, and raise it as hardware gets faster. Slow is good when hashing passwords: the longer each guess takes, the longer an attacker needs to crack a stolen hash.

In most applications, you won't need to call this module directly. [Authentication](authentication.md) verifies and updates password hashes automatically, and [`Create` and `update!`](models.md#creating-models) hash plain passwords assigned to `PasswordHash` columns. Call `hash.Make` directly when you need a hash outside a model write.

<a name="configuration"></a>
## Configuration

By default, Laravel hashes passwords with a bcrypt cost factor of `12`. You can adjust the work factor with `BCRYPT_ROUNDS`, where each increment doubles the hashing time:

```ini
BCRYPT_ROUNDS=12
```

Tests using [`ForTesting`](testing.md#configuring-your-tests) automatically hash with fewer rounds to stay fast.

<a name="basic-usage"></a>
## Basic usage

<a name="hashing-passwords"></a>
### Hashing passwords

You may hash a password by calling `make`. It returns a [`PasswordHash`](#storing-hashes) to store in your users table. This sign-up handler hashes the password from its form and creates the user:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/hash"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/model"
)

type SignUp struct {
    Name     string `validate:"required,max=255"`
    Email    string `validate:"required,email"`
    Password string `validate:"required,confirmed"`
}

func SignUpHandler(r *httpx.Request) *httpx.Response {
    // The Valid(form) pattern translates to Request validation
    form := r.Validated().(*SignUp)

    password, _ := hash.Make(form.Password)

    model.Create(&User{
        Name:     form.Name,
        Email:    form.Email,
        Password: password,
    })

    return httpx.Redirect("/login")
}
```

Because `Create` and `update!` hash plain-text passwords automatically when assigning to a `PasswordHash` column, the handler above could skip `hash.Make` and pass `password: &form.password` directly. Call `hash.Make` yourself when you need the hash outside a model operation.

<a name="password-fields"></a>
#### Password fields

Declare password fields in your forms as `Password` rather than `string`. Its debug output is `Password([redacted])`, so the plain-text password stays out of your logs.

`Password` also enforces bcrypt's length limit. Bcrypt uses only the first 72 bytes of a password, so `make` rejects longer inputs with a `422` error. A `Password` field instead fails validation and attaches an error message to that field for display to the user.

<a name="storing-hashes"></a>
### Storing hashes

Store a hash in a `PasswordHash` field. [Database queries](database.md) bind and read it as text, and its debug output is `PasswordHash([redacted])`:

```go
import "github.com/deonthomasgy/laravel-go/framework/hash"

type User struct {
    ID       int64  `json:"id"`
    Name     string `json:"name"`
    Email    string `json:"email"`
    Password string `json:"-"`
}
```

`PasswordHash` doesn't implement `json.Marshaler`, so a JSON response can't include the hash by accident. A struct that implements `json.Marshaler` must mark the field ``json:"-"``, or it doesn't compile.

<a name="verifying-that-a-password-matches-a-hash"></a>
### Verifying that a password matches a hash

The `hash.Check` function verifies that a given plain-text password matches a stored bcrypt hash, returning `false` if the password does not match or the hash is malformed:

```go
import "github.com/deonthomasgy/laravel-go/framework/hash"

if hash.Check(form.Password, user.Password) {
    // The passwords match...
}
```

To log a user in, use [`auth.Attempt`](authentication.md#attempting-a-login) instead. It checks the password for you, and takes as long to fail whether or not the account exists.

<a name="determining-if-a-password-needs-to-be-rehashed"></a>
### Determining if a password needs to be rehashed

`hash.NeedsRehash` returns `true` when a stored hash uses a different cost factor than your current configuration. Rehash the password right after `check` succeeds while you still have the plain text:

```go
import "github.com/deonthomasgy/laravel-go/framework/hash"

if hash.Check(form.Password, user.Password) {
    if hash.NeedsRehash(user.Password) {
        password, _ := hash.Make(form.Password)
        // Store the new hash...
    }

    // Log the user in...
}
```

`auth.Attempt` does this for you, so after you raise `BCRYPT_ROUNDS`, each user's hash upgrades the next time they log in. A new hash also logs the user out of their [other devices](authentication.md#changing-a-password), so raising the rounds logs each user out of their other devices once.
