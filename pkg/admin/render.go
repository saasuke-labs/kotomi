package admin

import (
	"bytes"
	"net/http"
	"strings"

	views "github.com/saasuke-labs/kotomi/pkg/templates"
)

// isHTMX reports whether the request was sent by HTMX, which swaps the
// response into the current page.
func isHTMX(r *http.Request) bool {
	return r.Header.Get("HX-Request") == "true"
}

// wantsHTML reports whether the client asked for an HTML page, as a browser
// following a link does. API clients get JSON.
func wantsHTML(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "text/html")
}

// renderFragment writes the named fragment: on its own for HTMX, wrapped in
// the admin layout for a normal page load. It renders into a buffer first, so
// a template error leaves the response untouched for http.Error.
func renderFragment(w http.ResponseWriter, r *http.Request, t views.Executor, name string, data any) error {
	var buf bytes.Buffer
	var err error
	if p, ok := t.(views.PageExecutor); ok && !isHTMX(r) {
		err = p.ExecutePage(&buf, name, data)
	} else {
		err = t.ExecuteTemplate(&buf, name, data)
	}
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, err = buf.WriteTo(w)
	return err
}
