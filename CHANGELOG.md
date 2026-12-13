# Changelog

All notable changes to this project are documented here.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project uses Go's `vMAJOR.MINOR.PATCH` tag scheme.

## [v1.1.0] - 2026-12-13

OneDrive and SharePoint document libraries join the backends. The new module
passes the conformance suite against an offline fake of the Microsoft Graph
API and against a live OneDrive Personal drive; OneDrive for Business and
SharePoint have not yet been tested live.

### Added

- `onedrivefs`, a backend module for OneDrive Personal, OneDrive for Business,
  and SharePoint document libraries over the Microsoft Graph API, with the
  prefix `onedrive://<drive ID>`. `onedrivefs.New` takes a drive ID or a
  Graph API drive path (such as `me/drive` or `sites/<site ID>/drive`) and an
  `oauth2.TokenSource` (for example, from a Microsoft Entra ID
  client-credentials app). Bearer tokens are sent only to the Graph API, never
  to pre-authenticated download, upload-session, or copy-monitor URLs, and
  those URLs are redacted from errors. Moves and copies run server-side, files
  larger than 4 MiB use upload sessions, throttled requests are retried after
  their `Retry-After` delay or exponential backoff, reads are retried after
  a connection reset, paths with a backslash (which OneDrive takes for a
  separator) or invalid UTF-8 are rejected, and `ValidateName` rejects names
  OneDrive and SharePoint do not allow. A move or copy never deletes its
  source: existing destination files are replaced only at their checked ETag,
  and a destination the server treats as an alias of the source is renamed (or
  treated as a no-op for copy) rather than deleted.

### Changed

- Updated the dependencies of every module within `go 1.26.0`, among them
  `golang.org/x/net` v0.65.0, `golang.org/x/crypto` v0.61.0,
  `golang.org/x/sys` v0.51.0, `golang.org/x/oauth2` v0.38.0, the AWS SDK
  (`service/s3` v1.118.1) and Azure `azcore` v1.24.1.

## [v1.0.3] - 2026-12-13

A patch release for dropboxfs, now tested against the live Dropbox API, and
for the fstest conformance suite, which now survives an earlier run that was
killed and a `go test -timeout` that runs short. The other modules are
unchanged.

### Added

- The dropboxfs tests run against a real Dropbox account when
  `DROPBOX_ACCESS_TOKEN` is set, each run in its own new directory below
  `DROPBOX_TEST_DIR` that is removed afterwards; directories that runs
  killed more than 24 hours ago are removed too. The live suite takes longer
  than the 10 minute default of `go test`, so run it with `-timeout 30m`.

### Changed

- fstest `RunConformance` removes the work directory that an earlier run
  left behind when it ended before its `Cleanup` sub-test. Any other entry
  in `Config.TestDir` that is not part of the seed, also one inside a seed
  directory, now fails `WriteSeed` before the suite writes or removes
  anything, instead of being deleted by `Cleanup` at the end.
- When the deadline of `go test -timeout` gets close, `RunConformance`
  skips its remaining sub-tests, still runs `Cleanup` and `Close`, and fails
  with an error asking for a longer `-timeout`, instead of panicking with
  its files left in `Config.TestDir`. If `WriteSeed` was skipped, `Cleanup`
  removes only the suite's work directory.

### Fixed

- dropboxfs `ValidateName` accepts only names that Dropbox stores, so a copy
  of a folder fails before it writes anything. It now rejects a name with a
  backslash or a trailing space, which the Dropbox API refuses as a
  malformed path, and the names Dropbox doesn't store: `desktop.ini`,
  `thumbs.db`, `.ds_store`, `icon\r`, `.dropbox` and `.dropbox.attr` in any
  case, and the temporary files of office programs that start with `~$` or
  `.~`, or with `~` and end with `.tmp`.
- dropboxfs `CopyFile` and `Move` deleted the source when the destination
  named the same file in another Unicode normalization, like `é` as one or
  as two code points, which Dropbox maps to the same path. `CopyFile` is now
  a no-op for such a destination and `Move` renames the file or folder.

## [v1.0.2] - 2026-12-13

A patch release for azureblobfs, now tested against a real Azure storage
account: `Touch` keeps the case of metadata names on Azure. The other modules
are unchanged.

### Added

- The azureblobfs tests run against a real storage account when
  `GOFS_AZURE_TEST_CONNECTION_STRING` is set, in a new container that is
  deleted afterwards. They pass on Azure with x-ms-version 2026-12-06,
  which until now was only tested against Azurite.

### Fixed

- azureblobfs `Touch` renamed the metadata of a blob on Azure to lower case:
  it set the metadata again with the names as the SDK lists them, in lower
  case, while Azure keeps the case they were set with. `Touch` now sets the
  content headers of the blob again (Set Blob Properties), which updates the
  modification time as well and leaves the metadata alone. `Touch` now needs
  the read permission (`GetProperties`) for every path: for an existing blob
  instead of the list permission, for a missing path in addition to the list
  and create permissions.
- azureblobfs `Touch` failed on Azure for a blob that another client deleted
  while `Touch` ran, with an error that didn't wrap `os.ErrNotExist`; it now
  succeeds, like for a blob replaced in the meantime.

## [1.0.1] - 2026-12-11

A patch release updating `golang.org/x/net` for a published Go vulnerability
advisory and overhauling the repository documentation for clarity and accuracy.

### Changed

- Updated `golang.org/x/net` to `v0.64.0` (and `golang.org/x/crypto` to
  `v0.60.0`) across `azureblobfs`, `cmd/gofs`, `sftpfs`, `smbfs`, `webdavfs`,
  and `tools` to address `GO-2026-7051`.
- Streamlined `README.md` into a concise landing page and API tour with a
  table of contents, moving the full `ID()` reference table into
  `docs/reference-filesystem-interfaces.md` and linking directly to each
  backend README and `docs/` guide.
- Improved scannability across all `docs/` guides, references, and backend
  READMEs by adding quick-reference and `Options` tables, splitting long
  edge-case paragraphs into structured sections, and standardizing cross-links
  and US English spelling.

### Fixed

- Fixed factual inaccuracies across the documentation and package doc comments
  (`doc.go`, `fstest/doc.go`), including the `ListDir` signature, backend
  support matrix cells for `httpfs` and `gitfs`, optional-interface fallback
  examples, `File.OpenReader` and `fs.File` flag-parsing behavior, `.tar.gz`
  decompression memory usage, `UnzipToMemFilesMaxSize` limits, `smbfs`
  `:445` prefix aliases, and `ReadWriteAllSeekCloser.Close` write-back rules.
- Hardened copy-pasteable HTTP and backend examples: added
  `http.MaxBytesReader` upload caps and `Content-Type` headers in
  `multipartfs` examples, replaced raw HTTP 500 error leaks and `errors.As`
  status checks with `errors.Is` on `os.ErrNotExist`/`os.ErrPermission`,
  removed inline plaintext password examples from `cmd/gofs/README.md` and
  `gitfs/README.md`, and guarded legacy `"/"` keys in the `s3fs` v0 migration
  snippet.

## [1.0.0] - 2026-12-03

The first stable release of v1, which freezes the v1 API, under the new
module path `unger.software/go-fs`. [docs/MIGRATION_v1.md](docs/MIGRATION_v1.md)
covers the upgrade from v0.1.0, and the release candidates below list every
change since. Compared with v1.0.0-rc.8: the module path, the fixes of gitfs
found by the reviews of v1.0.0-rc.8, and two fixes deferred since
v1.0.0-rc.5.

### Added

- gitfs `Options.Timeout` limits `Stat`, `Exists` and `OpenReader`, which
  have no context argument, with all their requests: `DefaultTimeout`, 10
  minutes, if zero, no limit if negative. A stalled server blocked them
  until `Close` before, and `Stat` and `Exists` held the lock that loads
  trees meanwhile.

### Changed

- The module path is `unger.software/go-fs`, the backends'
  `unger.software/go-fs/<backend>` and the command line tool's
  `unger.software/go-fs/cmd/gofs`. The code stays at
  github.com/ungerik/go-fs; unger.software answers the go command's import
  path lookup with that repository. Versions up to v1.0.0-rc.8 remain
  `github.com/ungerik/go-fs`, and are not moved.
- s3fs, azureblobfs and smbfs use newer versions of the AWS SDK, the Azure
  Blob SDK and go-smb2.
- smbfs reports a reparse point as a symbolic link only if its reparse tag
  is the symbolic link tag, which go-smb2 now reads. Junctions and other
  name surrogates of Windows servers, and reparse points whose tag the
  server doesn't report, are irregular files (`os.ModeIrregular`) that are
  neither links nor directories; WSL sockets, FIFOs and device files have
  `os.ModeSocket`, `os.ModeNamedPipe` and `os.ModeDevice`.

### Fixed

- gitfs hides the names that git refuses to check out because Windows or
  macOS would write them into `.git`: `.git` or `git~1` followed by dots,
  spaces or an NTFS stream like `.git::$INDEX_ALLOCATION`, and `.git` with
  code points that HFS+ ignores. Copying a hostile repository onto a local
  disk could create a `.git` directory with hooks or a config before.
- gitfs `Options.MaxObjectSize` set near `math.MaxInt64` as "unlimited" no
  longer overflows: `MaxFetchSize` fell back to 1 GiB, the size limit of
  the raw downloads of the GitHub shortcut turned negative, and a delta
  claiming a result size near the limit skipped `MaxFetchSize` and panicked
  when it was allocated.
- gitfs listings build the `FileInfo` of each entry right before its
  callback, instead of holding the full paths of all entries of a recursive
  listing at once.
- s3fs `ReadAll` reads an object with a `Content-Encoding` with a single
  request and returns the data that `OpenReader` streams. Google Cloud
  Storage sends the decompressed data of a gzip object to the SDK without a
  `Content-Length` and ignores the range, so `ReadAll` of such an object of
  `MultipartDownloadThreshold` bytes or more failed. A ranged download whose
  size differs from the object returns an error instead of data padded with
  zeros.
- `fs.CopyRecursive` of a directory within a file system that is not local,
  and `fs.Move` within one that also has no native `Move`, like s3fs, no
  longer copy the directory into itself without end when the destination is
  another case or Unicode normalization of its name, like a move of `café`
  (NFC) onto `café` (NFD) or of `dir` to `DIR/sub` on a server that matches
  names that way. `Move` took the destination for another directory to move
  into, and the copy made its directories inside the source while listing
  it. Both now refuse a destination below a path that may be the source with
  an error wrapping `os.ErrInvalid`, if `Stat` reports a directory there
  with the modification time and permissions of the source that lists the
  same entries.

### Upgrading

