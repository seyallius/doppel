// Package util_test. util_bench_test.go provides benchmarks comparing CloneAny vs CloneAnyViaJSON performance.
package util_test

import (
	"testing"

	"github.com/seyallius/doppel/util"
)

// BenchmarkCloneAny_MapStringAny measures the performance of the type-switch approach.
//
//	BenchmarkCloneAny_MapStringAny          	 1806217	       631.4 ns/op
//	BenchmarkCloneAny_MapStringAny          	 2026348	       559.3 ns/op
//	BenchmarkCloneAny_MapStringAny          	 1992130	       578.3 ns/op
func BenchmarkCloneAny_MapStringAny(b *testing.B) {
	src := map[string]any{
		"id":   12345,
		"name": "Alice",
		"tags": []any{"admin", "user", "beta"},
		"meta": map[string]any{
			"created": "2023-01-01",
			"active":  true,
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = util.CloneAny(src)
	}
}

// BenchmarkCloneAnyViaJSON_MapStringAny measures the performance of the JSON round-trip approach.
//
//	BenchmarkCloneAnyViaJSON_MapStringAny   	  331908	      3518 ns/op
//	BenchmarkCloneAnyViaJSON_MapStringAny   	  325178	      3624 ns/op
//	BenchmarkCloneAnyViaJSON_MapStringAny   	  302668	      3648 ns/op
func BenchmarkCloneAnyViaJSON_MapStringAny(b *testing.B) {
	src := map[string]any{
		"id":   12345,
		"name": "Alice",
		"tags": []any{"admin", "user", "beta"},
		"meta": map[string]any{
			"created": "2023-01-01",
			"active":  true,
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = util.CloneAnyViaJSON(src)
	}
}
