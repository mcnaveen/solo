package solo

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
)

// staticPages is the file static/pages.json in the web build.
type staticPages struct {
	Build string                `json:"build"`
	Pages map[string]staticPage `json:"pages"`
}

type staticPage struct {
	File string `json:"file"` // without .html or .json
	Tag  string `json:"tag"`
}

// Static makes "solo build" draw these addresses one time, for example "/about" or "/docs/start".
// The program then sends the ready page, and the loaders do not run. So the page is the same for
// all visitors until the next build, and Shared and Layout see a visitor without cookies.
// An address with a query is still drawn for each request.
func (a *App) Static(addresses ...string) {
	for _, address := range addresses {
		u, err := url.Parse(address)
		if err != nil || u.Host != "" || u.RawQuery != "" || u.Fragment != "" || address == "" || address[0] != '/' {
			panic("solo: " + address + " is not the address of a static page")
		}
	}
	a.statics = append(a.statics, addresses...)
}

func (a *App) loadStatic(dist fs.FS) error {
	data, err := fs.ReadFile(dist, "static/pages.json")
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var list staticPages
	if err := json.Unmarshal(data, &list); err != nil {
		return fmt.Errorf("solo: static/pages.json: %w", err)
	}
	if list.Build != a.build { // the pages are from an older web build
		return nil
	}
	a.ready = list.Pages
	a.readyFiles, err = fs.Sub(dist, "static")
	return err
}

// sendStatic answers with a page from the build. It returns false when there is none.
func (a *App) sendStatic(w http.ResponseWriter, r *http.Request) bool {
	page, ok := a.ready[r.URL.Path]
	if !ok || r.URL.RawQuery != "" || r.Method != http.MethodGet && r.Method != http.MethodHead || hasPageCookies(r) {
		return false
	}
	h := w.Header()
	h.Add("Vary", navHeader)
	if r.Header.Get(navHeader) != "" {
		h.Set(navHeader, "1")
		h.Set("Cache-Control", "no-store")
		send(w, r, a.readyFiles, page.File+".json", "application/json", page.Tag+"-json")
		return true
	}
	h.Set("Cache-Control", "no-cache")
	send(w, r, a.readyFiles, page.File+".html", "text/html; charset=utf-8", page.Tag)
	return true
}

// answer keeps a response in memory.
type answer struct {
	header http.Header
	status int
	body   []byte
}

func (w *answer) Header() http.Header { return w.header }
func (w *answer) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
}
func (w *answer) Write(data []byte) (int, error) {
	w.WriteHeader(http.StatusOK)
	w.body = append(w.body, data...)
	return len(data), nil
}

// ask draws one address. It returns the HTML, and the JSON for a link from the same data.
func (a *App) ask(address string) (html, data []byte, err error) {
	r, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		return nil, nil, err
	}
	r.RequestURI, r.Host, r.RemoteAddr = address, "localhost", "127.0.0.1:0"
	w := &answer{header: http.Header{}}
	a.route(w, r)
	switch {
	case w.status != http.StatusOK:
		return nil, nil, fmt.Errorf("the static page %s has the status %d", address, w.status)
	case w.header.Get("Set-Cookie") != "":
		return nil, nil, fmt.Errorf("the static page %s sets a cookie", address)
	case w.header.Get("X-Solo-Render") != "":
		return nil, nil, fmt.Errorf("the static page %s cannot be drawn on the server", address)
	}
	_, rest, ok := bytes.Cut(w.body, []byte(dataStart))
	data, _, end := bytes.Cut(rest, []byte("</script>"))
	var v view
	if !ok || !end || json.Unmarshal(data, &v) != nil {
		return nil, nil, fmt.Errorf("the address %s is not a page", address)
	}
	v.Files = a.assets.files(v.Component)
	data, err = json.Marshal(v)
	return w.body, data, err
}

// writeStatic draws the static pages into the folder static of the web build.
func (a *App) writeStatic(dist string) (int, error) {
	dir := filepath.Join(dist, "static")
	if err := os.RemoveAll(dir); err != nil {
		return 0, err
	}
	if len(a.statics) == 0 {
		return 0, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}
	list := staticPages{Build: a.build, Pages: map[string]staticPage{}}
	for _, address := range a.statics {
		u, err := url.Parse(address)
		if err != nil {
			return 0, err
		}
		if _, ok := list.Pages[u.Path]; ok {
			continue
		}
		html, data, err := a.ask(address)
		if err != nil {
			return 0, err
		}
		sum := sha256.Sum256(append(append([]byte{}, html...), data...))
		page := staticPage{File: strconv.Itoa(len(list.Pages)), Tag: hex.EncodeToString(sum[:8])}
		for ext, body := range map[string][]byte{".html": html, ".json": data} {
			if err := os.WriteFile(filepath.Join(dir, page.File+ext), body, 0o644); err != nil {
				return 0, err
			}
		}
		list.Pages[u.Path] = page
	}
	data, err := json.Marshal(list)
	if err != nil {
		return 0, err
	}
	return len(list.Pages), os.WriteFile(filepath.Join(dir, "pages.json"), data, 0o644)
}