- Replace `github.com/ungerik/go-fs` with `unger.software/go-fs` in every
  import and `go.mod`, then `go get unger.software/go-fs@v1.0.0` and the
  backends at the same version ([MIGRATION_v1.md](docs/MIGRATION_v1.md#the-module-path)).

## [1.0.0-rc.8] - 2026-11-14

Eighth release candidate: `gitfs`, a read-only file system for a commit of
a remote git repository on GitHub, GitLab or any other git server. The
other modules are unchanged.

### Added

- `gitfs`, a new module: `gitfs.New(ctx, repoURL, ref, opts)` opens a
  branch, tag or commit of a repository URL as a read-only file system, and
  `fs.File("git+https://github.com/owner/repo.git@v1.0.0/README.md")`
  reads its files after `fs.Register`. It speaks the git smart HTTP
  protocol version 2 with the standard library only, without a git binary,
  go-git or a clone on disk.
- Nothing is downloaded up front: `New` resolves the ref with two
  requests, directories load when a path below them is accessed and file
  content when it is read, with a cache of `Options.CacheSize`. On
  github.com, the GitHub REST API supplies the file sizes and a file is read
  from raw.githubusercontent.com: reading one file in the root directory
  of the latest version takes five requests, `New` included.
- Authentication with an access token (`Options.Token`) or a username and
  password, also from the user info of the URL, which never appears in the
  prefix, IDs or error messages.
- Limits for content from a hostile server: `Options.MaxObjectSize` per
  file, `Options.MaxFetchSize` per response including a fixed overhead per
  object, at most 2M files and directories, and paths of at most 4096
  bytes. Every object is verified against its ID and every packfile
  against its checksum.
- Symbolic links, submodules and names that can't be file names of a
  checkout (`.git`, names with a backslash, names that are not valid UTF-8)
  are not exposed.
- A tutorial step that prints the README of this repository through
  `gitfs`, and gitfs in the README, the connect-a-backend how-to and the
  support matrices.

## [1.0.0-rc.7] - 2026-11-06

Seventh release candidate: `gofs`, a command line tool for files on every
file system of go-fs, also between them. The library modules are unchanged.

### Added

- `cmd/gofs`, a command line tool for local files, HTTP, FTP, SFTP, SMB,
  WebDAV, S3, Azure Blob Storage and Dropbox: `ls`, `stat`, `cat`, `put`,
  `cp`, `mv`, `rm`, `mkdir`, `touch`, `hash` (Dropbox content hash, SHA-256
  or MD5) and `cmp`, also across file systems, like
  `gofs cp -r s3://bucket/dir sftp://host/dir`. The remote file systems
  connect on first use with credentials from environment variables and the
  setups of `ssh`, the AWS CLI and `az login`; `gofs env` lists the
  variables and which of them are set, never their values. Install it with
  `go install github.com/ungerik/go-fs/cmd/gofs@latest` or download it from
  the release.
- `put` keeps an existing file when stdin fails or the command is
  interrupted: S3, Azure Blob Storage, Dropbox, WebDAV and FTP discard the
  incomplete upload, and on the local file system, SFTP and SMB the file is
  replaced by renaming a complete temporary file over it.
- `rm` refuses a path that ends with `.` or `..`, also percent-encoded in a
  URI, before it removes anything.
- The Azure credentials of the environment are only sent to the storage
  account host, the FTP and SMB passwords of the environment never to an
  anonymous FTP login or an SMB guest session, and errors never print the
  passwords of URIs.
- Release archives of `gofs` for Linux, macOS and Windows on amd64 and
  arm64 with SHA-256 checksums, built by the new `release-gofs` workflow
  for every published release.

### Changed

- `cmd/gofs` requires the go-fs modules of its own release without
  `replace` directives, unlike the backend modules, so that `go install`
  works; `gofs version` prints both versions. The new `./gofs-require.sh`
  sets them in the release PR before the tags exist, the CI and
  `./test-workspace.sh` build `cmd/gofs` without the workspace through it,
  and `tag-release.sh` refuses a release whose `cmd/gofs/go.sum` doesn't
  match the modules.

## [1.0.0-rc.6] - 2026-11-03

Sixth release candidate: the conformance suite now checks that copies and
moves never lose data when the destination is another name of the source,
and covers the optional path, hidden, ownership and watch interfaces, the
listing and write helpers of `File` and its `io/fs` view. The new checks
found a move through a linked directory under another case that deleted
the file; it is refused now.

### Fixed

- The copy-then-delete fallback of `fs.Move` no longer deletes a file that
  one path reaches through a link to a parent directory under another case
  of its name on a case-insensitive server, like a move of `real/src.txt`
  to `LINK/SRC.TXT`, or of `link/src.txt` to `REAL/SRC.TXT`, with `link`
  pointing to `real`. The fallback runs within a file system that is not
  local, has symbolic links and no native `Move`, also through
  a `SubFileSystem` of one, and through an `OverlayFileSystem`, also one
  with an sftpfs or smbfs layer; sftpfs and smbfs on their own move
  natively on the server. It compared the spellings of the paths before
  resolving their links, took the destination for another file, copied the
  file onto itself and removed it. It now refuses such a move with an error
  wrapping `os.ErrInvalid`.

### Added

- `fstest.RunConformance` checks that copies and moves never lose data when
  the destination names the source another way (`Aliases`): a link to the
  source or to a parent directory, another hard link, another case or Unicode
  normalization of the name, also through a linked directory, and the root
  of a `SubFileSystem`. The new `Config.HardLink` lets a file system with
  hard links run those checks; sftpfs and smbfs run them against their test
  servers.
- `fstest.RunConformance` also checks `URIFileSystem`, `VolumeNameFileSystem`,
  `AbsPathFileSystem` (`PathInterfaces`), `HiddenFileSystem` (`Hidden`),
  `UserFileSystem` and `GroupFileSystem` (`Ownership`), `WatchFileSystem`
  (`Watch`), the listing helpers of `File` and its `io/fs` view `File.StdFS`
  with `testing/fstest.TestFS` (`ListingHelpers`), and the write helpers of
  `File` (`WriteHelpers`). A file system that doesn't pass a new check yet can
  skip it with `Config.Skip`; s3fs and azureblobfs skip
  `ListingHelpers/StdFS` for now: their listings and `Stat` report
  different modification times for some entries, and azureblobfs opens
  a path with a backslash like one with a slash.

## [1.0.0-rc.5] - 2026-11-02

Fifth release candidate: s3fs works with more S3-compatible services:
Cloudflare R2, Backblaze B2, Wasabi, DigitalOcean Spaces, Google Cloud
Storage and Hetzner Object Storage, see the client settings for each in the
s3fs README. A move between two Unicode normalizations of a file name, which
R2 stores as one object, is refused instead of deleting the file.

### Changed

- s3fs multipart uploads and ranged downloads use checksums only if the
  client is configured with `WhenSupported`, which `config.LoadDefaultConfig`
  sets. The transfer manager sent CRC32 checksums and validated downloads
  also for a client of `s3.New` without checksum options, which sends none,
  so on services without these checksums, like Backblaze B2 and Google Cloud
  Storage, uploads of `MultipartUploadThreshold` bytes or more failed while
  smaller ones worked. Downloads of a client whose response checksum
  validation is not set are no longer validated.
- s3fs `CopyFile` downloads and uploads an object that the service refuses
  to copy with `501 Not Implemented` or `413`, like Cloudflare R2 and
  Backblaze B2 the conditions of `UploadPartCopy` for objects above 5 GiB,
  with the metadata of the source but without its tags. A download whose
  `Content-Length` or `Content-Encoding` differs from the object, like the
  decompressed data of a gzip object on Google Cloud Storage, is not uploaded,
  `CopyFile` returns an `fs.ErrUnsupported` error then. `Touch` returns an
  `fs.ErrUnsupported` error for such a service. On Google Cloud Storage
  endpoints, which have no `UploadPartCopy`, objects of every size are
  copied with `CopyObject`.

### Fixed

- s3fs `ListDir`, `ListDirRecursive` and `RemoveAll` return an error for
  a truncated listing page without a new continuation token. The SDK
  paginator ended such a listing early, so `ListDir` returned a part of the
  directory and `RemoveAll` reported success after deleting a part of it,
  or repeated pages for a token it had sent before.
- s3fs multipart uploads and copies into Wasabi buckets with an
  `AbortIncompleteMultipartUpload` lifecycle rule failed, because the SDK
  can't parse the ISO 8601 date that Wasabi sends in `x-amz-abort-date`.
- s3fs copies above 5 GiB sent the part checksums that a service returned
  for an upload created without a checksum algorithm, which services that
  check them can refuse as a mismatch of the checksum type.
- s3fs `Remove` succeeds when `DeleteObject` answers `404` for an object that
  another client deleted after `Remove` found it, like Google Cloud Storage
  does where S3 succeeds.
- s3fs `RemoveAll` deletes the objects one by one on a service that answers
  `DeleteObjects` with `501 Not Implemented`, like Google Cloud Storage,
  and sends `DeleteObjects` only for the first batch then.
- s3fs `RemoveAll` keeps the body of every `DeleteObjects` request below the
  1 MiB that Ceph RGW accepts, the server of Hetzner and DigitalOcean Spaces,
  which 1000 long keys exceeded.
- The copy then delete fallback of `fs.Move` within a file system that is not
  local and has no native `Move`, like s3fs, refuses a destination that may be
  another Unicode normalization of the source name and has its size,
  modification time and permissions, like it refuses another case of the name.
  On Cloudflare R2, which matches keys by their Unicode normalization, the
  move copied the object onto itself and then deleted it.

## [1.0.0-rc.4] - 2026-11-01

Fourth release candidate: copies and moves within sftpfs, smbfs, ftpfs and
other file systems that are not local no longer truncate or delete a file
that the destination reaches under another name, a move into a zip or tar
writer is refused instead of losing the source, ftpfs `RemoveAll` can no
longer be tricked into deleting through a link, `EnsureRegistered` checks
its prefix like `Register`, passwords stay out of httpfs errors, and more
Shift-JIS zip names decode.

### Changed

- `fs.Move` into a write-only file system, like a `zipfs.Writer` or
  `tarfs.Writer`, fails with an error wrapping `fs.ErrWriteOnlyFileSystem`
  before it copies anything. It removed the source as soon as its entry was
  in the writer's stream, but the archive is only written by `Close`, so
  a failing `Close` lost the moved files. Copy with `fs.CopyRecursive`,
  close the writer and remove the source after `Close` succeeded.
- ftpfs `RemoveAll` fails for a directory whose `LIST` listing, which tells
  a directory from a symbolic link, has a line that the FTP client library
  dropped because it can't parse it, like the line of a FIFO, a device or
  a socket, or one with a five-digit year. Empty lines and the `total N`
  line of `ls -l` are fine. On servers with MLST support this is the
  listing of the parent of every directory whose `DELE` failed, on servers
  without it the listing of the removed directory. The check for an entry
  named `-a` runs after every such listing instead of once per directory.

### Fixed

- `fs.CopyFile` of a symbolic link onto the file it points to, of a file
  onto a link to it, or through a link to a parent directory, within one
  file system that is not local and has no native `CopyFile`, like sftpfs
  and smbfs, truncated the file before reading it. An existing destination
  is now compared with every link resolved, also between a
  `SubFileSystem` and its parent, and the copy is a no-op like for local
  files. The copy then delete fallback of `fs.Move` refuses such paths as
  the same file with an error wrapping `os.ErrInvalid` instead of removing
  the source.
- `fs.CopyFile` of a file onto another hard link of it, or onto another
  case of its name on a case-insensitive server, within sftpfs, smbfs,
  ftpfs or another file system that is not local and has no native
  `CopyFile`, truncated the file before reading it (reproduced on Samba).
  These servers can't tell such a destination from another file, so
  a destination with the size, modification time and permissions of the
  source is now written as a new file in its directory that then replaces
  it with a move. That copy needs the permission to create, rename and
  remove files in the destination directory, which an overwrite in place
  doesn't, and the replaced file gets the owner and permissions of a new
  file. A copy onto a symbolic link replaces the file it points to and
  keeps the link, and when the move onto the destination fails after it
  removed the destination, the new file is kept and the error names it.
  The copy then delete fallback of `fs.Move` refuses a destination that
  only differs in case and has those attributes, and a move between
  a `SubFileSystem` and its parent that is not local uses the native
  `Move` of the parent, which renames on the server, except for a symbolic
  link, which is handled like between other file systems.
- `fs.Move` of the root directory of a `SubFileSystem` to another file
  system copied the whole directory before it failed to remove the root;
  it is refused with an error wrapping `os.ErrInvalid` before anything is
  copied, like `SubFileSystem.Move` refuses it.
- An ftpfs `RemoveAll` could delete the files that a symbolic link points
  to: a client that could write into the directory could make the client
  library drop the line of its link and add a forged directory line with
  the link's name through a file name with a line feed (see Changed).
- On FTP servers without MLST support that expand glob characters in the
  path argument of `LIST`, like wu-ftpd and ProFTPD with `UseGlobbing` but
  without `mod_facts`, ftpfs listed another directory for a path with `*`,
  `?` or `[`, so `Stat` and `ListDir` described its entries and `RemoveAll`
  could take a symbolic link for a directory and delete the files it points
  to. Such a path, and a relative one that begins with `-`, is now listed
  after a `CWD` to it with `LIST` without an argument, and the working
  directory is changed back; a failed change back closes the connection.
- `fs.EnsureRegistered` registered a prefix with a slash or backslash
  before its `://`, which `fs.Register` refuses, so after the last `free`
  its URIs were local paths. The prefix is refused with an error wrapping
  `os.ErrInvalid` before `create` is called, and so is a prefix alias of
  the created file system.
- The errors of `httpfs.New` for an invalid prefix contained the password
  of a prefix with user info; the error for a prefix with a query also
  leaves out the query now. The errors of `fs.CopyRecursive` for
  a directory copied into itself redact passwords like the other errors.
- zip names: an Info-ZIP Unicode Path field was ignored for Shift-JIS
  names where the ASCII second byte of a double-byte character is followed
  by the same letter, like `アA日.txt` or `エリアA計画.xlsx`, which then
  showed the CP-437 decoding of the stored name.

## [1.0.0-rc.3] - 2026-11-01

Third release candidate: the zipfs and tarfs readers and writers share
their entry info, conflict checks and directory creation instead of two
copies, backends share one NUL check, and the README is rewritten for a
first-time reader.

### Added

- `fsimpl.ValidateNoNUL(subject, s)` returns an error wrapping
  `os.ErrInvalid` for a path or name with a NUL character, next to
  `fsimpl.CheckNoBackslash`, for backends that can't store such names.
  sftpfs, webdavfs, dropboxfs and tarfs use it; their error messages are
  unchanged.

### Changed

- The root directory of a zip or tar archive with an explicit `./` or `/`
  entry has the header of that entry as `FileInfo.Sys`, a
  `*zip.FileHeader` or `*tar.Header`, like every other entry; it was nil.
  The root of an archive without such an entry still has no `Sys`.
- The errors of `zipfs` and `tarfs` file systems after `Close` name the
  file system and its URI prefix, like httpfs and `MemFileSystem`:
  `Tar reader filesystem with prefix tar://<id>: file system is closed`.
  tarfs returned the bare `fs.ErrFileSystemClosed`, so compare with
  `errors.Is(err, fs.ErrFileSystemClosed)`, not `==`.
- The README starts with a one-line pitch, an install section, a short
  example that runs one function on local disk, HTTP and S3, and the
  feature list. The `go get` lines of the backend READMEs and the connect
  how-to fetch the core module together with the backend, because a
  backend fetched alone in a fresh module can't resolve the placeholder
  version of the core module, and Go examples that use `fs.*` import the
  core module.

## [1.0.0-rc.2] - 2026-10-27

Second release candidate: zip archives get one name rule for every writer
and UTF-8 names on read, and a copy, move or rename into a file system that
can't write a name, like a zip writer or an S3-compatible server, fails
before it writes anything instead of at that name.

### Added

- `fs.ValidateNameFileSystem`, an optional interface with `ValidateName(name)`
  for file systems that can't write some names that their separator allows.
  `fs.CopyFile`, `fs.CopyRecursive`, `fs.Move`, `File.MoveTo` and
  `File.Rename` check the names they write with it, also through a
  `SubFileSystem` or `OverlayFileSystem` to the file system that gets the
  writes, so they fail before they write anything instead of at the first
  such name. `CopyRecursive` checks the files and links that match its
  patterns, and every directory. `File.MakeAllDirs` checks the names of the
  missing directories, also the parent directories that a copy or move
  makes. Their errors wrap the error of `ValidateName`, which tells why.
  Existing entries are read with every name, and copied and moved with
  their names within the file system, which holds them. The write methods
  of a file system itself, like `OpenWriter`, are not checked. sftpfs,
  ftpfs, webdavfs, smbfs, s3fs, azureblobfs, dropboxfs and the zipfs and
  tarfs writers implement it with the names that their servers or formats
  can't write, see the READMEs: a backslash (unless
  `Options.AllowBackslashInNames` for sftpfs, ftpfs and webdavfs), a NUL
  character, at which an SFTP server would end a path, CR and LF, which
  would inject an FTP command, the characters that SMB refuses, the device
  names and trailing dots that Windows servers refuse, invalid UTF-8, which
  the remote backends don't write, control characters, which the XML
  listings of S3 and Azure Blob Storage can't hold, and trailing dots,
  which Azure removes.
- `fstest.RunConformance` checks the `ValidateName` of a file system that
  implements `fs.ValidateNameFileSystem`: names that every file system
  writes are valid, errors wrap `os.ErrInvalid`, a copy to a rejected name
  writes nothing, and every accepted name of a probe list is written, read
  back and listed with that name.
- `fstest.MockFullyFeaturedFileSystem` implements `fs.ValidateNameFileSystem`
  with the hook `MockValidateName`; without it every name is valid.

### Changed

- `fs.Zip` and `ZipMemFiles` reject the names that are not valid in a zip
  archive with an error wrapping `os.ErrInvalid`, not only the names that
  `UnzipToMemFiles` rejects: names that are not valid UTF-8, which zip
  readers decode as CP-437, that contain a control character like NUL, a
  line or paragraph separator, a bidirectional embedding, override or
  isolate, which can disguise an extension (`evil\u202etxt.exe`), or a
  colon, which marks a drive letter on Windows, and names longer than the
  65535 bytes of a zip header. The name of a `FileReader` that is not a
  `MemFile` has to be a clean, slash separated path (`io/fs.ValidPath`, not
  `a//b.txt` or `dir/` for a file); the `FileName` of a `MemFile` is cleaned
  as before. `archive/zip` writes all of these names, except a name that is
  too long, which it rejects after adding it to the central directory.
  `zipfs.Writer` rejects the same characters and lengths in its cleaned
  paths. Names that only Windows can't extract, like `what?.txt`, are not
  checked.
- `fs.UnzipToMemFiles` and `zipfs.Reader` return entry names as UTF-8: a
  name without the UTF-8 flag is taken from its Info-ZIP Unicode Path extra
  field if it has one that keeps the ASCII parts of the stored name and
  only replaces its bytes of another code page and the `?` and `_`
  substitutes, without a control or bidirectional formatting character, so
  it can't give the entry another extension, directory or drive letter
  than `archive/zip` shows, also not one that only looks like another,
  else a name that is not valid UTF-8, like the umlauts of old Windows
  tools, is converted from CP-437, the encoding of names without the flag.
  `archive/zip` returns the stored bytes, which `ZipMemFiles` and
  `zipfs.Writer` now reject, so the MemFiles and files of such an archive
  couldn't be zipped again.
- Copies and moves from another file system into a backend fail before
  they write anything at a name that `ValidateName` of the backend rejects,
  also where the server wrote it before: a name that is not valid UTF-8
  into sftpfs, ftpfs and webdavfs on Linux servers, a backslash into s3fs,
  which AWS S3 stores but S3-compatible servers reject, and Windows device
  names and trailing dots or spaces into smbfs, which Samba writes. Copies
  and moves within one of them keep these names.
- `tarfs.Writer` rejects paths with a NUL character, which `archive/tar`
  failed to write without `os.ErrInvalid`, and paths that are not valid
  UTF-8, which the PAX format requires, with an error wrapping
  `os.ErrInvalid`. sftpfs rejects paths with a NUL character, at which the
  server would end the path and use another file.

### Fixed

- `File.Rename`, and `fs.Move` and `File.MoveTo` within one file system,
  check the new name like a copy into the directory does: on Windows a name
  that Windows writes to another entry, like `report.` to `report`,
  replaced that file, and names with one of `< > " | ? *` reached the file
  system. `fs.CopyFile` to a local name that the local file system doesn't
  write fails before it makes the parent directories, like `fs.Move`.

- A `zipfs.Writer` path longer than 65535 bytes made the whole archive
  unreadable: `archive/zip` adds the name to its central directory before
  it rejects it, so `Close` returned no error and wrote a corrupt archive.

## [1.0.0-rc.1] - 2026-10-26

First release candidate: file URIs follow RFC 8089 on every platform, copies
and moves refuse what would overwrite, misplace or leave their destination
instead of losing data (name collisions, invalid and reserved names, special
files, the same file through another path), `ftpfs` `RemoveAll` no longer
deletes through symbolic links on servers that show them, `azureblobfs`
handles blobs with snapshots and moves blobs natively, pinned to their
ETags, and `File.URL` is renamed to `File.URI`. All modules are tagged in
lockstep, the `tools` module is not tagged.

### Changed

- Only a `://` with no slash or backslash before it is the scheme of a URI:
  a string like `/cache/https://x` is the local path `/cache/https:/x`
  instead of the `Invalid` file system. `s3://bucket/key` without
  a registered s3fs stays `Invalid`, like every URI of an unregistered
  scheme. `fs.Register` refuses a prefix with a separator before its `://`,
  whose URIs would be local paths after `Unregister`, and so do the s3fs
  `Options.Prefix` check and the conformance suite.

- `File.URL()` is renamed to `File.URI()`, `fs.FileURLs` to `fs.FileURIs`,
  and `fsimpl.PathHelper.URL` and `LocalFileSystem.URL` to `URI`. The value
  is a go-fs URI, which percent-encodes only `%`: names keep their spaces,
  `?` and `#`, so it is no RFC 3986 URL to pass to `net/url`, an HTTP client
  or a browser. The value is unchanged, except for the file URIs of
  Windows and UNC paths, which follow RFC 8089 now, see below.
- `fs.ReadHeader` and `fs.ReadHeaderString` take a `ctx` as first argument
  like the other functions that read content. It is checked before the file
  is opened and between the reads. A reader that fails with
  `io.ErrUnexpectedEOF`, like a truncated stream, is an error now instead of
  a short header.
- `fsimpl.ReadonlyFileBuffer`, `NewReadonlyFileBuffer` and
  `NewReadonlyFileBufferReadAll` are renamed to `ReadOnlyFileBuffer`,
  `NewReadOnlyFileBuffer` and `NewReadOnlyFileBufferReadAll`, the spelling of
  every other read-only identifier.
- File URIs follow RFC 8089. `File.URI()` (was `File.URL()`) of a Windows
  path is `file:///C:/dir/file` instead of `file://C:/dir/file`, and of a
  UNC path `file://server/share/file`, of the servers `localhost` and `~`
  and of a server like `C:` `file:////localhost/share/file`, because as host
  `localhost` is a local path, `~` the home directory and `C:` the drive.
  Only the form `file://` is recognized, the short forms `file:/path` and
  `file:path` of RFC 8089 are relative local paths. Parsing accepts
  `file://localhost/…`, on Windows also the old `file://C:/…` form, and maps
  `file://server/share/…` to the UNC path `\\server\share\…`. On other
  platforms a file URI with a host other than `localhost` resolves to the
  `Invalid` file system instead of a path relative to the working directory.
  So does a relative URI that v0 wrote or accepted, like
  `file://data/uploads`, which names the host `data` (on Windows the UNC
  path `\\data\uploads`). The hosts `.`, `..` and `?` name no host on any
  platform: `file://./x` resolves to the `Invalid` file system, also on
  Windows, where it would be the device path `\\.\x`. `File.URI()` of a
  relative path that can't be made absolute, because the working directory
  can't be determined, is `file://./…`, which names no file. `file://` and
  `file://localhost` without a path have the empty path instead of the
  working directory: they resolve to the local file system, whose operations
  fail for the empty path with `fs.ErrEmptyPath`, and the Files derived from
  them, like by `Join` or `Dir`, have the empty path too, with the URI
  `file://`. A Windows long path of a drive or a UNC path keeps its prefix,
  `\\?\C:\x` has the URI `file:////?/C:/x` like in beta.3, because the
  prefix keeps names that Windows would normalize, like a trailing dot.
  Other paths of the device and file namespaces, like `\\.\COM1`,
  `\\?\Volume{…}\x` and `\??\PhysicalDrive0`, get a URI that names no file.
  On Windows a file URI with a host is a UNC path, so opening a `File` from
  an untrusted file URI can connect to that host over SMB, also for forms
  without a host like `file:////server/share/x`; check the resolved path,
  see `ParseRawURI`.
- `sftpfs`, `ftpfs` and `webdavfs` reject a path with a backslash with an
  error wrapping `os.ErrInvalid`, in `sftpfs` also a symbolic link target
  and in `ftpfs` a listed link target that `Stat` follows.
  For their separator `/` the backslash is part of a name, but a server on
  Windows takes it for a separator and resolves `..`, so a name like `..\x`
  from a `SubFileSystem`, an archive or `CopyRecursive` reached a file outside
  of its directory, like the backslash rule of `smbfs`. The new
  `Options.AllowBackslashInNames` of the three backends allows backslashes
  for servers that store them in names, like servers on Unix.

### Added

- `azureblobfs.Options.DeleteSnapshots` deletes the snapshots of a blob
  together with it in `Remove`, `RemoveAll` and `Move`. Without it, removing
  a blob with snapshots keeps the blob and returns an error wrapping the new
  `azureblobfs.ErrSnapshotsPresent`, `RemoveAll` checks the whole tree for
  snapshots before it deletes anything, and `Move` before it copies anything.
- `azureblobfs` implements `fs.MoveFileSystem`: `Move` copies the blobs
  server-side and deletes the source after every copy succeeded. Every copy
  and delete is pinned to the ETag the source blob had when `Move` found it
  (`x-ms-source-if-match`, `If-Match`), so a blob that another client
  replaces during the move is kept, and `Move` returns an error saying that
  it changed while it was being moved. A source blob that another client
  deletes before its copy stops `Move` with an error wrapping
  `os.ErrNotExist`. Every copy is pinned to its destination too: to a
  missing destination, like every blob of a directory, with
  `If-None-Match: *`, onto an existing destination blob with `If-Match` and
  the ETag `Move` found. A blob that another client creates at the
  destination or below a moved directory, or a newer version of the
  destination blob, is not overwritten: `Move` stops with an error wrapping
  `fs.ErrAlreadyExists` (`os.ErrExist`) for it. Both errors copy nothing
  more and delete no source blob. When the SDK retries a copy whose answer
  was lost and the retry fails the destination condition against the copy
  Azure already made, `Move` recognizes the completed copy of the source
  blob it found (copy source, size, Content-MD5, completed after the source
  was last modified) and finishes the move. A copy of a snapshot or version
  of the source (a `snapshot` or `versionid` parameter in the copy source)
  is not taken for that copy. A source blob that another client deletes
  after its copy, or whose delete the SDK retried after a lost answer, is no
  error also when the pinned delete is answered with 412 instead of 404, as
  Azurite does: `Move` looks the blob up after a 412 and goes on if it is
  gone. Only a move within one file system
  is pinned; `fs.Move` to another container or file system copies and calls
  `RemoveAll`, which isn't. The generic move copied first and
  then failed to delete a source with snapshots, after it had replaced the
  destination.
- `fsimpl.CheckNoBackslash` returns the error of the backslash rule of the
  remote file systems with the separator `/`, which `ftpfs`, `sftpfs`,
  `webdavfs` and `smbfs` share.

### Fixed

- `fs.CopyFile` and `fs.Move` into an existing directory joined the name of
  the source unchecked: a name like `..\evil.txt` of a source on a file
  system with the separator `/` was written outside of the directory on
  a file system with the separator `\`, and `Move` removed the source. On
  Windows `NUL` or `a:b` went to a device or an alternate data stream. A name
  that is not one valid name in the directory is now an error wrapping
  `os.ErrInvalid`, like for `CopyRecursive`.
- `ftpfs` `RemoveAll` refuses a directory whose name its listing lists more
  than once, like for a file whose name contains a line feed followed by
  a forged line that lists a directory with the name of a link. On servers
  without MLST support the listing is all that tells a directory from
  a link, so it deleted the files that such a link points to. Servers that
  hide dotfiles from `LIST`, like vsftpd by default, hide them from `ftpfs`
  too; this is documented.

- `CopyRecursive` and `Move` fail with `ErrEmptyPath` when the source or the
  destination has the empty path, like a file URI without a path (`file://`,
  `file://localhost`). Their same-file checks took that path for the working
  directory: copying the working directory to `file://` returned nil without
  copying anything, and so did `Move` from `file://` to `file://localhost`.

