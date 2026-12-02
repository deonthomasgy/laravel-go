// Package skeleton creates new Laravel Go applications.
package skeleton

import (
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"text/template"
)

//go:embed all:template
var templateFiles embed.FS

// Options controls application generation.
type Options struct {
	Module        string
	FrameworkPath string
}

// Create writes a new application into destination.
func Create(destination string, options Options) error {
	if options.Module == "" {
		return fmt.Errorf("application module is required")
	}

	destination, err := filepath.Abs(destination)
	if err != nil {
		return err
	}
	if err := ensureEmptyDirectory(destination); err != nil {
		return err
	}

	err = fs.WalkDir(templateFiles, "template", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return os.MkdirAll(filepath.Join(destination, strings.TrimPrefix(path, "template/")), 0o755)
		}

		contents, err := templateFiles.ReadFile(path)
		if err != nil {
			return err
		}
		name := entry.Name()
		if strings.HasSuffix(name, ".tmpl") {
			name = strings.TrimSuffix(name, ".tmpl")
		}
		target := filepath.Join(destination, strings.TrimPrefix(path, "template/"))
		target = filepath.Join(filepath.Dir(target), name)

		return writeTemplate(target, contents, options)
	})
	if err != nil {
		return err
	}

	if err := copyEnvironmentFile(destination); err != nil {
		return err
	}
	return nil
}

func copyEnvironmentFile(destination string) error {
	source := filepath.Join(destination, ".env.example")
	contents, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(destination, ".env"), contents, 0o600)
}

func ensureEmptyDirectory(destination string) error {
	entries, err := os.ReadDir(destination)
	if err != nil {
		if os.IsNotExist(err) {
			return os.MkdirAll(destination, 0o755)
		}
		return err
	}
	if len(entries) > 0 {
		return fmt.Errorf("destination %s is not empty", destination)
	}
	return nil
}

func writeTemplate(target string, contents []byte, options Options) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}

	data := struct {
		Options
	}{options}

	parsed, err := template.New(filepath.Base(target)).Parse(string(contents))
	if err != nil {
		return fmt.Errorf("parse template %s: %w", target, err)
	}

	var output bytes.Buffer
	if err := parsed.Execute(&output, data); err != nil {
		return fmt.Errorf("render template %s: %w", target, err)
	}
	return os.WriteFile(target, output.Bytes(), 0o644)
}
