// Package clonetest holds the checks behind the tests doppelgen generates next to each
// Clone(). They catch a stale clone: a struct that changed after its Clone() was generated,
// or a Clone() that leaves a field behind.
//
// It uses reflection, but only from tests; generated Clone() methods never import it.
package clonetest

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seyallius/doppel/core"
)

// Field is a struct field as doppelgen saw it when it generated Clone().
type Field struct {
	Name string
	Type reflect.Type
	Tag  string // value of the doppel struct tag (the --tag key); "" when untagged
}

// FieldsUpToDate fails t when the exported fields of T (the ones doppelgen clones) differ
// from want, the list recorded when Clone() was generated: a field added, removed, retyped,
// retagged or moved. The failure lists the differences and the command regen that
// regenerates Clone().
func FieldsUpToDate[T any](t testing.TB, tagKey, regen string, want []Field) {
	t.Helper()

	typ := reflect.TypeFor[T]()
	got := exportedFields(typ, tagKey)

	gotByName := make(map[string]Field, len(got))
	for _, f := range got {
		gotByName[f.Name] = f
	}
	wantByName := make(map[string]Field, len(want))
	for _, f := range want {
		wantByName[f.Name] = f
	}

	var diffs []string
	for _, g := range got {
		w, ok := wantByName[g.Name]
		switch {
		case !ok:
			diffs = append(diffs, fmt.Sprintf("added:   %s %s", g.Name, g.Type))
		case w.Type != g.Type:
			diffs = append(diffs, fmt.Sprintf("changed: %s %s -> %s", g.Name, w.Type, g.Type))
		case core.ParseTagValue(w.Tag) != core.ParseTagValue(g.Tag):
			diffs = append(diffs, fmt.Sprintf("changed: %s tag %s:%q -> %s:%q", g.Name, tagKey, w.Tag, tagKey, g.Tag))
		}
	}
	for _, w := range want {
		if _, ok := gotByName[w.Name]; !ok {
			diffs = append(diffs, fmt.Sprintf("removed: %s %s", w.Name, w.Type))
		}
	}
	// Same names, types and tags: only the order can still differ.
	if len(diffs) == 0 {
		for i := range got {
			if got[i].Name != want[i].Name {
				diffs = append(diffs, fmt.Sprintf("reordered: was %s, now %s", names(want), names(got)))
				break
			}
		}
	}
	if len(diffs) == 0 {
		return
	}

	t.Errorf("%s changed after its Clone() was generated, so Clone() is stale:\n\t%s\nregenerate with:\n\t%s",
		typ.Name(), strings.Join(diffs, "\n\t"), regen)
}

// CopiesEveryField builds a T whose exported fields are all non-zero, clones it with clone,
// and fails t for every field that is zero in the clone. Fields tagged skip ("-"), empty or clone
// are left out, since Clone() does not copy them by design; shallow fields count as copied.
// Fields no non-zero value could be built for (a func, an interface nothing here satisfies)
// are not checked.
func CopiesEveryField[T any](t testing.TB, clone func(*T) (*T, error), tagKey, regen string) {
	t.Helper()

	original := new(T)
	ov := reflect.ValueOf(original).Elem()
	fill(ov, map[reflect.Type]bool{})
	// A clone-tagged field is copied by the user's own function, which nothing here can
	// assume accepts a made-up value: it stays zero, and is not checked.
	for i := range ov.NumField() {
		if f := ov.Type().Field(i); f.IsExported() && core.ParseTagValue(f.Tag.Get(tagKey)) == core.TagClone {
			ov.Field(i).SetZero()
		}
	}

	cloned, err := clone(original)
	if err != nil {
		t.Fatalf("Clone() returned error: %v", err)
	}
	if cloned == nil {
		t.Fatal("Clone() returned nil for a non-nil value")
	}
	cv := reflect.ValueOf(cloned).Elem()

	var missed []string
	for i := range ov.NumField() {
		f := ov.Type().Field(i)
		if !f.IsExported() {
			continue // doppelgen never copies unexported fields
		}
		switch core.ParseTagValue(f.Tag.Get(tagKey)) {
		case core.TagSkip, core.TagEmpty:
			continue
		}
		if ov.Field(i).IsZero() || !cv.Field(i).IsZero() {
			continue
		}
		missed = append(missed, f.Name)
	}
	if len(missed) == 0 {
		return
	}

	t.Errorf("Clone() of %s did not copy %s: set in the original, zero in the clone.\n"+
		"If the struct changed, regenerate with:\n\t%s",
		ov.Type().Name(), strings.Join(missed, ", "), regen)
}

