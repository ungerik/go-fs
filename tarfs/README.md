# Tar File System

> [!IMPORTANT]
> **New import path: `unger.software/go-fs/tarfs`** since v1.0.0.
> Versions up to v1.0.0-rc.8 are `github.com/ungerik/go-fs/tarfs`. The code stays in this GitHub repository;
> replace the old path in your imports and `go.mod`.

A [go-fs](https://github.com/ungerik/go-fs) file system for tar archives,
optionally gzip-compressed (`.tar.gz`, `.tgz`): `tarfs.Reader` reads an
existing archive and `tarfs.Writer` creates a new one. The package mirrors
[zipfs](../zipfs/README.md): both follow the same rules for entry names,
duplicates, and permissions, except `zipfs` converts non-UTF-8 entry names and
`zipfs.Writer` rejects names that are not valid in a ZIP archive.

`NewReader` accepts any `fs.FileReader` (including `fs.MemFile`), while
`NewWriter` takes an `fs.File`, so archives can live on local disk, in memory,
on S3, or on any other backend.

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
    "unger.software/go-fs/tarfs"
)

func main() {
    ctx := context.Background()

    tarFS, err := tarfs.NewReader(fs.File("backup.tar.gz"), "") // "" = random ID
    if err != nil {
        log.Fatal(err)
    }
    defer tarFS.Close() // also unregisters the file system

    // Register the file system so that the fs.File values of the archive work
    if err := fs.Register(tarFS); err != nil {
        log.Fatal(err)
    }

    content, err := tarFS.RootDir().Join("etc", "hostname").ReadAllString(ctx)
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(content)

    if err := tarFS.RootDir().ListDirRecursive(ctx, func(f fs.File) error {
        fmt.Println(f.Path())
        return nil
    }); err != nil {
        log.Fatal(err)
    }
}
```

### Writing

```go
// Filenames ending in .gz or .tgz (case-insensitive) enable gzip compression
out, err := tarfs.NewWriter(fs.File("out.tgz"), "")
if err != nil {
    log.Fatal(err)
}
defer out.Close() // idempotent cleanup if an error occurs before final Close

if err := fs.Register(out); err != nil {
    log.Fatal(err)
}

if err := out.RootDir().Join("notes.txt").WriteAllString(ctx, "Hello, tar!"); err != nil {
    log.Fatal(err)
}

// Close finishes the archive, flushes gzip, and unregisters the file system
if err := out.Close(); err != nil {
    log.Fatal(err)
}
```

## How tar concepts map to the file system

- **Two directions, two types.** A tar archive is a stream that is either read
  or written, never both. `Reader` returns `fs.ErrReadOnlyFileSystem` for
  writes and `Writer` returns `fs.ErrWriteOnlyFileSystem` for reads, rather
  than claiming a file does not exist.
- **Reader.** The archive is scanned once to index its entries into a directory
  tree, and file contents are read on demand. Gzip-compressed archives are
  detected by content regardless of file name and decompressed into memory
  first (gzip streams cannot be read at arbitrary offsets). Uncompressed
  archives are opened with `OpenReadSeeker`, which buffers into memory if the
  backing file system does not support seeking (such as S3). `Exists`,
  `ReadAll`, and `ListDirRecursive` are native; everything else uses the
  generic emulation of the `fs` package.
- **Entry types.** Regular files and directories are exposed. Hard links are
  read as regular files with the content of the earlier entry they link to.
  Symbolic links, devices, and FIFOs are skipped: they do not exist in the file
  system and are omitted when extracting with `fs.CopyRecursive`.
- **Entry names.** When reading, backslashes become slashes and `..` segments
  that would escape the archive are removed (matching `archive/zip`), so no
  entry can extract outside the destination and one malformed entry never makes
  the whole archive unreadable. A later entry replaces an earlier one at the
  same path, even when one is a file and the other is a directory.
- **Writer.**
  - **Compression:** `NewWriter` enables gzip compression when the target file
    name ends in `.gz` or `.tgz` (case-insensitive).
  - **Buffering and aborts:** Each file is buffered in memory until its writer
    is closed because a tar header requires the size before the data. File
    writers implement `fs.WriteAborter`: `Abort` discards the buffered data
    without writing an entry.
  - **Native interfaces:** `Writer` implements `fs.WriteAllFileSystem`
    (`WriteAll`), `fs.TouchFileSystem` (`Touch`), `fs.MakeAllDirsFileSystem`
    (`MakeAllDirs`, which writes an entry for every missing directory), and
    `fs.ValidateNameFileSystem` (`ValidateName`). `Writer.Remove` returns
    `fs.ErrUnsupported` because entries cannot be removed from an archive being
    written.
  - **Uniqueness and name validation:** Each path can be written only once; a
    second write returns an error wrapping `os.ErrExist`. Paths containing a
    backslash (rejected for portability), a NUL byte (unsupported in tar
    headers), or invalid UTF-8 (required by PAX) return an error wrapping
    `os.ErrInvalid`. Because `Writer` implements `fs.ValidateNameFileSystem`,
    copies into it validate names before writing anything.
  - **Closing and moving:** `Close` writes the end-of-archive marker and closes
    the gzip stream — an unclosed writer produces an incomplete archive.
    `fs.Move` into a `Writer` fails up front with `fs.ErrWriteOnlyFileSystem`
    so it does not delete the source before `Close`; copy first, close the
    writer, then remove the source.
- **Permissions and times.** Written entries receive the current time and the
  passed permissions (or `tarfs.DefaultPermissions` /
  `tarfs.DefaultDirPermissions`). Read entries report the permissions and
  modification time from their header; `FileInfo.Sys` holds the `*tar.Header`.
- **URI prefix and `ID()`.** `tar://` followed by the ID passed to `NewReader`
  or `NewWriter` (or a random ID), allowing multiple archives to be registered
  simultaneously. Because there is no backing store with its own identifier,
  `ID()` returns the full prefix (`tar://<id>`) for both `Reader` and `Writer`.
  `Close` unregisters the file system.

## Testing

The tests run the go-fs conformance suite against both `Reader` and `Writer`
for uncompressed and gzip-compressed archives in a temporary directory, so they
require neither Docker nor network access.

```bash
# From the repository root
go test ./tarfs/...

# Or inside the tarfs directory
go test ./...
```

## See also

- [How to work with archives](../docs/howto-work-with-archives.md)
- [ZIP File System (`zipfs`)](../zipfs/README.md)

## License

Part of the [go-fs](https://github.com/ungerik/go-fs) project, licensed under the MIT License.
