package solo

import (
	"bufio"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

type status string

type base struct {
	ID   int `json:"id"`
	Name string
}

type tree struct {
	base2    `json:"named"`
	Children []*tree `json:"children"`
}

type base2 struct{ X int }

type sample struct {
	base
	Name    string            `json:"Name"` // hides the one of base
	State   status            `json:"state"`
	At      time.Time         `json:"at"`
	Maybe   *int              `json:"maybe"`
	Short   string            `json:"short,omitempty"`
	Tags    []string          `json:"tags"`
	Both    []*string         `json:"both"`
	Data    []byte            `json:"data"`
	Counts  map[string][]int  `json:"counts"`
	Big     int64             `json:"big,string"`
	Raw     json.RawMessage   `json:"raw"`
	Any     any               `json:"any"`
	Inline  struct{ Y int }   `json:"inline"`
	Dashed  bool              `json:"a-b"`
	Secret  string            `json:"-"`
	Tree    *tree             `json:"tree"`
	Headers map[string]string `json:"headers"`
	hidden  int
}

func TestTypes(t *testing.T) {
	a, _ := newTest(t, fakeBuild)
	Route(a, "/", "home", func(*http.Request) (sample, Page, error) { return sample{hidden: 1}, Page{}, nil })
	Route(a, "/docs", "docs/guide/start", func(*http.Request) (struct{}, Page, error) { return struct{}{}, Page{}, nil })
	Layout(a, "docs", func(*http.Request) (base, error) { return base{}, nil })
	Shared(a, func(*http.Request) (map[string]int, error) { return nil, nil })
	got := a.typeScript()
	for _, want := range []string{
		"export interface Sample {\n  id: number\n  Name: string\n  state: string\n  at: string\n  maybe: number | null\n  short?: string\n  tags: string[]\n  both: (string | null)[]\n  data: string\n  counts: Record<string, number[]>\n  big: string\n  raw: unknown\n  any: unknown\n  inline: {\n    Y: number\n  }\n  \"a-b\": boolean\n  tree: Tree | null\n  headers: Record<string, string>\n}",
		"export interface Tree {\n  named: Base2\n  children: (Tree | null)[]\n}",
		"\"docs/guide/start\": {\n  }\n", "\"home\": Sample\n", "\"docs\": Base\n", `import type layouts2 from "./pages/docs/layout"`,
		"type AppShared = Record<string, number>", "interface Shared extends AppShared {}",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing:\n%s\n\nin:\n%s", want, got)
		}
	}
	for name, add := range map[string]func(){
		"a list as props": func() {
			Route(a, "/x", "home", func(*http.Request) ([]int, Page, error) { return nil, Page{}, nil })
		},
		"a layout two times": func() { Layout(a, "docs", func(*http.Request) (base, error) { return base{}, nil }) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Error("no panic for " + name)
				}
			}()
			add()
		}()
	}
}

func TestNilBecomesEmpty(t *testing.T) {
	type item struct {
		Tags []string       `json:"tags"`
		More map[string]int `json:"more"`
		At   time.Time      `json:"at"`
		Next *item          `json:"next"`
	}
	list := []item{{Tags: []string{"a"}}, {Next: &item{}}}
	data, err := json.Marshal(fill(map[string]any{"list": list, "none": []int(nil), "nil": nil}))
	if err != nil || strings.Count(string(data), "null") != 3 || strings.Count(string(data), `"tags":[]`) != 2 || !strings.Contains(string(data), `"none":[]`) {
		t.Errorf("%s, %v", data, err) // next is null two times, and nil one time
	}
	if list[1].Tags != nil || list[1].Next.Tags != nil {
		t.Error("the value of the app changed")
	}
	loop := &item{}
	loop.Next = loop
	fill(loop) // must end
}

