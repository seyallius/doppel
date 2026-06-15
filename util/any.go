// Package util. any.go - <description of what this any.go is going to achieve.>
package util

import (
	"encoding/json"
	"fmt"
	"reflect"
	"time"
)

// --------------------------------------------- Types ---------------------------------------------- //

// CloneAnyFallbackFunc is a function that is invoked when a type cannot be
// determined at compile time. It is called with the input value and should
// return a deep copy of that value.
//
// This fallback function is used when dealing with schemaless JSON payloads
// (map[string]any).
//
// Example:
//
//	cloned, err := CloneAny(src, func(src any) (any, error) {
//	    data, err := json.Marshal(src)
//	    if err != nil {
//	        return nil, err
//	    }
//	    var dst any
//	    err = json.Unmarshal(data, &dst)
//	    if err != nil {
//	        return nil, err
//	    }
//	    return dst, nil
//	})
type CloneAnyFallbackFunc func(any) (any, error)

// -------------------------------------------- Public API ------------------------------------------ //

// CloneAny creates a deep copy of an untyped (any) value using explicit runtime type switches.
//
// This is designed to be used as a drop-in implementation for doppelgen's
// convention-based //todo stubs (e.g., CloneEntityFieldNameVal) when dealing with
// schemaless JSON payloads (map[string]any).
//
// Performance: Very fast for known types. Falls back to reflection only for
// unknown types to safely handle the "Go typed-nil interface gotcha" and defined primitives.
//
// Limitations:
//   - Fails on custom structs hidden inside the `any` interface.
//   - Fails on defined types based on slices/maps/pointers (e.g., type MySlice []string).
//
// If your `any` payload contains custom structs or defined containers, use CloneAnyViaJSON instead.
func CloneAny(value any, fallbackFunc ...CloneAnyFallbackFunc) (any, error) {
	// Fast path: true nil interface
	if value == nil {
		return nil, nil
	}

	var fallback CloneAnyFallbackFunc
	if len(fallbackFunc) > 0 && fallbackFunc[0] != nil {
		fallback = fallbackFunc[0]
	}

	switch v := value.(type) {
	// === Primitives & Time ===
	case string, int, int8, int16, int32, int64,
		uint, uint8, uint16, uint32, uint64,
		float32, float64, bool, complex64, complex128, uintptr,
		time.Time, time.Duration:
		return v, nil

	// === Maps ===
	case map[string]any:
		return cloneMapAny(v, fallback)
	case map[int]any:
		return cloneMapAny(v, fallback)
	case map[string]string:
		return cloneMapPrimitive(v), nil
	case map[string]int:
		return cloneMapPrimitive(v), nil
	case map[string]bool:
		return cloneMapPrimitive(v), nil
	case map[string]float64:
		return cloneMapPrimitive(v), nil

	// === Slices ===
	case []any:
		return cloneSliceAny(v, fallback)
	case []string:
		return clonePrimitiveSlice(v), nil
	case []int:
		return clonePrimitiveSlice(v), nil
	case []int8:
		return clonePrimitiveSlice(v), nil
	case []int16:
		return clonePrimitiveSlice(v), nil
	case []int32:
		return clonePrimitiveSlice(v), nil
	case []int64:
		return clonePrimitiveSlice(v), nil
	case []uint:
		return clonePrimitiveSlice(v), nil
	case []uint8:
		return clonePrimitiveSlice(v), nil
	case []uint16:
		return clonePrimitiveSlice(v), nil
	case []uint32:
		return clonePrimitiveSlice(v), nil
	case []uint64:
		return clonePrimitiveSlice(v), nil
	case []float32:
		return clonePrimitiveSlice(v), nil
	case []float64:
		return clonePrimitiveSlice(v), nil
	case []bool:
		return clonePrimitiveSlice(v), nil
	case []complex64:
		return clonePrimitiveSlice(v), nil
	case []complex128:
		return clonePrimitiveSlice(v), nil
	case []time.Time:
		return clonePrimitiveSlice(v), nil
	case []time.Duration:
		return clonePrimitiveSlice(v), nil

	// === Pointers to Primitives ===
	case *string:
		return clonePtr(v), nil
	case *int:
		return clonePtr(v), nil
	case *bool:
		return clonePtr(v), nil
	case *float64:
		return clonePtr(v), nil
	case *time.Time:
		return clonePtr(v), nil
	case *time.Duration:
		return clonePtr(v), nil

	default:
		// THE GO INTERFACE NIL GOTCHA:
		// When a typed nil (e.g., a nil map, slice, or pointer) is passed into an `any`
		// interface, the interface itself is NOT nil. It holds a (Type, Value) tuple
		// where Type is the concrete type and Value is nil.
		// Because the Type part is not nil, `value == nil` evaluates to false.
		// We use reflect to safely detect and handle typed nils without panicking.
		rv := reflect.ValueOf(value)

		// 1. THE GO INTERFACE NIL GOTCHA (Reference Types)
		// When a typed nil (e.g., a nil map, slice, or pointer) is passed into an `any`
		// interface, the interface itself is NOT nil. We use reflect to catch them.
		switch rv.Kind() {
		case reflect.Map, reflect.Slice, reflect.Ptr, reflect.Chan, reflect.Func, reflect.Interface:
			if rv.IsNil() {
				return nil, nil // Successfully caught the typed nil!
			}
		}

		// 2. DEFINED PRIMITIVE TYPES (e.g., type StepStatus string)
		// A type switch only matches exact types. It will not match a defined type
		// against its underlying primitive (e.g., StepStatus won't match `case string:`).
		// However, because defined primitives are still value types with no pointers,
		// returning the interface value as-is is a mathematically sound deep copy!
		switch rv.Kind() {
		case reflect.String, reflect.Bool,
			reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
			reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
			reflect.Float32, reflect.Float64,
			reflect.Complex64, reflect.Complex128:
			return value, nil
		}

		// 3. REFLECTION FALLBACK FOR DEFINED MAPS AND SLICES
		// If the user passes a map or slice of a defined type (e.g., map[StepMetadataKey]any),
		// it bypasses the fast-path type switch. We use reflection to iterate and clone elements,
		// recursively calling CloneAny to handle the values safely. This avoids the "shared backing
		// array" gotcha because reflect.MakeSlice/MakeMap allocates entirely new memory.
		switch rv.Kind() {
		case reflect.Map:
			return cloneMapReflect(rv, fallback)
		case reflect.Slice:
			return cloneSliceReflect(rv, fallback)
		}

		// 4. CUSTOM STRUCTS / POINTERS TO STRUCTS -> Delegate to Fallback!
		if fallback != nil {
			return fallback(value)
		}

		return nil, fmt.Errorf("doppel/util: unsupported type `%T`. Provide a fallback function to clone custom domain types, or use `util.CloneAnyViaJSON`", value)
	}
}

