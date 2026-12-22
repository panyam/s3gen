package goapi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	s3 "github.com/panyam/s3gen"
)

func linkIndex(t *testing.T) *Index {
	t.Helper()
	ix, err := Load(Config{Root: "testdata/repo", Base: "/api/"})
	if err != nil {
		t.Fatal(err)
	}
	return ix
}

func TestLinkHTMLResolvesEachShape(t *testing.T) {
	ix := linkIndex(t)
	for in, href := range map[string]string{
		"<code>Runner</code>":         "/api/root/#Runner",
		"<code>repo.Runner</code>":    "/api/root/#Runner",
		"<code>Runner.Steps</code>":   "/api/root/#Runner.Steps",
		"<code>NewRunner()</code>":    "/api/root/#NewRunner",
		"<code>sub.Thing</code>":      "/api/sub/#Thing",
		"<code>widgetkit.Part</code>": "https://pkg.go.dev/github.com/acme/widget@v1.2.3#Part",
	} {
		out, rep := ix.LinkHTML("<p>"+in+"</p>", "p.html", LinkOptions{})
		if want := `<a class="apilink" href="` + href + `">` + in + `</a>`; !strings.Contains(out, want) || rep.Linked != 1 {
			t.Errorf("%s became %s, want %s", in, out, want)
		}
	}
}

func TestLinkHTMLLeavesCodeAloneWhereALinkDoesNotFit(t *testing.T) {
	ix := linkIndex(t)
	for _, in := range []string{
		"<pre><code>Runner</code></pre>",
		`<a href="/x"><code>Runner</code></a>`,
		`<h2><code>Runner</code></h2>`,
		"<p><code>run</code></p>",
		"<p><code>Runner <b>x</b></code></p>",
		"<p><code>Unknown</code></p>",
	} {
		if out, _ := ix.LinkHTML(in, "p.html", LinkOptions{}); out != in {
			t.Errorf("%s changed to %s", in, out)
		}
	}
	once, _ := ix.LinkHTML("<p><code>Runner</code></p>", "p.html", LinkOptions{})
	if twice, rep := ix.LinkHTML(once, "p.html", LinkOptions{}); twice != once || rep.Linked != 0 {
		t.Errorf("a second pass changed the page: %s", twice)
	}
}

func TestLinkHTMLReportsStaleNames(t *testing.T) {
	ix := linkIndex(t)
	_, rep := ix.LinkHTML("<p><code>sub.Gone</code> <code>Runner.Gone</code> <code>Gone.Field</code></p>", "p.html", LinkOptions{})
	var names []string
	for _, s := range rep.Stale {
		names = append(names, s.Name)
	}
	if got := strings.Join(names, ","); got != "sub.Gone,Runner.Gone" {
		t.Fatalf("stale = %q, want sub.Gone and Runner.Gone; Gone.Field's type isn't loaded, so it's no claim about this code", got)
	}
}

func TestLinkHTMLRanksAnAmbiguousName(t *testing.T) {
	ix := linkIndex(t)
	if out, rep := ix.LinkHTML("<p><code>Config</code></p>", "p.html", LinkOptions{}); strings.Contains(out, "apilink") || rep.Ambiguous["Config"] != 1 {
		t.Fatalf("an unranked Config should stay text and be reported: %s %v", out, rep.Ambiguous)
	}
	if out, _ := ix.LinkHTML("<p><code>Config</code></p>", "p.html", LinkOptions{Prefer: []string{"example.com/repo"}}); !strings.Contains(out, `href="/api/root/#Config"`) {
		t.Fatalf("Prefer should pick the root package: %s", out)
	}
	page := `<section data-go-package="example.com/repo/sub"><p><code>Config</code></p></section>`
	if out, _ := ix.LinkHTML(page, "p.html", LinkOptions{Prefer: []string{"example.com/repo"}}); !strings.Contains(out, `href="/api/sub/#Config"`) {
		t.Fatalf("the page's own package should win over Prefer: %s", out)
	}
}

func TestAttachLinksPagesAtTheEndOfABuild(t *testing.T) {
	ix := linkIndex(t)
	root := t.TempDir()
	pages := filepath.Join(root, "pages")
	if err := os.MkdirAll(filepath.Join(pages, "guide"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pages, "guide", "index.html"), []byte("<p><code>Runner</code> <code>sub.Gone</code></p>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "content"), 0o755); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, "dist")
	site := &s3.Site{ContentRoot: filepath.Join(root, "content"), OutputDir: out, StaticFolders: []string{"/", pages}}
	rep := Attach(site, ix, LinkOptions{})
	site.Rebuild(nil)

	data, err := os.ReadFile(filepath.Join(out, "guide", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `href="/api/root/#Runner"`) {
		t.Fatalf("the built page was not linked: %s", data)
	}
	if rep.Linked != 1 || len(rep.Stale) != 1 || rep.Stale[0].Page != "guide/index.html" {
		t.Fatalf("report = %+v, want 1 link and sub.Gone stale on guide/index.html", *rep)
	}
}

func TestLinkHTMLTrustsAMissingMemberOnlyWhenEveryPackageIsLoaded(t *testing.T) {
	ix, err := Load(Config{Root: "testdata/repo", Dirs: []string{"."}, Base: "/api/"})
	if err != nil {
		t.Fatal(err)
	}
	_, rep := ix.LinkHTML("<p><code>Runner.Gone</code> <code>repo.Gone</code></p>", "p.html", LinkOptions{})
	if len(rep.Stale) != 1 || rep.Stale[0].Name != "repo.Gone" {
		t.Fatalf("stale = %+v; with a list of Dirs, Runner.Gone may name an undocumented package's Runner, but repo.Gone is a claim about a loaded package", rep.Stale)
	}
}
