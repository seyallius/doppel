<p align="center">
  <strong>doppel</strong>
</p>

<p align="center">
  Your data's doppelgänger — deep copies without side effects.
</p>

<p align="center">
  <a href="https://pkg.go.dev/github.com/seyallius/doppel"><img src="https://pkg.go.dev/badge/github.com/seyallius/doppel.svg" alt="Go Reference"></a>
  <a href="https://github.com/seyallius/doppel/blob/main/go.mod"><img src="https://img.shields.io/badge/Go-1.25+-00ADD8?logo=go" alt="Go Version"></a>
  <a href="https://github.com/seyallius/doppel/blob/main/LICENSE"><img src="https://img.shields.io/badge/License-MIT-green.svg" alt="License"></a>
</p>

doppel is a Go library for safe, explicit deep cloning of complex data structures. It provides a minimal, zero-reflection API built around composable generic helpers that integrate directly into your type's `Clone()` method.

Go assignment is a shallow copy. Structs with pointer fields, slices, and maps silently share memory between "originals" and "copies," leading to subtle bugs. doppel solves this by giving you full control over every field, every allocation, and every edge case.

---

## Why doppel?

| Principle           | What it means                                                             |
|---------------------|---------------------------------------------------------------------------|
| **Explicit**        | Every clone path is visible and auditable — no hidden behavior.           |
| **Composable**      | `CloneSlice`, `CloneMap`, `ClonePointer` wire together in your `Clone()`. |
| **Zero reflection** | No magic, maximum speed. Generics-based helpers with no runtime overhead. |
| **Code generation** | Optional `doppelgen` tool generates `Clone()` methods from struct tags.   |

---

## Architecture

```
core          — Interfaces: Cloner[T], SelfClonable[T], FuncCloner[T], error types, tag contract
manual        — Generic helpers: CloneSlice, CloneMap, ClonePointer, Identity
doppel        — Top-level API: Clone[T], MustClone[T]
```

### Clone dispatch

```
doppel.Clone(user)  →  user.Clone()  →  manual.CloneSlice + CloneMap + ClonePointer
                        (zero overhead)      (fully visible, fully controlled)
```

There is no priority chain, no registry, and no reflection. You own the clone path.

---

## Quick start

### 1. Define your type

```go
type User struct {
    ID     int64
    Name   string
    Active bool
    Tags   []string
    Scores map[string]int
}
```

### 2. Implement `Clone()`

```go
func (u *User) Clone() (*User, error) {
    if u == nil { return nil, nil }

    tags, err := manual.CloneSlice(u.Tags, manual.Identity[string])
    if err != nil {
        return nil, core.WrapError("User.Tags", err)
    }

    scores, err := manual.CloneMap(u.Scores, manual.Identity[int])
    if err != nil {
        return nil, core.WrapError("User.Scores", err)
    }

    return &User{ID: u.ID, Name: u.Name, Active: u.Active, Tags: tags, Scores: scores}, nil
}
```

### 3. Call `doppel.Clone`

```go
cloned, err := doppel.Clone(original)

// Mutate the original — the clone is unaffected
original.Tags[0] = "mutated"
// cloned.Tags[0] still has the original value
```

### Code Generation with doppelgen

`doppelgen` reads your Go source files, finds structs annotated with `doppel:"..."` tags, and generates `*.clone_gen.go` files that implement `SelfClonable[T]`.
It also generates companion `*.clone_gen_test.go` test files that verify nil safety, deep-copy independence, skip/shallow/empty field semantics, and more.

The generated tests also catch a stale clone, one whose struct changed after `Clone()` was generated:

- `Test<Type>_Clone_FieldsUpToDate` compares the struct's fields (name, type, tag, order) with the ones recorded at generation time. When a field was added, removed or changed without re-running the generator, it fails, lists the differences, and prints the command that regenerates the file.
- `Test<Type>_Clone_CopiesEveryField` clones a value whose every exported field is non-zero and fails for any field that comes out zero, so a hand-edited `Clone()` that drops a field is caught too. Fields tagged `doppel:"-"` or `doppel:"empty"` are exempt; `doppel:"shallow"` fields count as copied.

Unexported fields are never cloned by doppelgen, so neither test looks at them.

