# Migrating to go-fs v1.0

v1.0 changes the consumer-facing `File`, `FileReader`, and `MemFile` API in a
mechanical way, and redesigns the implementer-facing `FileSystem` interface.
Most users only call the consumer API, so this guide focuses on it; implementers
can read [reference-filesystem-interfaces.md](reference-filesystem-interfaces.md)
and [tutorial-implement-a-filesystem.md](tutorial-implement-a-filesystem.md).

## The module path

v1 is imported from `unger.software/go-fs` (since v1.0.0), and the backends
from `unger.software/go-fs/s3fs` and so on; v0.1 is `github.com/ungerik/go-fs`.
The code stays in the same GitHub repository. Replace the prefix in every
import and in `go.mod`, then `go get` the version:

```bash
grep -rl 'github.com/ungerik/go-fs' --include='*.go' . | xargs sed -i '' 's#github.com/ungerik/go-fs#unger.software/go-fs#g' # GNU sed: -i without ''
go mod edit -droprequire=github.com/ungerik/go-fs
go get unger.software/go-fs
```

## The context rule

A method takes `ctx context.Context` as its first parameter only if it is a
potentially long-running read or write operation: content transfer, directory
iteration, and connect functions. Metadata and open methods do not. The
`*Context` twins are gone; where a pair existed, the `ctx` variant survives
under the short name.

| v0.1                                         | v1.0                                                                             |
| -------------------------------------------- | -------------------------------------------------------------------------------- |
| `f.ReadAll()` / `f.ReadAllContext(ctx)`      | `f.ReadAll(ctx)`                                                                 |
| `f.ReadAllString()` / `...Context(ctx)`      | `f.ReadAllString(ctx)`                                                           |
| `f.ContentHash()` / `...Context(ctx)`        | `f.ContentHash(ctx)`                                                             |
| `f.WriteAll(data)` / `...Context(ctx, data)` | `f.WriteAll(ctx, data)`                                                          |
| `f.WriteAllString(s)` / `...Context`         | `f.WriteAllString(ctx, s)`                                                       |
| `f.ListDir(cb)` / `f.ListDirContext(ctx, cb)` | `f.ListDir(ctx, cb)`                                                            |
| `f.ListDirIter(...)` / `...Context`          | `f.ListDirIter(ctx, ...)`                                                        |
| `f.ListDirInfo(cb)` / `...Context`           | `f.ListDirInfo(ctx, cb)`                                                         |
| `f.ListDirRecursive(cb)` / `...Context`      | `f.ListDirRecursive(ctx, cb)`                                                    |
| `f.ListDirRecursiveIter(...)`                | `f.ListDirRecursiveIter(ctx, ...)`                                               |
| `f.ListDirInfoRecursive(cb)`                 | `f.ListDirInfoRecursive(ctx, cb)`                                                |
| `f.ListDirMax(n)` / `...Context(ctx, n)`     | `f.ListDirMax(ctx, n)`                                                           |
| `f.ListDirRecursiveMax(n)`                   | `f.ListDirRecursiveMax(ctx, n)`                                                  |
| `f.Glob(p)`, `fs.Glob(p)`                    | `f.Glob(ctx, p)`, `fs.Glob(ctx, p)` yield `(File, error)`; `MustGlob` is removed |
| `f.Truncate(size)`                           | `f.Truncate(ctx, size)`                                                          |
| `f.MoveTo(dest)`                             | `f.MoveTo(ctx, dest)`                                                            |
| `f.Rename(name)`, `f.Renamef(...)`           | `f.Rename(ctx, name)`, `f.Renamef(ctx, ...)`                                     |
| `f.RemoveRecursive()` / `...Context`         | `f.RemoveRecursive(ctx)`                                                         |
| `f.RemoveDirContentsRecursive()`             | `f.RemoveDirContentsRecursive(ctx)`                                              |
| `f.RemoveDirContents(patterns...)`           | `f.RemoveDirContents(ctx, patterns...)`                                          |
| `fs.TempFileCopy(src)`                       | `fs.TempFileCopy(ctx, src)`                                                      |
| `uuiddir.Remove(base, id)`                   | `uuiddir.Remove(ctx, base, id)`                                                  |
| `uuiddir.RemoveDir(base, dir)`               | `uuiddir.RemoveDir(ctx, base, dir)`                                              |

