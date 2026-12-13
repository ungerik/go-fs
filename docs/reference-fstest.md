# fstest

```go
import "unger.software/go-fs/fstest"
```

The conformance suite that every go-fs backend must pass, plus the mock file
systems the repository's own tests use. The package depends only on the
standard library and go-fs itself.

Point `RunConformance` at your `fs.FileSystem` and it verifies the whole
contract: metadata, paths, reading, listing, writing, every optional interface,
the overwrite semantics of moving and copying, and error behavior. It checks
content, not just existence.

For a task-oriented walk-through, see
[Run the conformance suite](howto-run-the-conformance-suite.md).

## Compatibility

The API of the package is stable, while the suite is not frozen: minor versions
of go-fs may add checks when the contract of `fs.FileSystem` is clarified or a
gap in the suite is found, so a file system that passed may fail after an
update. Use `Config.Skip` to opt out of a new check temporarily until the file
system is updated.

## RunConformance

```go
func RunConformance(t *testing.T, fileSystem fs.FileSystem, cfg Config)
```

```go
func TestMyFS(t *testing.T) {
    fstest.RunConformance(t, myFS, fstest.Config{
        Name:    "My file system",
        Prefix:  "myfs://",
        TestDir: "/conformance",
    })
}
```

`RunConformance` registers the file system for the duration of the test if it
is not registered already, and unregisters it again in a `t.Cleanup`. That is
required because the high-level `File` API resolves a `FileSystem` through the
global registry.

A writable file system must implement `fs.WriteFileSystem`; the suite fails
immediately if `ReadableWritable` reports `writable == true` and it does not.

## Config

```go
type Config struct {
    Name           string
    Prefix         string
    TestDir        string
    Seed           Seed
    NoDirectories  bool
    SkipClose      bool
    PermissionMask fs.Permissions
    HardLink       func(existingPath, newPath string) error
    Skip           func(testName string) bool
}
```

| Field            | Meaning |
| ---------------- | ------- |
| `Name`           | Expected result of `FileSystem.Name`. Not checked if empty. |
| `Prefix`         | Expected result of `FileSystem.Prefix`. Not checked if empty. |
| `TestDir`        | **Required.** File system path, without prefix, that the suite works in. For a writable file system it must be empty and either exist or have an existing parent; the suite creates the seed and its own files below it and removes them afterward. `WriteSeed` removes the work directory of an earlier run that ended before its `Cleanup` sub-test and fails on any other entry that is not part of the seed, also one inside a seed directory, before it writes or removes anything. For a read-only file system it must already contain exactly the seed tree. |
| `Seed`           | The tree the suite expects or creates. Uses `DefaultSeed()` if nil. |
| `NoDirectories`  | Set for read-only file systems without a directory concept (`httpfs`): `Stat` of `TestDir`, directory listings, and directory error checks are skipped. Write checks require directories. |
| `SkipClose`      | Keeps the suite from calling `Close` at the end. |
| `PermissionMask` | Permission bits the file system actually stores. `SetPermissions` is only checked for these bits. Zero means all bits. SMB shares keep only a read-only flag, so their mask is `fs.UserWrite`. |
| `HardLink`       | Creates another hard link of a file given two paths of the file system. Set for backends whose files can have hard links (such as `sftpfs` or `smbfs` on a server with a local disk) so `Aliases` copies and moves onto another hard link of the source. Nil skips those checks. |
| `Skip`           | Called with the name of every sub-test before it runs, relative to the test calling `RunConformance` (`"Close"`, `"Rename/Overwrite"`). Returning true skips that sub-test and everything below it. Nil runs everything. |

An empty `TestDir` fails the test immediately.

```go
fstest.RunConformance(t, myFS, fstest.Config{
    TestDir: "/conformance",
    // Until the next release fixes the overwrite semantics of Rename
    Skip: func(name string) bool { return name == "Rename/Overwrite" },
})
```

## Seed

```go
type Seed map[string][]byte
```

Keys are slash-separated paths relative to `TestDir`; values are file contents.
Directories are implied by the paths.

