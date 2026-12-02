> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Encryption

- [Introduction](#introduction)
- [Configuration](#configuration)
    - [Rotating your encryption key](#gracefully-rotating-encryption-keys)
- [Using the encrypter](#using-the-encrypter)
    - [Encrypting a value](#encrypting-a-value)
    - [Decrypting a value](#decrypting-a-value)
    - [Encrypting other types](#encrypting-other-types)
- [Encrypting model columns](#encrypting-model-columns)
    - [Lists and structs](#encrypted-lists-and-structs)
    - [Querying encrypted columns](#querying-encrypted-columns)
    - [Re-encrypting columns with a new key](#re-encrypting-columns)

<a name="introduction"></a>
## Introduction

Sometimes you need to store a secret that you'll read back later, such as a user's API token for another service. A [hash](hashing.md) won't do, because you can't get the value back from it. The `crypt` module encrypts values with AES-256 and signs each one with a message authentication code (MAC), so a value that someone has changed fails to decrypt.

Laravel also uses the encrypter for your [cookies](cookies.md), including the session cookie, so your application depends on it even if you never call the module yourself.

<a name="configuration"></a>
## Configuration

The encrypter uses the key in the `APP_KEY` variable of your `.env` file. The Laravel CLI sets it when you [create your application](installation.md#creating-your-application). If you don't have a `.env` file yet, such as after you clone your application onto another machine, run the `key:generate` command. It creates `.env` from `.env.example` and writes a secure random key:

```shell
laravel key:generate
```

Keep the key secret. Anyone who has it can read your encrypted values, forge your cookies, and create [signed URLs](urls.md#signed-urls) that your application trusts.

By default, Laravel encrypts with `AES-256-CBC`. You can select `AES-128-CBC`, `AES-128-GCM`, or `AES-256-GCM` using `APP_CIPHER`. Configure your cipher before generating `APP_KEY`, since AES-128 ciphers require a shorter key. Changing the cipher later makes existing ciphertext unreadable, even with old keys listed in `APP_PREVIOUS_KEYS`.

<a name="gracefully-rotating-encryption-keys"></a>
### Rotating your encryption key

If you change your application's key, every encrypted cookie becomes unreadable, including the session cookie, so all your users are logged out. Anything else you encrypted with the old key can't be decrypted either.

To avoid this, list your old keys in `APP_PREVIOUS_KEYS`, separated by commas, exactly as they were set in `APP_KEY`:

```ini
APP_KEY="base64:J63qRTDLub5NuZvP+kb8YIorGS6qFYHKVo6u7179stY="
APP_PREVIOUS_KEYS="base64:2nLsGFGzyoae2ax3EF2Lyq/hH6QghBGLIq5uL+Gp8/w="
```

Laravel always encrypts with the current key. To decrypt, it tries the current key first, then each previous key, so your users stay logged in, and the signed URLs and password reset links you've already sent keep working.

To rotate the key, copy the current `APP_KEY` into `APP_PREVIOUS_KEYS`, then generate a new key. `key:generate` refuses to replace a key that's already set, so pass `--force`:

```shell
laravel key:generate --force
```

Existing database values remain encrypted under the old key until they are rewritten, so keep old keys in `APP_PREVIOUS_KEYS` until you migrate those rows. To learn how, check out [Re-encrypting columns with a new key](#re-encrypting-columns).

<a name="using-the-encrypter"></a>
## Using the encrypter

The `crypt` module provides functions for encrypting and decrypting strings and serializable values directly. If you want Laravel to handle encryption and decryption automatically on a model field, check out [Encrypting model columns](#encrypting-model-columns).

<a name="encrypting-a-value"></a>
### Encrypting a value

You may encrypt a string with `EncryptString`. Suppose your `users` table has a nullable `github_token` column stored in a `string` field and your settings page lets users paste a GitHub token. This handler encrypts the GitHub token before storing it:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/crypt"
	"github.com/deonthomasgy/laravel-go/framework/httpx"
)

type GitHubToken struct {
	Token string `validate:"required"`
}

func Store(r *httpx.Request) *httpx.Response {
	var form GitHubToken
	if err := r.Validate(&form); err != nil {
		return httpx.JSONError(err, 422)
	}

	user := r.User()
	githubToken, err := crypt.EncryptString(form.Token)
	if err != nil {
		return httpx.JSONError(err, 500)
	}

	user.Update(r.Context(), map[string]any{"github_token": githubToken})

	return httpx.Redirect("/settings")
}
```

<a name="decrypting-a-value"></a>
### Decrypting a value

You may decrypt a value with `DecryptString`. It returns an error when the value can't be decrypted, such as when someone changed it, or when it was encrypted with a key you no longer have. This handler decrypts the token that the handler above stored, to sync the user's repositories:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/crypt"
	"github.com/deonthomasgy/laravel-go/framework/httpx"
)

func Sync(r *httpx.Request) *httpx.Response {
	user := r.User()
	if user.GitHubToken == nil {
		return httpx.Redirect("/settings")
	}

	token, err := crypt.DecryptString(*user.GitHubToken)
	if err != nil {
		return httpx.Redirect("/settings").
			With("status", "Please connect your GitHub account again.")
	}

	// Call GitHub with the token...

	return httpx.Redirect("/repositories")
}
```

When you don't need to handle the failure, return it with `crypt.DecryptString(encrypted)`, and the request gets a server error instead.

<a name="encrypting-other-types"></a>
### Encrypting other types

To encrypt a value that isn't a string, such as a struct, use `encrypt`. It encrypts any value that implements `json.Marshaler`, as JSON, and `decrypt` turns it back into your type. This [social login](social-login.md) callback stores the tokens GitHub issues, in a nullable `github_token` column:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/auth/social"
	"github.com/deonthomasgy/laravel-go/framework/crypt"
	"github.com/deonthomasgy/laravel-go/framework/httpx"
)

func GitHubCallback(r *httpx.Request) *httpx.Response {
	socialUser, err := social.User(r.Context(), social.GitHub)
	if err != nil {
		return httpx.JSONError(err, 500)
	}

	githubToken, err := crypt.Encrypt(socialUser.Token)
	if err != nil {
		return httpx.JSONError(err, 500)
	}

	user := r.User()
	user.Update(r.Context(), map[string]any{"github_token": githubToken})

	return httpx.Redirect("/repositories")
}
```

When you read the column back, name the type that `decrypt` should return:

```go
if user.GitHubToken != nil {
	var token social.Token
	if err := crypt.Decrypt(*user.GitHubToken, &token); err != nil {
		return err
	}

	// Call GitHub with token.Access...
}
```

<a name="encrypting-model-columns"></a>
## Encrypting model columns

When storing sensitive values on a model, such as a third-party API token entered on a settings page, declare the field as `crypt.Encrypted[string]`. Laravel encrypts the value automatically on create and update, and decrypts it when loading the model so your application code works with plaintext while the database stores only ciphertext.

Ciphertext is longer than the value it encrypts, and its length varies, so give the column a `text` type in its migration, such as `table.String("github_token").Nullable()`. Then declare the field on the model:

```go
// app/models/user.go
package models

import "github.com/deonthomasgy/laravel-go/framework/crypt"

type User struct {
	ID          int64                    `json:"id" db:"id"`
	Name        string                   `json:"name" db:"name"`
	GitHubToken *crypt.Encrypted[string] `json:"-" db:"github_token"`
}
```

Like a [password hash](hashing.md), encrypted values stay off serialized responses by default. `Encrypted<T>` redacts its `Debug` output as `Encrypted([redacted])` and does not implement `json.Marshaler`, so models will not compile unless the field is marked ``json:"-"``. When a response explicitly needs the plaintext value, pass it manually.

A create or update accepts the plain value. For example, this handler stores an API token submitted from a settings form:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/httpx"
)

type GitHubToken struct {
	Token string `validate:"required"`
}

func Store(r *httpx.Request) *httpx.Response {
	var form GitHubToken
	if err := r.Validate(&form); err != nil {
		return httpx.JSONError(err, 422)
	}

	user := r.User()
	user.Update(r.Context(), map[string]any{"github_token": form.Token})

	return httpx.Redirect("/settings")
}
```

A loaded model holds the decrypted value. `crypt.Encrypted[string]` derefs to `string` (and `string`) and implements `AsRef<str>`, so you can pass it directly to functions expecting `string` or `string`:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/http/client"
	"github.com/deonthomasgy/laravel-go/framework/httpx"
)

func Sync(r *httpx.Request) *httpx.Response {
	user := r.User()
	if user.GitHubToken == nil {
		return httpx.Redirect("/settings")
	}

	resp, err := client.Get(r.Context(), "https://api.github.com/user/repos").
		Token(user.GitHubToken).
		Send()
	if err != nil {
		return httpx.JSONError(err, 500)
	}

	// ...

	return httpx.Redirect("/repositories")
}
```

Loading decrypts with your current key, then with each key in `APP_PREVIOUS_KEYS`. When no key decrypts a value, such as one you encrypted with a key you no longer have, the query fails with an error that names the column.

<a name="encrypted-lists-and-structs"></a>
### Lists and structs

To encrypt a list or a map, declare the field as `crypt.Encrypted[[]T]`, `crypt.Encrypted[map[string]any]`, or `crypt.Encrypted[any]`, and Laravel encrypts its JSON. This field holds a user's two-factor recovery codes:

```go
type RecoveryCodes struct {
	Codes crypt.Encrypted[[]string] `json:"-"`
}
```

A create or an update takes the plain list, as in `user.Update(ctx, map[string]any{"recovery_codes": codes})`, and the loaded field derefs to it, so `len(user.RecoveryCodes.Value())` counts the codes.

To encrypt a struct of your own, implementation [`json tag`](database.md#json-collections-and-identifiers) on it, as you would for a JSON column. Here, a project stores the URL and signing secret of a webhook it calls after each deployment:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/crypt"
)

type DeployHook struct {
	URL    string `json:"url"`
	Secret string `json:"secret"`
}

type Project struct {
	ID         int64                       `json:"id"`
	DeployHook crypt.Encrypted[DeployHook] `json:"-" db:"json"`
}

func Example(project *Project, url, secret string) error {
	hook := DeployHook{URL: url, Secret: secret}
	return project.Update(map[string]any{"deploy_hook": hook})
}
```

The [social login](social-login.md) `Token` type also works inside `Encrypted<Token>` for storing OAuth tokens. `crypt.Encrypted[string]` encrypts the raw string, while other types are serialized to JSON first.

<a name="querying-encrypted-columns"></a>
### Querying encrypted columns

Because encrypting the same value twice produces different ciphertexts, databases cannot filter directly by an encrypted value. As a result, typed columns like `"github_token"` do not expose value comparison methods (`Where("github_token", token)` will not compile), though `IsNull()` still works on `*T` columns. When you need to look up a record by a secret such as an API key, store a one-way [hash](hashing.md) alongside it in a separate indexed column and query that column instead.

<a name="re-encrypting-columns"></a>
### Re-encrypting columns with a new key

After [rotating your encryption key](#gracefully-rotating-encryption-keys), existing database rows remain encrypted under the old key until rewritten. Assigning the column in an update re-encrypts it with the current key, whereas leaving it unchanged skips writing. Check `UsesPreviousKey()` to identify rows that still need re-encryption before removing the old key from `APP_PREVIOUS_KEYS`:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/console"
	"github.com/deonthomasgy/laravel-go/app/models"
	"github.com/deonthomasgy/laravel-go/framework/orm"
)

// ReencryptTokens encrypts every user's GitHub token with the current key.
func ReencryptTokens(c *console.Console) error {
	ctx := c.Context()
	err := orm.Query[models.User]().
		WhereNotNull("github_token").
		ChunkById(ctx, 100, func(users []models.User) error {
			for _, user := range users {
				if user.GitHubToken != nil && user.GitHubToken.UsesPreviousKey() {
					user.Update(ctx, map[string]any{
						"github_token": user.GitHubToken.Value(),
					})
				}
			}
			return nil
		})

	if err != nil {
		return err
	}

	c.Success("Tokens re-encrypted.")
	return nil
}
```
