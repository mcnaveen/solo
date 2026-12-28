package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewWithParts(t *testing.T) {
	for with, want := range map[string]map[string]string{
		"":                      {"store.go": "in memory", "web/pages/home.tsx": "Props<\"home\">", "go.mod": "require ("},
		"sqlite":                {"store.go": "modernc.org/sqlite", "go.mod": "modernc.org/sqlite v", ".gitignore": "/data.db*"},
		"tailwind, login":       {"login.go": "bcrypt", "go.mod": "golang.org/x/crypto v", "web/app.css": "@import \"tailwindcss\"", "web/vite.config.ts": "react(), tailwindcss()", "web/package.json": "@tailwindcss/vite"},
		"login,sqlite,tailwind": {"store.go": "user_id", "web/pages/login.tsx": "useForm"},
	} {
		dir := filepath.Join(t.TempDir(), "my-app")
		if err := create([]string{dir, "--with", with}); err != nil { // the flags can come after the folder
			t.Fatal(err)
		}
		for file, text := range want {
			if data, err := os.ReadFile(filepath.Join(dir, file)); err != nil || !strings.Contains(string(data), text) {
				t.Errorf("%q: %s has no %q (%v)", with, file, text, err)
			}
		}
		filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			if data, _ := os.ReadFile(path); strings.HasSuffix(path, ".tmpl") || strings.Contains(string(data), "{{name") || strings.Contains(string(data), "{{re") || strings.Contains(string(data), "{{vite") {
				t.Errorf("%q: %s is not complete", with, path)
			}
			return nil
		})
	}
	for _, args := range [][]string{{}, {"a", "b"}, {"--with", "redis", "x"}, {"Bad Name"}} {
		if err := create(args); err == nil {
			t.Errorf("%v gave no error", args)
		}
	}
}

func TestNewEnough(t *testing.T) {
	for text, want := range map[string]bool{"go1.26.5": true, "go1.27": true, "go1.25.9": false, "go2.0": true, "devel": false} {
		if newEnough(text, 1, 26) != want {
			t.Errorf("%s: %v", text, !want)
		}
	}
}