// -------------------------------------------- Internal Helpers --------------------------------------------

var timeType = reflect.TypeFor[time.Time]()

// fixedTime is the non-zero time given to time.Time fields; fixed so failures reproduce.
var fixedTime = time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC)

// exportedFields returns the exported fields declared directly on struct type typ, in order.
func exportedFields(typ reflect.Type, tagKey string) []Field {
	var fields []Field
	for i := range typ.NumField() {
		f := typ.Field(i)
		if f.IsExported() {
			fields = append(fields, Field{Name: f.Name, Type: f.Type, Tag: f.Tag.Get(tagKey)})
		}
	}
	return fields
}

func names(fields []Field) string {
	s := make([]string, len(fields))
	for i, f := range fields {
		s[i] = f.Name
	}
	return strings.Join(s, ", ")
}

// fill sets v to a non-zero value where it can: "doppel" for strings, 1 for numbers, true
// for bools, one filled element for slices and maps, a filled new value for pointers,
// fixedTime for time.Time, and every settable field for structs. inProgress holds the types
// being filled further up the stack, so a self-referencing type stops instead of recursing
// forever.
func fill(v reflect.Value, inProgress map[reflect.Type]bool) {
	t := v.Type()
	if !v.CanSet() || inProgress[t] {
		return
	}
	inProgress[t] = true
	defer delete(inProgress, t)

	switch t.Kind() {
	case reflect.String:
		v.SetString("doppel")
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v.SetInt(1)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		v.SetUint(1)
	case reflect.Float32, reflect.Float64:
		v.SetFloat(1)
	case reflect.Complex64, reflect.Complex128:
		v.SetComplex(1)
	case reflect.Pointer:
		p := reflect.New(t.Elem())
		fill(p.Elem(), inProgress)
		v.Set(p)
	case reflect.Slice:
		s := reflect.MakeSlice(t, 1, 1)
		fill(s.Index(0), inProgress)
		v.Set(s)
	case reflect.Array:
		for i := range v.Len() {
			fill(v.Index(i), inProgress)
		}
	case reflect.Map:
		m := reflect.MakeMap(t)
		k, e := reflect.New(t.Key()).Elem(), reflect.New(t.Elem()).Elem()
		fill(k, inProgress)
		fill(e, inProgress)
		if k.Comparable() { // an interface key may have been given an unhashable value
			m.SetMapIndex(k, e)
		}
		v.Set(m)
	case reflect.Chan:
		if t.ChanDir() == reflect.BothDir {
			v.Set(reflect.MakeChan(t, 0))
		}
	case reflect.Interface:
		// map[string]any first: it is what the other generated tests put in interface fields.
		for _, c := range []any{map[string]any{"k": "v"}, errors.New("doppel"), "doppel"} {
			if cv := reflect.ValueOf(c); cv.Type().AssignableTo(t) {
				v.Set(cv)
				return
			}
		}
	case reflect.Struct:
		if t.ConvertibleTo(timeType) { // time.Time and types defined on it; their fields are unexported
			v.Set(reflect.ValueOf(fixedTime).Convert(t))
			return
		}
		for i := range v.NumField() {
			fill(v.Field(i), inProgress)
		}
	}
}

// Ptr returns a pointer to a copy of v. Generated tests use it for pointer-to-primitive
// fields; it lives here so that several generated test files in one package can share it.
func Ptr[T any](v T) *T { return &v }
