package views

import (
	"strings"
	"testing"
)

func TestCompileEmbedded(t *testing.T) {
	sources, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	jobs, err := Compile("jobs", sources["jobs"])
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`globalThis.__harness["@harness/view"]`, `globalThis.__harness["react/jsx-runtime"]`, "export {"} {
		if !strings.Contains(jobs, want) {
			t.Errorf("jobs view lacks %s", want)
		}
	}
}

func TestCompileRefusesOtherImports(t *testing.T) {
	if _, err := Compile("fetching", `import x from "node:fs"; export default () => x;`); err == nil {
		t.Fatal("compiled a view that imports node:fs")
	}
}
