# Multipart Form File System

> [!IMPORTANT]
> **New import path: `unger.software/go-fs/multipartfs`** since v1.0.0.
> Versions up to v1.0.0-rc.8 are `github.com/ungerik/go-fs/multipartfs`. The code stays in this GitHub repository;
> replace the old path in your imports and `go.mod`.

A read-only [go-fs](https://github.com/ungerik/go-fs) file system for the
files of a parsed multipart HTTP form, so uploaded files can be passed directly
to any code that takes an `fs.File` or `fs.FileReader` without copying them
first.

This package is part of the `unger.software/go-fs` module; no separate
`go get` is needed.

## Usage

> [!WARNING]
> `maxMemory` only sets the in-memory threshold before
> `http.Request.ParseMultipartForm` spills uploaded files to temporary files on
> disk — it does **not** bound the total upload size. Always wrap
> `request.Body` with `http.MaxBytesReader` before calling
> `multipartfs.NewFromRequest` to limit memory and disk usage.

```go
package main

import (
    "fmt"
    "net/http"

    "unger.software/go-fs"
    "unger.software/go-fs/multipartfs"
)

func handleUpload(response http.ResponseWriter, request *http.Request) {
    ctx := request.Context()

    // Bound total upload size before parsing (e.g., 32 MiB)
    request.Body = http.MaxBytesReader(response, request.Body, 32<<20)

    // Keep up to 4 MiB in memory before spilling to temp files; "" for a random ID
    formFS, err := multipartfs.NewFromRequest(request, 4<<20, "")
    if err != nil {
        http.Error(response, "invalid form", http.StatusBadRequest)
        return
    }
    // Close unregisters the file system and removes the temporary files of the form
    defer formFS.Close()

    // Register the file system so that the fs.File values of the uploads work
    if err := fs.Register(formFS); err != nil {
        http.Error(response, "upload failed", http.StatusInternalServerError)
        return
    }

    // Regular form values
    comment := formFS.FormValue("comment")

    // Uploaded files as fs.File
    file, err := formFS.FormFile("attachment")
    if err != nil {
        http.Error(response, "missing attachment", http.StatusBadRequest)
        return
    }
    files := formFS.FormFiles("attachments") // all files of one field

    data, err := file.ReadAll(ctx)
    if err != nil {
        http.Error(response, "failed to read upload", http.StatusInternalServerError)
        return
    }
    response.Header().Set("Content-Type", "text/plain; charset=utf-8")
    fmt.Fprintf(response, "%s: %s (%d bytes, %d extra files)\n",
        comment, file.Name(), len(data), len(files))
}
```

`multipartfs.New(form, id)` wraps an already parsed `*multipart.Form`. Neither
`New` nor `NewFromRequest` registers the file system, so call `fs.Register`
before using the returned `fs.File` values. `formFS.Form` exposes the
underlying `*multipart.Form`, and `GetMultipartFileHeader` returns the
`*multipart.FileHeader` for a path (for example, to inspect the client-sent
`Content-Type`).

The root package also provides `fs.ParseRequestMultipartFormMemFiles` and
`fs.ReadMultipartFormMemFiles` to read uploaded files directly into
`fs.MemFile` values instead of exposing a file system.

## How multipart forms map to the file system

- **Two levels.** Form fields with uploaded files are the directories of the
  file system and their uploaded files are the entries, giving paths of the
  form `/<form field>/<file name>`. Form fields with an empty name have no
  directory name and are skipped (their uploads are not exposed in the file
  system).
- **Unique names.** Because every path must identify exactly one file,
  duplicate file names within a field are made unique (`a.txt`, `a (2).txt`,
  ...). Names that cannot be used as a path element (`.` or `..`) become
  `unnamed`. All other names are kept as uploaded, including names that look
  percent-encoded like `report%201.pdf`.
- **Escaped field names.** Form field names can contain arbitrary characters,
  so directory names escape `%` as `%25` and `/` as `%2F`, and the names `.`
  and `..` become `%2E` and `%2E%2E`. Ordinary field names like `attachments`
  are used as-is. Paths are split before unescaping the field name, so neither
  a field name nor a file name can address another field's uploads.
- **Read-only.** `Exists` and `ReadAll` are native; every write operation
  returns `fs.ErrReadOnlyFileSystem`. Uploaded files report permissions
  `fs.AllRead`, including in `Stat` on an open reader.
- **No modification time.** Multipart forms carry no timestamps, so uploaded
  files report a zero modification time.
- **Lifetime.** `Close` unregisters the file system, closes any still-open
  upload readers, and removes temporary files created by
  `http.Request.ParseMultipartForm`. Afterward, every method that returns an
  error returns `fs.ErrFileSystemClosed`; `FormValue`, `FormValues`, and the
  non-file values in `formFS.Form` remain usable because they are stored in
  memory. If removing temporary files fails, `Close` returns the error and a
  subsequent `Close` retries. Always `defer formFS.Close()` in your handler.
- **URI prefix.** `multipart://` followed by the ID passed to `New` or
  `NewFromRequest` (or a random ID if empty), so concurrent requests each get
  their own file system. `ID()` returns this prefix.

## Testing

The tests run the go-fs conformance suite against forms built with
`net/http/httptest` and require no network access.

```bash
# From the repository root
go test ./multipartfs/...

# Or inside the multipartfs directory
go test ./...
```

## See also

- [How to handle form uploads](../docs/howto-handle-form-uploads.md)

## License

Part of the [go-fs](https://github.com/ungerik/go-fs) project, licensed under the MIT License.
