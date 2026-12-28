// Package solo serves React pages from one Go program. Go owns the routes and the data.
// React draws the pages, first on the server inside the Go process, then in the browser.
//
// This is beta software. The API can change before version 1.
package solo

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"os"
	"reflect"
	"strings"
	"time"
)

// Version of the framework.
const Version = "0.1.0-beta.2"

// Options changes how an App works. The zero value is good for most apps.
type Options struct {
	// Lang is the language of the pages, for <html lang>. The default is "en".
	Lang string
	// Dev is the address of the Vite dev server. The default is the variable SOLO_DEV,
	// which "solo dev" sets. When it is empty, the App serves the built files.
	Dev string
	// Timeout is the longest time to draw one page. The default is 2 seconds.
	Timeout time.Duration
	// Engines is how many pages are drawn at the same time. The default is half of the
	// processors, but not more than 4. Each engine holds its own copy of the page code.
	Engines int
	// TrustedOrigins can send forms to this app from another site, for example
	// "https://admin.example.com". All other cross-site POST requests are refused.
	TrustedOrigins []string
	// Head is HTML for the <head> of every page, for example an icon.
	Head template.HTML
	// Log gets errors. The default is log.Printf.
	Log func(format string, args ...any)
}

// Page is what a route gives to React.
type Page struct {
	// Props are the props of the component. They must become a JSON object, and the visitor
	// can read all of them in the page source, so never put secrets here.
	Props any

	Title       string
	Description string
	Canonical   string // full address of the page
	Image       string // full address of the picture for social media
	NoIndex     bool   // hide the page from search engines

	// Status is the HTTP status. The default is 200.
	Status int
	// Header is added to the response, for example a cookie.
	Header http.Header
	// Cache keeps the drawn HTML for this time. The key has the address and all props, so
	// a visitor never gets the data of another visitor, and new data shows at once.
	Cache time.Duration
}

// Loader gets the data for one request.
type Loader func(r *http.Request) (Page, error)

// ErrNotFound makes a loader show the page "404".
var ErrNotFound = errors.New("not found")

type redirect struct{ to string }

func (r redirect) Error() string { return "redirect to " + r.to }

// Redirect makes a loader send the visitor to another address. Do not give it an address
// that comes from a visitor.
func Redirect(to string) error { return redirect{to} }

// App is an http.Handler.
type App struct {
	opts   Options
	mux    *http.ServeMux
	cross  *http.CrossOriginProtection
	static fs.FS
	files  map[string]bool
	assets manifest
	build  string
	draw   *renderer
	dev    *devServer
	hub    *hub

	routes     []route
	layouts    map[string]anyLoader // the key is the folder
	shared     anyLoader
	sharedType reflect.Type

	statics    []string              // what "solo build" draws
	ready      map[string]staticPage // what it drew
	readyFiles fs.FS
	task       string
}

// New makes an App from the folder that "vite build" wrote. It has the folders client and ssr.
func New(dist fs.FS, opts Options) (*App, error) {
	if opts.Lang == "" {
		opts.Lang = "en"
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 2 * time.Second
	}
	if opts.Log == nil {
		opts.Log = log.Printf
	}
	if opts.Dev == "" {
		opts.Dev = os.Getenv("SOLO_DEV")
	}
	a := &App{opts: opts, mux: http.NewServeMux(), cross: http.NewCrossOriginProtection(), files: map[string]bool{},
		hub: newHub(), layouts: map[string]anyLoader{}, task: os.Getenv(taskVariable)}
	for _, origin := range opts.TrustedOrigins {
		if err := a.cross.AddTrustedOrigin(origin); err != nil {
			return nil, err
		}
	}
	switch a.task {
	case "routes":
		return a, nil // it needs no web build
	case "build":
		return a, a.load(os.DirFS(os.Getenv(distVariable)))
	}
	if opts.Dev != "" {
		var err error
		a.build = "dev"
		a.dev, err = newDevServer(a)
		return a, err
	}
	return a, a.load(dist)
}

