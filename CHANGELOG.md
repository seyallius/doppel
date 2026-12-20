# Changelog

## v1.6.2

### Fixed

- The `import path ... looks internal but is not under module` warning is no longer printed for an import under a module that the module's `go.mod` requires (`github.com/casdoor/xorm-adapter/v3` for casdoor): it is a declared dependency, not a project package that went missing. The warning remains for a path next to the module that `go.mod` does not require.

## v1.6.1

Fixes from the casdoor upgrade to v1.6.0. Regenerate (`go generate ./...`); the only generated files that change are those of structs with a `doppel:"clone"` field (new tests, below) and `--strict` files whose source file imports a package that clashes with doppel's.

### Fixed

- `--strict` copied every import of the source file into the generated file. A source file importing `github.com/xorm-io/core` (a package named `core`) gave `core redeclared in this block` and `imported and not used`. Only the imports the guard's field types use are emitted now, and a used import whose name clashes with a package the generated code needs (`core`, `manual`, `util`) is imported as `src<name>` and the guard spelled with it.
- A struct with a `doppel:"clone"` field got a skipped placeholder instead of its tests. It now gets `FieldsUpToDate`, `Nil`, `CopiesEveryField` and the skip, shallow and empty tests. `DeepEqual` and `MutationIndependence` stay out, because they depend on what your function returns (a comment says so). The clone-tagged fields are left zero in the tests, so your function is called with a zero value, never a made-up one, and `CopiesEveryField` does not check them. Needs `clonetest` from this version.
- `import path ... looks internal but is not under module` was reported for every third-party import (`github.com/xorm-io/xorm`, ...), several times per run, because it only compared the host. It is now reported only for an import that shares the module path's owner (`github.com/casdoor/` for `github.com/casdoor/casdoor`) and once per path.

## v1.6.0

### Changed (read before regenerating)

- This changes `Clone()` code that compiled before. After regenerating, a `*pkg.Type` field needs the pointee's own `Clone()` (generate its package too, as for a by-value field) or, for another module's type, the convention function; until then the package fails with `v.Clone undefined` or `undefined: Clone<Struct><Field>`. Tag the field `doppel:"shallow"` to keep the old sharing on purpose. On `testdata/complex` one field changed.

### Fixed

- Three by-value field types that were taken for structs, and so generated `x.Field.Clone()` code that did not compile, are now settled with the Go type checker (`go/types`, loaded only when such a field exists; if the package cannot be loaded the old behaviour remains):
  - a type defined on an imported type (`type Wrapped ext.Status`): assigned when it is a string, int..., a `Clone<Struct><Field>` function when it is a struct;
  - a named slice or map of another package whose elements are that package's own types (`pt.Items` as `[]Item`): copied element by element;
  - a skipped struct type (own `Clone()`, or `doppel:skip-gen`) with no `Clone() (*T, error)`, such as one that only has a `Clone()` promoted from an embedded type: a `Clone<Struct><Field>` function.
  The generated code of every other field is byte-identical to before; a golden-file test (`testdata/golden_out`) enforces it.
- An untagged (deep) pointer to a struct of another package (`*auth.PasswordHistory`) was copied by assigning the pointer, so the clone and the original shared the pointee: a deep copy that wasn't one, with no failing test. It is now cloned through the pointee's `Clone()` (`manual.ClonePointer`), like a pointer to a struct of the same package. A pointer to a type from another module uses the `Clone<Struct><Field>` convention function, like a by-value field of such a type.
- `doppelgen` prints a warning for any other deep field it cannot classify and so copies by assignment (`**T`, `[2]*T`, ...), naming the field and the two ways out: `doppel:"shallow"` to confirm the sharing, or `doppel:"clone"` plus a function. Func and chan fields are not reported.

### Added