func TestLayoutAndShared(t *testing.T) {
	a, l := newTest(t, fakeBuild)
	order := ""
	Shared(a, func(r *http.Request) (map[string]string, error) {
		if r.URL.Query().Has("broken") {
			return nil, errors.New("shared mistake")
		}
		order += "shared "
		return map[string]string{"user": "Ann"}, nil
	})
	for _, folder := range []string{"docs", ""} {
		Layout(a, folder, func(r *http.Request) (map[string]string, error) {
			order += "layout:" + folder + " "
			if folder == "docs" && r.URL.Query().Has("guest") {
				return nil, Redirect("/login")
			}
			return map[string]string{"folder": folder}, nil
		})
	}
	a.Page("/docs", "docs/guide/start", func(*http.Request) (Page, error) { order += "page"; return Page{}, nil })
	want(t, get(a, "/docs"), 200, `"layouts":{"":{"folder":""},"docs":{"folder":"docs"}}`, `"shared":{"user":"Ann"}`)
	if order != "shared layout: layout:docs page" {
		t.Errorf("wrong order: %s", order)
	}
	order = ""
	if w := get(a, "/docs?guest", "X-Solo", "1"); w.Code != 303 || strings.Contains(order, "page") {
		t.Errorf("the layout did not refuse the page: %d %s", w.Code, order)
	}
	want(t, get(a, "/nothing"), 404, "<p>404", `"shared":{"user":"Ann"}`)
	w := get(a, "/docs?broken")
	want(t, w, 500, "Something went wrong")
	if strings.Contains(w.Body.String(), "mistake") || !l.has("shared mistake") {
		t.Error("the reason must be in the log and not in the page")
	}
}

func send2(a http.Handler, body string, header ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "http://app.test/save?a=1", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for i := 0; i < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	return w
}

func TestAction(t *testing.T) {
	a, l := newTest(t, fakeBuild)
	a.Page("/", "home", props(nil))
	a.Action("/save", func(w http.ResponseWriter, r *http.Request) (string, error) {
		switch r.FormValue("title") {
		case "":
			return "", FormErrors{"title": "Write a title."}
		case "fail":
			return "", errors.New("secret reason")
		case "same":
			return "", nil
		}
		Flash(w, "Saved <é>")
		return "/done", nil
	})

	// With JavaScript.
	w := send2(a, "title=", "X-Solo", "1")
	want(t, w, 422, `{"errors":{"title":"Write a title."}}`)
	want(t, send2(a, "title=x", "X-Solo", "1"), 200, `{"to":"/done"}`)
	w = send2(a, "title=fail", "X-Solo", "1")
	want(t, w, 500, "Something went wrong")
	if strings.Contains(w.Body.String(), "secret") || !l.has("secret reason") {
		t.Error("the reason must be in the log only")
	}

	// Without JavaScript: the cookie brings the mistakes to the page of the form, one time.
	w = send2(a, "title=&body=my+text&password=hidden", "Referer", "http://app.test/?p=2")
	if w.Code != 303 || w.Header().Get("Location") != "/?p=2" {
		t.Fatalf("%d %s", w.Code, w.Header().Get("Location"))
	}
	cookie := w.Header().Get("Set-Cookie")
	cookie, _, _ = strings.Cut(cookie, ";")
	w = get(a, "/", "Cookie", cookie)
	want(t, w, 200, `"form":{"action":"/save?a=1","errors":{"title":"Write a title."},"values":{"body":"my text","title":""}}`)
	if !strings.Contains(w.Header().Get("Set-Cookie"), "Max-Age=0") || strings.Contains(w.Body.String(), "hidden") {
		t.Errorf("the cookie stays, or the password came back: %v", w.Header())
	}
	if w := get(a, "/", "Cookie", cookie, "X-Solo", "1", "X-Solo-Prefetch", "1"); w.Header().Get("Set-Cookie") != "" || strings.Contains(w.Body.String(), "my text") {
		t.Error("a prefetch used the cookie")
	}
	w = send2(a, "title=&body="+strings.Repeat("x", 9000), "Referer", "http://app.test/")
	if n := len(w.Header().Get("Set-Cookie")); n == 0 || n > 4096 {
		t.Errorf("the cookie has %d bytes", n)
	}

	w = send2(a, "title=x")
	if w.Code != 303 || w.Header().Get("Location") != "/done" {
		t.Errorf("%d %s", w.Code, w.Header().Get("Location"))
	}
	flash, _, _ := strings.Cut(w.Header().Get("Set-Cookie"), ";")
	want(t, get(a, "/", "Cookie", flash), 200, `"flash":"Saved \u003cé\u003e"`)

	for from, to := range map[string]string{"": "/", "http://other.test/x": "/", "http://app.test/a?b=c": "/a?b=c", "http://app.test//other.test/x": "/other.test/x", "http://app.test/%5Cother.test": "/%5Cother.test"} {
		if got := send2(a, "title=same", "Referer", from).Header().Get("Location"); got != to {
			t.Errorf("back from %q goes to %q, want %q", from, got, to)
		}
	}
}

