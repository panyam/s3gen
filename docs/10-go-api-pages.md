# Go API pages

`goapi` documents a repository's Go packages on an s3gen site. It reads the checkout with
`go/doc`, so the pages show main, not the last tag.

```mermaid
flowchart LR
  S[Go source] -->|Load| I[Index]
  I -->|HTML, in a template func| P[API pages]
  C[content] --> B[s3gen build]
  P --> B
  B --> D[dist/]
  I -->|Attach: Finalize hook| L[links inline code in dist/]
```

| Step | Call | Does |
|---|---|---|
| load | `goapi.Load(goapi.Config{...})` | reads the packages; labels each build variant |
| render | `ix.HTML(importPath, goapi.RenderOptions{...})` | one package's API as one line of HTML |
| link | `goapi.Attach(site, ix, goapi.LinkOptions{...})` | after each build, links `<code>` that names a symbol |

## Load

| `Config` field | Means |
|---|---|
| `Root` | the repository root |
| `Dirs` | package directories in page order; empty walks the repo |
| `Skip` | directory names the walk leaves out; nil uses `DefaultSkip` |
| `Base` | the API pages' URL, such as `/mysite/api/` |
| `Layout` | `PagePerPackage` or `SinglePage` |

Every file joins its package whatever its build constraint. A symbol defined in `x_darwin.go`
and in a `//go:build !darwin` file shows both declarations under one anchor, labelled
`build: darwin` and `build: !darwin`. Load skips a `//go:build ignore` file.

## Anchors

| Layout | Page | Anchors |
|---|---|---|
| `PagePerPackage` | `Base` + directory with `-` for `/`, `root` for the root | `Runner`, `Runner.Run`, `Runner.Steps` |
| `SinglePage` | `Base`, one section per package | `repo-Runner`, `repo-Runner-Run` |

`ix.URL(pkg, sym)`, `ix.Anchor(pkg, sym)` and `ix.PageURL(pkg)` give a site's own templates the
same links.

## Render

A template function can return `ix.HTML` straight into a markdown page, since the HTML has no
newlines. Names in doc comments link to their symbols: `Type.Member`, `pkg.Name` for a loaded
package, and a bare name from the same package when it is CamelCase or a type of five letters or
more. `RenderOptions.Guides` maps `"pkg.Symbol"` to a guide page, and the entry links there.

## Link

`Attach` links each inline `<code>` in the built pages whose text names a symbol:

| Written | Links to |
|---|---|
| `Provider` | the one loaded package that exports it |
| `think.Consensus` | the loaded package with that name |
| `core.ToolResult`, `context.Context` | pkg.go.dev, for a package the code imports; not when two imports share the name |
| `Runner.RunTurn` | the method, field or interface method |
| `Message`, in two packages | the page's `data-go-package`, then `LinkOptions.Prefer` |

`Attach` leaves code in `<pre>`, in a link and in a heading unlinked. A qualified name or `Type.Member`
whose package or type is loaded but whose symbol isn't is stale, usually from a rename. The
returned `*Report` lists it, and so do the build's errors. `Type.Member` counts only when `Load` walked the whole repo, since with `Dirs` the name may belong to an undocumented package. `LinkOptions.Ignore` skips a page, such
as a roadmap that cites old names on purpose.