- `--copy-base` makes `Clone()` start from a copy of the struct (`c := *x`) and overwrite only the fields doppelgen handles, so a field added after generation is copied by assignment instead of zeroed. `--copy-base=A,B` applies to the named types, a bare `--copy-base` to every type of the run; `--copy-base=X` for a type not being generated is an error. Off by default: without it generated output is unchanged. Trade-offs: a new pointer, slice or map field is shared with the original until regenerated, unexported fields are copied too (`go vet` flags a struct with a lock), and `doppel:"-"` fields are set to zero explicitly. The stale-clone tests, `--strict` and `--check` still apply. The regenerate command printed by the tests includes the flag.
- `doppel:"cloneany"` deep-copies a field of type `any` or `interface{}` with `util.CloneAny`, so no `Clone<Struct><Field>` function has to be written. It is a generation error on any other type. Generated code needs doppel with this tag in `go.mod`; an older `doppelgen` treats the unknown tag as `deep`.
- `--check` verifies the generated files without writing anything: it builds each file in memory, compares it byte for byte with the one on disk, and exits non-zero if any is missing or differs, listing them and the regenerate command. It is meant for CI: unlike `--strict` it breaks no one's local build, and it catches what the generated tests cannot (a changed `doppel` tag, a hand-edited generated file, a missing file). `--check` cannot be combined with `--preview`.
- `DOPPELGEN_CHECK=1 go generate ./...` runs every `//go:generate` directive in check mode as written, with no directive edits. Use it for files written by `go generate`: they embed the directive as their regenerate command, so a direct `doppelgen --check` would report them as differing in that line, and says so in its error. Set it to `0` or `false` to turn it off.

## v1.5.0

### Added

- `--strict` makes a stale clone a build error. `--strict=Application,Flow` guards only the named types (some structs can stay optional, others strict); a bare `--strict` guards every type of the run. A guarded type's `*.clone_gen.go` ends with a conversion of the struct to an anonymous struct listing every field, exported or not, embedded ones included. Go accepts that only when the fields are identical and in the same order, so adding, removing, retyping or reordering a field stops `go build` at that line, with the regenerate command in the comment above it, until `go generate` is re-run. No run-time cost, no reflection. Trade-off: every branch touching a strict struct stops compiling until regenerated, including for unexported fields; a `doppel` tag change is not a type change, so only `FieldsUpToDate` catches that. Off by default; without it generated output is unchanged from v1.4.1. `--strict=X` for a type that is not being generated is an error.
- The regenerate command printed by the generated tests includes `--strict` when it was used.

### Fixed

- The generated `SkipFields` test for a `-`-tagged `func` field passed the func to `t.Errorf`, which `go vet` (run by `go test`) rejects, so the test package failed.
- A field whose type is an anonymous struct (`Anon struct{ A int }`) was written as `struct{...}` in `FieldsUpToDate`, which does not compile. It is now written in full.

## v1.4.1

Regenerate (`go generate ./...`) to get generated tests that compile for the fields below. If you deleted generated test files or kept a hand-written stand-in because of this, you can drop the workaround after regenerating.

### Fixed

- Generated tests now compile for fields whose type is a named non-struct type or an interface, whatever their tag (`shallow`, `-`, `empty` or none). Previously they wrote a composite literal such as `any{}` or `pipelineTypes.DomainUsageType{}`, and the whole test package failed to build. The test value now follows the field's underlying type:
  - `any` and `interface{}` are interfaces, not structs.
  - Named types are looked up where they are declared, including in other packages of the same module. A named string, int or bool gets a value of that kind; a named slice or map, a slice or map value.
  - An interface with methods stays nil, and `Test<Type>_Clone_CopiesEveryField` says in a comment that it doesn't check it.
  - A named type the generator cannot inspect (from another module) gets its zero value, `*new(T)`. So does an element or map value of such a type, also in deep slices and maps.
  - A named pointer type gets a pointer to a value; a named func or chan type keeps its zero value (`reflect.DeepEqual` never considers two non-nil funcs equal).
- Generated `Clone()` code now compiles for these fields where it did not before:
  - `doppel:"empty"` on `any` or on a named basic type from another package of the module: direct assignment instead of `T{}`.
  - Untagged (deep) `any`: calls the convention function `Clone<Struct><Field>`, as `interface{}` already did, instead of `x.Field.Clone()`.
  - Untagged named basic type from another package: direct assignment instead of `x.Field.Clone()`.
  - Untagged named slice or map type (same package, or another package of the module with builtin element types): `manual.CloneSlice` / `manual.CloneMap` instead of `x.Field.Clone()`. A named type with its own `Clone()` method still uses it.
  - Untagged slice or map of a named basic type from another package (`[]pt.Str`, `map[pt.Str]pt.Int`): copied with `manual.Identity` instead of calling `Clone()` on each element.
