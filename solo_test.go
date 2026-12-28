package solo

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"
)

const fakeBuild = `
globalThis.soloPages = ["home", "404", "500", "broken", "slow", "deep", "docs/guide/start"]
let count = 0
globalThis.soloRender = (component, url, props) => {
  props = JSON.parse(props)
  if (component === "broken") throw new Error("page mistake")
  if (component === "slow") for (;;) {}
  if (component === "deep") { const f = () => f() + 1; f() }
  return "<p>" + component + " " + __soloEscape(props.name || "") + " " + ++count + "</p>"
}`

type logs struct {
	mu   sync.Mutex
	text string
}

func (l *logs) add(f string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.text += fmt.Sprintf(f, args...) + "\n"
}

func (l *logs) has(s string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Contains(l.text, s)
}

func newTest(t *testing.T, script string) (*App, *logs) {
	t.Helper()
	l := &logs{}
	a, err := New(fstest.MapFS{
		"ssr/ssr.js": {Data: []byte(script)},
		"client/.vite/manifest.json": {Data: []byte(`{
			"client.ts": {"file": "assets/client-1.js", "isEntry": true, "imports": ["_react.js"], "css": ["assets/app-1.css"]},
			"_react.js": {"file": "assets/react-1.js"},
			"pages/home.tsx": {"file": "assets/home-1.js", "imports": ["_react.js"], "css": ["assets/home-1.css"]},
			"pages/layout.tsx": {"file": "assets/root-1.js", "css": ["assets/root-1.css"]},
			"pages/docs/layout.tsx": {"file": "assets/docs-1.js", "css": ["assets/docs-1.css"]},
			"pages/docs/guide/start.tsx": {"file": "assets/start-1.js", "css": ["assets/start-1.css"]},
			"pages/other/layout.tsx": {"file": "assets/other-1.js"},
			"pages/note.tsx": {"file": "assets/note-1.js"}}`)},
		"client/assets/client-1.js": {Data: []byte("client")},
		"client/robots.txt":         {Data: []byte("robots")},
	}, Options{Timeout: 200 * time.Millisecond, Engines: 2, Log: l.add})
	if err != nil {
		t.Fatal(err)
	}
	return a, l
}

func props(p any) Loader {
	return func(*http.Request) (Page, error) { return Page{Props: p, Title: "T"}, nil }
}

func get(a http.Handler, path string, header ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", path, nil)
	for i := 0; i < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	return w
}

func want(t *testing.T, w *httptest.ResponseRecorder, code int, parts ...string) {
	t.Helper()
	if w.Code != code {
		t.Fatalf("got %d, want %d: %s", w.Code, code, w.Body)
	}
	for _, p := range parts {
		if !strings.Contains(w.Body.String(), p) {
			t.Errorf("missing %q in %s", p, w.Body)
		}
	}
}

func TestDocument(t *testing.T) {
	a, _ := newTest(t, fakeBuild)
	a.Page("/", "home", func(r *http.Request) (Page, error) {
		return Page{Title: `<b>"Hi"</b>`, Description: "</script>", Canonical: "https://x.test/?a=1&b=2", NoIndex: true, Status: 201,
			Header: http.Header{"set-cookie": {"a=1", "b=2"}}, Props: map[string]string{"name": "</script><script>alert(1)</script>"}}, nil
	})
	w := get(a, "/?q=1")
	want(t, w, 201, "<p>home &lt;/script&gt;", "<title>&lt;b&gt;&#34;Hi&#34;&lt;/b&gt;</title>", `href="https://x.test/?a=1&amp;b=2"`, `content="noindex"`,
		`<script type="module" src="/assets/client-1.js">`, `modulepreload" href="/assets/react-1.js"`, `modulepreload" href="/assets/home-1.js"`,
		`stylesheet" href="/assets/app-1.css"`, `stylesheet" href="/assets/home-1.css"`, `"url":"/?q=1"`)
	body := w.Body.String()
	if strings.Contains(body, "<script>alert") || strings.Contains(body, "note-1.js") {
		t.Error("the page has code that it must not have")
	}
	if len(w.Header().Values("Set-Cookie")) != 2 {
		t.Error("cookies are lost")
	}
}