func (a *App) load(dist fs.FS) error {
	const help = "solo: run the web build first: %w"
	script, err := fs.ReadFile(dist, "ssr/ssr.js")
	if err != nil {
		return fmt.Errorf(help, err)
	}
	list, err := fs.ReadFile(dist, "client/.vite/manifest.json")
	if err != nil {
		return fmt.Errorf(help, err)
	}
	if err := json.Unmarshal(list, &a.assets); err != nil {
		return fmt.Errorf("solo: manifest: %w", err)
	}
	if a.static, err = fs.Sub(dist, "client"); err != nil {
		return err
	}
	err = fs.WalkDir(a.static, ".", func(name string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && !strings.HasPrefix(name, ".") {
			a.files["/"+name] = true
		}
		return err
	})
	if err != nil {
		return err
	}
	sum := sha256.Sum256(append(list, script...))
	a.build = hex.EncodeToString(sum[:8])
	readMap := func() []byte { // it is not there when the app has an older web package
		data, _ := fs.ReadFile(dist, "ssr/ssr.js.map")
		return data
	}
	if a.draw, err = newRenderer(script, readMap, a.opts); err != nil || a.task != "" {
		return err
	}
	return a.loadStatic(dist)
}

// Page adds a route. The pattern is the same as for http.ServeMux, for example "/posts/{id}".
// Only GET and HEAD requests come here. The component is a file name in web/pages without
// ".tsx". Each layout.tsx in the folders of the component goes around it and gets the same
// props. Like ServeMux, Page panics on a mistake, here also when the file does not exist.
func (a *App) Page(pattern, component string, load Loader) { a.page(pattern, component, nil, load) }

// Handle adds a normal Go handler, for example for an API. The pattern is the same as for
// http.ServeMux, for example "POST /posts".
func (a *App) Handle(pattern string, h http.Handler) {
	a.routes = append(a.routes, route{Kind: "handler", Pattern: pattern})
	a.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		// A <Link> gets its page early. A handler can do work or change data, so it does not run then.
		if r.Header.Get(prefetchHeader) != "" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		h.ServeHTTP(w, r)
	})
}

// HandleFunc is the same as Handle, for a function.
func (a *App) HandleFunc(pattern string, h http.HandlerFunc) { a.Handle(pattern, h) }

func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if err := a.cross.Check(r); err != nil {
		http.Error(w, "This request came from another site.", http.StatusForbidden)
		return
	}
	if r.URL.Path == livePath && r.Method == http.MethodGet {
		a.hub.ServeHTTP(w, r)
		return
	}
	if a.dev != nil && a.dev.wants(r) {
		a.dev.proxy.ServeHTTP(w, r)
		return
	}
	if (r.Method == http.MethodGet || r.Method == http.MethodHead) && a.files[r.URL.Path] {
		a.file(w, r)
		return
	}
	if a.sendStatic(w, r) {
		return
	}
	a.route(w, r)
}

func (a *App) route(w http.ResponseWriter, r *http.Request) {
	_, pattern := a.mux.Handler(r)
	if pattern == "" && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
		a.fail(w, r, ErrNotFound)
		return
	}
	a.mux.ServeHTTP(w, r)
}

// fail shows the page "404" or "500". The visitor never sees the text of the error.
func (a *App) fail(w http.ResponseWriter, r *http.Request, err error) {
	if to := (redirect{}); errors.As(err, &to) {
		w.Header().Add("Vary", navHeader)
		http.Redirect(w, r, to.to, http.StatusSeeOther)
		return
	}
	component, p := "500", Page{Title: "Something went wrong", Status: 500, NoIndex: true}
	if errors.Is(err, ErrNotFound) {
		component, p = "404", Page{Title: "Page not found", Status: 404, NoIndex: true}
	} else {
		a.opts.Log("solo: %s %s: %v", r.Method, r.URL.Path, err)
	}
	draw, _ := a.renderer()
	if draw == nil || !draw.pages[component] {
		http.Error(w, p.Title, p.Status)
		return
	}
	x, broken := a.around(r, component)
	if broken != nil { // the page needs this data, so it cannot show
		if !errors.As(broken, &redirect{}) && !errors.Is(broken, ErrNotFound) && broken.Error() != err.Error() {
			a.opts.Log("solo: %s %s: %v", r.Method, r.URL.Path, broken)
		}
		http.Error(w, p.Title, p.Status)
		return
	}
	if p.Status != 500 {
		err = nil
	}
	a.write(w, r, component, p, x, err)
}

// renderer returns an error when the page code is broken, which can only happen in development.
func (a *App) renderer() (*renderer, error) {
	if a.dev != nil {
		return a.dev.renderer()
	}
	return a.draw, nil
}
