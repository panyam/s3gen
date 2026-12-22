package goapi

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/doc"
	"go/doc/comment"
	"go/printer"
	"html"
	"regexp"
	"strings"
)

// PageURL returns the URL of the page or section that documents p.
func (ix *Index) PageURL(p *Package) string {
	if ix.layout == SinglePage {
		return ix.base + "#" + p.Name
	}
	slug := strings.ReplaceAll(p.Dir, "/", "-")
	if slug == "" {
		slug = "root"
	}
	return ix.base + slug + "/"
}

// Anchor returns the HTML id of sym, written as Name or Type.Member, on p's page.
func (ix *Index) Anchor(p *Package, sym string) string {
	if ix.layout == SinglePage {
		return p.Name + "-" + strings.ReplaceAll(sym, ".", "-")
	}
	return sym
}

// URL returns the link to sym in p.
func (ix *Index) URL(p *Package, sym string) string {
	page := ix.PageURL(p)
	if i := strings.IndexByte(page, '#'); i >= 0 {
		page = page[:i]
	}
	return page + "#" + ix.Anchor(p, sym)
}

// RenderOptions adjusts HTML.
type RenderOptions struct {
	// Guides links a symbol to the guide page that teaches it. The key is the package name and
	// the symbol, such as "goapplib.LoadAll"; the value is the guide's URL.
	Guides map[string]string
}

// HTML renders the exported API of the package with that import path: its doc, then its
// constants and variables, functions and types, each with its declaration, its doc comment and
// its build label. Every symbol gets the anchor Anchor gives it. Names in doc comments link to
// their symbols (see docLinker). The result is one line of raw HTML, so a markdown page can
// hold it without a blank line ending the block.
func (ix *Index) HTML(path string, opt RenderOptions) (string, error) {
	p := ix.byPath[path]
	if p == nil {
		return "", fmt.Errorf("goapi: package %s is not loaded", path)
	}
	// SinglePage nests the package under its own h2; a page per package needs no such heading.
	top, item, member := "h2", "h3", "h4"
	if ix.layout == PagePerPackage {
		item, member = "h2", "h3"
	}

	var b strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	lk := newDocLinker(ix, p)
	pr := &comment.Printer{
		HeadingLevel: map[string]int{"h2": 3, "h3": 4}[item],
		DocLinkURL:   lk.url,
	}
	parse := p.Doc.Parser()
	docHTML := func(text, self string) string {
		if strings.TrimSpace(text) == "" {
			return ""
		}
		d := parse.Parse(text)
		lk.link(d, self)
		return string(pr.HTML(d))
	}
	decl := func(n ast.Node) string {
		var buf bytes.Buffer
		cfg := printer.Config{Mode: printer.UseSpaces | printer.TabIndent, Tabwidth: 4}
		_ = cfg.Fprint(&buf, p.fset, n)
		return `<pre><code class="language-go">` + html.EscapeString(buf.String()) + `</code></pre>`
	}
	tag := func(n ast.Node) string {
		if c := p.Constraint(n.Pos()); c != "" {
			return ` <span class="apiref-tag">build: ` + html.EscapeString(c) + `</span>`
		}
		return ""
	}
	guide := func(sym string) string {
		if g, ok := opt.Guides[p.Name+"."+sym]; ok {
			return `<p class="apiref-guide">Guide: <a href="` + html.EscapeString(g) + `">` + html.EscapeString(g) + `</a></p>`
		}
		return ""
	}
	used := map[string]bool{}
	id := func(sym string) string {
		if used[sym] {
			return "" // a second build variant of a symbol shares the first one's anchor
		}
		used[sym] = true
		return ` id="` + html.EscapeString(ix.Anchor(p, sym)) + `"`
	}
	span := func(sym string) {
		if a := id(sym); a != "" {
			w(`<span%s></span>`, a)
		}
	}
	value := func(v *doc.Value) {
		for _, n := range v.Names {
			if ast.IsExported(n) {
				span(n)
			}
		}
		if t := tag(v.Decl); t != "" {
			w(`<p>%s</p>`, strings.TrimSpace(t))
		}
		w(`%s%s`, decl(v.Decl), docHTML(v.Doc, v.Names[0]))
	}
	fn := func(f *doc.Func, sym, level string) {
		w(`<%s%s><code>%s</code>%s</%s>`, level, id(sym), html.EscapeString(sym), tag(f.Decl), level)
		w(`%s%s%s`, decl(f.Decl), docHTML(f.Doc, sym), guide(sym))
	}

	w(`<section class="apiref" data-go-package="%s">`, html.EscapeString(p.Path))
	if ix.layout == SinglePage {
		w(`<%s id="%s">%s</%s>`, top, html.EscapeString(p.Name), html.EscapeString(p.Name), top)
	}
	w(`<p><code>import "%s"</code></p>%s`, html.EscapeString(p.Path), docHTML(p.Doc.Doc, ""))
	if len(p.Doc.Consts)+len(p.Doc.Vars) > 0 {
		w(`<%s id="%s">Constants and variables</%s>`, item, html.EscapeString(ix.Anchor(p, "values")), item)
		for _, v := range p.Doc.Consts {
			value(v)
		}
		for _, v := range p.Doc.Vars {
			value(v)
		}
	}
	for _, f := range p.Doc.Funcs {
		fn(f, f.Name, item)
	}
	for _, t := range p.Doc.Types {
		w(`<%s%s><code>%s</code>%s</%s>`, item, id(t.Name), html.EscapeString(t.Name), tag(t.Decl), item)
		for _, m := range members(t) {
			span(t.Name + "." + m)
		}
		w(`%s%s%s`, decl(t.Decl), docHTML(t.Doc, t.Name), guide(t.Name))
		for _, v := range t.Consts {
			value(v)
		}
		for _, v := range t.Vars {
			value(v)
		}
		for _, f := range t.Funcs {
			fn(f, f.Name, member)
		}
		for _, m := range t.Methods {
			fn(m, t.Name+"."+m.Name, member)
		}
	}
	w(`</section>`)
	return oneBlock(b.String()), nil
}

