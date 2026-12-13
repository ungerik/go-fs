# fsimpl

```go
import "unger.software/go-fs/fsimpl"
```

Helpers for writing an `fs.FileSystem`. Consumers of go-fs never need this
package; backend implementers use it so they do not re-derive path handling,
buffering, and seeking for every backend.

Everything here is used by the backends that ship with go-fs, so the helpers
are the same code paths the conformance suite already exercises.

## PathHelper

Implements the path-related methods of `fs.FileSystem` for a file system with a
URI prefix and a separator.

```go
type PathHelper struct {
    URIPrefix   string                // "s3://bucket", "file://"
    AltPrefixes []string              // extra prefixes stripped like URIPrefix
    PathSep     string                // "/" if empty
    Rooted      bool                  // paths are absolute (start with separator or volume)
    VolumeLen   func(path string) int // nil for file systems without volumes
}
```

The zero value is not usable—at minimum set `URIPrefix`.

`Rooted` is the one field worth thinking about. A rooted file system has
absolute paths starting with the separator; a non-rooted one has paths that
start with a host name.

A path is the output of `CleanPath`: cleaned, with the separator of the file
system and without the prefix. Percent-encoded characters are not decoded by
`PathHelper`—that is the job of `fs.ParseRawURI`. The URI of a path is the
prefix followed by the path escaped with `EscapeURIPath`, so a file named
`a%20b` keeps its name and its URI ends with `a%2520b`.

Methods it provides:

| Method                                                   | Returns                                                        |
| -------------------------------------------------------- | -------------------------------------------------------------- |
| `Prefix() string`                                        | `URIPrefix`                                                    |
| `PrefixAliases() []string`                               | `AltPrefixes`                                                  |
| `Separator() string`                                     | `PathSep`, or `"/"` if empty                                   |
| `CleanPath(uriParts ...string) string`                   | The joined, cleaned, prefix-stripped path                      |
| `TrimPrefix(uri string) string`                          | `uri` without the longest matching `URIPrefix` or `AltPrefixes` |
| `URI(cleanPath string) string`                           | `URIPrefix` + `EscapeURIPath(cleanPath)`                       |
| `JoinCleanURI(uriParts ...string) string`                | `URI(CleanPath(uriParts...))`                                  |
| `SplitDirAndName(filePath string) (dir, name string)`    | Parent dir and name, prefix- and volume-aware                  |
| `SplitPath(filePath string) []string`                    | Path elements without prefix and volume                        |

`URI` does not double the separator when `URIPrefix` ends with one after a
host, like `mem://id/`. A prefix that is only a scheme is followed by the whole
rooted path, so with `URIPrefix: "file://"` the URI of `/a` is `file:///a`.

`SplitDirAndName` and `SplitPath` both accept a path with or without the
prefix. The parent of a name directly below a volume root is the volume root:
`C:\a` splits into `C:\` and `a`, and `C:\` itself has an empty name.

Embedding it satisfies the path half of `fs.FileSystem` and, because
`PrefixAliases` is always present, `fs.PrefixAliasFileSystem` too; it returns
nil when `AltPrefixes` is empty, which the package treats as no aliases:

```go
type myFS struct {
    fsimpl.PathHelper
    // ...
}