func TestLayoutFiles(t *testing.T) {
	a, _ := newTest(t, fakeBuild)
	styles, scripts := a.assets.forPage("docs/guide/start") // docs/guide has no layout
	if got := strings.Join(styles, " "); got != "assets/app-1.css assets/root-1.css assets/docs-1.css assets/start-1.css" {
		t.Errorf("wrong styles or order: %s", got)
	}
	if got := strings.Join(scripts, " "); got != "assets/client-1.js assets/react-1.js assets/root-1.js assets/docs-1.js assets/start-1.js" {
		t.Errorf("wrong scripts or order: %s", got)
	}
	for _, name := range []string{"layout", "docs/layout"} {
		func() {
			defer func() {
				if r := recover(); r == nil || !strings.Contains(fmt.Sprint(r), "is a layout") {
					t.Errorf("%s as a page: %v", name, r)
				}
			}()
			a.Page("/x", name, props(nil))
		}()
	}
}

func TestNavigationAndStatus(t *testing.T) {
	a, l := newTest(t, fakeBuild)
	a.Page("/", "home", props(map[string]string{"name": "Ann"}))
	a.Page("/gone", "home", func(*http.Request) (Page, error) { return Page{}, fmt.Errorf("wrapped: %w", ErrNotFound) })
	a.Page("/move", "home", func(*http.Request) (Page, error) { return Page{}, Redirect("/") })
	a.Page("/fail", "home", func(*http.Request) (Page, error) { return Page{}, errors.New("secret reason") })
	a.Page("/list", "home", props([]int{1}))
	a.HandleFunc("POST /save", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })

	w := get(a, "/", "X-Solo", "1")
	want(t, w, 200)
	var v view
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || v.Component != "home" || v.Title != "T" || string(v.Props) != `{"name":"Ann"}` {
		t.Errorf("wrong JSON: %s", w.Body)
	}
	if w.Header().Get("Vary") != "X-Solo" || w.Header().Get("Cache-Control") != "no-store" {
		t.Error("a cache can mix the JSON and the page")
	}
	want(t, get(a, "/gone"), 404, "<p>404")
	want(t, get(a, "/nothing/here"), 404, "<p>404")
	if w := get(a, "/move"); w.Code != 303 || w.Header().Get("Location") != "/" {
		t.Errorf("wrong redirect %d", w.Code)
	}
	w = get(a, "/fail")
	want(t, w, 500, "<p>500")
	if strings.Contains(w.Body.String(), "secret") || !l.has("secret reason") {
		t.Error("the reason must be in the log and not in the page")
	}
	want(t, get(a, "/list"), 500)

	for origin, code := range map[string]int{"": 204, "same-origin": 204, "cross-site": 403} {
		r := httptest.NewRequest("POST", "/save", nil)
		if origin != "" {
			r.Header.Set("Sec-Fetch-Site", origin)
		}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if w.Code != code {
			t.Errorf("POST from %q: %d, want %d", origin, w.Code, code)
		}
	}
	r := httptest.NewRequest("POST", "/", nil)
	w = httptest.NewRecorder()
	if a.ServeHTTP(w, r); w.Code != 405 {
		t.Errorf("POST to a page: %d", w.Code)
	}
	r = httptest.NewRequest("HEAD", "/", nil)
	w = httptest.NewRecorder()
	if a.ServeHTTP(w, r); w.Code != 200 || w.Body.Len() != 0 {
		t.Errorf("HEAD: %d, %d bytes", w.Code, w.Body.Len())
	}
}

func TestBrokenPagesStillWork(t *testing.T) {
	a, l := newTest(t, fakeBuild)
	a.Page("/", "home", props(nil))
	for _, name := range []string{"broken", "slow", "deep"} {
		a.Page("/"+name, name, props(nil))
		w := get(a, "/"+name)
		want(t, w, 200, `<div id="solo-root"></div>`, `"component":"`+name+`"`)
		if w.Header().Get("X-Solo-Render") != "browser" {
			t.Errorf("%s: no mark that the browser draws the page", name)
		}
		want(t, get(a, "/"), 200, "<p>home") // the next visitor sees no difference
	}
	for _, s := range []string{"page mistake", "took too long"} {
		if !l.has(s) {
			t.Errorf("the log does not have %q", s)
		}
	}
}

func TestCache(t *testing.T) {
	a, _ := newTest(t, fakeBuild)
	a.Page("/", "home", func(r *http.Request) (Page, error) {
		return Page{Cache: 100 * time.Millisecond, Props: map[string]string{"name": r.Header.Get("User")}}, nil
	})
	body := func(user string) string {
		s := get(a, "/", "User", user).Body.String()
		return s[strings.Index(s, "<p>"):strings.Index(s, "</p>")]
	}
	ann := body("ann")
	if body("ann") != ann {
		t.Error("the second page was drawn again")
	}
	if bob := body("bob"); !strings.Contains(bob, "bob") {
		t.Errorf("bob got %q", bob)
	}
	time.Sleep(120 * time.Millisecond)
	if body("ann") == ann {
		t.Error("the page is too old")
	}
}

