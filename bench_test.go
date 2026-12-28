package solo

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"
)

// Draws the list page of a built starter app:
// SOLO_BENCH=/path/to/app/web/dist go test -bench . -run none
func BenchmarkHome(b *testing.B) {
	dir := os.Getenv("SOLO_BENCH")
	if dir == "" {
		b.Skip("set SOLO_BENCH")
	}
	a, err := New(os.DirFS(dir), Options{Timeout: 10 * time.Second})
	if err != nil {
		b.Fatal(err)
	}
	for _, n := range []int{10, 100, 1000} {
		list := make([]map[string]any, n)
		for i := range list {
			list[i] = map[string]any{"id": i, "title": fmt.Sprint("Note number ", i)}
		}
		data, _ := json.Marshal(map[string]any{"notes": list})
		v := view{Component: "home", URL: "/", Props: data}
		for name, keep := range map[string]time.Duration{"drawn": 0, "cached": time.Hour} {
			b.Run(fmt.Sprintf("%d-links-%s", n, name), func(b *testing.B) {
				for b.Loop() {
					if _, err := a.draw.render(v, keep); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
