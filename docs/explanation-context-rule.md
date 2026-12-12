# The context rule

> A method takes a `context.Context` as its first parameter **only if it can
> take long.**

That is the whole rule. This document explains what "can take long" means
here, why the alternative designs were rejected, and what the rule costs.

## The problem

go-fs has one API over the local disk and over S3, SFTP, WebDAV and Dropbox.
Those have wildly different latency profiles, and the naive responses to that
are both bad:

**Put a `ctx` on every method.** Now `file.Name()`, `file.Ext()` and
`file.Dir()` take a context. Path manipulation is pure string work that cannot
block on anything, so every one of those parameters is noise. Worse, it makes
`File` unusable in the places its string-ness is supposed to shine: you cannot
write `files[i].Name() < files[j].Name()` in a sort comparator, and you cannot
implement `fmt.Stringer`.

**Put a `ctx` on no method.** Now a `ReadAll` over a 2 GB object on a stalled
S3 connection cannot be canceled, and a `ListDir` over a directory with a
million entries runs to completion after the caller has given up.

Both are worse than drawing a line. The question is where.

## The approach

The line is drawn at **I/O that transfers content or enumerates a remote
listing, plus dialing a connection.** Concretely:

**Takes a context:**

| Category                  | Methods                                            |
| ------------------------- | -------------------------------------------------- |
| Reading & writing content | `ReadAll`, `ReadAllString`, `ReadAllContentHash`, `WriteAll`, `WriteAllString`, `Append`, `AppendString`, `Truncate`, `ContentHash`, `fs.ReadAll`, `fs.WriteAll`, `fs.ReadHeader`, `fs.ReadHeaderString` |
| JSON & XML                | `ReadJSON`, `ReadXML`, `WriteJSON`, `WriteJSONIndent`, `WriteXML`, `WriteXMLIndent` |
| Directory listing         | `ListDir`, `ListDirInfo`, `ListDirRecursive`, `ListDirInfoRecursive`, `ListDirMax`, `ListDirRecursiveMax`, `ListDirIter`, `ListDirRecursiveIter`, `Glob`, `fs.Glob` |
| Recursive removal         | `RemoveRecursive`, `RemoveDirContents`, `RemoveDirContentsRecursive` |
| Copying, moving & comparing | `MoveTo`, `Rename`, `Renamef`, `fs.Move`, `fs.CopyFile`, `fs.CopyFileBuf`, `fs.CopyRecursive`, `fs.IdenticalFileContents`, `fs.IdenticalDirContents` |
| Dialing                   | `sftpfs.Dial`, `ftpfs.Dial`, `smbfs.Dial`, `webdavfs.New`, `azureblobfs.New`, `dropboxfs.New`, `onedrivefs.New`, `gitfs.New`, `s3fs.NewLoadDefaultConfig`, the `EnsureRegistered` functions, … |

**Does not take a context:**

| Category                        | Methods                                            |
| ------------------------------- | -------------------------------------------------- |
| Paths                           | `Name`, `Dir`, `DirAndName`, `Path`, `URI`, `RawURI`, `Ext`, `Join`, `Joinf`, `AbsPath`, `RelPathOf`, `VolumeName`, … |
| Metadata                        | `Stat`, `Lstat`, `Info`, `Size`, `Exists`, `IsDir`, `IsHidden`, `Modified`, `Permissions`, `CheckExists`, `CheckIsDir` |
| Open                            | `OpenReader`, `OpenWriter`, `OpenAppendWriter`, `OpenReadWriter`, `OpenReadSeeker` |
| Streaming                       | `ReadFrom`, `WriteTo` — these are `io.ReaderFrom` / `io.WriterTo`, whose signatures the standard library fixes |
| Single-entry ops                | `Remove`, `MakeDir`, `MakeAllDirs`, `Touch`        |
| Ownership, links, xattrs, watch | `User`, `SetUser`, `Group`, `SetGroup`, `SetPermissions`, `CreateSymbolicLink`, `ReadSymbolicLink`, `GetXAttr`, `SetXAttr`, …, `Watch` |

`Rename` is on the context side although it renames a single entry: on a
backend without a native move it copies the data and removes the original,
and that copy scales with the file size. For the same reason the implementer
interfaces `MoveFileSystem.Move` and `TruncateFileSystem.Truncate` take a
context.

## Why open methods don't take a context

This is the line's least obvious placement, so it deserves the argument.

