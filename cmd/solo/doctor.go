package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/mcnaveen/solo"
)

// doctor checks the tools and the app. Each problem has the way to correct it.
func doctor(ctx context.Context) error {
	bad := 0
	good := func(text string) { fmt.Println("ok      ", text) }
	warn := func(text string) { fmt.Println("warning ", text) }
	fail := func(text string) { bad++; fmt.Println("problem ", text) }
	first := func(name string, args ...string) (string, error) {
		out, err := exec.CommandContext(ctx, name, args...).Output()
		return strings.TrimSpace(string(out)), err
	}

	for _, tool := range []struct {
		name, help   string
		major, minor int
		args         []string
	}{
		{"go", "Get it from https://go.dev/dl", 1, 26, []string{"env", "GOVERSION"}},
		{"node", "Get it from https://nodejs.org", 22, 0, []string{"--version"}},
		{"pnpm", "Run: npm install -g pnpm", 0, 0, []string{"--version"}},
	} {
		text, err := first(tool.name, tool.args...)
		switch {
		case err != nil:
			fail(tool.name + " is not on this computer. " + tool.help)
		case !newEnough(text, tool.major, tool.minor):
			fail(fmt.Sprintf("%s is too old: %s. Solo needs %d.%d. %s", tool.name, text, tool.major, tool.minor, tool.help))
		default:
			good(tool.name + " " + strings.TrimLeft(text, "gov"))
		}
	}

	if _, err := os.Stat("go.mod"); err != nil {
		fail("This folder has no go.mod. Run solo doctor in the folder of the app")
		return result(bad)
	}
	module, err := first("go", "list", "-m", "-f", "{{.Version}} {{with .Replace}}{{.Path}}{{end}}", "github.com/mcnaveen/solo")
	version, source, _ := strings.Cut(module, " ")
	version = strings.TrimPrefix(version, "v")
	switch {
	case err != nil:
		fail("go.mod does not use github.com/mcnaveen/solo. Run: go get github.com/mcnaveen/solo@v" + solo.Version)
	case source != "":
		good("The app uses the source of Solo in " + source)
	case version != solo.Version:
		warn(fmt.Sprintf("The solo command is %s and go.mod has %s. Use the same version", solo.Version, version))
	default:
		good("The Go module is " + version)
	}

	var installed struct{ Version string }
	data, err := os.ReadFile(filepath.Join("web", "node_modules", "@mcnaveen", "solo", "package.json"))
	if err != nil || json.Unmarshal(data, &installed) != nil {
		fail("The packages of web are not there. Run: cd web && pnpm install")
	} else if version != "" && installed.Version != version {
		fail(fmt.Sprintf("The package @mcnaveen/solo is %s and the Go module is %s. Use the same version in web/package.json", installed.Version, version))
	} else {
		good("The package @mcnaveen/solo is " + installed.Version)
	}
	if config, err := os.ReadFile(filepath.Join("web", "vite.config.ts")); err != nil || !strings.Contains(string(config), "@mcnaveen/solo/vite") {
		warn("web/vite.config.ts does not have the plugin of @mcnaveen/solo/vite")
	}

	app, err := askRoutes(ctx)
	if err != nil {
		fail("The app does not start: " + err.Error())
		return result(bad)
	}
	good(fmt.Sprintf("The app starts and has %d routes", len(app.Routes)))
	if types, err := os.ReadFile(typesFile); err != nil || string(types) != app.Types {
		warn("web/solo.gen.ts is old. Run solo dev or solo build to make it again")
	} else {
		good("web/solo.gen.ts is correct")
	}
	used := map[string]bool{"404": true, "500": true}
	for _, r := range app.Routes {
		switch r.Kind {
		case "page":
			used[r.Component] = true
			if !exists("web", "pages", r.Component+".tsx") {
				fail(fmt.Sprintf("The route %s needs web/pages/%s.tsx, but there is no such file", r.Pattern, r.Component))
			}
		case "layout":
			if !exists("web", "pages", r.Component, "layout.tsx") {
				fail(fmt.Sprintf("solo.Layout needs web/pages/%s, but there is no such file", strings.TrimPrefix(r.Component+"/layout.tsx", "/")))
			}
		}
	}
	root := filepath.Join("web", "pages")
	filepath.WalkDir(root, func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(file) != ".tsx" || d.Name() == "layout.tsx" {
			return nil
		}
		name, _ := filepath.Rel(root, file)
		name = strings.TrimSuffix(filepath.ToSlash(name), ".tsx")
		if !used[name] {
			warn("web/pages/" + name + ".tsx has no route")
		}
		return nil
	})
	return result(bad)
}

func result(bad int) error {
	if bad == 0 {
		return nil
	}
	return errors.New("problems: " + strconv.Itoa(bad))
}

func exists(parts ...string) bool {
	_, err := os.Stat(filepath.Join(parts...))
	return err == nil
}

var versionNumbers = regexp.MustCompile(`(\d+)\.(\d+)`)

func newEnough(text string, major, minor int) bool {
	m := versionNumbers.FindStringSubmatch(text)
	if m == nil {
		return false
	}
	a, _ := strconv.Atoi(m[1])
	b, _ := strconv.Atoi(m[2])
	return a > major || a == major && b >= minor
}
