# How to handle multipart form uploads

Treat the files uploaded in an HTML form as regular `fs.File` values, so the
code that processes an upload is the same code that processes a file from disk
or S3.

## Prerequisites

- `unger.software/go-fs` in your `go.mod`
- An HTTP handler receiving a `multipart/form-data` request
- `multipartfs` is a package of the **root module**, so no extra `go get`

## Steps

### 1. Parse the request form into a file system

```go
import (
    fs "unger.software/go-fs"
    "unger.software/go-fs/multipartfs"
)

const (
    maxUploadBytes = 64 << 20 // 64 MiB hard cap on the HTTP request body
    maxMemory      = 32 << 20 // 32 MiB kept in memory; the rest spills to temp files
)

func uploadHandler(w http.ResponseWriter, r *http.Request) {
    r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)

    formFS, err := multipartfs.NewFromRequest(r, maxMemory, "") // "" = random id
    if err != nil {
        http.Error(w, "could not parse upload", http.StatusBadRequest)
        return
    }
    defer formFS.Close() // removes the temporary files and unregisters it
    // The fs.File values of the uploads resolve through the registry
    if err := fs.Register(formFS); err != nil {
        http.Error(w, "could not handle upload", http.StatusInternalServerError)
        return
    }
    ...
}
```

`NewFromRequest` doesn't register the file system, and the `fs.File` values
that `FormFile` and `FormFiles` return only work while it is registered.

`Close` unregisters the file system, closes the readers of uploaded files that
are still open, and removes the temporary files the form spilled to disk, so the
`defer` is not optional. After it, every file-system method (other than `Close`,
which is idempotent) returns an error wrapping `fs.ErrFileSystemClosed`.
`FormValue`, `FormValues`, and the values of `formFS.Form` keep working because
they are held in memory. If the temporary files can't be removed, `Close`
returns the error and a second `Close` tries again.

The `maxMemory` argument is what `http.Request.ParseMultipartForm` means by it:
how much is buffered in memory before spilling to temp files, not a hard limit
on the upload. Always cap the request body with `http.MaxBytesReader` as shown
above so a client cannot fill the disk with temp files.

### 2. Read the non-file form values

```go
email := formFS.FormValue("email")       // first value
tags := formFS.FormValues("tags")        // all values
```

`formFS.Form` is the underlying `*multipart.Form` if you need it directly.

### 3. Get the uploaded files

```go
file, err := formFS.FormFile("attachment")   // first file of that field
if err != nil {
    http.Error(w, "missing attachment", http.StatusBadRequest)
    return
}

files := formFS.FormFiles("attachments")     // all files of that field
```

`FormFile` returns `fs.ErrDoesNotExist` when the field has no files, so
`errors.Is(err, os.ErrNotExist)` distinguishes "no upload" from a real failure.
`FormFiles` returns nil rather than an error.

From here everything is the normal API:

```go
name := file.Name()
size := file.Size()
data, err := file.ReadAll(r.Context())
```

To reach the part's MIME header — its declared `Content-Type`, for example:

```go
header, err := formFS.GetMultipartFileHeader(file.Path())
if err != nil {
    return err
}
contentType := header.Header.Get("Content-Type")
```

Treat that value as a client-supplied hint, not as fact.

### 4. Hand the file to code that takes a FileReader

This is the point of the package. A function written against `fs.FileReader`
accepts an upload with no adapter:

```go
func Ingest(ctx context.Context, f fs.FileReader) error { ... }

err = Ingest(r.Context(), file)
```

### 5. Persist the upload

Copy it anywhere, on any backend:

```go
err = fs.CopyFile(r.Context(), file, fs.File("/srv/uploads/"))
err = fs.CopyFile(r.Context(), file, fs.File("s3://bucket/uploads/"))
```

A destination that is an existing directory gets a file with the source's base
name. Missing parent directories are created.

> [!TIP]
> `fs.File("/srv/uploads/")` strips its trailing slash when cleaned, so if
> `/srv/uploads` does not exist yet, `CopyFile` will create a **file** named
> `uploads` instead of a directory. When the target directory may need to be
> created, pass the full target file path:
> `fs.File("/srv/uploads").Join(file.Name())`.

To buffer it in memory instead:

```go
memFile, err := fs.ReadMemFile(r.Context(), file)
```

## Working with an already-parsed form

If you parsed the form yourself, wrap it instead:

