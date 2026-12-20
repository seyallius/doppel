package clonetest

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

// recorder captures failures instead of failing the real test.
type recorder struct {
	testing.TB
	msgs []string
}

func (r *recorder) Helper() {}
func (r *recorder) Errorf(format string, a ...any) {
	r.msgs = append(r.msgs, fmt.Sprintf(format, a...))
}
func (r *recorder) Fatalf(format string, a ...any) { r.Errorf(format, a...); panic("fatal") }
func (r *recorder) Fatal(a ...any)                 { r.Errorf("%s", fmt.Sprint(a...)); panic("fatal") }

type Node struct {
	Name     string
	Next     *Node           // self-reference: fill must terminate
	Children []Node          // self-reference through a slice
	Tree     map[string]Node // and through a map
	Meta     any             // interface: gets a map[string]any
	Err      error           // interface: gets an error
	Keys     map[any]int     // interface key that the first candidate cannot hash
	At       time.Time       // struct with unexported fields: gets fixedTime
	Fn       func()          // no value is built; must not be required
	Skipped  string          `doppel:"-"`
	Ch       chan int
	Arr      [2]uint8
	Ptr      *float64
	Inner    struct{ A bool } // anonymous struct
	secret   string
}

// cloneDropping returns a Clone func that copies everything except the named field.
func cloneDropping(field string) func(*Node) (*Node, error) {
	return func(n *Node) (*Node, error) {
		c := *n
		c.Skipped = ""
		if field != "" {
			f := reflect.ValueOf(&c).Elem().FieldByName(field)
			f.Set(reflect.Zero(f.Type()))
		}
		return &c, nil
	}
}

func TestCopiesEveryField(t *testing.T) {
	r := &recorder{TB: t}
	CopiesEveryField(r, cloneDropping(""), "doppel", "regen")
	if len(r.msgs) != 0 {
		t.Fatalf("complete clone reported: %v", r.msgs)
	}

	for _, field := range []string{"Name", "Next", "Children", "Tree", "Meta", "Err", "Keys", "At", "Ch", "Arr", "Ptr", "Inner"} {
		r := &recorder{TB: t}
		CopiesEveryField(r, cloneDropping(field), "doppel", "go generate ./x")
		if len(r.msgs) != 1 || !strings.Contains(r.msgs[0], "did not copy "+field+":") || !strings.Contains(r.msgs[0], "go generate ./x") {
			t.Errorf("dropping %s: got %v", field, r.msgs)
		}
	}
}

func TestFieldsUpToDate(t *testing.T) {
	type S struct {
		A string
		B int `doppel:"shallow"`
		c bool
	}
	str, num := reflect.TypeFor[string](), reflect.TypeFor[int]()

	cases := []struct {
		name string
		want []Field
		msgs []string // substrings of the single failure; nil = passes
	}{
		{"same", []Field{{Name: "A", Type: str}, {Name: "B", Type: num, Tag: "shallow"}}, nil},
		{"added", []Field{{Name: "A", Type: str}}, []string{"added:   B int"}},
		{"removed", []Field{{Name: "A", Type: str}, {Name: "B", Type: num, Tag: "shallow"}, {Name: "Z", Type: str}}, []string{"removed: Z string"}},
		{"retyped", []Field{{Name: "A", Type: num}, {Name: "B", Type: num, Tag: "shallow"}}, []string{"changed: A int -> string"}},
		{"retagged", []Field{{Name: "A", Type: str}, {Name: "B", Type: num}}, []string{`changed: B tag doppel:"" -> doppel:"shallow"`}},
		{"reordered", []Field{{Name: "B", Type: num, Tag: "shallow"}, {Name: "A", Type: str}}, []string{"reordered: was B, A, now A, B"}},
	}
	for _, tc := range cases {
		r := &recorder{TB: t}
		FieldsUpToDate[S](r, "doppel", "doppelgen --type=S", tc.want)
		if tc.msgs == nil {
			if len(r.msgs) != 0 {
				t.Errorf("%s: unexpected failure %v", tc.name, r.msgs)
			}
			continue
		}
		if len(r.msgs) != 1 {
			t.Fatalf("%s: got %d failures %v", tc.name, len(r.msgs), r.msgs)
		}
		for _, m := range append(tc.msgs, "doppelgen --type=S") {
			if !strings.Contains(r.msgs[0], m) {
				t.Errorf("%s: failure %q lacks %q", tc.name, r.msgs[0], m)
			}
		}
	}
}

type cloneTagged struct {
	Name string
	Meta map[string]string `doppel:"clone"`
}

// A clone-tagged field is copied by the user's own function: the check leaves it zero and does
// not report it, even when Clone() does not copy it.
func TestCopiesEveryField_CloneTaggedFieldIsExempt(t *testing.T) {
	var seen map[string]string
	clone := func(x *cloneTagged) (*cloneTagged, error) {
		seen = x.Meta
		return &cloneTagged{Name: x.Name}, nil // Meta dropped on purpose
	}
	rec := &recorder{}
	CopiesEveryField(rec, clone, "doppel", "regen")
	if len(rec.msgs) > 0 {
		t.Errorf("a clone-tagged field was reported: %v", rec.msgs)
	}
	if seen != nil {
		t.Errorf("the user's function received a made-up value for a clone-tagged field: %v", seen)
	}
}
