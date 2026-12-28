package solo

import (
	"encoding"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	timeType       = reflect.TypeFor[time.Time]()
	numberType     = reflect.TypeFor[json.Number]()
	jsonMarshaler  = reflect.TypeFor[json.Marshaler]()
	textMarshaler  = reflect.TypeFor[encoding.TextMarshaler]()
	reservedForTS  = []string{"Props", "Pages", "LayoutProps", "Layouts", "Record", "Fits", "Checks", "ComponentProps", "ReactNode"}
	notObjectPanic = "solo: %s must give a struct or a map with string keys, not %s"
)

// mustBeObject panics when a type cannot be the props of a component.
func mustBeObject(who string, t reflect.Type) reflect.Type {
	s := t
	if s.Kind() == reflect.Pointer {
		s = s.Elem()
	}
	ok := s.Kind() == reflect.Struct || s.Kind() == reflect.Map && s.Key().Kind() == reflect.String
	if !ok || marshals(s) {
		panic(fmt.Sprintf(notObjectPanic, who, t))
	}
	return s
}

func marshals(t reflect.Type) bool {
	p := reflect.PointerTo(t)
	return p.Implements(jsonMarshaler) || p.Implements(textMarshaler)
}

// tsWriter turns Go types into TypeScript, with the same rules as encoding/json.
type tsWriter struct {
	names map[reflect.Type]string
	used  map[string]bool
	open  []reflect.Type // the types without a name that are written now
	decls []string
}

func newTSWriter() *tsWriter {
	w := &tsWriter{names: map[reflect.Type]string{}, used: map[string]bool{}}
	for _, name := range reservedForTS {
		w.used[name] = true
	}
	return w
}

func (w *tsWriter) name(t reflect.Type) string {
	if name, ok := w.names[t]; ok {
		return name
	}
	base, _, _ := strings.Cut(t.Name(), "[") // List[main.Note] becomes List
	base = strings.ToUpper(base[:1]) + base[1:]
	name := base
	for i := 2; w.used[name]; i++ {
		name = base + strconv.Itoa(i)
	}
	w.used[name] = true
	w.names[t] = name
	at := len(w.decls)
	w.decls = append(w.decls, "") // keeps the place, because a type can contain itself
	w.decls[at] = "export interface " + name + " " + w.object(t, "") + "\n"
	return name
}

func (w *tsWriter) write(t reflect.Type, indent string) string {
	switch {
	case t == timeType:
		return "string"
	case t == numberType:
		return "number"
	case t.Kind() == reflect.Pointer:
		inner := w.write(t.Elem(), indent)
		if inner == "unknown" || strings.HasSuffix(inner, " | null") {
			return inner
		}
		return inner + " | null"
	case t.Kind() == reflect.Interface || reflect.PointerTo(t).Implements(jsonMarshaler):
		return "unknown"
	case t.Implements(textMarshaler):
		return "string"
	case reflect.PointerTo(t).Implements(textMarshaler):
		return "unknown" // the JSON depends on where the value is
	}
	switch t.Kind() {
	case reflect.Bool:
		return "boolean"
	case reflect.String:
		return "string"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
		reflect.Float32, reflect.Float64:
		return "number"
	case reflect.Struct:
		if t.Name() != "" {
			return w.name(t)
		}
		return w.object(t, indent)
	case reflect.Slice, reflect.Array, reflect.Map:
		if t.Kind() == reflect.Slice && t.Elem().Kind() == reflect.Uint8 {
			return "string" // base64
		}
		if slices.Contains(w.open, t) { // type Tree []Tree
			return "unknown"
		}
		w.open = append(w.open, t)
		inner := w.write(t.Elem(), indent)
		w.open = w.open[:len(w.open)-1]
		if t.Kind() == reflect.Map {
			return "Record<string, " + inner + ">"
		}
		if strings.Contains(inner, " | ") {
			inner = "(" + inner + ")"
		}
		return inner + "[]"
	}
	return "unknown"
}

type tsField struct {
	name, text string
	depth      int
	tagged     bool
}

