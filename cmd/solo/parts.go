package main

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// parts are the names after --with.
type parts []string

func readParts(text string) (parts, error) {
	var list parts
	for name := range strings.SplitSeq(text, ",") {
		switch name = strings.TrimSpace(name); name {
		case "":
		case "tailwind", "sqlite", "login":
			if !slices.Contains(list, name) {
				list = append(list, name)
			}
		default:
			return nil, fmt.Errorf("there is no part %q. Use tailwind, sqlite or login", name)
		}
	}
	return list, nil
}

func (p parts) has(name string) bool { return slices.Contains(p, name) }

// fill gives the texts for the places in the templates.
func (p parts) fill() []string {
	require, ignore, packages, viteImport, vitePlugin := "", "", "", "", ""
	if p.has("sqlite") || p.has("login") {
		require += "\tmodernc.org/sqlite v1.64.0\n"
		ignore = "/data.db*\n"
	}
	if p.has("login") {
		require = "\tgolang.org/x/crypto v0.62.0\n" + require
	}
	if p.has("tailwind") {
		packages = "    \"@tailwindcss/vite\": \"^4.3.5\",\n    \"tailwindcss\": \"^4.3.5\",\n"
		viteImport = "import tailwindcss from \"@tailwindcss/vite\"\n"
		vitePlugin = ", tailwindcss()"
	}
	return []string{"{{require}}", require, "{{ignore}}", ignore, "{{packages}}", packages, "{{viteImport}}", viteImport, "{{vitePlugin}}", vitePlugin}
}

// writeApp writes the starter app, and then the files of the parts over it.
func writeApp(dir string, p parts, fill *strings.Replacer) error {
	if err := copyFiles(template, "template", dir, fill); err != nil {
		return err
	}
	switch { // the login has its own tables
	case p.has("login"):
		if err := copyFiles(extraFiles, "extras/login", dir, fill); err != nil {
			return err
		}
	case p.has("sqlite"):
		if err := copyFiles(extraFiles, "extras/sqlite", dir, fill); err != nil {
			return err
		}
	}
	if !p.has("tailwind") {
		return nil
	}
	// The styles of the starter app go in the base layer, so each Tailwind class wins over them.
	file := filepath.Join(dir, "web", "app.css")
	css, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	text := "@import \"tailwindcss\";\n\n@layer base {\n"
	for line := range strings.Lines(string(css)) {
		text += "  " + line
	}
	return os.WriteFile(file, []byte(text+"}\n"), 0o644)
}

func copyFiles(from embed.FS, root, dir string, fill *strings.Replacer) error {
	return fs.WalkDir(from, root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		to := filepath.Join(dir, filepath.FromSlash(strings.TrimSuffix(strings.TrimPrefix(path, root), ".tmpl")))
		if d.IsDir() {
			return os.MkdirAll(to, 0o755)
		}
		data, err := from.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(to, []byte(fill.Replace(string(data))), 0o644)
	})
}
