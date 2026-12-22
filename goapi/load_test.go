package goapi

import (
	"go/doc"
	"reflect"
	"sort"
	"testing"
)

func loadFixture(t *testing.T) *Index {
	t.Helper()
	ix, err := Load(Config{Root: "testdata/repo"})
	if err != nil {
		t.Fatal(err)
	}
	return ix
}

func TestLoadWalksLibraryPackages(t *testing.T) {
	ix := loadFixture(t)
	var paths []string
	for _, p := range ix.Packages {
		paths = append(paths, p.Path)
	}
	if want := []string{"example.com/repo", "example.com/repo/sub"}; !reflect.DeepEqual(paths, want) {
		t.Fatalf("packages = %v, want %v (cmd/tool is main, internal/x is skipped)", paths, want)
	}
	if got := ix.Imports["widgetkit"]; got != "github.com/acme/widget" {
		t.Fatalf(`Imports["widgetkit"] = %q; go list names github.com/acme/widget's package widgetkit`, got)
	}
	if got, ok := ix.Imports["widget"]; ok {
		t.Fatalf(`Imports["widget"] = %q; the path's last element is not the package's name`, got)
	}
	if got := ix.Imports["errors"]; got != "errors" {
		t.Fatalf(`Imports["errors"] = %q, want the standard library's errors`, got)
	}
	if got, ok := ix.Imports["http"]; ok {
		t.Fatalf(`Imports["http"] = %q; net/http and github.com/acme/transport/http share the name, so it should be left out`, got)
	}
}

func TestLoadKeepsEveryBuildVariant(t *testing.T) {
	p := loadFixture(t).Package("example.com/repo")
	var labels []string
	for _, v := range p.Doc.Vars {
		if v.Names[0] == "DefaultPaths" {
			labels = append(labels, p.Constraint(v.Decl.Pos()))
		}
	}
	sort.Strings(labels)
	if want := []string{"!darwin", "darwin"}; !reflect.DeepEqual(labels, want) {
		t.Fatalf("DefaultPaths declarations labelled %q, want %q", labels, want)
	}
	if got := p.Constraint(funcNamed(p.Doc, "Fetch").Decl.Pos()); got != "js && wasm" {
		t.Fatalf("Fetch's label = %q, want the js && wasm its file name implies", got)
	}
	if got := p.Constraint(funcNamed(p.Doc, "NewRunner").Decl.Pos()); got != "" {
		t.Fatalf("NewRunner's label = %q, want none", got)
	}
}

func TestLoadListsSymbolsAndMembers(t *testing.T) {
	p := loadFixture(t).Package("example.com/repo")
	for _, s := range []string{"Runner", "Runner.Steps", "Runner.Run", "Stepper.Step", "NewRunner", "DefaultPaths", "ErrDone"} {
		if !p.Has(s) {
			t.Errorf("missing symbol %s", s)
		}
	}
	if p.Has("Runner.hidden") {
		t.Error("an unexported field should not be a symbol")
	}
}

func TestLoadRejectsAListedMainPackage(t *testing.T) {
	if _, err := Load(Config{Root: "testdata/repo", Dirs: []string{"cmd/tool"}}); err == nil {
		t.Fatal("Load accepted a main package in Dirs")
	}
}

func funcNamed(p *doc.Package, name string) *doc.Func {
	for _, f := range p.Funcs {
		if f.Name == name {
			return f
		}
	}
	for _, t := range p.Types {
		for _, f := range t.Funcs {
			if f.Name == name {
				return f
			}
		}
	}
	return nil
}

func TestImportURLPinsTheBuildVersion(t *testing.T) {
	ix := loadFixture(t)
	for _, c := range []struct{ name, sym, want string }{
		{"widgetkit", "Part", "https://pkg.go.dev/github.com/acme/widget@v1.2.3#Part"},
		{"errors", "New", "https://pkg.go.dev/errors@go1.27.5#New"},
	} {
		if got, ok := ix.ImportURL(c.name, c.sym); !ok || got != c.want {
			t.Errorf("ImportURL(%s, %s) = %q, want %q", c.name, c.sym, got, c.want)
		}
	}
}

func TestLoadGuessesImportNamesWhenGoListCannotRun(t *testing.T) {
	t.Setenv("PATH", "")
	ix := loadFixture(t)
	if got := ix.Imports["widget"]; got != "github.com/acme/widget" {
		t.Fatalf(`Imports["widget"] = %q; without go on PATH, Load should guess the name from the path`, got)
	}
}
