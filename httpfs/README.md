# HTTP File System

> [!IMPORTANT]
> **New import path: `unger.software/go-fs/httpfs`** since v1.0.0.
> Versions up to v1.0.0-rc.8 are `github.com/ungerik/go-fs/httpfs`. The code stays in this GitHub repository;
> replace the old path in your imports and `go.mod`.

A read-only [go-fs](https://github.com/ungerik/go-fs) file system for HTTP
URLs, so a remote file can be passed to any code that takes an `fs.File` or
`fs.FileReader`.

This package is part of the `unger.software/go-fs` module; no separate
`go get` is needed.

## Usage

Importing the package registers file systems for the `http://` and `https://`
prefixes, so any HTTP URL works as an `fs.File`:

```go
package main

import (
    "context"
    "fmt"
    "io"
    "log"

    "unger.software/go-fs"
    _ "unger.software/go-fs/httpfs" // registers http:// and https://
)

func main() {
    ctx := context.Background()

    file := fs.File("https://example.com/data/report.pdf")

    fmt.Println(file.Name())   // "report.pdf"
    fmt.Println(file.Size())   // from the Content-Length header
    fmt.Println(file.Exists()) // HEAD request

    data, err := file.ReadAll(ctx) // GET request
    if err != nil {
        log.Fatal(err)
    }
    fmt.Printf("read %d bytes\n", len(data))

    // Stream the GET body for large files
    reader, err := file.OpenReader()
    if err != nil {
        log.Fatal(err)
    }
    defer reader.Close()
    if _, err := io.Copy(io.Discard, reader); err != nil {
        log.Fatal(err)
    }
}
```

`httpfs.Default` and `httpfs.DefaultTLS` are the two pre-registered file
systems; both use `http.DefaultClient`. To use a custom `*http.Client` (for
timeouts, proxies, or authentication), register a file system for a more
specific prefix so matching URLs use it instead of `DefaultTLS`:

```go
if err := httpfs.NewAndRegister("https://api.example.com/", &httpfs.Options{
    Client: &http.Client{Timeout: 30 * time.Second},
}); err != nil {
    log.Fatal(err)
}
```

`httpfs.New` returns a file system without registering it. Calling `Close`
unregisters it, and subsequent calls return an error wrapping
`fs.ErrFileSystemClosed`. `Close` on `Default` and `DefaultTLS` is a no-op;
they are process-wide like `fs.Local`.

## How HTTP concepts map to the file system

- **URLs are used verbatim.** A file path is its URL in escaped form without
  the prefix: for `Default` and `DefaultTLS` it starts with the host (such as
  `example.com/data/report.pdf?version=2`), while for a file system registered
  for `https://api.example.com/` it is relative to that prefix. Query strings
  and fragments are never decoded or cleaned, so `?q=a%26b`,
  `?to=https://example.com//x`, and presigned S3 URL signatures reach the
  server unchanged. Percent-escapes in the path like `%2F` or `%3F` stay
  escaped and trailing slashes are preserved; only `.` and `..` segments and
  duplicate slashes are cleaned.
- **The host is a volume.** No `..` segment can traverse to another host:
  `fs.File("https://example.com/files").Join("..", "..", "evil.example")`
  resolves to `https://example.com/evil.example`.
- **Names.** `file.Name()` returns the last path element in its escaped form,
  without the query or fragment (for example, `report%20final.pdf`; decode with
  `url.PathUnescape` if needed). For a host-only URL without a path,
  `file.Name()` is empty and `file.Dir()` returns the URL itself, while `Stat`
  falls back to the host name in `FileInfo.Name`. `Dir` and `Join` drop the
  query and fragment; joined parts are treated as path elements, so both `?`
  (`%3F`) and `#` (`%23`) are percent-encoded.
- **Metadata.** `Stat` sends a `HEAD` request. If the server omits
  `Content-Length` or does not support `HEAD`, `Stat` follows up with a
  single-byte `GET` (`Range: bytes=0-0`) and reads the total size from
  `Content-Range`, avoiding downloading the full body. `Size` is `-1` if the
  server reports no size. `Modified` is parsed from `Last-Modified`, falling
  back to the HTTP `Date` header when `Last-Modified` is missing or invalid
  (or the zero time if neither is valid).
- **Native interfaces.** `httpfs.FileSystem` implements `fs.URIFileSystem`,
  `fs.ExistsFileSystem`, and `fs.ReadAllFileSystem`. `OpenReader` streams the
  `GET` response body without buffering the full file in memory; `ReadAll`
  pre-allocates its buffer once from `Content-Length` (up to 16 MiB).
- **No directories.** HTTP has no directory listing, so `ListDir` returns an
  error wrapping `errors.ErrUnsupported`.
- **Read-only.** Every write operation returns `fs.ErrReadOnlyFileSystem`.
- **Errors.** `404` and `410` wrap `os.ErrNotExist`. Other error statuses and
  transport failures do not wrap `os.ErrNotExist` because resource existence is
  unknown. Status and transport error messages omit the query string and any
  password in the URL.

## Testing

The tests run against an in-process `httptest` server and require no network
access.

```bash
# From the repository root
go test ./httpfs/...

# Or inside the httpfs directory
go test ./...
```

## See also

- [How to connect a remote backend](../docs/howto-connect-a-remote-backend.md)
- [File system interfaces reference](../docs/reference-filesystem-interfaces.md)

## License

Part of the [go-fs](https://github.com/ungerik/go-fs) project, licensed under the MIT License.
