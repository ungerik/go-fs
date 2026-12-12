# go-fs

[![Go Reference](https://pkg.go.dev/badge/unger.software/go-fs.svg)](https://pkg.go.dev/unger.software/go-fs)
[![Go Report Card](https://goreportcard.com/badge/unger.software/go-fs)](https://goreportcard.com/report/unger.software/go-fs)
[![Go Version](https://img.shields.io/github/go-mod/go-version/ungerik/go-fs)](https://github.com/ungerik/go-fs)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)
[![GitHub release](https://img.shields.io/github/v/release/ungerik/go-fs)](https://github.com/ungerik/go-fs/releases)

> [!IMPORTANT]
> **New import path: `unger.software/go-fs`** since v1.0.0.
> Versions up to v1.0.0-rc.8 are `github.com/ungerik/go-fs`. The code stays in this GitHub repository;
> replace the old path in your imports and `go.mod`.

One file API for Go over the local disk, memory, S3, Azure Blob Storage, SFTP,
FTP, SMB, WebDAV, Dropbox, OneDrive and SharePoint, HTTP, git repositories, and
ZIP and tar archives. A file is a path or URI string like
`s3://bucket/report.pdf`, and the same code reads, writes, lists, copies, and
moves files on every backend.

**Contents:** [Install](#install) · [Example](#example) · [Features](#features) · [Safety guarantees](#safety-guarantees) · [File system implementations](#file-system-implementations) · [Command line tool](#command-line-tool) · [Core API tour](#core-api-tour) · [Implementing a file system](#implementing-a-file-system) · [Documentation](#documentation)

## Install

```bash
go get unger.software/go-fs
```

Requires Go 1.26 or newer. v1.0.0 freezes the v1 API; see
[docs/MIGRATION_v1.md](docs/MIGRATION_v1.md) for upgrading from v0.x.

`httpfs`, `zipfs`, `tarfs`, and `multipartfs` come with the core module. The
remote backends are separate Go modules so you only pull in the SDKs you use —
get them together with the core module at the same version:

```bash
go get unger.software/go-fs unger.software/go-fs/s3fs # or azureblobfs, sftpfs, ftpfs, smbfs, webdavfs, dropboxfs, onedrivefs, gitfs
```

## Example

```go
import (
	"context"
	"strings"

	fs "unger.software/go-fs"
	_ "unger.software/go-fs/httpfs" // registers http:// and https://
	"unger.software/go-fs/s3fs"
)

// countWords works on every file system.
func countWords(ctx context.Context, file fs.File) (int, error) {
	text, err := file.ReadAllString(ctx)
	if err != nil {
		return 0, err
	}
	return len(strings.Fields(text)), nil
}

// s3://my-bucket/... resolves once the bucket is registered.
bucket, err := s3fs.NewLoadDefaultConfig(ctx, "my-bucket", nil)
if err != nil {
	return err
}
defer bucket.Close()
if err := fs.Register(bucket); err != nil {
	return err
}

n, err := countWords(ctx, "notes.txt")                    // local disk
n, err = countWords(ctx, "https://example.com/notes.txt") // HTTP
n, err = countWords(ctx, "s3://my-bucket/notes.txt")      // S3

// Copy between any two backends.
err = fs.CopyFile(ctx, fs.File("https://example.com/report.pdf"), "s3://my-bucket/report.pdf")
```

## Features

- **Address any file with a string** — `fs.File` is a string type, so
  `"~/notes.txt"`, `"s3://bucket/notes.txt"`, and `"sftp://user@host/notes.txt"`
  can be constants and marshal to JSON, XML, YAML, and SQL as plain strings.
- **Change the storage, keep the code** — every backend answers the same
  `File` methods. Operations a backend does not implement natively fall back to
  a generic implementation built on its core methods.
- **Copy and move across any two backends** — `fs.CopyFile`, `fs.CopyRecursive`,
  and `fs.Move` work across file systems and automatically use server-side copy
  or move when both paths are on one backend that supports it.
- **S3-compatible stores out of the box** — the [s3fs README](s3fs/README.md)
  documents client settings for Cloudflare R2, Backblaze B2, Wasabi,
  DigitalOcean Spaces, Google Cloud Storage, and Hetzner Object Storage,
  including large-object copies where the service refuses server-side copy.
- **Read archives, git repos, and uploads as file systems** — `zipfs` and
  `tarfs` read and write ZIP and tar (including `.tar.gz`/`.tgz`) archives,
  `gitfs` reads any commit over smart HTTP v2 without a `git` binary, and
  `multipartfs` exposes HTTP form uploads as `fs.File` values.
- **Plug into `io/fs`** — `File.StdFS()` adapts any directory for
  `http.FileServer` or `template.ParseFS`, and `fs.NewStdFileSystem` adapts
  `embed.FS`, `os.DirFS`, or `testing/fstest.MapFS` as a go-fs file system.
- **Test without touching the disk** — `MemFileSystem` stands in for any
  backend, and `fstest.RunConformance` verifies custom backends against the
  full contract.
- **Light core dependencies** — the core module has three runtime dependencies
  (`fsnotify`, `pkg/xattr`, and `golang.org/x/sys`); each remote backend is its
  own module so heavy SDKs arrive only when imported.

## Safety guarantees

Plain path strings with `os`, `path/filepath`, and raw storage SDKs leave many
data-loss and path-traversal checks to every caller. `go-fs` enforces them
across backends — before writing anything wherever possible:

- **URIs never silently write locally.** An unregistered URI scheme like
  `s3://bucket/key` resolves to `fs.Invalid` (returning an error wrapping
  `fs.ErrInvalidFileSystem` with passwords redacted) instead of creating a
  local `s3:` directory. `file://` URIs follow RFC 8089: `file://server/share/x`
  is a UNC path on Windows, and on other platforms any host other than
  `localhost` (or `~` for the home directory) resolves to `fs.Invalid`.
  Registered prefixes match only at path boundaries (`s3://logs` never matches
  `s3://logs-archive/...`).
- **Copies, moves, and renames protect data.** Invalid destination names
  (path separators, Windows device names, alternate data streams, and
  backend-specific restrictions via `ValidateNameFileSystem`) and directory
  into-itself copies fail upfront with `os.ErrInvalid`. Copying a file onto
  itself is a no-op (including through `SubFileSystem`, symlinks, hard links,
  and bind mounts), moving a file onto itself never destroys the only copy,
  case/Unicode name collisions fail with `os.ErrExist` in moves, newly created
  directories, and existing local directories (other backends overwrite in an
  existing directory), recursive operations never descend into symlinked
  directories or write through symlinks or special files where the backend
  exposes them, setuid/setgid/sticky bits are not copied, and deleting the root
  directory fails with `os.ErrInvalid`.
- **Failed uploads are aborted, not committed.** Object-store and streaming
  writers (`s3fs`, `azureblobfs`, `dropboxfs`, `onedrivefs`, `webdavfs`, `ftpfs`,
  `zipfs.Writer`, `tarfs.Writer`) implement `fs.WriteAborter`; failed or
  canceled copies call `Abort` instead of committing partial data. Azure Blob
  moves pin copies and deletes to ETags so concurrent writes are not lost.
- **Archives and views stay confined.** `UnzipToMemFiles` rejects `..` escape
  paths (`archive/zip.ErrInsecurePath`) and enforces a 1 GiB uncompressed cap
  (`fs.UnzipToMemFilesMaxSize`). `zipfs` and `tarfs` readers sanitize `..`
  elements, `zipfs` decodes CP-437 and Info-ZIP Unicode Path names safely, and
  `zipfs.Writer` rejects bidi overrides, colons, invalid UTF-8, and overlong
  names. `SubFileSystem` prevents `../../` traversal outside its root (existing
  symlinks inside the root are still followed), and `OverlayFileSystem` writes
  only to its upper layer.
- **Protocol injection and credential leaks are blocked.** `ftpfs` rejects CR,
  LF, and NUL; `sftpfs` and `tarfs.Writer` reject NUL directly (and `webdavfs`,
  LF, and NUL; `sftpfs` and `tarfs.Writer` reject NUL directly (and `webdavfs`,
  `dropboxfs`, and `onedrivefs` reject NUL in `ValidateName`); `ftpfs`,
  `sftpfs`, and `webdavfs` reject backslashes by default, `smbfs` and
  `onedrivefs` always, and `dropboxfs` in `ValidateName`. `sftpfs`, `ftpfs`, and `smbfs`
  reject unencoded `@` after the host (and `webdavfs` rejects it when it could
  terminate an embedded password), `webdavfs` blocks cross-host/downgrade
  redirects by default, and credentials/SAS tokens are redacted from errors
  across `fs.Invalid`, `httpfs`, `sftpfs`, `ftpfs`, `smbfs`, `webdavfs`,
  `gitfs`, `azureblobfs`, and `s3fs`. `onedrivefs` sends its access token only
  to the Graph API and keeps pre-authenticated download, upload-session, and
  copy-monitor URLs out of errors.

See [Copy, move and compare](docs/howto-copy-move-and-compare.md),
[Work with archives](docs/howto-work-with-archives.md),
[Paths, URIs and the registry](docs/explanation-path-and-uri-model.md), and the
individual backend READMEs for the full rules and documented limits.

## File system implementations

`File` values route to the `FileSystem` registered for their URI prefix (a
string with no prefix uses `fs.Local`, which is registered by default).
Constructors follow one convention:

- `New…` and `Dial…` return the file system without registering it.
- `…AndRegister` registers the file system for the lifetime of the program and
  returns only an error (not provided for `gitfs`, whose single-commit instance
  is meant to be closed after use).
- Temporary file systems are created with `New…`, registered with `fs.Register`,
  and cleaned up with `defer Close()` (which also unregisters them). Only
  `httpfs` registers defaults on import.

| Package | URI prefix | Constructors | Read | Write |
| ------- | ---------- | ------------ | :--: | :---: |
| Built-in (`fs.Local`) | `file://` or none | `fs.Local` (registered by default) | yes | yes |
| [`httpfs`](httpfs/README.md) | `http://`, `https://` | `import _ ".../httpfs"`; `httpfs.New`, `NewAndRegister` | yes | no |
| [`s3fs`](s3fs/README.md) | `s3://<bucket>` | `s3fs.New`, `NewLoadDefaultConfig`, `NewAndRegister` | yes | yes/ro |
| [`azureblobfs`](azureblobfs/README.md) | `azblob://<host>/<container>` | `azureblobfs.New`, `NewFromConnectionString`, `NewAndRegister` | yes | yes/ro |
| [`sftpfs`](sftpfs/README.md) | `sftp://<user>@<host>[:<port>]` | `sftpfs.Dial`, `DialAndRegister`, `EnsureRegistered` | yes | yes |
| [`ftpfs`](ftpfs/README.md) | `ftp://`, `ftps://[<user>@]<host>[:<port>]` | `ftpfs.Dial`, `DialAndRegister`, `EnsureRegistered` | yes | yes |
| [`smbfs`](smbfs/README.md) | `smb://[<user>@]<host>[:<port>]/<share>` | `smbfs.Dial`, `DialAndRegister`, `EnsureRegistered` | yes | yes |
| [`webdavfs`](webdavfs/README.md) | `webdav://[<user>@]<host><base path>` | `webdavfs.New`, `NewAndRegister` | yes | yes |
| [`dropboxfs`](dropboxfs/README.md) | `dropbox://<account id without "dbid:">` | `dropboxfs.New`, `NewAndRegister` | yes | yes |
| [`onedrivefs`](onedrivefs/README.md) | `onedrive://<drive id>` | `onedrivefs.New`, `NewAndRegister` | yes | yes |
| [`gitfs`](gitfs/README.md) | `git+<repository URL>@<ref>` | `gitfs.New` | yes | no |
| [`zipfs`](zipfs/README.md) | `zip://<id>` | `zipfs.NewReader`, `NewWriter` | reader | writer |
| [`tarfs`](tarfs/README.md) | `tar://<id>` | `tarfs.NewReader`, `NewWriter` | reader | writer |
| [`multipartfs`](multipartfs/README.md) | `multipart://<id>` | `multipartfs.NewFromRequest`, `New` | yes | no |
| Built-in (`MemFileSystem`) | `mem://<id>` | `fs.NewMemFileSystem`, `NewMemFileSystemAndRegister` | yes | yes |
| Built-in (`StdFileSystem`) | `stdfs://<id>` | `fs.NewStdFileSystem`, `NewStdFileSystemWithPrefix`, `NewStdFileSystemAndRegister` | yes | no |
| Built-in (`SubFileSystem`) | `sub://<id>` | `fs.NewSubFileSystem(parent, dirPath, id)`, `NewSubFileSystemAndRegister` | as parent | as parent |
| Built-in (`OverlayFileSystem`) | `overlay://<id>` | `fs.NewOverlayFileSystem(base, upper, id)`, `NewOverlayFileSystemAndRegister` | yes | yes |

`httpfs`, `zipfs`, `tarfs`, and `multipartfs` live in the root module; the
other 9 remote backends are separate Go modules (`gitfs` uses only the standard
library). For archive, form, memory, standard-library, sub, and overlay file
systems, an empty `id` generates a random ID (the `…AndRegister` variants
require an explicit ID).

- **Setup & connection snippets:** [Connect a remote backend](docs/howto-connect-a-remote-backend.md) and each backend's README linked above.
- **Registry, prefix matching & `EnsureRegistered`:** [Paths, URIs and the registry](docs/explanation-path-and-uri-model.md).
- **Optional interfaces, `ID()` values & capability matrix:** [FileSystem interfaces](docs/reference-filesystem-interfaces.md).
- **Shared error contract:** [Errors](docs/reference-errors.md).
- **Which methods take `context.Context`:** [The context rule](docs/explanation-context-rule.md).

## Command line tool

[gofs](cmd/gofs/README.md) brings `ls`, `stat`, `cat`, `put`, `cp`, `mv`, `rm`,
`mkdir`, `touch`, `hash`, and `cmp` to local files and every remote file system
of go-fs except `gitfs` and `onedrivefs`, and copies between them. It authenticates using
environment variables as well as existing `ssh`, AWS CLI, and `az login`
credentials:

```bash
go install unger.software/go-fs/cmd/gofs@latest
gofs cp -r s3://my-bucket/reports sftp://alice@example.com/backup
```

## Core API tour

### `fs.File`

`File` is `type File string`, so string literals work directly and values can
be constants:

```go
const configFile fs.File = "~/app/config.json"

file := fs.TempDir().Join("file.txt")
dir := file.Dir()          // "/tmp"
name := file.Name()        // "file.txt"
path := file.Path()        // "/tmp/file.txt"
uri := file.URI()          // "file:///tmp/file.txt" (same as file.String())
ext := file.ExtLower()     // ".txt"
trimmed := file.TrimExt()  // "/tmp/file"

rel, err := fs.File("/tmp/project").RelPathOf("/tmp/project/a/b/c") // "a/b/c"

// Temporary files and directories
tmpFile := fs.TempFile(".json")            // random path, not created yet
created, err := fs.CreateTempFile(".json") // created atomically, like os.CreateTemp
tmpDir, err := fs.MakeTempDir()            // new directory in fs.TempDir()

// Metadata, checks, and resizing
exists := file.Exists()
isDir := dir.IsDir()
size := file.Size()                 // int64; 0 if missing or a directory
modTime := file.Modified()
hash, err := file.ContentHash(ctx)  // Dropbox content hash algorithm
info := file.Info().StdFileInfo()   // io/fs.FileInfo
readable := file.IsReadable()
writable := file.IsWritable()
empty := dir.IsEmptyDir()
err = file.Truncate(ctx, 1024)      // native where supported, emulated elsewhere

// Ownership (where supported, e.g. LocalFileSystem on Unix and MemFileSystem)
user, err := file.User()
err = file.SetUser("alice")
group, err := file.Group()
err = file.SetGroup("staff")
```

### Reading and writing

```go
// Reading
data, err := file.ReadAll(ctx)
text, err := file.ReadAllString(ctx)
n, err := file.WriteTo(w)           // streams to io.Writer
r, err := file.OpenReader()         // fs.ReadCloser (io/fs.File)
rs, err := file.OpenReadSeeker()    // fs.ReadAtSeekCloser

// Writing
err = file.WriteAll(ctx, []byte("Hello"))
err = file.WriteAllString(ctx, "Hello")
err = file.Append(ctx, []byte(" World"))
err = file.AppendString(ctx, "!")
n, err = file.ReadFrom(srcReader)   // streams from io.Reader
wc, err := file.OpenWriter()        // io.WriteCloser
ac, err := file.OpenAppendWriter()  // io.WriteCloser
rw, err := file.OpenReadWriter()    // fs.ReadWriteSeekCloser
```

### Copying, moving, and renaming

```go
err := fs.CopyFile(ctx, src, dest)               // src is any FileReader, dest a File
err = fs.CopyRecursive(ctx, srcDir, destDir)     // files and directories
err = fs.Move(ctx, source, destination)          // files and directories
err = source.MoveTo(ctx, destination)            // same as fs.Move
renamed, err := file.Rename(ctx, "new-name.txt") // within the same directory
```

Destination rules are consistent across every backend:

| Destination | `Move`, `MoveTo`, and `Rename` | `CopyFile` |
| ----------- | ------------------------------ | ---------- |
| Missing | Proceeds | Proceeds |
| Existing file | Replaced (`ErrIsNotDirectory` for a directory source) | Replaced |
| Existing directory | Error wrapping `os.ErrExist` (never merged or deleted) | `ErrIsDirectory` |

`fs.Move`, `File.MoveTo`, and `fs.CopyFile` first resolve a destination that is
an existing directory to the source's name inside it, so the last row applies
to `Rename` and to a directory already present under the source's name. See
[Copy, move and compare](docs/howto-copy-move-and-compare.md) for buffer reuse,
comparison helpers, and edge-case rules.

### Listing directories and `Glob`

```go
// Callback-based listing (return an error or cancel ctx to stop early)
err := dir.ListDir(ctx, func(f fs.File) error {
	fmt.Println(f.Name())
	return nil
})
err = dir.ListDirRecursive(ctx, func(f fs.File) error {
	fmt.Println(f.Path())
	return nil
}, "*.jpg", "*.jpeg")

// Collecting into a slice (-1 for unlimited, or a hard cap)
allFiles, err := dir.ListDirMax(ctx, -1)
goFiles, err := dir.ListDirRecursiveMax(ctx, 1000, "*.go")

// Iterators (iter.Seq2[fs.File, error])
for file, err := range dir.ListDirIter(ctx, "*.jpg", "*.jpeg") {
	if err != nil {
		return err
	}
	fmt.Println(file.Name())
}

// Glob matching with path.Match syntax (always '/' separated; trailing '/' matches dirs only)
for file, err := range fs.Glob(ctx, "cmd/*/*.go") {
	if err != nil {
		return err
	}
	fmt.Println(file.Path())
}
```

### `fs.FileReader` and `fs.MemFile`

Use the `fs.FileReader` interface when a function only reads a file — both
`fs.File` and `fs.MemFile` implement it. `MemFile` is a lightweight struct
(`FileName string`, `FileData []byte`) meant to be passed by value:

```go
func process(ctx context.Context, r fs.FileReader) error { /* ... */ }

err := process(ctx, fs.File("../report.txt"))
err = process(ctx, fs.NewMemFile("hello.txt", []byte("Hello World!")))

// Buffer another FileReader or an io.Reader into memory
memFile, err := fs.ReadMemFile(ctx, fs.File("../report.txt"))
memFile, err = fs.ReadAllMemFile(ctx, reader, "in-mem-file.txt")

// Derive new MemFile values without copying FileData
renamed := memFile.WithName("renamed.txt") // replaces the full FileName
patched := memFile.WithData(newBytes)
```

A `MemFile` has no backing file system. Its `FileName` is treated as a
`/`-separated path when it contains slashes, and a trailing `/` marks it as a
directory (`IsDir() == true`, read methods return `ErrIsDirectory`).

### JSON and XML helpers

```go
type Config struct {
	Name string `json:"name" xml:"name"`
}

var cfg Config
err := fs.File("config.json").ReadJSON(ctx, &cfg)
err = fs.File("config.json").WriteJSONIndent(ctx, &cfg, "  ")
err = fs.File("config.xml").ReadXML(ctx, &cfg)
err = fs.File("config.xml").WriteXMLIndent(ctx, &cfg, "  ")

// Direct MemFile constructors
m, err := fs.NewMemFileWriteJSONIndent("config.json", &cfg, "  ")
m, err = fs.NewMemFileWriteXML("config.xml", &cfg)
```

### Standard library interop, views, and testing

```go
// Expose any go-fs directory as io/fs.FS (FS, SubFS, StatFS, ReadDirFS, ReadFileFS)
stdFS := fs.File("/srv/static").StdFS()
http.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.FS(stdFS))))

// Adapt an io/fs.FS (embed.FS, os.DirFS, zip.Reader, fstest.MapFS) as a go-fs FileSystem
err := fs.NewStdFileSystemAndRegister(embeddedTemplates, "templates")

// Confine paths to a directory of another file system (parent must stay registered)
err = fs.NewSubFileSystemAndRegister(fs.Local, "/srv/data", "data")
err = fs.File("sub://data/report.txt").WriteAllString(ctx, "...") // writes /srv/data/report.txt

// Stack a writable upper layer on a read-only base with whiteouts
err = fs.NewOverlayFileSystemAndRegister(defaultsFS, scratchMemFS, "config")

// In-memory file system for tests (thread-safe, implements nearly every optional interface)
memFS, err := fs.NewMemFileSystem(nil, fs.NewMemFile("hello.txt", []byte("hi")))
if err != nil {
	return err
}
defer memFS.Close()
if err := fs.Register(memFS); err != nil {
	return err
}
data, err := memFS.RootDir().Join("hello.txt").ReadAll(ctx)
```

`MemFileSystem` stores copies of the data it is given and `ReadAll` returns a
copy, so mutating a byte slice outside of it has no effect. Watch events are
synthesized for every mutation made through the file system API. See
[Test with MemFileSystem](docs/howto-test-with-memfilesystem.md) and
[Serve files over HTTP](docs/howto-serve-files-over-http.md).

### Optional capabilities

#### Symbolic links

Supported by `LocalFileSystem`, `MemFileSystem`, `SubFileSystem` (forwarding to
its parent), `sftpfs`, and `smbfs`; other backends return `ErrUnsupported` from
`CreateSymbolicLink`/`ReadSymbolicLink` and report `IsSymbolicLink() == false`.

```go
target := fs.File("/etc/hosts")
link := fs.File("/tmp/hosts-link")

err := link.CreateSymbolicLink(target) // must be on the same FileSystem
info, err := link.Lstat()              // info.IsSymlink == true (Stat follows the link)
resolved, err := link.ReadSymbolicLink()
```

Recursive operations never descend into a symlinked directory:
`File.ListDirInfoRecursive` (and `ListDirRecursiveFileSystem.ListDirRecursive`)
report a directory symlink with `IsSymlink: true` and `IsDir: false`, and
`File.ListDirRecursive` yields the link's `fs.File` without walking into its
target.

#### Extended attributes

Supported by `LocalFileSystem` and `MemFileSystem` (`XAttrFileSystem`); other
backends return `ErrUnsupported`. On Linux, names require a namespace prefix
such as `user.`. Use `LSetXAttr`/`LGetXAttr`/`LListXAttr`/`LRemoveXAttr` to
operate on symlinks without following them.

```go
err := file.SetXAttr("user.origin", []byte("upload"))                 // create or replace
err = file.SetXAttr("user.origin", []byte("upload"), fs.XAttrCreate)  // wraps os.ErrExist if present
err = file.SetXAttr("user.origin", []byte("import"), fs.XAttrReplace) // wraps os.ErrNotExist if absent
value, err := file.GetXAttr("user.origin")
names, err := file.ListXAttr()
err = file.RemoveXAttr("user.origin")
```

#### Watching files

Supported by `LocalFileSystem` (via `fsnotify`), `MemFileSystem`, and
`SubFileSystem` (forwarding to its parent); other backends return
`ErrUnsupported`. `fs.Event` is a bitmask checked with `HasCreate()`,
`HasWrite()`, `HasRemove()`, `HasRename()`, and `HasChmod()` (`String()` joins
active flags such as `CREATE|WRITE`).

```go
cancel, err := fs.File("/path/to/watch").Watch(func(file fs.File, event fs.Event) {
	fmt.Printf("%s: %s\n", event, file.Name())
})
if err != nil {
	return err
}
defer cancel()
```

Watches cover a directory and its direct entries (not recursive
sub-directories), invoke callbacks serially per watch on a dedicated goroutine,
and can be logged via `fs.Local.WatchEventLogger` and
`fs.Local.WatchErrorLogger` (set before calling `Watch`).

## Implementing a file system

A custom backend only needs to implement `FileSystem` (metadata, paths, `Stat`,
`ListDir`, `OpenReader`, `Close`) and, if writable, `WriteFileSystem`
(`OpenWriter`, `MakeDir`, `Remove`). Every other operation is an optional
interface with a generic fallback in `go-fs` where emulation makes sense (and
`ErrUnsupported` for backend-specific capabilities such as symlinks, extended
attributes, or watching).

Package `fsimpl` provides reusable helpers (`PathHelper`, `FileBuffer`,
`RangeReader`, `RedactURI`, and more), and `fstest.RunConformance` verifies
your backend against the full contract:

```go
func TestMyFS(t *testing.T) {
	fstest.RunConformance(t, myFS, fstest.Config{
		Name:    "My file system",
		Prefix:  "myfs://",
		TestDir: "/conformance", // an empty directory the suite may use
	})
}
```

Follow [Implement a file system](docs/tutorial-implement-a-filesystem.md),
[fsimpl reference](docs/reference-fsimpl.md), and
[fstest reference](docs/reference-fstest.md) for a step-by-step guide.

## Documentation

- **Start here:** [Getting started](docs/tutorial-getting-started.md) runs the
  same program against the local disk, memory, HTTP, and a git repository.
- **Full documentation index:** [docs/README.md](docs/README.md) organizes all
  tutorials, how-to guides, references, explanations, and backend READMEs.
- **Upgrading from v0.x:** [docs/MIGRATION_v1.md](docs/MIGRATION_v1.md).
- **API reference:** [pkg.go.dev/unger.software/go-fs](https://pkg.go.dev/unger.software/go-fs).

## License

MIT — see [LICENSE](LICENSE).
