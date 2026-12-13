# Azure Blob Storage File System

> [!IMPORTANT]
> **New import path: `unger.software/go-fs/azureblobfs`** since v1.0.0.
> Versions up to v1.0.0-rc.8 are `github.com/ungerik/go-fs/azureblobfs`. The code stays in this GitHub repository;
> replace the old path in your imports and `go.mod`.

A [go-fs](https://github.com/ungerik/go-fs) file system for Azure Blob
Storage containers, built on the
[Azure SDK for Go](https://github.com/Azure/azure-sdk-for-go)
(`sdk/storage/azblob`).

## Installation

Get the backend together with the go-fs core module, at the same version:

```bash
go get unger.software/go-fs unger.software/go-fs/azureblobfs
```

## Usage

```go
import (
	"context"
	"os"

	"unger.software/go-fs"
	"unger.software/go-fs/azureblobfs"
)

func main() {
	ctx := context.Background()

	blobFS, err := azureblobfs.NewFromConnectionString(
		ctx,
		os.Getenv("AZURE_STORAGE_CONNECTION_STRING"),
		"assets", // container name
		nil,      // or &azureblobfs.Options{ReadOnly: true}
	)
	if err != nil {
		panic(err)
	}
	defer blobFS.Close() // also unregisters it

	// Register it so that fs.File URIs resolve to this file system
	if err := fs.Register(blobFS); err != nil {
		panic(err)
	}

	// Use it like any other go-fs file system
	file := blobFS.RootDir().Join("images", "logo.png")

	if err := file.WriteAll(ctx, logo); err != nil {
		panic(err)
	}
	data, err := file.ReadAll(ctx)
	if err != nil {
		panic(err)
	}
	files, err := file.Dir().ListDirMax(ctx, -1, "*.png")
	if err != nil {
		panic(err)
	}
	_, _ = data, files
}
```

- `New(ctx, client, opts)` takes a configured `*container.Client`, which is
  the way to use managed identities, SAS tokens, or any other credential type
  the Azure SDK supports. It does not register the file system.
- `NewFromConnectionString(ctx, connectionString, container, opts)` builds
  the container client from a connection string. Like `New`, it does not
  register the file system.
- `NewAndRegister(ctx, client, opts)` creates and registers it in one step
  and returns only an error, wrapping `fs.ErrAlreadyRegistered` if another
  file system is registered for the container.

```go
client, err := container.NewClient(
	"https://myaccount.blob.core.windows.net/assets",
	credential, // e.g. from azidentity.NewDefaultAzureCredential
	nil,
)
if err != nil {
	return err
}
if err := azureblobfs.NewAndRegister(ctx, client, nil); err != nil {
	return err
}
```

File URIs have the form `azblob://<host>/<container>/<blob name>`, for
example `azblob://myaccount.blob.core.windows.net/assets/images/logo.png`.
URL queries (such as SAS tokens) are never part of file URIs, and the file
system strips URL queries and SAS signatures from error messages so secrets
do not leak into logs. `Name()` is `"Azure Blob Storage"` and `ID()` is the
prefix without the scheme.

### Options

A `nil` `*Options` uses the zero values:

| Field | Meaning | Zero value |
|---|---|---|
| `ReadOnly` | makes every write operation return `fs.ErrReadOnlyFileSystem` | `false` (read/write) |
| `SkipContainerCheck` | skips the startup listing check in `New` (and directory-collision checks on write) | `false` (`New` lists one blob to verify access) |
| `DeleteSnapshots` | lets `Remove`, `RemoveAll`, and `Move` delete blob snapshots together with their base blobs | `false` (fails with `azureblobfs.ErrSnapshotsPresent`) |

**Container check.** Unless `SkipContainerCheck` is set, `New` lists one blob
to verify that the container exists and can be listed. This works with account
keys, Entra ID roles, and SAS tokens with list permission (including
container-scoped SAS tokens, which do not allow reading container properties).
Set `SkipContainerCheck` for credentials without list permission, such as an
upload-only SAS; writes then also skip their directory check, which requires
listing.

**Snapshots.** Azure refuses to delete a blob that has snapshots unless they
are deleted with it:

- By default (`DeleteSnapshots: false`), `Remove` returns an error wrapping
  `azureblobfs.ErrSnapshotsPresent`. `RemoveAll` lists the tree with snapshots
  first and returns that error before deleting anything (a snapshot created
  concurrently after that listing still stops `RemoveAll` with the same error).
- `Move` and `Rename` within the container check for snapshots before copying
  anything and leave both source and destination untouched if snapshots are
  present. A cross-filesystem move copies first and fails when deleting the
  source.
- With `DeleteSnapshots: true`, snapshots are deleted together with their
  blobs; deleted snapshots cannot be recovered unless soft delete is enabled
  on the storage account.

## How Azure Blob concepts map to the file system

- **Paths and blob names.** File system paths are rooted (`/images/logo.png`),
  whereas blob names are not (`images/logo.png`). Blobs that no clean path
  maps to (leading slash or empty segments like `/x.txt` or `images//x.png`)
  are skipped by listings. The file system implements
  `fs.ValidateNameFileSystem`, so a copy or move into it fails before writing
  anything if a name is not valid UTF-8, contains a backslash (which Blob
  Storage treats as a separator) or a control character (invalid in listing
  XML), ends with a dot (which Blob Storage strips), or exceeds 1024
  characters. The service enforces the 1024-character limit on the full blob
  name on write.
- **Directories.** Blob Storage has no real directories. Any blob prefix with
  at least one blob below it is an implicit directory. `MakeDir` creates a
  zero-byte marker blob with a trailing slash so empty directories exist too;
  `Stat`, `ListDir`, and `Remove` treat both uniformly. `MakeDir` on an
  existing path wraps `os.ErrExist`, `ListDir` of a missing directory wraps
  `os.ErrNotExist`, `Remove` of a non-empty directory returns
  `fs.ErrDirectoryNotEmpty`, and `RemoveAll` deletes everything below a
  prefix. `Remove` and `RemoveAll` reject the root directory with an error
  wrapping `os.ErrInvalid`. Writing or copying onto a directory returns
  `fs.ErrIsDirectory`.
- **Native operations.** `ReadAll`, `WriteAll`, `OpenReadWriter`, `Touch`,
  `RemoveAll`, `ListDirRecursive`, `CopyFile`, and `Move` are native;
  everything else uses the generic emulation of the `fs` package.
  - Readers seek using range requests pinned to the ETag observed when the
    reader opened (`If-Match`). If the blob is replaced mid-read, the next
    range request fails instead of mixing bytes from two versions.
  - `ReadAll` preallocates up to 16 MiB from `Content-Length`, growing
    incrementally for larger blobs rather than allocating the full size up
    front.
- **Streaming writes.** `OpenWriter` stages 4 MiB blocks as data is written
  and commits them on `Close` (smaller payloads upload in a single request on
  `Close`). Memory stays bounded and the blob only appears or changes once
  `Close` completes. Writers implement `fs.WriteAborter`: `Abort` cancels the
  upload without committing (Azure garbage-collects uncommitted blocks after
  a week).
- **CopyFile.** Performs a server-side blob copy.
- **Move.** Because Azure has no native rename, `Move` copies blobs
  server-side and deletes sources only after all copies succeed:
  - Every copy and delete is pinned to the source blob's ETag, so a source
    replaced concurrently is never deleted; `Move` preserves it and returns an
    error (leaving the copied old version at the destination).
  - Copies are also pinned on the destination (`If-None-Match: *` when missing
    or moving a directory; `If-Match` for an existing destination blob).
    Concurrent creates or overwrites at the destination stop `Move` with an
    error wrapping `os.ErrExist` (`fs.ErrAlreadyExists` for a destination
    blob) without deleting any source blob.
  - A source deleted before its copy fails with an error wrapping
    `os.ErrNotExist` (earlier copies remain at the destination). A source
    deleted after its copy—including after a retried delete whose response was
    lost—is treated as already removed.
  - If the SDK retries a copy whose response was lost and hits a destination
    precondition error against the copy Azure already completed, `Move`
    verifies the destination matches the source copy (source blob, size,
    `Content-MD5`, and completion time) and continues.
- **Touch.** Updates modification time by re-setting the blob's content
  headers (Set Blob Properties), preserving them, the metadata (including key
  casing), and the content; it needs the read permission. For a missing
  path, `Touch` creates an empty blob conditionally so a concurrently created
  blob is never overwritten. A blob replaced or deleted while `Touch` runs
  is left alone.
- **Permissions and links.** Access is governed by Azure roles and SAS tokens;
  reported permissions are `azureblobfs.DefaultPermissions` and
  `azureblobfs.DefaultDirPermissions`. There are no symbolic links and no
  native append (`Append` is emulated by rewriting the blob).
- **Errors.** Missing blobs wrap `os.ErrNotExist`; deleting a blob with
  snapshots without `Options.DeleteSnapshots` wraps
  `azureblobfs.ErrSnapshotsPresent`. After `Close`, every method—including
  `Close` on previously opened writers—returns `fs.ErrFileSystemClosed`.

## Testing

The tests run the go-fs conformance suite against
[Azurite](https://github.com/Azure/Azurite) in a Docker container
(`mcr.microsoft.com/azure-storage/azurite`), along with tests for container
SAS tokens, streaming writers, ETag-pinned moves, snapshot handling, and
error redaction. Azurite lowercases metadata keys, so metadata case
preservation in `Touch` is only exercised on a real account (see below).

Docker is required for most tests. They are skipped when Docker is
unavailable (the `docker` command is missing or `docker info` fails). When
Docker is available but the container cannot be started, the test run fails
instead of skipping, except on Windows, where Docker typically cannot run the
Linux image and the tests are skipped. Offline unit tests (constructors, error
redaction, writers) always run.

```bash
go test ./...
```

To run the same tests against a real storage account instead of Azurite,
set `GOFS_AZURE_TEST_CONNECTION_STRING` to a connection string with the
account key (the tests create SAS tokens with it). The tests then run in a
new container named `gofs-test-<random>`, which is deleted at the end of the
run. Use an account without hierarchical namespace. Where Azurite and
Azure answer differently, like 412 `ConditionNotMet` of Azurite and 404
`BlobNotFound` of Azure for a delete pinned with `If-Match` of a missing
blob, the tests expect the answer of the server they run against.

```bash
GOFS_AZURE_TEST_CONNECTION_STRING='DefaultEndpointsProtocol=https;AccountName=…;AccountKey=…;EndpointSuffix=core.windows.net' go test ./...
```

## See also

- [How to connect a remote backend](../docs/howto-connect-a-remote-backend.md)
- [FileSystem interfaces reference](../docs/reference-filesystem-interfaces.md)
- [Errors reference](../docs/reference-errors.md)

## License

Part of the [go-fs](https://github.com/ungerik/go-fs) project.
