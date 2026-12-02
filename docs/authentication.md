> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Authentication

- [Introduction](#introduction)
- [Setting up](#setting-up)
    - [Your user type](#your-user-type)
    - [Registering the session guard](#registering-a-guard)
    - [Marking pages](#marking-pages)
- [Logging users in](#logging-users-in)
    - [Attempting a login](#attempting-a-login)
    - [Throttling login attempts](#throttling-login-attempts)
    - [Remembering users](#remembering-users)
    - [Logging in a user you already have](#logging-in-a-user-you-already-have)
    - [Handling a failed login yourself](#handling-a-failed-login-yourself)
- [Retrieving the logged-in user](#retrieving-the-logged-in-user)
- [Protecting routes](#protecting-routes)
    - [Redirecting guests](#redirecting-guests)
    - [Pages for guests only](#pages-for-guests-only)
- [Logging out](#logging-out)
    - [Logging out other devices](#logging-out-other-devices)
- [Changing a password](#changing-a-password)
- [Stateless authentication](#request-guards)
- [Testing](#testing)

<a name="introduction"></a>
## Introduction

Laravel provides built-in authentication backed by [sessions](session.md) and "remember me" cookies, along with [password resets](passwords.md) and [email verification](verification.md), while letting your application control its own login pages and forms. If you want users to sign in with Google, GitHub, or Microsoft, check out the [Social login](social-login.md) guide.

Authentication works through a "guard" and a "user provider". The guard identifies the user for each incoming request, while the provider loads that user from storage, typically your `users` table. The built-in session guard uses the session cookie on `web` routes; for token-based APIs, you can define a [request guard](#request-guards).

Once authentication determines who the user is, [authorization](authorization.md) decides which actions they are permitted to perform.

<a name="setting-up"></a>
## Setting up

New applications include a `User` model, a `users` migration, and the session guard registered in `main.go`, while leaving login, registration, and logout routes up to your application. The sections below walk through each piece so you can customize them, such as signing users in by username instead of email.

<a name="your-user-type"></a>
### Your user type

Your user is a [model](models.md) that implements `Authenticatable`. The implementation reads the user's ID, password hash, and remember token from the `id`, `password`, and `RememberToken` fields. The default `User` model in `app/models/user.go` looks like this:

```go
type User struct {
	ID              int64      `db:"id" json:"id"`
	Name            string     `db:"name" json:"name"`
	Email           string     `db:"email" json:"email"`
	EmailVerifiedAt *time.Time `db:"email_verified_at" json:"email_verified_at"`
	Password        string     `db:"password" json:"-"`
	RememberToken   *string    `db:"remember_token" json:"-"`
	CreatedAt       time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt       time.Time  `db:"updated_at" json:"updated_at"`
}
```

Neither `PasswordHash` nor `RememberToken` implements `json.Marshaler`, so `User` compiles only once you skip both fields. That way, neither the password hash nor the remember token can leak into a page or JSON response.

Users log in with their email address. To log them in by another column, such as a username, mark its field with `auth:"username"`.

The `users` table needs a `password` column and a nullable `RememberToken` column. The default migration creates both:

```go
schema.Create(ctx, "users", func(table *schema.Blueprint) {
	table.ID()
	table.String("name")
	table.String("email").Unique()
	table.Timestamp("email_verified_at").Nullable()
	table.String("password")
	table.RememberToken()
	table.Timestamps()
})
```

<a name="registering-a-guard"></a>
### Registering the session guard

The session guard keeps the logged-in user's ID in the session, and asks a provider for the user on each request. When your users are a model, the provider is `model.Users`, which finds them with the model's queries. Register the guard with it in `main.go`:

```go
foundation.New(func(app *foundation.Application) {
	app.WithAuth(func(config *auth.Config) {
		config.Session(model.Users[*models.User]{})
	})
})
```

`model.Users` looks up users by their email address (or whichever column is marked `auth:"username"`). If you need to block specific accounts from accessing your application, such as suspended users, you can reject their requests in a [middleware](middleware.md) or check their account status during [login](#handling-a-failed-login-yourself).

An application registers a single session guard for one user type. For roles such as administrators, store the role on your `User` model and check it in a [policy](authorization.md).

<a name="marking-pages"></a>
### Marking pages

Laravel needs to know which routes serve a few core authentication pages so it can redirect guests to your login form and generate password reset or email verification links. Annotate each corresponding handler with `auth.Page("auth/VerifyEmail")`:

```go
func ShowLogin(request *httpx.Request) *httpx.Response {
	return inertia.Render(request, "auth/Login", inertia.Props{})
}
```

The attribute doesn't change the handler, so you route it and link to it as usual. You do not need to mark every page; only annotate the ones your application actually uses (for example, omit `VerificationNotice` and `VerifyEmail` if your application does not require email verification):

| Attribute | Page | Who sends users there |
| --- | --- | --- |
| `auth.Page("auth/Login")` | The login page | [`Authenticate`](#redirecting-guests), for guests |
| `inertia.Page("Home")` | The logged-in user's home, such as a dashboard | [`RedirectIfAuthenticated`](#pages-for-guests-only), for logged-in users |
| `auth.Page("auth/ResetPassword")` | The form that sets a new password | The link in [password reset emails](passwords.md#sending-reset-links) |
| `auth.Page("auth/VerifyEmail")` | The page that asks the user to verify their email | [`RequireVerifiedEmail`](verification.md#requiring-a-verified-email), for users who haven't |
| `auth.Page("auth/VerifyEmail")` | The handler that verifies the email | The link in [verification emails](verification.md#sending-verification-links) |

<a name="logging-users-in"></a>
## Logging users in

Users log in through a form on your login page. The handler that the form posts to checks the user's email and password, then stores the user in the session, so your handlers can retrieve them on later requests.

<a name="attempting-a-login"></a>
### Attempting a login

In that handler, take `Auth<User>` as an argument and call `attempt` with the email and password from the form. It finds the user, checks the password, and logs them in:

```go
type Login struct {
	Email    string `validate:"required,email" transform:"lowercase"`
	Password string `validate:"required"`
	Remember bool   `json:"remember"`
}

func LoginHandler(request *httpx.Request) *httpx.Response {
	var form Login
	if err := request.Validate(&form); err != nil {
		return httpx.JSONError(err, 422)
	}

	if err := auth.Attempt(request, form.Email, form.Password, auth.WithRemember(form.Remember)); err != nil {
		return httpx.JSONError(err, 401)
	}

	return httpx.RedirectIntended(request, "dashboard.show")
}
```

The form declares its `password` field as `string` rather than a `string`. A `Password` keeps the plain-text password out of your logs, and fails validation on the field when a password is too long to hash. To learn more, check out the hashing guide's section on [password fields](hashing.md#password-fields).

When the email or password is wrong, `attempt` returns a [validation](validation.md) error. The browser goes back to the form with "These credentials do not match our records." on the `email` field, and a JSON client gets a `422`. If `User` marks a field `auth:"username"`, the error goes on that field instead, so give the form field the same name.

On success, `attempt` regenerates the session ID, stores the user in the session, and returns the user. `httpx.RedirectIntended` sends the user back to the URL they originally tried to visit before [`Authenticate`](#redirecting-guests) redirected them to login, falling back to the route you specify.

Laravel hashes passwords using Bcrypt. When you raise `auth.BcryptRounds`, `attempt` automatically rehashes the user's password with the new work factor on their next login, as [Hashing](hashing.md#determining-if-a-password-needs-to-be-rehashed) describes.

<a name="throttling-login-attempts"></a>
### Throttling login attempts

Throttle your login handler so an attacker can't try thousands of passwords a minute. To count only failed attempts and clear the counter once the user signs in, extract `ValidRequest<Login>` so you have the client's IP address, check the [rate limit](rate-limiting.md#counting-only-some-attempts) before calling `attempt`, and call `hit` only on failure:

```go
func LoginHandler(request *httpx.Request) *httpx.Response {
	limit := ratelimit.PerMinute(5)
	key := fmt.Sprintf("login:%s|%s", strings.ToLower(request.Input("email")), request.IP())

	if err := ratelimit.Check(request.Context(), key, limit); err != nil {
		return httpx.JSONError(err, 429)
	}

	if err := auth.Attempt(request, request.Input("email"), request.Input("password")); err != nil {
		ratelimit.Hit(request.Context(), key, limit)
		return httpx.JSONError(err, 401)
	}

	ratelimit.Clear(request.Context(), key)

	return httpx.RedirectIntended(request, "dashboard.show")
}
```

<a name="remembering-users"></a>
### Remembering users

Many applications show a "remember me" checkbox on their login form. Pass its boolean value to `remember` when calling `attempt`:

```go
auth.Attempt(request, form.Email, form.Password, auth.WithRemember(form.Remember))
```

A remembered user receives an encrypted cookie that lasts 400 days. After their session expires, the cookie signs them back in automatically on their next visit.

<a name="logging-in-a-user-you-already-have"></a>
### Logging in a user you already have

To log in a user without checking a password, such as immediately after registration, pass them to `login`:

```go
type SignUp struct {
	Name     string `validate:"required,max=255"`
	Email    string `validate:"required,email,unique=users,email" transform:"lowercase"`
	Password string `validate:"required,password,confirmed"`
}

func SignUpHandler(request *httpx.Request) *httpx.Response {
	var form SignUp
	if err := request.Validate(&form); err != nil {
		return httpx.JSONError(err, 422)
	}

	user, err := models.User{Name: form.Name, Email: form.Email, Password: form.Password}.Save(request.Context())
	if err != nil {
		return httpx.JSONError(err, 500)
	}

	auth.Login(request, user)

	return httpx.Redirect(request, "dashboard.show")
}
```

`Create` hashes the password for you, so the plain text never reaches your database. `login` also takes `.remember(true)`.

On PostgreSQL and SQLite, text comparisons are case-sensitive, so `Taylor@example.com` and `taylor@example.com` don't match during sign-up or login. Adding `transform:"lowercase"` normalizes the email address before `unique:"users,email"` and `attempt` run. To learn more, check out the validation guide's section on [transforming input fields](validation.md#transforming-input-fields).

<a name="handling-a-failed-login-yourself"></a>
### Handling a failed login yourself

Internally, `attempt` calls `validate` followed by `login`. When you want custom behavior on failure, call both methods yourself: `validate` checks the email and password and returns `*models.User` without signing the user in.

For example, suppose your `users` table has a nullable `SuspendedAt` column. This handler for the `Login` form [above](#attempting-a-login) logs failed attempts and informs suspended users why their account is locked:

```go
func LoginHandler(request *httpx.Request) *httpx.Response {
	user, err := auth.Validate(request.Context(), request.Input("email"), request.Input("password"))
	if err != nil {
		log.Printf("failed login: %s", request.Input("email"))
		return httpx.JSONError(map[string]string{"email": "These credentials do not match our records."}, 422)
	}

	if user.SuspendedAt != nil {
		return httpx.JSONError(map[string]string{"email": "This account has been suspended."}, 422)
	}

	auth.Login(request, user, auth.WithRemember(request.Bool("remember")))

	return httpx.RedirectIntended(request, "dashboard.show")
}
```

<a name="retrieving-the-logged-in-user"></a>
## Retrieving the logged-in user

For handlers that require an authenticated user, extract `Authenticated<User>`, which dereferences directly to your `User` model:

```go
func Show(request *httpx.Request) *httpx.Response {
	user := auth.User(request)
	return inertia.Render(request, "Dashboard", inertia.Props{"name": user.Name})
}
```

If a guest hits the route, Laravel redirects them to the login page (or responds with `401` for JSON requests) before the handler runs, matching the [`Authenticate`](#redirecting-guests) middleware.

For routes accessible to both guests and signed-in users, extract `Auth<User>` and call `auth.User(request)`, which returns `*models.User`:

```go
func Home(request *httpx.Request) *httpx.Response {
	var name *string
	if user := auth.User(request); user != nil {
		name = &user.Name
	}

	return inertia.Render(request, "Home", inertia.Props{"name": name})
}
```

`Auth<User>` also provides `check()` (returning a `bool`) and `id()` (returning `*int64`), and works anywhere extractors are supported, including [middleware](middleware.md):

```go
if auth.Check(request) {
	// The user is logged in...
}

if userID := auth.ID(request); userID != nil {
	// ...
}
```

When you have a `&Request` without extractors, such as inside your Inertia middleware's [`share`](inertia.md#shared-data) method, call `request.user()` with an explicit type annotation:

```go
func (m *HandleInertiaRequests) Share(request *httpx.Request) inertia.Props {
	return inertia.Props{
		"user": auth.User(request),
	}
}
```

If you only need to check whether someone is signed in without loading the model, call `request.authenticated()`, which returns a `bool` without requiring a type parameter:

```go
if auth.Check(request) {
	// ...
}
```

Laravel caches the resolved user for the duration of the request, so `Auth`, `Authenticated`, `request.user()`, and `request.authenticated()` all share the same lookup.

<a name="protecting-routes"></a>
## Protecting routes

The `Authenticate` middleware lets only logged-in users through. Attach it to a group of routes in your route file:

```go
func RegisterRoutes(router routing.Router) {
	router.Group(func(r routing.Router) {
		r.Use(auth.Authenticate)
		r.Get("/dashboard", dashboard.Show)
		r.Get("/settings", settings.Show)
	})
}
```

<a name="redirecting-guests"></a>
### Redirecting guests

`Authenticate` sends a guest to the [login page](#marking-pages). If the guest was visiting a page with `GET`, the session stores that URL so `httpx.RedirectIntended` can redirect them back after logging in. A request expecting JSON, or an application without a login page, receives a `401` instead.

<a name="pages-for-guests-only"></a>
### Pages for guests only

The `RedirectIfAuthenticated` middleware sends logged-in users to the [home page](#marking-pages), or else to `/`. Use it for pages that only guests need, such as the login page:

```go
router.Group(func(r routing.Router) {
	r.Use(auth.RedirectIfAuthenticated)
	r.Get("/login", auth.ShowLogin)
	r.Post("/login", auth.Login)
})
```

<a name="logging-out"></a>
## Logging out

To log the user out, call `logout`. It clears the session, regenerates the session ID and CSRF token, and invalidates the user's "remember me" cookies across all devices:

```go
func Logout(request *httpx.Request) *httpx.Response {
	auth.Logout(request)

	inertia.ClearHistory(request)

	return httpx.Redirect(request, "/")
}
```

After a logout, the browser's back button can still show pages the user saw while logged in. With [Inertia](inertia.md#history-encryption), turn on history encryption in your Inertia middleware, and call `ClearHistory` when the user logs out, as above. The back button then can't restore those pages:

```go
func (m *HandleInertiaRequests) Configure(config *inertia.Config) {
	config.EncryptHistory = true
}
```

<a name="logging-out-other-devices"></a>
### Logging out other devices

To sign a user out of their other active sessions without logging out their current device, confirm their current password and pass it to `UpdatePassword`:

```go
type LogoutOtherDevices struct {
	Password string `validate:"required,current_password"`
}

func LogoutOtherDevicesHandler(request *httpx.Request) *httpx.Response {
	var form LogoutOtherDevices
	if err := request.Validate(&form); err != nil {
		return httpx.JSONError(err, 422)
	}

	auth.UpdatePassword(request.Context(), form.Password)

	return httpx.RedirectBack(request).With("status", "You're logged out on your other devices.")
}
```

Under the hood, Laravel stores a signed fingerprint of the user's password hash in each session and "remember me" cookie and verifies it on every request. Because Bcrypt generates a new random salt every time it hashes a password, calling `UpdatePassword` produces a different stored hash even for the same password. Laravel refreshes the fingerprint on the current device (keeping it signed in), while every other device's session and "remember me" cookie fails the fingerprint check on its next request and is automatically logged out.

<a name="changing-a-password"></a>
## Changing a password

To change the logged-in user's password, call `UpdatePassword`. It hashes the password, stores the hash, and keeps the current device logged in. Ask for the current password too, so someone who finds the user's laptop unlocked can't take over the account:

```go
type UpdatePassword struct {
	CurrentPassword string `validate:"required,current_password"`
	Password        string `validate:"required,password,confirmed"`
}

func Update(request *httpx.Request) *httpx.Response {
	var form UpdatePassword
	if err := request.Validate(&form); err != nil {
		return httpx.JSONError(err, 422)
	}

	auth.UpdatePassword(request.Context(), form.Password)

	return httpx.RedirectBack(request).With("status", "Password updated.")
}
```

Changing a password logs the user out of every other session and "remember me" cookie, including any an attacker is using. This happens whenever the stored hash changes, even when you store it another way, such as from a console command.

<a name="request-guards"></a>
## Stateless authentication

API clients, such as mobile apps or other servers, typically authenticate each request with a bearer token, API key header, or signed credential instead of a session cookie. To authenticate stateless requests, implement `RequestGuard` on a [service](container.md). Its `user` method inspects the incoming `Request` and returns the matching user, or `nil` if the request cannot be authenticated.

Store a hash of each API token rather than the plaintext token so a database leak does not expose live credentials. Suppose your `users` table has an `ApiToken` column holding a SHA-256 hash computed with the [`sha2`](https://pkg.go.dev/crypto/sha256) and [`hex`](https://pkg.go.dev/encoding/hex) packages, installed with `go add sha2 hex`. This guard, in `app/http/guards.go`, reads the bearer token from the `Authorization: Bearer` header:

```go
type ApiTokens struct{}

func (g ApiTokens) User(request *httpx.Request) (*models.User, error) {
	token := request.BearerToken()
	if token == "" {
		return nil, nil
	}

	hash := sha256.Sum256([]byte(token))
	tokenHash := hex.EncodeToString(hash[:])

	return models.User{}.FirstWhere("api_token", "=", tokenHash)
}
```

To protect routes with the guard, use `auth.AuthenticateVia`, which runs the guard for each request:

```go
router.Group(func(r routing.Router) {
	r.Use(auth.AuthenticateVia(ApiTokens{}))
	r.Get("/me", users.Me)
})
```

If the guard returns `nil`, Laravel returns the same unauthenticated response as `Authenticate`: `401` for JSON requests, or a redirect to the login page for browser requests. Otherwise, `Authenticated<User>`, `Auth<User>`, and `request.user()` resolve to the authenticated user:

```go
func Me(request *httpx.Request) *httpx.Response {
	return httpx.JSON(auth.User(request))
}
```

A request guard needs no session, so it works on routes in the `api` group. Because there's no session there, `login`, `attempt`, `logout`, and `UpdatePassword` return a server error on those routes.

<a name="testing"></a>
## Testing

To send a test request as a logged-in user, use `ActingAs`:

```go
func TestDashboardGreetsUser(t *testing.T, app *foundation.Application) {
	user := models.UserFactory().Create()

	testing.Get("/dashboard").
		ActingAs(user).
		Run(app).
		AssertOK().
		AssertSee(fmt.Sprintf("Hello, %s", user.Name))
}
```

`ActingAs` works on routes that a [request guard](#request-guards) protects too, without running the guard.

To test logging in itself, create a user with a factory and post their credentials to your login route:

```go
func TestUsersCanLogIn(t *testing.T, app *foundation.Application) {
	user := models.UserFactory().Create(map[string]any{"password": "password"})

	resp := testing.Post("/login").
		WithForm(map[string]string{
			"email":    user.Email,
			"password": "password",
		}).
		Run(app)

	resp.AssertRedirectTo("/dashboard").
		AssertAuthenticatedAs(user)

	testing.Get("/dashboard").
		WithCookiesFrom(resp).
		Run(app).
		AssertOK()
}
```

`AssertAuthenticated` verifies that a user is signed into the session, `AssertAuthenticatedAs(user)` verifies which user is signed in, and `AssertGuest` confirms that no user is authenticated (such as after submitting an invalid password). Passing `WithCookiesFrom(response)` carries the response's session cookie into the next request.