func TestFiles(t *testing.T) {
	a, _ := newTest(t, fakeBuild)
	w := get(a, "/assets/client-1.js")
	want(t, w, 200, "client")
	if !strings.Contains(w.Header().Get("Cache-Control"), "immutable") || !strings.Contains(w.Header().Get("Content-Type"), "javascript") {
		t.Errorf("wrong headers %v", w.Header())
	}
	w = get(a, "/robots.txt")
	want(t, w, 200, "robots")
	want(t, get(a, "/robots.txt", "If-None-Match", w.Header().Get("ETag")), 304)
	for _, path := range []string{"/.vite/manifest.json", "/ssr/ssr.js", "/assets/", "/assets/no.js"} {
		want(t, get(a, path), 404)
	}
}

// "solo new" writes one version for both packages.
func TestVersions(t *testing.T) {
	data, err := os.ReadFile("react/package.json")
	if err != nil {
		t.Fatal(err)
	}
	var p struct{ Name, Version string }
	if err := json.Unmarshal(data, &p); err != nil || p.Name != "@mcnaveen/solo" || p.Version != Version {
		t.Errorf("react/package.json has %s %s, want version %s (%v)", p.Name, p.Version, Version, err)
	}
}

func TestMistakesAtStart(t *testing.T) {
	if _, err := New(fstest.MapFS{}, Options{}); err == nil || !strings.Contains(err.Error(), "web build") {
		t.Errorf("no build: %v", err)
	}
	if _, err := newRenderer([]byte("throw new Error('no start')"), Options{Timeout: time.Second}); err == nil {
		t.Error("a broken build must stop the start")
	}
	a, _ := newTest(t, fakeBuild)
	defer func() {
		if r := recover(); r == nil {
			t.Error("a route to a missing page must panic")
		}
	}()
	a.Page("/x", "missing", props(nil))
}

func TestManyVisitors(t *testing.T) {
	a, l := newTest(t, fakeBuild)
	a.draw.timeout = 5 * time.Second
	a.Page("/", "home", func(r *http.Request) (Page, error) {
		return Page{Props: map[string]string{"name": r.URL.RawQuery}}, nil
	})
	var wg sync.WaitGroup
	for i := range 200 {
		wg.Go(func() {
			if name := fmt.Sprintf("visitor-%d ", i); !strings.Contains(get(a, "/?visitor-"+fmt.Sprint(i)).Body.String(), "home "+name) {
				t.Errorf("%s got another page", name)
			}
		})
	}
	wg.Wait()
	if len(a.draw.idle) > 2 || l.text != "" {
		t.Errorf("%d engines, log %q", len(a.draw.idle), l.text)
	}
}

// The engine must give the same results as a browser, or an error.
func TestEngine(t *testing.T) {
	d, err := newRenderer([]byte(`soloPages = []; soloRender = (code) => String((0, eval)(code))`), Options{Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	for code, want := range map[string]string{
		`new URL("/a/../b?x=1#h", "https://EXAMPLE.com:443/z").href`:                                      "https://example.com/b?x=1#h",
		`new URL("http://a.test:8080").host`:                                                              "a.test:8080",
		`new URL("https://a.test/p?a=%20b").search`:                                                       "?a=%20b",
		`{ const u = new URL("https://a.test/p?a=1"); u.searchParams.set("b", "c d"); u.href }`:           "https://a.test/p?a=1&b=c+d",
		`new URL("mailto:a@b.test").href`:                                                                 "mailto:a@b.test",
		`URL.canParse("nope")`:                                                                            "false",
		`new URLSearchParams("?a=1&a=2&b=%C3%A9").getAll("a") + new URLSearchParams("b=%C3%A9").get("b")`: "1,2é",
		`new TextDecoder().decode(new TextEncoder().encode("é🙏"))`:                                        "é🙏",
	} {
		got, err := d.render(view{Component: code}, 0)
		if err != nil || string(got) != want {
			t.Errorf("%s = %q, %v, want %q", code, got, err, want)
		}
	}
	for _, code := range []string{`new Date().toLocaleString()`, `(5).toLocaleString()`, `new Intl.NumberFormat("en").format(1)`, `fetch("/")`, `new URL("/x")`, `window.x`} {
		if got, err := d.render(view{Component: code}, 0); err == nil {
			t.Errorf("%s gave %q, want an error", code, got)
		}
	}
}