Unchanged (no `ctx`): `Stat`, `Info`, `Exists`, `CheckExists`, `IsDir`,
`CheckIsDir`, `Size`, `Modified`, `Permissions`, `Open*`, `Touch`, `MakeDir`,
`MakeAllDirs`, `Remove`, `User`/`Group`, `*XAttr`, symbolic links, `Watch`,
`IsEmptyDir`, `IsReadable`, `IsWritable`, `IsHidden`, and all path methods.
`Append`, `AppendString`, `ReadJSON`, `WriteJSON`, `ReadXML`, `WriteXML`,
`ReadAllContentHash`, `fs.Move`, `fs.CopyFile`, `fs.CopyRecursive`,
`fs.ReadMemFile`, `fs.Zip`, and `fs.UnzipToMemFiles` already took a context.

`MemFile` implements the same `FileReader` interface, so `MemFile.ReadAll`,
`ReadAllString`, and `ContentHash` take a context too.

## File, FileReader, MemFile, and package functions

Besides the context rule, these signatures changed. The compiler lists the
call sites.

| v0.1 | v1.0 |
| ---- | ---- |
| `f.ReadSymbolicLink() (fs.File, error)` | `(string, error)`, the raw target |
| `f.WriteJSON(ctx, v, "  ")`, `WriteXML`, `MemFile.WriteJSON`, `NewMemFileWriteJSON(name, v, "  ")` | `WriteJSONIndent(ctx, v, "  ")`, `WriteXMLIndent`, `NewMemFileWriteJSONIndent`; `WriteJSON(ctx, v, perm...)` |
| `fs.ServeFileHTTP(w, r, file)`, `ServeFileHTTPHandler(file)` | `(w, r, file, "")` and `(file, "")`; `""` detects the content type |
| `fs.TempFile()` | `fs.TempFile("")` |
| `fs.ContentHashFuncFrom(sha256.New())` | `fs.ContentHashFuncFrom(sha256.New)` |
| `fs.CopyFileBuf(ctx, src, dest, &buf)` | `fs.CopyFileBuf(ctx, src, dest, buf)` with a `[]byte` (`nil` allocates) |
| `fs.ReadAllContext(ctx, r)`, `fs.WriteAllContext(ctx, w, data)` | `fs.ReadAll(ctx, r)`, `fs.WriteAll(ctx, w, data)` |
| `fs.Remove(uris...)`, `fs.RemoveFile(f)` | `fs.RemoveFiles(files...)`, `fs.File.Remove` as callback |
| `fs.ReadHeader(fr, n)`, `fs.ReadHeaderString(fr, n)` | `fs.ReadHeader(ctx, fr, n)`, `fs.ReadHeaderString(ctx, fr, n)` |
| `f.URL()`, `fs.FileURLs(files)` | `f.URI()`, `fs.FileURIs(files)`: a go-fs URI escapes only `%`; it is not a URL for `net/url` or HTTP clients |
| `fs.ReadSeekCloser` | `fs.ReadAtSeekCloser` |
| `f.SetXAttr(name, data, xattr.XATTR_CREATE)` | `f.SetXAttr(name, data, fs.XAttrCreate)` |
| `perm.CanUserRead()` and the other `Can…` methods | `perm.Can(fs.UserRead)` |
| `fs.Event` values from fsnotify | `fs.EventCreate`, `EventWrite`, `EventRemove`, `EventRename`, `EventChmod` |

## Constructors and registration

`New…`/`Dial…` return the file system and never register it; `…AndRegister`
registers and returns only an `error`. Temporary file systems are created,
registered, and closed explicitly:

```go
memFS, err := fs.NewMemFileSystem(nil)
if err != nil {
	return err
}
if err := fs.Register(memFS); err != nil {
	return err
}
defer memFS.Close() // unregisters
```