func newMyFS() *myFS {
    return &myFS{PathHelper: fsimpl.PathHelper{URIPrefix: "myfs://host", Rooted: true}}
}
```

Embed it in an unexported type, or keep it in an unexported field and forward
the methods, as the built-in go-fs file systems do. Embedded in an exported
type, its fields become mutable API of that type. Methods added to `PathHelper`
never complete an optional interface of package `fs` that changes behavior, so
embedding it can't accidentally make a file system implement
`fs.HiddenFileSystem` or `fs.AbsPathFileSystem`.

File systems whose paths are URLs in escaped form, where `?` starts a query
that must not be cleaned, don't fit `PathHelper`. They implement
`fs.URIFileSystem` instead, like `httpfs`.

## RangeReader

An `io.ReadSeekCloser` and `io.ReaderAt` for remote files read with byte range
requests: HTTP `GET` with a `Range` header, object store downloads.

```go
type RangeReader struct {
    Size int64
    Open func(offset, count int64) (io.ReadCloser, error)
}
```

`Open` returns the content starting at `offset`, limited to `count` bytes if
`count` is not negative. The returned body **must be positioned at `offset`**
even if the server ignored the requested range.

Behavior:

- Sequential reads stream the body opened for the current position and never
  read beyond `Size`.
- A `Seek` to another position closes the body, so the next `Read` opens a new
  one from there.
- `ReadAt` opens a body for exactly the requested range, independent of the
  sequential position.
- A body that ends before `Size`, like after a dropped connection, is
  `io.ErrUnexpectedEOF`, not the end of the file. The next `Read` opens a new
  body from the current position.
- Reads after `Close` return `os.ErrClosed`.

Used by `webdavfs` and `azureblobfs` to implement seeking reads without
downloading the whole object.

`Open` has to check the status code: a `206 Partial Content` body starts at
`offset`, a `200 OK` means the server ignored the range and sends the whole
file, and anything else is an error, not content. This is `ExampleRangeReader`
in the package:

```go
r := &fsimpl.RangeReader{
    Size: size,
    Open: func(offset, count int64) (io.ReadCloser, error) {
        req, err := http.NewRequest(http.MethodGet, url, nil)
        if err != nil {
            return nil, err
        }
        if count < 0 {
            req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
        } else {
            req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", offset, offset+count-1))
        }
        resp, err := http.DefaultClient.Do(req)
        if err != nil {
            return nil, err
        }
        switch resp.StatusCode {
        case http.StatusPartialContent:
            return resp.Body, nil
        case http.StatusOK:
            // The server ignored the range and sends the whole file
            if _, err = io.CopyN(io.Discard, resp.Body, offset); err != nil {
                return nil, errors.Join(err, resp.Body.Close())
            }
            return resp.Body, nil
        default:
            return nil, errors.Join(fmt.Errorf("unexpected status %s", resp.Status), resp.Body.Close())
        }
    },
}
defer r.Close()
```

## FileBuffer and ReadOnlyFileBuffer

In-memory buffers that implement the `io` interfaces a file needs.

```go
func NewReadOnlyFileBuffer(data []byte, info iofs.FileInfo) *ReadOnlyFileBuffer
func NewReadOnlyFileBufferReadAll(reader io.Reader, info iofs.FileInfo) (*ReadOnlyFileBuffer, error)