var preBlock = regexp.MustCompile(`(?s)<pre>.*?</pre>`)

// oneBlock makes html one raw-HTML block of markdown. Markdown ends such a block at a blank line, so
// newlines inside <pre> become &#10;, and the rest become spaces.
func oneBlock(s string) string {
	s = preBlock.ReplaceAllStringFunc(s, func(pre string) string { return strings.ReplaceAll(pre, "\n", "&#10;") })
	return strings.ReplaceAll(s, "\n", " ")
}

// docLinker turns symbol names in doc comment text into links. Doc comments often name symbols
// as bare words rather than [Name] doc links, so it matches three shapes:
//
//	Type.Member   a method or field of a type in this package
//	pkg.Name      a symbol of a loaded package whose name no other loaded package has
//	Name          a symbol of this package that is CamelCase, or a type of five letters or more,
//	              so plain English words such as Run or Close don't become links
//
// It links the first match of each name in a comment, and never the symbol the comment
// documents.
type docLinker struct {
	ix    *Index
	p     *Package
	types map[string]bool
	pkgs  map[string]*Package // package name -> package, unique names only
}

var docWord = regexp.MustCompile(`\b(?:([a-z][a-z0-9]*)\.)?([A-Z][A-Za-z0-9_]*)(?:\.([A-Z][A-Za-z0-9_]*))?\b`)

func newDocLinker(ix *Index, p *Package) *docLinker {
	lk := &docLinker{ix: ix, p: p, types: map[string]bool{}, pkgs: map[string]*Package{}}
	for _, t := range p.Doc.Types {
		lk.types[t.Name] = true
	}
	count := map[string]int{}
	for _, k := range ix.Packages {
		count[k.Name]++
	}
	for _, k := range ix.Packages {
		if count[k.Name] == 1 && k != p {
			lk.pkgs[k.Name] = k
		}
	}
	return lk
}

// url resolves a doc link, written as [Name] or made by link, to its anchor. A link to a
// package the index doesn't hold goes to pkg.go.dev.
func (lk *docLinker) url(l *comment.DocLink) string {
	sym := l.Name
	if l.Recv != "" {
		sym = l.Recv + "." + l.Name
	}
	target := lk.p
	if l.ImportPath != "" && l.ImportPath != lk.p.Path {
		target = lk.ix.byPath[l.ImportPath]
		if target == nil {
			return "https://pkg.go.dev/" + l.ImportPath + "#" + sym
		}
	}
	return lk.ix.URL(target, sym)
}

func (lk *docLinker) link(d *comment.Doc, self string) {
	seen := map[string]bool{self: true}
	if i := strings.LastIndex(self, "."); i >= 0 {
		seen[self[i+1:]] = true
	}
	var walk func([]comment.Block)
	walk = func(blocks []comment.Block) {
		for _, blk := range blocks {
			switch x := blk.(type) {
			case *comment.Paragraph:
				x.Text = lk.rewrite(x.Text, seen)
			case *comment.List:
				for _, it := range x.Items {
					walk(it.Content)
				}
			}
		}
	}
	walk(d.Content)
}

func (lk *docLinker) rewrite(in []comment.Text, seen map[string]bool) []comment.Text {
	var out []comment.Text
	for _, t := range in {
		plain, ok := t.(comment.Plain)
		if !ok {
			out = append(out, t)
			continue
		}
		str, last := string(plain), 0
		for _, m := range docWord.FindAllStringSubmatchIndex(str, -1) {
			word := str[m[0]:m[1]]
			dl := lk.resolve(str, m)
			if dl == nil || seen[word] {
				continue
			}
			seen[word] = true
			if m[0] > last {
				out = append(out, comment.Plain(str[last:m[0]]))
			}
			dl.Text = []comment.Text{comment.Plain(word)}
			out = append(out, dl)
			last = m[1]
		}
		if last < len(str) {
			out = append(out, comment.Plain(str[last:]))
		}
	}
	return out
}

func (lk *docLinker) resolve(str string, m []int) *comment.DocLink {
	part := func(i int) string {
		if m[2*i] < 0 {
			return ""
		}
		return str[m[2*i]:m[2*i+1]]
	}
	qual, a, b := part(1), part(2), part(3)
	switch {
	case qual != "":
		k := lk.pkgs[qual]
		sym := a
		if b != "" {
			sym = a + "." + b
		}
		if k == nil || !k.Has(sym) {
			return nil
		}
		if b != "" {
			return &comment.DocLink{ImportPath: k.Path, Recv: a, Name: b}
		}
		return &comment.DocLink{ImportPath: k.Path, Name: a}
	case b != "":
		if lk.p.Has(a + "." + b) {
			return &comment.DocLink{Recv: a, Name: b}
		}
		return nil
	default:
		upper := 0
		for _, r := range a {
			if r >= 'A' && r <= 'Z' {
				upper++
			}
		}
		if lk.p.Has(a) && (upper >= 2 || (lk.types[a] && len(a) >= 5)) {
			return &comment.DocLink{Name: a}
		}
		return nil
	}
}
