// Package templates loads the admin panel's html/template files.
//
// The files under templates/ come in three shapes:
//
//   - Layout pages (admin/dashboard.html, admin/analytics/dashboard.html,
//     admin/users/*.html) start with {{template "base.html" .}} and define
//     "title" and "content". Every one of them defines the same two names, so
//     each gets its own template set.
//   - Fragments ({{define "sites/list.html"}} ...) are HTMX partials or
//     standalone documents. Their define names are unique, so they share one
//     set with base.html.
//   - Plain documents (login.html) are added to the shared set under their
//     path.
//
// Handlers ask for templates by slightly different names ("admin/reactions/list.html"
// for a fragment defined as "reactions/list.html"), so lookups try the name
// with and without the "admin/" prefix.
package templates

import (
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"os"
	"path"
	"sort"
	"strings"
)

// Executor is what handlers need to render a named template.
// *template.Template satisfies it, and so does *Set.
type Executor interface {
	ExecuteTemplate(w io.Writer, name string, data any) error
}

// PageExecutor can also render a fragment inside the admin layout, for
// requests that come from a normal browser navigation instead of HTMX.
type PageExecutor interface {
	Executor
	ExecutePage(w io.Writer, name string, data any) error
}

// Set holds every admin template, ready to execute.
type Set struct {
	shared  *template.Template
	layouts map[string]*template.Template // layout pages, by path
	pages   map[string]*template.Template // fragments wrapped in base.html, by define name
}

const baseName = "base.html"

// Load parses every *.html file under dir.
func Load(dir string) (*Set, error) {
	return LoadFS(os.DirFS(dir))
}

// LoadFS parses every *.html file in fsys.
func LoadFS(fsys fs.FS) (*Set, error) {
	var files []string
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(p, ".html") {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("listing templates: %w", err)
	}
	sort.Strings(files)

	contents := make(map[string]string, len(files))
	for _, f := range files {
		b, err := fs.ReadFile(fsys, f)
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", f, err)
		}
		contents[f] = string(b)
	}
	if _, ok := contents[baseName]; !ok {
		return nil, fmt.Errorf("%s not found", baseName)
	}

	shared := template.New(baseName)
	if _, err := shared.Parse(contents[baseName]); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", baseName, err)
	}

	var layoutFiles []string
	for _, f := range files {
		if f == baseName {
			continue
		}
		if isLayoutPage(contents[f]) {
			layoutFiles = append(layoutFiles, f)
			continue
		}
		if _, err := shared.New(f).Parse(contents[f]); err != nil {
			return nil, fmt.Errorf("parsing %s: %w", f, err)
		}
	}

	s := &Set{
		shared:  shared,
		layouts: make(map[string]*template.Template),
		pages:   make(map[string]*template.Template),
	}

	// Clone before anything executes: html/template refuses to clone a set
	// that has been executed.
	for _, f := range layoutFiles {
		t, err := shared.Clone()
		if err != nil {
			return nil, err
		}
		if _, err := t.New(f).Parse(contents[f]); err != nil {
			return nil, fmt.Errorf("parsing %s: %w", f, err)
		}
		s.layouts[f] = t
	}

	for _, t := range shared.Templates() {
		name := t.Name()
		if name == baseName || name == "title" || name == "content" || t.Tree == nil || isDocument(t) {
			continue
		}
		page, err := shared.Clone()
		if err != nil {
			return nil, err
		}
		wrapper := fmt.Sprintf(`{{define "content"}}{{template %q .}}{{end}}`, name)
		if _, err := page.New("page:" + name).Parse(wrapper); err != nil {
			return nil, fmt.Errorf("wrapping %s: %w", name, err)
		}
		s.pages[name] = page
	}

	return s, nil
}

// isLayoutPage reports whether a file renders through base.html and fills its
// blocks, rather than defining a uniquely named fragment.
func isLayoutPage(content string) bool {
	trimmed := strings.TrimSpace(content)
	return strings.HasPrefix(trimmed, `{{template "base.html"`) ||
		strings.HasPrefix(trimmed, `{{ template "base.html"`)
}

// isDocument reports whether a template already renders a whole HTML
// document, so it must not be wrapped in the layout.
func isDocument(t *template.Template) bool {
	if t.Tree == nil || t.Tree.Root == nil {
		return false
	}
	head := strings.TrimSpace(t.Tree.Root.String())
	if len(head) > 200 {
		head = head[:200]
	}
	head = strings.ToLower(head)
	return strings.HasPrefix(head, "<!doctype") || strings.HasPrefix(head, "<html")
}

func candidates(name string) []string {
	name = path.Clean(strings.TrimPrefix(name, "/"))
	out := []string{name}
	if strings.HasPrefix(name, "admin/") {
		out = append(out, strings.TrimPrefix(name, "admin/"))
	} else {
		out = append(out, "admin/"+name)
	}
	return out
}

// Has reports whether name resolves to a template.
func (s *Set) Has(name string) bool {
	for _, c := range candidates(name) {
		if _, ok := s.layouts[c]; ok {
			return true
		}
		if s.shared.Lookup(c) != nil {
			return true
		}
	}
	return false
}

// ExecuteTemplate renders name as it is: a layout page as a full document, a
// fragment on its own (for HTMX swaps).
func (s *Set) ExecuteTemplate(w io.Writer, name string, data any) error {
	for _, c := range candidates(name) {
		if t, ok := s.layouts[c]; ok {
			return t.ExecuteTemplate(w, c, data)
		}
		if s.shared.Lookup(c) != nil {
			return s.shared.ExecuteTemplate(w, c, data)
		}
	}
	return fmt.Errorf("templates: no template %q", name)
}

// ExecutePage renders name as a full page. A fragment is placed inside
// base.html; layout pages and standalone documents render as they are.
func (s *Set) ExecutePage(w io.Writer, name string, data any) error {
	for _, c := range candidates(name) {
		if t, ok := s.pages[c]; ok {
			return t.ExecuteTemplate(w, baseName, data)
		}
	}
	return s.ExecuteTemplate(w, name, data)
}
