> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for Laravel Go and mirror the behavior of the Laravel reference implementation.

# File Storage

- [Introduction](#introduction)
- [Configuration](#configuration)
    - [The public disk](#the-public-disk)
    - [Laravel Cloud Object Storage](#laravel-cloud-object-storage)
    - [S3-compatible disks](#s3-compatible-disks)
    - [Read-through disks](#read-through-disks)
- [Obtaining disk instances](#obtaining-disk-instances)
    - [On-demand disks](#on-demand-disks)
- [Retrieving files](#retrieving-files)
    - [Downloading files](#downloading-files)
    - [File URLs](#file-urls)
    - [Temporary URLs](#temporary-urls)
    - [File metadata](#file-metadata)
- [Storing files](#storing-files)
    - [Streaming large files](#streaming-large-files)
    - [Copying and moving files](#copying-and-moving-files)
    - [File uploads](#file-uploads)
- [Deleting files](#deleting-files)
- [Directories](#directories)
- [Testing](#testing)

<a name="introduction"></a>
## Introduction

Applications store many kinds of files: user avatars, generated invoices, and nightly report exports. The `storage` module provides a unified API across local filesystems, [Laravel Cloud Object Storage](#laravel-cloud-object-storage), and S3-compatible object stores, so your code reads and writes files identically whether they live locally or in the cloud.

<a name="configuration"></a>
## Configuration

Files live on named disks, where each disk maps to either a local directory or an S3-compatible bucket. The `FILESYSTEM_DISK` environment variable selects the default disk used by top-level functions in `storage`. Laravel configures three disks out of the box:

| Disk | Location | Access |
| --- | --- | --- |
| `local` | `storage/app/private` (default disk). | Your handlers and [temporary URLs](#temporary-urls). |
| `public` | `storage/app/public`. | Publicly downloadable from `/storage`. |
| `s3` | Bucket configured via `AWS_*` variables. | Controlled by your bucket policy. |

Most applications only need these built-in disks. To add another disk, create a `config/filesystems.go` [configuration file](configuration.md#config-files) starting from `storage.ConfigFromEnv` and register your disk. Local disk roots are resolved relative to your application's base path:

```go
// config/filesystems.go
package config

import (
    "github.com/deonthomasgy/laravel-go/framework/config"
    "github.com/deonthomasgy/laravel-go/framework/storage"
)

func Filesystems(env *config.Config) storage.Config {
    cfg := storage.ConfigFromEnv(env)

    cfg.AddDisk("documents", storage.NewLocalDisk("storage/app/documents"))

    return cfg
}
```

Register the module in `config/config.go`:

```go
// Go packages handle module structure via directory organization.
```

<a name="the-public-disk"></a>
### The public disk

The `public` disk stores files intended to be publicly accessible, such as user avatars. Laravel serves its files directly at `/storage`, so a file stored at `avatars/1.png` is served at `https://example.com/storage/avatars/1.png`.

Custom local disks are not served over HTTP until you assign a mount path. With only a mount path, files can only be downloaded via [temporary URLs](#temporary-urls). Chain `.public()` to allow direct public downloads as well:

```go
cfg.AddDisk(
    "images",
    storage.NewLocalDisk("storage/app/images").Mount("/images").Public(),
)

cfg.AddDisk(
    "documents",
    storage.NewLocalDisk("storage/app/documents").Mount("/documents"),
)
```

With this configuration, a file stored at `banners/hero.png` on the `images` disk is served publicly at `https://example.com/images/banners/hero.png`, while files on the `documents` disk are only accessible under `/documents` via signed [temporary URLs](#temporary-urls).

If one of your application routes matches the same path as a disk mount, your route takes precedence.

<a name="laravel-cloud-object-storage"></a>
### Laravel Cloud Object Storage

When deploying to [Laravel Cloud](https://laravel.com/cloud), store uploaded and generated files in [Laravel Cloud Object Storage](https://laravel.com/cloud/docs/resources/object-storage) buckets instead of the local filesystem, since container disks are reset on each deploy and aren't shared across instances. Laravel Cloud Object Storage works out of the box with no extra Go features or AWS SDK dependency.

When you attach a bucket to an environment in the Laravel Cloud dashboard, Laravel registers it automatically under the disk name you chose. That replaces any built-in disk with the same name (such as `local` or `public`), so your application can keep using local disks in development and switch to Cloud buckets in production without changing your code. If you mark a bucket as the environment's default disk in the dashboard, top-level `storage` calls target that bucket automatically.

A bucket's visibility applies to all of its files. Files in a public bucket have [public URLs](#file-urls) served from the bucket's public domain, while files in a private bucket are only accessible through signed [temporary URLs](#temporary-urls) (valid for up to seven days). If your application stores both public and private files, attach a private bucket as the default disk and a public bucket named `public`.

To connect to a Laravel Cloud bucket from outside Laravel Cloud, such as during local development, register a `LaravelCloudDisk` in `config/filesystems.go` using the bucket name, endpoint, and access keys from the dashboard (omit `.PublicURL("https://example.com/asset")` for a private bucket):

```go
// config/filesystems.go
import "github.com/deonthomasgy/laravel-go/framework/storage"

cfg.AddDisk(
    "avatars",
    storage.NewCloudDisk(
        "avatars",
        env.String("CLOUD_BUCKET_ENDPOINT", ""),
        env.String("CLOUD_BUCKET_KEY", ""),
        env.String("CLOUD_BUCKET_SECRET", ""),
    ).PublicURL("https://avatars.laravel.cloud"),
)
```

<a name="s3-compatible-disks"></a>
### S3-compatible disks

To store files in Amazon S3 or any S3-compatible object store, enable Laravel's `s3` Go feature in `go.mod`:

```toml
require github.com/deonthomasgy/laravel-go v0.1.0
```

Next, set the `AWS_*` variables in your `.env` file. If you omit the access key and secret, the disk falls back to the AWS SDK's default credential chain, such as an EC2 or ECS IAM role:

```ini
FILESYSTEM_DISK=s3

AWS_ACCESS_KEY_ID=your-key
AWS_SECRET_ACCESS_KEY=your-secret
AWS_DEFAULT_REGION=us-east-1
AWS_BUCKET=your-bucket
```

The `s3` disk works with any S3-compatible service, including Cloudflare R2, DigitalOcean Spaces, and MinIO. Set `AWS_ENDPOINT` to your provider's endpoint, and enable `AWS_USE_PATH_STYLE_ENDPOINT` for providers such as MinIO that require path-style URLs:

```ini
AWS_ENDPOINT=https://objects.example.com
AWS_USE_PATH_STYLE_ENDPOINT=true
AWS_URL=https://cdn.example.com
```

`AWS_URL` sets the base URL for [public file URLs](#file-urls), such as a CDN domain. Your bucket's policy controls whether files are publicly readable; Laravel never alters object ACLs, so generating a public URL for a private bucket does not expose the file.

To configure an additional S3 bucket, add an `S3Disk` in `config/filesystems.go`. You may chain `credentials`, `endpoint`, `PathStyle`, and `PublicURL` to customize the disk:

```go
import "github.com/deonthomasgy/laravel-go/framework/storage"

cfg.AddDisk(
    "documents",
    storage.NewS3Disk("acme-documents", "eu-west-1").
        Credentials(
            env.String("DOCS_AWS_ACCESS_KEY_ID", ""),
            env.String("DOCS_AWS_SECRET_ACCESS_KEY", ""),
        ).
        Endpoint("https://objects.example.com").
        PathStyle().
        PublicURL("https://documents.example.com"),
)
```

<a name="read-through-disks"></a>
### Read-through disks

When migrating files from one disk to another (such as moving from local storage to S3), a read-through disk lets your application stay online during the transition. Reads check the primary disk first and fall back to the secondary disk on a miss, while writes always target the primary disk:

```go
import "github.com/deonthomasgy/laravel-go/framework/storage"

cfg.AddDisk("uploads", storage.NewReadThroughDisk("s3", "local"))
```

By default, when a read hits the fallback disk, Laravel copies the file to the primary disk so future reads are served from there. If that promotion copy fails, the read still succeeds unless you chain `Err()`. To disable automatic promotion altogether, chain `WithoutPromotion`.

Deleting a file removes it from both disks so stale copies cannot resurface from the fallback.

<a name="obtaining-disk-instances"></a>
## Obtaining disk instances

Top-level functions in `storage` operate on your default disk. For example, this handler writes a CSV report to the default disk:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/storage"
)

func Store(r *httpx.Request) *httpx.Response {
    err := storage.Put(r.Context(), "reports/monthly.csv", []byte("name,total\nTaylor,42\n"))
    if err != nil {
        return httpx.JSONError(err, 500)
    }

    return httpx.Redirect().Back()
}
```

To target a specific disk, pass its name to `storage.Disk`, which returns a disk handle with the same methods:

```go
storage.Disk("s3").Put(r.Context(), "reports/monthly.csv", []byte("name,total\nTaylor,42\n"))
```

Storage functions work anywhere your application runs, including handlers, console commands, and queued jobs. Paths are relative to the disk's root, so `reports/monthly.csv` on the `local` disk maps to `storage/app/private/reports/monthly.csv`. Paths starting with `/` or containing `..` segments are rejected with `storage.ErrInvalidPath`.

<a name="on-demand-disks"></a>
### On-demand disks

When you need a disk that isn't defined in your configuration (such as a directory passed to a console command), build one dynamically with `storage.Build`:

```go
import "github.com/deonthomasgy/laravel-go/framework/storage"

imports, _ := storage.Build(storage.NewLocalDisk("/var/imports"))

orders, _ := imports.Get(ctx, "orders.csv")
```

On-demand local disks are not registered as HTTP mounts and cannot generate URLs, though they can still serve [downloads](#downloading-files). On-demand S3 disks can generate both public and temporary URLs as usual.

<a name="retrieving-files"></a>
## Retrieving files

Use `storage.Get` to read a file's bytes, or `storage.JSON` to deserialize a JSON file into any type implementing `Deserialize`:

```go
import "github.com/deonthomasgy/laravel-go/framework/storage"

type Settings struct {
	Theme         string `json:"theme"`
	Notifications bool   `json:"notifications"`
}

func Example(ctx context.Context) error {
	if _, err := storage.Get(ctx, "reports/monthly.csv"); err != nil {
		return err
	}

	var settings Settings
	return storage.JSON(ctx, "settings.json", &settings)
}
```

Because `get` and `json` buffer the entire file in memory, they reject files larger than 8 MiB with `storage.ErrTooLarge`. For larger files, raise the limit with `GetWithLimit` or stream the file in chunks with `ReadStream`:

```go
import "github.com/deonthomasgy/laravel-go/framework/storage"

contents, _ := storage.GetWithLimit(ctx, "exports/orders.csv", 32 * 1024 * 1024)

file, _ := storage.ReadStream(ctx, "exports/orders.csv")
defer file.Close()

buf := make([]byte, 4096)
for {
    n, err := file.Read(buf)
    if n > 0 {
        // Process each chunk of bytes...
    }
    if err != nil {
        break
    }
}
```

Check whether a file exists with `storage.Exists` or `storage.Missing`:

```go
if exists, _ := storage.Exists(ctx, "reports/monthly.csv"); exists {
    // ...
}
```

Reading a missing file returns `storage.ErrNotFound`. Returning that error directly from a handler produces a `500` response, since missing internal files usually indicate a bug. When a request specifies the filename, convert `NotFound` into a `404`:

```go
import (
    "errors"
    "fmt"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/storage"
)

func Show(r *httpx.Request) *httpx.Response {
    name := r.Params["name"]
    contents, err := storage.Get(r.Context(), fmt.Sprintf("reports/%s", name))
    if err != nil {
        if errors.Is(err, storage.ErrNotFound) {
            return httpx.JSONError(errors.New("Not Found"), 404)
        }
        return httpx.JSONError(err, 500)
    }
    return httpx.Text(string(contents))
}
```

<a name="downloading-files"></a>
### Downloading files

Return `storage.Download` from a handler to prompt the browser to save a file. By default, the browser uses the path's filename; chain `.name(..)` to customize it. To display a file inline in the browser (such as a PDF or image), use `storage.Response` instead. Both return `404` if the file does not exist:

```go
import (
    "fmt"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
    "github.com/deonthomasgy/laravel-go/framework/storage"
)

func Invoice(r *httpx.Request) *httpx.Response {
    id := r.Params["id"]
    // Verify that the user is authorized to view this invoice...

    res, err := storage.Download(r.Context(), fmt.Sprintf("invoices/%s.pdf", id))
    if err != nil {
        return httpx.JSONError(err, 500)
    }

    return res.Name("Invoice.pdf")
}
```

Because downloads pass through your handler, you can authorize every request. Use `download` for private files such as invoices rather than exposing a public URL.

<a name="file-urls"></a>
### File URLs

Call `url` to get a file's public URL on the `public` disk, a custom local disk defined with `.public()`, a public Laravel Cloud bucket, or an S3 disk:

```go
import "github.com/deonthomasgy/laravel-go/framework/storage"

url, _ := storage.Disk("public").URL(ctx, "avatars/1.png")
```

On the `public` disk, this returns `https://example.com/storage/avatars/1.png`. On a public Laravel Cloud bucket, it returns a URL under the bucket's public domain. On an S3 disk, it uses `AWS_URL` if configured, or the bucket's URL otherwise.

<a name="temporary-urls"></a>
### Temporary URLs

To grant time-limited access to a private file, generate a signed temporary URL:

```go
import (
    "time"
    "github.com/deonthomasgy/laravel-go/framework/storage"
)

url, _ := storage.TemporaryURL(ctx, "invoices/1.pdf", 5 * time.Minute)
```

On a local disk, Laravel signs the URL with `APP_KEY` and serves it from the disk's [mount](#the-public-disk). On S3 and Laravel Cloud, the presigned URL directs the browser straight to your bucket.

You can also let browsers upload directly to a disk (avoiding routing large files like videos through your application server on S3 or Laravel Cloud) using `TemporaryUploadURL`, which returns the signed URL, HTTP method, and required headers:

```go
import "time"

upload, _ := storage.TemporaryUploadURL(ctx, "incoming/video.mp4", 5 * time.Minute)

// Send upload.URL, upload.Method, and upload.Headers to the browser...
```

<a name="file-metadata"></a>
### File metadata

Use `size`, `LastModified`, and `MimeType` to inspect individual attributes, or `metadata` to retrieve all three in one call:

```go
import "github.com/deonthomasgy/laravel-go/framework/storage"

size, _ := storage.Size(ctx, "reports/monthly.csv")
modified, _ := storage.LastModified(ctx, "reports/monthly.csv")
mimeType, _ := storage.MimeType(ctx, "reports/monthly.csv")

metadata, _ := storage.Metadata(ctx, "reports/monthly.csv")

s := metadata.Size
ct := metadata.ContentType
lm := metadata.LastModified
```

Because MIME types are inferred from the filename or reported by the storage backend rather than inspecting file bytes, do not rely on `MimeType` for security validation.

<a name="storing-files"></a>
## Storing files

Use `storage.Put` to write a file, replacing any existing file at that path. It accepts owned or borrowed strings and byte slices. For example, this stores a CSV string and an avatar fetched via the [HTTP client](http-client.md):

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/http/client"
    "github.com/deonthomasgy/laravel-go/framework/storage"
)

storage.Put(ctx, "reports/monthly.csv", []byte("name,total\nTaylor,42\n"))

avatar, _ := client.Get("https://example.com/avatars/taylor.png").
    EnsureSuccessful().
    Do(ctx)

storage.Put(ctx, "avatars/1.png", avatar.Bytes())
```

<a name="streaming-large-files"></a>
### Streaming large files

`put` holds the full file in memory. For large files such as videos or database exports, use `WriteStream` to stream chunks directly to storage as they arrive:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/http/client"
    "github.com/deonthomasgy/laravel-go/framework/storage"
)

export, _ := client.Get("https://partner.example.com/exports/orders.csv").
    Stream(ctx)

storage.Disk("s3").
    WriteStream(ctx, "exports/orders.csv", export.Body)
```

To stream a file out of storage in chunks, call `ReadStream`. Its `stream` field yields the file's bytes, which you can pipe directly into `WriteStream` on another disk.

<a name="copying-and-moving-files"></a>
### Copying and moving files

Use `copy` and `MoveTo` to copy or move files within a single disk, or `CopyToDisk` and `MoveToDisk` to transfer files across disks (`CopyToDiskAs` and `MoveToDiskAs` store the file at a different path on the destination disk):

```go
import "github.com/deonthomasgy/laravel-go/framework/storage"

storage.Copy(ctx, "reports/annual.pdf", "archive/annual.pdf")

local := storage.Disk("local")
s3 := storage.Disk("s3")

local.CopyToDisk(ctx, s3, "reports/annual.pdf")

local.MoveToDiskAs(ctx, s3, "reports/annual.pdf", "archive/annual.pdf")
```

Moving a file across disks copies it first and deletes the original only if the copy succeeds.

<a name="file-uploads"></a>
### File uploads

User uploads such as avatars and documents arrive as `UploadedFile` fields on a [validated form](validation.md#files). Call `.store(directory)` to save the file under a randomly generated filename with an extension implemented from its contents. `store` returns the stored path so you can persist it in your database:

```go
import (
    "github.com/deonthomasgy/laravel-go/framework/httpx"
)

type UpdateAvatar struct {
    Avatar *httpx.UploadedFile `validate:"required,image,max:2048"`
}

func Update(r *httpx.Request) *httpx.Response {
    var form UpdateAvatar
    // ... validation ...

    path, _ := form.Avatar.Store("avatars").Disk("public").Do(r.Context())

    // Save the path on the user...

    return httpx.Redirect().Back()
}
```

Omitting `.disk(..)` writes to your default disk. To choose the filename yourself, use `StoreAs`. For example, this handler names each avatar after the user's ID:

```go
import (
    "fmt"
    "github.com/deonthomasgy/laravel-go/framework/httpx"
)

func Update(r *httpx.Request) *httpx.Response {
    user := r.Context().Value("user").(*models.User)
    // ... validation ...

    extension := form.Avatar.Extension()
    if extension == "" { extension = "png" }

    form.Avatar.
        StoreAs("avatars", fmt.Sprintf("%d.%s", user.ID, extension)).
        Disk("public").
        Do(r.Context())

    return httpx.Redirect().Back()
}
```

`extension()` inspects the file's contents rather than the client-supplied filename, so after the `image` validation rule passes, it is guaranteed to be a valid image extension such as `png` or `jpg`.

Never pass `ClientName` to `StoreAs`, since users control that value and could overwrite another user's file. To learn more about inspecting uploaded files, check out the [file uploads](requests.md#files) section of the requests guide.

<a name="deleting-files"></a>
## Deleting files

Use `storage.Delete` to remove a file. Deleting a path that does not exist succeeds without error:

```go
import "github.com/deonthomasgy/laravel-go/framework/storage"

storage.Delete(ctx, "avatars/1.png")
```

<a name="directories"></a>
## Directories

Use `files` to list files in a directory and `AllFiles` to include files in nested subdirectories. Similarly, `directories` and `AllDirectories` list subdirectories and nested subdirectories. Each returns a stream of paths that you can collect with `All`:

```go
import "github.com/deonthomasgy/laravel-go/framework/storage"

reports, _ := storage.Files(ctx, "reports")
```

Use `MakeDirectory` to create a directory along with any missing parent directories; if the directory already exists, it succeeds without error. Use `DeleteDirectory` to delete a directory along with all of its contents:

```go
storage.MakeDirectory(ctx, "reports/2026")

storage.DeleteDirectory(ctx, "reports/2025")
```

<a name="testing"></a>
## Testing

Call `storage.Fake` at the start of a test to replace any disk (including `s3`) with an isolated, empty temporary directory for the duration of the test:

```go
import (
    "fmt"
    "testing"
    "github.com/deonthomasgy/laravel-go/framework/foundation"
    "github.com/deonthomasgy/laravel-go/framework/storage"
    "github.com/deonthomasgy/laravel-go/framework/testing/prelude"
)

func TestUsersCanUploadAnAvatar(t *testing.T, app *foundation.Application) {
    disk := storage.Fake("public")

    user := models.CreateUser(map[string]any{
        "name":     "Taylor",
        "email":    "taylor@laravel.com",
        "password": "password",
    })

    testing.Request(app).
        Post("/avatar").
        ActingAs(user).
        Attach("avatar", "tests/fixtures/avatar.png").
        Send().
        AssertRedirect()

    disk.AssertExists(fmt.Sprintf("avatars/%d.png", user.ID))
}
```

The returned fake also provides `AssertMissing` and `AssertContents` for verifying file absence or exact bytes. Each test's fake is isolated to its own application, so concurrent tests never share files. You can learn more about building test requests in the [testing guide](testing.md#making-requests).