// CloneMapOfAny creates a deep copy of a map with untyped (any) values.
// It accepts a fallback function to handle custom domain types hidden inside the `any` values.
func CloneMapOfAny[K comparable](mapp map[K]any, fallback CloneAnyFallbackFunc) (map[K]any, error) {
	if mapp == nil {
		return nil, nil
	}

	cloned := make(map[K]any, len(mapp))
	for k, v := range mapp {
		clonedVal, err := CloneAny(v, fallback)
		if err != nil {
			return nil, fmt.Errorf("doppel/util: CloneMapOfAny key [%v]: %w", k, err)
		}
		cloned[k] = clonedVal
	}
	return cloned, nil
}

// CloneAnyViaJSON creates a deep copy of an untyped (any) value by marshaling it to JSON and unmarshaling it back.
//
// This is the "nuclear option" for schemaless JSON payloads that contain custom structs
// or complex nested types that CloneAny's type switch cannot handle.
//
// Performance: Slow. It allocates byte buffers and relies on encoding/json.
// Use this only when CloneAny returns an error and you absolutely must deep copy the payload.
func CloneAnyViaJSON(value any) (any, error) {
	if value == nil {
		return nil, nil
	}

	b, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("doppel/util: JSON marshal failed: %w", err)
	}

	var dst any
	if err = json.Unmarshal(b, &dst); err != nil {
		return nil, fmt.Errorf("doppel/util: JSON unmarshal failed: %w", err)
	}

	return dst, nil
}

// ------------------------------------------- Internal Helpers ------------------------------------- //

// clonePrimitiveSlice creates an independent deep copy of a slice of primitive/value types.
//
// THE GO SLICE GOTCHA:
// In Go, a slice is a small struct (the "header") containing a pointer to a backing array,
// a length, and a capacity. Simple assignment copies the header, meaning both slices
// share the exact same underlying array. Mutating elements via index (e.g., src[0] = "x")
// will affect both slices. To achieve a true deep copy, we must allocate a new backing
// array using make() and copy the elements over.
func clonePrimitiveSlice[T any](src []T) []T {
	if src == nil {
		return nil
	}
	dst := make([]T, len(src))
	copy(dst, src)
	return dst
}

