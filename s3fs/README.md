# S3 File System

> [!IMPORTANT]
> **New import path: `unger.software/go-fs/s3fs`** since v1.0.0.
> Versions up to v1.0.0-rc.8 are `github.com/ungerik/go-fs/s3fs`. The code stays in this GitHub repository;
> replace the old path in your imports and `go.mod`.

Objects in Amazon S3 and S3-compatible stores as
[go-fs](https://github.com/ungerik/go-fs) files: `s3://bucket/report.pdf` is
read, written, listed, copied, and moved like a local path.
[S3-compatible services](#s3-compatible-services) documents the client
settings for Cloudflare R2, Backblaze B2, Wasabi, DigitalOcean Spaces, Google
Cloud Storage, and Hetzner Object Storage, including automatic fallbacks when
a service refuses server-side copies of large objects.

## Installation

Get the backend together with the go-fs core module, at the same version:

```bash
go get unger.software/go-fs unger.software/go-fs/s3fs
```

## Usage

```go
import (
	"context"

	"unger.software/go-fs"
	"unger.software/go-fs/s3fs"
)

func main() {
	ctx := context.Background()

	// Uses the default AWS credential chain; does not register the file system
	bucket, err := s3fs.NewLoadDefaultConfig(ctx, "my-bucket", nil)
	if err != nil {
		panic(err)
	}
	defer bucket.Close() // also unregisters it

	// Register it so that fs.File URIs resolve to this file system
	if err := fs.Register(bucket); err != nil {
		panic(err)
	}

	// Use it like any other go-fs file system
	file := fs.File("s3://my-bucket/path/to/file.txt")

	if err := file.WriteAllString(ctx, "Hello, S3!"); err != nil {
		panic(err)
	}
	content, err := file.ReadAllString(ctx)
	if err != nil {
		panic(err)
	}
	files, err := file.Dir().ListDirMax(ctx, -1)
	if err != nil {
		panic(err)
	}
	_, _ = content, files
}
```

- `s3fs.New(client, bucket, opts)` takes a configured `*s3.Client`, returns
  the file system without registering it, and sends no request.
- `s3fs.NewAndRegister(client, bucket, opts)` creates and registers it in one
  step and returns only an error (wrapping `fs.ErrAlreadyRegistered` if another
  file system holds the prefix). To close and unregister it later, fetch it
  with `fs.GetFileSystemByPrefixOrNil("s3://my-bucket")`, or use `New` and
  `fs.Register` to keep the instance.
- `s3fs.NewLoadDefaultConfig(ctx, bucket, opts)` loads the default AWS
  configuration and creates the client in one step; like `New`, it does not
  register the file system.

File URIs have the form `s3://bucket-name/key`, matching the AWS CLI and SDKs.
`Name()` is `"S3"` and `ID()` is the bucket name (or `Options.Prefix` when a
custom prefix is set).

### Options

A `nil` `*Options` or zero fields use the defaults:

| Field | Meaning | Zero value |
|---|---|---|
| `ReadOnly` | makes every write operation return `fs.ErrReadOnlyFileSystem` | `false` (read/write) |
| `MultipartUploadThreshold` | byte threshold from which uploads switch from single `PutObject` to multipart upload | `16 MiB` |
| `MultipartDownloadThreshold` | byte threshold from which `ReadAll` downloads using concurrent range requests | `16 MiB` |
| `PartSize` | part and range size in bytes for multipart transfers (S3 requires at least 5 MiB) | `8 MiB` |
| `Concurrency` | number of parts transferred concurrently per multipart upload, download, or copy | `5` |
| `Prefix` | custom URI prefix (for buckets with the same name on different endpoints, e.g. `"s3://minio.example.com/backup"`) | `"s3://" + bucket` |

When `Prefix` is set, `ID()` returns that prefix instead of the bucket name.

### Credentials

The AWS SDK for Go v2 resolves credentials from environment variables
(`AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `AWS_SESSION_TOKEN`), shared
credentials files, IAM roles, or static credentials:

```go
client := s3.New(s3.Options{
	Region:      "us-east-1",
	Credentials: credentials.NewStaticCredentialsProvider(accessKey, secretKey, ""),
})
```

See the [AWS SDK for Go v2 configuration guide](https://aws.github.io/aws-sdk-go-v2/docs/configuring-sdk/).

### S3-compatible services

Point the client at the service endpoint. Self-hosted services like MinIO or
Ceph RGW usually need `UsePathStyle: true`. Services that do not verify or
accept the SDK's default checksums need checksum options set to
`WhenRequired`; `s3fs` propagates the client's checksum settings to its
multipart uploads and ranged downloads as well. A client constructed with
`s3.New` sends no checksums unless configured; `config.LoadDefaultConfig`
enables them by default, so pass `config.WithRequestChecksumCalculation` and
`config.WithResponseChecksumValidation` there instead.

```go
client := s3.New(s3.Options{
	Region:       "auto",
	Credentials:  credentials.NewStaticCredentialsProvider(accessKey, secretKey, ""),
	BaseEndpoint: new("https://ACCOUNT_ID.r2.cloudflarestorage.com"),
	// Only for services without support for the default checksums
	RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
	ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
})
```

| Service | `BaseEndpoint` | `Region` | `UsePathStyle` | Checksums |
|---|---|---|---|---|
| Amazon S3 | not set | bucket region | `false` | SDK default |
| Cloudflare R2 | `https://ACCOUNT_ID.r2.cloudflarestorage.com` | `auto` | either | `WhenRequired` |
| Backblaze B2 | `https://s3.REGION.backblazeb2.com` | endpoint region, like `us-west-004` | `true` for bucket names with dots | `WhenRequired`, required |
| Wasabi | `https://s3.REGION.wasabisys.com`, the bucket's region | bucket region | `true` | `WhenRequired` |
| DigitalOcean Spaces | `https://REGION.digitaloceanspaces.com` | `us-east-1` | `true` for bucket names with dots | `WhenRequired` |
| Google Cloud Storage | `https://storage.googleapis.com` | `auto` | `true` | `WhenRequired`, required, plus the signing fix below |
| Hetzner Object Storage | `https://LOCATION.your-objectstorage.com`, like `fsn1` | location, like `fsn1` | `false` | `WhenRequired` |

Service-specific notes:

- **Cloudflare R2** allows one write per second to the same key and returns
  `429 TooManyRequests` above that, which the SDK does not retry by default:
  set `Retryer: retry.AddWithErrorCodes(retry.NewStandard(), "TooManyRequests")`
  (`github.com/aws/aws-sdk-go-v2/aws/retry`). R2 matches keys by Unicode
  normalization, so `"café"` in NFC and NFD is the same object; `Move` between
  the two spellings is refused because deleting the source would delete the
  moved object.
- **Backblaze B2** retains every object version: overwrites, `Touch`, and
  deletes leave older versions that are billed until a lifecycle rule removes
  them.
- **Wasabi** bills objects for a minimum of 90 days (30 days with reserved
  capacity) even if deleted or overwritten earlier, so `Touch`, `Move`, and
  overwrites of younger objects incur the remaining days. Keys containing
  characters outside the Basic Multilingual Plane (such as emoji) are rejected.
- **DigitalOcean Spaces** Cold Storage buckets allow 25 listings per second,
  and every write lists the target key once to verify it is not a directory.
- **Google Cloud Storage** modifies the `Accept-Encoding` header after the SDK
  signs the request, causing `403 SignatureDoesNotMatch` unless the header is
  excluded from signing. Add this middleware to the client's `APIOptions`:

  ```go
  type acceptEncodingKey struct{}

  // excludeAcceptEncodingFromSignature removes Accept-Encoding before
  // the request is signed and restores it after.
  func excludeAcceptEncodingFromSignature(stack *middleware.Stack) error {
  	err := stack.Finalize.Insert(middleware.FinalizeMiddlewareFunc("RemoveAcceptEncoding",
  		func(ctx context.Context, in middleware.FinalizeInput, next middleware.FinalizeHandler) (middleware.FinalizeOutput, middleware.Metadata, error) {
  			if req, ok := in.Request.(*smithyhttp.Request); ok {
  				ctx = middleware.WithStackValue(ctx, acceptEncodingKey{}, req.Header.Get("Accept-Encoding"))
  				req.Header.Del("Accept-Encoding")
  			}
  			return next.HandleFinalize(ctx, in)
  		}), "Signing", middleware.Before)
  	if err != nil {
  		return err
  	}
  	return stack.Finalize.Insert(middleware.FinalizeMiddlewareFunc("RestoreAcceptEncoding",
  		func(ctx context.Context, in middleware.FinalizeInput, next middleware.FinalizeHandler) (middleware.FinalizeOutput, middleware.Metadata, error) {
  			if req, ok := in.Request.(*smithyhttp.Request); ok {
  				if value, _ := middleware.GetStackValue(ctx, acceptEncodingKey{}).(string); value != "" {
  					req.Header.Set("Accept-Encoding", value)
  				}
  			}
  			return next.HandleFinalize(ctx, in)
  		}), "Signing", middleware.After)
  }
  ```

  `middleware` is `github.com/aws/smithy-go/middleware` and `smithyhttp` is
  `github.com/aws/smithy-go/transport/http`. Use HMAC keys as credentials.
  GCS has no `UploadPartCopy`, so `s3fs` detects GCS endpoints and copies
  objects of any size with `CopyObject`. GCS also has no `DeleteObjects`, so
  `RemoveAll` deletes objects individually there. Incomplete multipart uploads
  do not expire automatically on GCS; configure a bucket lifecycle rule to
  clean them up.

## How S3 concepts map to the file system

- **Paths and keys.** File system paths are rooted (`/docs/readme.txt`),
  whereas object keys are not (`docs/readme.txt`). Keys that no clean path
  maps to (leading slash or empty segments like `/x.txt` or `docs//x.txt`) are
  skipped by listings (see [Migrating from v0](#migrating-from-v0)).
  `fs.ValidateNameFileSystem` rejects names that are not valid UTF-8, contain
  a backslash (rejected by S3-compatible servers) or a control character
  (invalid in listing XML), or exceed 1024 bytes, so a copy or move into S3
  fails before writing anything. The server enforces the 1024-byte limit on
  the full key on write.
- **Directories.** S3 has no real directories. A prefix with at least one
  object below it is an implicit directory. `MakeDir` creates a zero-byte
  marker object with a trailing slash (`docs/`) so empty directories exist
  too; `Stat`, `ListDir`, and `Remove` treat both uniformly.
  - `ListDirRecursive` is implemented natively using `ListObjectsV2` without
    a delimiter.
  - `MakeDir` on an existing path wraps `os.ErrExist`, `ListDir` of a missing
    directory wraps `os.ErrNotExist`, `Remove` of a non-empty directory
    returns `fs.ErrDirectoryNotEmpty`, and `RemoveAll` deletes everything
    below a prefix using batched `DeleteObjects` requests.
  - `Remove` and `RemoveAll` reject the root directory with an error wrapping
    `os.ErrInvalid`.
  - Writing or copying onto a directory returns `fs.ErrIsDirectory`; this
    check costs one `ListObjectsV2` request per write.
- **Transfers.** Transfers use the AWS
  [transfer manager](https://pkg.go.dev/github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager):
  - `ReadAll` downloads objects at or above `MultipartDownloadThreshold` using
    concurrent range requests pinned to the object's ETag (except objects with
    `Content-Encoding`, which are read in one request to avoid servers like
    GCS ignoring ranges while decompressing).
  - `WriteAll` switches to multipart uploads from `MultipartUploadThreshold`.
  - `OpenReader` streams the object body.
  - `OpenWriter` buffers up to `MultipartUploadThreshold` and uploads on
    `Close`, or streams parts concurrently above that threshold so memory
    stays bounded; the object only appears or changes when `Close` completes.
    Writers implement `fs.WriteAborter`: `Abort` cancels the upload and aborts
    any multipart upload without committing.
  - `OpenReadWriter` buffers the object in memory and uploads it on `Close`.
- **CopyFile and Touch.**
  - `CopyFile` performs a server-side `CopyObject` (or multipart
    `UploadPartCopy` above 5 GiB), preserving storage class and server-side
    encryption. If a service rejects the copy with `501 Not Implemented` or
    `413` (such as conditional `UploadPartCopy` on R2 or B2), `s3fs` falls
    back to downloading and re-uploading with source metadata (without tags),
    returning `fs.ErrUnsupported` if the download differs in `Content-Length`
    or `Content-Encoding`.
  - `Touch` on an existing object copies it onto itself because S3 cannot
    update `LastModified` in place. It preserves content headers, user
    metadata, storage class, and encryption (but not ACLs, and not tags above
    5 GiB). Services that refuse self-copy return `fs.ErrUnsupported`.
- **Permissions and links.** Access is governed by IAM policies; reported
  permissions are `s3fs.DefaultPermissions` and `s3fs.DefaultDirPermissions`.
  There are no symbolic links and no native append (`Append` is emulated by
  rewriting the object). `Move` and `Rename` copy and delete.
- **Errors.** Missing objects wrap `os.ErrNotExist`. After `Close`, every
  method—including `Close` on previously opened writers—returns
  `fs.ErrFileSystemClosed`.

## Migrating from v0

go-fs v0 used the rooted path as the object key, so `/docs/x.txt` became the
key `/docs/x.txt` with a leading slash. v1 uses `docs/x.txt` like the AWS CLI
and other S3 tools, and ignores legacy leading-slash keys because their paths
would clean to the new keys.

Copy legacy objects to the new keys once, for example with the AWS SDK
(`CopyObject` handles objects up to 5 GiB; use multipart copy or a tool like
[rclone](https://rclone.org) for larger objects):

```go
func migrateLeadingSlashKeys(ctx context.Context, client *s3.Client, bucket string) error {
	paginator := s3.NewListObjectsV2Paginator(client, &s3.ListObjectsV2Input{
		Bucket: new(bucket),
		Prefix: new("/"),
	})
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return err
		}
		for _, obj := range page.Contents {
			oldKey := aws.ToString(obj.Key)
			newKey := strings.TrimLeft(oldKey, "/")
			if newKey == "" {
				continue // skip a legacy root marker "/"
			}
			// The copy source is URL-encoded; S3 decodes "+" as a space
			source := bucket + "/" + strings.ReplaceAll(url.PathEscape(oldKey), "+", "%2B")
			_, err = client.CopyObject(ctx, &s3.CopyObjectInput{
				Bucket:     new(bucket),
				Key:        new(newKey),
				CopySource: new(source),
			})
			if err != nil {
				return fmt.Errorf("copying %q: %w", oldKey, err)
			}
		}
	}
	return nil
}
```

After verifying the copies, delete the old keys (using the same listing with
`DeleteObjects`). Objects written by both v0 and other tools under the same
name converge onto one object, with the copy replacing the existing one.

## Testing

The tests run the go-fs conformance suite against an
[S3Mock](https://github.com/adobe/S3Mock) container started with Docker
(`adobe/s3mock:5.2.3` on a free local port), plus tests for multipart
uploads and downloads, aborting failed uploads, S3-compatible provider edge
cases, and error redaction. MinIO is no longer used because its Docker images
were removed. S3Mock accepts any credentials, so authentication is not tested.
The tests work around two S3Mock differences from AWS: it refuses self-copy
without user metadata (AWS accepts `REPLACE`), and `AbortMultipartUpload`
deletes an existing object at the same key (AWS keeps it).

Docker is required for most tests. They are skipped when Docker is
unavailable (`docker` is missing or `docker info` fails). When Docker is
available but the container cannot be started, the test run fails instead of
skipping, except on Windows, where Docker typically cannot run the Linux image
and the tests are skipped. Offline unit tests (constructors, key escaping,
writers, error redaction, and provider quirks against an in-memory fake store:
checksums, abort dates, refused copies, broken listing pages, delete batches)
always run.

```bash
go test ./...
```

## See also

- [How to connect a remote backend](../docs/howto-connect-a-remote-backend.md)
- [FileSystem interfaces reference](../docs/reference-filesystem-interfaces.md)
- [Errors reference](../docs/reference-errors.md)
- [Migrating to v1](../docs/MIGRATION_v1.md)

## License

Part of the [go-fs](https://github.com/ungerik/go-fs) project.