- `ftpfs` on servers without MLST support: `Stat`, `Remove`, `RemoveAll`,
  `Move` and `MakeDir` find a symbolic link whose name contains ` -> `, and
  `ListDir` and `ListDirRecursive` of such a link to a directory list the
  directory. The FTP client library cuts the `LIST` line of a link at the
  first ` -> `, so ftpfs reported such a link as missing, and `RemoveAll`
  returned nil and kept it. `ListDir` still names the link by the part
  before the first ` -> `.

- `fs.CleanFilePath` and `fs.JoinCleanFilePath` didn't decode the
  percent-encoded characters of a URI, unlike `File` and `fs.ParseRawURI`:
  `file:///tmp/a%25b` was the path `/tmp/a%25b` instead of `/tmp/a%b`, and
  `s3://bucket/a%20b` the key `a%20b` instead of `a b`. They resolve the
  first part like `File` now, the other parts are names, used verbatim.
  `LocalFileSystem.CleanPath` and `SplitPath` decode a file URI too.
- `File.TrimExt` trimmed the string of the File instead of its path, so it
  could cut at a dot before an encoded separator `%2F` of a URI, or on
  Windows at a dot in a directory or host name of a file URI, like
  `file://fileserver.corp/share/README`, which became another host. It
  trims the decoded path now and returns the File of the trimmed path,
  a local path instead of a file URI for a local file. A trimmed name `~`,
  of `~.zip`, is the local file `./~` instead of the home directory, and
  a name that is only an extension, like `.bashrc`, or that would become
  `.` or `..`, like `..zip` and `...zip` (also percent-encoded in a URL), is
  not trimmed to its directory or its parent.
