package goapi

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	s3 "github.com/panyam/s3gen"
)

// LinkOptions adjusts LinkHTML.
type LinkOptions struct {
	// Prefer orders import paths for a name that several packages export, after the page's own
	// package. LinkHTML leaves a name none of them exports unlinked, and the Report lists it as ambiguous.
	Prefer []string

	// Ignore lists page paths, relative to the output folder, that LinkDir leaves alone, such
	// as "design/roadmap/" for a page that cites old names on purpose.
	Ignore []string
}

// Report says what a link pass did.
type Report struct {
	Linked    int
	Ambiguous map[string]int // a name in several packages that nothing ranked -> how often
	Stale     []Stale
}

// Stale is a name the docs use that the code no longer has: a qualified name whose package is
// loaded, or Type.Member whose type is loaded, that doesn't resolve. A rename usually causes it.
// Type.Member counts only when Load walked the whole repository, since with a list of Dirs the
// name may belong to an undocumented package's type of the same name.
type Stale struct {
	Page, Name string
}

func (r *Report) add(o Report) {
	r.Linked += o.Linked
	for k, v := range o.Ambiguous {
		if r.Ambiguous == nil {
			r.Ambiguous = map[string]int{}
		}
		r.Ambiguous[k] += v
	}
	r.Stale = append(r.Stale, o.Stale...)
}

