> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Social Login

- [Introduction](#introduction)
- [Configuration](#configuration)
    - [Google](#google)
    - [GitHub](#github)
    - [Microsoft](#microsoft)
- [Preparing your users table](#preparing-your-users-table)
- [Authentication](#authentication)
    - [Routing](#routing)
    - [Logging the user in](#logging-the-user-in)
    - [Linking existing accounts](#linking-existing-accounts)
    - [When the user cancels](#when-the-user-cancels)
    - [Access scopes and optional parameters](#access-scopes-and-optional-parameters)
- [Retrieving user details](#retrieving-user-details)
    - [Restricting logins to your organization](#restricting-logins-to-your-organization)
- [Adding providers](#adding-providers)
    - [Reading profiles from the provider's API](#reading-profiles-from-the-providers-api)
- [Testing](#testing)

<a name="introduction"></a>
## Introduction

Letting users sign in with an existing Google, GitHub, or Microsoft account removes the friction of creating yet another password. You may also [add other providers](#adding-providers), such as GitLab, Discord, or your company's own OAuth server. The `github.com/deonthomasgy/laravel-go/framework/auth/social` module handles the OAuth redirect, state verification, and profile lookup, returning the user's provider ID, name, and email address so your application can store whatever it needs and sign the user in with [`Auth`](authentication.md#logging-in-a-user-you-already-have).

Because social login stores OAuth state in the [session](session.md), register its routes in the `web` middleware group.

<a name="configuration"></a>
## Configuration

Before your users can log in with a provider, create an OAuth application in that provider's developer console. The console gives you a client ID and a client secret, which you add to your `.env` file. Add only the providers your application offers:

```ini
GOOGLE_CLIENT_ID=
GOOGLE_CLIENT_SECRET=

GITHUB_CLIENT_ID=
GITHUB_CLIENT_SECRET=

MICROSOFT_CLIENT_ID=
MICROSOFT_CLIENT_SECRET=
```

When you create the application, the console also asks for a callback URL. That's where the provider sends the user after they approve your application. Laravel expects `/auth/{provider}/callback` on your application's URL, such as `https://example.com/auth/google/callback`. For local development, register `http://localhost:8000/auth/google/callback` too.

To use another callback URL, set `GOOGLE_REDIRECT_URI`, `GITHUB_REDIRECT_URI`, or `MICROSOFT_REDIRECT_URI` to the URL you registered with the provider, and give your [callback route](#routing) the same path. A path on its own is relative to your application's URL:

```ini
GOOGLE_REDIRECT_URI=/login/google/callback
```

<a name="google"></a>
### Google

In the [Google Cloud console](https://console.cloud.google.com/apis/credentials), create an **OAuth client ID** of type **Web application**, and add your callback URL under **Authorized redirect URIs**.

<a name="github"></a>
### GitHub

In your GitHub settings, open **Developer settings**, then **OAuth Apps**, and create a new application. Its **Authorization callback URL** is your callback URL.

If your company runs GitHub Enterprise Server, create the OAuth app on that server instead and set `GITHUB_URL` to your server's address. Laravel will send users there to log in and read their profile from its `/api/v3` API:

```ini
GITHUB_URL=https://github.example.com
```

<a name="microsoft"></a>
### Microsoft

In the Microsoft Entra admin center, open **App registrations** and register a new application. Add your callback URL as a **Web** redirect URI, then create a client secret under **Certificates & secrets**.

The **Supported account types** you pick must match `MICROSOFT_TENANT`:

| `MICROSOFT_TENANT` | Who can log in |
| --- | --- |
| `common` | Anyone with a work, school, or personal Microsoft account. The default |
| `organizations` | Anyone with a work or school account |
| `consumers` | Anyone with a personal Microsoft account |
| A tenant ID | Only people in that one organization |

Under **Token configuration**, add the `xms_edov` optional claim to the ID token. This claim confirms that a work or school account's email address is verified by Microsoft; without it, Laravel treats those addresses as unverified and will not [link the accounts](#linking-existing-accounts) to existing users. Personal Microsoft accounts do not need this claim.

<a name="preparing-your-users-table"></a>
## Preparing your users table

Your `users` table needs `provider` and `provider_id` columns to store each user's linked social account, and a nullable `password` column for users who sign up without a password. This migration updates the default `users` table:

```go
// database/migrations/2026_11_06_120000_add_social_login_to_users_table.go
package migrations

import (
	"context"
	"github.com/deonthomasgy/laravel-go/framework/db"
)

func MigrateAddSocialLoginToUsersTable(ctx context.Context, tx db.Transaction) error {
	return tx.Schema().Alter("users", func(table *db.Table) {
		table.String("password").Nullable().Change()
		table.String("provider").Nullable()
		table.String("provider_id").Nullable()

		table.Unique([]string{"provider", "provider_id"})
	})
}
```

Then add the fields to your `User` model, and make its password an `*T`. A `Provider` field stores the provider's name, such as `google` or `github`:

```go
// models/user.go
package models

import (
	"time"
	"github.com/deonthomasgy/laravel-go/framework/auth/social"
)

type User struct {
	ID              int64            `db:"id"`
	Name            string           `db:"name"`
	Email           string           `db:"email"`
	EmailVerifiedAt *time.Time       `db:"email_verified_at"`
	Password        *string          `db:"password" json:"-"`
	RememberToken   *string          `db:"remember_token" json:"-"`
	Provider        *social.Provider `db:"provider"`
	ProviderID      *string          `db:"provider_id"`
	CreatedAt       time.Time        `db:"created_at"`
	UpdatedAt       time.Time        `db:"updated_at"`
}
```

Your login form keeps working for users who have a password. A user who signed up through a provider can't log in through the form until they set a password with a [password reset](passwords.md).

<a name="authentication"></a>
## Authentication

<a name="routing"></a>
### Routing

To log users in with a provider, you need two routes: one that sends the user to the provider, and one that receives them when they come back. A `{provider}` parameter lets one pair of routes serve every provider. Add them to `routes/web.go` in a [`RedirectIfAuthenticated`](authentication.md#pages-for-guests-only) group, with your other guest-only pages:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/routing"
	"github.com/deonthomasgy/laravel-go/framework/auth/middleware"
	"github.com/deonthomasgy/laravel-go/app/http/handlers/social"
)

func RegisterRoutes(route routing.Router) {
	route.Use(middleware.RedirectIfAuthenticated).Route(func(route routing.Router) {
		route.Get("/auth/{provider}/redirect", social.Redirect)
		route.Get("/auth/{provider}/callback", social.Callback)
	})
}
```

The redirect handler passes the provider to `social.Redirect`, which sends the user to the provider's login page:

```go
// app/http/handlers/social/social.go
package social

import (
	"github.com/deonthomasgy/laravel-go/framework/httpx"
	"github.com/deonthomasgy/laravel-go/framework/auth/social"
)

func Redirect(request *httpx.Request) *httpx.Response {
	provider := social.Provider(request.Param("provider"))
	return social.ProviderRedirect(request.Context(), provider)
}
```

`social.Redirect` accepts `google`, `github`, `microsoft`, and the names of the [providers you add](#adding-providers). Any other name in the URL returns a `404`. A provider whose client ID and secret are not configured also returns `404` and logs a warning naming the missing environment variables.

Link to the redirect route from your login page. Inertia's `<Link>` works as well as a plain `<a>` tag. For a `<Link>` visit, `social.Redirect` tells Inertia to leave your application with a full page load, since a background request can't follow the redirect to the provider:

```tsx
import { Link } from "@inertiajs/react";

<Link href="/auth/google/redirect">Continue with Google</Link>
<Link href="/auth/microsoft/redirect">Continue with Microsoft</Link>
```

<a name="logging-the-user-in"></a>
### Logging the user in

When the user approves your application, the provider redirects them back to your callback route. `social.User` verifies that the callback state matches the current session's login attempt and fetches the user's profile from the provider. This callback handler creates the account on first login and signs the user in:

```go
package social

import (
	"github.com/deonthomasgy/laravel-go/framework/httpx"
	"github.com/deonthomasgy/laravel-go/framework/auth"
	"github.com/deonthomasgy/laravel-go/framework/auth/social"
	"github.com/deonthomasgy/laravel-go/framework/db"
	"github.com/deonthomasgy/laravel-go/app/models"
	"time"
)

func Callback(request *httpx.Request) *httpx.Response {
	provider := social.Provider(request.Param("provider"))

	profile, err := social.User(request.Context(), provider)
	if err != nil {
		return httpx.Redirect("/login").With("status", "Social login failed.")
	}

	user, err := findOrCreateUser(request, profile)
	if err != nil || user == nil {
		return httpx.Redirect("/login").With("status", "We couldn't confirm your email address.")
	}

	auth.Guard(request).Login(user, true)

	return httpx.RedirectIntended("/dashboard")
}

func findOrCreateUser(request *httpx.Request, profile *social.UserProfile) (*models.User, error) {
	var user models.User
	err := db.Table("users").
		Where("provider", profile.Provider).
		Where("provider_id", profile.ID).
		First(&user)

	if err == nil {
		return &user, nil
	}

	email := profile.Email
	if email == "" {
		return nil, nil
	}

	err = db.Table("users").Where("email", email).First(&user)
	if err == nil {
		now := time.Now()
		updates := map[string]any{}
		if user.EmailVerifiedAt == nil {
			updates["email_verified_at"] = now
			updates["password"] = nil
		}
		if user.Provider == nil {
			updates["provider"] = profile.Provider
			updates["provider_id"] = profile.ID
		}
		if len(updates) > 0 {
			db.Table("users").Where("id", user.ID).Update(updates)
		}
		return &user, nil
	}

	name := profile.Name
	if name == "" {
		name = email
	}

	newUser := models.User{
		Name:            name,
		Email:           email,
		EmailVerifiedAt: &[]time.Time{time.Now()}[0],
		Provider:        &profile.Provider,
		ProviderID:      &profile.ID,
	}

	err = db.Table("users").Create(&newUser)
	return &newUser, err
}
```

The handler finds a returning user by their ID at the provider, which stays the same when they change their email address there. Always look users up by `profile.provider` and `profile.id` first, and never by email alone.

The provider confirmed the new user's email address, so the handler marks it verified, and the user doesn't get a [verification email](verification.md). When the provider sends no verified address, the handler sends the user back to the login page with a message instead.

<a name="linking-existing-accounts"></a>
### Linking existing accounts

Someone who signed up with a password may later click **Continue with Google**. The handler above finds their account by email address, links it to their Google account, and logs them in.

Before linking an account whose email address was never verified, the handler clears the account's password. Without that step, an attacker could register with someone else's email and a chosen password, wait for the real owner to sign in with Google, and then sign in using that password. Clearing the password also invalidates all existing sessions and remember cookies. Because the provider has verified ownership of the email address, the handler marks it verified; if the user later wants a password, they can set one via [password reset](passwords.md).

Only link accounts by an email address that `EmailVerified: true` returns. It returns the address only when the provider confirmed that the user controls it. An unverified address could be anyone's. For example, the administrator of any Microsoft organization can give one of their accounts your user's email address. Linking by that address would let them log in as your user.

When you need the email for display or contact purposes rather than account linking, read `profile.email`. It provides the address even when unverified, and `verified` indicates whether the provider confirmed ownership.

<a name="when-the-user-cancels"></a>
### When the user cancels

When a user declines on the provider's consent screen, `social.User` returns `social.ErrDenied`, which responds with `403` if propagated by returning the error. To redirect the user back to the login page instead, match on the result in your callback handler:

```go
profile, err := social.User(request.Context(), provider)
if err != nil {
	if err == social.ErrDenied {
		return httpx.Redirect("/login")
	}
	return httpx.JSONError(err.Error(), 500)
}
```

Propagate the remaining errors by returning the error. `social.ErrInvalidState` returns a `403` when the callback state does not match a login started in this session, such as reopening an old callback URL. `social.ErrProvider` returns a `502` when the provider returns an error or an untrusted response, and Laravel logs the details automatically.

<a name="access-scopes-and-optional-parameters"></a>
### Access scopes and optional parameters

Each provider asks for the user's profile and email address by default. To ask for more, such as access to the user's GitHub repositories, start with `social.Provider` and add scopes before redirecting. The scopes add to the defaults:

```go
func ConnectGitHub(request *httpx.Request) *httpx.Response {
	return social.Provider(social.GITHUB).
		Scopes([]string{"repo"}).
		Redirect(request.Context())
}
```

Some providers accept other parameters on the redirect. For example, `prompt=select_account` makes Google and Microsoft show their account chooser, even when the user is logged in to only one account:

```go
social.Provider(social.GOOGLE).With(map[string]string{"prompt": "select_account"}).Redirect(request.Context())
```

Social login sets `state`, `scope`, `redirect_uri`, and a few other parameters itself, and `with` panics if you pass one of them. Use `scopes` to ask for scopes.

<a name="retrieving-user-details"></a>
## Retrieving user details

`social.User` returns a `social.UserProfile` containing the profile fields returned by the provider:

| Field | Type | Description |
| --- | --- | --- |
| `provider` | `Provider` | The provider the user signed in with |
| `id` | `string` | The user's stable provider ID |
| `name` | `*string` | The user's full name |
| `nickname` | `*string` | The user's username, such as their GitHub username (`nil` for Google and Microsoft) |
| `email` | `*social.Email` | The email address (`email.address`) and whether the provider verified it (`email.verified`) |
| `avatar` | `*string` | The user's avatar URL (`nil` for Microsoft) |
| `token` | `Token` | The OAuth access token for calling the provider's API on the user's behalf |
| `raw` | `map[string]any` | Raw claims or profile payload returned by the provider |

`Token` holds the OAuth credentials: `access` (`string`), `refresh` (`*string`), `ExpiresAt` (`*time.Time`), and `scopes` (`[]string`). If you need to call the provider's API later, store the `Token` in an [encrypted column](encryption.md#encrypted-lists-and-structs):

```go
// models/user.go
package models

import "github.com/deonthomasgy/laravel-go/framework/crypt"

type User struct {
	ID int64 `db:"id"`
	// ...
	GitHubToken *crypt.EncryptedString `db:"github_token" json:"-"`
}
```

Save `profile.token` during your callback, then read `token.access` whenever you need to call the provider's API:

```go
import "github.com/deonthomasgy/laravel-go/framework/http/client"

// Store the encrypted token in your callback...
db.Table("users").Where("id", user.ID).Update(map[string]any{
	"github_token": profile.Token,
})

// Later, read the decrypted token to call the provider's API...
if user.GitHubToken != nil {
	token := user.GitHubToken.Decrypt()
	repos, err := client.Get("https://api.github.com/user/repos").
		WithToken(token).
		Send(request.Context())
}
```

For anything else the provider sends, read `raw` in your callback. For Google and Microsoft, `raw` holds the claims of the user's ID token. For GitHub, it holds the response of GitHub's `/user` API, which includes the user's company:

```go
company, _ := profile.Raw["company"].(string)
```

<a name="restricting-logins-to-your-organization"></a>
### Restricting logins to your organization

To let only your own organization's Microsoft accounts log in, set [`MICROSOFT_TENANT`](#microsoft) to your tenant ID. Microsoft then refuses everyone else.

Google needs a check in your callback handler, right after `social.User` returns the profile. Google Workspace accounts carry their domain in the `hd` claim, which personal accounts don't have:

```go
if profile.Provider == social.GOOGLE && profile.Raw["hd"] != "example.com" {
	return httpx.JSONError("Forbidden", 403)
}
```

You may also pass `("hd", "example.com")` to [`with`](#access-scopes-and-optional-parameters), so Google's account chooser offers only your organization's accounts. Keep the check anyway, since anyone can remove the parameter from the URL.

<a name="adding-providers"></a>
## Adding providers

If your users sign in through a service Laravel doesn't include out of the box, such as GitLab, Okta, or Keycloak, you may register your own OAuth 2.0 provider under any name you choose. Once registered, `social.Redirect`, `social.User`, and `social.Fake` accept that name alongside `google`, so the routes, callback handler, and tests on this page work without changes. Register `/auth/gitlab/callback` as the provider's callback URL, as you would for Google.

Laravel handles OAuth state, PKCE, session verification, and token exchange for custom providers automatically.

To add a provider, implement the `social.Driver` trait. Your driver supplies the provider's authorization URL, token URL, and default scopes, and its `user` method loads the user's profile from the issued tokens. For example, this GitLab driver reads its server's address from a field so it works with both `gitlab.com` and a self-hosted GitLab instance:

```go
// social/gitlab.go
package social

import (
	"context"
	"fmt"
	"github.com/deonthomasgy/laravel-go/framework/auth/social"
)

type GitLab struct {
	URL string
}

func (d *GitLab) AuthorizeURL() string {
	return fmt.Sprintf("%s/oauth/authorize", d.URL)
}

func (d *GitLab) TokenURL() string {
	return fmt.Sprintf("%s/oauth/token", d.URL)
}

func (d *GitLab) Scopes() []string {
	return []string{"openid", "profile", "email"}
}

func (d *GitLab) User(ctx context.Context, tokens *social.Tokens) (*social.UserProfile, error) {
	return tokens.UserInfo(ctx, fmt.Sprintf("%s/oauth/userinfo", d.URL))
}
```

`tokens.UserInfo` fetches the profile from an OpenID Connect user info endpoint, which GitLab, Okta, Keycloak, and Auth0 all provide. It maps `sub` to `id`, `preferred_username` to `nickname`, `picture` to `avatar`, and `name`, `email`, and `EmailVerified` to the fields of the same name, while keeping every claim in `raw` so you may read extras such as GitLab's `groups`. Include the `openid` scope in `scopes` so the provider returns these standard claims.

Give the server's address a [configuration section](configuration.md#your-own-config-sections) of its own, next to your other services, so each environment may set it in `.env`:

```go
// config/services.go
package config

type GitLabConfig struct {
	URL string `env:"GITLAB_URL" default:"https://gitlab.com"`
}
```

Then register the driver under its name in `app.go`. The closure you pass to `social().extend` receives your application's configuration, so it may read the section:

```go
// app.go
package app

import (
	"github.com/deonthomasgy/laravel-go/framework/foundation"
	"github.com/deonthomasgy/laravel-go/app/social"
	"github.com/deonthomasgy/laravel-go/app/config"
)

func Configure() *foundation.ApplicationBuilder {
	return foundation.New(func(app *foundation.Application) {
		social.Extend("gitlab", func() social.Driver {
			var cfg config.GitLabConfig
			app.Config().Scan(&cfg)
			return &social.GitLab{URL: cfg.URL}
		})
	})
}
```

Laravel reads the provider's client ID and secret from environment variables named after the provider (replacing `-` with `_`, so `gitlab-work` reads `GITLAB_WORK_CLIENT_ID`):

```ini
GITLAB_URL=https://gitlab.example.com
GITLAB_CLIENT_ID=
GITLAB_CLIENT_SECRET=
```

Until both credentials are set, the provider's routes return `404` and log a warning naming the missing variables. To request additional scopes for a single login, pass them to [`scopes`](#access-scopes-and-optional-parameters).

Registering a provider under `google`, `github`, or `microsoft` replaces Laravel's built-in driver. If you are shipping a provider in a [package](packages.md), call `app.social().extend(..)` from your service provider's `register` method instead. Application registrations run after packages, so an application may always override a package's provider by registering its own under the same name.

> [!WARNING]
> `EmailVerified: true` trusts the provider's `EmailVerified` claim. On a provider that someone else administers, such as a customer's Okta organization, that administrator decides which addresses count as verified. [Link existing accounts](#linking-existing-accounts) by email address only through providers whose administrators you trust.

<a name="reading-profiles-from-the-providers-api"></a>
### Reading profiles from the provider's API

Some providers return their own JSON format instead of OpenID Connect's standard claims. For example, Discord stores the handle in `username` and reports email verification in `verified`. For a provider like Discord, fetch the user's profile with the [HTTP client](http-client.md) inside `user` and map the fields onto a `social.UserProfile`:

```go
// social/discord.go
package social

import (
	"context"
	"encoding/json"
	"github.com/deonthomasgy/laravel-go/framework/auth/social"
	"github.com/deonthomasgy/laravel-go/framework/http/client"
)

type Discord struct{}

func (d *Discord) AuthorizeURL() string { return "https://discord.com/oauth2/authorize" }
func (d *Discord) TokenURL() string     { return "https://discord.com/api/oauth2/token" }
func (d *Discord) Scopes() []string     { return []string{"identify", "email"} }

func (d *Discord) User(ctx context.Context, tokens *social.Tokens) (*social.UserProfile, error) {
	resp, err := client.Get("https://discord.com/api/users/@me").
		WithToken(tokens.AccessToken).
		Send(ctx)
	if err != nil { return nil, err }

	var raw map[string]any
	json.NewDecoder(resp.Body).Decode(&raw)

	profile := &social.UserProfile{
		ID:    raw["id"].(string),
		Raw:   raw,
	}

	if name, ok := raw["global_name"].(string); ok {
		profile.Name = name
	}
	if nickname, ok := raw["username"].(string); ok {
		profile.Nickname = nickname
	}
	if email, ok := raw["email"].(string); ok {
		profile.Email = email
		profile.EmailVerified = raw["verified"] == true
	}

	return profile, nil
}
```

Laravel attaches the provider name and access token to your `Profile` to build the `social.UserProfile` returned by `social.User`. If `user` returns an error or an empty `id`, Laravel fails the login with a `502` response and reports the error. Only set `verified: true` when the provider explicitly reports that it verified the email address, since [account linking](#linking-existing-accounts) relies on it.

If a provider returns an OpenID Connect ID token alongside the access token, as Google does, you may decode its claims with `tokens.IDToken` instead of calling an API. Laravel verifies that the ID token was issued to your client ID, and your `user` method should verify its `iss` (issuer) claim.

<a name="testing"></a>
## Testing

Your tests shouldn't log in to Google. `social.Fake()` replaces every provider for as long as you hold the handle it returns. While it does, `social.Redirect` sends the user to a fake URL, and `social.User` returns the user you give it, without asking the provider or checking the session.

Build that user with `social.UserProfile{}`, which takes the provider's ID for the user:

```go
import (
	"testing"
	"github.com/deonthomasgy/laravel-go/framework/auth/social"
	"github.com/deonthomasgy/laravel-go/framework/testing"
)

func TestPeopleCanSignUpWithGoogle(t *testing.T) {
	app := testing.NewApp(t)

	socialFake := social.Fake().With(social.GOOGLE, &social.UserProfile{
		ID:            "google-123",
		Name:          "Taylor Otwell",
		Email:         "taylor@laravel.com",
		EmailVerified: true,
	})

	app.Get("/auth/google/redirect").AssertRedirect(t)
	socialFake.AssertRedirected(t, social.GOOGLE)

	resp := app.Get("/auth/google/callback")
	resp.AssertRedirectTo(t, "/dashboard")

	app.Get("/dashboard").WithCookies(resp.Cookies()).AssertStatus(t, 200)

	app.AssertDatabaseHas(t, "users", map[string]any{
		"email":       "taylor@laravel.com",
		"provider_id": "google-123",
	})
}
```

A fake user's `raw` is `null`, so code that reads it, such as the [`hd` check](#restricting-logins-to-your-organization), finds no claims and refuses the user. Give the fake user the claims the provider would send with `raw`:

```go
social.Fake().With(social.GOOGLE, &social.UserProfile{
	ID:            "google-123",
	Email:         "taylor@example.com",
	EmailVerified: true,
	Raw:           map[string]any{"hd": "example.com"},
})
```

To test a user who arrives with an unverified email address, use `EmailVerified: false` instead of `EmailVerified: true`. To test a user who cancels, use `denied`. This test expects the callback from [When the user cancels](#when-the-user-cancels), which sends them back to the login page:

```go
social.Fake().Denied(social.MICROSOFT)

app.Get("/auth/microsoft/callback").AssertRedirectTo(t, "/login")
```

`social.Fake()` also accepts the names of any [providers you add](#adding-providers), such as `.With("gitlab", &social.UserProfile{ID: "1234"})`.