func NewFileBuffer(data []byte) *FileBuffer
func NewWriteOnCloseFileBuffer(data []byte, write func(data []byte) error) *FileBuffer
```

`ReadOnlyFileBuffer` covers `io/fs.File`, `io.Reader`, `io.ReaderAt`,
`io.Seeker`, and `io.Closer`, plus `Bytes`, `Size`, and `Stat`. `FileBuffer`
embeds it and adds `Write`, `WriteAt`, `Truncate`, and `Abort`, so it satisfies
`fs.ReadWriteSeekCloser` and `fs.WriteAborter`.

After `Close` (or `Abort`), every method except `Stat`, `Bytes`, and `Size`
returns `os.ErrClosed`, like an `*os.File`, so data written after `Close` is an
error instead of being dropped silently. `Close` and `Abort` after `Close` or
`Abort` are no-ops that return nil.

`NewWriteOnCloseFileBuffer` is the one that matters for backends: it hands the
complete buffer to your `write` callback on `Close`. `Abort` discards the
buffer without calling `write`, so the package can cancel an upload that failed
midway instead of committing partial data. That is exactly how the package
emulates `OpenAppendWriter` for backends without a native append.

```go
// An append writer for a backend that can only write whole files
func (f *myFS) OpenAppendWriter(filePath string, perm fs.Permissions) (io.WriteCloser, error) {
    current, err := f.readWholeFile(filePath)
    if err != nil && !errors.Is(err, os.ErrNotExist) {
        return nil, err
    }
    buf := fsimpl.NewWriteOnCloseFileBuffer(current, func(data []byte) error {
        return f.writeWholeFile(filePath, data, perm)
    })
    _, err = buf.Seek(0, io.SeekEnd) // writes must append
    return buf, err
}
```

## ReadWriteAllSeekCloser

Random access over a backend that can only read and write whole files, such as
a ZIP archive.

```go
func NewReadWriteAllSeekCloser(
    readAll func() ([]byte, error),
    writeAll func([]byte) error,
    close func() error,
) *ReadWriteAllSeekCloser
```

It lazily reads the whole file on the first read or write and keeps every
operation in memory in a `FileBuffer`. `Close` calls `writeAll` **only if at
least one write occurred** (`Write` or `WriteAt`); reading and closing without
writing skips `writeAll`. The `close` callback is optional and releases the
underlying handle—when non-nil, it always runs on `Close` and on `Abort`, at
most once, even when nothing was modified. `Abort` discards modifications
without writing them back, implementing `fs.WriteAborter`. After `Close` or
`Abort`, every other method returns `os.ErrClosed`; repeated `Close` or `Abort`
calls return nil.

This is the fallback the package uses for `File.OpenReadWriter` when a backend
does not implement `fs.ReadWriterFileSystem`.

## Path and utility functions

Standalone helpers for when embedding `PathHelper` does not fit.

| Function                                                                               | Behavior |
| -------------------------------------------------------------------------------------- | -------- |
| `Ext(filePath, separator string) string`                                               | Extension including the dot. Unlike `path.Ext`, `separator` is a parameter; an **empty** separator searches the whole path, so dots in directory elements count too. |
| `TrimExt(filePath, separator string) string`                                           | `filePath` without the extension. For a dotfile like `"dir/.bashrc"`, `Ext` is `".bashrc"`, so `TrimExt("dir/.bashrc", "/") == "dir/"`. |
| `SplitDirAndName(filePath string, volumeLen int, separator string) (dir, name string)` | Handles trailing separators correctly, unlike `path.Split`. Returns `"."` as `dir` when there is no separator before the name, and an empty `name` at a root or volume root. The first `volumeLen` bytes are the volume (`C:\a` → `C:\`, `a`). |
| `SplitPath(filePath, separator string) []string`                                       | Elements after trimming leading and trailing separators. `nil` if nothing is left. |
| `EscapeURIPath(filePath string) string`                                                | Escapes `filePath` for a URI path: every `%` becomes `%25`, nothing else changes. |
| `UnescapeURIPath(uriPath string) string`                                               | Decodes percent-encoded characters of a URI path (inverse of `EscapeURIPath`). Invalid escapes like `50% off` return the input unchanged. |
| `MatchAnyPattern(name string, patterns []string) (bool, error)`                        | `true` if `name` matches any pattern via `path.Match`, or if `patterns` is empty. |
| `RandomString() string`                                                                | 120 random bits as a 20-character URL-safe base64 string, never starting with `-` or `_` so it can't be mistaken for a CLI flag. |
| `CheckNoBackslash(fsName, filePath, reason string) error`                              | Returns an error wrapping `os.ErrInvalid` if `filePath` contains `\`, or `nil`. |
| `ValidateNoNUL(subject, s string) error`                                               | Returns an error wrapping `os.ErrInvalid` if `s` contains a NUL byte (`\x00`), or `nil`. |

`Ext` is worth a second look because the empty-separator case is surprising:

```go
fsimpl.Ext("image.png", "/")       // ".png"
fsimpl.Ext("image.png/file", "/")  // ""            like path.Ext: last element has no dot
fsimpl.Ext("image.png/file", "")   // ".png/file"   empty separator searches the whole path
```

Notes on the validation helpers:

- **`CheckNoBackslash`** guards remote `/`-separated backends whose servers
  (such as Windows servers) may split paths on `\`, preventing names like
  `..\x` from escaping their directory. Its error message names the backend via
  `fsName` after `os.ErrInvalid` and ends with `reason`. Used by `ftpfs`,
  `sftpfs`, `webdavfs`, `smbfs`, and `onedrivefs`.
- **`ValidateNoNUL`** rejects NUL bytes in paths or entry names (which no file
  system stores and which truncate C API or protocol strings). Its message
  starts with `subject` (such as `"sftpfs path"` or `"dropboxfs name"`) after
  `os.ErrInvalid` and quotes at most 200 characters of `s`. Used by `sftpfs`,
  `webdavfs`, `dropboxfs`, and `tarfs`.

## Password redaction

```go
func RedactURI(uri string) string
func RedactAddress(address string) string
func RedactAddressWithoutScheme(address string) string
```

These return their argument for error messages and logs with the password in
the user info replaced by `xxxxx`, even when `url.Parse` rejects the input. The
`fs` package, `gitfs`, `httpfs`, `s3fs`, `sftpfs`, `ftpfs`, `smbfs`, and
`webdavfs` all use them so redaction is consistent across packages.

`RedactURI` is for URIs whose path may contain an `@` (such as a file URI). It
returns any string without `://` unchanged, and otherwise chooses where user
info ends:

