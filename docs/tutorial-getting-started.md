# Getting started with go-fs

You will build a small program that reads and writes files, then point the
exact same code at four different backends — the local disk, an in-memory file
system, an HTTP server and a git repository on GitHub — without changing the
part that does the work.

By the end you will understand the one idea the library is built on: a file is
a string, and the string says which file system it belongs to.

## What you'll need

- Go 1.26 or newer (`go version`)
- A terminal and a directory to work in
- Nothing else — the core library has only three runtime dependencies
  (`fsnotify`, `xattr`, and `golang.org/x/sys`; `testify` is test-only) and no
  services to set up

## Step 1: Write and read a file

Create a directory and initialize a module:

```bash
mkdir gofs-tutorial && cd gofs-tutorial
go mod init example.com/gofs-tutorial
go get unger.software/go-fs
```

Create `main.go`:

```go
package main

import (
	"context"
	"fmt"
	"log"

	fs "unger.software/go-fs"
)

func main() {
	ctx := context.Background()

	file := fs.File("hello.txt")

	err := file.WriteAllString(ctx, "Hello, go-fs!")
	if err != nil {
		log.Fatal(err)
	}

	text, err := file.ReadAllString(ctx)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(text)
	fmt.Println("name:", file.Name(), "size:", file.Size())
}
```

Run it:

```bash
go run .
```

```
Hello, go-fs!
name: hello.txt size: 13
```

You just wrote and read a file. Two things already happened that are worth
naming.

`fs.File("hello.txt")` is a **conversion, not a constructor**. `File` is
defined as `type File string`, so an untyped string literal becomes one for
free. There is no error to handle and nothing to close.

`WriteAllString` takes a `ctx`, `Name()` and `Size()` do not. That is the
library's [context rule](explanation-context-rule.md): a method takes a context
only if it can take long. Writing content can; reading a name cannot.

## Step 2: Point the same code at a different file system

Change nothing about how the file is used — only where it lives.

Replace the body of `main` with this:

```go
func main() {
	ctx := context.Background()

	// An in-memory file system with a random mem:// prefix
	memFS, err := fs.NewMemFileSystem(nil)
	if err != nil {
		log.Fatal(err)
	}
	defer memFS.Close()
	// Register it, so that Files with its prefix resolve to it
	err = fs.Register(memFS)
	if err != nil {
		log.Fatal(err)
	}

	for _, file := range []fs.File{
		"hello.txt",                       // local disk
		memFS.RootDir().Join("hello.txt"), // memory
	} {
		err := file.WriteAllString(ctx, "Hello, go-fs!")
		if err != nil {
			log.Fatal(err)
		}
		text, err := file.ReadAllString(ctx)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("%-40s %s\n", file.URI(), text)
	}
}
```

```bash
go run .
```

```
file:///path/to/gofs-tutorial/hello.txt  Hello, go-fs!
mem://Xk3p9QwLm2nRtY7vZbCd/hello.txt     Hello, go-fs!
```

Same `WriteAllString`, same `ReadAllString`, two completely different storage
backends. The URI prefix decided which one ran.

`NewMemFileSystem` creates a file system with a random `mem://<id>` prefix,
and `fs.Register` adds it to the registry, so that the `File` values with that
prefix resolve to it. Every instance is isolated from every other one. That is
what makes it a drop-in substitute in tests — see
[Test with MemFileSystem](howto-test-with-memfilesystem.md). `Close` removes it
from the registry again.

## Step 3: Read from an HTTP server

Add a blank import at the top of the file:

```go
import (
	"context"
	"fmt"
	"log"

	fs "unger.software/go-fs"
	_ "unger.software/go-fs/httpfs"
)
```

`httpfs` is a package of the root module, so the `go get` of step 1 already
fetched it. The blank import runs its `init`, which registers
`httpfs.Default` and `httpfs.DefaultTLS` for the `http://` and `https://`
prefixes.

Then add this at the end of `main`:

```go
	data, err := fs.File("https://example.com/").ReadAll(ctx)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("fetched", len(data), "bytes over HTTP")
```

```bash
go run .
```

```
fetched 559 bytes over HTTP
```

(The byte count depends on what the server returns today.)

The blank import is doing the work: `httpfs`'s `init` registers file systems
for `http://` and `https://`. Nothing else in your code changed.