```go
r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)
err := r.ParseMultipartForm(maxMemory)
if err != nil {
    return err
}
formFS, err := multipartfs.New(r.MultipartForm, "")
if err != nil {
    return err
}
defer formFS.Close()
if err := fs.Register(formFS); err != nil {
    return err
}
```

## Without a file system: ParseRequestMultipartFormMemFiles

When you just want the bytes and no file system, the root package has a
shortcut that reads everything into memory:

```go
r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)
filesByField, err := fs.ParseRequestMultipartFormMemFiles(r, maxMemory)
if err != nil {
    return err
}
if r.MultipartForm != nil {
    defer r.MultipartForm.RemoveAll()
}
for field, memFiles := range filesByField {
    for _, mf := range memFiles {
        fmt.Println(field, mf.FileName, len(mf.FileData))
    }
}
```

`fs.ReadMultipartFormMemFiles(ctx, form)` does the same for a form you already
parsed. Use these for small uploads; use `multipartfs` when the upload may be
large or when you want to stream it somewhere without buffering.

> [!WARNING]
> `maxMemory` does not bound memory here: every uploaded file is read into a
> `MemFile`, including parts that `ParseMultipartForm` spilled to temp files,
> so the entire upload ends up in RAM. Always wrap `r.Body` with
> `http.MaxBytesReader` first. `ParseRequestMultipartFormMemFiles` also does
> not call `r.MultipartForm.RemoveAll()`, so defer it yourself whenever
> `maxMemory` is smaller than your `http.MaxBytesReader` limit.

## How the file system is laid out

It has exactly two levels: **the form field names are the directories**, and
the files uploaded under a field are the files in that directory.

```
multipart://<id>/attachment/report.pdf
                 ^field      ^uploaded name
```

Three path normalizations happen because every path must unambiguously identify
a single file within its form field:

- **Duplicate file names get a suffix.** A second file named `a.txt` in the
  same field becomes `a (2).txt`, the third `a (3).txt`, before the extension.
- **Unusable file names are replaced.** A filename that is not a valid path
  element, such as `.` or `..`, becomes `unnamed`.
- **Form field names are escaped.** Because `mime/multipart` does not restrict
  field names, `%` becomes `%25`, `/` becomes `%2F`, and the names `.` and `..`
  become `%2E` and `%2E%2E` so no field or filename can address uploads of
  another field.

A form field with an empty name has no directory name, so its uploads are not
in the file system. `mime/multipart` already skips such fields when it parses a
request; only a form passed directly to `multipartfs.New` can have them.

The file system is read-only. Uploaded files carry **no modification times**
and have permissions `fs.AllRead`; a copy made with `fs.CopyFile` also gets the
owner's write permission so it can be edited. The file system provides `Exists`
and `ReadAll` natively.

## Verification

```bash
curl -F "email=alice@example.com" -F "attachment=@report.pdf" \
     http://localhost:8080/upload
```

```go
err = formFS.RootDir().ListDirRecursive(r.Context(), func(f fs.File) error {
    log.Printf("%s (%d bytes)", f.Path(), f.Size())
    return nil
})
```

## Troubleshooting

**`file system is closed`** — the handler returned and the `defer
formFS.Close()` ran. An upload passed to a background goroutine must be copied
first, with `fs.ReadMemFile` or `fs.CopyFile`, because the temp files are gone
once the handler returns.

**Temp files left behind** — `Close` was not called, or it returned an error
that was ignored. Every path out of the handler needs it; a `defer` right after
the successful parse covers them all. If `Close` reports that the temporary
files could not be removed, call it again later.

**The upload `fs.File` is "invalid"** — the file system was not registered.
Call `fs.Register(formFS)` after `NewFromRequest` or `New`.

**`FormFile` returns "does not exist"** — the field name does not match the
form's `name` attribute, or the field carries a value rather than a file. Check
`formFS.Form.File` for the field names actually present.

**A file arrives named `unnamed`** — the client sent a filename that is not
usable as a path element. Use the field name and your own naming scheme if the
original matters.

**Two uploads collide** — they did not; the second was renamed to `a (2).txt`.
Iterate with `FormFiles` rather than calling `FormFile` twice.

**Large uploads use too much disk** — `maxMemory` only controls the
memory/temp-file split. Limit the request body with `http.MaxBytesReader`.

## Related

- [Serve files over HTTP](howto-serve-files-over-http.md)
- [Copy, move and compare](howto-copy-move-and-compare.md)
- [Work with archives](howto-work-with-archives.md) — zip the uploads back up
- [Getting started](tutorial-getting-started.md)