| v0.1 | v1.0 |
| ---- | ---- |
| `fs.NewMemFileSystem(sep, files...)` (registered) | `fs.NewMemFileSystem(&fs.MemFileSystemOptions{Separator: sep}, files...)` + `fs.Register`; `nil` options = `/` and a random ID |
| `memFS.WithID(id)`, `memFS.WithVolume(v)` | `MemFileSystemOptions.ID`, `.Volume`; `fs.NewMemFileSystemAndRegister(opts, files...) error` requires an ID |
| `fs.NewSingleMemFileSystem(file)` | `fs.NewMemFileSystem(nil, file)` + `fs.Register` + `memFS.RootDir().Join(file.FileName)` |
| `zipfs.NewReaderFileSystem(file)`, `zipfs.NewWriterFileSystem(file)` (registered) | `zipfs.NewReader(file, id)`, `zipfs.NewWriter(file, id)` (`""` = random ID) + `fs.Register` |
| `multipartfs.FromRequestForm(r, maxMemory)` (registered) | `multipartfs.NewFromRequest(r, maxMemory, id)` + `fs.Register`; `multipartfs.New(form, id)` wraps a parsed `*multipart.Form` |
| `httpfs.FileSystem`, `httpfs.FileSystemTLS` | `httpfs.Default`, `httpfs.DefaultTLS` (both of type `*httpfs.FileSystem`); `httpfs.New(prefix, &httpfs.Options{Client: c})` / `NewAndRegister` for a prefix like `https://api.example.com/` |
| `s3fs.NewAndRegister(client, bucket, readOnly) fs.FileSystem` | `s3fs.New(client, bucket, &s3fs.Options{ReadOnly: readOnly})` + `fs.Register`, or `NewAndRegister(…) error` |
| `s3fs.NewLoadDefaultConfig(ctx, bucket, readOnly)` (registered) | `s3fs.NewLoadDefaultConfig(ctx, bucket, opts)` + `fs.Register` |
| `s3fs.MultipartUploadThreshold` (5 MiB), `MultipartDownloadThreshold` (10 MiB) constants | `s3fs.Options` fields (default 16 MiB) |
| `dropboxfs.NewAndRegister(token, cacheTimeout, mute) fs.FileSystem` | `dropboxfs.New(ctx, token, &dropboxfs.Options{CacheTimeout: …, Mute: …})` + `fs.Register`, or `NewAndRegister(ctx, token, opts) error` |
| `sftpfs.Dial(ctx, addr, credentialsCallback, hostKeyCallback, connLogger)` | `sftpfs.Dial(ctx, addr, &sftpfs.Options{Credentials: credentialsCallback, HostKeyCallback: hostKeyCallback, Logger: connLogger})`; also `Username`, `Password`, `Auth`, `Timeout`, `KeepAlive`, `ConnectRetries`, `RetryBackoff`, `DialContext` |
| `sftpfs.MaxConnectRetries`, `InitialRetryBackoff` | `Options.ConnectRetries`, `RetryBackoff` (0 = default, negative = off) |
| `ftpfs.Dial(ctx, addr, credentialsCallback, debugOut)` | `ftpfs.Dial(ctx, addr, &ftpfs.Options{Credentials: credentialsCallback, DebugOut: debugOut})`, or `Username`/`Password`; also `Timeout`, `DialContext`, `DisableEPSV` |
| `sftpfs`/`ftpfs` `DialAndRegister` returning the file system, `EnsureRegistered(ctx, addr, credentialsCallback, …)` | `DialAndRegister(ctx, addr, opts)` returns only `error`; `EnsureRegistered(ctx, addr, opts)` returns `(free, err)` |

## Backends

