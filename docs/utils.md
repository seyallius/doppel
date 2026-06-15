# Util (Escape Hatches)

The `util` package provides runtime type-inspection helpers for cloning untyped (`any`) data structures.

> **Warning:** These functions contradict doppel's core philosophy of "explicit, zero-reflection, compile-time cloning."
> They are provided strictly as an escape hatch for schemaless JSON payloads (e.g., `map[string]any`).

---

## `CloneAny`

```go
func CloneAny(value any) (any, error)
```

Creates a deep copy of an untyped value using **explicit runtime type switches**. (no reflection is used!)

- **Performance:** Very fast (no reflection, no allocations beyond the copies).
- **Limitations:** Fails on custom structs hidden inside the `any` interface. Fails on deeply nested combinations not
  explicitly handled.

**Usage in `doppelgen` stubs:**

```go
//todo(CloneUserMetadataVal): implement a function with signature:
//   func CloneUserMetadataVal(src any) (any, error)
func CloneUserMetadataVal(src any) (any, error) {
    return util.CloneAny(src)
}
```

---

## `CloneAnyViaJSON`

```go
func CloneAnyViaJSON(value any) (any, error)
```

The "nuclear option". Creates a deep copy by marshaling the value to JSON and unmarshaling it back. Use this only when
`CloneAny` fails because your payload contains custom structs.

- **Performance:** Slow (allocates byte buffers, relies on `encoding/json`).
  > `CloneAny` is ~5-7x faster than the JSON round-trip because it avoids allocating byte buffers and relies on
  zero-reflection type switches. See `BenchmarkCloneAny_MapStringAny` vs `BenchmarkCloneAnyViaJSON_MapStringAny` in
  [util/any_bench_test.go](../util/any_bench_test.go) for exact measurements on your machine.
- **⚠️ Type Coercion Gotcha:** Because `encoding/json` unmarshals into `any`, **custom structs will be coerced
  into `map[string]any`**, and **all numbers will become `float64`**.

---

## What's next?

- **[Struct Tags](struct-tags.md)** — Tag directives for code generation.

<!-- Navigation (AUTO-GENERATED - DO NOT EDIT) -->

---

<div style="margin-top: 3rem; margin-bottom: 1rem; padding: 2rem 1.5rem; border-top: 2px solid #1e293b; border-radius: 12px; background: linear-gradient(145deg, #0f172a, #0b111c);">
    <div style="margin-top: 1.5rem; padding-top: 1rem; border-top: 1px solid #e1e4e8; text-align: center; color: #586069; font-size: 0.85rem;">
        📚 doppel Documentation • Utils
    </div>
    <div style="display: flex; justify-content: space-between; align-items: stretch; gap: 1.5rem; flex-wrap: wrap; margin-top: 1.5rem;">
        <div style="flex: 1; min-width: 200px;"><a href="manual-helpers.md" style="display: flex; align-items: center; gap: 0.75rem; padding: 1rem 1.5rem; background: linear-gradient(135deg, #3b82f6, #1d4ed8); color: #ffffff; text-decoration: none; border-radius: 8px; font-weight: 600; font-size: 14px; line-height: 1.4; box-shadow: 0 2px 4px rgba(59, 130, 246, 0.3);">
                <span style="font-size: 1.2rem; font-weight: 700; line-height: 1;">←</span>
                <span style="display: flex; flex-direction: column; line-height: 1.3;">
                    <span style="font-size: 0.7rem; opacity: 0.85; text-transform: uppercase; letter-spacing: 0.05em; margin-bottom: 2px;">Previous</span>
                    <span style="font-size: 1rem; font-weight: 600;">Manual Helpers</span>
                </span>
            </a></div>
        <div style="flex: 1; min-width: 200px; display: flex; justify-content: center; align-items: center;">
            <a href="INDEX.md" style="display: flex; align-items: center; justify-content: center; gap: 0.75rem; padding: 1rem 1.5rem; background: linear-gradient(135deg, #8b5cf6, #6d28d9); color: #ffffff; text-decoration: none; border-radius: 8px; font-weight: 600; font-size: 14px; line-height: 1.4; box-shadow: 0 2px 4px rgba(139, 92, 246, 0.3); text-align: center;">
                <span style="font-size: 1.2rem; font-weight: 700; line-height: 1;">⌂</span>
                <span style="display: flex; flex-direction: column; line-height: 1.3;">
                    <span style="font-size: 0.7rem; opacity: 0.85; text-transform: uppercase; letter-spacing: 0.05em; margin-bottom: 2px;">Return to</span>
                    <span style="font-size: 1rem; font-weight: 600;">Index</span>
                </span>
            </a>
        </div>
        <div style="flex: 1; min-width: 200px; display: flex; justify-content: flex-end;"><a href="struct-tags.md" style="display: flex; align-items: center; justify-content: flex-end; gap: 0.75rem; padding: 1rem 1.5rem; background: linear-gradient(135deg, #10b981, #047857); color: #ffffff; text-decoration: none; border-radius: 8px; font-weight: 600; font-size: 14px; line-height: 1.4; text-align: right; box-shadow: 0 2px 4px rgba(16, 185, 129, 0.3);">
                <span style="display: flex; flex-direction: column; line-height: 1.3;">
                    <span style="font-size: 0.7rem; opacity: 0.85; text-transform: uppercase; letter-spacing: 0.05em; margin-bottom: 2px;">Next</span>
                    <span style="font-size: 1rem; font-weight: 600;">Struct Tags</span>
                </span>
                <span style="font-size: 1.2rem; font-weight: 700; line-height: 1;">→</span>
            </a></div>
    </div>
</div>
<!-- /Navigation -->

