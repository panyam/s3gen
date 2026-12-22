// Package goapi documents a repository's Go packages on an s3gen site. Load reads the source
// with go/doc, HTML renders a package's API with an anchor per symbol, and Attach links each
// inline code span in the built pages that names a symbol.
//
// The pages come from the checkout being built, so they document main rather than the last tag.
package goapi

import (
	"fmt"
	"go/ast"
	"go/doc"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// DefaultSkip lists the directory names Load leaves out when it walks the whole repository.
var DefaultSkip = []string{"internal", "testdata", "examples", "benchmarks", "docs", "scripts", "tests", "gen", "node_modules", "vendor"}

// Config says which packages Load reads.
type Config struct {
	// Root is the repository root.
	Root string

	// Dirs lists package directories relative to Root, in the order a page shows them. Empty
	// means every package under Root, except main packages and the Skip directories. A listed
	// directory that doesn't hold a library package is an error.
	Dirs []string

	// Skip names directories to leave out of the walk. Nil means DefaultSkip.
	Skip []string

	// Base is the site URL of the API pages, such as "/chakra/api/". With PagePerPackage each
	// package's page sits under it; with SinglePage it is the one page.
	Base string

	// Layout says whether each package gets its own page or all share one.
	Layout Layout
}

// Layout places the packages on pages, and so sets each symbol's anchor.
type Layout int

const (
	// PagePerPackage gives each package a page at Base plus its directory, with "-" for "/"
	// and "root" for the repository root. A symbol's anchor is its name: Runner, Runner.Run.
	PagePerPackage Layout = iota

	// SinglePage puts every package on the page at Base, in a section named for the package.
	// A symbol's anchor is prefixed with the package name: repo-Runner, repo-Runner-Run.
	// Two loaded packages with one name are an error.
	SinglePage
)

// Index holds the loaded packages and every symbol they export.
type Index struct {
	Packages []*Package

	// Imports maps a package name to its import path, for each package the loaded code imports
	// from outside the repository, the standard library included. It lets a link to
	// core.ToolResult or context.Context go to pkg.go.dev. A name two imports share is left out.
	// The name is the package clause that go list reports, or a guess from the path when go list
	// can't run.
	Imports map[string]string

	// Versions maps an import path to the version the loaded modules build against: the
	// require line of its module, or the toolchain for the standard library. ImportURL pins a
	// pkg.go.dev link to it.
	Versions map[string]string

	byPath map[string]*Package
	base   string
	layout Layout

	// complete is true when Load walked the whole repository rather than a list of Dirs. Only
	// then does a type's missing member prove a name stale: with a list, the name may belong to
	// an undocumented package's type of the same name.
	complete bool
}

// Package is one loaded Go package.
type Package struct {
	Name string // the package clause, such as "agent"
	Path string // the import path
	Dir  string // relative to Config.Root, "" for the root
	Doc  *doc.Package

	// Symbols lists every exported name, sorted: Name for a top-level symbol, Type.Member for a
	// method, a struct field or an interface method.
	Symbols []string

	fset        *token.FileSet
	constraints map[string]string // file name -> build label
	symset      map[string]bool
}

// Load reads the packages Config names. Every file joins its package whatever its build
// constraint, so a symbol defined once for darwin and once for the rest shows both
// declarations, and Constraint labels each. Load skips a file marked //go:build ignore.
func Load(cfg Config) (*Index, error) {
	root, err := filepath.Abs(cfg.Root)
	if err != nil {
		return nil, err
	}
	rootMod, _ := importPath(root, root)
	ix := &Index{Imports: map[string]string{}, Versions: map[string]string{}, byPath: map[string]*Package{}, base: cfg.Base, layout: cfg.Layout, complete: len(cfg.Dirs) == 0}
	imports := map[string]bool{}

	add := func(dir string, explicit bool) error {
		p, imps, err := loadDir(root, dir)
		if err != nil {
			return err
		}
		if p == nil {
			if explicit {
				return fmt.Errorf("goapi: %s holds no library package", dir)
			}
			return nil
		}
		ix.Packages = append(ix.Packages, p)
		ix.byPath[p.Path] = p
		for _, i := range imps {
			imports[i] = true
		}
		return nil
	}

	if len(cfg.Dirs) > 0 {
		for _, d := range cfg.Dirs {
			if err := add(filepath.Join(root, d), true); err != nil {
				return nil, err
			}
		}
	} else {
		skip := map[string]bool{}
		list := cfg.Skip
		if list == nil {
			list = DefaultSkip
		}
		for _, s := range list {
			skip[s] = true
		}
		var walkErr error
		_ = filepath.WalkDir(root, func(dir string, d os.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return nil
			}
			n := d.Name()
			if dir != root && (skip[n] || strings.HasPrefix(n, ".") || strings.HasPrefix(n, "_")) {
				return filepath.SkipDir
			}
			if err := add(dir, false); err != nil {
				walkErr = err
				return filepath.SkipAll
			}
			return nil
		})
		if walkErr != nil {
			return nil, walkErr
		}
		sort.Slice(ix.Packages, func(i, j int) bool { return ix.Packages[i].Path < ix.Packages[j].Path })
	}

	if cfg.Layout == SinglePage {
		names := map[string]string{}
		for _, p := range ix.Packages {
			if other, ok := names[p.Name]; ok {
				return nil, fmt.Errorf("goapi: %s and %s are both package %s, so SinglePage anchors would collide", other, p.Path, p.Name)
			}
			names[p.Name] = p.Path
		}
	}

	mods := moduleInfo(root, ix.Packages)
	// Two imports with one name, such as net/http and a vendor's transport/http, leave the name
	// out: a link could go to either.
	paths := map[string]map[string]bool{}
	for i := range imports {
		if ix.byPath[i] != nil || (rootMod != "" && strings.HasPrefix(i, rootMod)) {
			continue
		}
		if v := mods.version(i); v != "" {
			ix.Versions[i] = v
		}
		n := mods.names[i]
		if n == "" {
			n = importName(i)
		}
		if !token.IsIdentifier(n) {
			continue
		}
		if paths[n] == nil {
			paths[n] = map[string]bool{}
		}
		paths[n][i] = true
	}
	for n, set := range paths {
		if len(set) != 1 {
			continue
		}
		for i := range set {
			ix.Imports[n] = i
		}
	}
	return ix, nil
}