These tests run with `go test`. To fail `go build` instead, see [`--strict`](#stopping-the-build-on-a-stale-clone---strict); to fail CI, see [`--check`](#checking-generated-files-in-ci---check).

### Quick start

Install `doppelgen` as a [Go tool](https://go.dev/doc/modules/managing-dependencies#tools) of your module (Go 1.24+), pinned to a version:

```bash
go get -tool github.com/seyallius/doppel/cmd/doppelgen@v1.6.0
```

Add a directive to any Go file of the package that holds your structs:

```go
//go:generate go tool doppelgen --type=MyStruct
```

`go generate` runs the command in the directory of the file that holds the
directive, so leave `--package` out when the directive sits in the package being
generated: that package is already the working directory. A relative `--package`
is resolved against the working directory, so `--package=./object` in a file of
package `object` points at `object/object` and fails. To generate a different
package from a directive, give its path relative to the directive's file, as
[cmd/doppelgen/main.go](https://github.com/seyallius/doppel/blob/main/cmd/doppelgen/main.go) does.

Then run:

```bash
go generate ./...
```

Why a tool and not `//go:generate go run github.com/seyallius/doppel/cmd/doppelgen ...`? A `go:generate` comment is not an import, so `go mod tidy` does not see that your module needs the generator. It drops the generator's own dependencies (such as `cobra`) from your `go.sum`, and the next `go generate` fails with `missing go.sum entry`. The `tool` line that `go get -tool` adds to `go.mod` makes the dependency explicit, so `go mod tidy` keeps those entries, and everyone who runs `go generate` uses the same generator version.

### Checking generated files in CI (`--check`)

`doppelgen --check` writes nothing: it builds every file in memory, compares it with the
file on disk, and exits non-zero (listing the files that are missing or differ, and the
regenerate command) if any is stale. Unlike `--strict` it never breaks anyone's local build,
and it catches more than the generated tests do: a changed `doppel` tag, a hand-edited
generated file, a missing file.

If you generate with `go generate`, check the same way, so each directive runs exactly as
written:

```bash
DOPPELGEN_CHECK=1 go generate ./...
```

The generated files embed the regenerate command, which under `go generate` is the directive
line itself. A direct `doppelgen --check --type=...` therefore reports files written by
`go generate` as differing only in that command. Pin the tool version (`go get -tool
...@vX.Y.Z`) so CI and developers produce identical bytes. `--check` cannot be combined with
`--preview`. `go generate` stops at the first failing directive of a package.

### Stopping the build on a stale clone (`--strict`)

By default a stale clone is caught by the generated tests, so it relies on `go test`
running before you deploy. Add `--strict` to make the build itself fail instead:

```go
//go:generate go tool doppelgen --strict=Application,Flow --type=Application,Flow,Menu
```

`--strict=A,B` guards only the named types, so some structs can stay optional while
others are strict; a bare `--strict` guards every type of the run (write the list with
`=`, since `--strict Application` does not take a value). A strict type's
`*.clone_gen.go` ends with a conversion of the struct to an anonymous struct that lists
every field. Go allows that only when the fields are identical and in the same order,
so adding, removing, retyping or reordering a field (an unexported one too) makes
`go build` fail at that line, with the regenerate command in the comment above it,
until someone runs `go generate`. It costs nothing at run time and uses no reflection.

The trade-off: every branch that touches a strict struct stops compiling until
`go generate` is re-run, work in progress included. Use it for structs where a
silently missing field is a security or data bug. A change of a `doppel` tag does not
change the struct's type, so only the generated tests catch that.

### Copying new fields instead of zeroing them (`--copy-base`)

By default `Clone()` builds a new struct from the fields it knew at generation time, so a
field added later and not yet regenerated comes out as its zero value. With `--copy-base` the
clone starts as a copy of the struct (`c := *x`) and only the fields doppelgen handles are
overwritten, so the new field is copied by assignment:

```go
//go:generate go tool doppelgen --copy-base=Application --type=Application,Menu
```

`--copy-base=A,B` applies to the named types, a bare `--copy-base` to every type of the run
(write the list with `=`). Off by default; without it generated output is unchanged.

The trade-offs:

- A new pointer, slice or map field is *shared* between the original and the clone until you
  regenerate: nothing breaks visibly, but a change shows up in both. The `FieldsUpToDate` test,
  `--strict` and `--check` still report the stale clone, so keep them on.
- `doppel:"-"` fields are set to their zero value explicitly, as before.
- Unexported fields are copied too (the default never touches them). A struct holding a
  `sync.Mutex` is flagged by `go vet` (copylocks); leave `--copy-base` off for such a type.

The generator produces files like `user.clone_gen.go` with a header
`Code generated by doppelgen. DO NOT EDIT.`

A runnable example is present in [main.go](./cmd/doppelgen/main.go). It generates structs for types in [testdata](./cmd/doppelgen/testdata) in preview mode (remove `--preview` for actual file generation). 

If you want full control, install `doppelgen` locally (see [doppelgen installation](#installation)) and run the CLI yourself.
### Flags

| Flag        | Description                                                                  |
|-------------|------------------------------------------------------------------------------|
| `--type`    | Comma-separated struct names                                                 |
| `--package` | Target package directory, relative to the working directory (can be specified multiple times for multi-package; omit it in `//go:generate`) |
| `--output`  | Output directory (locked/disallowed when using multiple `--package` flags)   |
| `--strict`  | `--strict` or `--strict=A,B`: fail `go build` when the struct changes after generation (all types, or only those named) |
| `--copy-base` | `--copy-base` or `--copy-base=A,B`: start `Clone()` from `c := *x`, so a field added after generation is copied, not zeroed |
| `--check`   | Write nothing; exit non-zero if a generated file is missing or differs (CI) |
| `--tag`     | Custom struct tag name (default: doppel)                                     |
| `--preview` | Print generated code to stdout                                               |

---

## Installation

```bash
// Using in code
go get github.com/seyallius/doppel

// Installing doppelgen as a tool of your module (recommended, see Quick start above)
go get -tool github.com/seyallius/doppel/cmd/doppelgen@v1.6.0

// Or installing the doppelgen binary globally
go install github.com/seyallius/doppel/cmd/doppelgen@latest
```

Requires **Go 1.25** or later.

---

## Features

- **Zero-reflection cloning** — generics-based helpers, no runtime overhead
- **Composable helpers** — `CloneSlice`, `CloneMap`, `ClonePointer` wire together in `Clone()`
- **Contextual errors** — field-path annotated errors with `errors.Is`/`errors.As` support
- **Nil-safety** — all helpers preserve nil/empty distinction
- **Thread-safe** — all public types are safe for concurrent use
- **Struct tags** — `doppel:"-"`, `doppel:"shallow"`, `doppel:"clone"`, `doppel:"deep"` for code generation
- **Zero dependencies** — only the Go standard library

---

## Performance

| Approach                    | ns/op | B/op   | allocs/op |
|-----------------------------|-------|--------|-----------|
| Manual `Clone()` (User)     | ~750  | ~480   | ~12       |
| Manual `Clone()` (Order)    | ~1200 | ~800   | ~20       |
| Shallow copy (baseline)     | ~1    | 0      | 0         |

See [Benchmarks](docs/benchmarks.md) for detailed data.

---

## Documentation

| # | Page                                         | Topic                               |
|---|----------------------------------------------|-------------------------------------|
| 1 | [Getting Started](./docs/getting-started.md) | Install, first clone, API guide     |
| 2 | [SelfClonable](./docs/self-clonable.md)      | The `Clone()` method pattern        |
| 3 | [Manual Helpers](./docs/manual-helpers.md)   | CloneSlice, CloneMap, ClonePointer  |
| 4 | [Struct Tags](./docs/struct-tags.md)         | Tag directives for code generation  |
| 5 | [Benchmarks](./docs/benchmarks.md)           | Performance data                    |
| 6 | [API Reference](./docs/api-reference.md)     | Complete function signatures        |

---

## Development

```bash
just test              # Run all tests
just test-coverage     # Generate coverage report
just bench             # Run all benchmarks
just all-checks        # Format, vet, lint, staticcheck
just generate-nav      # Update doc navigation links
```

## License

[MIT](./LICENSE)