Every backend constructor follows one rule: `New`/`Dial` return the file system
and an error without registering it, `NewAndRegister`/`DialAndRegister`
register and return only an error, and configuration is a per-instance
`*Options` value (`nil` for defaults). The table in
[Constructors and registration](#constructors-and-registration) lists the exact
signatures. Changes compared to v0.1:

- `sftpfs`: `Dial(ctx, address, &sftpfs.Options{...})`. Host keys are verified
  by `Options.HostKeyCallback`. URIs with credentials are no longer dialed on
  first use (which accepted any host key and made every imported backend an
  SSRF risk); call `EnsureRegistered(ctx, "sftp://user:password@host", opts)`
  once and use `sftp://user@host/path`.
- `ftpfs`: `Dial(ctx, address, &ftpfs.Options{...})` with credentials in the
  options. FTPS verifies certificates unless `Options.InsecureSkipVerify` is
  set. `ftps://host` connects with explicit TLS on port 21; use
  `ftps://host:990` for implicit TLS. `ftp://` and `ftps://` URIs with
  credentials are not dialed on first use either; call
  `EnsureRegistered(ctx, "ftp://user:password@host", opts)` once and use
  `ftp://user@host/path`.
- `dropboxfs`: `New(ctx, token, opts)` fetches the account; the prefix is
  `dropbox://<account id without "dbid:">` instead of a random string, so URIs
  can be persisted. `ID()` returns the account ID with `dbid:`.
- `s3fs`: `New(...)` with `Options.ReadOnly`; objects written by v0 have keys
  with a leading `/`, see "Migrating from v0" in
  [s3fs/README.md](../s3fs/README.md#migrating-from-v0).
- `zipfs`: the mode-switching `ZipFileSystem` is split into `zipfs.Reader` and
  `zipfs.Writer` (`NewReader(file, id)`, `NewWriter(file, id)`). A `Reader` has
  no write methods and a `Writer` has no read methods, so the wrong direction
  reports `fs.ErrReadOnlyFileSystem` / `fs.ErrWriteOnlyFileSystem` instead of
  "does not exist".
- `multipartfs`: `NewFromRequest(r, maxMemory, id)` replaces `FromRequestForm`,
  and `New(form, id)` wraps an already-parsed `*multipart.Form`; both require
  `fs.Register`. `EscapePath` is removed (it was never applied consistently);
  duplicate uploaded file names get a unique name (`a.txt`, `a (2).txt`, …)
  instead of shadowing each other, and names that are not path elements (`.`,
  `..`) become `unnamed`. Form-field directory names are escaped (`%` as `%25`,
  `/` as `%2F`, `.` and `..` as `%2E` and `%2E%2E`), file names are used as
  they are, and fields with an empty name are ignored. Every file method
  returns `fs.ErrFileSystemClosed` after `Close`.

## Errors

- Typed errors are created for a `FileReader`: `fs.NewErrDoesNotExist(file)`
  accepts a `File` or a `MemFile` and replaces `NewErrDoesNotExistFileReader`;
  `NewErrPermission` and `NewErrAlreadyExists` take a `FileReader` instead of a
  `File`, and `NewErrIsDirectory`/`NewErrIsNotDirectory` take a `FileReader`
  instead of `any`. `File()` returns `(fs.File, bool)` for every type
  (`ErrPermission` and `ErrAlreadyExists` previously returned a `File`), and
  `FileReader()` returns the passed reader directly (previously
  `(FileReader, bool)`).
- Match typed errors with `errors.Is(err, fs.ErrIsDirectory{})` (any value of
  the type matches); `os.ErrNotExist`, `os.ErrExist`, and `os.ErrPermission`
  still work for the types that wrap them.

## Removed

- `File.ListDirChan` / `File.ListDirRecursiveChan`: use `ListDirIter` or
  `ListDir` with a callback.
- `File.GobEncode` / `File.GobDecode`: encoding a `File` with `encoding/gob`
  used to read the whole file. `MemFile` still round-trips through gob; use
  `fs.ReadMemFile(ctx, file)` to get one.
- `fs.MemDir`: a `MemFile` with a `FileName` ending in `/` is a directory.
- `fs.FileInfoCache`: only used by `dropboxfs`, now internal there.
- `fs.ReadOnlyBase`, `fs.FullyFeaturedFileSystem`, `fs.RelPathFileSystem`
  (`RelPath` was merged into `AbsPathFileSystem`), `fs.RunFileSystemTests`, and
  the `tests` package: implementer-facing, see
  [reference-filesystem-interfaces.md](reference-filesystem-interfaces.md).

## Behavior changes

### Paths and URIs

- **Percent-encoding:** a `File` with a scheme is percent-decoded once when
  parsed, while a scheme-less local path is used verbatim so a local file
  literally named `a%20b` is reachable. URIs built by the package escape every
  `%` as `%25`, so `dir.Join("a%20b")` addresses `a%20b` on every file system.
  Code that builds URIs by concatenation (`fs.File(prefix + path)`) must escape
  the path with `fsimpl.EscapeURIPath` or use `File.Join`.
- **RFC 8089 `file://` URIs:** `File.URI()` (was `File.URL()`) formats Windows
  paths as `file:///C:/dir/file` instead of `file://C:/dir/file`, and UNC paths
  as `file://server/share/file`. Parsing still accepts the old Windows form and
  `file://localhost/…`.
- **Remote hosts and relative `file://` URIs:** a `file://` URI with a host
  other than `localhost` resolves to the `Invalid` file system on non-Windows
  platforms rather than a relative path. That includes relative URIs v0 wrote or
  accepted: `file://data/uploads` names host `data` (on Windows, the UNC path
  `\\data\uploads`), and `file://./x`, `file://../x`, and `file://?/x` name no
  host and resolve to `Invalid` on every platform (on Windows they would be
  device paths `\\.\x` and `\\?\x`). Convert stored relative `file://` URIs to
  plain paths or absolute `file://` URIs before upgrading.
- **Empty `file://` URIs and short forms:** `file://` and `file://localhost`
  without a path resolve to the empty path (`fs.ErrEmptyPath`), not the working
  directory, and derived files (`File("file://").Join("x")`) keep the empty
  path too. Windows long paths keep `file:////?/C:/x`; `file:///??/…` names no
  file; short forms `file:/path` and `file:path` are relative local paths.
- **Cleaning and trimming:** `fs.CleanFilePath` and `fs.JoinCleanFilePath`
  decode percent-encoding for schemed URIs like `File`, and
  `LocalFileSystem.CleanPath` decodes `file://` URIs (including `%2F` and
  `%2E%2E`, which become a separator and `..`), returning the empty path for a
  file URI that names no local file (like `file://./x`). Build URIs with
  `File.URI()` or `fsimpl.EscapeURIPath`, not `"file://" + path`.
  `File.TrimExt` of a `file://` URI returns the local path without the
  extension and leaves dotfiles like `.bashrc` unchanged.
- **Local `~` expansion:** only a leading `~` at the start of the first path
  part expands to the home directory (`~` or `~/…`); `~name` is no longer
  expanded. `CleanPath(".", "~", "x")` (`JoinCleanPath` in v0.1) and
  `File("./~/x")` mean `./~/x` (a directory named `~`); `CleanPath("~/..")` is
  the parent of the home directory.
- **Prefix boundaries and registration:** a URI matches a prefix only at a
  boundary (`s3://logs` no longer serves `s3://logs-archive/...`). `fs.Register`
  rejects prefixes with a slash or backslash before `://`, returns an error
  (`fs.ErrAlreadyRegistered`) if another instance holds the prefix instead of a
  reference count, and is no longer reference-counted (re-registering the same
  instance is a no-op; one `fs.Unregister`, which now returns `bool`, removes
  it). Use `fs.EnsureRegistered` or backend `EnsureRegistered` for shared,
  reference-counted file systems.
- **HTTP extensions:** `File.Ext()` of an HTTP URL ignores the query string
  (`report.pdf?x=1` → `.pdf`).

### Copy, move, and symbolic links

- **Overwrite and directory rules:** `File.MoveTo` onto an existing directory
  still moves into it, and backends now receive the final path. `Move`,
  `MoveTo`, `Rename`, and `CopyFile` onto an existing directory at the final
  path fail (`os.ErrExist`, or `fs.ErrIsDirectory` for `CopyFile`) on every file
  system instead of merging, replacing, or deleting it; existing files are
  replaced. Moving a directory into itself fails with `os.ErrInvalid`.
- **Failed copies and write-only destinations:** a failed or canceled copy
  aborts writers that commit on `Close`, returns the `Close` error, and never
  deletes the source of a move. `fs.Move` into a write-only file system (like
  `zipfs.Writer`) fails with `fs.ErrWriteOnlyFileSystem` before copying
  anything (v0.1 deleted the source before `Close` wrote the archive); use
  `fs.CopyRecursive`, close the writer, then remove the source.
- **Name collisions, special files, and patterns:** moves and `CopyRecursive`
  fail with `os.ErrExist` when two source names collide at the destination
  (case or Unicode normalization)—always for moves, and in new or existing
  local directories for `CopyRecursive`. They also fail on existing named
  pipes, devices, or sockets (Windows OneDrive placeholders are replaced).
  `CopyFile` and `Move` into a directory reject a source name that is not a
  single valid name there (`os.ErrInvalid`). `CopyRecursive` patterns filter
  files only (sub-directories are always copied) and a malformed pattern fails
  with `path.ErrBadPattern` before writing anything, even for a file source.
- **Copy permissions:** copying from a read-only file system (`CopyFile`,
  `CopyRecursive`, cross-FS moves) adds the owner write bit (e.g., `0644`
  instead of `0444`). Copies do not propagate setuid, setgid, or sticky bits
  unless passed via `perm`.
- **Hard-linked moves on local:** `LocalFileSystem.Move` of a file with more
  than one hard link moves via a temporary `.gofs-move-*` name in the source
  directory.
- **Symbolic links:** recursive listings never descend into a symbolic link to
  a directory—the callback gets the link with `IsSymlink` true and `IsDir`
  false, like `filepath.WalkDir`. `CopyRecursive` and moves recreate such links
  as links within one file system instance and fail with
  `errors.ErrUnsupported` before writing anything across instances (where v0.1
  copied the target directory's contents; follow links yourself if needed).
  Copies never write through a symbolic link below the destination root (they
  fail with `os.ErrExist`), moving a link onto its own target fails with
  `os.ErrInvalid`, and `File.IsSymbolicLink` returns `false` on backends
  without symlink support instead of calling the backend.

### Backends and name validation

- **Local name checks:** copies and moves to `fs.Local` fail with
  `os.ErrInvalid` before writing anything (including for empty directories) on
  names like `NUL`, `COM1`, `a:b`, `name.`, `report?.pdf` (Windows), or names
  with a NUL byte. `StdFS` of `fs.Local` rejects Windows device names and NUL
  bytes like `os.DirFS`.
- **Remote `ValidateName`:** copies and moves from another file system into
  `s3fs`, `sftpfs`, `ftpfs`, and `dropboxfs` fail with `os.ErrInvalid` before
  writing anything on names rejected by `ValidateName` (invalid UTF-8 for all
  four; backslashes, control characters, and names > 1024 bytes in `s3fs`;
  backslashes in `sftpfs`/`ftpfs`; NUL in `dropboxfs`/`sftpfs`/`ftpfs`; CR and
  LF in `ftpfs`). `sftpfs` and `ftpfs` also enforce these character rules on
  every path, while copies/moves within a single file system preserve its
  existing names.
- **`sftpfs` and `ftpfs` backslashes and addresses:** both reject paths
  containing `\` (`os.ErrInvalid`) because Windows servers treat it as a
  separator; set `Options.AllowBackslashInNames` for Unix servers that have
  backslashes in file names. Both reject addresses with an unencoded `@` after
  the host (`sftpfs` also rejects `@` in paths passed to `EnsureRegistered`):
  encode it as `%40`, and percent-encode `/`, `?`, and `#` in `sftpfs`
  usernames and passwords.
- **`ftpfs` defaults:** logs in as `anonymous` when no username is given
  (previously an error), uses EPSV by default (`Options.DisableEPSV` for PASV),
  and rejects paths or credentials containing CR, LF, or NUL with
  `os.ErrInvalid`.

### Archives

- **`fs.Zip` and `ZipMemFiles`:** `fs.Zip` names a `MemFile` entry from its
  cleaned `FileName` without a leading slash instead of `Name`, `ZipMemFiles`
  cleans `FileName` too, and directories become directory entries. Both—as well
  as `zipfs.Writer` (including before any copy or move writes)—reject invalid
  ZIP entry names with `os.ErrInvalid`: empty names, `..` traversal, absolute
  names, `\`, `:`, control or bidi formatting characters, invalid UTF-8, names
  > 65535 bytes, or non-clean slash paths on other `FileReader`s.
- **`UnzipToMemFiles` and `zipfs.Reader`:** `UnzipToMemFiles` omits directory
  entries, skips symbolic links, rejects escaping paths with
  `zip.ErrInsecurePath`, and caps reads at `UnzipToMemFilesMaxSize` (1 GiB).
  Both decode names to UTF-8 (using the Info-ZIP Unicode Path extra field or
  CP-437 conversion) instead of returning raw bytes. `zipfs.Reader` skips
  symbolic links, devices, and FIFOs instead of listing them as regular files.

### Errors and miscellaneous

- **Consistent error wrapping:** every file system satisfies `errors.Is` for
  `os.ErrNotExist`, `os.ErrExist`, `fs.ErrReadOnlyFileSystem`,
  `fs.ErrWriteOnlyFileSystem`, `fs.ErrFileSystemClosed`, `fs.ErrIsDirectory{}`,
  and `fs.ErrDirectoryNotEmpty{}` (removing a non-empty directory returns
  `fs.ErrDirectoryNotEmpty` everywhere). `fs.ErrEmptyPath` is a `SentinelError`
  that no longer wraps `os.ErrNotExist`, so
  `fs.RemoveErrDoesNotExist(fs.File("").Remove())` now returns an error.
- **Root and recursive removal:** `File.RemoveRecursive` does not fail on a
  missing path. `File.Remove` and `File.RemoveRecursive` of any root directory
  (including a local volume root) return `os.ErrInvalid` without deleting
  anything (v0.1 deleted root contents first).
- **`Touch`, `IsWritable`, `Size`, `Permissions`, `OpenReader`:** `File.Touch`
  without native support creates missing files and returns `ErrUnsupported` on
  existing ones instead of truncating. `File.IsWritable` is now true for
  existing writable directories. `File.Size()` is `0` for directories.
  `File.Permissions` and `FileInfo.Permissions` on Local and `sftpfs` include
  setuid, setgid, and sticky bits (`fs.NewFileInfo` uses
  `PermissionsFromFileMode`); mask with `0o777` for plain mode bits. Local
  `OpenReader` on a directory returns `fs.ErrIsDirectory`.
- **`MemFile` and `MemFileSystem`:** `MemFile.Stat()` has a zero `ModTime`;
  `MemFile.Dir()` of `"a/b/"` is `"a/"`. `MemFileSystem` copies data in
  `ReadAll`/`WriteAll`, gives readers a snapshot, and sorts `ListDir` by name.
- **`ServeFileHTTP`:** responds with 404 for directories. Serves multi-range
  requests only from local files and in-memory readers (other readers get 200
  with full content), and streams files of unknown size without
  `Content-Length`, ranges, or conditional requests.
- **JSON/XML indenting:** `WriteJSON`, `WriteXML`, `MemFile.WriteJSON`/`WriteXML`,
  and `NewMemFileWriteJSON`/`NewMemFileWriteXML` no longer accept an indent
  parameter; use the `…Indent` variants. `WriteXMLIndent` with an empty indent
  still puts each element on its own line, while `WriteXML(ctx, v)` writes
  compact XML.
- **Temp files:** `fs.MakeTempDir` uses `os.MkdirTemp`; the new
  `fs.CreateTempFile` creates a temp file atomically while `fs.TempFile` still
  only returns a path (and returns `InvalidFile` if the extension contains a
  path separator).
- **Extended attributes:** `XAttrCreate` on an existing attribute wraps
  `os.ErrExist`; `XAttrReplace`, `GetXAttr`, and `RemoveXAttr` on a missing
  attribute wrap `os.ErrNotExist`.

## FileSystem implementations

`FileSystem` is a small core of methods now; the rest are optional interfaces,
see [reference-filesystem-interfaces.md](reference-filesystem-interfaces.md).
`MoveFileSystem.Move` and `TruncateFileSystem.Truncate` take a `ctx`,
`SymbolicLinkFileSystem.Lstat` replaces `FileSystem.IsSymbolicLink`, `SetXAttr`
takes `fs.XAttrFlags` instead of an `int`, `RenameFileSystem` and
`ListDirMaxFileSystem` are removed, `IsAbsPath`/`AbsPath`/`RelPath` (previously
separate `RelPathFileSystem`) and `IsHidden` moved to the optional
`AbsPathFileSystem` and `HiddenFileSystem`, `LocalFileSystem.URL` is `URI`, and
`fsimpl.ReadonlyFileBuffer` and its constructors are spelled `ReadOnly…`.
Writers that commit on `Close` should implement `fs.WriteAborter`. Run
`fstest.RunConformance`, which replaces `fs.RunFileSystemTests` and checks the
new contracts (including `XAttrCreate` wrapping `os.ErrExist` and
`XAttrReplace`/missing-attribute errors wrapping `os.ErrNotExist`).

## Mechanical migration

Most call sites can be rewritten with `gofmt -r` or the `perl -pi` commands
below (they work with BSD and GNU tools alike). The rewrites assume a `ctx`
variable is in scope; in tests use `t.Context()` (but `context.Background()`
inside `t.Cleanup`, where the test context is already canceled):

```sh
# renamed *Context twins
for m in ReadAll ReadAllString ContentHash WriteAll WriteAllString \
         ListDir ListDirIter ListDirInfo ListDirRecursive ListDirRecursiveIter \
         ListDirInfoRecursive ListDirMax ListDirRecursiveMax RemoveRecursive \
         RemoveDirContentsRecursive RemoveDirContents; do
  find . -name '*.go' -exec perl -pi -e "s/\\.${m}Context\\(/.${m}(/g" {} +
done

# context-less variants that gained a ctx parameter
find . -name '*.go' -exec perl -pi \
  -e 's/\.ReadAll\(\)/.ReadAll(ctx)/g;' \
  -e 's/\.ReadAllString\(\)/.ReadAllString(ctx)/g;' \
  -e 's/\.ContentHash\(\)/.ContentHash(ctx)/g;' \
  -e 's/\.RemoveRecursive\(\)/.RemoveRecursive(ctx)/g;' \
  -e 's/\.RemoveDirContentsRecursive\(\)/.RemoveDirContentsRecursive(ctx)/g;' \
  -e 's/\.ListDir\(func/.ListDir(ctx, func/g;' \
  -e 's/\.ListDirInfo\(func/.ListDirInfo(ctx, func/g;' \
  -e 's/\.ListDirRecursive\(func/.ListDirRecursive(ctx, func/g;' \
  -e 's/\.ListDirInfoRecursive\(func/.ListDirInfoRecursive(ctx, func/g;' \
  {} +
```

`File.URL()` is `File.URI()` and `fs.FileURLs` is `fs.FileURIs`. The compiler
lists the call sites; don't rewrite every `.URL()` with a regex, since
`*http.Request`, `*url.URL`, and SDK clients have methods or fields with that
name too.

`WriteAll`, `WriteAllString`, `ListDirMax`, `ListDirRecursiveMax`,
`ListDirIter`, `ListDirRecursiveIter`, `Glob`, `Truncate`, `MoveTo`, `Rename`,
`Renamef`, `RemoveDirContents`, and the package functions `ReadHeader`,
`ReadHeaderString`, `TempFileCopy`, `uuiddir.Remove`, and `uuiddir.RemoveDir`
already took other arguments, so their call sites are easiest to fix from
compiler errors: insert `ctx, ` as the first argument. Callers of `FileSystem`
implementation methods with the same names
(`fileSystem.WriteAll(ctx, path, ...)`) already pass a context and must not be
rewritten.
