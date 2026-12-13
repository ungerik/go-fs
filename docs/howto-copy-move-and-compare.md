# How to copy, move and compare files

Move data between any two file systems — local to S3, SFTP to memory, ZIP to
disk — and check whether two files or directories hold the same content.

## Prerequisites

- `unger.software/go-fs` in your `go.mod`
- The backends you are using imported and registered, see
  [Connect a remote backend](howto-connect-a-remote-backend.md)

## Copy a single file

```go
err := fs.CopyFile(ctx, src, dest)
```

`src` is a `fs.FileReader`, so it can be a `File` on any backend or a
`MemFile`. `dest` is a `File`.

```go
err := fs.CopyFile(ctx, fs.File("/srv/report.pdf"), fs.File("s3://bucket/reports/report.pdf"))
err = fs.CopyFile(ctx, fs.NewMemFile("notes.txt", data), fs.File("sftp://user@host/tmp/notes.txt"))
```

The rules for the destination:

- **A destination that is an existing directory** receives a file with the
  source's base name. `fs.CopyFile(ctx, src, fs.File("/srv/out/"))` writes
  `/srv/out/report.pdf`.
- **An existing file is replaced.** An existing directory at the path of the
  copy returns an `fs.ErrIsDirectory` error.
- **Missing destination directories are created.** You do not need
  `MakeAllDirs` first.
- **A failed upload commits nothing.** When reading the source fails or the
  context is canceled, a destination writer that implements `fs.WriteAborter`,
  like an S3, Azure, Dropbox, OneDrive, WebDAV or FTP upload, is aborted, so no
  partial data replaces an existing file. Local, in-memory, SFTP and SMB files
  are written in place, so a failed copy can leave them partial.

When source and destination are on the same file system and it implements
`CopyFileSystem`, the copy runs server-side — S3, Azure, Dropbox, OneDrive, and WebDAV
never move bytes through your process. Copying a file onto itself is always a
no-op, preventing accidental self-truncation.

When copying between two `File`s with no explicit permissions, the source's
read, write, and execute bits are copied. Setuid, setgid, and sticky bits are
never copied; pass them explicitly as `perm` if the copy needs them. A source
on a read-only file system (such as an upload, embedded file, or archive entry)
lacks write permissions because of its file system, so its copy also receives
the owner's write permission.

### Edge cases and safety guarantees for `CopyFile`

- **Same-file detection across wrappers and links:** Self-copy is a no-op
  compared by path across every file system, including through a
  `SubFileSystem` or the active layer of an `OverlayFileSystem`. On local disk,
  another path to the same file (via a symbolic link or hard link) is also
  detected as a no-op. Within another file system that supports symbolic links
  (such as `sftpfs` or `smbfs`), an existing destination is compared with all
  links resolved, so symlinks to the file or through a linked parent directory
  are no-ops too.
- **Ambiguous aliases on remote backends without native copy:** Within a
  non-local file system that lacks native `CopyFile` (`sftpfs`, `smbfs`,
  `ftpfs`), a hard link or case-variant spelling cannot be distinguished from a
  different file. When the destination has the same size, modification time,
  and permissions as the source, `CopyFile` writes to a new file in the
  destination directory and replaces the target, so the source is never
  truncated. This requires create, rename, and remove permissions in that
  directory, and the replaced file receives the owner and permissions of a
  newly created file.
- **Concurrency assumption:** Destination checks happen by path before opening
  the destination, so they assume no other process alters the destination
  during the copy.

### Reuse the buffer in a loop

`CopyFile` allocates a 4 MiB buffer per call. When copying many files, allocate
it once and pass it to `CopyFileBuf`, like `io.CopyBuffer`:

```go
buf := make([]byte, 4<<20)
for _, src := range sources {
    err := fs.CopyFileBuf(ctx, src, destDir.Join(src.Name()), buf)
    if err != nil {
        return err
    }
}
```

An empty or nil `buf` makes `CopyFileBuf` allocate one, like `CopyFile`.

## Copy a directory tree

```go
err := fs.CopyRecursive(ctx, srcDir, destDir)
```

Filter by file name — the patterns apply to the **name** of files and
symbolic links, not the whole path, and sub-directories are always copied:

```go
err := fs.CopyRecursive(ctx, fs.File("/srv/data"), fs.File("s3://bucket/backup"), "*.json", "*.yaml")
```