`File.OpenReader` returns an `fs.ReadCloser` (an alias for `io/fs.File`, which
adds `Stat()` to `io.ReadCloser`), while `FileSystem.OpenReader` returns an
`io.ReadCloser`. Either way, the transfer happens in the caller's `Read` calls,
not inside `Open`. A context passed to `Open` would either be ignored after it
returns — a lie — or would have to be stashed in the reader and consulted on
every `Read`, which is exactly what `io.Reader` implementations are not
supposed to do.

The honest interface is: open without a context, and cancel by closing.

```go
r, err := file.OpenReader()
if err != nil {
    return err
}
defer r.Close()

// Cancel by closing from another goroutine, or use ReadAll(ctx)
// if you want context cancellation for the whole transfer.
```

If you want context cancellation over a whole read, `ReadAll(ctx)` is the
method that offers it. That is the trade the rule makes explicit: streaming
gives you back-pressure, `ReadAll` gives you cancellation.

## Why metadata doesn't take a context

`Stat` does hit the network on a remote backend, so this is the rule's
genuinely debatable edge.

It is excluded because `Size()`, `Exists()`, `IsDir()` and `Modified()` are the
methods that make `File` pleasant, and they cannot return an error at all —
`Size()` returns `0` for a missing file, `Exists()` returns `false`. Adding a
context to methods that swallow their errors would suggest a control the caller
does not really have. A stat is also a small, bounded round trip, not a
transfer whose duration scales with file size.

When you need the error, `Stat()` and `CheckExists()` return one. When you need
cancellation around a batch of metadata calls, check `ctx.Err()` in your own
loop.

## What this costs

**A stalled `Stat` cannot be canceled.** On an unresponsive SFTP server,
`file.Size()` blocks for the connection's timeout. Mitigation: backends set
their own dial and operation timeouts, and `sftpfs` detects a dead connection
with keep-alive requests and reconnects.

**gitfs downloads content for `Stat` and `OpenReader`.** git can't return the
size of a file without its content, so `Stat` of a gitfs file on a server
other than github.com downloads the file, and `OpenReader` downloads the whole
file before it returns. `Stat`, `Exists`, and `OpenReader` do not take a
context, so they are bounded by `gitfs.Options.Timeout` (default
`gitfs.DefaultTimeout`) and canceled by closing the file system. Use
`ReadAll(ctx)` or a listing with a context when per-call cancellation matters.

**You have to know which side of the line a method is on.** The rule is
learnable but not derivable from the method name alone — `Remove` takes no
context, `RemoveRecursive` does. The mnemonic that actually works: *does the
work scale with the amount of data?* Removing one entry does not; removing a
tree does.

**Two ways to read a file.** `ReadAll(ctx)` and `OpenReader()` differ in more
than convenience, and a caller who wants both streaming and cancellation has to
close the reader themselves.

## Trade-offs

| Chosen                                         | Given up                                |
| ---------------------------------------------- | --------------------------------------- |
| `Name()`, `Size()` and friends stay pure       | Canceling a stalled metadata call       |
| `File` works in comparators and `fmt.Stringer` | A uniform "every method takes ctx" rule |
| Open returns `fs.ReadCloser` (`io/fs.File`)    | Context cancellation on streaming reads |
| Cancelable reads, writes and listings          | A single way to read a file             |

## Alternatives considered

**Context on every method.** Rejected: it breaks `fmt.Stringer`, sort
comparators and every place a `File` is used as a plain value, in exchange for
cancellation on operations that cannot block long enough to matter.

**Context-carrying `File` values** (`file.WithContext(ctx).ReadAll()`).
Rejected because it destroys the property the type exists for: a `File` that
carries a context is no longer a string, cannot be `const`, and no longer
marshals for free. See [Why File is a string](explanation-the-file-type.md).

**`*Context` twins for every method** (`ReadAll` and `ReadAllContext`).
This is what go-fs v0.x did. It doubled the API surface, and in practice the
non-context variant was the one people reached for, which meant the cancelable
path was the one nobody used. v1.0 removed the twins and gave the context to
the method that needed it. See [Migrating to v1.0](MIGRATION_v1.md).

## Related

- [Why File is a string](explanation-the-file-type.md)
- [Migrating to go-fs v1.0](MIGRATION_v1.md) — the mechanical rename from the `*Context` twins
- [FileSystem interfaces](reference-filesystem-interfaces.md) — the same rule on the implementer side