func (w *tsWriter) object(t reflect.Type, indent string) string {
	var all []tsField
	w.fields(t, indent+"  ", 0, false, nil, &all)
	// As in encoding/json: the outer field wins, then the one with a tag, and equal fields hide each other.
	best := map[string][]tsField{}
	for _, f := range all {
		old := best[f.name]
		switch {
		case len(old) == 0 || f.depth < old[0].depth || f.depth == old[0].depth && f.tagged && !old[0].tagged:
			best[f.name] = []tsField{f}
		case f.depth == old[0].depth && f.tagged == old[0].tagged:
			best[f.name] = append(old, f)
		}
	}
	var b strings.Builder
	b.WriteString("{\n")
	for _, f := range all {
		if win := best[f.name]; len(win) == 1 && win[0] == f {
			b.WriteString(indent + "  " + f.text + "\n")
		}
	}
	b.WriteString(indent + "}")
	return b.String()
}

func (w *tsWriter) fields(t reflect.Type, indent string, depth int, optional bool, parents []reflect.Type, out *[]tsField) {
	if slices.Contains(parents, t) {
		return
	}
	parents = append(slices.Clone(parents), t)
	for i := range t.NumField() {
		f := t.Field(i)
		tag := f.Tag.Get("json")
		if tag == "-" {
			continue
		}
		name, options, _ := strings.Cut(tag, ",")
		if f.Anonymous {
			inner, pointer := f.Type, false
			if inner.Kind() == reflect.Pointer {
				inner, pointer = inner.Elem(), true
			}
			if !f.IsExported() && inner.Kind() != reflect.Struct {
				continue
			}
			if name == "" && inner.Kind() == reflect.Struct && !marshals(inner) {
				w.fields(inner, indent, depth+1, optional || pointer, parents, out)
				continue
			}
		}
		if !f.IsExported() && !f.Anonymous {
			continue
		}
		tagged := name != ""
		if !tagged {
			name = f.Name
		}
		list := strings.Split(options, ",")
		text := w.write(f.Type, indent)
		if slices.Contains(list, "string") && (text == "number" || text == "boolean") {
			text = "string"
		}
		mark := ""
		if omit := slices.Contains(list, "omitempty") && canBeEmpty(f.Type) || slices.Contains(list, "omitzero"); omit {
			mark, text = "?", strings.TrimSuffix(text, " | null")
		} else if optional {
			mark = "?"
		}
		*out = append(*out, tsField{name, tsKey(name) + mark + ": " + text, depth, tagged})
	}
}

func canBeEmpty(t reflect.Type) bool {
	return t.Kind() != reflect.Struct && (t.Kind() != reflect.Array || t.Len() == 0)
}

