# gofs

> [!IMPORTANT]
> **New import path: `unger.software/go-fs/cmd/gofs`** since v1.0.0.
> Versions up to v1.0.0-rc.8 are `github.com/ungerik/go-fs/cmd/gofs`. The code stays in this GitHub repository;
> replace the old path in your imports and `go.mod`.

`ls`, `cp`, `mv`, `rm`, and `cat` for S3, Azure Blob Storage, Dropbox, SFTP,
FTP, SMB, WebDAV, HTTP, and local files, with one command copying between any
two of them:

```bash
gofs cp -r s3://my-bucket/reports sftp://alice@example.com/backup
```

There is no config file: `gofs` authenticates using environment variables and
the keys and profiles that `ssh`, the AWS CLI, and `az login` already configure.

## Installation

Download a prebuilt archive for your platform from the
[GitHub releases](https://github.com/ungerik/go-fs/releases) page and place
`gofs` (`gofs.exe` on Windows) on your `PATH`. Each archive includes a
`.sha256` checksum file.

> [!NOTE]
> **macOS Gatekeeper:** The prebuilt macOS binaries are not signed or notarized
> by Apple. If you download the archive with a browser, macOS may block `gofs`
> on first run. Remove the quarantine attribute once:
>
> ```bash
> xattr -d com.apple.quarantine /path/to/gofs
> ```
>
> Alternatively, click **Open Anyway** under **System Settings → Privacy &
> Security** after the first attempt. Archives downloaded with `curl` and
> binaries built with `go install` have no quarantine attribute.

Or install from source with Go 1.26 or newer:

```bash
go install unger.software/go-fs/cmd/gofs@latest
```

Each release of `gofs` is built against the matching release of the `go-fs`
modules required in its `go.mod`; `gofs version` prints both versions. Release
archives are the same build as `go install`. To build `gofs` from a local
checkout, run `go install ./cmd/gofs` inside the repository.

## What it does

- **Copy and move between file systems** — `cp -r` and `mv` work across any
  pair of backends; `mv` renames server-side when possible, otherwise copies
  and deletes.
- **Pipe** — `cat` writes files to stdout and `put` writes stdin to a file, so
  `pg_dump mydb | gofs put smb://backup@nas/dumps/mydb.sql` needs no local
  temporary file.
- **Verify transfers** — `cmp -r` compares two directory trees across file
  systems and exits with `1` if they differ; `hash` prints SHA-256, MD5, or the
  Dropbox content hash.
- **Use existing logins** — SFTP uses the SSH agent, keys in `~/.ssh`, and
  `known_hosts`; S3 reads `~/.aws` like the AWS CLI; Azure picks up `az login`.
- **Keep passwords out of shell history** — credentials come from environment
  variables, and `gofs env` shows only which variables are set, never their
  values.

`gofs` is built on [go-fs](https://github.com/ungerik/go-fs), the Go library
for these file systems.

## Commands

| Command | Arguments | Behavior |
| ------- | --------- | -------- |
| `ls` | `[-l] [-r] [-a] [-u] [URI...]` | Lists directories (defaults to `.` when no URI is given), or prints file names. `-l` adds permissions, size, and modification time; `-r` lists files in subdirectories recursively (omitting directory entries); `-a` includes hidden files; `-u` prints full URIs. |
| `stat` | `URI...` | Prints the URI, name, type, size, modification time, and mode. |
| `cat` | `URI...` | Writes the contents of files to stdout. |
| `put` | `URI` | Writes stdin to a file, creating missing parent directories. If stdin fails or the command is interrupted, an existing file keeps its content and no partial new file is left (see below). |
| `cp` | `[-r] SOURCE... DEST` | Copies files (and with `-r`, directories). A directory goes into an existing directory `DEST`; otherwise it becomes `DEST`. The contents of `.` and of a file system root (such as `s3://bucket`) go directly into an existing `DEST`. Refuses sources whose name (such as `..`) is invalid in `DEST`. |
| `mv` | `SOURCE... DEST` | Moves or renames files and directories, server-side when both paths are on a backend that supports rename, otherwise by copy and delete. |
| `rm` | `[-r] [-f] URI...` | Removes files and empty directories, or with `-r`, directories and their contents. `-f` ignores missing files. Refuses paths ending in `.` or `..`. |
| `mkdir` | `[-p] URI...` | Creates directories. With `-p`, also creates missing parent directories and ignores directories that already exist. |
| `touch` | `URI...` | Creates empty files or updates their modification time. |
| `hash` | `[-a dropbox\|sha256\|md5] URI...` | Prints content hashes (defaults to the Dropbox `content_hash`). |
| `cmp` | `[-r] URI URI` | Compares two files or directories and exits with `1` if they differ. |
| `env` | | Lists the supported environment variables and whether each is set, never printing values. |
| `version` | | Prints the `gofs` and `go-fs` versions. |
| `help` | `[COMMAND]` | Prints usage; with a command name, prints its flags (same as `gofs COMMAND -h`). |

Multiple sources require an existing destination directory, as does any
destination ending with a trailing slash. Short boolean flags can be combined
(for example, `rm -rf`). Flags must precede positional arguments.

### How `put` handles interrupted writes

- On S3, Azure Blob Storage, Dropbox, WebDAV, and FTP, `put` writes stdin
  directly because those backends discard incomplete uploads; WebDAV and FTP
  buffer the upload in memory until stdin ends.
- On the local file system, SFTP, and SMB, `put` replaces an existing file
  atomically by writing a hidden `.gofs-put-*` file next to it with the same
  permissions and renaming it over the target once stdin ends. Consequently, a
  symbolic link is replaced by a regular file rather than written through,
  other hard links keep the old content, and ownership reflects the new file. A
  forcibly killed process may leave the hidden file behind.
- A read-only file is refused. Named pipes, sockets, and devices are written
  directly, as is a file in a directory where no hidden file can be created (in
  which case an interrupted write truncates/loses the previous content).

**Exit codes:** `0` for success, `1` for errors and for `cmp` when inputs
differ, `2` for invalid arguments.

## URIs

Arguments are local paths or URIs:

| URI | File system |
| --- | ----------- |
| `/local/path`, `file:///local/path` | Local |
| `http://host/path`, `https://host/path` | HTTP (read-only) |
| `ftp://[user@]host[:port]/path`, `ftps://...` | FTP and FTPS |
| `sftp://[user@]host[:port]/path` | SFTP |
| `smb://[user@]host[:port]/share/path` | SMB share |
| `webdav:///path` | WebDAV server from `GOFS_WEBDAV_URL` |
| `s3://bucket/key` | S3 bucket |
| `azblob://ACCOUNT.blob.core.windows.net/CONTAINER/path` | Azure Blob Storage container |
| `azblob:///CONTAINER/path` | Container of the account configured in the environment |
| `dropbox:///path` | Dropbox account of the configured token |

A file system connects on first use and closes when the command exits. URIs
printed by `ls -u` (such as `webdav://alice@cloud.example.com/dav/x` or
`dropbox://AAH4f99T0taONIb-OurWxbNQ6ywGRopQngc/x`) work directly as arguments.

Keep passwords in environment variables rather than URIs so they do not end up
in shell history. A password in a URI must percent-encode `/`, `?`, `#`, and
`@`. Paths may percent-encode characters such as spaces (`%20`), so a literal
`%` must be written as `%25`.

## Environment

| Variable | Scheme | Use |
| -------- | ------ | --- |
| `GOFS_FTP_USER` | `ftp`, `ftps` | Username if the URI has none; otherwise anonymous login. |
| `GOFS_FTP_PASSWORD` | `ftp`, `ftps` | Password if the URI has none; used only for a non-anonymous username (not `anonymous` or `ftp`). |
| `GOFS_FTP_INSECURE_SKIP_VERIFY` | `ftps` | `true`: skip server TLS certificate verification. |
| `GOFS_SFTP_USER` | `sftp` | Username if the URI has none; otherwise the local username. |
| `GOFS_SFTP_PASSWORD` | `sftp` | Password if the URI has none. |
| `GOFS_SFTP_KEY_FILE` | `sftp` | Private key file instead of `~/.ssh/id_ed25519`, `id_ecdsa`, and `id_rsa`. |
| `GOFS_SFTP_KEY_PASSPHRASE` | `sftp` | Passphrase for private key files. |
| `SSH_AUTH_SOCK` | `sftp` | SSH agent socket (agent keys are tried first). |
| `GOFS_SFTP_KNOWN_HOSTS` | `sftp` | Known hosts file instead of `~/.ssh/known_hosts`. |
| `GOFS_SFTP_INSECURE_IGNORE_HOST_KEY` | `sftp` | `true`: skip host key verification. |
| `GOFS_SMB_USER` | `smb` | Username if the URI has none; otherwise a guest session. |
| `GOFS_SMB_PASSWORD` | `smb` | Password if the URI has none; used only for a non-guest username (not `Guest`). |
| `GOFS_SMB_DOMAIN` | `smb` | NTLM domain. |
| `GOFS_WEBDAV_URL` | `webdav` | Required: `http` or `https` base URL of the server; `webdav:///path` resolves below it. |
| `GOFS_WEBDAV_USER` | `webdav` | Username, overriding any username in `GOFS_WEBDAV_URL`. |
| `GOFS_WEBDAV_PASSWORD` | `webdav` | Password for HTTP basic authentication. |
| `GOFS_WEBDAV_TOKEN` | `webdav` | Bearer token, sent instead of basic authentication. |
| `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `AWS_SESSION_TOKEN`, `AWS_PROFILE` | `s3` | AWS credentials, read by the AWS SDK like the AWS CLI (including `~/.aws`). |
| `AWS_REGION` | `s3` | Bucket region. |
| `AWS_ENDPOINT_URL_S3` | `s3` | Custom endpoint for S3-compatible services such as MinIO or Cloudflare R2. |
| `AWS_REQUEST_CHECKSUM_CALCULATION`, `AWS_RESPONSE_CHECKSUM_VALIDATION` | `s3` | Set to `when_required` for S3 services without CRC checksums. |
| `GOFS_S3_PATH_STYLE` | `s3` | `true`: use path-style requests (needed for MinIO and bucket names containing dots). |
| `AZURE_STORAGE_CONNECTION_STRING` | `azblob` | Connection string (takes precedence over other Azure credentials). |
| `AZURE_STORAGE_ACCOUNT` | `azblob` | Storage account for `azblob:///CONTAINER/path`. |
| `AZURE_STORAGE_SAS_TOKEN` | `azblob` | SAS token (takes precedence over account key). |
| `AZURE_STORAGE_KEY` | `azblob` | Storage account key. |
| `AZURE_CLIENT_ID`, `AZURE_TENANT_ID`, `AZURE_CLIENT_SECRET` | `azblob` | Fallback credentials for [`azidentity.DefaultAzureCredential`](https://pkg.go.dev/github.com/Azure/azure-sdk-for-go/sdk/azidentity#DefaultAzureCredential), alongside managed identities and `az login`. |
| `DROPBOX_ACCESS_TOKEN` | `dropbox` | Short-lived access token (valid for 4 hours). |
| `DROPBOX_REFRESH_TOKEN` | `dropbox` | Refresh token, used instead of the access token. |
| `DROPBOX_APP_KEY` | `dropbox` | App key associated with the refresh token. |
| `DROPBOX_APP_SECRET` | `dropbox` | App secret (not needed for PKCE tokens). |

SFTP verifies host keys like `ssh`: add a host with
`ssh-keyscan host >> ~/.ssh/known_hosts` or by connecting once with `ssh`.
`gofs` offers the server the key algorithms present in `known_hosts` for that
host, so it works even when `known_hosts` contains only a subset of the
server's keys.

## Examples

```bash
# Upload a directory to a MinIO bucket (AWS credentials already exported or in ~/.aws)
export AWS_ENDPOINT_URL_S3=http://localhost:9000 AWS_REGION=us-east-1 GOFS_S3_PATH_STYLE=true
gofs cp -r ./site s3://www/

# Compare a Nextcloud folder with a local copy (prompt for the password so it stays out of shell history)
export GOFS_WEBDAV_URL=https://cloud.example.com/remote.php/dav/files/alice
export GOFS_WEBDAV_USER=alice
read -rs GOFS_WEBDAV_PASSWORD && export GOFS_WEBDAV_PASSWORD
gofs cmp -r webdav:///Photos ~/Photos

# Stream a database dump to an SMB share (load the password from a secret file or secret manager)
export GOFS_SMB_PASSWORD="$(cat /run/secrets/smb_password)"
pg_dump mydb | gofs put smb://backup@nas/dumps/mydb.sql
```

## Testing

All tests run offline without Docker or network access:

```bash
# Inside cmd/gofs
go test ./...

# Or run the full workspace test and lint suite from the repository root
./test-workspace.sh
```

## See also

- [go-fs README](../../README.md)
- [Documentation index](../../docs/README.md)

## License

Part of the [go-fs](https://github.com/ungerik/go-fs) project, licensed under the MIT License.