- `fs.NewSubFileSystem` resolves a URI like `File`: it decodes the
  percent-encoding of a URI of the parent file system, and the URI of
  another file system or a file URI that names no local file, like
  `file://./uploads`, which was the root `/uploads`, is an error wrapping
  `os.ErrInvalid`. An empty `dirPath` is `ErrEmptyPath` instead of the
  working directory or the root of the parent. A relative local root is made
  absolute, on Unix with the working directory without symbolic links, from
  which the system resolves `..`, on Windows like `filepath.Abs`: below a
  relative root like `.` a name like `.env` lost its dot, so `fs.Move` of a
  top-level `.cfg` copied `cfg` and removed `.cfg`, and through a root like
  `..` the absolute target of a new link was stored as a relative path that
  the link's directory resolved outside of the view.
  `LocalFileSystem.CleanPath` and `SplitPath` of a file URI that names no
  local file return the empty path and nil instead of the path of another
  file.
- `fs.TempDir`, `CreateTempFile` and `MakeTempDir` with a `$TMPDIR` that
  begins with a literal `~`, which systemd's `Environment=` doesn't expand,
  returned Files in the home directory instead of below the current
  directory, where `os.CreateTemp` created them, and the errors of local
  `Move` named a destination below a directory `./~` like a path in the home
  directory.

- `azureblobfs` `RemoveAll` stopped with a 409 `SnapshotsPresent` error at
  the first blob with snapshots, after it had already deleted the blobs
  before it, and `Remove` returned that raw error.
- The reader of `azureblobfs` `OpenReader` pins its range requests to the
  ETag the blob had when it was opened (`If-Match`). After the blob was
  replaced, a seek or `ReadAt` returned bytes of the new blob after those of
  the old one; now it returns an error saying that the blob changed while it
  was being read.
- `ftpfs` reports a symbolic link that a server lists with LIST with
  `IsSymlink` set and neither `IsDir` nor `IsRegular` in `ListDir` and
  `ListDirRecursive`, instead of as a regular file. `Stat` follows the listed
  target and describes the file or directory it points to, so
  `fs.CopyRecursive` from `ftpfs` copies a link to a file as a file and fails
  with an error wrapping `errors.ErrUnsupported` before it writes anything
  for a link to a directory, instead of copying that link like a file.
  `Remove`, `RemoveAll` and `Move` still act on the link itself.
  `ListDir` and `ListDirRecursive` of a link to a directory list the
  directory also on servers whose LIST lists a link itself like `ls -l`.
- `ftpfs` `RemoveAll` deletes a symbolic link to a directory instead of the
  files it points to, outside of the removed tree, on servers with MLST
  support, which describe such a link like the directory: it tries `DELE`
  before it deletes the content of a directory.
- A move between file systems lost files when two source names are one entry
  at the destination, like `A.txt` and `a.txt` of a case-sensitive source
  (MemFileSystem, s3fs, azureblobfs, sftpfs on Unix) on the local file system
  of macOS or Windows, smbfs or WebDAV on IIS, or two Unicode normalizations
  of a name on macOS. The second file replaced the first, `Sub` and `sub` were
  merged, the move returned nil and removed the source. Now the move fails
  with an error wrapping `os.ErrExist` that names the entry, and keeps the
  source. So does a move whose destination directory another process
  creates while the move lists the source, instead of replacing that
  process's entries.
- `fs.CopyRecursive` silently replaced an entry it had just written for
  another source name. It now fails with `os.ErrExist`: in directories it
  creates on every file system, and in existing directories on the local
  file system (also through a `SubFileSystem` or as the upper layer of an
  `OverlayFileSystem`). Two hard links of one file in an existing local
  directory are two entries, both are written into the one file, which keeps
  the data written last, like `cp`.
- A copy or move to the local file system wrote source names to other
  entries. On Windows `NUL`, `CON`, `AUX` or `COM1` (on older Windows
  versions also with an extension) went to the device, `NUL` discarding the
  data; `a:b` went to an alternate
  data stream; a trailing dot or space was stripped. A move then removed the
  source. Names that `filepath.Localize` rejects, and on Windows names
  ending in a dot or space or containing `< > " | ? *` or a control
  character, like the S3 key `report?.pdf`, are now errors wrapping
  `os.ErrInvalid`. Between file systems this happens before anything is
  written, also for the names of empty directories and of entries the
  patterns don't select; it also applies to the final name of a moved file.
- `fs.Move` through a `SubFileSystem` onto the same file of a file system
  that is not local, also through two SubFileSystems of one parent, copied
  the file onto itself and removed it, returning nil; a writer that truncates
  like the one of sftpfs emptied it first, also for `fs.CopyFile`. The
  same-file checks of `CopyFile` and of the copy then delete fallback of
  `Move` now also compare by path the entry that the source shows (through
  SubFileSystems to the parent, through an `OverlayFileSystem` to the layer
  that holds it) with the path that the destination writes to, on every file
  system: onto itself is a no-op. Moving an entry of the base layer of an
  overlay to its path in the upper layer, which removing the source would
  remove again, is an error wrapping `os.ErrInvalid`.
- `fs.CopyRecursive` and the copy then delete fallback of `Move` of
  a directory into one of its sub-directories through a `SubFileSystem` of
  a file system that is not local copied the copy into itself until the
  context was done. This is now an error wrapping `os.ErrInvalid` before
  anything is written, also into a sub-directory of either layer of an
  `OverlayFileSystem` directory. Copying a directory onto itself through
  a SubFileSystem is a no-op.
- `CopyRecursive` and moves wrote into an existing named pipe, device or
  socket at the destination (blocking on a pipe until it had a reader)
  instead of replacing it. This is now an error wrapping `os.ErrExist`.
  Local files are told by their file mode, so the placeholders of OneDrive
  files, which Windows reports as irregular, are replaced like regular files;
  writing over other reparse points, like AppExecLinks, fails with the error
  of the write. A special file in the base layer of an `OverlayFileSystem` is
  no error, the write to the upper layer hides it.
- `CopyRecursive` rejects a malformed pattern with an error wrapping
  `path.ErrBadPattern` before it writes anything, also for a file source,
  whose copy ignores the patterns. A copy within one file system created
  the destination first, and a copy of a source without files didn't fail.
- The `os.ErrInvalid` error of `CopyRecursive` for invalid names printed URI
  passwords; it redacts them now.
