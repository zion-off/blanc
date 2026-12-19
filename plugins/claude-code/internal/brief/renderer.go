package brief

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"text/template"

	"github.com/zion-off/blanc/plugins/claude-code/internal/notice"
)

//go:embed templates/*.tmpl
var defaults embed.FS

const templateSuffix = ".tmpl"

type Renderer struct {
	templates *template.Template
	maxNotes  int
}

func NewRenderer(overrides fs.FS, maxNotes int) (*Renderer, error) {
	root := template.New("").Option("missingkey=error")
	if err := parseDir(root, defaults, "templates"); err != nil {
		return nil, fmt.Errorf("load the built-in templates: %w", err)
	}
	if overrides != nil {
		if err := parseDir(root, overrides, "."); err != nil {
			return nil, fmt.Errorf("load the template overrides: %w", err)
		}
	}
	return &Renderer{templates: root, maxNotes: maxNotes}, nil
}

func parseDir(root *template.Template, source fs.FS, dir string) error {
	files, err := fs.ReadDir(source, dir)
	if err != nil {
		if dir != "templates" && errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	for _, file := range files {
		name, ok := strings.CutSuffix(file.Name(), templateSuffix)
		if file.IsDir() || !ok {
			continue
		}
		body, err := fs.ReadFile(source, path.Join(dir, file.Name()))
		if err != nil {
			return err
		}
		if _, err := root.New(name).Parse(string(body)); err != nil {
			return fmt.Errorf("template %s: %w", file.Name(), err)
		}
	}
	return nil
}

func (r *Renderer) Render(n notice.Notice) (string, error) {
	var out bytes.Buffer
	if err := r.templates.ExecuteTemplate(&out, string(n.Kind), newView(n, r.maxNotes)); err != nil {
		return "", fmt.Errorf("render the %s message: %w", n.Kind, err)
	}
	return strings.TrimSpace(out.String()), nil
}
