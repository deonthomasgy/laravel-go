> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Email Verification

- [Introduction](#introduction)
- [Setting up verification](#setting-up-verification)
- [Sending verification links](#sending-verification-links)
- [Verifying the email](#verifying-the-email)
- [Requiring a verified email](#requiring-a-verified-email)
- [Changing a user's email](#changing-the-email)
- [Customizing the verification email](#customizing-the-verification-email)
- [Testing](#testing)

<a name="introduction"></a>
## Introduction

Many web applications require users to confirm their email address before accessing sensitive features or receiving transactional mail. Laravel can send a signed verification link to the user's inbox, validate it when opened, and protect routes with middleware, while leaving your application in charge of rendering the verification notice page.

Before getting started, configure [authentication](authentication.md) so users can sign in.

<a name="setting-up-verification"></a>
## Setting up verification

To enable email verification, implementation `MustVerifyEmail` on your `User` model. The implementation reads the user's address from `email` and verification timestamp from `EmailVerifiedAt`. New applications include both columns on `User` and in its migration:

```go
import (
	"time"
	"github.com/deonthomasgy/laravel-go/framework/auth"
)

type User struct {
	auth.Authenticatable
	auth.MustVerifyEmail

	ID              int64      `db:"id"`
	Email           string     `db:"email"`
	EmailVerifiedAt *time.Time `db:"email_verified_at"`
	// ...
}
```

Laravel sends verification links using the [mail](mail.md) system by passing your user to `mail.To(user)`. To make `User` usable as a recipient, implement `From<&User> for Address` in `internal/models/user.go` (see [Recipients](mail.md#recipients)):

```go
import "github.com/deonthomasgy/laravel-go/framework/mail"

func UserToAddress(user *User) mail.Address {
	return mail.NewAddress(user.Email).WithName(user.Name)
}
```

Email verification requires three routes behind `Authenticate`: a notice page prompting the user to check their inbox, a route to resend the verification email, and the route that handles clicking the verification link. Throttle the resend and verify routes with separate [buckets](rate-limiting.md#throttling-routes) to prevent inbox flooding and brute-force attempts while allowing users who request a new link to open it immediately:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/auth"
	"github.com/deonthomasgy/laravel-go/framework/middleware"
	"github.com/deonthomasgy/laravel-go/framework/routing"
)

r.Use(auth.Authenticate()).Group(func(r routing.Router) {
	r.Get("/verify-email", verification.Notice)

	r.Post("/verify-email", verification.Resend).
		Use(middleware.Throttle(6, "verification-resend"))

	r.Get("/verify-email/{id}/{hash}", verification.Verify).
		Use(middleware.Throttle(6, "verification-verify"))
})
```

Each verification link carries the user's ID and a hash of their email address in the `{id}` and `{hash}` parameters, so the verification route needs both. To let Laravel locate the notice page and verification route, [mark](authentication.md#marking-pages) those two handlers with `auth.Page("auth/VerifyEmail")`:

```go
// @Route(verification_notice)
func Notice(r *httpx.Request) *httpx.Response {
	// ...
}

// @Route(verify_email)
func Verify(r *httpx.Request) *httpx.Response {
	// ...
}
```

<a name="sending-verification-links"></a>
## Sending verification links

Send the first link as soon as a user signs up. Take `EmailVerification<User>` as a handler argument, and pass the new user to `SendVerificationLink`. This sign-up handler creates the user, logs them in, and sends the link:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/auth"
	"github.com/deonthomasgy/laravel-go/framework/httpx"
	"github.com/deonthomasgy/laravel-go/framework/orm"
)

type SignUp struct {
	Name     string `validate:"required,max=255"`
	Email    string `validate:"required,email,unique=users,email" transform:"lowercase"`
	Password string `validate:"required,password,confirmed"`
}

func SignUpHandler(r *httpx.Request) *httpx.Response {
	var form SignUp
	if err := r.Validate(&form); err != nil {
		return httpx.JSONError(err, 422)
	}

	user, err := orm.Create[*User](r.Context(), map[string]any{
		"name":     form.Name,
		"email":    form.Email,
		"password": auth.Hash(form.Password),
	})
	if err != nil {
		return httpx.Error(err)
	}

	auth.Login(r, user)
	auth.EmailVerification(r).SendVerificationLink(user)

	return httpx.Redirect(r, "dashboard.show")
}
```

`SendVerificationLink` [queues](mail.md#queueing-mail) a `VerificationEmail` containing a signed link valid for 60 minutes. It does nothing if the user's email is already verified.

Emails get lost and links expire, so the notice page has a form that asks for a new link, which posts to the `resend` handler. Both handlers send a user who has already verified their email, such as in another tab, on to the page they wanted:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/auth"
	"github.com/deonthomasgy/laravel-go/framework/httpx"
	"github.com/deonthomasgy/laravel-go/framework/inertia"
)

// @Route(verification_notice)
func Notice(r *httpx.Request) *httpx.Response {
	user := auth.User[*User](r)
	if user.HasVerifiedEmail() {
		return httpx.Redirect(r, "dashboard.show").Intended()
	}

	return inertia.Render(r, "auth/VerifyEmail", map[string]any{
		"email": user.Email,
	})
}

func Resend(r *httpx.Request) *httpx.Response {
	user := auth.User[*User](r)
	if user.HasVerifiedEmail() {
		return httpx.Redirect(r, "dashboard.show").Intended()
	}

	auth.EmailVerification(r).SendVerificationLink(user)

	return httpx.Redirect(r, "back").With("status", "We've sent you a new verification link.")
}
```

The notice returns a `Response`, so that one branch can redirect and the other can render the page.

<a name="verifying-the-email"></a>
## Verifying the email

When the user opens the link, it runs the handler marked `auth.Page("auth/VerifyEmail")`. Call `verify` there:

```go
// @Route(verify_email)
func Verify(r *httpx.Request) *httpx.Response {
	verif := auth.EmailVerification[*User](r)
	if err := verif.Verify(r); err != nil {
		return httpx.Error(err)
	}

	return httpx.Redirect(r, "dashboard.show").Intended().With("status", "Your email is verified.")
}
```

`verify` checks that the link hasn't been changed or expired, and that it was sent to the logged-in user at their current address. Then it sets the user's `EmailVerifiedAt` to now, and returns the user. A user who opens the same link twice gets the same result.

`verify` rejects invalid requests in three cases:

- Guests are redirected to the login page; after signing in, `httpx.Redirect(r, value).Intended()` returns them to the verification link.
- Expired or tampered links return a `403` with [`InvalidSignature`](urls.md#responding-to-invalid-signed-routes).
- Links belonging to another user or an outdated email address return a `403` with `InvalidVerificationLink`.

Rather than showing a `403` error page for an expired or invalid link, you can catch `InvalidSignature` and `InvalidVerificationLink` right inside the handler and redirect the user back to the verification notice page with a status message:

```go
import (
	"errors"
	"github.com/deonthomasgy/laravel-go/framework/auth"
	"github.com/deonthomasgy/laravel-go/framework/httpx"
)

// @Route(verify_email)
func Verify(r *httpx.Request) *httpx.Response {
	verif := auth.EmailVerification[*User](r)
	if err := verif.Verify(r); err != nil {
		if errors.Is(err, auth.ErrInvalidSignature) || errors.Is(err, auth.ErrInvalidVerificationLink) {
			return httpx.Redirect(r, "notice").With(
				"status",
				"That verification link has expired or is invalid. Please request a new one.",
			)
		}
		return httpx.Error(err)
	}

	return httpx.Redirect(r, "dashboard.show").Intended().With("status", "Your email is verified.")
}
```

You may also handle either error globally by registering a custom [error renderer](errors.md#rendering-errors).

<a name="requiring-a-verified-email"></a>
## Requiring a verified email

Some pages, such as billing, should wait until the user has verified their email. The `RequireVerifiedEmail` middleware lets only those users through. Put it after `Authenticate`:

```go
r.Use(auth.Authenticate(), auth.RequireVerifiedEmail()).Group(func(r routing.Router) {
	r.Get("/billing", billing.Show)
})
```

`RequireVerifiedEmail` redirects unverified users to your notice page. Once they open the link, `httpx.Redirect(r, value).Intended()` in your `verify` handler sends them back to the page they originally requested. Requests expecting JSON receive a `403` instead.

If `User` doesn't implementation `MustVerifyEmail`, `RequireVerifiedEmail` allows every logged-in user through. To check verification status directly in your own code, call `user.HasVerifiedEmail()`:

```go
if !user.HasVerifiedEmail() {
	// ...
}
```

<a name="changing-the-email"></a>
## Changing a user's email

Whenever a user updates their email address, clear `EmailVerifiedAt` in the same update and send a new verification link to the updated address:

```go
type UpdateEmail struct {
	Email string `validate:"required,email" transform:"lowercase"`
}

func UpdateEmailHandler(r *httpx.Request) *httpx.Response {
	user := auth.User[*User](r)
	var form UpdateEmail
	if err := r.Validate(&form); err != nil {
		return httpx.JSONError(err, 422)
	}

	user.Update(r.Context(), map[string]any{
		"email":             form.Email,
		"email_verified_at": nil,
	})

	auth.EmailVerification(r).SendVerificationLink(user)

	return httpx.Redirect(r, "back")
}
```

Any verification link sent to the previous address becomes invalid immediately because each link is hashed against the user's current email address.

<a name="customizing-the-verification-email"></a>
## Customizing the verification email

By default, Laravel sends verification links using the built-in `auth.VerificationEmail` mailable, which uses the subject "Verify your email address" and renders with Laravel's [mail components](mail.md#mail-components).

To customize the email's wording or layout without writing a custom mailable, copy `resources/views/auth/verify-email.html` to `resources/views/vendor/laravel/auth/verify-email.html` in your application and edit it to fit your brand. The template receives `url` for the signed verification link and `minutes` for the expiration window.

To send a [mailable](mail.md#writing-mailables) of your own, build the link with `url`, and queue your mailable wherever you would call `SendVerificationLink`. This `VerifyYourEmail` mailable greets the user by name, and renders `resources/views/mail/verify-your-email.html`:

```go
import "github.com/deonthomasgy/laravel-go/framework/mail"

type VerifyYourEmail struct {
	Name string
	URL  string
}

func (m VerifyYourEmail) Subject() string { return "Verify your email address" }

func Resend(r *httpx.Request) *httpx.Response {
	user := auth.User[*User](r)
	if user.HasVerifiedEmail() {
		return httpx.Redirect(r, "dashboard.show").Intended()
	}

	url, _ := auth.EmailVerification(r).URL(user)

	mail.To(user).Queue(r.Context(), VerifyYourEmail{Name: user.Name, URL: url})

	return httpx.Redirect(r, "back").With("status", "We've sent you a new verification link.")
}
```

Unlike `SendVerificationLink`, your own email goes out even to a user who has already verified their email, so check first, as this handler does.

<a name="testing"></a>
## Testing

To test email verification, [fake mail](mail.md#testing), read the signed `url` from the queued `VerificationEmail`, and visit it as the user:

```go
import (
	"github.com/deonthomasgy/laravel-go/framework/mail"
	"github.com/deonthomasgy/laravel-go/framework/testing"
)

func TestUsersCanVerifyEmail(t *testing.T, app *foundation.Application) {
	mail.Fake()
	user := factories.User().Unverified().Create(app.Context())

	app.Post("/verify-email").ActingAs(user).Send().AssertRedirect()

	emails := mail.Queued[auth.VerificationEmail]()
	link := emails[0].Mailable().URL

	app.Get(link).
		ActingAs(user).
		Send().
		AssertRedirectTo(routing.URL("dashboard.show"))
}
```

The default `User` [factory](factories.md) creates verified users out of the box, so use `factories.User().Create(ctx)` for verified users and `.unverified()` when testing unverified accounts.
