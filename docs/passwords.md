> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Resetting Passwords

- [Introduction](#introduction)
- [Preparing your application](#preparing-your-application)
- [Routing](#routing)
- [Sending reset links](#sending-reset-links)
- [Resetting the password](#resetting-the-password)
    - [Logging the user in after a reset](#logging-in-after-a-reset)
    - [Checking a link before showing the form](#checking-a-link)
- [Customizing the reset email](#customizing-the-reset-email)
- [Testing](#testing)

<a name="introduction"></a>
## Introduction

Laravel can handle generating and verifying password reset tokens, sending reset emails, and updating user passwords through the `Passwords<User>` extractor, while leaving your application in charge of the routes and forms.

Before getting started, configure [authentication](authentication.md) so users can sign in.

<a name="preparing-your-application"></a>
## Preparing your application

Laravel sends password reset emails using the [mail](mail.md) system by passing your user to `mail.To(user)`. To make `User` usable as a recipient, implement `From<&User> for Address` in `app/models/user.go` (see [Recipients](mail.md#recipients)):

```go
import "github.com/deonthomasgy/laravel-go/framework/mail"

func NewAddressFromUser(user *User) *mail.Address {
    return mail.NewAddress(user.Email).WithName(user.Name)
}
```

Reset emails are [queued](mail.md#queueing-mail) so the response doesn't wait for your mail provider, which means a [queue worker](queues.md#running-the-worker) must be running to deliver them.

Laravel keeps reset tokens in your default [cache](cache.md) store. When you run more than one server, use a store that every server shares, such as `database` or `redis`, not `memory`.

Reset links start with the request's host. In production, Laravel answers only requests for the host in your `APP_URL` and its subdomains, so a forged `Host` header can't point a link at another site. If you serve other domains too, add them to your [trusted hosts](middleware.md#trusting-hosts).

<a name="routing"></a>
## Routing

A reset needs four routes: two to show the forgot password form and send the link, and two to show the reset form and save the new password. Add them to your `web` routes, behind `RedirectIfAuthenticated`, which sends a user who is already logged in to their home page instead:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/routing"
    "github.com/deonthomasgy/laravel-go/framework/auth"
    "github.com/deonthomasgy/laravel-go/app/http/controllers/passwords"
)

route.Use(auth.RedirectIfAuthenticated).Group(func(route routing.Router) {
    route.Get("/forgot-password", passwords.ShowForgotPassword)
    route.Post("/forgot-password", passwords.SendResetLink)
    route.Get("/reset-password/{token}", passwords.ShowResetPassword)
    route.Post("/reset-password", passwords.ResetPassword)
})
```

<a name="sending-reset-links"></a>
## Sending reset links

Your forgot password page should show a form with an `email` field. When the user submits it, validate the email and pass it to `SendResetLink`, which emails the user a link to your reset page:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/inertia"
    "github.com/deonthomasgy/laravel-go/framework/auth"
)

type ForgotPassword struct {
    Email string `validate:"required,email"`
}

func ShowForgotPassword(req *httpx.Request) *httpx.Response {
    return inertia.Render("auth/ForgotPassword", map[string]any{})
}

func SendResetLink(req *httpx.Request) *httpx.Response {
    var form ForgotPassword
    if err := req.Validate(&form); err != nil {
        return httpx.JSONError(err, 422)
    }

    passwords := auth.Passwords[User](req.Context())
    if err := passwords.SendResetLink(form.Email); err != nil {
        return httpx.JSONError(err, 500)
    }

    return httpx.Redirect().Back().With("status", "If that email has an account, we've sent it a reset link.")
}
```

When no user matches the email, `SendResetLink` sends nothing and returns the same outcome so the response never reveals whether an account exists. Keep your status message identical in both cases. If the user requests another link within 60 seconds, `SendResetLink` skips sending; otherwise, the new link replaces the previous one.

<a name="resetting-the-password"></a>
## Resetting the password

The link in the email opens the handler you [marked](authentication.md#marking-pages) with `auth.Page("auth/ResetPassword")`. The reset token arrives in the `{token}` route parameter and the email address arrives in the query string, as in `https://acme.test/reset-password/4Fq…?email=taylor%40laravel.com`.

Your reset page should show a form with the email, a new password and its confirmation, and the token in a hidden field. When the user submits it, pass the form's values to `reset`:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/inertia"
    "github.com/deonthomasgy/laravel-go/framework/auth"
)

type ResetPassword struct {
    Token    string `validate:"required"`
    Email    string `validate:"required,email"`
    Password string `validate:"required,confirmed"`
}

type ResetLink struct {
    Email string
}

// @auth.page(reset_password)
func ShowResetPassword(req *httpx.Request) *httpx.Response {
    token := req.Param("token")
    email := req.Query("email")

    return inertia.Render("auth/ResetPassword", map[string]any{
        "token": token,
        "email": email,
    })
}

func ResetPassword(req *httpx.Request) *httpx.Response {
    var form ResetPassword
    if err := req.Validate(&form); err != nil {
        return httpx.JSONError(err, 422)
    }

    passwords := auth.Passwords[User](req.Context())
    if err := passwords.Reset(form.Email, form.Token, form.Password); err != nil {
        return httpx.JSONError(err, 500)
    }

    return httpx.Redirect().To("auth.show_login").With("status", "Your password has been reset.")
}
```

Make the email field read-only, with `autocomplete="username"`, so a password manager saves the new password for that account.

`reset` verifies the reset token, stores the new password, and returns the user. Each reset token is single-use and valid for 60 minutes. If a reset token is invalid or expired, `reset` returns a validation error on the `email` field with the message `"This password reset token is invalid."`, so display errors for that field. Like [changing a password](authentication.md#changing-a-password), a reset logs the user out on every device.

<a name="logging-in-after-a-reset"></a>
### Logging the user in after a reset

`reset` doesn't log the user in. To log them in instead of sending them to the login page, pass the user that `reset` returns to `login`:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/auth"
)

func ResetPassword(req *httpx.Request) *httpx.Response {
    var form ResetPassword
    if err := req.Validate(&form); err != nil {
        return httpx.JSONError(err, 422)
    }

    passwords := auth.Passwords[User](req.Context())
    user, err := passwords.Reset(form.Email, form.Token, form.Password)
    if err != nil {
        return httpx.JSONError(err, 500)
    }

    auth.Guard[User](req.Context()).Login(user)

    return httpx.Redirect().To("dashboard.show")
}
```

<a name="checking-a-link"></a>
### Checking a link before showing the form

A user may open an expired or already-used link. To notify them before they enter a new password, call `validate` on the reset page. It returns the matching user, or `nil`, without consuming the reset token:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/inertia"
    "github.com/deonthomasgy/laravel-go/framework/auth"
)

// @auth.page(reset_password)
func ShowResetPassword(req *httpx.Request) *httpx.Response {
    passwords := auth.Passwords[User](req.Context())
    token := req.Param("token")
    email := req.Query("email")

    user, err := passwords.Validate(email, token)
    if err != nil || user == nil {
        return inertia.Render("auth/ResetLinkExpired", map[string]any{})
    }

    return inertia.Render("auth/ResetPassword", map[string]any{
        "token": token,
        "email": email,
    })
}
```

<a name="customizing-the-reset-email"></a>
## Customizing the reset email

By default, Laravel sends password reset links using the built-in `auth.ResetPasswordEmail` mailable, which uses the subject "Reset your password" and renders with Laravel's [mail components](mail.md#mail-components).

To customize the email's wording or layout without writing a custom mailable, copy `resources/views/auth/reset-password.html` to `resources/views/vendor/laravel/auth/reset-password.html` in your application and edit it to fit your brand. The template receives `url` for the reset link and `minutes` for the expiration window.

To send a custom [mailable](mail.md#writing-mailables), such as a `ResetYourPassword` email greeting the user by name, call `SendResetLinkWith`. It generates a reset token and passes both the user and reset token to your closure so you can build the link and queue the email. Because each reset token is bound to the email address passed in, include that same email address in the link:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/auth"
    "github.com/deonthomasgy/laravel-go/framework/mail"
    "github.com/deonthomasgy/laravel-go/framework/routing"
)

func SendResetLink(req *httpx.Request) *httpx.Response {
    var form ForgotPassword
    if err := req.Validate(&form); err != nil {
        return httpx.JSONError(err, 422)
    }

    passwords := auth.Passwords[User](req.Context())
    err := passwords.SendResetLinkWith(form.Email, func(user *User, token string) error {
        url, _ := routing.URL("show_reset_password", map[string]string{
            "token": token,
            "email": form.Email,
        })

        return mail.To(user).Queue(&ResetYourPassword{
            Name: user.Name,
            URL:  url,
        })
    })

    if err != nil {
        return httpx.JSONError(err, 500)
    }

    return httpx.Redirect().Back().With("status", "If that email has an account, we've sent it a reset link.")
}
```

Because a reset token allows changing the user's password, keep it out of unencrypted storage. Queue the email via `mail.To(value).Queue(value)`, which encrypts queued mail, rather than placing the reset token in a plain [queued job](queues.md).

<a name="testing"></a>
## Testing

To test a password reset, [fake mail](mail.md#testing), read the `token` from the queued `ResetPasswordEmail`, and submit the reset form with it:

```go
import (
    "testing"
    "github.com/deonthomasgy/laravel-go/framework/foundation"
    "github.com/deonthomasgy/laravel-go/framework/mail"
    "github.com/deonthomasgy/laravel-go/framework/auth"
    "github.com/deonthomasgy/laravel-go/framework/routing"
)

func TestUsersCanResetTheirPassword(t *testing.T) {
    app := foundation.GetApp()
    mailFake := mail.Fake()
    user := UserFactory().Create()

    app.Post("/forgot-password").
        WithForm(map[string]string{"email": user.Email}).
        Send().
        AssertRedirect()

    emails := mailFake.Queued(auth.ResetPasswordEmail{})
    token := emails[0].Mailable().Token

    app.Post("/reset-password").
        WithForm(map[string]string{
            "token":                 token,
            "email":                 user.Email,
            "password":              "new-password",
            "password_confirmation": "new-password",
        }).
        Send().
        AssertRedirectTo(routing.URL("auth.show_login"))
}
```
