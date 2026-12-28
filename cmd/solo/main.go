// Command solo makes, runs and builds Solo apps.
package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/mcnaveen/solo"
)

//go:embed all:template
var template embed.FS

//go:embed all:extras
var extraFiles embed.FS

const usage = `Solo %s (beta)

  solo new <folder>   Make a new app. Add parts with --with tailwind,sqlite,login
  solo dev            Run the app of this folder, with hot reload
  solo build          Build the app of this folder as one program in bin
  solo routes         List the routes of the app of this folder
  solo doctor         Check the app of this folder and the tools on this computer
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil && ctx.Err() == nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		fmt.Printf(usage, solo.Version)
		return nil
	}
	switch args[0] {
	case "new":
		return create(args[1:])
	case "dev":
		return dev(ctx)
	case "build":
		return build(ctx)
	case "routes":
		return routes(ctx)
	case "doctor":
		return doctor(ctx)
	}
	fmt.Printf(usage, solo.Version)
	return fmt.Errorf("unknown command %q", args[0])
}

// --- new

func create(args []string) error {
	flags := flag.NewFlagSet("new", flag.ContinueOnError)
	framework := flags.String("framework", "", "folder with the source of Solo, to work on Solo itself (default: the published version)")
	with := flags.String("with", "", "parts to add, with a comma between them: tailwind, sqlite, login")
	if err := flags.Parse(args); err != nil {
		return err
	}
	folder := flags.Arg(0)
	if flags.NArg() > 1 { // flags after the folder
		if err := flags.Parse(flags.Args()[1:]); err != nil {
			return err
		}
		if flags.NArg() > 0 {
			return errors.New("give one folder name only, for example: solo new my-app")
		}
	}
	if folder == "" {
		return errors.New("give a folder name, for example: solo new my-app")
	}
	parts, err := readParts(*with)
	if err != nil {
		return err
	}
	replace, react := "", solo.Version
	if *framework != "" {
		source, err := filepath.Abs(*framework)
		if err != nil {
			return err
		}
		if _, err := os.Stat(filepath.Join(source, "react", "package.json")); err != nil {
			return fmt.Errorf("%s is not the source of Solo", source)
		}
		source = filepath.ToSlash(source)
		replace = fmt.Sprintf("\n// This uses the source of Solo on this computer.\nreplace github.com/mcnaveen/solo => %s\n", strconv.Quote(source))
		react = "file:" + source + "/react"
	}
	dir, err := filepath.Abs(folder)
	if err != nil {
		return err
	}
	name := filepath.Base(dir)
	if !regexp.MustCompile(`^[a-z][a-z0-9-]*$`).MatchString(name) {
		return errors.New("the folder name can have only small letters, numbers and dashes")
	}
	if list, err := os.ReadDir(dir); err == nil && len(list) > 0 {
		return fmt.Errorf("%s is not empty", dir)
	}
	fill := append([]string{"{{name}}", name, "{{version}}", solo.Version, "{{replace}}", replace, "{{react}}", react}, parts.fill()...)
	if err := writeApp(dir, parts, strings.NewReplacer(fill...)); err != nil {
		return err
	}
	fmt.Printf("Made %s. Next:\n\n  cd %s\n  go mod tidy\n  (cd web && pnpm install)\n  solo dev\n", name, folder)
	return nil
}

// --- dev and build

func vite(ctx context.Context, args ...string) (*exec.Cmd, error) {
	name := "vite"
	if runtime.GOOS == "windows" {
		name += ".cmd"
	}
	bin, err := filepath.Abs(filepath.Join("web", "node_modules", ".bin", name))
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(bin); err != nil {
		return nil, errors.New("web/node_modules has no vite. Run this in the folder of the app, after pnpm install in web")
	}
	cmd := command(ctx, bin, args...)
	cmd.Dir = "web"
	return cmd, nil
}

func command(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if runtime.GOOS != "windows" {
		cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
		cmd.WaitDelay = 3 * time.Second
	}
	return cmd
}

func build(ctx context.Context) error {
	web, err := vite(ctx, "build")
	if err != nil {
		return err
	}
	if err := web.Run(); err != nil {
		return err
	}
	// The program itself knows its routes. So it runs one time here, writes the types and
	// draws the static pages. These files are then in the final program.
	dist, err := filepath.Abs(filepath.Join("web", "dist"))
	if err != nil {
		return err
	}
	if err := os.RemoveAll(filepath.Join(dist, "static")); err != nil {
		return err
	}
	bin, clean, err := buildHere(ctx)
	if err != nil {
		return err
	}
	defer clean()
	client := make(chan error, 1)
	go func() { client <- compress(ctx, filepath.Join(dist, "client")) }()
	result, err := ask(ctx, bin, "build", dist)
	if failed := <-client; failed != nil {
		return failed
	}
	switch {
	case errors.Is(err, errNoRun):
		fmt.Fprintf(os.Stderr, "warning: %v\nThe build has no new types and no static pages.\n", err)
	case err != nil:
		return err
	default:
		if err := writeIfNew(typesFile, result.Types); err != nil {
			return err
		}
		if result.Drawn > 0 {
			if err := compress(ctx, filepath.Join(dist, "static")); err != nil {
				return err
			}
			fmt.Printf("Drew %d static pages\n", result.Drawn)
		}
	}

	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	out := filepath.Join("bin", filepath.Base(dir))
	if os.Getenv("GOOS") == "windows" || os.Getenv("GOOS") == "" && runtime.GOOS == "windows" {
		out += ".exe"
	}
	cmd := command(ctx, "go", "build", "-trimpath", "-ldflags=-s -w", "-o", out, ".")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if err := cmd.Run(); err != nil {
		return err
	}
	info, err := os.Stat(out)
	if err != nil {
		return err
	}
	fmt.Printf("Made %s (%.1f MB)\n", out, float64(info.Size())/1e6)
	return nil
}

func dev(ctx context.Context) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	address := free.Addr().String()
	free.Close()
	_, port, _ := net.SplitHostPort(address)
	web, err := vite(ctx, "--host", "127.0.0.1", "--port", port, "--strictPort", "--logLevel", "warn", "--clearScreen", "false")
	if err != nil {
		return err
	}
	if err := web.Start(); err != nil {
		return err
	}
	webDone := make(chan error, 1)
	go func() { webDone <- web.Wait() }()
	defer func() { stop(); <-webDone }()
	for i := 0; ; i++ {
		if res, err := http.Get("http://" + address + "/@vite/client"); err == nil {
			res.Body.Close()
			break
		}
		if i == 100 {
			return errors.New("the Vite dev server did not start")
		}
		select {
		case err := <-webDone:
			webDone <- err
			return errors.New("the Vite dev server stopped")
		case <-time.After(100 * time.Millisecond):
		}
	}

	tmp, err := os.MkdirTemp("", "solo-dev")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	types, err := filepath.Abs(typesFile)
	if err != nil {
		return err
	}
	stopApp := func() {}
	defer func() { stopApp() }()
	last := ""
	for n := 0; ; {
		if now := goFiles(); now != last {
			last = now
			n++
			bin := filepath.Join(tmp, fmt.Sprintf("app%d", n))
			if runtime.GOOS == "windows" {
				bin += ".exe"
			}
			// The old program stays when the new code has a mistake.
			if err := command(ctx, "go", "build", "-o", bin, ".").Run(); err == nil {
				stopApp()
				appCtx, cancel := context.WithCancel(ctx)
				app := command(appCtx, bin)
				app.Env = append(os.Environ(), "SOLO_DEV=http://"+address, "SOLO_TYPES="+types)
				if err := app.Start(); err != nil {
					cancel()
					return err
				}
				done := make(chan struct{})
				go func() { app.Wait(); close(done) }()
				stopApp = func() { cancel(); <-done }
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case err := <-webDone:
			webDone <- err
			return errors.New("the Vite dev server stopped")
		case <-time.After(400 * time.Millisecond):
		}
	}
}

// goFiles describes the Go source of the app. The text changes when a file changes.
func goFiles() string {
	var b strings.Builder
	filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path != "." && (path == "web" || d.Name() == "node_modules" || strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(path, ".go") || path == "go.mod" {
			if info, err := d.Info(); err == nil {
				fmt.Fprintln(&b, path, info.ModTime().UnixNano(), info.Size())
			}
		}
		return nil
	})
	return b.String()
}
