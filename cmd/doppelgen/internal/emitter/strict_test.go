package emitter_test

import (
	"strings"
	"testing"

	"github.com/seyallius/doppel/cmd/doppelgen/internal/emitter"
	"github.com/seyallius/doppel/cmd/doppelgen/internal/types"
	"github.com/seyallius/doppel/core"
)

func strictInfo(strict bool) *types.StructInfo {
	return &types.StructInfo{
		Name: "App", Package: "app", File: "app.go", Strict: strict, Regen: "go generate ./...",
		Imports: []types.ImportSpec{{Path: "time"}, {Path: "example.com/m/pipeline/types", Alias: "pt"}},
		Fields: []types.FieldInfo{
			{Name: "Name", Type: "string", Directive: core.TagDirective{Deep: true}, TypeCategory: types.CatPrimitive},
		},
		GuardFields: []types.GuardField{
			{Type: "Base", Embedded: true},
			{Name: "Name", Type: "string"},
			{Name: "secret", Type: "pt.Status"},
			{Name: "When", Type: "time.Time"},
		},
	}
}

func TestGenerate_StrictGuard(t *testing.T) {
	t.Parallel()

	code, err := emitter.Generate(strictInfo(true))
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	for _, want := range []string{
		"var _ = struct {", "\tBase\n", "\tName   string", "\tsecret pt.Status", "\tWhen   time.Time",
		"}(App{})", "//\tgo generate ./...",
		`pt "example.com/m/pipeline/types"`, // alias kept so the guard's field types resolve
	} {
		if !strings.Contains(code, want) {
			t.Errorf("guard lacks %q:\n%s", want, code)
		}
	}
	// Field order matters to the conversion, so it must follow the declaration.
	if strings.Index(code, "\tBase\n") > strings.Index(code, "\tName ") || strings.Index(code, "\tName ") > strings.Index(code, "\tWhen ") {
		t.Errorf("guard fields out of declaration order:\n%s", code)
	}
}

func TestGenerate_NoGuardUnlessStrict(t *testing.T) {
	t.Parallel()

	code, err := emitter.Generate(strictInfo(false))
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if strings.Contains(code, "var _ = struct") || strings.Contains(code, "Compile-time guard") {
		t.Errorf("a non-strict type got the guard:\n%s", code)
	}
}