```go
func DefaultSeed() Seed // used when Config.Seed is nil
```

```go
Seed{
    "hello.txt":          []byte("Hello, World!"),
    "empty.txt":          nil,
    ".hidden.txt":        []byte("hidden"),
    "100%25 a%20b.txt":   []byte("escaped name"),
    "sub/nested.txt":     []byte("nested content"),
    "sub/deeper/leaf.md": []byte("# leaf"),
}
```

`DefaultSeed` includes an empty file, a hidden file, a file whose name looks
percent-encoded (it must keep that name; `100% a b.txt` is a different file),
and two levels of sub-directories to exercise listing and recursion.

```go
func FlatSeed() Seed // DefaultSeed without the sub-directories
```

Use `FlatSeed` for file systems that only support a single directory level.

You can also pass your own:

```go
fstest.RunConformance(t, myFS, fstest.Config{
    TestDir: "/conformance",
    Seed: fstest.Seed{
        "a.txt":     []byte("a"),
        "dir/b.txt": []byte("b"),
    },
})
```

The suite derives every name it reads from the seed, so any tree works,
including an empty one. Checks needing an existing file use the first file by
name with content in the shallowest directory; relative path checks use the
first file in the deepest directory. Write checks create their own files in a
work directory below `TestDir`: `fstest-work`, or `fstest-work-1`, etc., if the
seed already has a top-level entry with that name.

## Sub-tests

Every check is a named sub-test (listed below in execution order), so
`go test -run` can select one, `Config.Skip` can skip one, and a failure names
the contract that broke.

When the deadline of the test binary (`go test -timeout`) leaves less time
than the longest top-level sub-test so far took plus a reserve, the suite
skips the remaining top-level sub-tests except `Cleanup` and `Close` and fails
with an error asking for a longer `-timeout`. The reserve is a tenth of the
time the deadline left when the suite started, at most one minute, so a fast
suite also passes with a short `-timeout`. The check is an estimate: a
sub-test that takes longer than the longest one before it plus the reserve
still runs out of time. If `WriteSeed` was skipped, by
the deadline or by `Config.Skip`, `Cleanup` removes only the suite's work
directory, because only `WriteSeed` checks that `TestDir` holds only the
suite's entries.

