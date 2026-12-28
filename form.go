package solo

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
)

const (
	flashCookie = "solo_flash"
	formCookie  = "solo_form"
	maxCookie   = 3000 // browsers refuse a cookie of more than 4096 bytes
)

// FormErrors are the mistakes in a form. The key is the name of the field. The key "" is for
// the whole form.
type FormErrors map[string]string

func (FormErrors) Error() string { return "the form has mistakes" }

// Action gets a form. It returns the address of the next page. With "" the visitor goes back
// to the page of the form.
type Action func(w http.ResponseWriter, r *http.Request) (to string, err error)

// formState goes back to the page of the form when the browser has no JavaScript.
type formState struct {
	Action string            `json:"action"`
	Errors FormErrors        `json:"errors"`
	Values map[string]string `json:"values"`
}

// Action adds a handler for POST requests from a form. Return FormErrors to show mistakes next
// to the fields. In React, useForm sends the form without a page load. Without JavaScript the
// same form works too: then the visitor goes back to the page, and useForm gives the errors
// and the values. A field with "password" in its name does not go back.
func (a *App) Action(pattern string, run Action) {
	if strings.Contains(pattern, " ") {
		panic("solo: an action pattern has no method: " + pattern)
	}
	a.routes = append(a.routes, route{Kind: "action", Pattern: "POST " + pattern})
	a.mux.HandleFunc("POST "+pattern, func(w http.ResponseWriter, r *http.Request) {
		to, err := run(w, r)
		if move := (redirect{}); errors.As(err, &move) {
			to, err = move.to, nil
		}
		var mistakes FormErrors
		bad := errors.As(err, &mistakes)
		if to == "" {
			to = back(r)
		}
		if r.Header.Get(navHeader) == "" {
			switch {
			case bad:
				a.keepForm(w, r, mistakes)
				http.Redirect(w, r, back(r), http.StatusSeeOther)
			case err != nil:
				a.fail(w, r, err)
			default:
				http.Redirect(w, r, to, http.StatusSeeOther)
			}
			return
		}
		status, answer := http.StatusOK, map[string]any{"to": to}
		switch {
		case bad:
			status, answer = http.StatusUnprocessableEntity, map[string]any{"errors": mistakes}
		case errors.Is(err, ErrNotFound):
			status, answer = http.StatusNotFound, map[string]any{"errors": FormErrors{"": "This does not exist any more."}}
		case err != nil:
			a.opts.Log("solo: %s %s: %v", r.Method, r.URL.Path, err)
			status, answer = http.StatusInternalServerError, map[string]any{"errors": FormErrors{"": "Something went wrong. Try again."}}
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set(navHeader, "1")
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(answer)
	})
}

// back returns the address of the page with the form. It is always an address of this app.
func back(r *http.Request) string {
	u, err := url.Parse(r.Referer())
	if err != nil || u.Host != r.Host {
		return "/"
	}
	// Browsers read "//name" and "/\name" as the address of another site.
	to := "/" + strings.TrimLeft(u.EscapedPath(), `/\`)
	if u.RawQuery != "" {
		to += "?" + u.RawQuery
	}
	return to
}

func (a *App) keepForm(w http.ResponseWriter, r *http.Request, mistakes FormErrors) {
	state := formState{Action: r.URL.RequestURI(), Errors: mistakes, Values: map[string]string{}}
	for name, values := range r.PostForm {
		if len(values) > 0 && !strings.Contains(strings.ToLower(name), "password") {
			state.Values[name] = values[0]
		}
	}
	data, _ := json.Marshal(state)
	if len(data) > maxCookie*3/4 {
		state.Values = map[string]string{}
		data, _ = json.Marshal(state)
	}
	if len(data) > maxCookie*3/4 {
		state.Errors = FormErrors{"": "The form has mistakes."}
		data, _ = json.Marshal(state)
	}
	setCookie(w, formCookie, data)
}

// Flash shows a short text on the next page, for example "Saved". In React, usePage gives it.
// Call it before you write the response.
func Flash(w http.ResponseWriter, text string) {
	setCookie(w, flashCookie, []byte(text))
}

func setCookie(w http.ResponseWriter, name string, data []byte) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: base64.RawURLEncoding.EncodeToString(data), Path: "/", MaxAge: 60, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

func readCookie(r *http.Request, name string) []byte {
	c, err := r.Cookie(name)
	if err != nil {
		return nil
	}
	data, err := base64.RawURLEncoding.DecodeString(c.Value)
	if err != nil {
		return nil
	}
	return data
}

// takeCookies moves the flash text and the form from the cookies to the page. It returns the
// names of the cookies to delete. A prefetch or a HEAD request does not use them.
func takeCookies(r *http.Request, x *extra) (used []string) {
	if r.Method != http.MethodGet || r.Header.Get(prefetchHeader) != "" {
		return nil
	}
	if data := readCookie(r, flashCookie); data != nil {
		x.Flash = string(data)
		used = append(used, flashCookie)
	}
	if data := readCookie(r, formCookie); data != nil {
		var state formState
		if json.Unmarshal(data, &state) == nil {
			x.Form = &state
		}
		used = append(used, formCookie)
	}
	return used
}

func hasPageCookies(r *http.Request) bool {
	for _, name := range []string{flashCookie, formCookie} {
		if _, err := r.Cookie(name); err == nil {
			return true
		}
	}
	return false
}
