package parser

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWarnIfMissing_OnlyNeighboursOfTheModule_OncePerPath(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module github.com/casdoor/casdoor\n\ngo 1.25\n\n"+
		"require github.com/casdoor/xorm-adapter/v3 v3.1.0 // indirect\n\nrequire (\n\tgithub.com/casdoor/other2 v1.0.0\n)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := NewTypeResolver("github.com/casdoor/casdoor", root)

	old := os.Stderr
	rd, wr, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = wr
	for _, p := range []string{
		"github.com/xorm-io/xorm",                 // another owner: ordinary third-party package
		"github.com/go-ldap/ldap/v3",              // same
		"golang.org/x/tools",                      // same
		"github.com/casdoor/xorm-adapter/v3",      // same owner but required by go.mod: a dependency
		"github.com/casdoor/xorm-adapter/v3/util", // under a required module
		"github.com/casdoor/other2/sub",           // required in a require block
		"github.com/casdoor/other",                // same owner, other module: worth a warning
		"github.com/casdoor/other",                // reported once
		"github.com/casdoor/other/nested",         // another path
	} {
		r.WarnIfMissing(p)
	}
	_ = wr.Close()
	os.Stderr = old
	out, _ := io.ReadAll(rd)

	got := strings.Count(string(out), "looks internal")
	if got != 2 {
		t.Errorf("want 2 warnings (casdoor/other once, casdoor/other/nested), got %d:\n%s", got, out)
	}
	if strings.Contains(string(out), "xorm") || strings.Contains(string(out), "go-ldap") {
		t.Errorf("a third-party package of another owner was reported:\n%s", out)
	}
}
