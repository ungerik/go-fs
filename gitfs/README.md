# Git File System

> [!IMPORTANT]
> **New import path: `unger.software/go-fs/gitfs`** since v1.0.0.
> Versions up to v1.0.0-rc.8 are `github.com/ungerik/go-fs/gitfs`. The code stays in this GitHub repository;
> replace the old path in your imports and `go.mod`.

A read-only [go-fs](https://github.com/ungerik/go-fs) file system for one
commit of a remote git repository: GitHub, GitLab, Gitea, Bitbucket, or any
other server speaking git smart HTTP protocol version 2 (such as
`git http-backend`).

The protocol client, packfile reader, and object parser use only the Go
standard library: no `git` binary, no go-git, and no clone on disk.

## Installation

Get the backend together with the go-fs core module, at the same version:

```bash
go get unger.software/go-fs unger.software/go-fs/gitfs
```

## Usage

```go
import (
	"context"

	"unger.software/go-fs"
	"unger.software/go-fs/gitfs"
)

func readVersion(ctx context.Context) (string, error) {
	repo, err := gitfs.New(ctx, "https://github.com/ungerik/go-fs.git", "v1.0.0", nil)
	if err != nil {
		return "", err
	}
	defer repo.Close()

	if err := fs.Register(repo); err != nil {
		return "", err
	}
	// repo.Prefix() is "git+https://github.com/ungerik/go-fs.git@v1.0.0"
	return repo.RootDir().Join("VERSION").ReadAllString(ctx)
}
```

The ref is a branch, a tag, a full ref name like `refs/heads/main`, or a full
hex commit ID. An empty ref selects the default branch (`HEAD`). A branch wins
over a tag of the same name, and annotated tags are peeled to their commit.
The commit is resolved once during `New`: the file system stays pinned to that
commit even if the branch moves on. Use `Commit()` for the resolved commit
ID, `Ref()` for the ref passed to `New`, and `RepositoryURL()` for the
repository URL without credentials.

### Options

A `nil` `*Options` uses the zero values:

| Field | Meaning | Zero value |
|---|---|---|
| `HTTPClient` | HTTP client used for all requests (timeouts, proxies, TLS) | `http.DefaultClient` |
| `Username`, `Password` | HTTP Basic authentication for git requests (overrides URL user info when `Username` is set) | taken from URL (or unauthenticated) |
| `Token` | access token (e.g., GitHub/GitLab PAT); sent as Basic auth password (`x-access-token` or `Username`) to git and as Bearer token to GitHub APIs | none |
| `DisableGitHub` | disables GitHub REST API and `raw.githubusercontent.com` shortcuts; always uses git protocol | `false` |
| `CacheSize` | maximum bytes of file content cached in memory (larger files are not cached) | `DefaultCacheSize` (64 MiB) |
| `MaxObjectSize` | maximum size of a single git object or delta (checked before decompression) | `DefaultMaxObjectSize` (1 GiB) |
| `MaxFetchSize` | maximum combined size of objects in one git response (plus 256 B per object) | `DefaultMaxFetchSize` (1 GiB) |
| `Timeout` | timeout for context-free methods (`Stat`, `Exists`, `OpenReader`) across all their requests | `DefaultTimeout` (10 min), negative: no limit |

### Authentication

```go
// GitHub or GitLab access token (also raises the GitHub API rate limit)
repo, err := gitfs.New(ctx, url, "main", &gitfs.Options{Token: os.Getenv("GITHUB_TOKEN")})

// HTTP Basic authentication via Options or embedded in the URL
repo, err := gitfs.New(ctx, url, "main", &gitfs.Options{Username: "user", Password: os.Getenv("GIT_PASSWORD")})
repo, err := gitfs.New(ctx, "https://user:"+os.Getenv("GIT_PASSWORD")+"@git.example.com/team/repo.git", "main", nil)
```

Credentials are never included in the prefix, `ID()`, `RepositoryURL()`, or
error messages.

## What it costs

Nothing is downloaded up front, and each object is fetched at most once:

| Operation | Requests |
|---|---|
| `New` with a branch or tag | 2: server capabilities and `ls-refs` |
| `New` with a commit ID | 2: server capabilities and the commit object |
| The first `Stat`, listing, or `OpenReader` (when opened by branch or tag) | 1 for the commit object, without its trees |
| A directory not yet loaded | 1 for its tree (`filter tree:0`), so a deep path costs one request per directory along it |
| `ListDirRecursive` | 1 for all trees below the directory (`filter blob:none`) |
| File content | 1, then cached in memory up to `Options.CacheSize` (64 MiB) |
| File sizes in a directory (for `Stat` and listings) | 1 per 1000 files for their content (git cannot report sizes without content); responses above `Options.MaxFetchSize` split into multiple requests |

On `github.com`, GitHub shortcuts make typical operations cheaper:

- Directory trees come from the GitHub REST API, which includes file sizes so
  listings do not fetch file contents. Without `Options.Token`, GitHub limits
  unauthenticated API access to 60 requests per hour.
- File content comes from `raw.githubusercontent.com` and is verified against
  the blob's object ID in its tree. Reading one root file of the latest
  version takes five requests including `New`.
- If the GitHub API or `raw.githubusercontent.com` fails (for example, rate
  limit exceeded or a private repo without `Options.Token`), `gitfs` falls
  back to the git protocol for the remaining lifetime of the file system.
- Because JSON cannot represent non-UTF-8 filenames, any directory containing
  a `U+FFFD` replacement character—or a tree too large for one API response
  during `ListDirRecursive`—is read through the git protocol while keeping the
  API active for other trees.

Set `Options.DisableGitHub` to turn these shortcuts off. Servers that do not
support object filters return the full commit with all its files on first
access.

## How git concepts map to the file system

- **Native operations.** `Exists`, `ReadAll`, and `ListDirRecursive` are
  implemented natively. `OpenReader` fetches the file content and returns a
  reader implementing `io/fs.File`, `io.ReaderAt`, and `io.Seeker`.
- **Files and directories** correspond to the blobs and trees of the commit.
  Executable files have mode `0755`, regular files `0644`, and directories
  `0755`.
- **Modification time.** Git stores no per-file timestamps, so every entry
  reports the committer timestamp of the commit.
- **Not exposed.** Symbolic links and submodules are omitted, as are entries
  that git refuses to check out safely: names with `/` or `\`, invalid UTF-8,
  `.` and `..`, `.git` in any case, and names blocked by `core.protectNTFS` /
  `core.protectHFS` (such as `.git` or `git~1` with trailing dots/spaces, NTFS
  streams like `.git::$INDEX_ALLOCATION`, or `.git` with HFS+-ignored code
  points).
- **Sys.** `FileInfo.Sys` is the hex object ID of the blob or tree as a
  `string`.
- **Errors.** A missing ref returns `gitfs.ErrRefNotFound`, a server without
  protocol v2 returns `gitfs.ErrProtocolV2Required`, HTTP 404 wraps
  `os.ErrNotExist`, and HTTP 401/403 wrap `os.ErrPermission`. All writes
  return `fs.ErrReadOnlyFileSystem`. After `Close`, every method returns
  `fs.ErrFileSystemClosed`.
- **Safety limits.** All objects and packfiles are verified against their IDs
  and checksums. Files exceeding `Options.MaxObjectSize` (1 GiB) cannot be
  read, single responses are bounded by `Options.MaxFetchSize` (1 GiB,
  counting 256 bytes per object), paths deeper than 4096 bytes fail to avoid
  stack exhaustion, and loading more than 2,097,152 (`2^21`) entries in one
  commit fails to guard against repeated-subtree bombs.
- **Timeout.** `Stat`, `Exists`, and `OpenReader` take no context, so
  `Options.Timeout` (default 10 minutes; negative disables) bounds their
  requests so a stalled server cannot block until `Close`. Methods taking a
  `context.Context` follow their context.
- **Prefix.** `git+` followed by the repository URL, `@`, and the ref (or
  `HEAD` for an empty ref). The ref is escaped as a URL path segment, so
  branch `feature/x` gets prefix `git+<repo URL>@feature%2Fx` and cannot
  collide with directory `x` on branch `feature`. Only one file system per
  repository and ref can be registered at a time.

## Testing

```bash
go test ./...
```

Offline tests run the go-fs conformance suite against three servers:

- an in-process fake git server (`internal/gittest`) that also simulates the
  GitHub REST API and `raw.githubusercontent.com` and counts requests,
- local `git http-backend` (skipped if `git` is not installed),
- nginx with `git http-backend` and Basic auth in a Docker container
  (`Dockerfile.git-test`). The Docker tests are skipped when Docker is
  unavailable (`docker` is missing or `docker info` fails). When Docker is
  available but the image cannot be built or the container cannot be started,
  the test run fails instead of skipping, except on Windows, where Docker
  typically cannot run the Linux image and the tests are skipped.

Online tests read this repository on `github.com` at immutable release tags.
Export `GITHUB_TOKEN` (for example from your secret manager) to avoid GitHub's
60 requests/hour unauthenticated rate limit:

```bash
GOFS_ONLINE_TESTS=1 go test -run Online ./...
```

## See also

- [How to connect a remote backend](../docs/howto-connect-a-remote-backend.md)
- [FileSystem interfaces reference](../docs/reference-filesystem-interfaces.md)
- [Errors reference](../docs/reference-errors.md)

## License

Part of the [go-fs](https://github.com/ungerik/go-fs) project.
