# WebDAV File System

> [!IMPORTANT]
> **New import path: `unger.software/go-fs/webdavfs`** since v1.0.0.
> Versions up to v1.0.0-rc.8 are `github.com/ungerik/go-fs/webdavfs`. The code stays in this GitHub repository;
> replace the old path in your imports and `go.mod`.

A [go-fs](https://github.com/ungerik/go-fs) file system for WebDAV servers:
Nextcloud, ownCloud, Apache `mod_dav`, nginx, SharePoint, or the
`golang.org/x/net/webdav` handler.

The client uses only the Go standard library (outside tests), so one module
covers every server.

## Installation

Install the backend together with the go-fs core module at the same version:

```bash
go get unger.software/go-fs unger.software/go-fs/webdavfs
```

## Usage

```go
package main

import (
    "context"
    "fmt"
    "log"

    "unger.software/go-fs"
    "unger.software/go-fs/webdavfs"
)

func main() {
    ctx := context.Background()

    davFS, err := webdavfs.New(
        ctx,
        "https://cloud.example.com/remote.php/dav/files/alice",
        &webdavfs.Options{Username: "alice", Password: "app-password"},
    )
    if err != nil {
        log.Fatal(err)
    }
    defer davFS.Close() // also unregisters it

    // Register it so that fs.File values with its prefix work
    if err := fs.Register(davFS); err != nil {
        log.Fatal(err)
    }

    // Use it like any other go-fs file system
    file := davFS.RootDir().Join("Documents", "notes.txt")

    if err := file.WriteAllString(ctx, "Hello, WebDAV!"); err != nil {
        log.Fatal(err)
    }
    content, err := file.ReadAllString(ctx)
    if err != nil {
        log.Fatal(err)
    }
    files, err := file.Dir().ListDirMax(ctx, -1, "*.txt")
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(content, files)
}
```

`New` verifies the server and credentials with a `PROPFIND` request and returns
a file system without registering it. `NewAndRegister` registers it and returns
only an error, for callers that work with file URIs; `fs.GetFileSystem(uri)`
returns the registered file system.

File URIs have the form `webdav://<user>@<host><base path>/<path>`, so the
example above is reachable as
`webdav://alice@cloud.example.com/remote.php/dav/files/alice/Documents/notes.txt`.
The username is part of the prefix because endpoints like Nextcloud's
`/remote.php/webdav` show every user their own files under the same URL,
allowing the same server to be registered once per user. Without a username,
the form is `webdav://<host><base path>/<path>`. The password never appears in
the prefix, in `String()`, or in error messages. `davFS.ID()` is the prefix
without the scheme.

### Options

A `nil` `*webdavfs.Options` uses the defaults.

| Field | Type | Description |
| ----- | ---- | ----------- |
| `Username` | `string` | Username for HTTP basic auth (overrides the base URL username; also included in the URI prefix). |
| `Password` | `string` | Password for HTTP basic auth. Used only when `Username` is non-empty; ignored otherwise. |
| `Header` | `http.Header` | Extra headers added to every request (for example, bearer tokens). |
| `Client` | `*http.Client` | Custom HTTP client for all requests (`nil` uses `http.DefaultClient`). Copied with a custom `CheckRedirect`. |
| `AllowBackslashInNames` | `bool` | Allows `\` in file names instead of returning `os.ErrInvalid`. Enable only for servers that store backslashes literally (such as Unix servers). |

### Authentication

- `Options.Username` and `Options.Password` override any credentials embedded in
  `baseURL` and are only applied together:
  - Setting `Options.Username` with an empty `Options.Password` clears any
    password embedded in `baseURL`.
  - Setting `Options.Password` without `Options.Username` is ignored.
- An `Authorization` header in `Options.Header` takes precedence over basic
  auth: the username and password are not sent, and any username is used only
  as part of the URI prefix.
- `Options.Client` is copied with its own `CheckRedirect` (see
  [Redirects](#how-webdav-concepts-map-to-the-file-system)).

```go
&webdavfs.Options{
    Header: http.Header{"Authorization": {"Bearer " + token}},
    Client: &http.Client{Timeout: 30 * time.Second},
}
```

### Base URL encoding

When embedding credentials or special characters in `baseURL`, percent-encode
reserved characters so `url.Parse` cannot misinterpret the URL:

- **Username or password with `/`, `?`, or `#`:** percent-encode them as `%2F`,
  `%3F`, or `%23`.
- **Path with `@` when the URL has a port and no user info:** percent-encode
  the `@` as `%40` (for example,
  `https://cloud.example.com:8443/remote.php/dav/files/alice%40example.com`).
  Otherwise `New` rejects the URL, because `url.Parse` would misread a numeric
  password containing an unencoded `/` (like `alice:1234/5678@host`) as host
  `alice` and port `1234`.
- **Embedded password with an unencoded `@` after the host:** rejected with an
  error wrapping `os.ErrInvalid`, because `url.Parse` would misread a password
  containing `@` followed by `/` (like `https://alice:s3cr@et/Pw@host/dav`) as
  host `et` and path `/Pw@host/dav`. Pass credentials via `Options.Username`
  and `Options.Password` instead.
- **Username only (no password) with `@` in the path:** allowed without
  encoding, as in
  `https://alice@cloud.example.com/remote.php/dav/files/alice@example.com`.

## How WebDAV concepts map to the file system

- **Paths.** File system paths map directly to URL paths below `baseURL`. Paths
  containing a backslash return an error wrapping `os.ErrInvalid` unless
  `Options.AllowBackslashInNames` is set: for the `/` separator, a backslash is
  part of a name, but Windows servers (such as IIS) treat it as a separator and
  resolve `..`, which would let a name like `..\x` escape a `SubFileSystem` or
  `CopyRecursive` target. The file system implements `fs.ValidateNameFileSystem`
  with this rule and also rejects names containing a NUL byte or invalid UTF-8,
  so copies and moves fail before writing anything.
- **Methods.** `PROPFIND` backs `Stat` and `ListDir`, `GET` backs reads,
  `PUT` backs writes, `MKCOL` backs `MakeDir`, `DELETE` backs `Remove`, and
  `MOVE` and `COPY` back `Move` and `CopyFile`.
- **Native operations.** `ReadAll`, `WriteAll`, `CopyFile`, `Move`,
  `RemoveAll`, and `ValidateName` are native, and readers seek with `Range`
  requests; everything else uses the generic emulation of the `fs` package.
- **Writers.** `OpenWriter` buffers the file in memory and uploads it with a
  single `PUT` on `Close`. The writer implements `fs.WriteAborter`: `Abort`
  discards the buffered data so a failed copy never replaces a file with partial
  content. Uploads are not streamed because servers store the body of an
  interrupted `PUT` as the file.
- **Move and copy.** `MOVE` and `COPY` are sent with `Overwrite: F` first so
  the server never silently deletes a destination. If the destination exists:
  - An existing file is replaced with a second request using `Overwrite: T`.
  - An existing collection returns an error wrapping `os.ErrExist` for `Move`
    and `fs.ErrIsDirectory` for `CopyFile`.
  - Moving a collection onto a file returns `fs.ErrIsNotDirectory`.
  - Moving a collection into itself returns an error wrapping `os.ErrInvalid`
    without sending a request.
- **Case-insensitive servers.** An existing destination may be the source
  itself under another name (on a case-insensitive server when paths differ only
  in case, or on a server with name normalization when both are files with the
  same size and modification time). Because `Overwrite: T` would delete the
  source, it is never sent in that case:
  - `Move` moves the source to a temporary `.gofs-rename-*` name in its
    collection first, then onto the destination, and moves it back if that
    fails.
  - `CopyFile` checks whether the destination is the source by moving to a
    temporary name and back, then does nothing if they match.
  - Any error that leaves the source at the temporary name includes that name.
- **Trailing slashes.** Servers differ on trailing slashes for collection URLs:
  nginx answers `DELETE` or `MKCOL` on a collection without one with
  `409 Conflict` and a file URL with one with `404`, while Apache redirects a
  collection URL without one. The file system checks the path type (`PROPFIND`
  depth 0) before deleting, moving, or copying, and sends collection URLs with
  a trailing slash and file URLs without one.
- **Redirects.** Go's HTTP client converts `301`, `302`, or `303` redirects of
  `PROPFIND`, `PUT`, `DELETE`, `MKCOL`, `MOVE`, or `COPY` into `GET`. The file
  system refuses such redirects as well as redirects to the same URL with a
  trailing slash: a `PROPFIND` is retried with the collection URL, a `GET` or
  `PUT` on a collection returns `fs.ErrIsDirectory`, and any other returns a
  `*webdavfs.StatusError`. Redirects that preserve the method are followed,
  except to a different host or port than `baseURL` or from `https` to `http`
  (because Go would leak `Options.Header` to other hosts or basic auth over
  plain HTTP). If `Options.Client` defines a `CheckRedirect`, it decides on
  cross-host or downgrade redirects instead, receiving the request with
  `Authorization` and `Options.Header` stripped so it can re-add them
  explicitly.
- **Permissions.** WebDAV has no permission model. Reported permissions are the
  constants `webdavfs.DefaultPermissions` and `webdavfs.DefaultDirPermissions`.
- **Errors.** `404` and `410` wrap `os.ErrNotExist`; `409` from `PUT`, `MKCOL`,
  `MOVE`, or `COPY` wraps `os.ErrNotExist` for a missing parent collection;
  `405` on `MKCOL` wraps `os.ErrExist`; `401` and `403` wrap
  `os.ErrPermission`. Reading or writing a collection returns
  `fs.ErrIsDirectory`; `Remove` on a non-empty collection returns
  `fs.ErrDirectoryNotEmpty`; `Remove` and `RemoveAll` on the root directory
  return an error wrapping `os.ErrInvalid` without sending a request. A
  `207 Multi-Status` response to `DELETE`, `MOVE`, or `COPY` reports failed
  members, and every other error status becomes a `*webdavfs.StatusError` with
  the method, file, and status. After `Close`, every method returns
  `fs.ErrFileSystemClosed`.

## Testing

The tests run the go-fs conformance suite against an in-process
`golang.org/x/net/webdav` handler served by `httptest` — once as-is and once
each with nginx and Apache trailing-slash and redirect rules added — so they
require neither Docker nor network access.

```bash
go test ./...
```

## See also

- [How to connect a remote backend](../docs/howto-connect-a-remote-backend.md)
- [File system interfaces reference](../docs/reference-filesystem-interfaces.md)
- [Errors reference](../docs/reference-errors.md)

## License

Part of the [go-fs](https://github.com/ungerik/go-fs) project, licensed under the MIT License.
