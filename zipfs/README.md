# ZIP File System

> [!IMPORTANT]
> **New import path: `unger.software/go-fs/zipfs`** since v1.0.0.
> Versions up to v1.0.0-rc.8 are `github.com/ungerik/go-fs/zipfs`. The code stays in this GitHub repository;
> replace the old path in your imports and `go.mod`.

A [go-fs](https://github.com/ungerik/go-fs) file system for ZIP archives:
`zipfs.Reader` reads an existing archive and `zipfs.Writer` creates a new one.
`NewReader` accepts any `fs.FileReader` (including `fs.MemFile`), while
`NewWriter` takes an `fs.File`, so archives can live on local disk, in memory,
on S3, or on any other backend.

The package mirrors [tarfs](../tarfs/README.md): both follow the same rules for
entry names, duplicates, and permissions, except `zipfs` converts non-UTF-8
entry names and `zipfs.Writer` rejects names that are not valid in a ZIP
archive.

This package is part of the `unger.software/go-fs` module; no separate
`go get` is needed.

## Usage

### Reading

```go
package main

import (
    "context"
    "fmt"
    "log"

    "unger.software/go-fs"
    "unger.software/go-fs/zipfs"
)

func main() {
    ctx := context.Background()

    zipFS, err := zipfs.NewReader(fs.File("archive.zip"), "") // "" = random ID
    if err != nil {
        log.Fatal(err)
    }
    defer zipFS.Close() // also unregisters the file system

    // Register the file system so that the fs.File values of the archive work
    if err := fs.Register(zipFS); err != nil {
        log.Fatal(err)
    }

    content, err := zipFS.RootDir().Join("docs", "readme.txt").ReadAllString(ctx)
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(content)

    if err := zipFS.RootDir().ListDirRecursive(ctx, func(f fs.File) error {
        fmt.Println(f.Path())
        return nil
    }); err != nil {
        log.Fatal(err)
    }
}
```

### Writing

```go
out, err := zipfs.NewWriter(fs.File("out.zip"), "")
if err != nil {
    log.Fatal(err)
}
defer out.Close() // idempotent cleanup if an error occurs before final Close

if err := fs.Register(out); err != nil {
    log.Fatal(err)
}

if err := out.RootDir().Join("docs", "readme.txt").WriteAllString(ctx, "Hello, ZIP!"); err != nil {
    log.Fatal(err)
}

// Close writes the central directory and unregisters the file system
if err := out.Close(); err != nil {
    log.Fatal(err)
}
```

`fs.Zip` and `fs.ZipMemFiles` in the root package provide shortcuts for zipping
a set of files into a byte slice without registering a file system.

## How ZIP concepts map to the file system

- **Two directions, two types.** A ZIP archive is either read or written, never
  both. `Reader` returns `fs.ErrReadOnlyFileSystem` for writes and `Writer`
  returns `fs.ErrWriteOnlyFileSystem` for reads, rather than claiming a file
  does not exist.
- **Reader.** Entries are indexed into a directory tree on open, including
  directories implied by entry paths. `Exists`, `ReadAll`, and
  `ListDirRecursive` are native; everything else uses the generic emulation of
  the `fs` package. Entries are decompressed on demand. The archive is opened
  with `OpenReadSeeker`, which buffers the archive in memory if the backing
  file system does not support seeking (such as S3).
- **Entry types.** Regular files and directories are exposed. Symbolic links,
  devices, and FIFOs are skipped: they do not exist in the file system and are
  omitted when extracting with `fs.CopyRecursive`.
- **Entry names.** When reading, backslashes become slashes and `..` segments
  that would escape the archive are removed (matching `archive/zip`'s `io/fs`
  view), so no entry can extract outside the destination. A later entry
  replaces an earlier one at the same path. For names without the ZIP UTF-8
  flag, `zipfs` uses the Info-ZIP Unicode Path extra field when its ASCII parts
  match the stored name; otherwise non-UTF-8 names (such as umlauts from older
  Windows tools) are decoded from CP-437 instead of returning raw bytes like
  `archive/zip`.
- **Writer.**
  - **Compression and buffering:** `NewWriter` compresses file entries with
    `flate.BestCompression`. Each file is buffered in memory until its writer
    is closed and then written to the archive, allowing multiple files to be
    written concurrently. File writers implement `fs.WriteAborter`: `Abort`
    discards the buffered data without writing an entry.
  - **Native interfaces:** `Writer` implements `fs.TouchFileSystem` (`Touch`),
    `fs.MakeAllDirsFileSystem` (`MakeAllDirs`), and
    `fs.ValidateNameFileSystem` (`ValidateName`). `MakeDir` writes an explicit
    directory entry so empty directories are preserved. `Writer.Remove` returns
    `fs.ErrUnsupported` because entries cannot be removed from an archive being
    written.
  - **Uniqueness and name validation:** Each path can be written only once; a
    second write returns an error wrapping `os.ErrExist`. After cleaning,
    invalid ZIP paths return an error wrapping `os.ErrInvalid`: backslashes,
    invalid UTF-8, control characters (such as NUL), bidirectional formatting
    characters (which can disguise extensions), colons (Windows drive letters),
    or names longer than 65,535 bytes. Names that only Windows cannot extract
    (such as `NUL` or `what?.txt`) are not rejected here (unlike `fs.Zip`,
    which rejects device names on Windows). Because `Writer` implements
    `fs.ValidateNameFileSystem`, copies into it validate names before writing
    anything.
  - **Closing and moving:** `Close` writes the ZIP central directory — an
    unclosed writer produces an incomplete archive. `fs.Move` into a `Writer`
    fails up front with `fs.ErrWriteOnlyFileSystem` so it does not delete the
    source before `Close`; copy first, close the writer, then remove the
    source.
- **Permissions and times.** Written entries receive the current time and the
  passed permissions (or `zipfs.DefaultPermissions` /
  `zipfs.DefaultDirPermissions`). Read entries report the stored permissions
  and modification time; `FileInfo.Sys` holds the `*zip.FileHeader`.
- **URI prefix and `ID()`.** `zip://` followed by the ID passed to `NewReader`
  or `NewWriter` (or a random ID), allowing multiple archives to be registered
  simultaneously. Because there is no backing store with its own identifier,
  `ID()` returns the full prefix (`zip://<id>`) for both `Reader` and `Writer`.
  `Close` unregisters the file system.

## Testing

The tests run the go-fs conformance suite against both `Reader` and `Writer` in
a temporary directory, so they require neither Docker nor network access.

```bash
# From the repository root
go test ./zipfs/...

# Or inside the zipfs directory
go test ./...
```

## See also

- [How to work with archives](../docs/howto-work-with-archives.md)
- [Tar File System (`tarfs`)](../tarfs/README.md)

## License

Part of the [go-fs](https://github.com/ungerik/go-fs) project, licensed under the MIT License.
