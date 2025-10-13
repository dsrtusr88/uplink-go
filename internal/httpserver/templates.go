package httpserver

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

type templateStore struct {
	templates *template.Template
	sourceDir string
}

func newTemplateStore() (*templateStore, error) {
	tpl, dir, err := parseTemplates()
	if err != nil {
		return nil, err
	}
	return &templateStore{templates: tpl, sourceDir: dir}, nil
}

func (t *templateStore) Source() string {
	if t == nil {
		return ""
	}
	return t.sourceDir
}

func (t *templateStore) Render(w http.ResponseWriter, p page) error {
	if t == nil || t.templates == nil {
		return errors.New("templates not initialized")
	}

	var content bytes.Buffer
	if err := t.templates.ExecuteTemplate(&content, p.Template, p.Data); err != nil {
		return err
	}

	layoutData := struct {
		Title  string
		Flash  *flash
		Body   template.HTML
		Subnav []subnavItem
	}{
		Title:  p.Title,
		Flash:  p.Flash,
		Body:   template.HTML(content.String()),
		Subnav: p.Subnav,
	}

	// Prefer the named layout definition when present, otherwise fall back to the
	// file name for compatibility with html/template's default behaviour.
	if err := t.templates.ExecuteTemplate(w, "layout", layoutData); err == nil {
		return nil
	}
	return t.templates.ExecuteTemplate(w, "layout.tmpl", layoutData)
}

func parseTemplates() (*template.Template, string, error) {
	dirs := candidateTemplateDirs()
	var errs []string

	for _, dir := range dirs {
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			continue
		}

		pattern := filepath.Join(dir, templatePattern)
		tpl, err := template.ParseGlob(pattern)
		if err == nil {
			return tpl, dir, nil
		}
		errs = append(errs, fmt.Sprintf("%s: %v", dir, err))
	}

	if len(errs) == 0 {
		return nil, "", fmt.Errorf("httpserver: no template directories located; checked %s", strings.Join(dirs, ", "))
	}
	return nil, "", fmt.Errorf("httpserver: unable to parse templates (%s)", strings.Join(errs, "; "))
}

func candidateTemplateDirs() []string {
	dirs := []string{}
	if envDir := strings.TrimSpace(os.Getenv(templateDirEnv)); envDir != "" {
		dirs = append(dirs, splitCandidateEnv(envDir)...)
	}

	// Common container mount locations. Support both direct template mounts
	// (/data/web) and the nested templates directory used by the published
	// image (/data/web/templates).
	dirs = append(dirs,
		filepath.Join("/data", "web"),
		filepath.Join("/data", "web", "templates"),
	)

	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Join(filepath.Dir(exe), "web", "templates"))
	}

	dirs = append(dirs, filepath.Join("web", "templates"))
	return dedupeStrings(dirs)
}

func dedupeStrings(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, v := range in {
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

func splitCandidateEnv(v string) []string {
	if v == "" {
		return nil
	}
	fields := strings.FieldsFunc(v, func(r rune) bool {
		return r == ':' || r == ';'
	})
	out := make([]string, 0, len(fields))
	for _, field := range fields {
		if trimmed := strings.TrimSpace(field); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
