# Dropbox File System

> [!IMPORTANT]
> **New import path: `unger.software/go-fs/dropboxfs`** since v1.0.0.
> Versions up to v1.0.0-rc.8 are `github.com/ungerik/go-fs/dropboxfs`. The code stays in this GitHub repository;
> replace the old path in your imports and `go.mod`.

A [go-fs](https://github.com/ungerik/go-fs) file system for a Dropbox account.

## Installation

Get the backend together with the go-fs core module, at the same version:

```bash
go get unger.software/go-fs unger.software/go-fs/dropboxfs
```

## Usage

```go
import (
	"context"
	"time"

	"unger.software/go-fs"
	"unger.software/go-fs/dropboxfs"
)

func main() {
	ctx := context.Background()

	// Fetches the account ID; does not register the file system
	dbxFS, err := dropboxfs.New(ctx, accessToken, &dropboxfs.Options{
		CacheTimeout: 5 * time.Minute, // metadata cache; zero disables it
		Mute:         true,            // suppress change notifications for the owner
	})
	if err != nil {
		panic(err)
	}
	defer dbxFS.Close() // also unregisters it

	// Register it so that fs.File URIs with its prefix resolve to this file system
	if err := fs.Register(dbxFS); err != nil {
		panic(err)
	}

	// Prefix is dropbox://<account id without "dbid:"> (stable per account);
	// ID() is the full account ID including "dbid:"
	file := dbxFS.RootDir().Join("notes.md")

	if err := file.WriteAllString(ctx, "Hello, Dropbox!"); err != nil {
		panic(err)
	}
	content, err := file.ReadAllString(ctx)
	if err != nil {
		panic(err)
	}
	_ = content
}
```

`NewAndRegister(ctx, accessToken, opts)` creates and registers the file system
in one step and returns only an error. It is intended for programs that know
the account ID and address files by URI; `fs.GetFileSystem(uri)` returns the
registered file system.

### Options

A `nil` `*Options` uses the zero values:

| Field | Meaning | Zero value |
|---|---|---|
| `CacheTimeout` | duration to cache file metadata (up to 10,000 entries under case-insensitive keys) | `0` (cache disabled) |
| `Mute` | suppresses Dropbox change notifications to the account owner (useful for automation) | `false` (notifications on) |
| `HTTPClient` | custom HTTP client for all API requests (ignores the `accessToken` argument) | client authenticated with `accessToken` |

### Short-lived tokens

Dropbox issues short-lived access tokens (4 hours) for apps created since
2021. Long-running programs need a refresh token and an OAuth2 client that
refreshes access tokens automatically. Pass that client via
`Options.HTTPClient` (the `accessToken` argument is ignored):

```go
import (
	"github.com/dropbox/dropbox-sdk-go-unofficial/v6/dropbox"
	"golang.org/x/oauth2"
)

conf := &oauth2.Config{
	ClientID:     appKey,
	ClientSecret: appSecret,
	Endpoint:     dropbox.OAuthEndpoint(""),
}
client := conf.Client(ctx, &oauth2.Token{RefreshToken: refreshToken})
dbxFS, err := dropboxfs.New(ctx, "", &dropboxfs.Options{HTTPClient: client})
if err != nil {
	return err
}
defer dbxFS.Close()
```

## How Dropbox concepts map to the file system

- **Native operations.** `WriteAll`, `OpenReadWriter`, `CopyFile`, `Move`,
  `RemoveAll`, `ListDirRecursive`, and `ValidateName` are implemented natively
  (and writers from `OpenWriter` and `OpenReadWriter` implement
  `fs.WriteAborter`). Everything else uses the generic emulation of the `fs`
  package.
- **Case insensitivity.** Dropbox paths are case-insensitive: `/Docs/a.txt`
  and `/docs/A.TXT` refer to the same file. `FileInfo` values report names in
  the casing Dropbox stores (typically the creation casing). `Move` supports
  renames that change only the case of a name or its Unicode normalization
  (like `é` as one or as two code points), which Dropbox maps to the same
  path; `CopyFile` onto such a variant of its source is a no-op.
- **Names.** `ValidateName` rejects names that are not valid UTF-8 (whose
  bytes JSON encoding would replace), contain a NUL character or a backslash,
  or end with a space (the Dropbox API refuses the last two as
  `path/malformed_path`), and the names that the Dropbox API refuses as
  `path/disallowed_name` in any case: `desktop.ini`, `thumbs.db`, `.ds_store`,
  `icon\r`, `.dropbox`, `.dropbox.attr`, and temporary files starting with
  `~$` or `.~`, or starting with `~` and ending with `.tmp`. So a copy or move
  into Dropbox fails before writing anything, also of a folder that Windows
  or macOS created these files in.
- **Folders.** Matching the Dropbox API, `MakeDir`, uploads, `Move`, and
  `CopyFile` automatically create missing parent folders.
- **Uploads.** Files up to 150 MiB upload in a single request; larger files
  use a chunked upload session (32 MiB chunks). `OpenWriter` streams chunks as
  data is written, holding at most one chunk in memory. `Abort` discards
  buffered data and leaves any started upload session uncommitted so the
  target file stays unchanged.
- **Move and copy.** Dropbox refuses to move or copy onto an existing path,
  so an existing destination file is deleted first—pinned to the checked
  revision (`ParentRev`) so a folder or newer file that replaced it
  concurrently is never deleted. Replaced files remain restorable in Dropbox
  version history.
  - Moving onto an existing folder wraps `os.ErrExist`; copying onto an
    existing folder returns `fs.ErrIsDirectory`.
  - Moving a folder onto a file returns `fs.ErrIsNotDirectory`; moving a
    folder into itself wraps `os.ErrInvalid`.
  - The source is verified on the server before any destination file is
    deleted, so copying a cached path that became a folder returns
    `fs.ErrIsDirectory` and leaves the destination intact.
- **Remove.** `Remove` and `RemoveAll` reject the root directory `/` with an
  error wrapping `os.ErrInvalid`. Because the Dropbox API deletes folders
  recursively, `Remove` always checks the path type on the server (never the
  cache) and returns `fs.ErrDirectoryNotEmpty` for non-empty folders. Files
  are deleted only at their checked revision; content added to an empty folder
  between the check and deletion is deleted with it.
- **Cache.** When `Options.CacheTimeout` is set, metadata from `Stat`,
  listings, and writes is cached under case-insensitive keys (capped at
  10,000 entries, evicting expired entries). Every write invalidates affected
  entries, including entries below moved or deleted folders.
- **Errors.** Missing paths wrap `os.ErrNotExist`, reading or writing a folder
  returns `fs.ErrIsDirectory`, listing a file or writing below one returns
  `fs.ErrIsNotDirectory`, and `MakeDir` on an existing path wraps
  `os.ErrExist`. Transport, rate-limit, and authorization errors are returned
  unchanged and never mistaken for a missing file. After `Close`, every method
  returns `fs.ErrFileSystemClosed`.
- **Permissions.** Dropbox has no permission model; reported permissions are
  `dropboxfs.DefaultPermissions` and `dropboxfs.DefaultDirPermissions`.

## Testing

Unit tests run offline without any configuration: `TestConformance` runs the
go-fs conformance suite against an in-memory fake of the Dropbox files API
(`fakeclient_test.go`) that models case-insensitive paths, conflicts,
pagination, and upload sessions. `TestConformanceOnline` and
`TestValidateNameOnline` run against a real Dropbox account and skip unless
`DROPBOX_ACCESS_TOKEN` is set:

```bash
go test ./...
```

> [!IMPORTANT]
> With `DROPBOX_ACCESS_TOKEN` set, run the tests with `-timeout 30m`. The live
> conformance suite takes longer than the 10 minute default timeout of
> `go test`, and with the default it skips its last checks and fails.

Running the live test is a manual step. **Never commit a token**: export it in
the shell running the tests rather than writing it into a file in the
repository.

### 1. Create a Dropbox app and an access token

1. Open the [Dropbox App Console](https://www.dropbox.com/developers/apps)
   and click *Create app*.
2. Choose *Scoped access* and the **App folder** access type, then name the
   app. App folder access confines all test operations to `Apps/<app name>/`
   and keeps the rest of your Dropbox out of reach.
3. On the app's *Permissions* tab, enable these scopes and click *Submit*:

   | Scope | Used for |
   |---|---|
   | `account_info.read` | account ID that becomes the prefix |
   | `files.metadata.read` | `Stat`, `ListDir` |
   | `files.metadata.write` | `MakeDir`, `Move`, `Remove` |
   | `files.content.read` | `OpenReader`, `ReadAll` |
   | `files.content.write` | `OpenWriter`, `WriteAll`, `CopyFile` |

4. Back on the *Settings* tab, click *Generate* under *Generated access token*
   and copy the token. Generate it **after** submitting the scopes; tokens
   issued earlier do not carry newly added scopes.

Generated tokens expire after 4 hours; generate a fresh one for each test
session.

### 2. Set the environment variables

| Variable | Required | Default | Meaning |
|---|---|---|---|
| `DROPBOX_ACCESS_TOKEN` | yes | — | access token from step 1 (live test skips without it) |
| `DROPBOX_TEST_DIR` | no | `/go-fs-test` | directory in which every run of a live test creates its own run directory |
| `DROPBOX_MUTE` | no | unset | `true` or `1` mutes Dropbox change notifications |

> [!WARNING]
> Every run of a live test works in its own directory
> `DROPBOX_TEST_DIR/run-<UTC start time>-<random>`, which it creates and
> removes again, and it removes run directories older than 24 hours that
> killed runs left behind. Point `DROPBOX_TEST_DIR` only at a dedicated test
> directory, never at real data. With an App folder app, the path is
> relative to the app folder, so the default `/go-fs-test` maps to
> `Apps/<app name>/go-fs-test` and nothing outside it can be touched.

### 3. Run the tests

```bash
cd dropboxfs
 export DROPBOX_ACCESS_TOKEN='sl.your-token-here'
go test -v -timeout 30m ./...
```

The leading space before `export` keeps the token out of shell history when
history ignoring is enabled (`HISTCONTROL=ignorespace` in bash,
`setopt HIST_IGNORE_SPACE` in zsh; neither is on by default).

To run only the live tests:

```bash
go test -v -timeout 30m -run 'Online' ./...
```

The live suite makes thousands of API calls and can take longer than the
10 minute default timeout of `go test`. If the time runs short, the suite
usually skips its remaining checks, still removes its run directory, and
fails with an error asking for a longer `-timeout`. A run that panics on the
timeout leaves its run directory behind; the next run removes it once it is
older than 24 hours.

If the tests fail with `expired_access_token`, generate a new token. If they
fail with `missing_scope`, enable the missing scope from the table above and
generate a new token afterward.

## See also

- [How to connect a remote backend](../docs/howto-connect-a-remote-backend.md)
- [FileSystem interfaces reference](../docs/reference-filesystem-interfaces.md)
- [Errors reference](../docs/reference-errors.md)

## License

Part of the [go-fs](https://github.com/ungerik/go-fs) project.