> [!IMPORTANT]
> **Safety rule:** comment the `httpfs` import out and run the program again —
> you do not get a mysterious local file named `https:/example.com`. You get an
> error, `invalid file system: no file system registered for "https://example.com/"`,
> because **a string with a `://` scheme that matches no registered file system
> resolves to the invalid file system, never to a local path.**

## Step 4: Read a file from a GitHub repository

A git repository is a file system too. Get the `gitfs` module together
with the core module at the same version:

```bash
go get unger.software/go-fs unger.software/go-fs/gitfs
```

Add it to the imports:

```go
import (
	"context"
	"fmt"
	"log"

	fs "unger.software/go-fs"
	"unger.software/go-fs/gitfs"
	_ "unger.software/go-fs/httpfs"
)
```

Then print the README of the go-fs repository itself, add this at the end of
`main`:

```go
	repo, err := gitfs.New(ctx, "https://github.com/ungerik/go-fs.git", "", nil)
	if err != nil {
		log.Fatal(err)
	}
	defer repo.Close()
	err = fs.Register(repo)
	if err != nil {
		log.Fatal(err)
	}

	readme, err := repo.RootDir().Join("README.md").ReadAllString(ctx)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(readme)
	fmt.Println("read from commit", repo.Commit(), "via", repo.Prefix())
```

```bash
go run .
```

```
# go-fs
...
read from commit 02ef002… via git+https://github.com/ungerik/go-fs.git@HEAD
```

(The README and the commit are whatever the default branch has today.)

The empty ref means the latest commit of the default branch. Pass a branch,
a tag like `"v1.0.0"`, or a commit ID instead to read that version; the
file system shows one commit and doesn't change while you use it.

Nothing was cloned. `gitfs.New` asked the server for its capabilities and
for the commit of the ref, two small requests, and `ReadAllString` fetched
the commit, the tree of the root directory and just `README.md`. On
github.com the tree comes from the GitHub REST API and the file from
raw.githubusercontent.com, so reading one file of the latest version costs
five requests in total. On any other git server gitfs reads the trees along
the path and the file over the git protocol itself.

`fs.Register` makes the URIs of the repository work everywhere, like those of
the memory file system in step 2:
`fs.File("git+https://github.com/ungerik/go-fs.git@HEAD/README.md")` is the
same file. The repository is read-only; writing to it returns an error
wrapping `fs.ErrReadOnlyFileSystem`.

## Step 5: List a directory

Create a few files and list them:

```go
	dir := fs.File("data")
	err = dir.MakeAllDirs()
	if err != nil {
		log.Fatal(err)
	}

	for _, name := range []string{"a.txt", "b.txt", "notes.md"} {
		err = dir.Join(name).WriteAllString(ctx, name)
		if err != nil {
			log.Fatal(err)
		}
	}

	// Iterator form (Go 1.23+)
	for file, err := range dir.ListDirIter(ctx, "*.txt") {
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println("found:", file.Name(), file.Size())
	}
```

```
found: b.txt 5
found: a.txt 5
```

`notes.md` was filtered out by the `*.txt` pattern. Patterns match the file
**name**, not the whole path.

**Listing order is not guaranteed.** It is whatever the backend returns, which
for the local file system is directory order, not alphabetical. Sort explicitly
when order matters:

```go
// Using dir and ctx from above:
files, err := dir.ListDirMax(ctx, -1, "*.txt")
if err != nil {
	log.Fatal(err)
}
fs.SortByName(files)
```

`fs.SortByPath`, `fs.SortBySize`, `fs.SortByModified` and
`fs.SortByNameDirsFirst` are there too.

There are four listing styles, and they exist for different jobs:

```go
// Callback: stop early by returning an error
err := dir.ListDir(ctx, func(f fs.File) error {
	fmt.Println(f.Name())
	return nil
}, "*.txt")

// Slice with a hard cap; -1 means all
files, err := dir.ListDirMax(ctx, 100, "*.txt")

// Recursive, into every sub-directory
err = dir.ListDirRecursive(ctx, func(f fs.File) error {
	fmt.Println(f.Path())
	return nil
})

// Glob with a path pattern, also an iterator
for file, err := range fs.Glob(ctx, "data/*.txt") {
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(file.Path())
}
```

Reach for `ListDirIter` by default, `ListDirMax` when you want a slice, and the
callback form when you need to stop on a condition.

## Step 6: Accept files you don't own with FileReader

A function that only reads should take `fs.FileReader`, not `fs.File` (add
`"strings"` to your imports for `firstLine`):

