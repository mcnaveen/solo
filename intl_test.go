package solo

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func newCodeEngine(t *testing.T) func(code string) (string, error) {
	t.Helper()
	d, err := newRenderer([]byte(`soloPages = []; soloRender = (code) => String((0, eval)(code))`), nil, Options{Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return func(code string) (string, error) {
		got, err := d.render(view{Component: code}, 0)
		return string(got), err
	}
}

// The texts must be the same as in a browser. testdata/intl.mjs makes the list with Node.js.
func TestIntl(t *testing.T) {
	data, err := os.ReadFile("testdata/intl.json")
	if err != nil {
		t.Fatal(err)
	}
	var list map[string]string
	if err := json.Unmarshal(data, &list); err != nil || len(list) < 1000 {
		t.Fatalf("%d cases, %v", len(list), err)
	}
	run := newCodeEngine(t)
	bad := 0
	for code, want := range list {
		if got, err := run(code); err != nil || got != want {
			if bad++; bad <= 25 {
				t.Errorf("%s = %q, %v, want %q", code, got, err, want)
			}
		}
	}
	if bad > 0 {
		t.Errorf("%d of %d are wrong", bad, len(list))
	}
	for code, want := range map[string]string{
		`new Date(0).toLocaleString()`:                         "1/1/1970, 12:00:00 AM",
		`(1234.5).toLocaleString()`:                            "1,234.5",
		`new Date(NaN).toLocaleDateString()`:                   "Invalid Date",
		`[1, 2000].map(new Intl.NumberFormat().format).join()`: "1,2,000",
	} {
		if got, err := run(code); err != nil || got != want {
			t.Errorf("%s = %q, %v, want %q", code, got, err, want)
		}
	}
}

func TestIntlRefuses(t *testing.T) {
	run := newCodeEngine(t)
	for _, code := range []string{
		`(5).toLocaleString("de")`, `new Date(0).toLocaleString("en-GB")`, `new Date(0).toLocaleString("en", { timeZone: "Europe/Berlin" })`,
		`new Intl.NumberFormat("en", { style: "unit", unit: "liter" })`, `new Date(0).toLocaleString("en", { weekday: "long", year: "numeric" })`, `new Intl.Collator("en")`,
	} {
		if got, err := run(code); err == nil || !strings.Contains(err.Error(), "ClientOnly") {
			t.Errorf("%s gave %q, %v, want an error with advice", code, got, err)
		}
	}
}
