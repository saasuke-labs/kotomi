package templates

import (
	"bytes"
	"strings"
	"testing"
	"testing/fstest"
)

// Every name a handler passes to ExecuteTemplate. Keep in sync with
// cmd/server/handlers and pkg/admin.
var handlerTemplateNames = []string{
	"admin/analytics/dashboard.html",
	"admin/dashboard.html",
	"admin/export_import/export_form.html",
	"admin/export_import/import_form.html",
	"admin/notifications/form.html",
	"admin/reactions/form.html",
	"admin/reactions/list.html",
	"admin/users/detail.html",
	"admin/users/list.html",
	"auth/form.html",
	"comments/list.html",
	"comments/row.html",
	"login.html",
	"moderation/form.html",
	"pages/form.html",
	"pages/list.html",
	"sites/detail.html",
	"sites/form.html",
	"sites/list.html",
}

func loadRepoTemplates(t *testing.T) *Set {
	t.Helper()
	s, err := Load("../../templates")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return s
}

func TestLoad_AllHandlerNamesResolve(t *testing.T) {
	s := loadRepoTemplates(t)
	for _, name := range handlerTemplateNames {
		if !s.Has(name) {
			t.Errorf("template %q requested by a handler is not loaded", name)
		}
	}
}

func TestDashboard_RendersInLayout(t *testing.T) {
	s := loadRepoTemplates(t)
	data := map[string]any{
		"User":          map[string]any{"Name": "Ada", "Email": "ada@example.com"},
		"SitesCount":    2,
		"PendingCount":  0,
		"TotalComments": 5,
		"TotalUsers":    3,
	}
	var buf bytes.Buffer
	if err := s.ExecuteTemplate(&buf, "admin/dashboard.html", data); err != nil {
		t.Fatalf("render dashboard: %v", err)
	}
	out := buf.String()
	for _, want := range []string{"<title>Dashboard - Kotomi Admin</title>", "Welcome back, Ada", "ada@example.com"} {
		if !strings.Contains(out, want) {
			t.Errorf("dashboard output missing %q", want)
		}
	}
}

func TestFragment_HTMXvsPage(t *testing.T) {
	s := loadRepoTemplates(t)
	data := map[string]any{"Sites": []any{}}

	var frag bytes.Buffer
	if err := s.ExecuteTemplate(&frag, "sites/list.html", data); err != nil {
		t.Fatalf("fragment: %v", err)
	}
	if strings.Contains(frag.String(), "<html") {
		t.Error("fragment should not include the layout")
	}
	if !strings.Contains(frag.String(), `id="sites-list"`) {
		t.Error("fragment missing its content")
	}

	var page bytes.Buffer
	if err := s.ExecutePage(&page, "sites/list.html", data); err != nil {
		t.Fatalf("page: %v", err)
	}
	out := page.String()
	if !strings.Contains(out, "<html") || !strings.Contains(out, `id="sites-list"`) {
		t.Errorf("page should wrap the fragment in the layout, got:\n%s", out)
	}
	if strings.Contains(out, "Welcome to Kotomi Admin") {
		t.Error("layout default content should be replaced by the fragment")
	}
}

func TestExecutePage_StandaloneDocumentNotWrapped(t *testing.T) {
	s := loadRepoTemplates(t)
	var buf bytes.Buffer
	if err := s.ExecutePage(&buf, "login.html", nil); err != nil {
		t.Fatalf("login: %v", err)
	}
	if n := strings.Count(strings.ToLower(buf.String()), "<html"); n != 1 {
		t.Errorf("login page should be one document, found %d <html> tags", n)
	}
}

// Two layout pages both define "title" and "content". Parsed into one set the
// last one wins and every page renders the same; each must keep its own.
func TestLayoutPages_DoNotOverrideEachOther(t *testing.T) {
	fsys := fstest.MapFS{
		"base.html":   {Data: []byte(`<title>{{block "title" .}}T{{end}}</title>{{block "content" .}}C{{end}}`)},
		"a/one.html":  {Data: []byte(`{{template "base.html" .}}{{define "title"}}One{{end}}{{define "content"}}first{{end}}`)},
		"b/two.html":  {Data: []byte(`{{template "base.html" .}}{{define "title"}}Two{{end}}{{define "content"}}second{{end}}`)},
		"c/frag.html": {Data: []byte(`{{define "frag.html"}}<p>frag</p>{{end}}`)},
	}
	s, err := LoadFS(fsys)
	if err != nil {
		t.Fatalf("LoadFS: %v", err)
	}
	cases := map[string]string{
		"a/one.html": "<title>One</title>first",
		"b/two.html": "<title>Two</title>second",
	}
	for name, want := range cases {
		var buf bytes.Buffer
		if err := s.ExecuteTemplate(&buf, name, nil); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := buf.String(); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}

	var buf bytes.Buffer
	if err := s.ExecutePage(&buf, "frag.html", nil); err != nil {
		t.Fatalf("frag page: %v", err)
	}
	if got, want := buf.String(), "<title>T</title><p>frag</p>"; got != want {
		t.Errorf("frag page = %q, want %q", got, want)
	}
}

func TestExecuteTemplate_UnknownName(t *testing.T) {
	s := loadRepoTemplates(t)
	if err := s.ExecuteTemplate(&bytes.Buffer{}, "nope.html", nil); err == nil {
		t.Error("expected an error for an unknown template")
	}
}
