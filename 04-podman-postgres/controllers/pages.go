// Package controllers renders the HTML pages of the site
package controllers

import (
	"html/template"
	"log"
	"net/http"
)

// templates holds the parsed HTML views; it is filled by LoadTemplates.
var templates *template.Template

// LoadTemplates parses the HTML views from the given files.
// It must be called once at startup before serving Home.
func LoadTemplates(files ...string) error {
	t, err := template.ParseFiles(files...)
	if err != nil {
		return err
	}
	templates = t
	return nil
}

// Home renders the main page.
func Home(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")

	err := templates.ExecuteTemplate(w, "index.html", nil)
	if err != nil {
		log.Printf("❌ Error rendering index.html: %v", err)
	}
}
