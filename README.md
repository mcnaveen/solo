# Solo

![Solo: a web framework for Go and React, one program](.github/og.png)

> **Beta (0.1.0-beta.2).** The API can change in every version. Use it for experiments and small projects, not for work that must not fail.

Solo is a **web framework for Go and React**. Your app is one program. Go has the routes and the data. React draws the pages, first in the Go program and then in the browser. The server needs no Node.js, no Bun and no CGO.

```go
type NoteProps struct {
    Note Note `json:"note"`
}

solo.Route(app, "/notes/{id}", "note", func(r *http.Request) (NoteProps, solo.Page, error) {
    note, err := store.Find(r.PathValue("id"))
    if err != nil {
        return NoteProps{}, solo.Page{}, solo.ErrNotFound
    }
    return NoteProps{note}, solo.Page{Title: note.Title}, nil
})
```

```tsx
// web/pages/note.tsx
import type { Props } from "../solo.gen" // Solo makes this file from the Go types

export default function NotePage({ note }: Props<"note">) {
  return <h1>{note.title}</h1>
}
```

## Start

You need Go 1.26, Node.js 22 and pnpm on the computer where you develop.

```sh
go install github.com/mcnaveen/solo/cmd/solo@v0.1.0-beta.2

solo new my-app
cd my-app
go mod tidy
(cd web && pnpm install)
solo dev                   # http://127.0.0.1:3000
solo build                 # makes bin/my-app
```

If the shell does not find `solo`, add `$(go env GOPATH)/bin` to your `PATH`.

| Command | Use |
| --- | --- |
| `solo new <folder>` | Makes a new app |
| `solo new --with tailwind,sqlite,login <folder>` | Makes a new app with more parts. Use one part or more |
| `solo dev` | Runs the app with hot reload |
| `solo build` | Makes one program |
| `solo routes` | Lists the routes |
| `solo doctor` | Checks the tools and the app, and tells you how to correct a problem |

The part `login` also uses SQLite. Before you open an app with `login` to the public, add a limit for wrong passwords and a check of the email address.

## Features

- **One file to deploy.** The program contains the pages, the styles and the server. The starter app is about 16 MB.
- **Full HTML at first load.** Search engines and visitors without JavaScript get the page.
- **Shared types.** Solo writes TypeScript types from your Go structs. The type check fails when a page and its Go type are different.
- **Fast links.** `<Link>` gets the next page when the pointer is on the link.
- **Forms** with errors for each field. They also work without JavaScript.
- **Live pages.** Go sends a signal, and the open pages get new data.
- **Static pages.** `solo build` can draw pages one time.
- **Small files.** `solo build` makes Brotli and gzip copies of the web files.
- **Clear errors.** The log shows the file and the line in your code. `solo dev` also shows them in the browser.
- **A mistake in a page does not stop the site.** When the server cannot draw a page, the browser draws it.
- **Safe defaults.** Solo refuses forms from other sites and escapes all props. The cache never mixes visitors.

## Limits

