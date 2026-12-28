package solo

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// The solo command runs the program of the app with these variables. Then Serve does one task
// and stops the program.
const (
	taskVariable  = "SOLO_TASK"  // routes or build
	outVariable   = "SOLO_OUT"   // the file for the result
	distVariable  = "SOLO_DIST"  // the folder of the web build
	typesVariable = "SOLO_TYPES" // the TypeScript file that "solo dev" keeps new
)

type taskResult struct {
	Started bool     `json:"started"`
	Done    bool     `json:"done"`
	Error   string   `json:"error,omitempty"`
	Types   string   `json:"types,omitempty"`
	Routes  []route  `json:"routes,omitempty"`
	Statics []string `json:"statics,omitempty"`
	Drawn   int      `json:"drawn,omitempty"`
}

// Run starts the server, for example at "127.0.0.1:3000". It returns after Ctrl+C or SIGTERM,
// when the open requests are complete. The commands "solo build" and "solo routes" also need
// Run or Serve, because they start the program to read its routes. Call it after all routes.
func (a *App) Run(addr string) error {
	return a.Serve(&http.Server{Addr: addr, ReadHeaderTimeout: 10 * time.Second})
}

// Serve is the same as Run for your own http.Server, for example with middleware as its Handler.
// Without a Handler, the server uses the App. With a TLSConfig, it uses HTTPS.
func (a *App) Serve(server *http.Server) error {
	if a.task != "" {
		os.Exit(a.runTask())
	}
	if file := os.Getenv(typesVariable); a.dev != nil && file != "" {
		if err := writeTypes(file, a.typeScript()); err != nil {
			a.opts.Log("solo: cannot write the types: %v", err)
		}
	}
	if server.Handler == nil {
		server.Handler = a
	}
	server.RegisterOnShutdown(a.hub.close)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	addr := server.Addr
	if addr == "" {
		addr = ":http"
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	failed := make(chan error, 1)
	go func() {
		if server.TLSConfig != nil {
			failed <- server.ServeTLS(listener, "", "")
			return
		}
		failed <- server.Serve(listener)
	}()
	scheme := "http"
	if server.TLSConfig != nil {
		scheme = "https"
	}
	a.opts.Log("open %s://%s", scheme, listener.Addr())
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	stop() // a second Ctrl+C stops the program at once
	wait := 10 * time.Second
	if a.dev != nil {
		wait = time.Second
	}
	end, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	if err := server.Shutdown(end); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return nil
}

// writeTypes does not touch a file that is correct already, so Vite does not see a change.
func writeTypes(file, text string) error {
	if old, err := os.ReadFile(file); err == nil && string(old) == text {
		return nil
	}
	return os.WriteFile(file, []byte(text), 0o644)
}

func (a *App) runTask() int {
	out := os.Getenv(outVariable)
	save := func(r taskResult) error {
		data, err := json.Marshal(r)
		if err != nil {
			return err
		}
		if err := os.WriteFile(out+".tmp", data, 0o644); err != nil {
			return err
		}
		return os.Rename(out+".tmp", out) // the solo command never reads half a file
	}
	result := taskResult{Started: true, Types: a.typeScript(), Routes: a.routes, Statics: a.statics}
	if err := save(result); err != nil {
		a.opts.Log("solo: %v", err)
		return 1
	}
	if a.task == "build" {
		drawn, err := a.writeStatic(os.Getenv(distVariable))
		if err != nil {
			result.Error = err.Error()
		}
		result.Drawn = drawn
	}
	result.Done = true
	if err := save(result); err != nil {
		a.opts.Log("solo: %v", err)
		return 1
	}
	return 0
}
