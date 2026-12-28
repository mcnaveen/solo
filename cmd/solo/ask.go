package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"text/tabwriter"
	"time"
)

var typesFile = filepath.Join("web", "solo.gen.ts")

var errNoRun = errors.New("the program did not come to app.Run")

type routeLine struct {
	Kind, Pattern, Component, Props string
}

// answer is what the program of the app writes. See serve.go of the framework.
type answer struct {
	Started, Done bool
	Error, Types  string
	Routes        []routeLine
	Statics       []string
	Drawn         int
}

// buildHere builds the app for this computer, also when GOOS is for another one.
func buildHere(ctx context.Context) (bin string, clean func(), err error) {
	tmp, err := os.MkdirTemp("", "solo-app")
	if err != nil {
		return "", nil, err
	}
	clean = func() { os.RemoveAll(tmp) }
	bin = filepath.Join(tmp, "app")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	cmd := command(ctx, "go", "build", "-o", bin, ".")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+runtime.GOOS, "GOARCH="+runtime.GOARCH)
	if err := cmd.Run(); err != nil {
		clean()
		return "", nil, err
	}
	return bin, clean, nil
}

// ask runs the program of the app for one task. app.Run does the task and stops the program.
func ask(ctx context.Context, bin, task, dist string) (answer, error) {
	var result answer
	out := filepath.Join(filepath.Dir(bin), "answer.json")
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	var text bytes.Buffer
	cmd := exec.CommandContext(ctx, bin)
	cmd.Env = append(os.Environ(), "SOLO_TASK="+task, "SOLO_OUT="+out, "SOLO_DIST="+dist)
	cmd.Stdout, cmd.Stderr = &text, &text
	if err := cmd.Start(); err != nil {
		return result, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	read := func() bool {
		data, err := os.ReadFile(out)
		return err == nil && json.Unmarshal(data, &result) == nil
	}
	late := time.After(15 * time.Second)
	for {
		select {
		case <-done:
			read()
			if result.Error != "" {
				return result, errors.New(strings.TrimSpace(result.Error + "\n" + text.String()))
			}
			if !result.Started {
				return result, fmt.Errorf("%w. It stopped with this text:\n%s", errNoRun, strings.TrimSpace(text.String()))
			}
			if !result.Done {
				return result, fmt.Errorf("the program stopped too early:\n%s", strings.TrimSpace(text.String()))
			}
			return result, nil
		case <-late:
			if !read() {
				stop()
				<-done
				return result, fmt.Errorf("%w in 15 seconds. End main with app.Run(addr) or app.Serve(server)", errNoRun)
			}
		}
	}
}

// compress makes .br and .gz copies with the zlib of Node.js.
func compress(ctx context.Context, dir string) error {
	script := filepath.Join("web", "node_modules", "@mcnaveen", "solo", "compress.js")
	if _, err := os.Stat(script); err != nil {
		fmt.Fprintln(os.Stderr, "warning: the package @mcnaveen/solo in web is too old, so the files are not compressed")
		return nil
	}
	return command(ctx, "node", script, dir).Run()
}

func writeIfNew(file, text string) error {
	if old, err := os.ReadFile(file); err == nil && string(old) == text {
		return nil
	}
	return os.WriteFile(file, []byte(text), 0o644)
}

func askRoutes(ctx context.Context) (answer, error) {
	if _, err := os.Stat("go.mod"); err != nil {
		return answer{}, errors.New("this folder has no go.mod. Run this in the folder of the app")
	}
	bin, clean, err := buildHere(ctx)
	if err != nil {
		return answer{}, err
	}
	defer clean()
	return ask(ctx, bin, "routes", "")
}

func routes(ctx context.Context) error {
	result, err := askRoutes(ctx)
	if err != nil {
		return err
	}
	static := map[string]bool{}
	for _, address := range result.Statics {
		static[address] = true
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "KIND\tADDRESS\tFILE\tPROPS")
	for _, r := range result.Routes {
		file := ""
		switch r.Kind {
		case "page":
			file = "web/pages/" + r.Component + ".tsx"
			if static[r.Pattern] {
				r.Kind = "static"
				delete(static, r.Pattern)
			}
		case "layout":
			file = "web/pages/" + strings.TrimPrefix(r.Component+"/layout.tsx", "/")
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", r.Kind, r.Pattern, file, r.Props)
	}
	for _, address := range result.Statics { // the ones from a pattern, for example /docs/{name}
		if static[address] {
			fmt.Fprintf(w, "static\t%s\t\t\n", address)
		}
	}
	return w.Flush()
}
