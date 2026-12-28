package solo

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/dop251/goja"
	"github.com/dop251/goja/parser"
)

const (
	maxDrawings = 500 // in the cache
	scriptName  = "ssr.js"
	maxUses     = 2000 // then an engine is replaced, so a leak in page code cannot grow forever
)

//go:embed engine.js
var engineBase string // the parts of a browser that the engine does not have

//go:embed intl.js
var engineIntl string // numbers and dates in English

type drawing struct {
	html  []byte
	until time.Time
}

// renderer runs the server build of the pages. goja is not safe for more than one
// goroutine, so there is a pool of engines.
type renderer struct {
	pages    map[string]bool
	layouts  map[string]bool // the folders with a layout.tsx, nil when the build does not say it
	timeout  time.Duration
	programs []*goja.Program
	sources  *sources
	slots    chan struct{}

	mu    sync.Mutex
	idle  []*engine
	cache map[[32]byte]drawing
}

type engine struct {
	vm   *goja.Runtime
	draw goja.Callable
	uses int
}

func newRenderer(script []byte, readMap func() []byte, opts Options) (*renderer, error) {
	base, err := goja.Compile("solo/engine.js", engineBase, true)
	if err != nil {
		return nil, err
	}
	intl, err := goja.Compile("solo/intl.js", engineIntl, true)
	if err != nil {
		return nil, err
	}
	src := &sources{script: string(script), read: readMap}
	parsed, err := goja.Parse(scriptName, src.script, parser.WithDisableSourceMaps)
	if err != nil {
		return nil, fmt.Errorf("solo: the engine cannot read the web build: %w", err)
	}
	app, err := goja.CompileAST(parsed, false)
	if err != nil {
		return nil, fmt.Errorf("solo: the engine cannot read the web build: %w", err)
	}
	n := opts.Engines
	if n <= 0 {
		n = min(max(runtime.NumCPU()/2, 1), 4)
	}
	d := &renderer{programs: []*goja.Program{base, intl, app}, sources: src, timeout: opts.Timeout, slots: make(chan struct{}, n), pages: map[string]bool{}, cache: map[[32]byte]drawing{}}
	// Start one engine now, so a broken build stops the program and not the first visitor.
	e, err := d.newEngine()
	if err != nil {
		return nil, fmt.Errorf("solo: the web build does not start on the server: %w", src.explain(err))
	}
	var names []string
	if err := e.vm.ExportTo(e.vm.Get("soloPages"), &names); err != nil {
		return nil, err
	}
	for _, name := range names {
		d.pages[name] = true
	}
	if list := e.vm.Get("soloLayouts"); list != nil {
		var folders []string
		if err := e.vm.ExportTo(list, &folders); err != nil {
			return nil, err
		}
		d.layouts = map[string]bool{}
		for _, folder := range folders {
			d.layouts[folder] = true
		}
	}
	d.idle = []*engine{e}
	return d, nil
}

var escapeText = strings.NewReplacer(`"`, "&quot;", "&", "&amp;", "'", "&#x27;", "<", "&lt;", ">", "&gt;")

func (d *renderer) newEngine() (*engine, error) {
	vm := goja.New()
	vm.SetMaxCallStackSize(5000)
	vm.Set("__soloEscape", func(c goja.FunctionCall) goja.Value {
		return vm.ToValue(escapeText.Replace(c.Argument(0).String()))
	})
	vm.Set("__soloURL", func(raw, base string) ([]string, error) {
		u, err := url.Parse(strings.TrimSpace(raw))
		if err == nil && base != "" {
			var b *url.URL
			if b, err = url.Parse(base); err == nil {
				u = b.ResolveReference(u)
			}
		}
		if err != nil || u.Scheme == "" {
			return nil, errors.New("Invalid URL")
		}
		user, password := "", ""
		if u.User != nil {
			user = u.User.Username()
			password, _ = u.User.Password()
		}
		path := u.EscapedPath()
		if u.Opaque != "" {
			path = u.Opaque
		} else if path == "" {
			path = "/"
		}
		return []string{u.Scheme + ":", strings.ToLower(u.Hostname()), u.Port(), path, u.RawQuery, u.EscapedFragment(), user, password}, nil
	})
	for _, p := range d.programs {
		timer := time.AfterFunc(10*time.Second, func() { vm.Interrupt("too slow") })
		_, err := vm.RunProgram(p)
		timer.Stop()
		if err != nil {
			return nil, err
		}
	}
	vm.ClearInterrupt()
	draw, ok := goja.AssertFunction(vm.Get("soloRender"))
	if !ok {
		return nil, errors.New("the web build has no soloRender, is the solo plugin in vite.config.ts?")
	}
	return &engine{vm: vm, draw: draw}, nil
}

func (d *renderer) render(v view, keep time.Duration) ([]byte, error) {
	around, err := json.Marshal(v.extra)
	if err != nil {
		return nil, err
	}
	var key [32]byte
	if keep > 0 {
		key = sha256.Sum256([]byte(v.Component + "\x00" + v.URL + "\x00" + string(v.Props) + "\x00" + string(around)))
		if html := d.cached(key); html != nil {
			return html, nil
		}
	}
	wait := time.NewTimer(d.timeout)
	defer wait.Stop()
	select {
	case d.slots <- struct{}{}:
		defer func() { <-d.slots }()
	case <-wait.C:
		return nil, errors.New("all engines are busy")
	}
	if keep > 0 {
		if html := d.cached(key); html != nil { // another request drew it during the wait
			return html, nil
		}
	}
	html, err := d.run(v, string(around))
	if err != nil || keep <= 0 {
		return html, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.cache) >= maxDrawings {
		for k, c := range d.cache {
			if time.Now().After(c.until) {
				delete(d.cache, k)
			}
		}
		if len(d.cache) >= maxDrawings {
			clear(d.cache)
		}
	}
	d.cache[key] = drawing{html, time.Now().Add(keep)}
	return html, nil
}

func (d *renderer) cached(key [32]byte) []byte {
	d.mu.Lock()
	defer d.mu.Unlock()
	if c, ok := d.cache[key]; ok && time.Now().Before(c.until) {
		return c.html
	}
	return nil
}

func (d *renderer) run(v view, around string) (html []byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("the engine stopped: %v", r)
		}
	}()
	d.mu.Lock()
	var e *engine
	if n := len(d.idle); n > 0 {
		e, d.idle = d.idle[n-1], d.idle[:n-1]
	}
	d.mu.Unlock()
	if e == nil {
		if e, err = d.newEngine(); err != nil {
			return nil, err
		}
	}
	timer := time.AfterFunc(d.timeout, func() { e.vm.Interrupt("the page took too long") })
	result, err := e.draw(goja.Undefined(), e.vm.ToValue(v.Component), e.vm.ToValue(v.URL), e.vm.ToValue(string(v.Props)), e.vm.ToValue(around))
	inTime := timer.Stop()
	if err != nil {
		return nil, d.sources.explain(err) // the state of this engine is not known, so it is not used again
	}
	html = []byte(result.String())
	if e.uses++; inTime && e.uses < maxUses {
		d.mu.Lock()
		d.idle = append(d.idle, e)
		d.mu.Unlock()
	}
	return html, nil
}