func TestPrefetch(t *testing.T) {
	a, _ := newTest(t, fakeBuild)
	a.Page("/", "home", props(nil))
	ran := false
	a.HandleFunc("GET /logout", func(http.ResponseWriter, *http.Request) { ran = true })
	want(t, get(a, "/", "X-Solo", "1", "X-Solo-Prefetch", "1"), 200, `"files":["assets/app-1.css"`, "assets/home-1.js")
	if strings.Contains(get(a, "/", "X-Solo", "1").Body.String(), "files") {
		t.Error("only a prefetch needs the files")
	}
	if w := get(a, "/logout", "X-Solo", "1", "X-Solo-Prefetch", "1"); w.Code != 204 || ran {
		t.Error("a prefetch ran a handler")
	}
}

func TestCompressedFiles(t *testing.T) {
	for header, want := range map[string]bool{"br": true, "gzip, br;q=0.5": true, "br;q=0, *": false, "gzip": false, "*": true, "*;q=0": false, "": false, "BR": true} {
		if accepts(header, "br") != want {
			t.Errorf("accepts(%q, br) = %v", header, !want)
		}
	}
	files := fstest.MapFS{"a.js": {Data: []byte("plain")}, "a.js.br": {Data: []byte("small")}, "b.js": {Data: []byte("only")}}
	ask := func(name string, header ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/"+name, nil)
		for i := 0; i < len(header); i += 2 {
			r.Header.Set(header[i], header[i+1])
		}
		w := httptest.NewRecorder()
		send(w, r, files, name, "text/javascript", "tag")
		return w
	}
	w := ask("a.js", "Accept-Encoding", "gzip, br")
	want(t, w, 200, "small")
	if h := w.Header(); h.Get("Content-Encoding") != "br" || h.Get("Vary") != "Accept-Encoding" || h.Get("Etag") != `"tag.br"` || h.Get("Content-Type") != "text/javascript" {
		t.Errorf("wrong headers %v", h)
	}
	want(t, ask("a.js", "Accept-Encoding", "br", "If-None-Match", `"tag.br"`), 304)
	w = ask("a.js", "Accept-Encoding", "gzip")
	want(t, w, 200, "plain")
	if h := w.Header(); h.Get("Content-Encoding") != "" || h.Get("Vary") != "Accept-Encoding" {
		t.Errorf("wrong headers %v", h)
	}
	want(t, ask("a.js", "Accept-Encoding", "br", "Range", "bytes=0-1"), 206, "pl")
	want(t, ask("b.js", "Accept-Encoding", "br"), 200, "only")
}

