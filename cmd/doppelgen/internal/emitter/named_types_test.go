package emitter_test

import (
	"strings"
	"testing"

	"github.com/seyallius/doppel/cmd/doppelgen/internal/emitter"
	"github.com/seyallius/doppel/cmd/doppelgen/internal/types"
	"github.com/seyallius/doppel/core"
)

// TestGenerateTest_NamedNonStructFields checks that test values for named non-struct and
// unresolved types are never composite literals that cannot compile (any{}, pkg.Status{}).
func TestGenerateTest_NamedNonStructFields(t *testing.T) {
	t.Parallel()

	shallow := core.TagDirective{Shallow: true}
	info := &types.StructInfo{
		Name:    "Org",
		Package: "object",
		File:    "org.go",
		Fields: []types.FieldInfo{
			{Name: "Value", Type: "any", TypeExpr: "any", Tag: "shallow", Directive: shallow, TypeCategory: types.CatInterface},
			{Name: "Usage", Type: "pt.Usage", TypeExpr: "pt.Usage", Tag: "shallow", Directive: shallow, TypeCategory: types.CatPrimitive, UnderlyingType: "string"},
			{Name: "Ext", Type: "ext.Status", TypeExpr: "ext.Status", Tag: "shallow", Directive: shallow, TypeCategory: types.CatThirdPartyStruct, IsThirdParty: true},
			{Name: "Unknown", Type: "pt.Thing", TypeExpr: "pt.Thing", Tag: "shallow", Directive: shallow, TypeCategory: types.CatStruct},
			{Name: "Shape", Type: "pt.Shape", TypeExpr: "pt.Shape", Tag: "shallow", Directive: shallow, TypeCategory: types.CatInterface, UnderlyingType: "interface{Area() float64}"},
		},
	}

	code, err := emitter.GenerateTest(info, "doppel", "go generate ./object")
	if err != nil {
		t.Fatalf("GenerateTest: %v", err)
	}
	for _, bad := range []string{"any{}", "pt.Usage{}", "ext.Status{}", "pt.Thing{}", "pt.Shape{}"} {
		if strings.Contains(code, bad) {
			t.Errorf("generated test contains %s, which does not compile for a non-struct type:\n%s", bad, code)
		}
	}
	for _, want := range []string{
		`Usage:   "test"`,
		`Value:   map[string]any{"k": "v"}`,
		"Ext:     *new(ext.Status)",
		"Unknown: *new(pt.Thing)",
		"Shape:   nil",
		"// Shape (pt.Shape) is not checked: no value is known to implement its methods, so it stays nil.",
	} {
		if !strings.Contains(code, want) {
			t.Errorf("generated test lacks %q:\n%s", want, code)
		}
	}
}