- Generated tests used a `ptr` helper declared in every test file, so two generated test files with pointer fields in one package did not compile. They now call `clonetest.Ptr`.
- A `*MyInt` field (pointer to a named basic type) got a `*int` test value and did not compile.
- A project package whose directory name differs from its package name (`pipeline/types` holding `package pipelineTypes`), imported without an alias, is now imported under its package name in generated files. Before, doppelgen took the name from the directory and left the import to goimports, which drops it when it cannot load the package, and the generated files failed with `undefined: pipelineTypes`.
- `Test<Type>_Clone_EmptyFields` was emitted, unused and not compiling, when the only `empty`-tagged fields were of a kind it does not check (an interface, a type from another module).
- `doppelgen --package=X` with a directory that does not exist now says so: `package directory X does not exist (relative to the working directory Y; under go generate that is the package's own directory, so omit --package or use .)`. A relative `--package` is resolved against the working directory, as in every earlier version; under `go generate` that is the directory of the file holding the directive, so `--package=./object` in package `object` meant `object/object`. README and Getting Started now say to omit `--package` in a `//go:generate` line that sits in the package being generated. A failed run no longer prints the whole flag list after the error.

### Changed

- One `Clone()` change in code that compiled before: an untagged field that points to a named basic type from another package of the module (`*pt.Int`) was copied by assigning the pointer, so the clone shared it with the original. It is now deep-copied with `manual.ClonePointer`, like a pointer to a basic type of the same package. All other `Clone()` output that compiled under v1.4.0 is unchanged.
- Generated tests write `*new(T)` instead of `T{}` (the same zero value) for shallow, `-` and `empty` fields of struct type, and for elements and map values from another module (`[]webauthn.Credential{*new(webauthn.Credential), …}`).
- New `clonetest.Ptr`. Generated tests need doppel v1.4.1 or later in `go.mod`.

### Known limitations

These are still treated as structs, so they need `doppel:"shallow"` or `doppel:"-"`:

- a type defined on an imported type (`type Wrapped ext.Status`), when tagged `empty` or left untagged;
- a named slice or map from another package whose elements are that package's own types (`pt.Items` defined as `[]Item`), when left untagged.

## v1.4.0

### Added

- Generated tests now catch a stale `Clone()`, one whose struct changed after it was generated:
  - `Test<Type>_Clone_FieldsUpToDate` compares the struct's exported fields (name, type, `doppel` tag, order) with the list recorded at generation time. On any difference it fails, lists the fields added, removed or changed, and prints the command that regenerates the file: the `//go:generate` line that ran `doppelgen`, or the flags and type list it was run with.
  - `Test<Type>_Clone_CopiesEveryField` clones a value whose every exported field is non-zero and fails for each field that comes out zero, which also catches a hand-edited `Clone()` that drops a field. Fields tagged `doppel:"-"` or `doppel:"empty"` are exempt; `doppel:"shallow"` fields count as copied.
- New package `github.com/seyallius/doppel/clonetest` with the checks behind these tests. Generated tests import it, so consumers need doppel v1.4.0 or later in their `go.mod`.
- README and Getting Started: install `doppelgen` as a Go tool (`go get -tool github.com/seyallius/doppel/cmd/doppelgen@v1.4.0`, then `//go:generate go tool doppelgen ...`). With a plain `go run` directive, `go mod tidy` drops the generator's dependencies from `go.sum` and `go generate` fails with `missing go.sum entry`.

### Changed

- The `// Source:` header of generated files is now relative to the module root (or only the file name), not an absolute path. Regenerating on another machine no longer rewrites every header. `Clone()` code is otherwise unchanged.

### Fixed

- Generated tests for structs with `time.Time` or `time.Duration` fields now compile. They used `""` as the test value.
- `Test<Type>_Clone_MutationIndependence` for a map of structs keyed by a primitive inserted the key the original already held, so it always failed.
- Generated tests for structs with a generic field type (`Box[int]`) tagged `shallow` or `-` now compile. They wrote the type as `unknown{}`. Deep-cloning a generic field is still not supported.
