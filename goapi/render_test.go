package goapi

import (
	"strings"
	"testing"
)

func render(t *testing.T, layout Layout, base, path string, opt RenderOptions) string {
	t.Helper()
	ix, err := Load(Config{Root: "testdata/repo", Base: base, Layout: layout})
	if err != nil {
		t.Fatal(err)
	}
	out, err := ix.HTML(path, opt)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestHTMLPagePerPackageAnchors(t *testing.T) {
	out := render(t, PagePerPackage, "/api/", "example.com/repo", RenderOptions{})
	for _, id := range []string{"Runner", "Runner.Run", "Runner.Steps", "Stepper.Step", "NewRunner", "ErrDone"} {
		if n := strings.Count(out, `id="`+id+`"`); n != 1 {
			t.Errorf(`id="%s" appears %d times, want 1`, id, n)
		}
	}
	if strings.Contains(out, "\n") {
		t.Error("the HTML should be one line, so markdown keeps it in one block")
	}
}

func TestHTMLShowsEveryBuildVariantUnderOneAnchor(t *testing.T) {
	out := render(t, PagePerPackage, "/api/", "example.com/repo", RenderOptions{})
	if n := strings.Count(out, `id="DefaultPaths"`); n != 1 {
		t.Fatalf(`id="DefaultPaths" appears %d times, want 1`, n)
	}
	for _, want := range []string{"~/Library/Caches", "~/.cache", "build: darwin", "build: !darwin", "build: js &amp;&amp; wasm"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestHTMLSinglePageAnchorsAndGuides(t *testing.T) {
	out := render(t, SinglePage, "/site/reference/api/", "example.com/repo",
		RenderOptions{Guides: map[string]string{"repo.NewRunner": "/site/guide/#runners"}})
	for _, want := range []string{`<h2 id="repo">repo</h2>`, `id="repo-Runner"`, `id="repo-Runner-Run"`, `id="repo-Runner-Steps"`,
		`<p class="apiref-guide">Guide: <a href="/site/guide/#runners">`} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestHTMLLinksNamesInDocComments(t *testing.T) {
	out := render(t, PagePerPackage, "/api/", "example.com/repo", RenderOptions{})
	for _, want := range []string{`<a href="/api/root/#Runner.Steps">Runner.Steps</a>`, `<a href="/api/root/#ErrDone">ErrDone</a>`,
		`<a href="/api/root/#Stepper">Stepper</a>`} {
		if !strings.Contains(out, want) {
			t.Errorf("Run's doc is missing the link %s", want)
		}
	}
	if strings.Contains(out, `#Runner.Run">Run</a>`) {
		t.Error("a doc comment should not link the symbol it documents")
	}

	sub := render(t, PagePerPackage, "/api/", "example.com/repo/sub", RenderOptions{})
	if !strings.Contains(sub, `<a href="/api/root/#Runner">repo.Runner</a>`) {
		t.Error("sub's doc should link repo.Runner to the root package's page")
	}
	if strings.Contains(sub, `widgetkit.Part</a>`) {
		t.Error("a name in a package outside the index should stay text")
	}
}

func TestHTMLRejectsAnUnloadedPackage(t *testing.T) {
	ix, _ := Load(Config{Root: "testdata/repo"})
	if _, err := ix.HTML("example.com/nope", RenderOptions{}); err == nil {
		t.Fatal("HTML accepted a package Load never read")
	}
}
