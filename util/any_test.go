// Package util_test. any_test.go - Provides unit tests for the util escape hatch utilities (CloneAny, CloneAnyViaJSON).
package util_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/seyallius/doppel/util"
	"github.com/stretchr/testify/require"
)

// ----------------------------------------- Test Fixtures --------------------------------------- //

// customStruct is a test fixture representing a user-defined type.
type customStruct struct {
	Name string
	Age  int
}

// unmarshalableStruct is a test fixture containing a channel, which cannot be JSON-marshaled.
type unmarshalableStruct struct {
	Name string
	Ch   chan int
}

type stepStatus string

// -------------------------------------------- Tests ------------------------------------------ //

// TestCloneAny_Nil verifies that nil inputs return nil without errors.
func TestCloneAny_Nil(t *testing.T) {
	t.Parallel()
	got, err := util.CloneAny(nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != nil {
		t.Fatalf("expected nil, got %v", got)
	}
}

// TestCloneAny_Primitives verifies that basic types are returned unchanged.
func TestCloneAny_Primitives(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		input any
	}{
		{"string", "hello"},
		{"int", 42},
		{"float64", 3.14},
		{"bool", true},
		{"time", time.Now()},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := util.CloneAny(tt.input)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tt.input) {
				t.Errorf("expected %v, got %v", tt.input, got)
			}
		})
	}
}

// TestCloneAny_Slices verifies that slices are deeply copied and independent.
func TestCloneAny_Slices(t *testing.T) {
	t.Parallel()

	t.Run("slice_of_any", func(t *testing.T) {
		t.Parallel()
		src := []any{"a", 1, true}
		got, err := util.CloneAny(src)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		clonedSlice, ok := got.([]any)
		if !ok {
			t.Fatalf("expected []any, got %T", got)
		}

		// Mutate original
		src[0] = "mutated"

		if clonedSlice[0] == "mutated" {
			t.Error("clone was affected by original mutation")
		}
	})

	t.Run("slice_of_strings", func(t *testing.T) {
		t.Parallel()
		src := []string{"a", "b"}
		got, err := util.CloneAny(src)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		clonedSlice, ok := got.([]string)
		if !ok {
			t.Fatalf("expected []string, got %T", got)
		}

		src[0] = "mutated"
		if clonedSlice[0] == "mutated" {
			t.Error("clone was affected by original mutation")
		}
	})
}

// TestCloneAny_Maps verifies that maps are deeply copied and independent.
func TestCloneAny_Maps(t *testing.T) {
	t.Parallel()
	t.Run("map_string_any", func(t *testing.T) {
		t.Parallel()
		src := map[string]any{
			"key1":   "value1",
			"key2":   42,
			"nested": map[string]any{"inner": true},
		}
		got, err := util.CloneAny(src)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		clonedMap, ok := got.(map[string]any)
		if !ok {
			t.Fatalf("expected map[string]any, got %T", got)
		}

		// Mutate original nested map
		src["nested"].(map[string]any)["inner"] = false

		if clonedMap["nested"].(map[string]any)["inner"] == false {
			t.Error("clone nested map was affected by original mutation")
		}
	})
}

// TestCloneAny_Pointers verifies that pointers are allocated freshly.
func TestCloneAny_Pointers(t *testing.T) {
	t.Parallel()
	str := "hello"
	src := &str

	got, err := util.CloneAny(src)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	clonedPtr, ok := got.(*string)
	if !ok {
		t.Fatalf("expected *string, got %T", got)
	}

	if clonedPtr == src {
		t.Error("clone pointer has same address as original")
	}
	if *clonedPtr != *src {
		t.Error("clone pointer value differs from original")
	}
}

// TestCloneAny_UnsupportedType verifies that custom structs trigger an error.
func TestCloneAny_UnsupportedType(t *testing.T) {
	t.Parallel()
	src := customStruct{Name: "Alice", Age: 30}
	_, err := util.CloneAny(src)
	if err == nil {
		t.Fatal("expected error for unsupported custom struct, got nil")
	}
}

// TestCloneAny_NilInterface verifies that nils and typed nils are handled correctly.
func TestCloneAny_NilInterface(t *testing.T) {
	t.Parallel()

	type customString string
	testCases := []struct {
		name string
		in   any
	}{
		{"nil", nil},
		{"empty map declaration", map[string]any{}},
		{"typed nil custom map", (map[customString]any)(nil)},
		{"empty map creation", make(map[string]any)},
		{"empty slice declaration", []any{}},
		{"empty slice creation", new(string)},
		{"typed nil ptr", (*string)(nil)},
		{"typed nil slice", ([]string)(nil)},
	}

	for _, tc := range testCases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := util.CloneAny(tc.in)
			require.NoError(t, err)

			if got == nil {
				return
			}

			require.Equal(t, tc.in, got)
		})
	}
}

func TestCloneAny_DefinedPrimitive(t *testing.T) {
	t.Parallel()

	// stepStatus is a defined type, not a type alias.
	// It will bypass `case string:` and hit the reflect.Kind() fallback.
	var x any = stepStatus("active")

	got, err := util.CloneAny(x)
	require.NoError(t, err)
	require.Equal(t, x, got)

	// Verify the exact type is preserved
	_, ok := got.(stepStatus)
	require.True(t, ok, "expected defined type stepStatus to be preserved")
}

func TestCloneAny_DefinedMapKey(t *testing.T) {
	t.Parallel()

	src := map[stepStatus]any{
		"step1": "active",
		"step2": 42,
		"step3": map[string]any{"nested": true},
	}

	got, err := util.CloneAny(src)
	require.NoError(t, err)

	clonedMap, ok := got.(map[stepStatus]any)
	require.True(t, ok, "expected map[stepStatus]any, got %T", got)

	// Verify independence
	src["step1"] = "mutated"
	require.Equal(t, "active", clonedMap["step1"])

	// Verify nested map independence
	src["step3"].(map[string]any)["nested"] = false
	require.Equal(t, true, clonedMap["step3"].(map[string]any)["nested"])
}

// TestCloneAnyViaJSON_CustomStruct verifies the JSON round-trip fallback.
// WARNING: This test explicitly documents the type-coercion gotcha!
func TestCloneAnyViaJSON_CustomStruct(t *testing.T) {
	t.Parallel()
	src := customStruct{Name: "Alice", Age: 30}
	got, err := util.CloneAnyViaJSON(src)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// JSON unmarshals objects into map[string]any when target is `any`
	clonedMap, ok := got.(map[string]any)
	if !ok {
		t.Fatalf("expected map[string]any (JSON object), got %T", got)
	}

	if clonedMap["Name"] != "Alice" {
		t.Errorf("expected Name 'Alice', got %v", clonedMap["Name"])
	}

	// JSON unmarshals numbers into float64 when target is `any`
	if ageFloat, ok := clonedMap["Age"].(float64); !ok || ageFloat != 30.0 {
		t.Errorf("expected Age to be coerced to float64(30), got %v (%T)", clonedMap["Age"], clonedMap["Age"])
	}
}

// TestCloneAnyViaJSON_Unmarshalable verifies that unmarshalable types return an error.
func TestCloneAnyViaJSON_Unmarshalable(t *testing.T) {
	t.Parallel()
	src := unmarshalableStruct{Name: "Bob", Ch: make(chan int)}
	_, err := util.CloneAnyViaJSON(src)
	if err == nil {
		t.Fatal("expected error for unmarshalable struct (contains chan), got nil")
	}
}