func tsKey(name string) string {
	for i, c := range name {
		if c != '_' && c != '$' && (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (i == 0 || c < '0' || c > '9') {
			return strconv.Quote(name)
		}
	}
	return name
}

// typeScript returns the text of web/solo.gen.ts.
func (a *App) typeScript() string {
	w := newTSWriter()
	pages, layouts := map[string][]string{}, map[string][]string{}
	for _, r := range a.routes {
		if r.props == nil {
			continue
		}
		into, text := pages, w.write(r.props, "  ")
		if r.Kind == "layout" {
			into = layouts
		}
		if !slices.Contains(into[r.Component], text) {
			into[r.Component] = append(into[r.Component], text)
		}
	}
	shared := ""
	if a.sharedType != nil {
		shared = w.write(a.sharedType, "")
	}
	var b, imports, checks strings.Builder
	table := func(name string, types map[string][]string, file, extra string) {
		b.WriteString("\nexport interface " + name + " {\n")
		keys := make([]string, 0, len(types))
		for key := range types {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			fmt.Fprintf(&b, "  %s: %s\n", strconv.Quote(key), strings.Join(types[key], " | "))
			path := strings.TrimPrefix(key+file, "/")
			as := fmt.Sprintf("%s%d", strings.ToLower(name[:1])+name[1:], strings.Count(imports.String(), "\n"))
			fmt.Fprintf(&imports, "import type %s from %s\n", as, strconv.Quote("./pages/"+path))
			fmt.Fprintf(&checks, "  Fits<ComponentProps<typeof %s>, %s[%s]%s>,\n", as, name, strconv.Quote(key), extra)
		}
		b.WriteString("}\n")
	}
	table("Pages", pages, "", "")
	table("Layouts", layouts, "/layout", " & { children: ReactNode }")

	var out strings.Builder
	out.WriteString("// Solo makes this file from the Go types. Do not edit it.\n")
	if checks.Len() > 0 {
		names := "ComponentProps"
		if len(layouts) > 0 {
			names += ", ReactNode"
		}
		out.WriteString("import type { " + names + " } from \"react\"\n")
	}
	out.WriteString(imports.String())
	for _, d := range w.decls {
		out.WriteString("\n" + d)
	}
	out.WriteString(b.String())
	out.WriteString("\n/** The props of a page, for example Props<\"home\">. */\nexport type Props<Name extends keyof Pages> = Pages[Name]\n")
	out.WriteString("\n/** The props of a layout, for example LayoutProps<\"docs\">. The outer layout has the name \"\". */\nexport type LayoutProps<Name extends keyof Layouts> = Layouts[Name]\n")
	if shared != "" {
		if strings.HasPrefix(shared, "Record<") || strings.HasPrefix(shared, "{") {
			out.WriteString("\ntype AppShared = " + shared + "\n")
			shared = "AppShared"
		}
		out.WriteString("\ndeclare module \"@mcnaveen/solo\" {\n  interface Shared extends " + shared + " {}\n}\n")
	}
	if checks.Len() > 0 {
		out.WriteString("\n// The type check fails here when a component wants other props than Go gives.\ntype Fits<Want, Got extends Want> = Got\nexport type Checks = [\n" + checks.String() + "]\n")
	}
	return out.String()
}

// noNil changes nil slices and maps into empty ones, so the JSON has [] and {} and not null,
// as the TypeScript types say. It copies what it changes, and never writes to the value of the app.
func noNil(v reflect.Value, depth int) (reflect.Value, bool) {
	if !v.IsValid() || depth > 100 {
		return v, false
	}
	t := v.Type()
	if k := t.Kind(); k != reflect.Interface && k != reflect.Pointer && (t.Implements(jsonMarshaler) || t.Implements(textMarshaler)) {
		return v, false
	}
	switch t.Kind() {
	case reflect.Interface, reflect.Pointer:
		if v.IsNil() || t.Kind() == reflect.Pointer && marshals(t.Elem()) {
			return v, false
		}
		inner, changed := noNil(v.Elem(), depth+1)
		if !changed {
			return v, false
		}
		if t.Kind() == reflect.Interface {
			return inner, true
		}
		p := reflect.New(t.Elem())
		p.Elem().Set(inner)
		return p, true
	case reflect.Struct:
		out, changed := v, false
		for i := range t.NumField() {
			if !t.Field(i).IsExported() {
				continue
			}
			f, c := noNil(v.Field(i), depth+1)
			if !c {
				continue
			}
			if !changed {
				out, changed = reflect.New(t).Elem(), true
				out.Set(v)
			}
			out.Field(i).Set(f)
		}
		return out, changed
	case reflect.Slice:
		if v.IsNil() {
			return reflect.MakeSlice(t, 0, 0), true
		}
		if simple(t.Elem()) {
			return v, false
		}
		out, changed := v, false
		for i := range v.Len() {
			e, c := noNil(v.Index(i), depth+1)
			if !c {
				continue
			}
			if !changed {
				out, changed = reflect.MakeSlice(t, v.Len(), v.Len()), true
				reflect.Copy(out, v)
			}
			out.Index(i).Set(e)
		}
		return out, changed
	case reflect.Map:
		if v.IsNil() {
			return reflect.MakeMap(t), true
		}
		if simple(t.Elem()) {
			return v, false
		}
		out, changed := v, false
		for _, key := range v.MapKeys() {
			e, c := noNil(v.MapIndex(key), depth+1)
			if !c {
				continue
			}
			if !changed {
				out, changed = reflect.MakeMapWithSize(t, v.Len()), true
				for _, k := range v.MapKeys() {
					out.SetMapIndex(k, v.MapIndex(k))
				}
			}
			out.SetMapIndex(key, e)
		}
		return out, changed
	}
	return v, false
}

func simple(t reflect.Type) bool {
	return t.Kind() <= reflect.Complex128 || t.Kind() == reflect.String
}

func fill(props any) any {
	if v, changed := noNil(reflect.ValueOf(props), 0); changed {
		return v.Interface()
	}
	return props
}