`CopyRecursive` creates the destination directory if it does not exist and
merges into it if it does: a source file replaces a file at the same path,
a file over a directory returns `fs.ErrIsDirectory`, and a directory over a
file returns `fs.ErrIsNotDirectory`. One buffer is reused for all files; files
receive permissions like `CopyFile` and directories receive the destination's
defaults.

### Edge cases and safety guarantees for `CopyRecursive`

- **Destination symlink protection:** The destination root itself may be a
  symbolic link to a directory, but links *below* it are never written through
  (which could write outside the destination). Writing a file or directory over
  an existing symbolic link fails with an error wrapping `os.ErrExist`
  (`fs.ErrAlreadyExists`) naming the link — for example, when a second copy
  meets a symlink created by an earlier copy where the source is now a
  directory, or on case-insensitive disks (macOS, Windows) when a source entry
  and a destination symlink differ only in case. Checks run by path before
  writing, so this holds as long as no other process creates a symlink between
  the check and the write.
- **No copying into a descendant:** Copying a directory into one of its own
  sub-directories fails with an error wrapping `os.ErrInvalid`. This holds on
  every file system (including through a `SubFileSystem` or into either layer of
  an `OverlayFileSystem`), and for local directories also through a symbolic
  link to a parent directory or a bind mount. On non-local file systems (and
  `SubFileSystem`s over them), a destination below a possible case or Unicode
  normalization variant of the source (such as `DIR/sub` for `dir`) is also
  refused with `os.ErrInvalid` if `Stat` sees a directory with the same
  modification time, permissions, and listed entries.
- **Up-front name validation:** A file system that restricts certain names (for
  example, `zipfs.Writer` rejects colons and `s3fs` rejects backslashes)
  implements `fs.ValidateNameFileSystem`. `CopyFile`, `CopyRecursive`, and
  `Move` into such a backend — including through a `SubFileSystem` or
  `OverlayFileSystem` — validate every new file, link, directory, and missing
  parent directory name before writing anything, failing with `os.ErrInvalid`.
  Copies or moves within the same file system keep existing names.
- **Symbolic links in the source tree:**
  - *Link passed as `srcDir`:* Followed — its target directory is copied.
  - *Link to a file:* Followed — the destination gets a regular file with the
    target's content and permissions.
  - *Link to a directory (within the same `SymbolicLinkFileSystem`):* Never
    followed (matching `filepath.WalkDir`, preventing cycles or copying `/`).
    Copied as a link with its target stored verbatim, replacing a file or link
    at the same destination path (`LocalFileSystem`, `MemFileSystem`, `sftpfs`,
    `smbfs`, or a `SubFileSystem` of one).
  - *Link to a directory (across file systems or when unsupported):* Never
    copied across different file system instances — including between two
    `MemFileSystem`s or between a `SubFileSystem` and its parent — because the
    same target can escape the destination under another root, path-resolution
    order (for example, `a/b/sub -> ../..` with `a/b/x -> sub/../../..`), case
    sensitivity, or path separator. Before writing anything, `CopyRecursive`
    lists the source tree to detect directory symlinks and fails with an error
    wrapping `errors.ErrUnsupported` naming the link.

This is how you extract an archive, seed a `MemFileSystem` from disk, or sync a
directory to an object store:

```go
zipFS, err := zipfs.NewReader(fs.File("archive.zip"), "")
if err != nil {
    return err
}
defer zipFS.Close()
err = fs.Register(zipFS)
if err != nil {
    return err
}

err = fs.CopyRecursive(ctx, zipFS.RootDir(), fs.File("/srv/extracted"))
```

## Move and rename

```go
err := fs.Move(ctx, source, destination)
err = source.MoveTo(ctx, destination) // same thing as a method
```

`Move` handles both files and directories, and it works **across** file
systems:

- Same file system: the native `Move` if the backend has one, otherwise copy
  then delete.
- Different file systems: copy then delete.
- A `SubFileSystem` and its parent that is not local: the native `Move` of
  the parent if it has one, which renames on the server, except for
  a symbolic link, which is handled like between different file systems.

The source is only deleted after the copy completely succeeded, so a failed or
canceled copy never loses the source. A write-only destination, like a
`zipfs` or `tarfs` writer, is an error wrapping `fs.ErrWriteOnlyFileSystem`
before anything is copied, because the archive is only written by `Close`,
after `Move` would have removed the source.

The destination rules:

| Destination        | Result                                                          |
| ------------------ | --------------------------------------------------------------- |
| missing            | the source is moved there                                       |
| existing directory | the source is moved **into** it, keeping its name               |
| existing file      | replaced, like by `os.Rename`; a directory source is an `fs.ErrIsNotDirectory` |