1. **Normal authority:** user info ends at the last `@` of the authority. A URI
   with a username only (like `sftp://user@host/me@example.com`) keeps `@` in
   the path.
2. **Password already present in authority:** if the authority's user info
   contains a `:password`, user info extends to the **last `@` of the entire
   URI**. An unencoded `/` or `@` in a password (like
   `sftp://user:S3cr@et/Pw@host/x`, which `url.Parse` misreads as host `et`)
   can't be distinguished from an `@` in the path, so
   `sftp://user:secret@host/me@example.com` becomes
   `sftp://user:xxxxx@example.com`—error messages may lose the host, never a
   password.
3. **Invalid host or invalid/empty port:** if the authority has an invalid host
   or an invalid or empty port (like `ftp://user:secret/x@host` or
   `ftp://user:/%zz@host`), user info extends to the last `@` of the URI.
4. **Authority looks like `host:port` without user info:** if there is no `@`
   in the authority and it looks like `host:port` followed by `@` later (like
   `ftp://u:123/x@host`, which `url.Parse` reads as host `u` and port `123`),
   user info extends to the last `@` of the URI.

See the doc comment of `RedactURI` for the exact rule order.

`RedactAddress` is for a backend address rejected because it has an `@` after
the host or is not a valid URL for the backend: everything up to the last `@`
is treated as user info. It also redacts addresses without a scheme, like
`user:secret@host`. A `://` ends a scheme only after a valid scheme (a letter
followed by letters, digits, `+`, `-`, or `.`), so the password `pa://ss` in
`user:pa://ss@host` is redacted too.

`RedactAddressWithoutScheme` is for an address rejected because it lacks the
backend's scheme. Text before `://` could be a username whose password starts
with `//` (like `alice` with password `//S3cret` in `alice://S3cret@host`,
which `RedactAddress` reads as scheme `alice` and username `S3cret`). It
therefore redacts as if there were no scheme, from the first `:` to the last
`@`: `alice:xxxxx@host`. A URI with another scheme loses its username
(`ftp://user:secret@host` → `ftp:xxxxx@host`).

```go
fsimpl.RedactURI("ftp://user:secret@host/me@example.com.txt") // "ftp://user:xxxxx@example.com.txt"
fsimpl.RedactURI("ftp://user@host/me@example.com.txt")        // "ftp://user@host/me@example.com.txt"
fsimpl.RedactURI("sftp://user:S3cr@et/Pw@host/x")             // "sftp://user:xxxxx@host/x"
fsimpl.RedactURI("ftp://u:123/x@host/dir")                    // "ftp://u:xxxxx@host/dir"
fsimpl.RedactAddress("sftp://bob:a@b/c@host")                 // "sftp://bob:xxxxx@host"
fsimpl.RedactAddress("user:pa://ss@host")                     // "user:xxxxx@host"
fsimpl.RedactAddress("alice://S3cret@host")                   // "alice://S3cret@host"
fsimpl.RedactAddressWithoutScheme("alice://S3cret@host")      // "alice:xxxxx@host"
```

## Content hashing

```go
func DropboxContentHash(ctx context.Context, reader io.Reader) (string, error)
```

The Dropbox content hash algorithm. It is the value of `fs.DefaultContentHash`,
so `File.ContentHash` and `FileReader.ContentHash` return it unless you replace
that variable. The hash is always computed from the content: `ContentHash`
reads the whole file on every file system. Dropbox stores the same value in its
file metadata, so hashes computed by go-fs can be compared with the
`content_hash` that Dropbox clients and APIs report.

To use a standard hash instead, set `fs.DefaultContentHash` with
`fs.ContentHashFuncFrom`, which creates a new hash for every call:

```go
fs.DefaultContentHash = fs.ContentHashFuncFrom(sha256.New)
```

## Related

- [Implement a file system](tutorial-implement-a-filesystem.md) — these helpers in context
- [FileSystem interfaces](reference-filesystem-interfaces.md) — what to implement and what falls back
- [fstest reference](reference-fstest.md) — verify the result
