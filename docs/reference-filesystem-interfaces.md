# FileSystem interfaces

Complete catalog of the interfaces a go-fs backend can implement, and what the
package does for every operation a backend leaves out.

`filesystem.go` defines 28 interfaces: 27 file system interfaces and
`WriteAborter` for writers. A backend implements at most two file system
interfaces to be usable: `FileSystem` for reading, and `WriteFileSystem` if it
can write. The other 25 are *optional*: when a backend does not implement one,
the operation still works—built from the core primitives—or is refused with
`ErrUnsupported` where nothing can be emulated. A backend implements an
optional interface only when it can do the job better than that fallback.

For the reasoning behind this design, see
[Optional interfaces and emulation](explanation-optional-interfaces.md).
For a guided walk-through of writing a backend, see
[Implement a file system](tutorial-implement-a-filesystem.md).

## FileSystem (required)

Every backend implements this. Nothing works without it.

| Method             | Signature                                                                                                | Notes                                              |
| ------------------ | -------------------------------------------------------------------------------------------------------- | -------------------------------------------------- |
| `ID`               | `ID() string`                                                                                            | Uniquely identifies this file system among registered ones and never changes. Computed at construction; never blocks. Format is implementation-specific; see [ID](#id). |
| `Prefix`           | `Prefix() string`                                                                                        | URI prefix, e.g. `"file://"`, `"sftp://user@host"`. Must not be empty; see [The path contract](#the-path-contract). |
| `Name`             | `Name() string`                                                                                          | Human-readable name of the implementation, like `"SFTP"`. |
| `String`           | `String() string`                                                                                        | Descriptive string for debug output, without passwords. |
| `Separator`        | `Separator() string`                                                                                     | Path separator.                                    |
| `ReadableWritable` | `ReadableWritable() (readable, writable bool)`                                                           | Runtime direction. A backend that implements `WriteFileSystem` may still report `writable == false`. |
| `RootDir`          | `RootDir() File`                                                                                         | Root directory, or `InvalidFile` for file systems without one (`httpfs`). |
| `CleanPath`        | `CleanPath(uriParts ...string) string`                                                                   | Joins and cleans; strips the prefix from the first part. Must not modify the passed slice. |
| `Stat`             | `Stat(filePath string) (*FileInfo, error)`                                                               | Follows symbolic links. Wraps `os.ErrNotExist` when missing. |
| `ListDir`          | `ListDir(ctx context.Context, dirPath string, patterns []string, callback func(*FileInfo) error) error`  | Non-recursive. The `FileInfo` of a symbolic link describes the entry itself, like `Lstat`. A callback error or a canceled context stops the listing and is returned. |
| `OpenReader`       | `OpenReader(filePath string) (io.ReadCloser, error)`                                                     | `ErrIsDirectory` for a directory, from opening, `Read`, or `Close`. |
| `Close`            | `Close() error`                                                                                          | Unregisters the file system; every method returns `ErrFileSystemClosed` afterward. Idempotent: calling it more than once returns nil. `fs.Local` only stops its watcher and stays usable; `Close` on `httpfs.Default`, `httpfs.DefaultTLS`, and `fs.Invalid` is a no-op (they stay usable). |

### ID

`ID()` returns a string that identifies a file system uniquely among registered
ones and never changes for its lifetime. It is computed at construction and
must never block, so it can be read from any code path.

Where the backing store exposes an identifier of its own, that identifier is
used—only `fs.Local`, `dropboxfs` (the account ID), and `onedrivefs` (the drive ID) can do this. Remote protocols without a
native store ID use the coordinates that identify the store (bucket, container,
share, connection user/host, or repository URL and ref). In-memory, view, and
archive file systems use their configured or generated ID.

The format promises nothing beyond uniqueness and stability. Use `ID()` to tell
two file systems apart, key a cache, or attach metadata; do not parse it. Use
`Prefix()` to build URIs and `Name()` for human-readable output.

| File system                                        | `ID()` value                                                                                          |
| -------------------------------------------------- | ----------------------------------------------------------------------------------------------------- |
| `fs.Local`                                         | Volume file system ID (`statfs` `f_fsid` on Unix, `statvfs` on NetBSD/Solaris/illumos, volume serial number on Windows, `local` on `js`/`wasip1`) |
| `MemFileSystem`                                    | `MemFileSystemOptions.ID` (random if empty)                                                           |
| `StdFileSystem`, `SubFileSystem`, `OverlayFileSystem` | The ID part of the prefix (random if empty)                                                        |
| `httpfs`                                           | Prefix without trailing `://` (`http` / `https` for `Default` / `DefaultTLS`)                         |
| `zipfs`, `tarfs`, `multipartfs`                    | Full prefix (`zip://<id>`, `tar://<id>`, `multipart://<id>`)                                          |
| `s3fs`                                             | Bucket name, or `Options.Prefix` if set                                                               |
| `azureblobfs`                                      | `<host>/<container path>` (prefix without `azblob://`)                                                |
| `sftpfs`, `ftpfs`                                  | Connection prefix including scheme and non-default `:<port>` (`sftp://user@host`, `ftp://[user@]host`, `ftps://[user@]host`) |
| `smbfs`                                            | `[<user>@]<host>[:<port>]/<share>` (prefix without `smb://`)                                          |
| `webdavfs`                                         | `[<user>@]<host><base path>` (prefix without `webdav://`)                                             |
| `dropboxfs`                                        | Dropbox account ID with its `dbid:` prefix (which the URI prefix omits)                               |
| `onedrivefs`                                       | Drive ID of the OneDrive or SharePoint document library                                               |
| `gitfs`                                            | Full prefix (`git+<repository URL>@<escaped ref>`)                                                    |

## WriteFileSystem (required for writing)

| Method       | Signature                                                                | Notes                                              |
| ------------ | ------------------------------------------------------------------------ | -------------------------------------------------- |
| `OpenWriter` | `OpenWriter(filePath string, perm Permissions) (io.WriteCloser, error)`  | Creates the file, or **truncates** an existing one. `ErrIsDirectory` for a directory. A writer that commits data only in `Close` should implement `WriteAborter`. |
| `MakeDir`    | `MakeDir(dirPath string, perm Permissions) error`                        | Single directory, no parents. Wraps `os.ErrExist` if the path exists, except where directories are implicit. |
| `Remove`     | `Remove(filePath string) error`                                          | File or *empty* directory. Wraps `os.ErrNotExist` if missing, `ErrDirectoryNotEmpty` for a non-empty directory. |

A `perm` of zero means "the default permissions of the file system"; use
`Permissions.OrDefault` to apply your own default.

## WriteAborter and reader/writer types

### WriteAborter

```go
type WriteAborter interface {
	io.WriteCloser
	Abort() error
}
```

Implemented by writers from `OpenWriter`, `OpenAppendWriter`, and the
package's emulations that commit written data only in `Close`, such as uploads
to object stores. `Abort` discards the written data without committing it and
releases the writer; `Close` after `Abort` is a no-op returning nil.

`fs.CopyFile`, `File.ReadFrom`, the `WriteAll` emulation, the `Append`
emulation (via `AppendWriterFileSystem`), and the copy step of a move abort
the writer when the transfer fails or the context is canceled; otherwise they
return the error from `Close` joined with the copy error.

The writers of `s3fs`, `azureblobfs`, `dropboxfs`, `onedrivefs`, `webdavfs`, and `ftpfs`,
the entry writers of `zipfs` and `tarfs`, `fsimpl.NewWriteOnCloseFileBuffer`,
and `fsimpl.ReadWriteAllSeekCloser` implement `WriteAborter`. Writers that
write through immediately—such as the local, memory, SFTP, and SMB file
systems—do not.

### Reader, writer, and event helper types

| Type                   | Definition / methods                                                                               | Used by |
| ---------------------- | -------------------------------------------------------------------------------------------------- | ------- |
| `ReadCloser`           | Type alias for `io/fs.File` (`io.ReadCloser` plus `Stat() (io/fs.FileInfo, error)`)                | `File.OpenReader`, `FileReader.OpenReader` |
| `WriteCloser`          | Type alias for `io.WriteCloser`                                                                    | `File.OpenWriter`, `File.OpenAppendWriter` |
| `ReadAtSeekCloser`     | Combines `io.Reader`, `io.ReaderAt`, `io.Seeker`, `io.Closer`                                      | `File.OpenReadSeeker`, `FileReader.OpenReadSeeker` |
| `ReadWriteSeekCloser`  | Combines `io.Reader`, `io.ReaderAt`, `io.Writer`, `io.WriterAt`, `io.Seeker`, `io.Closer`          | `ReadWriterFileSystem.OpenReadWriter`, `File.OpenReadWriter` |
| `Event`                | Bitmask (`EventCreate`, `EventWrite`, `EventRemove`, `EventRename`, `EventChmod`) with `String()`, `HasCreate()`, `HasWrite()`, `HasRemove()`, `HasRename()`, `HasChmod()` | `WatchFileSystem.Watch`, `File.Watch` |

## Optional interfaces and their fallbacks

Each row is a complete contract: implement the interface to take over the
operation, or leave it out and get the fallback in the last column. The
fallback is never an error unless the column says so, so callers can use the
full `File` API against any backend.

Every optional interface embeds `FileSystem` or `WriteFileSystem`. The setters
of the permission, ownership, link, and extended attribute interfaces are only
called on file systems that report themselves as writable.

### Reading, metadata, and paths

| Interface                    | Method signature(s)                                                                                               | Fallback when not implemented |
| ---------------------------- | ----------------------------------------------------------------------------------------------------------------- | ----------------------------- |
| `ExistsFileSystem`           | `Exists(filePath string) (bool, error)`                                                                           | `Stat`; an error wrapping `os.ErrNotExist` becomes `false`, any other error is returned. |
| `ReadAllFileSystem`          | `ReadAll(ctx context.Context, filePath string) ([]byte, error)`                                                   | `OpenReader` streamed into a buffer, context checked between reads. The returned slice belongs to the caller. |
| `ListDirRecursiveFileSystem` | `ListDirRecursive(ctx context.Context, dirPath string, patterns []string, callback func(*FileInfo) error) error`  | `ListDir` plus recursion into sub-directories; see [Recursive listing rules](#recursive-listing-rules). |
| `HiddenFileSystem`           | `IsHidden(filePath string) bool`                                                                                  | Name begins with a dot (`.`). |
| `VolumeNameFileSystem`       | `VolumeName(filePath string) string`                                                                              | `""` (path has no volume). |
| `PrefixAliasFileSystem`      | `PrefixAliases() []string`                                                                                        | No aliases; only `Prefix()` resolves to this file system. |
| `AbsPathFileSystem`          | `IsAbsPath(filePath string) bool`<br>`AbsPath(filePath string) string`<br>`RelPath(basePath, targPath string) (string, error)` | Every path counts as absolute, `AbsPath` returns the path unchanged, and `RelPath` is computed from split path elements. |
| `URIFileSystem`              | `PathFromURI(uri string) string`<br>`URIFromPath(cleanPath string) string`<br>`SplitDirAndName(filePath string) (dir, name string)` | Decodes percent-encoded characters after the prefix and cleans with `CleanPath`; URI is prefix + path with `%` escaped. Used by backends whose paths are escaped URIs (`httpfs`). |

#### Recursive listing rules

Both the fallback and native `ListDirRecursive` implementations follow the same
rules:

- Directories are never passed to the callback (`IsDir` is always `false`).
- `patterns` match the file name only.
- Entries deleted concurrently during the walk are skipped.
- Symbolic links are never followed while walking (like `filepath.WalkDir`):
  every link—including a link to a directory or a dangling link—is passed to
  the callback like a file with `IsSymlink` set and `IsDir` false.
- Only a symbolic link at `dirPath` itself is followed.

### Writing

| Interface                | Method signature(s)                                                                  | Fallback when not implemented |
| ------------------------ | ------------------------------------------------------------------------------------ | ----------------------------- |
| `WriteAllFileSystem`     | `WriteAll(ctx context.Context, filePath string, data []byte, perm Permissions) error` | `OpenWriter` (which truncates, leaving no stale trailing bytes) plus `Close`, or `Abort` on a failed write or canceled context. |
| `AppendFileSystem`       | `Append(ctx context.Context, filePath string, data []byte, perm Permissions) error`  | `OpenAppendWriter` if implemented, otherwise read the whole file and write it back with `data` appended. |
| `AppendWriterFileSystem` | `OpenAppendWriter(filePath string, perm Permissions) (io.WriteCloser, error)`        | Reads the file into an `fsimpl.FileBuffer` seeked to the end; `Close` writes the whole buffer back, `Abort` discards it. |
| `ReadWriterFileSystem`   | `OpenReadWriter(filePath string, perm Permissions) (ReadWriteSeekCloser, error)`     | `fsimpl.ReadWriteAllSeekCloser`: buffers the file in memory on first use and writes back on `Close` if modified. |
| `TruncateFileSystem`     | `Truncate(ctx context.Context, filePath string, size int64) error`                   | `Stat` then read-modify-write: cut to `size` or zero-pad up to it. No-op if size already matches; `ErrIsDirectory` for a directory; negative `size` is an error. |
| `TouchFileSystem`        | `Touch(filePath string, perm Permissions) error`                                     | Creates the file if missing. On an **existing** file it returns `ErrUnsupported`—the fallback refuses to guess a modification time. |
| `MakeAllDirsFileSystem`  | `MakeAllDirs(dirPath string, perm Permissions) error`                                | `MakeDir` for each missing parent, deepest last. A concurrent `os.ErrExist` is re-checked with `Stat` and tolerated. |
| `RemoveAllFileSystem`    | `RemoveAll(ctx context.Context, filePath string) error`                              | Recursive listing plus `Remove`. A missing path is not an error, and concurrently removed entries are ignored. |
| `CopyFileSystem`         | `CopyFile(ctx context.Context, srcFile, destFile string) error`                      | `OpenReader` streamed into `OpenWriter` through a 4 MiB buffer. `destFile` is always the final path, never a directory to copy into. |
| `MoveFileSystem`         | `Move(ctx context.Context, filePath, destPath string) error`                         | Copies the file or directory tree, then removes the source only after the copy succeeds. `destPath` is always the final path, never a directory to move into. |
| `ValidateNameFileSystem` | `ValidateName(name string) error`                                                    | Every name without a separator that is not empty, `.`, or `..` counts as valid; see [Name validation rules](#name-validation-rules). |

There is no rename interface: `File.Rename` is a `Move` within the directory,
so it uses the native `Move` where the backend has one.

#### Name validation rules

`ValidateNameFileSystem` lets backends reject names their separator allows
before a multi-file operation writes anything (`sftpfs`, `ftpfs`, `webdavfs`,
`smbfs`, `s3fs`, `azureblobfs`, `dropboxfs`, `onedrivefs`, and the `zipfs` and `tarfs`
writers implement it):

- **Checked up front:** `CopyFile`, `CopyRecursive`, `Move`, `MoveTo`, and
  `Rename` validate every name they would write before writing anything,
  including missing parent directories that `MakeAllDirs` would create (calling
  `Stat` only on a rejected parent name, since an existing directory may keep
  it). `CopyRecursive` checks every directory as well as the files and links
  that match its patterns.
- **Through views:** validation forwards through `SubFileSystem` and
  `OverlayFileSystem` to the file system that receives the writes.
- **Exemptions:** existing entries can always be read or removed regardless of
  name, and copied or moved with their existing names within the same file
  system. Direct backend write methods (`OpenWriter`, `WriteAll`, etc.) do not
  call `ValidateName`.

### Overwrite, alias, and name rules

The overwrite semantics are identical for native implementations and fallbacks,
and the conformance suite verifies them:

| Destination        | `Move` (and `File.Rename`)                                                     | `CopyFile`       |
| ------------------ | ------------------------------------------------------------------------------ | ---------------- |
| missing            | proceeds                                                                       | proceeds         |
| existing file      | replaced, as by `os.Rename` (`ErrIsNotDirectory` if the source is a directory) | replaced         |
| existing directory | error wrapping `os.ErrExist` (`ErrAlreadyExists`), never merged or deleted     | `ErrIsDirectory` |

The package functions `fs.Move`, `File.MoveTo`, and `fs.CopyFile` resolve an
existing directory destination to "into the directory" before applying these
rules.

- **Self and ancestor checks:** a destination equal to the source is a no-op
  returning nil, like `os.Rename`. Moving a directory into itself or any
  sub-directory returns an error wrapping `os.ErrInvalid` (checked before
  calling a native `Move`). Package functions compare source and destination
  through `SubFileSystem` to its parent and through `OverlayFileSystem` to its
  layers—by path everywhere, and on `fs.Local` by file identity as well.
  Copying or moving a directory into a sub-directory of either layer of an
  overlay directory, or moving an entry from an overlay's base layer to its
  path in the upper layer, returns an error wrapping `os.ErrInvalid`.
- **Name collisions during directory copy or move:** when a destination
  conflates two distinct source names (for example, case-insensitivity or
  Unicode normalization), an entry already written for another source name is
  not overwritten in a move, in a directory created by `CopyRecursive`, or in
  an existing local directory (including through `SubFileSystem` or an
  `OverlayFileSystem` upper layer); other backends overwrite it in an existing
  directory. In a move or a newly created `CopyRecursive` directory, any
  existing entry—including one created concurrently by another process—fails
  with an error wrapping `os.ErrExist`. In an existing local directory, entries
  are distinguished by file identity; two hard links to the same file are two
  entries and both write into that file, keeping the last write, like `cp`.
- **Special files:** attempting to write onto a non-regular destination file
  (named pipe, device, socket) fails with an error wrapping `os.ErrExist`.
  Local destinations check file mode so OneDrive placeholders (reported as
  irregular by Windows) are replaced like regular files, while other reparse
  points (such as AppExecLinks) fail with the write error. Non-local backends
  refuse every entry where `FileInfo.IsRegular` is false. An
  `OverlayFileSystem` destination is checked only at its upper layer, so a
  special file in the base layer is not an error.
- **Local name checks and patterns:** for local destinations, names rejected by
  `filepath.Localize`—and on Windows, names ending in a dot or space or
  containing `< > " | ? *` or a control character—fail with an error wrapping
  `os.ErrInvalid`. Between file systems, these names are checked across all
  source entries (including empty directories and entries not selected by
  patterns) before anything is written. A malformed pattern also fails before
  anything is written.

### Capabilities with no fallback

These return an error wrapping `errors.ErrUnsupported` when the backend does
not implement them, because there is nothing sensible to emulate.

| Interface                | Method signature(s)                                                                                                                                                                                                                         | Behavior without it |
| ------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------- |
| `PermissionsFileSystem`  | `SetPermissions(filePath string, perm Permissions) error`                                                                                                                                                                                   | `ErrUnsupported` |
| `UserFileSystem`         | `User(filePath string) (string, error)`<br>`SetUser(filePath, user string) error`                                                                                                                                                           | `ErrUnsupported` |
| `GroupFileSystem`        | `Group(filePath string) (string, error)`<br>`SetGroup(filePath, group string) error`                                                                                                                                                        | `ErrUnsupported` |
| `SymbolicLinkFileSystem` | `Lstat(filePath string) (*FileInfo, error)`<br>`CreateSymbolicLink(targetPath, linkPath string) error`<br>`ReadSymbolicLink(linkPath string) (targetPath string, err error)`                                                                | `ErrUnsupported`; `File.Lstat` falls back to `Stat` and `File.IsSymbolicLink` returns `false` |
| `XAttrFileSystem`        | `ListXAttr(filePath string, followSymlinks bool) ([]string, error)`<br>`GetXAttr(filePath, name string, followSymlinks bool) ([]byte, error)`<br>`SetXAttr(filePath, name string, data []byte, flags XAttrFlags, followSymlinks bool) error`<br>`RemoveXAttr(filePath, name string, followSymlinks bool) error` | `ErrUnsupported` |
| `WatchFileSystem`        | `Watch(filePath string, onEvent func(File, Event)) (cancel func() error, err error)`                                                                                                                                                        | `ErrUnsupported` |

- **Symbolic links:** `Lstat` describes a symbolic link itself with
  `FileInfo.IsSymlink` set, whereas `Stat` follows it.
- **Extended attributes:** `SetXAttr` accepts `XAttrFlags`: `XAttrCreate` fails
  with an error wrapping `os.ErrExist` if the attribute exists, `XAttrReplace`
  fails with an error wrapping `os.ErrNotExist` if it does not, and zero flags
  create or replace it. `GetXAttr` and `RemoveXAttr` on a missing attribute
  wrap `os.ErrNotExist` on every file system and platform. `fs.Local` emulates
  the flags on platforms whose native APIs lack them.
- **Watch:** `Watch` invokes the callback for a given watch serially, in event
  order, on a goroutine of the file system, so a slow callback only delays
  later events for that same watch. Events use the `Event` bitmask
  (`EventCreate`, `EventWrite`, `EventRemove`, `EventRename`, `EventChmod`).

## Backend support matrix

Which backends implement which optional interface natively. The conformance
suite in `fstest` runs every native implementation against the same checks as
the emulation.

- `✓` — native implementation
- `–` — fallback emulation (works the same, just not specialized)
- `✗` — not supported (returns `ErrUnsupported`)
- `r/o` — read-only backend; write operation does not apply (`ErrReadOnlyFileSystem`)

| Capability               |  s3 | azblob | sftp | ftp | smb | dropbox | onedrive | webdav | http | git |
| ------------------------ | :-: | :----: | :--: | :-: | :-: | :-----: | :------: | :----: | :--: | :-: |
| **Reading**              |     |        |      |     |     |         |          |        |      |     |
| Exists                   |  –  |   –    |  –   |  –  |  –  |    –    |    –     |   –    |  ✓   |  ✓  |
| ReadAll                  |  ✓  |   ✓    |  –   |  ✓  |  ✓  |    –    |    –     |   ✓    |  ✓   |  ✓  |
| ListDirRecursive         |  ✓  |   ✓    |  ✓   |  ✓  |  –  |    ✓    |    –     |   –    |  ✗   |  ✓  |
| Seeking reads            |  –  |   ✓    |  ✓   |  –  |  ✓  |    –    |    –     |   ✓    |  –   |  ✓  |
| **Writing**              |     |        |      |     |     |         |          |        |      |     |
| WriteAll                 |  ✓  |   ✓    |  –   |  ✓  |  ✓  |    ✓    |    ✓     |   ✓    | r/o  | r/o |
| Append                   |  –  |   –    |  –   |  ✓  |  –  |    –    |    –     |   –    | r/o  | r/o |
| OpenAppendWriter         |  –  |   –    |  ✓   |  ✓  |  ✓  |    –    |    –     |   –    | r/o  | r/o |
| OpenReadWriter           |  ✓  |   ✓    |  ✓   |  ✓  |  ✓  |    ✓    |    –     |   –    | r/o  | r/o |
| Touch                    |  ✓  |   ✓    |  ✓   |  ✓  |  ✓  |    –    |    ✓     |   –    | r/o  | r/o |
| Truncate                 |  –  |   –    |  ✓   |  –  |  ✓  |    –    |    –     |   –    | r/o  | r/o |
| MakeAllDirs              |  –  |   –    |  ✓   |  –  |  ✓  |    –    |    –     |   –    | r/o  | r/o |
| RemoveAll                |  ✓  |   ✓    |  ✓   |  ✓  |  ✓  |    ✓    |    ✓     |   ✓    | r/o  | r/o |
| CopyFile (server-side)   |  ✓  |   ✓    |  –   |  –  |  –  |    ✓    |    ✓     |   ✓    | r/o  | r/o |
| Move                     |  –  |   ✓    |  ✓   |  ✓  |  ✓  |    ✓    |    ✓     |   ✓    | r/o  | r/o |
| ValidateName             |  ✓  |   ✓    |  ✓   |  ✓  |  ✓  |    ✓    |    ✓     |   ✓    | r/o  | r/o |
| **Capabilities**         |     |        |      |     |     |         |          |        |      |     |
| SetPermissions           |  ✗  |   ✗    |  ✓   |  ✗  |  ✓  |    ✗    |    ✗     |   ✗    | r/o  | r/o |
| Symbolic links           |  ✗  |   ✗    |  ✓   |  ✗  |  ✓  |    ✗    |    ✗     |   ✗    |  ✗   |  ✗  |

Notes on specific backends and built-in file systems:

- **Seeking reads** is not a file system interface: it means readers from
  `OpenReader` implement `fs.ReadAtSeekCloser`, so `File.OpenReadSeeker` needs
  no in-memory buffer.
- **Prefix aliases & URIFileSystem:** `sftpfs` (`:22`), `ftpfs` (`:21`), and
  `smbfs` (`:445`) return the prefix with their protocol's default port from
  `PrefixAliases`, so URIs spelling out the default port resolve to them too.
  `httpfs` implements `URIFileSystem`.
- **`LocalFileSystem` and `MemFileSystem`** implement almost every optional
  interface. `LocalFileSystem` leaves `Exists` (a `Stat`) and
  `ListDirRecursive` (no faster than the generic walk) to the fallback, and
  implements `UserFileSystem` and `GroupFileSystem` only on Unix.
  `MemFileSystem` implements `Exists`, `ListDirRecursive`, `UserFileSystem`,
  and `GroupFileSystem` as well, and leaves out `HiddenFileSystem` and
  `AbsPathFileSystem`, whose defaults fit it.
- **Views:** `SubFileSystem` implements the reading, writing, copy, move,
  permission, link, and watch interfaces and forwards to its parent (which
  falls back where it has no native implementation). `OverlayFileSystem`
  implements `ReadAll` and the writing interfaces except copy and move;
  `StdFileSystem` provides `ReadAll` and `ListDirRecursive`.
- **Archives and forms:** `zipfs.Reader` and `tarfs.Reader` provide `Exists`,
  `ReadAll`, and `ListDirRecursive`; the writers provide `Touch`,
  `MakeAllDirs`, and `ValidateName` (`tarfs.Writer` also provides `WriteAll`).
  `multipartfs` is read-only and provides `Exists` and `ReadAll`.

## The path contract

The package guarantees that a backend is called with *clean paths* and never
with the prefix. A clean path is the output of `CleanPath`:

- cleaned, with `.` and `..` elements and duplicate separators removed
- using the file system's `Separator()`
- without the `Prefix()`
- absolute for the file system, starting with the separator or a volume, with
  the exception of file systems whose paths start with a host name (`httpfs`)

An empty path never reaches a backend; the package returns `ErrEmptyPath`.

The URI of a path is `Prefix()` followed by the path with every `%` escaped as
`%25` (`fsimpl.EscapeURIPath`), because `ParseRawURI` decodes the URL escapes
after the prefix. A file system that implements `URIFileSystem` converts
between URIs and paths itself and nothing is decoded.

A URI matches the prefix of a file system only at a boundary: the URI ends
after the prefix, the prefix ends with a slash (like `scheme://`), or the
prefix is followed by a slash or the separator of the file system. So the
prefix `s3://logs` matches `s3://logs/key`, but not `s3://logs-archive/key`.
The file system with the longest matching prefix or prefix alias wins, and the
URIs of every file system must satisfy this rule.

`fsimpl.PathHelper` implements all of this for you; see
[fsimpl reference](reference-fsimpl.md).

## The error contract

Implementations must return errors that satisfy `errors.Is` for:

| Condition                                  | Error                                                                             |
| ------------------------------------------ | --------------------------------------------------------------------------------- |
| File does not exist                        | `os.ErrNotExist`                                                                  |
| `MakeDir` on an existing path              | `os.ErrExist`                                                                     |
| `Move` onto an existing directory          | `os.ErrExist`                                                                     |
| Operation needs a directory                | `ErrIsNotDirectory`, checked with `errors.Is(err, fs.ErrIsNotDirectory{})`        |
| Operation cannot act on a directory        | `ErrIsDirectory`, checked with `errors.Is(err, fs.ErrIsDirectory{})`              |
| `Remove` of a non-empty directory          | `ErrDirectoryNotEmpty`, checked with `errors.Is(err, fs.ErrDirectoryNotEmpty{})`  |
| `Remove` or `RemoveAll` of the root        | `os.ErrInvalid`                                                                   |
| Directory moved into itself                | `os.ErrInvalid`                                                                   |
| Called after `Close`                       | `ErrFileSystemClosed`                                                             |
| Context canceled                           | the context error                                                                 |

Read-only and write-only file systems need no checks of their own: the package
returns `ErrReadOnlyFileSystem` and `ErrWriteOnlyFileSystem` based on what
`ReadableWritable` reports. See [Errors](reference-errors.md) for the full
catalog.

## Related

- [Optional interfaces and emulation](explanation-optional-interfaces.md) — why the design works this way
- [Implement a file system](tutorial-implement-a-filesystem.md) — build one end to end
- [Run the conformance suite](howto-run-the-conformance-suite.md) — verify a backend against these contracts
- [fsimpl reference](reference-fsimpl.md) — helpers that implement most of this for you
- [Errors](reference-errors.md)
