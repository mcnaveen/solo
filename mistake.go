package solo

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"
	"sync"
	"unicode/utf16"

	"github.com/dop251/goja"
	"github.com/go-sourcemap/sourcemap"
)

const mapMark = "\n//# sourceMappingURL=data:application/json;base64,"

// sources finds the place in web/ of a place in the server build. It reads the source map only
// after the first mistake, because the map needs much memory.
type sources struct {
	script string
	read   func() []byte // nil when there is no map
	once   sync.Once
	maps   *sourcemap.Consumer
}

// drawError is a mistake in the code of a page.
type drawError struct {
	Message string   `json:"message"`
	Place   string   `json:"place"` // for example web/pages/home.tsx:5:9
	Stack   []string `json:"stack"`
	Frame   string   `json:"frame"` // the lines of the source, only in development
}

func (e *drawError) Error() string {
	if e.Place == "" {
		return e.Message
	}
	return e.Message + " at " + e.Place
}

// splitMap takes the source map out of a server build of the dev server.
func splitMap(script []byte) ([]byte, func() []byte) {
	text := string(script)
	at := strings.LastIndex(text, mapMark)
	if at < 0 {
		return script, nil
	}
	return script[:at], func() []byte {
		data, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(text[at+len(mapMark):]))
		return data
	}
}

func (s *sources) load() *sourcemap.Consumer {
	s.once.Do(func() {
		if s.read == nil {
			return
		}
		if data := s.read(); len(data) > 0 {
			s.maps, _ = sourcemap.Parse("", data)
		}
	})
	return s.maps
}

// find returns the file, line and column in web/. The engine counts bytes, and the map counts UTF-16 units.
func (s *sources) find(line, column int) (file, source string, row, col int, ok bool) {
	maps := s.load()
	if maps == nil {
		return
	}
	text := s.script
	for range line - 1 {
		_, rest, more := strings.Cut(text, "\n")
		if !more {
			return
		}
		text = rest
	}
	before := text[:min(max(column-1, 0), len(text))]
	units := len(before)
	for _, c := range before {
		if c > 127 {
			units = len(utf16.Encode([]rune(before)))
			break
		}
	}
	source, _, row, col, ok = maps.Source(line, units)
	if !ok {
		return
	}
	file = path.Clean(source)
	if at := strings.LastIndex(file, "node_modules/"); at >= 0 {
		return file[at:], source, row, col + 1, true
	}
	for strings.HasPrefix(file, "../") {
		file = file[3:]
	}
	return "web/" + file, source, row, col + 1, true
}

// explain changes an error of the engine into one with the places in web/.
func (s *sources) explain(err error) error {
	var thrown *goja.Exception
	if !errors.As(err, &thrown) {
		return err
	}
	e := &drawError{Message: "error"}
	if v := thrown.Value(); v != nil {
		e.Message = v.String()
	}
	for _, f := range thrown.Stack() {
		if f.SrcName() != scriptName {
			continue
		}
		p := f.Position()
		file, source, row, col, ok := s.find(p.Line, p.Column)
		if !ok {
			continue
		}
		place := fmt.Sprintf("%s:%d:%d", file, row, col)
		if len(e.Stack) < 12 {
			e.Stack = append(e.Stack, place)
		}
		if e.Place == "" && strings.HasPrefix(file, "web/") {
			e.Place, e.Frame = place, codeFrame(s.maps.SourceContent(source), row, col)
		}
	}
	if len(e.Stack) == 0 { // no map
		return err
	}
	if e.Place == "" {
		e.Place = e.Stack[0]
	}
	return e
}

func codeFrame(source string, row, col int) string {
	if source == "" {
		return ""
	}
	lines := strings.Split(source, "\n")
	var b strings.Builder
	for i := max(row-3, 1); i <= min(row+2, len(lines)); i++ {
		fmt.Fprintf(&b, "%4d | %s\n", i, strings.TrimRight(lines[i-1], "\r"))
		if i == row {
			fmt.Fprintf(&b, "     | %s^\n", strings.Repeat(" ", max(col-1, 0)))
		}
	}
	return b.String()
}

// overlay shows a mistake over the page in development, with the error window of Vite.
func overlay(err error) string {
	if err == nil {
		return ""
	}
	e := &drawError{}
	if !errors.As(err, &e) {
		e = &drawError{Message: err.Error()}
	}
	stack := ""
	for _, place := range e.Stack {
		stack += "    at " + place + "\n"
	}
	data, _ := json.Marshal(map[string]any{"message": e.Message, "id": e.Place, "frame": e.Frame, "stack": stack, "plugin": "solo, on the server"})
	return `<script type="module">
import { ErrorOverlay } from "/@vite/client"
document.body.append(new ErrorOverlay(` + string(data) + `))
</script>
`
}