// Package returns the loaded package with that import path, or nil.
func (ix *Index) Package(path string) *Package { return ix.byPath[path] }

// ImportURL returns the pkg.go.dev link to sym in the imported package with that name, pinned to
// the version in Versions when there is one. ok is false for a name Imports doesn't hold.
func (ix *Index) ImportURL(name, sym string) (url string, ok bool) {
	path, ok := ix.Imports[name]
	if !ok {
		return "", false
	}
	return ix.pkgGoDev(path, sym), true
}

func (ix *Index) pkgGoDev(path, sym string) string {
	if v := ix.Versions[path]; v != "" {
		path += "@" + v
	}
	return "https://pkg.go.dev/" + path + "#" + sym
}

// Has reports whether the package exports sym, written as Name or Type.Member.
func (p *Package) Has(sym string) bool { return p.symset[sym] }

// Constraint returns the build label of the file that holds pos: its //go:build expression, or
// the GOOS and GOARCH its name implies, such as "darwin" for defaults_darwin.go. It is empty for
// a file every build includes.
func (p *Package) Constraint(pos token.Pos) string {
	return p.constraints[p.fset.Position(pos).Filename]
}

var buildLine = regexp.MustCompile(`(?m)^//go:build (.+)$`)

func loadDir(root, dir string) (*Package, []string, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, err
	}
	fset := token.NewFileSet()
	type parsed struct {
		f          *ast.File
		path, cons string
	}
	var all []parsed
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") {
			continue
		}
		path := filepath.Join(dir, n)
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, nil, err
		}
		f, err := parser.ParseFile(fset, path, data, parser.ParseComments)
		if err != nil {
			return nil, nil, err
		}
		cons := ""
		if m := buildLine.FindSubmatch(data[:min(len(data), int(fset.Position(f.Package).Offset))]); m != nil {
			cons = strings.TrimSpace(string(m[1]))
		} else {
			cons = nameConstraint(n)
		}
		if cons == "ignore" {
			continue
		}
		all = append(all, parsed{f, path, cons})
	}
	// The package is the most common package clause that isn't main.
	count := map[string]int{}
	for _, p := range all {
		if n := p.f.Name.Name; n != "main" {
			count[n]++
		}
	}
	name := ""
	for n, c := range count {
		if c > count[name] || (c == count[name] && n < name) {
			name = n
		}
	}
	if name == "" {
		return nil, nil, nil
	}
	ip, ok := importPath(root, dir)
	if !ok {
		return nil, nil, nil
	}
	p := &Package{Name: name, Path: ip, fset: fset, constraints: map[string]string{}, symset: map[string]bool{}}
	if rel, _ := filepath.Rel(root, dir); rel != "." {
		p.Dir = filepath.ToSlash(rel)
	}
	var files []*ast.File
	var imps []string
	for _, f := range all {
		if f.f.Name.Name != name {
			continue
		}
		files = append(files, f.f)
		if f.cons != "" {
			p.constraints[f.path] = f.cons
		}
		for _, im := range f.f.Imports {
			s, _ := strconv.Unquote(im.Path.Value)
			imps = append(imps, s)
		}
	}
	if p.Doc, err = doc.NewFromFiles(fset, files, ip); err != nil {
		return nil, nil, err
	}
	p.Symbols = symbols(p.Doc)
	for _, s := range p.Symbols {
		p.symset[s] = true
	}
	return p, imps, nil
}