var (
	codeName  = regexp.MustCompile(`^(?:([a-z][A-Za-z0-9_]*)\.)?([A-Z][A-Za-z0-9_]*)(?:\.([A-Z][A-Za-z0-9_]*))?(?:\(\))?$`)
	anyTag    = regexp.MustCompile(`<(/?)([a-zA-Z][a-zA-Z0-9]*)\b[^>]*?(/?)>`)
	goPackage = regexp.MustCompile(`data-go-package="([^"]+)"`)
	skipTags  = map[string]bool{"pre": true, "a": true, "h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true, "script": true, "style": true, "title": true}
)

// LinkHTML links each <code> outside <pre>, <a>, headings, <script> and <style> whose text
// names a symbol:
//
//	Provider           the one loaded package that exports it
//	think.Consensus    the loaded package with that name, or pkg.go.dev for an import
//	Runner.RunTurn     a method, a struct field or an interface method
//	Message            in several packages: the page's package, then Prefer, else text
//
// The page's package is the one a data-go-package attribute names, when the page names just
// one. Linked code sits inside <a class="apilink">, so a second pass leaves it alone. page
// names the page in the Report.
func (ix *Index) LinkHTML(src, page string, opt LinkOptions) (string, Report) {
	var rep Report
	var pagePkg *Package
	found := map[string]bool{}
	for _, m := range goPackage.FindAllStringSubmatch(src, -1) {
		found[m[1]] = true
	}
	if len(found) == 1 {
		for path := range found {
			pagePkg = ix.byPath[path]
		}
	}
	order := map[string]int{}
	for i, p := range opt.Prefer {
		order[p] = i + 1
	}
	pick := func(cands []*Package) *Package {
		if len(cands) == 1 {
			return cands[0]
		}
		for _, c := range cands {
			if c == pagePkg {
				return c
			}
		}
		var best *Package
		for _, c := range cands {
			if order[c.Path] > 0 && (best == nil || order[c.Path] < order[best.Path]) {
				best = c
			}
		}
		return best
	}
	resolve := func(text string) string {
		m := codeName.FindStringSubmatch(text)
		if m == nil {
			return ""
		}
		qual, a, b := m[1], m[2], m[3]
		sym := a
		if b != "" {
			sym = a + "." + b
		}
		if qual != "" {
			var named, hits []*Package
			for _, p := range ix.Packages {
				if p.Name == qual {
					named = append(named, p)
					if p.Has(sym) {
						hits = append(hits, p)
					}
				}
			}
			if len(named) > 0 {
				if p := pick(hits); p != nil {
					return ix.URL(p, sym)
				}
				rep.Stale = append(rep.Stale, Stale{page, text})
				return ""
			}
			if ip, ok := ix.Imports[qual]; ok {
				return "https://pkg.go.dev/" + ip + "#" + sym
			}
			return ""
		}
		var hits []*Package
		typeKnown := false
		for _, p := range ix.Packages {
			if p.Has(sym) {
				hits = append(hits, p)
			}
			if b != "" && p.Has(a) {
				typeKnown = true
			}
		}
		if len(hits) == 0 {
			if typeKnown && ix.complete {
				rep.Stale = append(rep.Stale, Stale{page, text})
			}
			return ""
		}
		p := pick(hits)
		if p == nil {
			if rep.Ambiguous == nil {
				rep.Ambiguous = map[string]int{}
			}
			rep.Ambiguous[text]++
			return ""
		}
		return ix.URL(p, sym)
	}

	var out strings.Builder
	pos := 0
	depth := map[string]int{}
	skipping := func() bool {
		for _, n := range depth {
			if n > 0 {
				return true
			}
		}
		return false
	}
	for _, t := range anyTag.FindAllStringSubmatchIndex(src, -1) {
		closing := t[3] > t[2]
		name := strings.ToLower(src[t[4]:t[5]])
		selfClose := t[7] > t[6]
		if name == "code" && !closing && !skipping() {
			end := strings.Index(src[t[1]:], "</code>")
			if end >= 0 {
				inner := src[t[1] : t[1]+end]
				if !strings.Contains(inner, "<") {
					if url := resolve(strings.TrimSpace(inner)); url != "" {
						stop := t[1] + end + len("</code>")
						out.WriteString(src[pos:t[0]])
						fmt.Fprintf(&out, `<a class="apilink" href="%s">%s</a>`, url, src[t[0]:stop])
						pos = stop
						rep.Linked++
					}
				}
			}
			continue
		}
		if skipTags[name] && !selfClose {
			if closing {
				if depth[name] > 0 {
					depth[name]--
				}
			} else {
				depth[name]++
			}
		}
	}
	out.WriteString(src[pos:])
	return out.String(), rep
}

// LinkDir runs LinkHTML on every .html file under dir, and rewrites the ones it changes.
func (ix *Index) LinkDir(dir string, opt LinkOptions) (Report, error) {
	var total Report
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".html") {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		rel = filepath.ToSlash(rel)
		for _, i := range opt.Ignore {
			if strings.HasPrefix(rel, i) {
				return nil
			}
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		out, rep := ix.LinkHTML(string(data), rel, opt)
		total.add(rep)
		if out != string(data) {
			return os.WriteFile(path, []byte(out), 0o644)
		}
		return nil
	})
	sort.Slice(total.Stale, func(i, j int) bool {
		if total.Stale[i].Page != total.Stale[j].Page {
			return total.Stale[i].Page < total.Stale[j].Page
		}
		return total.Stale[i].Name < total.Stale[j].Name
	})
	return total, err
}

// Attach links the site's built pages at the end of each build's Finalize phase. The returned
// Report holds the latest build's result. A stale name also goes on the build's errors, so a
// site check that reads them fails on it.
func Attach(site *s3.Site, ix *Index, opt LinkOptions) *Report {
	if site.Hooks == nil {
		site.Hooks = s3.NewHookRegistry()
	}
	latest := &Report{}
	site.Hooks.OnPhaseEnd(s3.PhaseFinalize, func(ctx *s3.BuildContext) {
		rep, err := ix.LinkDir(site.OutputDir, opt)
		*latest = rep
		if err != nil {
			ctx.Errors = append(ctx.Errors, fmt.Errorf("goapi: linking %s: %w", site.OutputDir, err))
		}
		for _, s := range rep.Stale {
			ctx.Errors = append(ctx.Errors, fmt.Errorf("goapi: %s names %s, which no longer resolves", s.Page, s.Name))
		}
	})
	return latest
}