After an existing directory resolved to "into it", the path inside it is
checked with the same rules, and a directory that is already there under the
source's name is an error wrapping `os.ErrExist` (`fs.ErrAlreadyExists`): it is
never merged or deleted. A local destination that is the source itself under
another spelling of its name, like `/data/Reports` for the directory
`/data/reports` on a case-insensitive disk, is no directory to move into:
the source is renamed, like by `LocalFileSystem.Move`.

### Edge cases and safety guarantees for `Move`

- **Moving a file onto itself is a no-op** returning `nil`, which prevents the
  copy-then-delete fallback from destroying the file. This applies by path on
  every file system (including across `SubFileSystem`s of the same parent).
  - *Local aliases and case renames:* The fallback also compares local paths as
    files, so two paths to the same file via bind mounts (such as
    `docker run -v /data:/a -v /data:/b`), a symlinked parent directory, a
    `SubFileSystem`, or the local layer of an `OverlayFileSystem` are no-ops
    too — unless the names in the same directory differ only in case, in which
    case the file is renamed like `LocalFileSystem.Move`.
  - *Hard links and normalization:* `LocalFileSystem.Move` onto another hard
    link of the same file removes the source link (like any rename), and a
    destination matching the source's own directory entry (case or Unicode
    normalization on macOS) renames the file; neither removes the only link.
    Because copy-then-delete cannot tell those apart without renaming, it
    refuses moves onto another hard link with `os.ErrInvalid`.
  - *`OverlayFileSystem` limits:* Moving a base-layer entry to its own path in
    the upper layer returns `os.ErrInvalid` (removing the source would remove
    the copy), as does a case-only rename through an `OverlayFileSystem`
    (which supports only one casing per name).
- **Moving a symbolic link onto its target is refused** with `os.ErrInvalid`
  (like `mv` reporting "are the same file"), so the link cannot replace the
  file and end up pointing to itself.
  - Applies on `LocalFileSystem`, `MemFileSystem`, native `Move` of `sftpfs`
    and `smbfs`, copy-then-delete, and local layers of an `OverlayFileSystem`
    (even when the local disk resolves a link differently from the overlay,
    such as `../layer/file` or `File` for `file` on a case-insensitive disk).
  - Only a local file with additional hard links keeping it alive is replaced
    by the link. On Windows, SFTP, and SMB — where the link count is not
    reported — the move is always refused.
  - On non-local file systems without native `Move` (including through a
    `SubFileSystem` or `OverlayFileSystem`), copy-then-delete also refuses
    destinations reached via a parent-directory symlink (such as an overlay
    over `sftpfs`/`smbfs`) or destinations that may be a case or Unicode
    normalization variant matching the source's size, modification time, and
    permissions (for example, Cloudflare R2 behind `s3fs`). Standalone `sftpfs`
    and `smbfs` rename on the server instead, which distinguishes aliases from
    distinct files.
- **The root directory of a `SubFileSystem` is never moved:** `Move` fails
  before copying with `os.ErrInvalid`, even across file systems.
- **Moving a directory into itself or a descendant is refused** with
  `os.ErrInvalid` (like `os.Rename`), including through a `SubFileSystem`, into
  either layer of an `OverlayFileSystem`, or through a local alias path. On
  non-local file systems without native `Move` (and through `SubFileSystem`s),
  copy-then-delete also refuses moving onto or below a possible case or Unicode
  normalization variant of the source (for example, `DIR` or `DIR/sub` for
  `dir`) when `Stat` reports a directory with matching modification time,
  permissions, and entries — even if it happens to be another identical-looking
  empty directory.
- **Symbolic links are moved, not their targets:**
  - *Within one `SymbolicLinkFileSystem`:* A link stays a link and replaces an
    existing file or link at the destination. An `OverlayFileSystem` (which
    cannot create links) copies the file a link points to. A symlink at the
    destination is replaced (not its target) and restored if the copy fails.
  - *Across file systems:* A link to a file is followed (the target file is
    copied, and only the source link is deleted). A link to a directory —
    either as the moved source itself or inside a moved directory — is never
    copied across file systems and fails before copying with
    `errors.ErrUnsupported` naming the link.
  - *Concurrency assumption:* Destination symlink checks run by path before
    writing and assume no other process alters the destination during the move.

### Rename in place

To rename a file or directory without moving between directories:

