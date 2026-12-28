package solo

import (
	"bytes"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
)

// encodings are the compressed copies that "solo build" makes, the smallest one first.
var encodings = []struct{ name, ext string }{{"br", ".br"}, {"gzip", ".gz"}}

// accepts says if the browser can read an encoding.
func accepts(header, encoding string) bool {
	found := false
	for part := range strings.SplitSeq(header, ",") {
		name, params, _ := strings.Cut(part, ";")
		name = strings.ToLower(strings.TrimSpace(name))
		if name != encoding && name != "*" {
			continue
		}
		q := 1.0
		if _, value, ok := strings.Cut(strings.ReplaceAll(params, " ", ""), "q="); ok {
			q, _ = strconv.ParseFloat(value, 64)
		}
		if name == encoding {
			return q > 0
		}
		found = q > 0
	}
	return found
}

// send answers with a file, compressed when a compressed copy exists. The tag changes with the content.
func send(w http.ResponseWriter, r *http.Request, from fs.FS, name, kind, tag string) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	if kind != "" {
		h.Set("Content-Type", kind)
	}
	var data []byte
	err := fs.ErrNotExist
	compressed := false
	if kind != "" && r.Header.Get("Range") == "" {
		for _, e := range encodings {
			if _, missing := fs.Stat(from, name+e.ext); missing != nil {
				continue
			}
			compressed = true
			if !accepts(r.Header.Get("Accept-Encoding"), e.name) {
				continue
			}
			if data, err = fs.ReadFile(from, name+e.ext); err == nil {
				h.Set("Content-Encoding", e.name)
				tag += e.ext
				break
			}
		}
	}
	if compressed {
		h.Add("Vary", "Accept-Encoding")
	}
	if err != nil {
		if data, err = fs.ReadFile(from, name); err != nil {
			h.Del("Cache-Control")
			http.Error(w, "Not found", http.StatusNotFound)
			return
		}
	}
	h.Set("ETag", `"`+tag+`"`)
	http.ServeContent(w, r, path.Base(name), time.Time{}, bytes.NewReader(data))
}

func (a *App) file(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/assets/") { // the name has a hash of the content
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	name := strings.TrimPrefix(r.URL.Path, "/")
	send(w, r, a.static, name, mime.TypeByExtension(path.Ext(name)), a.build)
}