| Sub-test         | Runs when                                                  | Checks |
| ---------------- | ---------------------------------------------------------- | ------ |
| `Metadata`       | always                                                     | `ID`, `Prefix`, `Name`, `String`, `Separator`, `ReadableWritable`, `RootDir` |
| `Paths`          | always                                                     | `CleanPath`, derived path methods, escaped names, prefix aliases, boundary matching, and `fs.ParseRawURI` round-trips |
| `PathInterfaces` | always                                                     | `URIFileSystem`, `VolumeName`, `AbsPath`, and `FileHelpers`; see details below |
| `WriteSeed`      | writable                                                   | Creates the seed tree |
| `ReadSeed`       | readable                                                   | Reads the seed through the `FileSystem` methods |
| `ReadErrors`     | readable                                                   | `NotExist` (`os.ErrNotExist` from `Stat`, `OpenReader`, `ReadAll`, `ListDir`), `ListFile`, `IsDirectory` (`fs.ErrIsDirectory`) |
| `ListDir`        | readable, `!NoDirectories`                                 | Listing, patterns, callback error, `ListDirMax`, `ListDirRecursive`, and URIs of listed files |
| `FileAPI`        | readable                                                   | High-level `File` read API, `iotest.TestReader`, and reads past EOF on `OpenReadSeeker` |
| `ListingHelpers` | readable, `!NoDirectories`                                 | `File.ListDirInfo`, `ListDirRecursiveIter`, `ListDirRecursiveMax`, `Glob`, `testing/fstest.TestFS` of `File.StdFS`, `File.StdDirEntry` |
| `Hidden`         | readable, `fs.HiddenFileSystem`                            | `IsHidden` agrees with `FileInfo.IsHidden` from `Stat` |
| `Lstat`          | readable, `fs.SymbolicLinkFileSystem`                      | `Lstat` on the seed and on a missing path |
| `Canceled`       | readable (write checks when also writable)                 | Context-taking methods (`ListDir`, `ReadAll`, `File.ReadAll`, …, plus `WriteAll`, `Move`, `File.Rename`, `fs.CopyFile`, … when writable) return `context.Canceled` and change nothing; skipped on write-only file systems |
| `WriteOnly`      | not readable                                               | Reads return `ErrWriteOnlyFileSystem` |
| `ValidateName`   | writable, `fs.ValidateNameFileSystem`                      | Accepts portable names, wraps `os.ErrInvalid` for rejected names, verifies `fs.CopyFile` fails before writing (`Rejected`), and verifies accepted names round-trip (`Accepted`, readable only) |
| `Write`          | readable + writable                                        | Core write methods (`OpenWriter`, `MakeDir`, `Remove`, `OpenReadWriter` emulation) |
| `LargeContent`   | readable + writable                                        | Content larger than 1 MiB: `OpenReader`, `ReadAll`, `OpenReadSeeker` (`ReadAt`, `Seek`), `PastEOF`, `CopyFile` |
| `WriteErrors`    | readable + writable                                        | `MakeDirExisting` (`os.ErrExist`), `RemoveMissing` (`os.ErrNotExist`), `RemoveNonEmptyDir` (`fs.ErrDirectoryNotEmpty`), `IsDirectory` (`fs.ErrIsDirectory`), `MissingParent` |
| `OptionalWrite`  | readable + writable                                        | Native optional write interfaces (plus `Exists` and `SymbolicLinkToDirectory`); see details below |
| `MoveFileSystem` | readable + writable, `fs.MoveFileSystem`                   | Overwrite semantics of native `Move`: `Self`, `ToMissing`, `Overwrite`, `OntoDirectory`, `DirectoryOntoFile`, `IntoItself` |
| `CopyFileSystem` | readable + writable, `fs.CopyFileSystem`                   | Overwrite semantics of native `CopyFile`: `Self`, `ToMissing`, `Overwrite`, `OntoDirectory` |
| `Rename`         | readable + writable                                        | `File.Rename` (native or emulated): `Self`, `ToMissing`, `Overwrite`, `OntoDirectory`, `DirectoryOntoFile`, `InvalidName` |
| `MoveTo`         | readable + writable                                        | `File.MoveTo`: `Self`, `Overwrite`, `IntoDirectory`, `DirectoryOntoFile`, `IntoItself` |
| `CopyFile`       | readable + writable                                        | `fs.CopyFile`: `Self`, `Overwrite`, `IntoDirectory`, `MissingParents` |
| `Aliases`        | readable + writable                                        | Data preservation when copying or moving onto an alias of the source (symlinks, hard links, case, Unicode normalization) and `SubFileSystemRoot`; see details below |
| `Abort`          | readable + writable                                        | Writers implementing `fs.WriteAborter` (`OpenWriter`, `OpenAppendWriter`, `File.OpenAppendWriter`, each for `NewFile` and `ExistingFile`): `Abort` leaves nothing behind, `Close` after `Abort` returns nil |
| `HighLevelWrite` | readable + writable                                        | Writes through the `File` API, including copying and moving to another file system |
| `WriteHelpers`   | readable + writable                                        | `File.WriteAllString`/`ReadAllString`, `WriteJSONIndent`/`ReadJSON`, `WriteXMLIndent`/`ReadXML`, `Renamef`, `RemoveDirContents` (with and without a pattern, keeping sub-directories) |
| `Ownership`      | readable + writable, `fs.UserFileSystem` / `fs.GroupFileSystem` | Setting the reported user/group owner again changes nothing; missing file wraps `os.ErrNotExist` |
| `Watch`          | readable + writable, `fs.WatchFileSystem`                  | Creating a file in a watched directory is reported within 10 s; `cancel()` returns nil |
| `Cleanup`        | readable + writable                                        | Removes everything the suite created |
| `ReadOnly`       | not writable                                               | Writes return `ErrReadOnlyFileSystem` |
| `Close`          | `!SkipClose`                                               | `Close` twice, unregistering, then one sub-test per method (`Close/Stat`, `Close/OpenWriter`, …) that must return `ErrFileSystemClosed` |

