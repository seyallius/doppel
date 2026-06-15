// Package util_test. util_bench_test.go provides benchmarks comparing CloneAny vs CloneAnyViaJSON performance.
package util_test

import (
	"testing"

	"github.com/seyallius/doppel/util"
)

type str string

// BenchmarkCloneAny_MapStringAny measures the performance of the type-switch approach.
//
//	BenchmarkCloneAny_MapStringAny          	 890202	      	  1223 ns/op
//	BenchmarkCloneAny_MapStringAny          	 864679	      	  1190 ns/op
//	BenchmarkCloneAny_MapStringAny          	 916506	      	  1202 ns/op
func BenchmarkCloneAny_MapStringAny(b *testing.B) {
	src := map[string]any{
		"id":   12345,
		"name": "Alice",
		"tags": []any{"admin", "user", "beta"},
		"meta": map[string]any{
			"created": "2023-01-01",
			"active":  true,
		},
		"meta_2": map[str]any{
			"created": "2023-01-01",
			"active":  true,
		},
	}

	b.ResetTimer()
	for b.Loop() {
		_, _ = util.CloneAny(src)
	}
}

// BenchmarkCloneAnyViaJSON_MapStringAny measures the performance of the JSON round-trip approach.
//
//	BenchmarkCloneAnyViaJSON_MapStringAny   	  232464	      5159 ns/op
//	BenchmarkCloneAnyViaJSON_MapStringAny   	  235346	      5048 ns/op
//	BenchmarkCloneAnyViaJSON_MapStringAny   	  240939	      5069 ns/op
func BenchmarkCloneAnyViaJSON_MapStringAny(b *testing.B) {
	src := map[string]any{
		"id":   12345,
		"name": "Alice",
		"tags": []any{"admin", "user", "beta"},
		"meta": map[string]any{
			"created": "2023-01-01",
			"active":  true,
		},
		"meta_2": map[str]any{
			"created": "2023-01-01",
			"active":  true,
		},
	}

	b.ResetTimer()
	for b.Loop() {
		_, _ = util.CloneAnyViaJSON(src)
	}
}