- **Drawing is slow.** The JavaScript engine ([goja](https://github.com/dop251/goja)) has no JIT compiler. It was 22 to 37 times slower than Node.js in our test. Use `Cache` or static pages for busy pages.
- **The server has only a part of the browser APIs.** `window` and `fetch` give an error on the server. Then the page shows without server HTML.
- **Numbers and dates on the server are in English and UTC only.** See [Numbers and dates](#numbers-and-dates).
- **No streaming, no React Server Components, no server actions.** Go must have all data before the page starts.
- **No file router.** Routes are in Go.
- **You need Node.js to build.** Only the server does not need it.
- **Module state stays between visitors.** Never keep data of a visitor in a global variable of the page code.
- **New and not proven.** No large site uses Solo.

| Good | Not good |
| --- | --- |
| Self-hosted tools, internal tools, content sites | Very large pages that are different for each visitor |
| Teams that like Go for the backend | Apps that need streaming or Server Components |
| Apps that must be easy to install | Teams that want a stable framework with many plugins: use Next.js or TanStack Start |

[Bifrost](https://github.com/3-lines-studio/bifrost) and [gotossr](https://github.com/Xwudao/gotossr) also join Go and React. Bifrost draws with Bun and has streaming. gotossr draws with QuickJS or V8. Choose Solo if one pure Go program is the most important point.

## Status of the beta

| Part | State |
| --- | --- |
| All features in this file | Work, have tests |
| macOS and Linux | Tested |
| Windows | It compiles, but nobody ran it |
| Browsers | Tested in Chrome and Chromium only |
| Tailwind CSS | Tested with `solo new --with tailwind` |
| Other Vite plugins, for example MDX | Should work, not tested |
| CSS in `solo dev` | Can show a short flash without styles. The built app does not have this |
| Compressed HTML | Static pages only. For other pages, use a proxy such as Caddy |

## Guide

### Files

```
main.go                   routes and data
web/app.tsx               goes around every page (optional)
web/solo.gen.ts           types from Go, do not edit
web/pages/note.tsx        the page "note"
web/pages/blog/post.tsx   the page "blog/post"
web/pages/blog/layout.tsx goes around every page in "blog" (optional)
web/pages/404.tsx         for solo.ErrNotFound and unknown addresses
web/pages/500.tsx         for all other errors
web/public/               files with a fixed address, for example favicon.svg
```

### Go

| Name | Use |
| --- | --- |
| `solo.New(dist, solo.Options{})` | Makes the app. It is an `http.Handler` |
| `solo.Route(app, pattern, component, loader)` | A page with typed props. The pattern is the one of `http.ServeMux` |
| `solo.Layout(app, folder, loader)` | Data for a layout |
| `solo.Shared(app, loader)` | Data for all pages, for example the user |
| `app.Page(pattern, component, loader)` | A page without types. The props are in `Page.Props` |
| `app.Action(pattern, function)` | Gets a form |
| `app.Handle`, `app.HandleFunc` | A normal Go handler, for example for an API |
| `app.Static(addresses...)` | Pages that `solo build` draws |
| `app.Publish(topic)` | Tells the open pages to get new data |
| `app.Run(addr)` | Starts the server. It stops cleanly after Ctrl+C or SIGTERM |
| `app.Serve(server)` | The same with your own `http.Server`, for example with middleware |
| `solo.ErrNotFound` | Shows the 404 page |
| `solo.Redirect("/login")` | Sends the visitor to another address |
| `solo.Flash(w, "Saved")` | Shows a text on the next page |

`solo.Page` has these fields: `Title`, `Description`, `Canonical`, `Image` and `NoIndex` for search engines and social media, `Status` and `Header` for HTTP, and `Cache`. `Cache` keeps the HTML for some time. The loader still runs, so new data shows at once.

**The visitor can read all props in the page source.** This is also true for shared data and layout data. Give only the fields that the page needs, not a full database row.

**Use `app.Run` or `app.Serve` at the end of `main`.** The commands `solo build`, `solo routes` and `solo doctor` start your program, and it stops there. Thus the code before `app.Run` also runs during a build, for example the code that opens the database.

### React

| Name | Use |
| --- | --- |
| `<Link href="/notes/1">` | A link without a full page load |
| `useForm("/notes")` | Sends a form to `app.Action` |
| `useShared()` | The data from `solo.Shared` |
| `useLive("notes")` | Gets new data after `app.Publish("notes")` |
| `usePage()` | `url`, `component`, `loading` and `flash` |
| `navigate(to)`, `refresh()` | Open a page, or get new props for this page |
| `<ClientOnly>{() => ...}</ClientOnly>` | Draws only in the browser |

### Types

`solo dev` and `solo build` write `web/solo.gen.ts`. Keep this file in Git. The names come from the `json` tags of your structs.

- `Props<"note">` is the type for the page `note`.
- `LayoutProps<"blog">` is the type for the layout in `blog`.
- A pointer can be `null`. A field with `omitempty` can be missing.
- A nil slice becomes `[]` and a nil map becomes `{}`, so a list is never `null`.

Run `pnpm run check-types` in `web` to compare the pages with the Go types.

### Links

`<Link>` gets the data and the code of the next page before the click. It uses this data for 5 seconds at most. Your loader can thus run for a page that the visitor does not open. To stop this for one link, use `<Link prefetch={false}>`. An `app.Handle` function does not run before the click.

### Forms

```go
app.Action("/notes", func(w http.ResponseWriter, r *http.Request) (string, error) {
    title := r.FormValue("title")
    if title == "" {
        return "", solo.FormErrors{"title": "Write a title."}
    }
    id, err := store.Add(title)
    if err != nil {
        return "", err
    }
    solo.Flash(w, "The note is saved.")
    return "/notes/" + id, nil // the next page
})
```

```tsx
const form = useForm("/notes")

<form {...form.props}>
  <input name="title" defaultValue={form.values.title} />
  {form.errors.title && <p role="alert">{form.errors.title}</p>}
  <button disabled={form.pending}>Add note</button>
  {form.error && <p role="alert">{form.error}</p>}
</form>
```

- `form.error` is the error with the key `""`, for the full form.
- Return `""` as the address to stay on the same page.
- Without JavaScript, the visitor goes back to the page of the form. The page then has the errors and the values. A field with `password` in its name does not go back.
- Limit the size of the form with `http.MaxBytesReader`.

### Layouts

A file with the name `layout.tsx` goes around all pages in its folder and in the folders below it. `app.tsx` stays the outer one.

```go
solo.Layout(app, "blog", func(r *http.Request) (BlogLayout, error) {
    user, err := currentUser(r)
    if err != nil {
        return BlogLayout{}, solo.Redirect("/login") // refuses all pages in the folder
    }
    return BlogLayout{User: user}, nil
})
```

```tsx
// web/pages/blog/layout.tsx
export default function BlogLayout({ user, children }: LayoutProps<"blog"> & { children: ReactNode }) {
  return <><Sidebar user={user} />{children}</>
}
```

- The name of the outer folder is `""`.
- `solo.Shared` runs first, then the layouts from the outer to the inner one, then the page. They run again for each link.
- A layout without `solo.Layout` gets the same props as the page.
- A layout keeps its state while the visitor stays in its folder. The page starts new.
- The folder of the file counts, not the address. The page `blog.tsx` is not in the folder `blog`, but `blog/index.tsx` is.
- The layout protects pages only. Check the user in each `app.Action` and `app.Handle` too.

### Live pages

Call `useLive("notes")` in the page and `app.Publish("notes")` in Go after a change. Solo sends only a signal. Then the page asks its loader for new data, so each visitor gets only their own data. The state of the page stays.

- All visitors can listen to all topics. Do not put a secret in the name of a topic.
- The signal reaches only the visitors of this program. If you run more than one copy, each copy must call `app.Publish`.
- A signal before the connection opens is lost. The next signal gets the new data.

### Static pages

```go
app.Static("/about", "/docs/start")
```

`solo build` draws these addresses one time. Then the server sends the ready pages and does not run the loaders. The data changes only with a new build.

- The page is the same for all visitors. `solo.Shared` and `solo.Layout` see a visitor without cookies, so do not show the name of the user on a static page.
- A static page does not check a login.
- An address with a query, for example `/about?x=1`, is not static.
- `solo dev` draws these pages for each request.

### Numbers and dates

`toLocaleString`, `Intl.NumberFormat`, `Intl.DateTimeFormat`, `Intl.RelativeTimeFormat`, `Intl.ListFormat` and `Intl.PluralRules` work on the server in English (`en-US`), with dates in UTC. Give the locale and the time zone, so the server and the browser make the same text:

```tsx
new Date(note.at).toLocaleDateString("en-US", { dateStyle: "long", timeZone: "UTC" })
```

Other languages, other time zones and some options give an error on the server. For these, use `<ClientOnly>` or format the value in Go.

## How it works

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/program-dark.svg">
  <img src=".github/program-light.svg" width="840" alt="One program, bin/my-app, contains the Go server, the JavaScript engine, the React pages and the web files. It sends HTML to the browser, and then React starts there.">
</picture>

1. `vite build` makes two builds: files for the browser, and one `ssr.js` with all pages. Go puts both in the program.
   `solo build` also runs the program one time, to write the types and draw the static pages.
2. For a request, Go runs your loader and turns the props into JSON.
3. An engine from a small pool runs `ssr.js`, and React gives the HTML back.
4. Go sends the head, the HTML and the JSON. The browser starts React on the same HTML.
5. A `<Link>` asks for the same address with the header `X-Solo`. Then Go sends only the JSON.

## Speed

One list page, one processor core, Apple silicon, Go 1.26, Node.js 22, React 19:

| Links on the page | Solo | Solo with cache | The same code in Node.js |
| --- | --- | --- | --- |
| 10 | 0.6 ms | under 0.001 ms | 0.03 ms |
| 100 | 3.2 ms | 0.002 ms | 0.10 ms |
| 1000 | 29 ms | 0.016 ms | 0.85 ms |

The starter app used 31 MB of memory after 400 page loads.

To measure your own app, run `SOLO_BENCH=/path/to/app/web/dist go test -bench . -run none`. The app needs a page with the name `home`.

## Work on Solo

```sh
go install ./cmd/solo
solo new --framework /path/to/solo my-app   # an app that uses this folder

go test -race ./...
cd e2e && pnpm install
pnpm test                  # makes a new app and tests it in Chrome
pnpm test:parts            # the same with Tailwind, SQLite and login
```

After a change in the `react` folder, run `pnpm install --force` in `web` of your app. To use another browser for the tests, set `CHROME` to its program. After a change in `testdata/intl.mjs`, run `node testdata/intl.mjs`.

## License

[MIT](LICENSE)