```go
func describe(ctx context.Context, f fs.FileReader) error {
	text, err := f.ReadAllString(ctx)
	if err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes, starts with %q\n", f.Name(), f.Size(), firstLine(text))
	return nil
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	runes := []rune(line)
	if len(runes) > 20 {
		return string(runes[:20]) + "…"
	}
	return line
}
```

Now both a real file and an in-memory one satisfy it:

```go
	err = describe(ctx, fs.File("hello.txt"))
	if err != nil {
		log.Fatal(err)
	}
	err = describe(ctx, fs.NewMemFile("inline.txt", []byte("just some bytes")))
	if err != nil {
		log.Fatal(err)
	}
```

```
hello.txt: 13 bytes, starts with "Hello, go-fs!"
inline.txt: 15 bytes, starts with "just some bytes"
```

`fs.MemFile` is a filename plus a byte slice, nothing more:

```go
type MemFile struct {
	FileName string
	FileData []byte
}
```

It is not a `File`, because it has no backing file system — its name is just a
name. But it implements `FileReader`, so any function written against that
interface accepts it. That is the pattern to use for uploads, test fixtures and
generated content.

> [!NOTE]
> `MemFile.ReadAll` returns `FileData` directly, without copying. Do not modify
> the returned slice unless you mean to modify the file.

## Step 7: Read and write JSON

Define a struct at package level:

```go
type Config struct {
	Name  string `json:"name"`
	Debug bool   `json:"debug"`
}
```

Then serialize and load it in `main`:

```go
	cfg := Config{Name: "tutorial", Debug: true}

	err = fs.File("config.json").WriteJSONIndent(ctx, &cfg, "  ") // indented
	if err != nil {
		log.Fatal(err)
	}

	var loaded Config
	err = fs.File("config.json").ReadJSON(ctx, &loaded)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%+v\n", loaded)
```

```
{Name:tutorial Debug:true}
```

`WriteJSON` writes the compact form. `ReadXML`, `WriteXML` and
`WriteXMLIndent` are the same for XML. Because `File` is a string type,
it also marshals as a plain string inside your own structs with no extra code:

```go
type Job struct {
	Input  fs.File `json:"input"`  // "s3://bucket/in.csv"
	Output fs.File `json:"output"` // "/srv/out.csv"
}
```

That works in JSON, XML, YAML and SQL drivers, because reflection sees
`reflect.String`.

## Step 8: Clean up

```go
	err = fs.File("data").RemoveRecursive(ctx)
	if err != nil {
		log.Fatal(err)
	}
	err = fs.RemoveFiles("hello.txt", "config.json") // skips missing files
	if err != nil {
		log.Fatal(err)
	}
```

`fs.RemoveFiles` ignores files that are already gone, which is usually what
cleanup wants. `file.Remove()` reports a missing file as an error; wrap it in
`fs.RemoveErrDoesNotExist` if you would rather not care.

## What you built

A program that reads, writes, lists and cleans up files, running unchanged
against the local disk, an in-memory file system, an HTTP server and a git
repository.

What you actually learned:

- **`fs.File` is a string.** String literals work, `const` works, and it
  marshals for free. See [Why File is a string](explanation-the-file-type.md).
- **The URI prefix selects the backend.** A backend serves its prefix once it
  is registered: `httpfs` registers itself when imported, while the others are
  registered with `fs.Register` or their `NewAndRegister`, `DialAndRegister`,
  or `EnsureRegistered` functions. An unmatched scheme is an error, never a
  silent local write. See
  [Paths, URIs and the registry](explanation-path-and-uri-model.md).
- **`ctx` appears only where an operation can take long.** See
  [the context rule](explanation-context-rule.md).
- **`fs.FileReader` is the read-only interface** that both `File` and `MemFile`
  implement.

## Next steps

- [Connect a remote backend](howto-connect-a-remote-backend.md) — S3, SFTP, FTP, SMB, WebDAV, Azure, Dropbox, OneDrive, git
- [Test with MemFileSystem](howto-test-with-memfilesystem.md) — make your own code testable
- [Serve files over HTTP](howto-serve-files-over-http.md)
- [Work with archives](howto-work-with-archives.md) — ZIP and tar as file systems
- [Copy, move and compare](howto-copy-move-and-compare.md)
- [Implement a file system](tutorial-implement-a-filesystem.md) — write your own backend
- The full API on [pkg.go.dev](https://pkg.go.dev/unger.software/go-fs)