// cloneMapAny handles the recursive cloning of maps with 'any' values.
func cloneMapAny[K comparable](src map[K]any, fallback CloneAnyFallbackFunc) (map[K]any, error) {
	if src == nil {
		return nil, nil
	}
	copied := make(map[K]any, len(src))
	for k, val := range src {
		copiedVal, err := CloneAny(val, fallback)
		if err != nil {
			return nil, fmt.Errorf("doppel/util: map copy failed for key %v: %w", k, err)
		}
		copied[k] = copiedVal
	}
	return copied, nil
}

// cloneMapPrimitive handles shallow copying of maps with primitive values.
// Unlike slices, maps are true reference types. Iterating and assigning to a new map
// naturally creates an independent copy of the map structure.
func cloneMapPrimitive[K comparable, V any](src map[K]V) map[K]V {
	if src == nil {
		return nil
	}
	copied := make(map[K]V, len(src))
	for k, val := range src {
		copied[k] = val
	}
	return copied
}

// cloneSliceAny handles the recursive cloning of slices with 'any' elements.
func cloneSliceAny(src []any, fallback CloneAnyFallbackFunc) ([]any, error) {
	if src == nil {
		return nil, nil
	}
	copied := make([]any, len(src))
	for i, val := range src {
		copiedVal, err := CloneAny(val, fallback)
		if err != nil {
			return nil, fmt.Errorf("doppel/util: slice copy failed at index %d: %w", i, err)
		}
		copied[i] = copiedVal
	}
	return copied, nil
}

// clonePtr is a generic helper to dereference and re-pointer a primitive pointer.
func clonePtr[T any](src *T) *T {
	if src == nil {
		return nil
	}
	copied := *src
	return &copied
}

// cloneMapReflect uses reflection to deep copy a map of any defined or builtin type.
// This serves as the fallback for maps that don't match the fast-path type switch
// (e.g., map[StepMetadataKey]any where StepMetadataKey is a defined type).
func cloneMapReflect(rv reflect.Value, fallback CloneAnyFallbackFunc) (any, error) {
	if rv.IsNil() {
		return nil, nil
	}
	newMap := reflect.MakeMapWithSize(rv.Type(), rv.Len())
	iter := rv.MapRange()
	for iter.Next() {
		k := iter.Key()
		v := iter.Value()

		clonedVal, err := CloneAny(v.Interface(), fallback)
		if err != nil {
			return nil, fmt.Errorf("doppel/util: map copy failed for key %v: %w", k.Interface(), err)
		}

		clonedRV := reflect.ValueOf(clonedVal)
		if clonedVal == nil {
			clonedRV = reflect.Zero(rv.Type().Elem())
		} else if !clonedRV.Type().AssignableTo(rv.Type().Elem()) {
			if clonedRV.Type().ConvertibleTo(rv.Type().Elem()) {
				clonedRV = clonedRV.Convert(rv.Type().Elem())
			} else {
				return nil, fmt.Errorf("doppel/util: cannot assign cloned value of type %T to map value type %v", clonedVal, rv.Type().Elem())
			}
		}
		newMap.SetMapIndex(k, clonedRV)
	}
	return newMap.Interface(), nil
}

// cloneSliceReflect uses reflection to deep copy a slice of any defined or builtin type.
func cloneSliceReflect(rv reflect.Value, fallback CloneAnyFallbackFunc) (any, error) {
	if rv.IsNil() {
		return nil, nil
	}
	newSlice := reflect.MakeSlice(rv.Type(), rv.Len(), rv.Cap())
	for i := 0; i < rv.Len(); i++ {
		v := rv.Index(i)
		clonedVal, err := CloneAny(v.Interface(), fallback)
		if err != nil {
			return nil, fmt.Errorf("doppel/util: slice copy failed at index %d: %w", i, err)
		}

		clonedRV := reflect.ValueOf(clonedVal)
		if clonedVal == nil {
			clonedRV = reflect.Zero(rv.Type().Elem())
		} else if !clonedRV.Type().AssignableTo(rv.Type().Elem()) {
			if clonedRV.Type().ConvertibleTo(rv.Type().Elem()) {
				clonedRV = clonedRV.Convert(rv.Type().Elem())
			} else {
				return nil, fmt.Errorf("doppel/util: cannot assign cloned value of type %T to slice elem type %v", clonedVal, rv.Type().Elem())
			}
		}
		newSlice.Index(i).Set(clonedRV)
	}
	return newSlice.Interface(), nil
}