```go
renamed, err := file.Rename(ctx, "new-name.txt")
renamed, err = file.Renamef(ctx, "report-%d.pdf", year)
```

`Rename` takes a context because a backend without a native move copies the
file. An existing file with the new name is replaced; an existing directory
returns an error wrapping `os.ErrExist`. `Rename` rejects names that are empty,
`.`, `..`, or contain a slash or separator with `os.ErrInvalid` — use `Move` to
change directories. It also rejects names that the local file system would map
to a different entry (such as `report.` on Windows) as well as any name
rejected by `fs.ValidateNameFileSystem`.

## Remove

```go
err := file.Remove()                          // one file or empty directory
err = dir.RemoveRecursive(ctx)                // directory and everything in it
err = dir.RemoveDirContents(ctx, "*.tmp")     // files in it, keep the directory and sub-directories
err = dir.RemoveDirContentsRecursive(ctx)     // everything in it, keep the directory
```

`Remove` of a non-empty directory is an error matching
`errors.Is(err, fs.ErrDirectoryNotEmpty{})`.

For "delete if present", `fs.RemoveFiles` already skips missing files:

```go
err := fs.RemoveFiles(fileA, fileB)
```

Or wrap a single call:

```go
err := fs.RemoveErrDoesNotExist(file.Remove())
```

The method expression `fs.File.Remove` is a callback for the listing methods:

```go
err := dir.ListDir(ctx, fs.File.Remove, "*.tmp")
```

## Compare files

**Same file?** A pure path comparison, no I/O:

```go
if fs.SameFile(a, b) {
    fmt.Println("same file")
}
```

True when both resolve to the same file system and the same clean path.

**Same content?**

```go
identical, err := fs.IdenticalFileContents(ctx, fileA, fileB, fileC)
```

Takes two or more `FileReader`s; fewer is an error. It short-circuits: a
missing file is an error, and differing sizes return `false` without reading
anything. Files up to 16 MiB are compared byte by byte in memory; larger ones
are compared by content hash so a big comparison does not exhaust RAM.

**Same directory?**

```go
identical, err := fs.IdenticalDirContents(ctx, dirA, dirB, true) // recursive
```

Compares the files of both directories by name, size, and content. With
`recursive == false`, sub-directories are ignored entirely. Directory sizes are
not compared because they differ between file systems.

## Content hashes

```go
hash, err := file.ContentHash(ctx)
data, hash, err := file.ReadAllContentHash(ctx) // one pass
```

The default is the Dropbox content hash algorithm, the value Dropbox stores as
`content_hash` in its file metadata. The hash is always computed from the
content, on every file system. To use a standard hash, replace it once at
startup:

```go
fs.DefaultContentHash = fs.ContentHashFuncFrom(sha256.New)
```

`ContentHashFuncFrom` creates a new hash for every call, so the function can be
used concurrently. Every file compared must use the same function, so set it
before any hashing and do not change it at runtime.

Find a file by hash in a slice:

```go
i, err := fs.ContentHashIndex(ctx, files, hash) // -1 if not found
```

## Verification

```go
identical, err := fs.IdenticalDirContents(ctx, srcDir, destDir, true)
if err != nil {
    return err
}
if !identical {
    return errors.New("copy did not reproduce the source tree")
}
```

## Troubleshooting

**`file is not a directory`** from `CopyRecursive` or `Move` — a directory is
copied or moved onto an existing file. Remove the file or pick another path.

**`file already exists`** from `Move` or `Rename` — the final path is an
existing directory: the new name of `Rename`, or the source's name inside the
destination directory of `Move`. A move never merges into or deletes a
directory; remove it first or pick another name.

**A failed move left a partial copy at the destination** — `Move` deletes the
source only after the copy succeeded, so the source is untouched. Remove the
partial copy before you retry: a directory at the destination would make the
retry move the source into it.

**Copying to S3 is slow for many small files** — each is a separate request.
`CopyRecursive` is sequential by design; parallelize at your call site if the
backend tolerates it.

**`ContentHash` downloads the whole file** — this is expected, as the hash is
computed from the content on every backend. Compare sizes first, which is what
`IdenticalFileContents` already does.

**Two files hash differently after a copy** — you changed
`fs.DefaultContentHash` between the two calls. Set it once at startup.

## Related

- [Connect a remote backend](howto-connect-a-remote-backend.md)
- [Work with archives](howto-work-with-archives.md)
- [FileSystem interfaces](reference-filesystem-interfaces.md) — which backends copy and move natively
- [Errors](reference-errors.md)
