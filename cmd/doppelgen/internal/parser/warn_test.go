package parser

import (
	"io"
	"os"
	"strings"
	"testing"
)

func TestWarnIfMissing_OnlyNeighboursOfTheModule_OncePerPath(t *testing.T) {
	r := NewTypeResolver("github.com/casdoor/casdoor", t.TempDir())

	old := os.Stderr
	rd, wr, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = wr
	for _, p := range []string{
		"github.com/xorm-io/xorm",         // another owner: ordinary third-party package
		"github.com/go-ldap/ldap/v3",      // same
		"golang.org/x/tools",              // same
		"github.com/casdoor/other",        // same owner, other module: worth a warning
		"github.com/casdoor/other",        // reported once
		"github.com/casdoor/other/nested", // another path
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
