package solo

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path"
	"reflect"
	"strings"
)

// route describes one line of "solo routes".
type route struct {
	Kind      string `json:"kind"` // page, layout, action or handler
	Pattern   string `json:"pattern"`
	Component string `json:"component,omitempty"`
	Props     string `json:"props,omitempty"`
	props     reflect.Type
}

// extra is the data around the props of a page.
type extra struct {
	Layouts map[string]json.RawMessage `json:"layouts,omitempty"`
	Shared  json.RawMessage            `json:"shared,omitempty"`
	Flash   string                     `json:"flash,omitempty"`
	Form    *formState                 `json:"form,omitempty"`
}

type anyLoader func(r *http.Request) (any, error)

// Route adds a page like App.Page, but the props have a Go type. Solo writes the same type in
// TypeScript to web/solo.gen.ts. The loader gives the props, and then the title and the other
// facts of the page. Nil slices and maps in the props become empty ones.
func Route[T any](a *App, pattern, component string, load func(r *http.Request) (T, Page, error)) {
	t := mustBeObject(pattern, reflect.TypeFor[T]())
	a.page(pattern, component, t, func(r *http.Request) (Page, error) {
		props, p, err := load(r)
		p.Props = fill(props)
		return p, err
	})
}

// Layout gives data to the layout.tsx in a folder of web/pages. The name of the outer folder is "".
// Then this layout gets this data only, and not the props of the page. The loader runs before the
// loader of the page, also when a link opens the page. With Redirect or ErrNotFound it can
// refuse all pages in the folder.
func Layout[T any](a *App, folder string, load func(r *http.Request) (T, error)) {
	t := mustBeObject("the layout "+folder, reflect.TypeFor[T]())
	file := path.Join(folder, "layout")
	if a.draw != nil && a.draw.layouts != nil && !a.draw.layouts[folder] {
		panic(fmt.Sprintf("solo: web/pages/%s.tsx does not exist in the web build", file))
	}
	if a.layouts[folder] != nil {
		panic("solo: the layout " + file + " has two loaders")
	}
	a.layouts[folder] = func(r *http.Request) (any, error) {
		props, err := load(r)
		return fill(props), err
	}
	a.routes = append(a.routes, route{Kind: "layout", Pattern: "", Component: folder, Props: t.String(), props: t})
}

// Shared gives data to all pages, for example the user. In React, useShared gives it back.
// The visitor can read all of it.
func Shared[T any](a *App, load func(r *http.Request) (T, error)) {
	t := mustBeObject("Shared", reflect.TypeFor[T]())
	if a.shared != nil {
		panic("solo: Shared can be used one time only")
	}
	a.sharedType = t
	a.shared = func(r *http.Request) (any, error) {
		props, err := load(r)
		return fill(props), err
	}
}

// around runs the loaders of the shared data and of the layouts, the outer one first.
func (a *App) around(r *http.Request, component string) (extra, error) {
	var x extra
	if a.shared != nil {
		data, err := load(a.shared, r)
		if err != nil {
			return x, err
		}
		x.Shared = data
	}
	if len(a.layouts) == 0 {
		return x, nil
	}
	folders := []string{""}
	for i, c := range component {
		if c == '/' {
			folders = append(folders, component[:i])
		}
	}
	for _, folder := range folders {
		if a.layouts[folder] == nil {
			continue
		}
		data, err := load(a.layouts[folder], r)
		if err != nil {
			return x, err
		}
		if x.Layouts == nil {
			x.Layouts = map[string]json.RawMessage{}
		}
		x.Layouts[folder] = data
	}
	return x, nil
}

func load(from anyLoader, r *http.Request) (json.RawMessage, error) {
	value, err := from(r)
	if err != nil {
		return nil, err
	}
	return object(value)
}

// object makes the JSON of props. It also escapes < and >, so it is safe in a script element.
func object(props any) (json.RawMessage, error) {
	if props == nil {
		return json.RawMessage("{}"), nil
	}
	data, err := json.Marshal(props)
	if err == nil && (len(data) == 0 || data[0] != '{') {
		err = errors.New("the props are not a JSON object")
	}
	return data, err
}

func (a *App) page(pattern, component string, props reflect.Type, load Loader) {
	if strings.Contains(pattern, " ") {
		panic("solo: a page pattern has no method: " + pattern)
	}
	if path.Base(component) == "layout" {
		panic("solo: " + component + ".tsx is a layout, so it cannot be a page")
	}
	if a.draw != nil && !a.draw.pages[component] {
		panic(fmt.Sprintf("solo: web/pages/%s.tsx does not exist in the web build", component))
	}
	line := route{Kind: "page", Pattern: pattern, Component: component, props: props}
	if props != nil {
		line.Props = props.String()
	}
	a.routes = append(a.routes, line)
	if strings.HasSuffix(pattern, "/") {
		pattern += "{$}" // "/" is only the home page, not every address
	}
	a.mux.HandleFunc("GET "+pattern, func(w http.ResponseWriter, r *http.Request) {
		x, err := a.around(r, component)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		p, err := load(r)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		a.write(w, r, component, p, x, nil)
	})
}
