package solo

import (
	"errors"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"time"
)

// devServer connects the App to Vite in development. The browser talks only to Go, and Go
// passes the requests for scripts, styles and hot reload to Vite. Pages are drawn by the same
// engine as in production, so a problem on the server shows early.
type devServer struct {
	app   *App
	vite  string
	proxy *httputil.ReverseProxy

	mu      sync.Mutex
	version string
	current *renderer
}

var errNoViteFile = errors.New("vite has no such file")

func newDevServer(a *App) (*devServer, error) {
	target, err := url.Parse(a.opts.Dev)
	if err != nil {
		return nil, err
	}
	d := &devServer{app: a, vite: strings.TrimSuffix(a.opts.Dev, "/")}
	d.proxy = &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) { r.SetURL(target) },
		ModifyResponse: func(res *http.Response) error {
			if res.StatusCode == http.StatusNotFound {
				return errNoViteFile
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if errors.Is(err, errNoViteFile) {
				a.route(w, r) // for example a picture that a Go handler makes
				return
			}
			http.Error(w, "The Vite dev server does not answer: "+err.Error(), http.StatusBadGateway)
		},
	}
	return d, nil
}

// wants says if a request is for Vite first. Vite answers 404 for what it does not know.
func (d *devServer) wants(r *http.Request) bool {
	if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		return strings.HasPrefix(r.Header.Get("Sec-WebSocket-Protocol"), "vite-")
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	switch r.Header.Get("Sec-Fetch-Dest") {
	case "script", "style", "image", "font", "video", "audio", "manifest", "worker":
		return true
	}
	return strings.HasPrefix(r.URL.Path, "/@") || strings.HasPrefix(r.URL.Path, "/node_modules/") || r.URL.Path == "/__vite_ping"
}

func (d *devServer) head() string {
	return `<script type="module">
import RefreshRuntime from "/@react-refresh"
RefreshRuntime.injectIntoGlobalHook(window)
window.$RefreshReg$ = () => {}
window.$RefreshSig$ = () => (type) => type
window.__vite_plugin_react_preamble_installed__ = true
</script>
<script type="module" src="/@vite/client"></script>
<script type="module" src="/@solo/client"></script>
`
}

// renderer gets the newest server build from the Vite plugin.
func (d *devServer) renderer() (*renderer, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	client := http.Client{Timeout: 60 * time.Second}
	req, err := http.NewRequest(http.MethodGet, d.vite+"/@solo/ssr.js", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("If-None-Match", d.version)
	res, err := client.Do(req)
	if err != nil {
		d.app.opts.Log("solo: the Vite dev server does not answer: %v", err)
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotModified {
		return d.current, nil
	}
	body, err := io.ReadAll(res.Body)
	if err == nil && res.StatusCode != http.StatusOK {
		err = errors.New(string(body))
	}
	var next *renderer
	if err == nil {
		script, readMap := splitMap(body)
		next, err = newRenderer(script, readMap, d.app.opts)
	}
	if err != nil {
		d.app.opts.Log("solo: the server build failed, so the browser draws the pages: %v", err)
		return nil, err
	}
	d.version, d.current = res.Header.Get("ETag"), next
	return next, nil
}
