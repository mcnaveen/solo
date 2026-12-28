package solo

import (
	"bytes"
	"encoding/json"
	"html"
	"net/http"
	"strconv"
	"strings"
)

// The browser sends this header when a visitor follows a <Link>. The answer is JSON.
const navHeader = "X-Solo"

// The browser also sends this header when it gets a page before the visitor clicks.
const prefetchHeader = "X-Solo-Prefetch"

const dataStart = `<script type="application/json" id="solo-data">`

// view is the data that the browser needs to draw a page.
type view struct {
	Component string          `json:"component"`
	URL       string          `json:"url"`
	Title     string          `json:"title"`
	Build     string          `json:"build"`
	Props     json.RawMessage `json:"props"`
	extra
	Files []string `json:"files,omitempty"` // the code of the page, only for a prefetch
}

// write sends a page. In development, the error of a loader shows over the page.
func (a *App) write(w http.ResponseWriter, r *http.Request, component string, p Page, x extra, failed error) {
	used := takeCookies(r, &x)
	props, err := object(p.Props)
	var data []byte
	v := view{Component: component, URL: r.URL.RequestURI(), Title: p.Title, Build: a.build, Props: props, extra: x}
	if r.Header.Get(prefetchHeader) != "" && a.dev == nil {
		v.Files = a.assets.files(component)
	}
	if err == nil {
		data, err = json.Marshal(v)
	}
	if err != nil {
		a.opts.Log("solo: %s: %s: %v", r.URL.Path, component, err)
		http.Error(w, "Something went wrong", http.StatusInternalServerError)
		return
	}
	if p.Status == 0 {
		p.Status = http.StatusOK
	}
	h := w.Header()
	h.Set("Cache-Control", "private, no-cache")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Add("Vary", navHeader)
	var body []byte
	if r.Header.Get(navHeader) != "" {
		h.Set("Content-Type", "application/json")
		h.Set("Cache-Control", "no-store") // so the back button never shows JSON
		h.Set(navHeader, "1")
		body = data
	} else {
		h.Set("Content-Type", "text/html; charset=utf-8")
		var drawn []byte
		draw, broken := a.renderer()
		if draw != nil {
			if drawn, err = draw.render(v, p.Cache); err != nil {
				// The browser draws the page instead, so the visitor still gets it.
				a.opts.Log("solo: cannot draw %s for %s on the server: %v", component, r.URL.Path, err)
				h.Set("X-Solo-Render", "browser")
				broken = err
			}
		}
		if failed == nil {
			failed = broken
		}
		body = a.document(component, p, drawn, data, failed)
	}
	for key, values := range p.Header {
		h[http.CanonicalHeaderKey(key)] = append([]string(nil), values...)
	}
	for _, name := range used {
		http.SetCookie(w, &http.Cookie{Name: name, Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	}
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(p.Status)
	if r.Method != http.MethodHead {
		w.Write(body)
	}
}

func (a *App) document(component string, p Page, drawn, data []byte, failed error) []byte {
	var b bytes.Buffer
	tag := func(parts ...string) { // text, value, text, value, ...
		for i, s := range parts {
			if i%2 == 1 {
				s = html.EscapeString(s)
			}
			b.WriteString(s)
		}
		b.WriteByte('\n')
	}
	tag(`<!doctype html><html lang="`, a.opts.Lang, `"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">`)
	tag(`<title>`, p.Title, `</title>`)
	if p.Title != "" {
		tag(`<meta property="og:title" content="`, p.Title, `">`)
	}
	if p.Description != "" {
		tag(`<meta name="description" content="`, p.Description, `"><meta property="og:description" content="`, p.Description, `">`)
	}
	if p.Canonical != "" {
		tag(`<link rel="canonical" href="`, p.Canonical, `"><meta property="og:url" content="`, p.Canonical, `">`)
	}
	if p.Image != "" {
		tag(`<meta property="og:image" content="`, p.Image, `"><meta name="twitter:card" content="summary_large_image">`)
	}
	if p.NoIndex {
		tag(`<meta name="robots" content="noindex">`)
	}
	b.WriteString(string(a.opts.Head))
	if a.dev != nil {
		b.WriteString(a.dev.head())
	} else {
		styles, scripts := a.assets.forPage(component)
		for _, s := range styles {
			tag(`<link rel="stylesheet" href="/`, s, `">`)
		}
		for i, s := range scripts {
			if i == 0 {
				tag(`<script type="module" src="/`, s, `"></script>`)
			} else {
				tag(`<link rel="modulepreload" href="/`, s, `">`)
			}
		}
	}
	b.WriteString(`</head><body><div id="solo-root">`)
	b.Write(drawn)
	b.WriteString("</div>" + dataStart)
	b.Write(data)
	b.WriteString("</script>")
	if a.dev != nil {
		b.WriteString(overlay(failed))
	}
	b.WriteString("</body></html>\n")
	return b.Bytes()
}

// manifest is the list of built files that Vite writes.
type manifest map[string]struct {
	File    string   `json:"file"`
	IsEntry bool     `json:"isEntry"`
	CSS     []string `json:"css"`
	Imports []string `json:"imports"`
}

func (m manifest) files(component string) []string {
	styles, scripts := m.forPage(component)
	return append(styles, scripts...)
}

// forPage returns the styles and scripts of one page. The first script starts the app.
func (m manifest) forPage(component string) (styles, scripts []string) {
	seen := map[string]bool{}
	var add func(key string)
	add = func(key string) {
		c, ok := m[key]
		if !ok || seen[key] {
			return
		}
		seen[key] = true
		if strings.HasSuffix(c.File, ".js") {
			scripts = append(scripts, c.File)
		}
		for _, i := range c.Imports {
			add(i)
		}
		for _, s := range c.CSS {
			if !seen[s] {
				seen[s] = true
				styles = append(styles, s)
			}
		}
	}
	for key, c := range m {
		if c.IsEntry {
			add(key)
		}
	}
	add("pages/layout.tsx")
	// The layouts come first, so the styles of the page win.
	for i, c := range component {
		if c == '/' {
			add("pages/" + component[:i] + "/layout.tsx")
		}
	}
	add("pages/" + component + ".tsx")
	return styles, scripts
}
