# SFTP File System

> [!IMPORTANT]
> **New import path: `unger.software/go-fs/sftpfs`** since v1.0.0.
> Versions up to v1.0.0-rc.8 are `github.com/ungerik/go-fs/sftpfs`. The code stays in this GitHub repository;
> replace the old path in your imports and `go.mod`.

A [go-fs](https://github.com/ungerik/go-fs) file system for SFTP servers,
built on [github.com/pkg/sftp](https://github.com/pkg/sftp) and
`golang.org/x/crypto/ssh`.

## Installation

Get the backend together with the go-fs core module, at the same version:

```bash
go get unger.software/go-fs unger.software/go-fs/sftpfs
```

## Usage

```go
import (
	"context"
	"os"
	"path/filepath"

	"golang.org/x/crypto/ssh/knownhosts"

	"unger.software/go-fs"
	"unger.software/go-fs/sftpfs"
)

func main() {
	ctx := context.Background()

	// knownhosts.New returns the callback and an error, and does not expand "~"
	home, err := os.UserHomeDir()
	if err != nil {
		panic(err)
	}
	hostKeyCallback, err := knownhosts.New(filepath.Join(home, ".ssh", "known_hosts"))
	if err != nil {
		panic(err)
	}

	sftpFS, err := sftpfs.Dial(ctx, "sftp://user@example.com", &sftpfs.Options{
		Password:        os.Getenv("SFTP_PASSWORD"),
		HostKeyCallback: hostKeyCallback, // required
	})
	if err != nil {
		panic(err)
	}
	defer sftpFS.Close() // also unregisters it

	// Register it so that fs.File URIs with its prefix resolve to this file system
	if err := fs.Register(sftpFS); err != nil {
		panic(err)
	}

	file := fs.File("sftp://user@example.com/home/user/notes.txt")

	if err := file.WriteAllString(ctx, "Hello, SFTP!"); err != nil {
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
- `DialAndRegister(ctx, address, opts)` registers it and returns only an error
  (close it later with
  `fs.GetFileSystemByPrefixOrNil("sftp://user@example.com").Close()`).
- `EnsureRegistered(ctx, address, opts)` shares one connection per prefix
  between callers with reference counting and returns a `free` function
  instead:

```go
free, err := sftpfs.EnsureRegistered(ctx, "sftp://user@example.com", opts)
if err != nil {
	return err
}
defer free() // the last free closes the connection
```

The address is `host`, `host:port`, or `user@host:port`, with or without the
`sftp://` scheme. IPv6 addresses use brackets (`[::1]`,
`sftp://user@[::1]:2222`). The port defaults to 22. A path in the address is
ignored. A `/`, `?`, or `#` in the username or password must be
percent-encoded (`%2F`, `%3F`, `%23`), and so must an `@` in the path
(`%40`): an address with an `@` after the host is rejected, because that `@`
could terminate a password containing an unencoded `/`.

File URIs have the form `sftp://user@host/path`; `:22` is accepted and
trimmed, while other ports remain part of the prefix. `ID()` is the URI prefix
of the connection (`sftp://user@host`), and `String()` is
`SFTP sftp://user@host`.

### Options

| Field | Meaning | Zero value |
|---|---|---|
| `Username`, `Password` | SSH login; empty values are taken from the address | |
| `Credentials` | `CredentialsCallback` for username and password, called on dial and before every reconnect (rotated secrets); `sftpfs.Password` and `sftpfs.UsernameAndPassword` are built-in helpers | not used |
| `Auth` | `ssh.AuthMethod`s tried before the password: `ssh.PublicKeys`, an SSH agent via `ssh.PublicKeysCallback`, `ssh.KeyboardInteractive` | none |
| `HostKeyCallback` | verifies the server, **required** | dialing fails |
| `HostKeyAlgorithms` | accepted host key algorithms in order of preference, like `ssh.KeyAlgoED25519`; set it if the callback knows only some keys of the server, see [Host keys](#host-keys) | defaults of `x/crypto/ssh` |
| `Logger` | logs dials, retries, lost connections, and reconnects | no logging |
| `ConnectRetries` | retries of a failed connection attempt, so a dial makes up to `1+N` attempts; only network errors and timeouts are retried, not authentication or host key errors | `DefaultConnectRetries` (3), negative: no retries |
| `RetryBackoff` | wait before the first retry, doubled for every further retry | `DefaultRetryBackoff` (100 ms), negative: no wait |
| `Timeout` | limit of every connection attempt: TCP connect, SSH handshake, and start of the SFTP session | `DefaultTimeout` (30 s), negative: none |
| `KeepAlive` | interval of SSH keep-alive requests, at most one outstanding; a connection that leaves `KeepAliveCountMax` (3) intervals in a row without an answer is closed, a slower answer keeps it | `DefaultKeepAlive` (30 s), negative: off |
| `DialContext` | opens the network connection, for example through a proxy | `net.Dialer` |
| `AllowBackslashInNames` | lets paths and link targets contain `\`, for servers on Unix that store it in names, see [Paths](#how-sftp-concepts-map-to-the-file-system) | a `\` is an error wrapping `os.ErrInvalid` |

### Credentials in URIs

A password embedded in an address like `sftp://user:password@host/path` is
used to dial, so such a URI can be passed to `EnsureRegistered`. The
registered prefix never contains the password: files are addressed as
`sftp://user@host/path`, and passwords never appear in errors, logs,
`FileInfo.File`, or `String()`. There is no file system registered for the
bare `sftp://` scheme; dial the host first and address files using its
registered prefix.

For dynamic or rotated credentials, pass a `CredentialsCallback` via
`Options.Credentials` (or use the `sftpfs.Password` and
`sftpfs.UsernameAndPassword` helpers).

### Host keys

`Options.HostKeyCallback` is a standard `ssh.HostKeyCallback` and is required.
Use `knownhosts.New` or `ssh.FixedHostKey` in production;
`sftpfs.AcceptAnyHostKey` skips verification and is intended only for tests.

`x/crypto/ssh` prefers ECDSA and RSA host keys over ED25519. If the callback
only knows the ED25519 key of a server that also offers ECDSA (for example, a
`known_hosts` file with only the ED25519 entry), dialing fails with
`ssh: host key mismatch`
([golang/go#29286](https://github.com/golang/go/issues/29286)). Set
`Options.HostKeyAlgorithms` to the algorithms of the known keys (for example
`[]string{ssh.KeyAlgoED25519}`), or obtain them from the `HostKeyAlgorithms`
method of [github.com/skeema/knownhosts](https://github.com/skeema/knownhosts).

### Connections

A file system maintains one SSH connection with one SFTP session. `Close`
closes the SSH connection, stops any reconnect in progress, and unregisters
the file system; afterward every method returns `fs.ErrFileSystemClosed`.

If the connection drops, the next operation reconnects using the stored
options. Reconnects run without holding a lock, so an unresponsive server
blocks neither `Close` nor operations waiting on canceled contexts. A canceled
or timed-out operation context never drops the connection, nor does any server
status reply (the reply proves the connection is alive). `io.EOF` only drops
the connection if the SFTP session ended or a keep-alive request fails.

An operation that fails because the connection broke mid-request is retried
once on a new connection if repeating it is safe (`Stat`, `Lstat`,
`ReadSymbolicLink`, `OpenReader`, `Truncate`, `SetPermissions`, `MakeAllDirs`,
`RemoveAll`). Non-idempotent mutations (`Remove`, `Move`, `MakeDir`,
`CreateSymbolicLink`, `Touch` of a new file, opening a writer) are only
retried if the connection was lost before the request was sent; otherwise the
connection error is returned even though the server may have executed the
request. `ListDir` and `ListDirRecursive` are never retried after invoking
their callback, and callback errors are returned unchanged.

## How SFTP concepts map to the file system

- **Paths.** SFTP paths are the server's absolute paths with separator `/`.
  - Backslashes in paths or link targets wrap `os.ErrInvalid` unless
    `Options.AllowBackslashInNames` is set, preventing traversal (`..\x`) on
    Windows SFTP servers (such as OpenSSH for Windows). Set it only for Unix
    servers that store literal backslashes in filenames.
  - NUL bytes wrap `os.ErrInvalid`.
  - `fs.ValidateNameFileSystem` enforces these rules plus valid UTF-8, so
    copies or moves into SFTP fail before writing anything.
- **Native operations.** Real directories and random-access file handles back
  native `OpenAppendWriter`, `OpenReadWriter`, `Truncate`, `Touch`,
  `MakeAllDirs`, `RemoveAll`, `ListDirRecursive`, `Move`, `SetPermissions`,
  and symbolic links; everything else uses the generic emulation of the `fs`
  package. Append writers start at the end of the file even on servers that
  write at the client-supplied offset.
- **Move.**
  - An existing destination file is replaced—atomically when the server
    supports `posix-rename@openssh.com` (OpenSSH), where moving a file onto
    another hard link to itself returns `nil` and leaves both names like
    `rename(2)`. Without that extension, the destination is removed before
    renaming (briefly leaving neither file present, and losing the destination
    if the rename fails). If the destination may alias the source (such as a
    case-only rename on a case-insensitive server or a path through a
    directory symlink), the source is first renamed to a temporary name in the
    destination directory, the destination is removed only if it still exists,
    and the source is restored if a later step fails.
  - Moving onto an existing directory wraps `os.ErrExist`, moving a directory
    onto a file returns `fs.ErrIsNotDirectory`, and moving a directory into
    itself wraps `os.ErrInvalid`. Symbolic links are moved as links; moving a
    link onto its target wraps `os.ErrInvalid` ("are the same file", like
    `mv`). Because SFTP does not report inode numbers or link counts, a
    destination matching the target's size, mode, owner, and modification time
    is treated as the same file (including another hard link).
- **Recursive operations.** `ListDirRecursive` on a symbolic link to a
  directory lists that directory's contents under the link path; symbolic
  links inside the tree are not followed. `Remove` and `RemoveAll` reject the
  root directory `/` (as well as relative forms like `""`, `.`, or `dir/..`)
  with an error wrapping `os.ErrInvalid` without sending a request.
- **Permissions.** Unix permission bits, modifiable via `SetPermissions`.
- **Errors.** Missing files wrap `os.ErrNotExist` (`fs.ErrDoesNotExist` with
  the file URI), `MakeDir` on an existing path wraps `os.ErrExist`, reading or
  writing a directory returns `fs.ErrIsDirectory`, and `Remove` of a non-empty
  directory returns `fs.ErrDirectoryNotEmpty`.

## Testing

Most tests run offline against an in-process SSH server using `pkg/sftp`,
including the go-fs conformance suite on a temporary directory and fault
injection that drops the connection at chosen requests.

The conformance suite also runs against an OpenSSH server in a Docker
container built from `Dockerfile.sftp-test`. These tests are skipped when
Docker is unavailable (`docker` is missing or `docker info` fails). When
Docker is available but the image cannot be built or the container cannot be
started, the test run fails instead of skipping, except on Windows, where
Docker typically cannot run the Linux image and the tests are skipped.

Tests against public internet SFTP servers only run with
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