- `ftpfs` `RemoveAll` on servers with MLST support could delete the files
  that a symbolic link to a directory points to, outside of the removed
  tree, when the server refused to delete the link, for example in a
  directory without write permission. After a failed `DELE` it now deletes
  the content of a directory only if `LIST` of the parent directory lists it
  once and as a directory, and otherwise returns an error wrapping the
  `DELE` error. The client library lists with `MLSD` on these servers, so
  `RemoveAll` of a directory dials a second connection for `LIST`; on a
  server that allows only one connection per user it fails instead of
  deleting. For every such directory that connection changes to the parent
  directory with `CWD` and sends `LIST -a` without a path argument, which
  servers like ProFTPD with `UseGlobbing` and Pure-FTPd would expand as a
  glob pattern, and it is dialed again once for a listing if the server
  closed it while it was idle. A symbolic link whose name contains ` -> `,
  which the client library cuts at the first ` -> `, is still recognized, so
  a forged directory line can't confirm it. The listing of a directory with
  an entry named `-a` is not used: servers that don't parse the options of
  `LIST` (like ftpserverlib with `DisableLISTArgs`) list that entry for
  `LIST -a`, so `RemoveAll` fails for the directories in such a directory.
  The parent directory is listed again for every directory, so a directory
  that another client replaces with a link while `RemoveAll` removes the
  directories next to it is not confirmed from an earlier listing; a
  replacement between the `LIST` and the deletion of the content still goes
  unnoticed. FTP servers on Windows and ProFTPD with `ShowSymlinks off` list
  a link to a directory as a directory with `LIST` too, so `RemoveAll` still
  deletes through such links there, and so do links whose `LIST` line the
  client library can't parse and drops, together with a forged directory
  line, and servers without MLST support that expand glob characters in the
  path argument of `LIST` (wu-ftpd, ProFTPD with `UseGlobbing` but without
  `mod_facts`) for paths with `*`, `?` or `[`.
- `ftpfs` `RemoveAll` kept a dangling symbolic link or a cycle of links on
  servers with MLST support, and `Remove` and `Move` of it failed with
  `os.ErrNotExist`, because MLST follows links and reports such a link as
  missing. They now try `DELE` or the rename for a path that MLST reports as
  missing. If the server refuses the `DELE`, `Remove` and `RemoveAll` return
  its error if `LIST` of the parent directory lists the path, and report the
  path as missing otherwise, also if the directory can't be listed. `Stat`
  still reports a dangling link as not existing.
- `s3fs` `Stat`, the directory check of the writes and `Touch`, and the
  not-empty check of `Remove` read further `ListObjectsV2` pages while a page
  is truncated and has fewer keys than requested, even none, instead of
  deciding from the first page. S3-compatible stores that answer with such
  pages made `Stat` report a directory as missing, let writes create an
  object onto a directory, and let `Remove` delete the marker of a directory
  with content. A truncated page without a new continuation token, also
  with the token of an earlier page, is now an error instead of a listing
  that never ends, and so is a listing that has no decision after 1000
  pages; the pages after a truncated one without a match ask for 1000 keys.

## [1.0.0-beta.3] - 2026-10-24

Third beta: an empty indent of the `…Indent` writers puts every element on its
own line, and `azureblobfs` handles unexpected answers without panicking. All
modules are tagged in lockstep, the `tools` module is not tagged.

### Changed

- `WriteJSONIndent` and `WriteXMLIndent` of `File` and `MemFile`, and
  `NewMemFileWriteJSONIndent`/`NewMemFileWriteXMLIndent`, put every element on
  its own line without indentation when `indent` is empty, instead of writing
  the compact output of `WriteJSON`/`WriteXML`. For JSON that is the output of
  beta.1's `WriteJSON(ctx, v, "")` again. For XML the newlines are new and are
  read back as part of mixed content (character data next to child elements);
  `WriteXML` still adds no whitespace. A NUL byte, which is invalid in XML,
  directly before a `<` in content the encoder writes without escaping
  (`,innerxml`, `,cdata`, `,comment`, names and `xml.Marshaler` tokens) is
  removed together with the line markers.
- Backend dependencies are bumped: `azureblobfs` (azcore v1.23.3, azblob
  v1.8.2), `s3fs` (AWS SDK v1.47.4, service/s3 v1.114.5, transfermanager
  v0.4.19), `sftpfs` (pkg/sftp v1.13.12) and `smbfs` (geoffgarside/ber v1.2.0,
  hashicorp/go-uuid v1.0.4).

### Fixed

- `azureblobfs` returns an error instead of panicking with a nil pointer for a
  download answered with 304 Not Modified (azblob v1.8.2 returns it without
  body and without error) and for a listing answer without a `Blobs` element.
- The reader of `azureblobfs` `OpenReader` returns the bytes at its position
  when a server ignores the Range header, instead of the start of the blob.
- `azureblobfs` `WriteAll` uploads at most 4 blocks in parallel like
  `OpenWriter`, azblob v1.8.1 raised its default to 8 to 96.

## [1.0.0-beta.2] - 2026-10-23

Second beta. It fixes the bugs of a full review of beta.1 (data loss,
security, crashes) and settles the API decisions that freeze with v1.0.0.
Most breaking changes fail to compile, so the compiler finds the call sites;
`docs/MIGRATION_v1.md` of this release lists them in "Upgrading from
v1.0.0-beta.1". All
modules are tagged in lockstep, the `tools` module is not tagged.

### Changed

- **Constructors never register implicitly.** `New…`/`Dial…` return the file
  system, and an error where construction can fail, and don't register it; `…AndRegister` variants register
  and return only an `error`. Every constructor that used to register under a
  plain name changed its signature, so old call sites don't compile instead of
  silently losing the registration: `fs.NewMemFileSystem(opts
  *MemFileSystemOptions, initialFiles...)` (ID, separator, volume and
  read-only are options; `WithID`, `WithVolume` and `NewSingleMemFileSystem`
  are gone), `zipfs`/`tarfs` `NewReader`/`NewWriter(file, id)`,
  `multipartfs.New(form, id)` and `multipartfs.NewFromRequest` (was
  `FromRequestForm`), `s3fs.NewLoadDefaultConfig` and
  `azureblobfs.NewFromConnectionString`. Temporary file systems are used with
  `New`, `fs.Register` and `defer f.Close()`.
- **Registry.** A URI matches a prefix only at a boundary (the URI ends, the
  prefix ends with `/`, or `/` or the separator follows), and the longest
  match over prefixes and aliases wins, so `s3://logs` no longer serves
  `s3://logs-archive/…` and `ftp://user@files` no longer serves
  `ftp://user@files.example.com/…`. `Register` returns an error
  (`ErrAlreadyRegistered`) when another file system holds the prefix and is
  not reference counted any more; `Unregister` and `IsRegistered` compare
  instances. `fs.EnsureRegistered` is an atomic get-or-create with one shared
  connect for concurrent callers and reference counted `free` functions.
  `Close` always unregisters.
- **Per-instance options in every backend, no mutable package config.**
  `s3fs.New(client, bucket, *Options)`, `azureblobfs.New(ctx, client,
  *Options)`, `dropboxfs.New(ctx, token, *Options)`, `sftpfs.Dial(ctx,
  address, *Options)` (password, public keys, agent and keyboard-interactive
  via `Auth`, host key callback that fails closed, timeouts, keep-alive,
  retries, `DialContext`), `ftpfs.Dial(ctx, address, *Options)` (credentials
  moved into the options), `smbfs` `Options.DialContext`. The package
  variables `s3fs.MultipartUploadThreshold`/`MultipartDownloadThreshold`,
  `sftpfs.MaxConnectRetries`/`InitialRetryBackoff`/`URLHostKeyCallback` and
  `httpfs.Client` are gone; all `DefaultPermissions`/`DefaultDirPermissions`
  are constants. `httpfs` has an exported `FileSystem` type with
  `New(prefix, *Options)` and `NewAndRegister`, for example to use an
  authenticating client for `https://api.example.com/`; its `Close` unregisters it,
  `Default` and `DefaultTLS` stay registered.
- **Error contract.** The typed errors (`ErrDoesNotExist`, `ErrPermission`,
  `ErrAlreadyExists`, `ErrIsDirectory`, `ErrIsNotDirectory` and the new
  `ErrDirectoryNotEmpty`) are created for a `FileReader`; `File()` returns
  `(File, bool)`, the new `FileReader()` the passed reader, and every typed
  error matches `errors.Is(err, fs.ErrIsDirectory{})` and so on. They stay
  comparable for non-comparable readers like `MemFile`, so `errors.Is` never
  panics. `ErrEmptyPath` is a constant that no longer wraps `os.ErrNotExist`,
  so `Remove("")` is an error. Files of unregistered prefixes report
  `ErrInvalidFileSystem` with the URI (password redacted) instead of
  "write-only". New sentinels `ErrFileSystemsDoNotMatch` and
  `ErrAlreadyRegistered`. Error messages never contain passwords, SAS
  signatures or URL queries.
- **Move, Rename and CopyFile onto an existing destination** behave the same
  on every file system: an existing file is replaced, an existing directory
  is an error wrapping `os.ErrExist` (`ErrIsDirectory` for `CopyFile`) and is
  never merged or deleted, a directory onto a file is `ErrIsNotDirectory`,
  moving a directory into itself is an error wrapping `os.ErrInvalid`.
- **Implementer interfaces.** `MoveFileSystem.Move` and
  `TruncateFileSystem.Truncate` take a ctx; `SymbolicLinkFileSystem` has
  `Lstat` instead of `IsSymbolicLink`; `XAttrFileSystem.SetXAttr` takes the
  portable `XAttrFlags` (`XAttrCreate`, `XAttrReplace`); `PermissionsFileSystem`
  embeds `FileSystem`; `RenameFileSystem` and `ListDirMaxFileSystem` are
  removed (Rename is a Move within the directory). New `WriteAborter`, which
  the package uses to discard uploads that commit on Close when a copy fails,
  and `URIFileSystem` for file systems whose paths are escaped URIs.
  `fsimpl.PathHelper` is no longer embedded as an exported field and lost
  `IsAbsPath`, `AbsPath` and `IsHidden`. `Event` has go-fs owned constants
  (`EventCreate`, …) instead of fsnotify values, and the callbacks of one
  watch are called serially in event order.
- **File API.** `File.Rename`/`Renamef` take a ctx (without native move they
  copy); `File.Lstat` is new and `ReadSymbolicLink` returns the raw target
  string; `FileReader` gains `Stat` and `IsSymbolicLink`; `Glob` yields
  `iter.Seq2[File, error]` with pattern, listing and ctx errors, `MustGlob` is
  removed; `WriteJSON`/`WriteXML(ctx, input, perm...)` and
  `WriteJSONIndent`/`WriteXMLIndent(ctx, input, indent, perm...)` (same for
  `MemFile` and `NewMemFileWrite*`); `ServeFileHTTP(w, r, file, contentType
  string)`; `TempFile(ext)`/`CreateTempFile(ext)`;
  `ContentHashFuncFrom(newHash func() hash.Hash)`; `CopyFileBuf(ctx, src,
  dest, buf []byte, perm...)`; `fs.ReadAll(ctx, r)`/`fs.WriteAll(ctx, w,
  data)` (were `ReadAllContext`/`WriteAllContext`); `ReadSeekCloser` is
  `ReadAtSeekCloser`.
- **fstest** no longer depends on testify, derives every name from the seed,
  has `Config.Skip` and many new contract checks (errors, closed file systems,
  cancellation, overwrite semantics, moves into itself, content above 1 MiB,
  `WriteAborter`, URI boundary and round trip). The Docker helpers moved to
  `internal/dockertest`.
- `s3fs` uses `feature/s3/transfermanager` instead of the deprecated
  `feature/s3/manager`; `smbfs` uses the maintained `github.com/cloudsoda/go-smb2`
  fork (GO-2026-5051); dependencies are bumped (x/net, x/text, x/crypto,
  x/sys, AWS SDK, jlaffaye/ftp v0.2.4, Dropbox SDK v6.6.2).
- **Copies never take over setuid, setgid and sticky bits.** `CopyFile`,
  `CopyRecursive`, emulated moves, the overlay copy-up and
  `MemFileSystem.CopyFile` give the destination only the 9 permission bits of
  the source; pass `perm` to set special bits. A copy from a read-only file
  system (uploads, archive entries, `StdFileSystem`) gets the owner write bit,
  so an upload copies as 0644 instead of 0444. `NewFileInfo` (Local,
  `StdFileSystem`, sftpfs, smbfs) reports the special bits.
