package web

import (
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"path/filepath"
	"sync"

	"github.com/streamflix/backend/internal/config"
)

var (
	tplCache   = map[string]*template.Template{}
	tplCacheMu sync.RWMutex
)

// Render parses (or pulls from cache) layout.html + tmplName and executes
// the "layout" template. In APP_ENV=local it re-parses on every request so
// template edits show up without a restart.
func Render(w http.ResponseWriter, cfg *config.Config, tmplName string, data any) {
	t, err := lookup(cfg, tmplName)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := t.ExecuteTemplate(w, "layout", data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func lookup(cfg *config.Config, tmplName string) (*template.Template, error) {
	if !cfg.IsLocal() {
		tplCacheMu.RLock()
		t, ok := tplCache[tmplName]
		tplCacheMu.RUnlock()
		if ok {
			return t, nil
		}
	}

	t, err := parse(cfg, tmplName)
	if err != nil {
		return nil, err
	}
	if !cfg.IsLocal() {
		tplCacheMu.Lock()
		tplCache[tmplName] = t
		tplCacheMu.Unlock()
	}
	return t, nil
}

func parse(cfg *config.Config, tmplName string) (*template.Template, error) {
	layout := "frontend/templates/layout.html"
	page := filepath.ToSlash(filepath.Join("frontend/templates", tmplName))

	if cfg.IsLocal() {
		t, err := template.ParseFiles(layout, page)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", tmplName, err)
		}
		return t, nil
	}

	t, err := template.ParseFS(fs.FS(FrontendFS), layout, page)
	if err != nil {
		return nil, fmt.Errorf("parseFS %s: %w", tmplName, err)
	}
	return t, nil
}
