# SMB File System

> [!IMPORTANT]
> **New import path: `unger.software/go-fs/smbfs`** since v1.0.0.
> Versions up to v1.0.0-rc.8 are `github.com/ungerik/go-fs/smbfs`. The code stays in this GitHub repository;
> replace the old path in your imports and `go.mod`.

A [go-fs](https://github.com/ungerik/go-fs) file system for SMB2/3 shares—Windows
shares, Samba servers, and NAS devices—built on the pure-Go
[github.com/cloudsoda/go-smb2](https://github.com/cloudsoda/go-smb2) (the
maintained fork of `hirochachacha/go-smb2`), so it needs no OS mount and works
on every platform.

## Installation

Get the backend together with the go-fs core module, at the same version:

```bash
go get unger.software/go-fs unger.software/go-fs/smbfs
```

## Usage

```go
import (
	"context"

	"unger.software/go-fs"
	"unger.software/go-fs/smbfs"
)

func main() {
	ctx := context.Background()

	free, err := smbfs.EnsureRegistered(
		ctx,
		"smb://alice@nas.local/documents", // [smb://][user[:password]@]host[:port]/share
		&smbfs.Options{Password: "secret", Domain: "WORKGROUP"},
	)
	if err != nil {
		panic(err)
	}
	defer free()

	// Use it like any other go-fs file system
	file := fs.File("smb://alice@nas.local/documents/notes.txt")

	if err := file.WriteAllString(ctx, "Hello, SMB!"); err != nil {
		panic(err)
	}
	content, err := file.ReadAllString(ctx)
	if err != nil {
		panic(err)
	}
	files, err := file.Dir().ListDirMax(ctx, -1, "*.pdf")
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

The default port is 445. File URIs have the form
`smb://user@host:port/share/path`; port 445 is omitted from the canonical
prefix, and `smb://user@host:445/share/path` is accepted as an alias. URIs,
`FileInfo.File`, error messages, and `String()` never contain the password.
`ID()` is the prefix without the `smb://` scheme.

A `/`, `?`, or `#` in the username or password of an address must be
percent-encoded (`%2F`, `%3F`, `%23`), and so must an `@` in the share name
(`%40`): an address with an `@` after the host is rejected, because that `@`
could terminate a password containing an unencoded `/`.

### Options

A `nil` `*Options` uses the zero values:

| Field | Meaning | Zero value |
|---|---|---|
| `Username` | NTLMv2 login username (overrides username in the address) | taken from address (anonymous if empty) |
| `Password` | NTLMv2 login password (overrides password in the address; also pairs with an address username) | taken from address |
| `Domain` | optional NTLM domain | empty |
| `Workstation` | optional NTLM workstation name | empty |
| `Timeout` | limits TCP connect, SMB negotiation, authentication, and share mount | `30 s` (zero or negative) |
| `DialContext` | custom TCP dialer (for example through a proxy) | `net.Dialer` |

### Authentication

`Options.Username` and `Options.Password` authenticate via NTLMv2 and override
credentials in the address; `Options.Password` also pairs with a username in
the address, as in the example above. `Options.Domain` and
`Options.Workstation` set optional NTLM parameters.

Without a username and password, the session is anonymous (an NTLM null
session) and URIs take the form `smb://host/share/path`. Servers allow this
only on shares with guest access; Samba maps it to its guest account, whereas
some other servers require the username `Guest` instead.

```go
&smbfs.Options{
	Username:    "alice",
	Password:    "secret",
	Domain:      "CORP",
	Timeout:     10 * time.Second, // TCP connect, negotiation, authentication, and mount
	DialContext: proxyDialer.DialContext,
}
```

### Connections, reconnects, and cancellation

A file system maintains one SMB session shared concurrently across operations.
If the connection drops (for example, after a Windows server's ~15-minute idle
timeout), the next operation dials a fresh session before sending its request.
An operation interrupted mid-request is retried once on a new session unless
the request mutates the share: once `Remove`, `MakeDir`, `CreateSymbolicLink`,
or the rename step of `Move` has been sent, the connection error is returned
("may have been executed") instead of risking duplicate execution. Concurrent
callers waiting on a reconnect share its outcome, including a `Timeout`
failure. Open file handles belong to their session and fail after a reconnect.

Operations taking a `context.Context` abort when the context is canceled.
`Close` unregisters the file system, aborts active operations, reconnects, and
in-flight requests on open handles, after which every method returns
`fs.ErrFileSystemClosed`.

## How SMB concepts map to the file system

- **Paths.** Paths sit below the share with `/` as separator; the share itself
  is the root directory.
  - Backslashes in paths or symbolic link targets wrap `os.ErrInvalid` because
    SMB servers treat `\` as a path separator and resolve `..`, which could
    otherwise escape a directory (`..\x`).
  - `fs.ValidateNameFileSystem` rejects invalid UTF-8, control characters,
    SMB-disallowed characters (`\ " * : < > ? |`), trailing dots or spaces,
    and Windows reserved device names (such as `CON` or `nul.txt`), so copies
    or moves into SMB fail before writing anything. Existing entries with any
    name can still be read, copied, or moved within the share.
- **Native operations.** Real directories and random-access handles back
  native `ReadAll`, `WriteAll`, `OpenAppendWriter`, `OpenReadWriter`,
  `Truncate`, `Touch`, `MakeAllDirs`, `RemoveAll`, `Move`, `SetPermissions`,
  symbolic links, and seeking reads; everything else uses generic `fs`
  emulation. File handles behave like `os.File` (`ReadAt` returns `io.EOF` at
  EOF; `Seek` to a negative offset fails). After `Close` of the file system,
  handle read/write methods and end-relative `Seek` wrap
  `fs.ErrFileSystemClosed` (including via `io.Copy` and `io.WriteString`), and
  handle `Close` returns `nil`.
- **Move.** Because SMB rename overwrites any existing target, `Move` checks
  the destination first: an existing directory wraps `os.ErrExist`, an
  existing file is replaced, a directory cannot replace a file
  (`fs.ErrIsNotDirectory`), and a directory cannot move into itself
  (`os.ErrInvalid`). Symbolic links are moved as links; moving a link onto its
  target wraps `os.ErrInvalid` ("are the same file", like `mv`), including
  another hard link because SMB does not report link counts here. Servers that
  follow links themselves (such as Samba without SMB3 POSIX extensions) expose
  links as their targets and decide rename behavior server-side.
- **Symbolic links.** `CreateSymbolicLink` stores targets as given and
  `ReadSymbolicLink` returns them verbatim. Relative targets that SMB or
  `go-smb2` would reinterpret as absolute paths—drive-prefixed paths like
  `C:x` or `C:/x` (even after `./`), paths like `.//x` (cleaned to `\x`), and
  `.` or `./`—return an error wrapping `os.ErrInvalid`. Most servers reject
  symbolic links over SMB (Samba without Unix extensions, Windows without
  symlink privileges), returning `fs.ErrUnsupported`.
- **Permissions.** SMB stores a read-only attribute rather than Unix mode
  bits, so only the user write bit round-trips through `SetPermissions`.
- **Errors.** Missing files wrap `os.ErrNotExist`, `MakeDir` on an existing
  path wraps `os.ErrExist`, access denied wraps `os.ErrPermission`, reading or
  writing a directory returns `fs.ErrIsDirectory`, removing a non-empty
  directory returns `fs.ErrDirectoryNotEmpty`, `Remove` and `RemoveAll` of the
  root directory wrap `os.ErrInvalid`, and after `Close` every method returns
  `fs.ErrFileSystemClosed` (including `Remove` and `RemoveAll` of the root
  directory).

## Testing

The tests run the go-fs conformance suite and reconnect tests against a Samba
server in a Docker container (`dperson/samba`) configured with both a
user-authenticated share and a guest share on tmpfs (along with `smbd` session
databases, avoiding full-disk failures). These tests are skipped when Docker
is unavailable (`docker` is missing or `docker info` fails). When Docker is
available but the container cannot be started, the test run fails instead of
skipping, except on Windows, where Docker typically cannot run the Linux image
and the tests are skipped. All other tests run offline.

```bash
go test ./...
```

## See also

- [How to connect a remote backend](../docs/howto-connect-a-remote-backend.md)
- [FileSystem interfaces reference](../docs/reference-filesystem-interfaces.md)
- [Errors reference](../docs/reference-errors.md)

## License

Part of the [go-fs](https://github.com/ungerik/go-fs) project.