- **Directory links in recursive walks.** `ListDirRecursive` (native and
  emulated) never descends into a symbolic link to a directory, like
  `filepath.WalkDir`: the link itself is passed to the callback with
  `IsSymlink` true and `IsDir` false; a link at the start of the listing is
  followed. `CopyRecursive` and moves recreate a link to a directory as a
  link with its verbatim target within one file system instance that
  supports links. Between different instances, or if the destination can't
  create links, they fail before writing anything with an error wrapping
  `errors.ErrUnsupported`; links to files are copied as files. Copies never
  write through a symbolic link below the destination root, a link where a
  file or directory is to be written is an error wrapping `os.ErrExist`;
  this assumes nobody else changes the destination during the copy.
- **XAttr errors.** `XAttrCreate` on an existing attribute wraps
  `os.ErrExist`; `XAttrReplace` and `GetXAttr`/`RemoveXAttr` of a missing
  attribute wrap `os.ErrNotExist` (Local and MemFileSystem); fstest checks it.
- **Archive names.** `fs.Zip` and `ZipMemFiles` reject names that escape
  with `..`, names with a backslash and absolute names (the leading slash of
  a `MemFile` name is dropped) with an error wrapping `os.ErrInvalid`, so every archive
  they write unzips with `UnzipToMemFiles`; `zipfs.Reader` skips symbolic
  links, devices and FIFOs like `tarfs`.
- **Root directories.** `Remove` and `RemoveAll` of the root return an error
  wrapping `os.ErrInvalid` in every file system, also for relative paths of
  the root like `"."` in sftpfs and ftpfs, instead of deleting the whole
  bucket, container or server tree in s3fs, azureblobfs, sftpfs and ftpfs and
  calling `os.RemoveAll("/")` for the root of a local volume.
- **Paths.** Only a `~` at the start of the first part of a Local path means
  the home directory, a directory named `~` is written `./~`; a SubFileSystem
  stores relative link targets with `..` as paths of the parent; smbfs paths
  and link targets containing `\`, and link targets with a drive letter, are
  errors wrapping `os.ErrInvalid`; `TempFile` returns `InvalidFile` for an extension with a
  path separator; `StdFS` and SubFileSystems of Local apply the `os.DirFS`
  name rules (Windows device names, `\`, `:`, NUL) to the local file system
  only.
- **Same file under two names.** `LocalFileSystem.Move` renames a file onto
  its own directory entry under another spelling (case, Unicode
  normalization) and moves a file with more than one hard link through a
  temporary `.gofs-move-*` name, so it never removes the only link of a file;
  moves through bind mounts, symbolic links to a parent or a SubFileSystem
  onto the same file never copy and remove it, also through the local layers
  of an `OverlayFileSystem`. Moving a symbolic link onto the file it points
  to is an error wrapping `os.ErrInvalid`, like `mv` reports "are the same
  file", in Local, Mem, sftpfs, smbfs and the move emulation; `CopyFile` of a
  file onto itself through another path is a no-op. `fs.Move` of a directory
  to a name that only differs in case renames it.
- `ServeFileHTTP` passes seekable readers to `http.ServeContent` (local files
  use sendfile again), serves multi-range requests only from local files and
  in-memory readers (other readers answer with the whole content, so a
  request can't make a backend read the file once per range) and streams a
  file of unknown size.
- ftpfs and smbfs reject addresses with an unencoded `@` after the host like
  sftpfs; webdavfs rejects a base URL whose host has a port and whose path
  has a raw `@` without user info, or that has a password and an `@` after
  the host (write `%40`, or pass the credentials with `Options`). Error
  messages redact everything up to the last `@` of a URI with a password, so
  they can lose the host but never show a password.
- webdavfs follows no redirects to another host or port or from https to
  http, unless the `CheckRedirect` of `Options.Client` allows them, and then
  without credentials.
- sftpfs rejects addresses with an unencoded `@` after the host (`/`, `?` and
  `#` of the user info must be percent-encoded), drops a connection only after
  `KeepAliveCountMax` unanswered keep-alives and never for an SFTP status
  reply.
- `uuiddir.Enum` follows links to directories, multipartfs ignores form
  fields with an empty name, `OverlayFileSystem` documents that its layers
  must be case-sensitive.

### Added

- `fs.EnsureRegistered`, `fs.WriteAborter`, `fs.URIFileSystem`, `fs.XAttrFlags`,
  `File.Lstat`, `fs.NewStdDirEntry`, `fs.PermissionsFromFileMode`,
  `fs.UnzipToMemFiles` size cap (`UnzipToMemFilesMaxSize`), `fs.Event…`
  constants, `httpfs.New`/`NewAndRegister`, `smbfs.EnsureRegistered`,
  `dropboxfs.New`, `s3fs.New`, `NewMemFileSystemAndRegister`,
  `sftpfs.Options.HostKeyAlgorithms`, `sftpfs.KeepAliveCountMax`,
  `fsimpl.RedactURI`, `fsimpl.RedactAddress` and
  `fsimpl.RedactAddressWithoutScheme`.
- Streaming uploads in s3fs (multipart), azureblobfs (blocks) and dropboxfs
  (upload sessions, also above 150 MiB); multipart copies above 5 GiB in s3fs;
  native `MakeAllDirs` for the zip and tar writers.
- The root module builds on freebsd, netbsd, openbsd, solaris, illumos,
  dragonfly, aix, wasip1 and js/wasm.
- dropboxfs runs the conformance suite offline against an in-memory fake of
  the Dropbox API; sftpfs and ftpfs run it against in-process servers.
- CI: Go `stable` next to the go.work version, cross-compile jobs,
  `govulncheck`, `go mod tidy -diff` and `GOWORK=off` builds per module, lint
  on all three OSes, Dependabot; `tag-release.sh` tags all modules in lockstep
  and creates the GitHub release; `SECURITY.md`.

### Fixed

- Links created through a SubFileSystem escaped its root when one was created
  below another; names like `~/x` reached `$HOME` through `File(".").StdFS()`
  and SubFileSystems of Local; smbfs passed `..\` to the server, so
  SubFileSystems and CopyRecursive destinations on SMB were escaped.
- Passwords stayed in error messages for URIs that `url.Parse` rejects (a
  file named `100%.txt`) or misreads as `host:port`, and for passwords with
  `/`, `?` or `#` in sftpfs, ftpfs, smbfs and webdavfs addresses;
  httpfs transport errors kept presigned URL signatures; webdavfs redirects
  sent the basic auth and `Options.Header` to other hosts and over plain HTTP.
- `ServeFileHTTP` read a file that can't seek again for every range of a
  multi-range request, lost sendfile for local files and answered 500 for a
  file of unknown size.
- A failed copy onto an existing symbolic link deleted the link, and a link
  couldn't replace an existing file in the move emulation; Local `Move` onto a
  hard link of the source kept the source; ftpfs `Move` deleted the
  destination when the server refused the source; sftpfs (without
  posix-rename) and webdavfs moves deleted the source on a case-only rename
  or through an aliased path; dropboxfs `CopyFile` deleted the destination
  when the source had become a folder.
- Copying archive entries with setuid or setgid bits as root created setuid
  files; recursive copies followed directory link cycles until `ELOOP` and
  wrote about 40 nested partial copies; moving a file onto itself through
  bind mounts or a symbolic link to its directory deleted it.
- `EnsureRegistered` waiters got the creator's context cancellation; smbfs
  reconnect waiters dialed one after another after a dial timeout, a session
  dialed right before the context ended leaked, a connection broken during
  the checks of a Move wasn't retried; ftpfs leaked a connection when `Close`
  raced a running operation; sftpfs dropped the shared connection for status
  replies mentioning "connection reset" and killed slow downloads after one
  late keep-alive answer.
- `Close` contract: smbfs `io.Copy` on open files and `Remove` of the root,
  and sftpfs `Move`, answered without `ErrFileSystemClosed` after `Close`.
- azureblobfs `Touch` overwrote a blob created concurrently or hidden by an
  empty listing page, and `Remove` deleted the marker of a non-empty
  directory after an empty listing page; smbfs `CreateSymbolicLink` panicked
  for the targets `.` and `./`; dropboxfs returned a raw error for a source without
  write permission; sftpfs `ListDirRecursive` of a link to a directory
  returned only the link.
- zipfs listed symbolic links as regular files whose content was the target;
  `ZipMemFiles` wrote names that `UnzipToMemFiles` rejects; multipartfs
  overflowed the stack for a field with an empty name; `uuiddir.Enum` skipped
  linked level directories; the overlay returned Files with the volume of a
  layer; the XAttr errors of Local and MemFileSystem didn't match
  `os.ErrExist`/`os.ErrNotExist`; smbfs built invalid prefixes for `host:` and
  IPv6 zones.
- `ParseRawURI` allocated for every registered file system, `CopyFile` stat'ed
  the destination twice, `ReadAll` of httpfs, s3fs, azureblobfs and webdavfs
  grew the buffer instead of using the content length, the dropboxfs cache
  scanned all entries for every insert when full.
- Copy and Move reported success for a failed upload (the writer's Close
  error was dropped) and Move then deleted the source; a canceled or failed
  copy now aborts the upload and never removes the source.
- `Rename("")`, `Rename(".")` and `Rename("..")` deleted the file on file
  systems without native move; moving a directory into itself recursed until
  the path was too long; the RemoveAll emulation followed symlinks out of the
  tree; the ListDirRecursive emulation swallowed callback errors.
- webdavfs `Move`/`CopyFile` sent `Overwrite: T` and deleted an existing
  destination directory tree; `RemoveAll` did nothing on nginx; Apache
  redirects turned PROPFIND/DELETE/MOVE into GET.
- FTP command injection through CR/LF in paths; httpfs `Join("..")` could
  escape the host (SSRF); sftpfs and ftpfs registered credential URLs in
  `init`, so importing them made any URL dial out; `SubFileSystem` paths
  escaped the root through `..\`; `StdFS.Stat`/`Sub` accepted `..`; tar
  entries like `..\..\evil.txt` extracted outside the destination.
- The local watcher crashed the process when `Close` ran during a callback;
  sftpfs never closed the SSH connection and leaked one on every ctx timeout;
  a closed file system could stay registered forever after a race in
  `EnsureRegistered`; MemFileSystem panicked and deadlocked after `Close`.
- MemFileSystem shared byte slices with callers and open readers; writes to
  directories and through symlinks were stored on the wrong node; the
  overlay resurrected removed base contents and lost concurrent appends.
- sftpfs listings re-delivered entries and lost the callback error; ftpfs
  retried appends twice; non-idempotent operations are no longer retried after
  their request was sent; Dial honours ctx through the handshake.
- httpfs decoded and path-cleaned query strings (presigned URLs broke) and
  the extension of `report.pdf?x=1` was `.pdf?x=1`; RangeReader reported a
  truncated body as a complete file; tar and zip archives with duplicate
  entries returned corrupt content; `ContentHashFuncFrom` returned wrong
  hashes from the second call; Glob panicked when the loop was left early.
- s3fs copy sources with `+` failed; Touch wiped object metadata on s3fs and
  azureblobfs; keys like `d//x.txt` made a directory list itself; Dropbox
  uploads above 150 MB failed; the Dropbox metadata cache grew without bound.
- `Local` returned raw `EISDIR`/`ENOTDIR`/`ENOTEMPTY` errors, moved despite a
  canceled ctx and merged into existing directories on cross-device moves; a
  zero-value `LocalFileSystem` created mode 0000 files; `~foo` expanded to
  `$HOME/foo`.
- ftpfs: Append ran twice after a lost reply, ListDirRecursive returned
  partial results without an error, Dial ignored ctx during login, Close
  waited behind hung operations, data connections went to the IP of the PASV
  reply, FTPS servers that require TLS session reuse rejected transfers,
  `DebugOut` logged the password, IPv6 addresses without a port failed.
- smbfs: `Options.Password` was ignored for a username from the address,
  sessions dropped by the server were never reconnected, ReadAt at the end
  didn't return `io.EOF`, Move replaced empty directories, symlink targets
  lost their leading `/`; anonymous guest shares work.
- The root module did not compile on freebsd, netbsd, openbsd, solaris and
  wasm; `./test-workspace.sh` failed on Go 1.27 because of the pinned
  staticcheck version; the azureblobfs and smbfs dependencies had known
  vulnerabilities.

### Removed

