# OneDrive and SharePoint File System

A [go-fs](https://github.com/ungerik/go-fs) file system for Microsoft OneDrive
(Personal and Business) and SharePoint document libraries over the Microsoft
Graph API.

## Installation

Get the backend together with the go-fs core module, at the same version:

```bash
go get unger.software/go-fs unger.software/go-fs/onedrivefs
```

## Usage

```go
import (
	"context"
	"os"

	"golang.org/x/oauth2/clientcredentials"

	"unger.software/go-fs"
	"unger.software/go-fs/onedrivefs"
)

func main() {
	ctx := context.Background()

	// Microsoft Entra ID app with application permission
	// Sites.Selected, Sites.ReadWrite.All, or Files.ReadWrite.All
	credentials := &clientcredentials.Config{
		ClientID:     clientID,
		ClientSecret: os.Getenv("ONEDRIVE_CLIENT_SECRET"),
		TokenURL:     "https://login.microsoftonline.com/" + tenantID + "/oauth2/v2.0/token",
		Scopes:       []string{"https://graph.microsoft.com/.default"},
	}

	// Fetches the drive ID; does not register the file system
	driveFS, err := onedrivefs.New(ctx, "sites/"+siteID+"/drive", credentials.TokenSource(ctx), nil)
	if err != nil {
		panic(err)
	}
	defer driveFS.Close() // also unregisters it

	// Register it so that fs.File URIs with its prefix resolve to this file system
	if err := fs.Register(driveFS); err != nil {
		panic(err)
	}

	// Prefix is onedrive://<drive ID> (stable per drive); ID() returns the drive ID
	file := driveFS.RootDir().Join("Reports", "2026.md")

	if err := file.WriteAllString(ctx, "Hello, SharePoint!"); err != nil {
		panic(err)
	}
	content, err := file.ReadAllString(ctx)
	if err != nil {
		panic(err)
	}
	_ = content
}
```

The `drive` argument of `New` is either a drive ID or the Graph API path of a
drive resource:

| Drive                                     | Argument                                  | Access token |
| ----------------------------------------- | ----------------------------------------- | ------------ |
| Signed-in user's OneDrive                 | `me/drive`                                | delegated    |
| A specific user's OneDrive                | `users/<user ID or principal name>/drive` | any          |
| Default document library of a site        | `sites/<site ID>/drive`                   | any          |
| Document library of a Microsoft 365 group | `groups/<group ID>/drive`                 | any          |
| Any drive by ID                           | `<drive ID>` or `drives/<drive ID>`       | any          |

`NewAndRegister(ctx, drive, tokens, opts)` creates and registers the file
system in one step and returns only an error (wrapping
`fs.ErrAlreadyRegistered` if another file system is already registered for the
drive). It is intended for programs that know the drive ID and address files
by URI; `fs.GetFileSystem(uri)` returns the registered file system.

### Options

A `nil` `*Options` uses the defaults:

| Field | Meaning | Zero value |
|---|---|---|
| `HTTPClient` | HTTP client used for all requests (timeouts, proxies, TLS); must not authenticate requests itself (copied without mutating the caller's client, with automatic redirects disabled) | `http.DefaultClient` |
| `GraphURL` | base URL of the Microsoft Graph API for national clouds, e.g., `https://graph.microsoft.us/v1.0` (US Government L4) or `https://microsoftgraph.chinacloudapi.cn/v1.0` (China) | `DefaultGraphURL` (`https://graph.microsoft.com/v1.0`) |

### Access tokens

`New` takes an `oauth2.TokenSource` (wrapping it with
`oauth2.ReuseTokenSource` to reuse tokens until expiry) and attaches the
bearer token only to Microsoft Graph API requests. The URLs Graph returns for
downloads, upload sessions, and copy monitors are pre-authenticated and live
on other hosts—they must never receive the bearer token, and upload-session
endpoints reject requests that include one. Always pass a plain client in
`Options.HTTPClient`, never an authenticating client such as
`oauth2.Config.Client`.

- **Server apps** use client credentials of a Microsoft Entra ID app, as shown
  above. With the `Sites.Selected` application permission, the app can access
  only the SharePoint sites an administrator explicitly grants it.
- **Apps acting for a user** use delegated tokens with `Files.ReadWrite` (or
  `Files.ReadWrite.All` for files shared with the user). Pass the
  `TokenSource` of an `oauth2.Config` with the user's refresh token so access
  tokens refresh automatically:

  ```go
  conf := &oauth2.Config{
  	ClientID: clientID,
  	Endpoint: oauth2.Endpoint{
  		AuthURL:  "https://login.microsoftonline.com/common/oauth2/v2.0/authorize",
  		TokenURL: "https://login.microsoftonline.com/common/oauth2/v2.0/token",
  	},
  	Scopes: []string{"Files.ReadWrite", "offline_access"},
  }
  driveFS, err := onedrivefs.New(ctx, "me/drive", conf.TokenSource(ctx, token), nil)
  if err != nil {
  	return err
  }
  defer driveFS.Close()
  ```

- **Azure Identity (`azidentity`)** callers can wrap an `azcore.TokenCredential`
  in a `TokenSource` that calls `GetToken` with the scope
  `https://graph.microsoft.com/.default`.

## How OneDrive concepts map to the file system

- **Native operations.** `WriteAll`, `Touch`, `RemoveAll`, `CopyFile`, `Move`,
  and `ValidateName` are implemented natively, and writers from `OpenWriter`
  implement `fs.WriteAborter`. Everything else—including `OpenReadSeeker` and
  `OpenReadWriter`, which buffer in memory—uses the generic emulation in the
  `fs` package.
- **Case insensitivity.** OneDrive and SharePoint paths are case-insensitive:
  `/Docs/a.txt` and `/docs/A.TXT` refer to the same file. `FileInfo` values
  report names in the casing returned by the server (typically the creation
  casing). `Move` supports case-only renames; `CopyFile` onto the same path
  in different casing is a no-op.
- **Names.** `ValidateName` rejects names that OneDrive and SharePoint do not
  allow before a copy or move writes anything:
  - invalid UTF-8 (whose bytes JSON encoding would replace),
  - ASCII control characters (`0x00`–`0x1F`, `0x7F`) or any of `" * : < > ? \ |`,
  - leading or trailing spaces, or a trailing dot,
  - reserved names: `.lock`, `desktop.ini`, names starting with `~$`, names
    containing `_vti_`, and Windows device names (`CON`, `PRN`, `AUX`, `NUL`,
    `COM0`–`COM9`, `LPT0`–`LPT9`) in any case, with or without an extension
    (such as `nul.txt`) or spaces before the dot.

  `forms` is reserved only in a SharePoint library's root folder and is not
  checked by `ValidateName`. Existing files can still be read regardless of
  name.
- **Backslashes.** OneDrive takes a backslash for a path separator, so a
  path containing `\` is rejected with an error wrapping `os.ErrInvalid`
  instead of addressing another file. OneDrive names can't contain
  backslashes, so no existing file is out of reach. A path with invalid
  UTF-8 is rejected the same way, because the JSON request bodies would
  replace it with U+FFFD and create an item under another name.
- **Folders.** Uploads (`WriteAll`, `OpenWriter`) and `Touch` (when creating a
  missing file) create missing parent folders automatically; `MakeDir` does
  not and returns `fs.ErrDoesNotExist` if the parent is missing. A OneNote
  notebook (`package` facet) is exposed as a directory. A shortcut to an item
  shared from another drive has neither `IsRegular` nor `IsDir` set.
- **Uploads.** Files up to 4 MiB upload in a single request; larger files use
  an upload session in 10 MiB fragments. Because an upload session requires
  the total file size before the first fragment, a writer from `OpenWriter`
  (also used when copying from other file systems) buffers up to 4 MiB in
  memory and spools larger files to a temporary file in `os.TempDir()`, which
  `Close` uploads and removes. `WriteAll` knows the size upfront and uploads
  directly. Writers implement `fs.WriteAborter`: `Abort` discards buffered
  data and removes any temporary file, a failed upload cancels its session,
  and the target file remains unchanged.
- **Move and copy.** Both run server-side; `CopyFile` polls the copy monitor
  until completion. Because Graph refuses to move or copy onto an existing
  name, an existing destination file is deleted first—pinned to its checked
  ETag (`If-Match`) so a folder, a concurrently modified file, or an alias of
  the source (such as a Unicode normalization variant) is never deleted.
  Replaced files remain restorable in the drive's recycle bin.
  - Moving onto an existing folder wraps `os.ErrExist`; copying onto an
    existing folder returns `fs.ErrIsDirectory`.
  - Moving a folder onto a file returns `fs.ErrIsNotDirectory`; moving a
    folder into itself wraps `os.ErrInvalid`.
  - A missing destination parent folder returns `fs.ErrDoesNotExist` (wrapping
    `os.ErrNotExist`).
- **Remove.** `Remove` and `RemoveAll` reject the root directory `/` with an
  error wrapping `os.ErrInvalid`. Because Graph deletes folders recursively,
  `Remove` checks the item type and child count first, returning
  `fs.ErrDirectoryNotEmpty` for non-empty folders and for OneNote notebooks
  (which have no child count). Deletes are pinned to the checked ETag
  (`If-Match`), though content added to an empty folder between the check and
  deletion is deleted with it if the server does not update the folder's ETag.
  `RemoveAll` deletes a file or folder tree in one request and ignores missing
  paths. Deleted items go to the drive's recycle bin.
- **Touch.** Creates an empty file if missing (without truncating a file
  created concurrently), or updates `fileSystemInfo.lastModifiedDateTime` on
  an existing file or folder, which `FileInfo.Modified` reports.
- **Retries.** Requests answered with HTTP 429 or 503 are retried up to
  four times after the `Retry-After` header delay or exponential backoff
  (starting at 1 second, capped at 1 minute), respecting context cancellation.
  GET requests (reads, listings, downloads and copy monitors) are also retried
  after a transport error such as a connection reset; requests that change
  the drive are not, because they may have been carried out.
- **Errors.** Missing paths wrap `os.ErrNotExist`, reading or writing a folder
  returns `fs.ErrIsDirectory`, listing a file or writing below one returns
  `fs.ErrIsNotDirectory`, `MakeDir` on an existing path wraps `os.ErrExist`,
  and HTTP 403 joins `fs.ErrPermission` (wrapping `os.ErrPermission`) with the
  `*onedrivefs.APIError` containing Graph's reason. Other error responses
  return `*onedrivefs.APIError` with the HTTP status code and Graph error code
  (such as 401 for an expired token or 429 after retries are exhausted) and
  are never mistaken for missing files. Errors never contain access tokens or
  pre-authenticated URLs (pre-authenticated URLs are redacted to
  `scheme://host/...`). After `Close`, every method returns
  `fs.ErrFileSystemClosed`.
- **Permissions.** Reported permissions are the constants
  `onedrivefs.DefaultPermissions` and `onedrivefs.DefaultDirPermissions`.
- **No metadata cache.** Every `Stat` and listing queries the server.

## Testing

Unit tests run offline without any configuration: `TestConformance` runs the
go-fs conformance suite against an in-memory fake of the Microsoft Graph drive
API (`fakegraph_test.go`) that models case-insensitive paths, conflicts,
pagination, upload sessions, ETags, asynchronous copies, and pre-authenticated
URLs that reject bearer tokens. `TestConformanceOnline` runs the suite against
a real drive and skips unless `ONEDRIVE_ACCESS_TOKEN` is set, so
`go test ./...` stays green without credentials:

```bash
go test ./...
```

Running the live test is a manual step. **Never commit a token**: export it in
the shell running the tests rather than writing it into a file inside the
repository.

### 1. Get an access token

The quickest way is [Graph Explorer](https://developer.microsoft.com/graph/graph-explorer):
sign in with a test account, consent to `Files.ReadWrite`, and copy the access
token from the *Access token* tab. It is valid for about an hour.

### 2. Set the environment variables

| Variable | Required | Default | Meaning |
|---|---|---|---|
| `ONEDRIVE_ACCESS_TOKEN` | yes | — | access token from step 1 (live test skips without it) |
| `ONEDRIVE_DRIVE` | no | `me/drive` | `drive` argument passed to `New` |
| `ONEDRIVE_TEST_DIR` | no | `/go-fs-test` | directory the conformance suite operates in (created if needed) |

> [!WARNING]
> The conformance suite creates, overwrites, and deletes files below
> `ONEDRIVE_TEST_DIR` and removes everything inside that directory when done.
> Point it only at a dedicated test directory in a drive without real data.
> The suite expects the directory to be empty: after an interrupted run,
> empty it before the next one, or the listing checks fail on the leftovers.

### 3. Run the tests

```bash
cd onedrivefs
 export ONEDRIVE_ACCESS_TOKEN='eyJ0eXAi...'
go test -v -run 'TestConformanceOnline$' ./...
```

The leading space before `export` keeps the token out of shell history when
history ignoring is enabled (`HISTCONTROL=ignorespace` in bash,
`setopt HIST_IGNORE_SPACE` in zsh; neither is on by default).

## See also

- [How to connect a remote backend](../docs/howto-connect-a-remote-backend.md)
- [FileSystem interfaces reference](../docs/reference-filesystem-interfaces.md)
- [Errors reference](../docs/reference-errors.md)

## License

Part of the [go-fs](https://github.com/ungerik/go-fs) project.
