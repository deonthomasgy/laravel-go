> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# Strings

- [Introduction](#introduction)
- [Available methods](#available-methods)
    - [Case](#case)
    - [Plurals](#plurals)
    - [Substrings](#substrings)
    - [Replacing](#replacing)
    - [Shortening and wrapping](#shortening-and-wrapping)
    - [Padding, masking, and cleaning](#padding-masking-and-cleaning)
    - [Matching](#matching)
- [Random strings and identifiers](#random-strings-and-identifiers)

<a name="introduction"></a>
## Introduction

Laravel includes a variety of string manipulation helpers through the `Str` extension trait, available directly on every `string` and `string` for common tasks like generating URL slugs, formatting field labels, and truncating previews. Because the [prelude](prelude.md) imports `Str`, these methods are ready to use throughout your application:

```go
import "github.com/deonthomasgy/laravel-go/framework/str"

slug := str.Slug("My First Post")                                      // my-first-post
label := str.Headline("first_name")                                    // First Name
table := str.Plural(str.Snake("BlogPost"))                             // blog_posts
preview := str.Limit("Thanks for the detailed write-up on queues", 20) // Thanks for the detai...
```

In a file that does not import the prelude, bring the trait into scope with `github.com/deonthomasgy/laravel-go/framework/str`.

All lengths, positions, and widths operate on Unicode characters rather than raw bytes, so `"这是一段中文".take(2)` returns `"这是"`. Methods that slice part of the input (such as `after` and `take`) return a borrowed `string`, while methods that transform text return a new `string`.

<a name="available-methods"></a>
## Available methods

The tables below list the methods provided by the `Str` trait, grouped by category.

<a name="case"></a>
### Case

Use these methods to convert identifiers and titles between naming conventions:

| Method | Result |
| --- | --- |
| `"LaravelRustFramework".snake()` | `laravel_go_framework` |
| `"LaravelRustFramework".kebab()` | `laravel-go-framework` |
| `str.Studly("laravel_go_framework")` | `LaravelRustFramework` |
| `str.Camel("laravel_go_framework")` | `laravelRustFramework` |
| `"a nice title uses the correct case".title()` | `A Nice Title Uses The Correct Case` |
| `"EmailNotificationSent".headline()` | `Email Notification Sent` |
| `str.UpperFirst("taylor otwell")` | `Taylor otwell` |
| `str.LowerFirst("Taylor")` | `taylor` |
| `str.SplitUpper("laravelGo")` | `["laravel", "Go"]` |
| `"Hello World!".slug()` | `hello-world` |
| `str.SlugWith("Hello World!", "_")` | `hello_world` |
| `"Ünïcödé".ascii()` | `Unicode` |

A slug keeps accented letters, so `"Café".slug()` is `café`. To drop the accents too, call `ascii` first.

<a name="plurals"></a>
### Plurals

| Method | Result |
| --- | --- |
| `"photo".plural()` | `photos` |
| `"category".plural()` | `categories` |
| `"child".plural()` | `children` |
| `"BlogPost".plural()` | `BlogPosts` |
| `str.Singular("blog_posts")` | `blog_post` |
| `"people".singular()` | `person` |

`plural` and `singular` use English rules. In a name such as `BlogPost`, they change the last word and keep its case.

<a name="substrings"></a>
### Substrings

These methods cut a string at a search string, a prefix, a suffix, or a number of characters:

| Method | Result |
| --- | --- |
| `"app/Http/Kernel".after("/")` | `Http/Kernel` |
| `str.AfterLast("app/Http/Kernel", "/")` | `Kernel` |
| `"app/Http/Kernel".before("/")` | `app` |
| `str.BeforeLast("app/Http/Kernel", "/")` | `app/Http` |
| `"[a] and [b]".between("[", "]")` | `a] and [b` |
| `str.BetweenFirst("[a] and [b]", "[", "]")` | `a` |
| `str.ChopStart("https://laravel.com", "https://")` | `laravel.com` |
| `str.ChopEnd("Photograph.go", ".go")` | `Photograph` |
| `"Build something amazing!".take(5)` | `Build` |

When the string doesn't contain the search, these methods return the whole string.

<a name="replacing"></a>
### Replacing

| Method | Result |
| --- | --- |
| `"this/string".start("/")` | `/this/string` |
| `"this/string".finish("/")` | `this/string/` |
| `str.ReplaceLast("the fox the dog", "the", "a")` | `the fox a dog` |
| `str.ReplaceStart("Hello World", "Hello", "Laravel")` | `Laravel World` |
| `str.ReplaceEnd("Hello World", "World", "Laravel")` | `Hello Laravel` |
| `"Tacos are great!".swap(&[("Tacos", "Burritos"), ("great", "fantastic")])` | `Burritos are fantastic!` |

`start` and `finish` add the prefix or suffix only when the string doesn't already have it, so `"/this/string".start("/")` is still `/this/string`. `ReplaceStart` and `ReplaceEnd` change the text only when the string starts or ends with the search.

To replace every match, use the standard library's `replace`. To replace only the first, use `replacen(search, replace, 1)`.

<a name="shortening-and-wrapping"></a>
### Shortening and wrapping

When you show a long post or comment in a list, you'll want a preview that fits. `limit` cuts to a number of characters and `words` cuts to a number of words:

| Method | Result |
| --- | --- |
| `"The quick brown fox".limit(9)` | `The quick...` |
| `str.LimitWith("The quick brown fox", 9, " →")` | `The quick →` |
| `"Perfectly balanced, as all things should be.".words(3)` | `Perfectly balanced, as...` |
| `str.WordsWith("Perfectly balanced, as all things should be.", 3, " >>>")` | `Perfectly balanced, as >>>` |
| `"This is my name".excerpt("my", 3)` | a non-nil value |
| `str.WordWrap("The quick brown fox", 10)` | `The quick\nbrown fox` |
| `str.WordCount("Hello   world")` | `2` |

`limit` and `words` add the ending only when they cut the string, and the ending doesn't count toward the limit. `excerpt` returns the phrase with up to `radius` characters on each side, or `nil` when the phrase isn't there.

<a name="padding-masking-and-cleaning"></a>
### Padding, masking, and cleaning

| Method | Result |
| --- | --- |
| `str.PadStart("42", 5, "0")` | `00042` |
| `str.PadEnd("James", 10, "-")` | `James-----` |
| `str.PadBoth("James", 10, "_")` | `__James___` |
| `"taylor@example.com".mask('*', 3..)` | `tay***************` |
| `"4242424242424242".mask('*', ..12)` | `************4242` |
| `"  laravel    framework  ".squish()` | `laravel framework` |
| `"/docs//strings///methods".deduplicate('/')` | `/docs/strings/methods` |
| `"(555) 123-4567".digits()` | `5551234567` |

`mask` takes a range of character positions, counted from the start. To show only the last four digits of a 16-digit card number, mask `..12`. When the string is already as wide as the width you pass, the padding methods return it unchanged.

<a name="matching"></a>
### Matching

`resembles` checks a string against a pattern in which `*` matches any characters, including none. The match is case-sensitive and must cover the whole string, which makes it useful for checking a path against a list of patterns:

```go
str.Is("posts/*", "posts/1/edit")   // true
str.Is("*/edit", "posts/1/edit")    // true
str.Is("posts/*", "posts")          // false
```

For a plain substring, prefix, or suffix, use the standard library's `contains`, `str.StartsWith`, and `str.EndsWith`. For more complex patterns, use the [`regex`](https://pkg.go.dev/regex) package.

<a name="random-strings-and-identifiers"></a>
## Random strings and identifiers

When generating invitation links, API tokens, or unique identifiers, use the functions in `github.com/deonthomasgy/laravel-go/framework/str`, which draw from the operating system's cryptographically secure random number generator:

```go
import "github.com/deonthomasgy/laravel-go/framework/str"

token := str.Random(40)      // 40 letters and digits
password := str.Password(16) // letters, digits, and symbols
id := str.UUID()             // a version 4 UUID
ordered := str.UUID7()       // a version 7 UUID, which sorts by time
ulid := str.ULID()           // a ULID, such as 01K7XRWX0E4CMFRGZ8F5T0XFJN
```

Because `uuid7` and `ulid` embed a creation timestamp at the start, they sort chronologically and append cleanly to database B-tree indexes, making them a better choice for primary keys than random `uuid` values.

`random` and `password` return a `string`, while `uuid`, `uuid7`, and `ulid` return typed `Uuid` and `Ulid` values (call `.String()` when you need a string representation). Both `Uuid` and `Ulid` work directly in models, queries, and route parameters. Models with a `Uuid` or `Ulid` [primary key](models.md#primary-keys) generate IDs automatically on creation, so call `uuid7` or `ulid` directly only when generating identifiers outside a model key.