Sub-tests gated on mode flags (`WriteSeed`, `ReadSeed`, `WriteOnly`, `ReadOnly`,
`ValidateName`, `!NoDirectories`, `!SkipClose`, and the readable + writable
block) are not invoked at all when their condition is false. Optional-interface
sub-tests inside the read/write blocks (`Hidden`, `Lstat`, `MoveFileSystem`,
`CopyFileSystem`, `Ownership`, `Watch`, and individual sub-tests of
`OptionalWrite` and `Aliases`) are invoked and reported as skipped when the
backend does not implement the required capability.

### Sub-test details

- **`PathInterfaces`:** verifies `URIFileSystem` (`PathFromURI` inverts
  `URIFromPath`, `SplitDirAndName`), `VolumeName` (prefix of the path, volume
  of `TestDir`, `File.VolumeName`), `AbsPath` (paths below `TestDir` are
  absolute, `AbsPath`, `RelPath` joins back to target and is `"."` for
  identical paths, `File.HasAbsPath`, `File.AbsPath`), and `FileHelpers`
  (`ExtLower`, `TrimExt`, `DirAndName`, `Joinf`, `PathWithSlashes`, `RawURI`).
- **`OptionalWrite`:** runs up to 13 sub-tests: `WriteAll`, `Append`,
  `OpenAppendWriter`, `OpenReadWriter`, `Truncate`, `Touch`, `Exists` (a read
  check exercised alongside the write/remove cycle), `MakeAllDirs`,
  `RemoveAll`, `SymbolicLink`, `SymbolicLinkToDirectory`, `XAttr`, and
  `Permissions`. Sub-tests for unimplemented interfaces are skipped—their
  emulations are covered by `Write` (`OpenReadWriter`) and `HighLevelWrite`,
  while `SymbolicLink`, `XAttr`, and `Permissions` have no emulation.
  `SymbolicLinkToDirectory` runs when links to directories work: native
  `ListDirRecursive` and `File.ListDirInfoRecursive` must report the link with
  `IsSymlink` true and `IsDir` false without recursing into its target, while
  a listing starting *at* the link follows it.
- **`Aliases`:** tests `fs.CopyFile` and `fs.Move` (`CopyFile`, `Move`) onto
  destinations naming the source another way (`LinkToSource`, `LinkOntoTarget`,
  `ThroughParentLink`, `HardLink`, `OtherCase`, `OtherNormalization`,
  `OtherCaseThroughParentLink`, `SourceThroughParentLinkOtherCase`), plus
  `fs.CopyRecursive` and `fs.Move` of a directory (`CopyRecursive`, `MoveDir`:
  `LinkToSourceDir`, `ThroughParentLinkDir`, `OtherCaseDir`,
  `HardLinkedChild`). The operation may fail, be a no-op, or replace, but data
  must survive (at source after error, at both after copy, at destination after
  move). Uncreatable or non-aliasing variants skip (links require
  `fs.SymbolicLinkFileSystem`; hard links require `Config.HardLink`).
  `SubFileSystemRoot` checks that `fs.Move` of a `SubFileSystem` root fails
  with `os.ErrInvalid` and preserves it.

### Overwrite and timeout checks

The overwrite semantics checked by `MoveFileSystem`, `CopyFileSystem`,
`Rename`, and `MoveTo`:

| Destination        | Move / Rename                                         | CopyFile            |
| ------------------ | ----------------------------------------------------- | ------------------- |
| missing            | proceeds                                              | proceeds            |
| existing file      | replaced (a directory source: `fs.ErrIsNotDirectory`) | replaced            |
| existing directory | error wrapping `os.ErrExist`, never merged or deleted | `fs.ErrIsDirectory` |