- `fs.Remove(uris ...string)` and `fs.RemoveFile` (use `RemoveFiles` or the
  method expression `File.Remove`), `fs.MustGlob`, `File.MustGlob`,
  `fs.NewSingleMemFileSystem`, `MemFileSystem.WithID`/`WithVolume`,
  `fs.WriteSeekCloser`, the `Permissions.CanXxx` methods (use `Can`),
  `fs.RenameFileSystem`, `fs.ListDirMaxFileSystem`,
  `fsimpl.NewFileBufferWithClose`, `fsimpl.DirTreeNode` (now
  `internal/dirtree`), `fstest.DockerAvailable`/`DockerSetupFailed`.

## [1.0.0-beta.1] - 2026-10-20

First beta of the v1 API; further beta releases iterate on it before
v1.0.0 freezes the API. Upgrading from v0.x is mechanical, see
`docs/MIGRATION_v1.md`; the design decisions are recorded in
`docs/V1_ROADMAP.md`. All modules (`s3fs`, `sftpfs`, `ftpfs`, `dropboxfs`,
`webdavfs`, `smbfs`, `azureblobfs`) are tagged in lockstep; the `tools`
module only pins development tools and is not tagged.

### Changed

- **`FileSystem` interface redesigned (Phase 3).** The core interface holds
  the primitives only: `ID() string`, `Prefix`, `Name`, `String`, `Separator`,
  `ReadableWritable`, `RootDir`, `CleanPath`, `Stat(path) (*FileInfo, error)`,
  `ListDir(ctx, dirPath, patterns, callback)`, `OpenReader(path) (io.ReadCloser,
  error)`, `Close`. Writing moved to `WriteFileSystem` (`OpenWriter`, `MakeDir`,
  `Remove`); read-only file systems implement no write stubs, the package
  returns `ErrReadOnlyFileSystem` / `ErrWriteOnlyFileSystem` itself based on
  `ReadableWritable`. Permissions are a single `Permissions` value (zero means
  the file system default). Removed from the interface: `URL`,
  `CleanPathFromURI`, `JoinCleanFile`, `JoinCleanPath`, `SplitPath`,
  `SplitDirAndName`, `MatchAnyPattern`, `IsHidden` (`HiddenFileSystem`,
  default dot rule), `IsSymbolicLink` (part of `SymbolicLinkFileSystem`),
  `IsAbsPath`/`AbsPath` (`AbsPathFileSystem`, which also absorbs `RelPath`),
  `OpenReadWriter` (`ReadWriterFileSystem`). `ExistsFileSystem.Exists` returns
  `(bool, error)`, `ListDirRecursiveFileSystem.ListDirRecursive` takes the
  patterns before the callback, `CopyFileSystem.CopyFile` lost the buffer
  parameter, `MoveFileSystem.Move` always gets the final destination path
  (`File.MoveTo` resolves "into directory"), new `RemoveAllFileSystem` and
  `PrefixAliasFileSystem` (sftpfs/ftpfs default ports). `ReadOnlyBase` and
  `FullyFeaturedFileSystem` are gone. `FileInfo` gained `IsSymlink` and `Sys`.
  `ParseRawURI` decodes URL escapes only for URIs with a scheme, and only in
  the path after the prefix, so a local file literally named `a%20b` is
  reachable. The URI of a path escapes every `%` as `%25`, see Fixed.
- **Backends implement only the optional interfaces they do better than the
  generic emulation.** `dispatch.go` already emulates `Exists`, `ReadAll`,
  `Touch`, `Append`, `OpenAppendWriter`, `OpenReadWriter` and `Truncate` on top
  of the core primitives, so a backend that had no native advantage now drops
  its implementation rather than restating the emulation. Behaviour is
  unchanged for callers, who reach these through the `File` API either way.
- `LocalFileSystem.ID()` returns the real id of the root file system (statfs
  `f_fsid` on Unix, the volume serial number on Windows); `Stat` follows
  symbolic links and reports `IsSymlink`; the default permissions come from the
  receiver instead of the `Local` singleton; `MakeAllDirs` on an existing file
  reports `ErrIsNotDirectory`; `Watch` expands a leading `~`.
- `File.Touch` on a file system without native touch creates a missing file and
  returns `ErrUnsupported` for an existing one instead of truncating it;
  `File.RemoveRecursive` no longer fails for a missing path and uses native
  `RemoveAll` where available; `File.IsSymbolicLink` is false on file systems
  without symbolic link support.

- **`File`, `FileReader` and `MemFile` follow the context rule (Phase 4).**
  A method takes `ctx` first only if it is a potentially long-running read or
  write: content transfer (`ReadAll`, `ReadAllString`, `ContentHash`,
  `WriteAll`, `WriteAllString`, `Truncate`, `MoveTo`), directory iteration
  (`ListDir*`, `Glob`, `MustGlob`, `RemoveRecursive`, `RemoveDirContents*`) and
  `TempFileCopy`, `uuiddir.Remove`, `uuiddir.RemoveDir`. The `*Context` twins
  are gone. See `docs/MIGRATION_v1.md` for the rename table and sed recipes.
- `File.IsWritable` is true for an existing writable directory as well;
  `StdFS` accepts every `io/fs.ValidPath` name (like `dir/.gitignore`);
  `MakeTempDir` uses `os.MkdirTemp`; `LocalFileSystem.Close` stops the watcher
  goroutine; `MemFileSystem` ids are random strings instead of heap addresses.
- The test suite is green on Windows and the Windows CI job is blocking:
  `StdFS` rejects names containing `\` or `:` on Windows like `os.DirFS`,
  `LocalFileSystem` XAttr methods return `ErrUnsupported` on platforms
  without extended attributes, `zipfs.NewWriter` closes the underlying
  file on `Close` (the handle used to leak), and `fs.Glob` yields files
  cleaned for their file system's separator.

- **s3fs rework (Phase 5).** Object keys are derived consistently from the
  rooted file system paths (objects used to be written with a leading slash
  but listed without). `Stat` recognises marker and implicit directories,
  `MakeDir` on an existing path wraps `os.ErrExist`, `Remove` wraps
  `os.ErrNotExist` and refuses non-empty directories, `RemoveAll` uses
  batched `DeleteObjects`, `ListDirRecursive` is a single paginated listing,
  `OpenReader` streams the object body, `OpenReadWriter` creates a missing
  object, `CopyFile` URL-encodes the copy source. `MultipartUploadThreshold`
  and `MultipartDownloadThreshold` are variables now. The `Watch` stub and
  the `Exists` method are gone (the generic emulations cover both).
- **sftpfs rework (Phase 5).** A lost connection is reconnected with the
  stored credentials and host key callback and the operation retried once;
  the old reconnect code was unreachable and would have accepted any host
  key. URIs with embedded credentials (`sftp://user:pw@host/…`) now require
  `sftpfs.URLHostKeyCallback` to be set (use `sftpfs.AcceptAnyHostKey` for
  the old behaviour). Native `MakeAllDirs`, `ListDirRecursive`, `RemoveAll`,
  `SetPermissions` and symbolic link support; `Stat` reports symlinks; the
  `perm` argument is applied to created files and directories.
- **ftpfs rework (Phase 5).** `Dial`, `DialAndRegister` and
  `EnsureRegistered` take `*ftpfs.Options` (nil for defaults) instead of a
  debug writer; FTPS verifies the server certificate unless
  `Options.InsecureSkipVerify` is set; `ftps://` is explicit TLS on port 21
  and implicit TLS on port 990. Operations are serialised on the single
  control connection, a lost connection is reconnected and the operation
  retried once, `OpenReader` streams over a dedicated connection. FTP reply
  codes are checked instead of reply texts; `Remove` no longer tries `RMD`
  for a file that could not be deleted; `MakeDir` on an existing path wraps
  `os.ErrExist`; native `RemoveAll` and `ListDirRecursive`. The ftpfs tests
  run the conformance suite for FTP and FTPS against an in-process server
  on every platform; the dockerized vsftpd is gone.
- `httpfs` streams `OpenReader` from the GET body without a HEAD request
  first, uses `http.NewRequestWithContext` for `ReadAll`, and makes the
  `*http.Client` injectable via `httpfs.Client`. `multipartfs.EscapePath`
  (a stub that only replaced quotes) is removed. `CopyRecursive` creates
  missing destination directories with `MakeAllDirs`.
- **dropboxfs rework (Phase 5).** `NewAndRegister(ctx, token, cacheTimeout,
  mute)` fetches the account and returns an error; `ID()` and the prefix
  are derived from the account id instead of a random string. Only typed
  API errors are mapped to `os.ErrNotExist` / `os.ErrExist`; `Touch` of an
  existing file returns `ErrUnsupported`; `Remove` refuses a non-empty
  folder; native `RemoveAll`; `OpenReader` streams the download; the
  metadata cache is invalidated on writes.
- The 23 `fs.Permissions` values (`UserRead`, `AllReadWrite`, ...) are `const`
  instead of `var`, so they can't be reassigned by a consumer and can be used
  in constant expressions.
- `zipfs.Reader.ID()` returns the prefix of the archive (`zip://<id>`) like
  `zipfs.Writer`, `tarfs` and `multipartfs`, instead of the prefix without
  the scheme that it inherited from the embedded `fs.StdFileSystem`.
- The s3fs tests run against Adobe's S3Mock (`adobe/s3mock:5.2.3`) instead
  of MinIO, whose Docker images were removed.

### Added

- A README for every module and every sub package that implements a
  `FileSystem`: `sftpfs`, `ftpfs`, `webdavfs`, `smbfs`, `azureblobfs`,
  `tools`, `httpfs`, `zipfs`, `tarfs` and `multipartfs`, next to the
  existing ones for `s3fs` and `dropboxfs`.
- Runnable `Example` functions for the `fs`, `httpfs`, `zipfs`, `tarfs`,
  `multipartfs` and `uuiddir` packages, and compile-only examples for the
  constructors of the seven backend modules, so the documented usage is
  verified by `go test` and shown on pkg.go.dev.
- A doc comment on every exported symbol of every package.
- `fs.StdFileSystem` adapts any `io/fs.FS` (`embed.FS`, `os.DirFS`,
  `zip.Reader`, `testing/fstest.MapFS`) as a read-only file system with the
  prefix `stdfs://<id>`; the counterpart of `StdFS`.
- `fs.SubFileSystem` is a view of a directory of another file system with
  the prefix `sub://<id>`, forwarding every operation (including the
  optional interfaces) to the parent with translated paths.
- `smbfs` module: an SMB2/3 client file system on the pure Go go-smb2,
  with native append and read-write handles, `Truncate`, `Touch`,
  `MakeAllDirs`, `RemoveAll`, server-side `Move`, `SetPermissions`
  (read-only attribute) and symbolic links where the server allows them;
  tested against a Samba container.
- `azureblobfs` module: Azure Blob Storage with marker-blob directories,
  seeking reads via range requests, server-side `CopyFile` and `Touch` via
  metadata; tested against the Azurite emulator.
- `fstest.Config.PermissionMask` declares which permission bits a file
  system stores, so the suite checks `SetPermissions` for those bits only.
- `webdavfs` module: a WebDAV client file system with the standard library
  only (`PROPFIND` for `Stat` and `ListDir`, `PUT`, `MKCOL`, `DELETE`,
  native `MOVE` and `COPY`, seeking reads with `Range` requests), tested
  against an in-process `golang.org/x/net/webdav` server.
- `fs.OverlayFileSystem` stacks a writable upper layer on a read-only base
  with the prefix `overlay://<id>`: reads fall through, listings are the
  union, writes go to the upper layer with copy-up for in-place changes,
  removed base entries are hidden by in-memory whiteouts.
- `fs.NewStdFileSystemWithPrefix` builds a `StdFileSystem` with a scheme of
  its own; zipfs uses it: `zipfs.Reader` is a `StdFileSystem` over
  `archive/zip.Reader` and `zipfs.Writer` the sequential writer,
  replacing the mode-switching `ZipFileSystem` type. Reader listings are
  sorted by name and report the modes stored in the archive.