var (
	knownOS   = strings.Fields("aix android darwin dragonfly freebsd hurd illumos ios js linux netbsd openbsd plan9 solaris wasip1 windows zos")
	knownArch = strings.Fields("386 amd64 arm arm64 loong64 mips mips64 mips64le mipsle ppc64 ppc64le riscv64 s390x wasm")
)

// nameConstraint returns the GOOS and GOARCH a file name implies: "darwin" for x_darwin.go,
// "js && wasm" for x_js_wasm.go.
func nameConstraint(file string) string {
	parts := strings.Split(strings.TrimSuffix(file, ".go"), "_")
	if len(parts) < 2 {
		return ""
	}
	is := func(s string, set []string) bool {
		for _, x := range set {
			if x == s {
				return true
			}
		}
		return false
	}
	last := parts[len(parts)-1]
	if len(parts) >= 3 && is(parts[len(parts)-2], knownOS) && is(last, knownArch) {
		return parts[len(parts)-2] + " && " + last
	}
	if is(last, knownOS) || is(last, knownArch) {
		return last
	}
	return ""
}

// importPath builds dir's import path from the nearest go.mod at or above it, inside root.
func importPath(root, dir string) (string, bool) {
	for d := dir; strings.HasPrefix(d, root); d = filepath.Dir(d) {
		if b, err := os.ReadFile(filepath.Join(d, "go.mod")); err == nil {
			for _, line := range strings.Split(string(b), "\n") {
				if f := strings.Fields(line); len(f) == 2 && f[0] == "module" {
					rel, _ := filepath.Rel(d, dir)
					if rel == "." {
						return f[1], true
					}
					return f[1] + "/" + filepath.ToSlash(rel), true
				}
			}
		}
		if d == root {
			break
		}
	}
	return "", false
}

// importName guesses a package's name from its import path: the last element, skipping a
// major-version suffix and a go- prefix or -go suffix.
func importName(ip string) string {
	parts := strings.Split(ip, "/")
	last := parts[len(parts)-1]
	if len(parts) > 1 && len(last) > 1 && last[0] == 'v' && strings.Trim(last[1:], "0123456789") == "" {
		last = parts[len(parts)-2]
	}
	return strings.TrimSuffix(strings.TrimPrefix(last, "go-"), "-go")
}

func symbols(p *doc.Package) []string {
	seen := map[string]bool{}
	var s []string
	add := func(n string) {
		if !seen[n] {
			seen[n] = true
			s = append(s, n)
		}
	}
	values := func(vs []*doc.Value) {
		for _, v := range vs {
			for _, n := range v.Names {
				if ast.IsExported(n) {
					add(n)
				}
			}
		}
	}
	values(p.Consts)
	values(p.Vars)
	for _, f := range p.Funcs {
		add(f.Name)
	}
	for _, t := range p.Types {
		add(t.Name)
		values(t.Consts)
		values(t.Vars)
		for _, f := range t.Funcs {
			add(f.Name)
		}
		for _, m := range t.Methods {
			add(t.Name + "." + m.Name)
		}
		for _, m := range members(t) {
			add(t.Name + "." + m)
		}
	}
	sort.Strings(s)
	return s
}