A destination equal to the source is a no-op, and moving a directory into
itself or one of its descendants returns an error wrapping `os.ErrInvalid`.
`File.MoveTo` and `fs.CopyFile` resolve an existing directory destination to
"into the directory" before these rules apply.

`fs.Local` cannot be closed, so post-`Close` operations are not checked for it.
Every other file system must report `ErrFileSystemClosed`; one that cannot be
closed sets `SkipClose`. Any post-`Close` operation—or any move of a directory
into itself—that does not return within 10 seconds is failed instead of
blocking the suite.

## Mock file systems

```go
type MockFileSystem struct{ ... }
type MockFullyFeaturedFileSystem struct{ ... }
```

Both implement go-fs interfaces using **per-method function fields** named
`Mock<MethodName>` (plus the string field `MockPrefix` for `Prefix`), matching
the signature of each corresponding interface method (for example, `MockStat`,
`MockOpenReader`, `MockWriteAll`, `MockClose`). Set a field to return the exact
value or error a test needs; leave it nil for the default. No method panics
when its field is nil.

### MockFileSystem

`MockFileSystem` implements `fs.FileSystem` and `fs.WriteFileSystem` and
nothing else, so it tests the *emulation* paths: every optional operation takes
its fallback. With nil fields:

- `Prefix` returns `MockPrefix` or `"mock://"`; `ID` returns `Prefix()`;
  `Name` and `String` return `"MockFileSystem"`; `Separator` returns `"/"`;
  `ReadableWritable` returns `true, true`; `RootDir` and `CleanPath` follow
  the prefix.
- `Stat`, `ListDir`, `OpenReader`, `OpenWriter`, `MakeDir`, and `Remove` return
  an error wrapping `errors.ErrUnsupported`, because there is nothing to
  emulate them with.
- `Close` always unregisters the file system and returns the result of
  `MockClose`.

### MockFullyFeaturedFileSystem

`MockFullyFeaturedFileSystem` embeds `MockFileSystem` and implements every
optional interface except `fs.URIFileSystem`, so it tests that dispatch prefers
native implementations over fallbacks. With nil fields:

- `Exists`, `ReadAll`, `WriteAll`, `Append`, `OpenAppendWriter`,
  `OpenReadWriter`, `Truncate`, `MakeAllDirs`, `RemoveAll`, `CopyFile`, `Move`
  (with the overwrite semantics above), and `ListDirRecursive` fall back to
  emulations built from the primitives.
- `Touch` creates a missing file and returns an error wrapping
  `errors.ErrUnsupported` for an existing file.
- `Lstat` calls `Stat`; `IsHidden` uses the leading-dot rule; `PrefixAliases`
  and `VolumeName` are empty; `IsAbsPath`/`AbsPath`/`RelPath` treat every path
  as absolute; `ValidateName` accepts every name.
- `Watch`, `SetPermissions`, `User`, `SetUser`, `Group`, `SetGroup`,
  `CreateSymbolicLink`, `ReadSymbolicLink`, and the extended attribute methods
  return an error wrapping `errors.ErrUnsupported`, matching the package's
  non-emulated operations.

`MockFullyFeaturedFileSystem` deliberately omits `fs.URIFileSystem`: a backend
implementing `URIFileSystem` maps URIs to paths itself and disables
percent-decoding, which would give the mock a different path model than other
file systems. Embed `MockFullyFeaturedFileSystem` in a type implementing the
three `fs.URIFileSystem` methods to test that model.

Together, the two mocks cover both sides of every branch in the dispatch layer.
See [Optional interfaces and emulation](explanation-optional-interfaces.md).

## Related

- [Run the conformance suite](howto-run-the-conformance-suite.md) — how to wire it up
- [Implement a file system](tutorial-implement-a-filesystem.md) — build a backend and pass the suite
- [FileSystem interfaces](reference-filesystem-interfaces.md) — the contracts being verified
- [Test with MemFileSystem](howto-test-with-memfilesystem.md) — testing *code that uses* go-fs, rather than a backend
