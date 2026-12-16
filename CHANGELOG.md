# Changelog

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
