# FTP File System

> [!IMPORTANT]
> **New import path: `unger.software/go-fs/ftpfs`** since v1.0.0.
> Versions up to v1.0.0-rc.8 are `github.com/ungerik/go-fs/ftpfs`. The code stays in this GitHub repository;
> replace the old path in your imports and `go.mod`.

A [go-fs](https://github.com/ungerik/go-fs) file system for FTP and FTPS
servers, built on [github.com/jlaffaye/ftp](https://github.com/jlaffaye/ftp).

## Installation

Get the backend together with the go-fs core module, at the same version:

```bash
go get unger.software/go-fs unger.software/go-fs/ftpfs
```

## Usage

```go
import (
	"context"

	"unger.software/go-fs"
	"unger.software/go-fs/ftpfs"
)

func main() {
	ctx := context.Background()

	free, err := ftpfs.EnsureRegistered(
		ctx,
		"ftps://user@example.com",          // [ftp[s]://][user[:password]@]host[:port]
		&ftpfs.Options{Password: "secret"}, // nil uses the defaults
	)
	if err != nil {
		panic(err)
	}
	defer free()

	// Use it like any other go-fs file system
	file := fs.File("ftps://user@example.com/pub/notes.txt")

	if err := file.WriteAllString(ctx, "Hello, FTP!"); err != nil {
		panic(err)
	}
	content, err := file.ReadAllString(ctx)
	if err != nil {
		panic(err)
	}
	files, err := file.Dir().ListDirMax(ctx, -1, "*.txt")
	if err != nil {
		panic(err)
	}
	_, _ = content, files
}
```

- `Dial(ctx, address, opts)` returns a file system without registering it.
- `DialAndRegister(ctx, address, opts)` registers it so `fs.File` values with
  its prefix work, and returns only an error (`fs.ErrAlreadyRegistered` if the
  prefix is taken).
- `EnsureRegistered(ctx, address, opts)` shares one file system per URI prefix
  between callers with reference counting and returns a `free` function
  instead of requiring `Close`.

File URIs have the form `ftp://user@host:port/path` or
`ftps://user@host:port/path`. The default port `21` is omitted from the prefix
and both `ftp://user@host:21/path` and `ftps://user@host:21/path` are accepted
as aliases for explicit TLS / plain FTP (implicit TLS on port `990` keeps
`:990` in the prefix). `ID()` is the URI prefix of the connection (for example
`ftp://user@host`). URIs, `FileInfo.File`, error messages, and `String()`
never contain the password. There is no file system for the bare `ftp://` and
`ftps://` prefixes, so a URI with a password like `ftp://user:secret@host/path`
does not resolve: dial `ftp://user:secret@host` and address files without the
password.

A `/`, `?`, or `#` in the username or password of an address must be
percent-encoded (`%2F`, `%3F`, `%23`). A path in the address is ignored, but
an `@` in it must be percent-encoded too (`%40`): an address with an `@` after
the host is rejected, because that `@` could terminate a password containing
an unencoded `/`.

### Options

A `nil` `*Options` uses the zero values:

| Field | Meaning | Zero value |
|---|---|---|
| `Username`, `Password` | FTP login credentials; override user info in the address | taken from address (or anonymous login if empty) |
| `Credentials` | `CredentialsCallback` returning username and password on dial, reconnect, `OpenReader`, and `LIST` connections | not used |
| `TLSConfig` | TLS config for `ftps://`; fills in `ServerName` and a `ClientSessionCache` if missing | default config (TLS 1.2+, verifies dialed host) |
| `InsecureSkipVerify` | disables server certificate verification, even with a custom `TLSConfig` | `false` |
| `Timeout` | limits TCP connect, TLS handshake, greeting, login, and data-connection TCP connect | `30 s` |
| `DialContext` | custom dialer for control and data connections (for example through a proxy) | `net.Dialer` |
| `DisableEPSV` | skips EPSV (RFC 2428) and uses PASV immediately | `false` (tries EPSV, falls back to PASV) |
| `AllowBackslashInNames` | allows `\` in paths and symlink targets (for Unix servers that store `\` in names) | `\` returns an error wrapping `os.ErrInvalid` |
| `DebugOut` | receives the FTP protocol log (with the `PASS` argument masked as `****`) | no logging |

### Credentials

`Options.Username` and `Options.Password` override the user info of the
address. `Options.Credentials` is a `CredentialsCallback` invoked instead on
every `Dial`, `DialAndRegister`, and `EnsureRegistered` call, on every
reconnect, on the dedicated connection of every `OpenReader`, and on auxiliary
`LIST` connections used by `Remove`/`RemoveAll`. Keep it cheap or cached, and
return the same user every time so relative paths resolve against the same
login directory. `ftpfs.Password` and `ftpfs.UsernameAndPassword` provide
simple constant callbacks.

Without a username, login is anonymous per RFC 1738: username `anonymous` with
`Options.Password` (customarily an email address) or `anonymous`, and the URI
prefix omits the user (`ftp://example.com`).

Paths and credentials containing CR, LF, or NUL characters are rejected with
an error wrapping `os.ErrInvalid` to prevent FTP command injection.

### TLS

`ftp://` uses plain FTP. `ftps://` uses explicit TLS (`AUTH TLS`) on port 21
by default and implicit TLS when the port is 990. The server certificate is
verified for the dialed host unless `Options.InsecureSkipVerify` is set. Data
connections resume the TLS session of the control connection, as required by
servers like `vsftpd` (`require_ssl_reuse`) and FileZilla Server; a
`ClientSessionCache` is added automatically if `TLSConfig` does not set one.

```go
ftpFS, err := ftpfs.Dial(ctx, "ftps://user@example.com", &ftpfs.Options{
	Password:    "secret",
	TLSConfig:   &tls.Config{MinVersion: tls.VersionTLS13},
	Timeout:     10 * time.Second, // dial, TLS handshake, greeting, and login
	DialContext: proxyDialer.DialContext,
	DebugOut:    os.Stderr, // FTP protocol log; password is masked as ****
})
if err != nil {
	return err
}
defer ftpFS.Close()
```

### Data connections

Data connections try EPSV (RFC 2428) first and fall back to PASV if the server
rejects it; set `Options.DisableEPSV` to use PASV directly. In both modes,
data connections always connect to the control connection's host with the port
from the server's reply, ignoring any IP address returned in a PASV response.

### Connections, retries, and cancellation

A dialed file system maintains one control connection shared sequentially
across operations. If it drops, the next operation reconnects. An operation
interrupted by a broken connection is retried once on a new connection only if
no server state was mutated yet: once `APPE`, `DELE`, `MKD`, `RMD`, or `RNTO`
has been sent, the connection error is returned ("may have been executed")
rather than risking duplicate execution. `RemoveAll` is retried because
repeating it is safe. Before mutating commands, an idle connection is probed
with `NOOP` so dead connections are replaced first.

`OpenReader` dials a dedicated connection so streaming reads never block other
operations. `Remove` and `RemoveAll` may also dial a short-lived second
connection for `LIST` on MLST-capable servers (see
[Symbolic links](#symbolic-links)).

Operations taking a `context.Context` abort when the context is canceled.
`Close` unregisters the file system, aborts active operations, reconnects, and
open readers, after which every method returns `fs.ErrFileSystemClosed`.

## How FTP concepts map to the file system

- **Paths.** Server paths use `/` as separator. Listings are parsed by
  `github.com/jlaffaye/ftp`, so reported sizes and modification times reflect
  what the server sends.
  - Backslashes return an error wrapping `os.ErrInvalid` unless
    `Options.AllowBackslashInNames` is set, preventing traversal (`..\x`) on
    Windows FTP servers (IIS, FileZilla Server). Enable it only for Unix
    servers that store literal backslashes in filenames.
  - CR, LF, and NUL bytes wrap `os.ErrInvalid`.
  - `fs.ValidateNameFileSystem` enforces these rules plus valid UTF-8 (matching
    RFC 2640 UTF8 mode), so copies or moves into FTP fail before writing
    anything.
- **Native operations.** `ReadAll`, `WriteAll`, `Append`, `OpenAppendWriter`,
  `OpenReadWriter`, `Touch`, `RemoveAll`, `ListDirRecursive`, and `Move` are
  native; everything else uses the generic emulation of the `fs` package.
  Writers buffer in memory and send a single `STOR` or `APPE` on `Close`; they
  implement `fs.WriteAborter`.
- **Move.** Because servers differ on overwriting during `RNTO`, `Move` checks
  the destination first: an existing directory wraps `os.ErrExist`, an
  existing file is replaced, a directory cannot replace a file
  (`fs.ErrIsNotDirectory`), and a directory cannot move into itself
  (`os.ErrInvalid`). If the server refuses to rename over an existing file,
  the target is moved aside to a temporary `.gofs-replaced-*` name in the same
  directory and deleted only after the rename succeeds (or restored on
  failure; any error leaving it at the temporary name includes that name).
- **Permissions.** FTP has no portable permission model; reported permissions
  are `ftpfs.DefaultPermissions` and `ftpfs.DefaultDirPermissions`, and
  `SetPermissions` is not supported.
- **Errors.** Missing files wrap `os.ErrNotExist`, reading or writing a
  directory returns `fs.ErrIsDirectory`, `MakeDir` on an existing path wraps
  `os.ErrExist`, removing a non-empty directory returns
  `fs.ErrDirectoryNotEmpty`, `Remove` and `RemoveAll` of the root directory
  wrap `os.ErrInvalid`, and after `Close` every method returns
  `fs.ErrFileSystemClosed`.

### Symbolic links

FTP has no command to create symbolic links, so `ftpfs` does not implement
`fs.SymbolicLinkFileSystem`: `fs.CopyRecursive` copies a link to a file as a
regular file and fails with an error wrapping `errors.ErrUnsupported` for a
link to a directory before writing anything.

How existing links on the server behave depends on whether the server supports
MLST/MLSD:

- **Servers without MLST (`LIST` servers):**
  - `Stat` follows links like `os.Stat` by resolving the listed target
    relative to the link's directory (with `IsSymlink` set); dangling links
    wrap `os.ErrNotExist`.
  - `ListDir` and `ListDirRecursive` describe links themselves (`IsSymlink`
    set, neither `IsDir` nor `IsRegular`), following only a link passed as the
    listed directory itself. `Remove`, `RemoveAll`, and `Move` act on the link
    itself.
  - Because `LIST` lines split on the first ` -> `, link names containing
    ` -> ` cannot be parsed unambiguously.
  - For paths containing glob characters (`*`, `?`, `[`, `{`, `~`, `\`) or
    relative paths starting with `-`, `ftpfs` uses `CWD` followed by `LIST`
    without arguments to avoid server-side glob expansion (e.g., wu-ftpd and
    ProFTPD with `UseGlobbing`).
- **Servers with MLST support:**
  - MLST reports a link using its target's facts (or as a file), so
    `ListDirRecursive` descends into links to directories, `Remove` of a link
    to a directory fails like a directory, and `Move` onto one wraps
    `os.ErrExist`. Dangling links appear missing to `Stat`, but `Remove`,
    `RemoveAll`, and `Move` still remove or rename them.
  - `RemoveAll` avoids deleting through a link to a directory by attempting
    `DELE` first and, if that fails, verifying via `LIST` on a second
    connection that the entry is an actual directory (and that no `LIST` lines
    were dropped or duplicated) before recursing.
  - Servers that also report directory links or junctions as regular
    directories in `LIST` (Windows IIS, FileZilla Server, or ProFTPD with
    `ShowSymlinks off`) cannot be distinguished from real directories, so
    `RemoveAll` deletes the target files through such links.
- **Hidden dotfiles (`vsftpd`).** Servers that omit dotfiles from `LIST`—such
  as `vsftpd` with its default `force_dot_files=NO`—hide them from `ftpfs` as
  well: `Stat` reports them missing, listings and copies skip them, and
  `RemoveAll` on their parent directory can fail or miss hidden links. Set
  `force_dot_files=YES` on such servers.

## Testing

The tests—including the go-fs conformance suite over plain FTP, FTPS with TLS
session reuse, servers without MLST, and servers listing `.` and `..`—run
against an in-process FTP server with failure hooks, requiring neither Docker
nor network access.

Tests against public internet FTP servers only run with
`GOFS_ONLINE_TESTS=1`:

```bash
go test ./...
```

## See also

- [How to connect a remote backend](../docs/howto-connect-a-remote-backend.md)
- [FileSystem interfaces reference](../docs/reference-filesystem-interfaces.md)
- [Errors reference](../docs/reference-errors.md)

## License

Part of the [go-fs](https://github.com/ungerik/go-fs) project.