- `tarfs`: read-only and write-only file systems for tar archives,
  optionally gzip compressed, mirroring `zipfs` with separate `tarfs.Reader`
  and `tarfs.Writer` types (root module, standard library only).
  `fsimpl.DirTree` is the directory tree of archive entries (formerly
  internal to zipfs).
- `fs.CreateTempFile` creates a temporary file atomically (`fs.TempFile` only
  returns a path).
- **`fstest.RunConformance`** replaces `fs.RunFileSystemTests` and the `tests`
  package. The suite seeds one directory tree, reads it back through the
  `FileSystem` methods and the `File` API on every backend including the
  read-only ones, verifies content (not just existence) for every write
  operation and optional interface, and checks the error contract:
  `os.ErrNotExist`, `os.ErrExist`, `ErrReadOnlyFileSystem`,
  `ErrWriteOnlyFileSystem`, `ErrFileSystemClosed`, context cancellation.
  httpfs, zipfs and multipartfs now run it too.
- CI runs build, vet, race tests, staticcheck and gosec for every module on
  ubuntu, macOS and Windows (Windows tests non-blocking for now).
- **`fsimpl.PathHelper`** implements the path methods of a `FileSystem`
  (prefix stripping, joining, cleaning, splitting, URL, hidden check) for a URI
  prefix, separator and optional volume; every backend embeds it instead of
  duplicating the same code. sftpfs and ftpfs now also resolve URIs that carry
  the default port (`sftp://u@h:22/x`, `ftp://h:21/x`, `ftps://h:990/x`).
- `fsimpl.EscapeURIPath` and `fsimpl.UnescapeURIPath` convert between a file
  system path and the path part of its URI, for implementations that build
  URIs without `PathHelper.URL`.
- `fsimpl.NewWriteOnCloseFileBuffer` for file systems that upload whole files
  on Close; `fsimpl.FileBuffer.Truncate`.
- **`fsimpl.RangeReader`** implements `io.ReadSeekCloser` and `io.ReaderAt`
  over a backend that serves byte ranges; webdavfs and azureblobfs share it
  instead of each carrying a private copy.
- `multipartfs.New` wraps a `*multipart.Form` that was parsed by the caller
  (`FromRequestForm` uses it); `MultipartFileSystem.FormValue` and
  `FormValues` read the non file form fields.

### Fixed

- **File names that look URL escaped keep their name on every file system.**
  `ParseRawURI` decodes the URL escapes of a URI with a scheme, but the URIs
  built from paths (`File.Join`, `File.Dir`, `File.URL`, the `FileInfo.File`
  of listings, `PathHelper.URL` and `JoinCleanURI`, `LocalFileSystem.URL`)
  did not escape them: `memFS.RootDir().Join("a%20b.txt")` created
  `a b.txt`, and an S3 key `100%25.txt` was read as `100%.txt`. The URI of a
  path now escapes every `%` as `%25`, `ParseRawURI` decodes only the path
  after the prefix (so a prefix with escapes, like an smbfs user name,
  resolves too), `File.Ext` is taken from the decoded path, `SubFileSystem`
  and `OverlayFileSystem` decode the files of their layers, and webdavfs no
  longer decodes PROPFIND hrefs twice. The conformance suite seeds a file
  named `100%25 a%20b.txt` on every backend.
- s3fs multipart uploads (`WriteAll` from `MultipartUploadThreshold` on)
  use the `RequestChecksumCalculation` of the client: the SDK uploader always
  sent CRC32 part checksums, so a client configured with `WhenRequired` for
  a service without checksum support could not complete them. `Touch` of an
  existing object returns an `fs.ErrUnsupported` error when the service
  refuses to copy the object onto itself.
- **multipartfs files open their own upload for every file and field name.**
  A file `..%2Fother%2Fx.txt` uploaded under the field `doc` read the upload
  `x.txt` of the field `other`, and files named like `report%201.pdf`,
  `100%25.txt` or `a%2Fb.txt` did not exist. File names now keep their
  name, and the directory name of a field is escaped (`%` as `%25`, `/` as
  `%2F`, `.` and `..` as `%2E` and `%2E%2E`) and unescaped after the path is
  split, so field names like `a/b` or `..` work and no name can address an
  upload of another field.
- The generic `OpenAppendWriter` emulation (used by file systems without a
  native append writer) overwrote the beginning of the file instead of
  appending.
- `s3fs.DefaultDirPermissions` was `0660 + 0666`, which cleared the user
  write bit and made `File.IsWritable` false for new S3 objects.

- `JoinCleanPath` no longer modifies the passed slice (all file systems).
- `fsimpl.FileBuffer.WriteAt` no longer panics on a negative offset and honors
  the `io.WriterAt` contract; `Stat` of a buffer without a `FileInfo` returns an
  error instead of a nil `FileInfo`.
- `CleanPathFromURI` returns a cleaned path on every file system; `IsHidden`
  applies the dot rule on sftpfs, ftpfs and httpfs (was always false); `AbsPath`
  on sftpfs and ftpfs returns a rooted path instead of a URI.
- `MemFileSystem`: paths with the `\` separator are cleaned correctly,
  `Remove` refuses non-empty directories, `Stat`/`OpenReader`/`ReadAll` follow
  symbolic links, and operations after `Close` return `ErrFileSystemClosed`.
- httpfs: `Join` no longer produces `http:///host/...` URLs, and file infos
  are readable (`IsReadable` was always false).
- zipfs: listed files carry the `zip://` prefix, recursive listing lists files
  only and returns an error instead of panicking on conflicting entries,
  `Remove` reports `ErrReadOnlyFileSystem` and `Stat` reports
  `ErrFileSystemClosed` after `Close`.
- multipartfs: real sizes instead of `-1`, prefixed `FileInfo.File`,
  `ErrDoesNotExist`/`ErrIsNotDirectory` from listing, idempotent `Close`.
  Every method reports `ErrFileSystemClosed` after `Close` instead of serving
  the parts that are still in memory; the root directory exists and can be
  stat-ed; `ListDir` applies the patterns to the form field directories too;
  files uploaded under an already used name (or under a name that is not a
  usable path element like `..`) get a unique file system name instead of
  shadowing each other. Uploaded files carry no modification time, so
  `FileInfo.Modified` is the zero time.
- sftpfs: `MakeDir` on an existing path wraps `os.ErrExist`, listing a file
  reports `ErrIsNotDirectory`.
- uuiddir: `Make` created `baseDir` instead of the UUID directory, `RemoveDir`
  accepted siblings sharing the path prefix (`/base` vs `/basement`), `Enum`
  aborted on one unparsable directory.

### Removed

- `fs.RunFileSystemTests` and the `tests` package (use `fstest.RunConformance`).
- `File.ListDirChan`, `File.ListDirRecursiveChan`, `File.GobEncode`/`GobDecode`
  (`FileReader` no longer requires `GobEncode`; `MemFile` keeps it), `fs.MemDir`,
  `fs.FileInfoCache`, all `*Context` method twins.
- `fs.ReadOnlyBase`, `fs.FullyFeaturedFileSystem`, `fs.RelPathFileSystem`
  (merged into `fs.AbsPathFileSystem`), `s3fs` `Watch` and `VolumeName` stubs,
  `fsimpl.DirEntryFromFileInfo`, `fsimpl.NewReadonlyFileBufferWithClose`,
  `fsimpl.ReadWriteAllSeekCloser.InvalidateBuffer` (unused).
- `fs.MemFileSystem.ReadAll` on a directory returns `ErrIsDirectory` instead
  of empty data.

## [0.1.0] - 2026-06-30

First release, and a v1.0 preparation pass: a broad audit of the library that
fixes data-loss and crash bugs across the backends, tightens the public API, and
adds cross-backend test coverage. `docs/V1_ROADMAP.md` tracks the remaining road to v1.0.

### Fixed

- **Overwriting a file with less data no longer leaves stale trailing bytes.**
  `File.WriteAll` (and `WriteAllString`/`WriteJSON`/`WriteXML`) fell back to a
  non-truncating writer on backends without a native `WriteAll` (sftpfs,
  ftpfs), so writing a shorter document over a longer one produced a corrupt
  mix of new and old bytes. The fallback now truncates.
- **Renaming a non-empty directory keeps its contents.** On backends without a
  native rename/move, `File.Rename` created an empty directory and discarded
  everything inside it. It now copies the whole tree and removes the source
  only after the copy succeeds.
- **FTP writes are correct.** ftpfs's random-access writer re-uploaded from
  scratch on every `Write` (so a multi-chunk write kept only the last chunk),
  leaked the FTP data response on every read, and never advanced the read
  offset. Writers now buffer and store once on `Close`, and `ReadAll` /
  `WriteAll` / `Append` use native RETR / STOR / APPE.
- **A flaky network no longer makes files look missing.** dropboxfs and httpfs
  reported every error (auth, rate-limit, 5xx, timeout) as "does not exist".
  They now surface the real error and report not-found only for an actual
  404 / `not_found`. httpfs also honors the HTTP status code, so `Exists()` and
  `OpenReader()` agree.
- **s3fs no longer panics** on S3-compatible servers that return a nil
  `ContentLength` or `LastModified`.
- **Closed file systems return `ErrFileSystemClosed`** instead of panicking.
  s3fs, sftpfs, ftpfs and dropboxfs guard every operation after `Close()`, and
  `Close` reliably unregisters and stops the auto-reconnect / lazy-dial path.
- **`EnsureRegistered` reference counting is correct** (sftpfs, ftpfs):
  releasing one reference no longer closes a connection that another caller
  still holds, and a connection that loses the dial-then-register race is
  discarded instead of closing the wrong instance.
- **`ContentHash` is correct for streamed readers.** `fsimpl.DropboxContentHash`
  now fills each 4 MB block with `io.ReadFull`, so a reader that returns data in
  smaller chunks produces the same hash as one large buffer.
- **`fsimpl.ReadWriteAllSeekCloser` no longer leaks the underlying file** — it
  gained the documented close callback and always runs it on `Close`.

### Added

- **Native `Touch` for sftpfs and ftpfs.** The generic `Touch` opens the file
  with `O_TRUNC` and would wipe an existing file; the native versions update the
  modification time in place (SFTP `SETSTAT`, FTP `MFMT`) and only create an
  empty file when one does not exist.
- **`fstest` package** with `MockFileSystem` / `MockFullyFeaturedFileSystem` for
  testing code that consumes the `FileSystem` interfaces (analogous to the
  standard library's `testing/fstest`).
- **Optional-interface support matrix** in the README, showing at a glance which
  backends natively implement `CopyFile`, `Move`, `Touch`, and so on.

### Changed

- **A URI with an unregistered scheme now resolves to the `Invalid` file
  system** (so the operation fails clearly) instead of being silently treated as
  a local path. A path with no scheme still resolves to the local file system.
  Import the backend to register its scheme, e.g.
  `import _ "github.com/ungerik/go-fs/s3fs"`.
- **zipfs writer mode is safe.** Writing zip entries out of order, or writing to
  a closed or superseded entry writer, now returns an error instead of silently
  corrupting the archive; only one entry writer may be open at a time.
- **`File` predicate methods are documented to never return errors.** `Exists`,
  `IsDir`, `IsReadable`, `IsWritable`, `IsRegular`, `IsEmptyDir` and
  `IsSymbolicLink` return the value consistent with the file not existing
  (`false`) on any error; use `CheckExists` / `CheckIsDir` / `Stat` when you need
  the error.

### Removed

- **`fs.MockFileSystem` and `fs.MockFullyFeaturedFileSystem` moved out of the
  root package** into the new `github.com/ungerik/go-fs/fstest` package.
  **Breaking:** update imports from `fs.MockFileSystem` to
  `fstest.MockFileSystem`.
- Dead code: the commented-out `subfilesystem.go` and `fsimpl/other.go`, the
  false `io/fs.GlobFS` claim on `StdFS`, and assorted commented-out blocks.

### For contributors

- The shared conformance suite (`RunFileSystemTests`) gained overwrite-shrink
  and non-empty-directory-rename coverage, and now registers the file system
  under test so the high-level `File` API paths run on every backend.
- ftpfs has a Docker-free in-process FTP test server; new closed-state and
  `EnsureRegistered` reference-count regression tests cover s3fs, sftpfs, ftpfs
  and dropboxfs.