func TestStatic(t *testing.T) {
	dir := t.TempDir()
	build := func() *App {
		a, _ := newTest(t, fakeBuild)
		a.Page("/about", "home", func(r *http.Request) (Page, error) {
			return Page{Title: "T", Props: map[string]string{"name": time.Now().String()}}, nil
		})
		a.Page("/broken", "broken", props(nil))
		a.HandleFunc("GET /api", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("{}")) })
		return a
	}
	a := build()
	a.Static("/about")
	if n, err := a.writeStatic(dir); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	if err := a.loadStatic(os.DirFS(dir)); err != nil {
		t.Fatal(err)
	}
	first := get(a, "/about")
	want(t, first, 200, "<p>home", `"component":"home"`)
	if get(a, "/about").Body.String() != first.Body.String() || get(a, "/about?x=1").Body.String() == first.Body.String() {
		t.Error("the static page must be ready, and the one with a query not")
	}
	var v view
	w := get(a, "/about", "X-Solo", "1")
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || len(v.Files) == 0 || !strings.Contains(first.Body.String(), string(v.Props)) || w.Header().Get("X-Solo") != "1" {
		t.Errorf("the JSON is not from the same data: %s", w.Body)
	}
	want(t, get(a, "/about", "If-None-Match", first.Header().Get("ETag")), 304)

	b := build()
	b.build = "newer"
	if err := b.loadStatic(os.DirFS(dir)); err != nil || b.ready != nil {
		t.Error("pages of an older build must not show")
	}
	for address, reason := range map[string]string{"/broken": "cannot be drawn", "/missing": "404", "/api": "not a page"} {
		c := build()
		c.Static(address)
		if _, err := c.writeStatic(t.TempDir()); err == nil || !strings.Contains(err.Error(), reason) {
			t.Errorf("%s: %v", address, err)
		}
	}
	// No static pages: the folder of the last build goes away.
	if _, err := build().writeStatic(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "static")); !errors.Is(err, fs.ErrNotExist) {
		t.Error("old static pages stay")
	}
}

func TestLive(t *testing.T) {
	a, _ := newTest(t, fakeBuild)
	server := httptest.NewServer(a)
	defer server.Close()
	res, err := http.Get(server.URL + "/_solo/live?topic=" + url.QueryEscape("a b") + "&topic=c")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	lines := make(chan string, 10)
	go func() {
		defer close(lines)
		for s := bufio.NewScanner(res.Body); s.Scan(); {
			if s.Text() != "" {
				lines <- s.Text()
			}
		}
	}()
	next := func(want string) {
		t.Helper()
		select {
		case got := <-lines:
			if got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("no %q", want)
		}
	}
	next("retry: 1000")
	a.Publish("other")
	a.Publish("a b")
	next("data: refresh")
	a.Publish("c")
	next("data: refresh")
	a.hub.close()
	if _, open := <-lines; open {
		t.Error("the connection stays open")
	}
	for i := 0; ; i++ {
		a.hub.mu.Lock()
		n := len(a.hub.topics)
		a.hub.mu.Unlock()
		if n == 0 {
			break
		}
		if i == 100 {
			t.Fatal("the hub keeps closed connections")
		}
		time.Sleep(10 * time.Millisecond)
	}
	want(t, get(a, "/_solo/live"), 400)
}

func TestMistakePlace(t *testing.T) {
	// The map says that line 1 of ssr.js is line 5, column 4 of pages/x.tsx.
	d, err := newRenderer([]byte("soloPages=[];soloRender=()=>{throw new Error('é')}\n"),
		func() []byte {
			return []byte(`{"version":3,"sources":["../../pages/x.tsx"],"sourcesContent":["1\n2\n3\n4\nfive\n6"],"names":[],"mappings":"AAIG;"}`)
		}, Options{Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	_, err = d.render(view{Component: "x"}, 0)
	var e *drawError
	if !errors.As(err, &e) || e.Error() != "Error: é at web/pages/x.tsx:5:4" || !strings.Contains(e.Frame, "   5 | five\n     |    ^\n") {
		t.Errorf("%v %+v", err, e)
	}
}
