package controllers

import (
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLoadTemplatesMissingFile(t *testing.T) {
	prev := templates
	t.Cleanup(func() { templates = prev })

	if err := LoadTemplates("does-not-exist.html"); err == nil {
		t.Fatal("expected error for a missing template")
	}
	if templates != prev {
		t.Fatal("templates must not change on error")
	}
}

func TestHomeRendersIndex(t *testing.T) {
	rec := httptest.NewRecorder()
	Home(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Fatalf("content-type = %q", got)
	}
	if !strings.Contains(rec.Body.String(), `src="/static/js/app.js"`) {
		t.Fatal("index.html must load app.js")
	}
}

func TestHomeTemplateError(t *testing.T) {
	prev := templates
	t.Cleanup(func() { templates = prev })
	templates = template.Must(template.New("other.html").Parse("x"))

	rec := httptest.NewRecorder()
	Home(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Body.Len() != 0 {
		t.Fatalf("body = %q, want empty", rec.Body.String())
	}
}