// members lists a type's exported struct fields and interface methods.
func members(t *doc.Type) []string {
	var out []string
	for _, spec := range t.Decl.Specs {
		ts, ok := spec.(*ast.TypeSpec)
		if !ok {
			continue
		}
		var list *ast.FieldList
		switch x := ts.Type.(type) {
		case *ast.StructType:
			list = x.Fields
		case *ast.InterfaceType:
			list = x.Methods
		}
		if list == nil {
			continue
		}
		for _, f := range list.List {
			for _, n := range f.Names {
				if n.IsExported() {
					out = append(out, n.Name)
				}
			}
		}
	}
	return out
}

// modules holds what the loaded packages' go.mod files and go list say about their imports.
type modules struct {
	names     map[string]string // import path -> package clause, from go list
	requires  map[string]string // module path -> required version
	toolchain string            // such as go1.27.5, for the standard library
}

// version returns the version an import path builds against: its module's require line, or the
// toolchain for a standard library path (one whose first element has no dot).
func (m modules) version(path string) string {
	if !strings.Contains(strings.SplitN(path, "/", 2)[0], ".") {
		return m.toolchain
	}
	best, v := "", ""
	for mod, ver := range m.requires {
		if (path == mod || strings.HasPrefix(path, mod+"/")) && len(mod) > len(best) {
			best, v = mod, ver
		}
	}
	return v
}

// moduleInfo reads the go.mod of each module that holds a loaded package, and runs go list in
// each one for the real package names of everything its packages import. go list runs offline
// (GOPROXY=off, -e), so a module that isn't downloaded yet only loses its names, and the caller
// falls back to guessing them from the path.
func moduleInfo(root string, pkgs []*Package) modules {
	m := modules{names: map[string]string{}, requires: map[string]string{}}
	byMod := map[string][]string{} // module dir -> package dirs in it, relative to the module
	var order []string
	for _, p := range pkgs {
		dir := filepath.Join(root, filepath.FromSlash(p.Dir))
		mod := dir
		for !fileExists(filepath.Join(mod, "go.mod")) && mod != root && strings.HasPrefix(mod, root) {
			mod = filepath.Dir(mod)
		}
		rel, _ := filepath.Rel(mod, dir)
		if _, seen := byMod[mod]; !seen {
			order = append(order, mod)
		}
		byMod[mod] = append(byMod[mod], "./"+filepath.ToSlash(rel))
	}
	sort.SliceStable(order, func(i, j int) bool { return len(order[i]) < len(order[j]) }) // the root's requires win
	for _, mod := range order {
		readGoMod(filepath.Join(mod, "go.mod"), &m)
		cmd := exec.Command("go", append([]string{"list", "-e", "-deps", "-f", "{{.ImportPath}} {{.Name}}"}, byMod[mod]...)...)
		cmd.Dir = mod
		cmd.Env = append(os.Environ(), "GOPROXY=off", "GOFLAGS=-mod=readonly", "GOWORK=off")
		out, err := cmd.Output()
		if err != nil && len(out) == 0 {
			continue
		}
		for _, line := range strings.Split(string(out), "\n") {
			if f := strings.Fields(line); len(f) == 2 {
				if _, ok := m.names[f[0]]; !ok {
					m.names[f[0]] = f[1]
				}
			}
		}
	}
	return m
}

func readGoMod(path string, m *modules) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	inRequire := false
	for _, line := range strings.Split(string(b), "\n") {
		if i := strings.Index(line, "//"); i >= 0 {
			line = line[:i]
		}
		f := strings.Fields(line)
		switch {
		case len(f) == 0:
		case f[0] == "toolchain" && len(f) == 2 && m.toolchain == "":
			m.toolchain = f[1]
		case f[0] == "require" && len(f) == 2 && f[1] == "(":
			inRequire = true
		case inRequire && f[0] == ")":
			inRequire = false
		case inRequire && len(f) >= 2:
			if _, ok := m.requires[f[0]]; !ok {
				m.requires[f[0]] = f[1]
			}
		case f[0] == "require" && len(f) >= 3:
			if _, ok := m.requires[f[1]]; !ok {
				m.requires[f[1]] = f[2]
			}
		}
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
