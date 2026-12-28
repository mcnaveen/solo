# Solo

![Solo: a web framework for Go and React, one program](.github/og.png)

> **Beta (0.1.0-beta.1).** The API can change in every version. Use it for experiments and small projects, not for work that must not fail.

Solo is a **web framework for Go and React**. Your app ships as one program. Go has the routes and the data. React draws the pages, first inside the Go program and then in the browser. The server needs no Node.js, no Bun and no CGO.

```go
app.Page("/notes/{id}", "note", func(r *http.Request) (solo.Page, error) {
    note, err := store.Find(r.PathValue("id"))
    if err != nil {
        return solo.Page{}, solo.ErrNotFound
    }
    return solo.Page{Title: note.Title, Props: map[string]any{"note": note}}, nil
})
```

```tsx
// web/pages/note.tsx
export default function NotePage({ note }: { note: Note }) {
  return <h1>{note.title}</h1>
}
```

## Start

You need Go 1.26, Node.js 22 and pnpm on the computer where you develop.

```sh
go install github.com/mcnaveen/solo/cmd/solo@v0.1.0-beta.1

solo new my-app
cd my-app
go mod tidy
(cd web && pnpm install)
solo dev                   # http://127.0.0.1:3000
solo build                 # makes bin/my-app
```

If the shell does not find `solo`, add `$(go env GOPATH)/bin` to your `PATH`.

To work on Solo itself, run `go install ./cmd/solo` in this folder and make an app with `solo new --framework /path/to/solo my-app`. After a change in the `react` folder, run `pnpm install --force` in `web` of that app.

## Advantages

- **One file to deploy.** The program contains the pages, the styles and the server. The starter app is about 16 MB.
- **Nothing to install on the server.** You can build for Linux on a Mac with `GOOS=linux GOARCH=amd64 solo build`.
- **Full HTML at first load.** Search engines and visitors without JavaScript get the page. React keeps this HTML (hydration).
- **Simple data flow.** One Go function gives the props of one page. There is no second API to write, and no code decides where it runs.
- **Fast links.** `<Link>` gets only JSON and the code of the next page.
- **A mistake in a page does not stop the site.** When the server cannot draw a page, the browser draws it, and the log says why.
- **Safe defaults.** Cross-site forms are refused, props are escaped, and cached pages never mix visitors.
- **Development is like production.** `solo dev` has hot reload, and it draws pages with the same engine as the final program.
- **Small.** The core is a few files that you can read in an hour. It is a normal `http.Handler`, so all Go middleware works.

## Disadvantages

- **Drawing is slow.** The JavaScript engine ([goja](https://github.com/dop251/goja)) has no JIT compiler. It was 22 to 37 times slower than Node.js in our test. See [Speed](#speed). Use `Cache` for busy pages.
- **The server has only a part of the browser APIs.** `Intl`, `toLocaleString`, `fetch` and `window` give an error on the server. Some npm packages need them. The page then shows without server HTML.
- **No streaming, no React Server Components, no server actions.** Go must have all data before the page starts. `lazy` and components that wait show only their fallback on the server.
- **Props have no shared types.** You write the TypeScript types by hand, and nothing checks them against Go.
- **Routes are only in Go.** There is no file router. Layouts come from folders, but a layout has no loader of its own.
- **You still need Node.js to build.** Only the server is free of it.
- **Module state stays between visitors.** The server uses an engine again, so never keep data of a visitor in a global variable.
- **New and not proven.** One starter app tests it. No large site uses this package.

### When to use it

| Good | Not good |
| --- | --- |
| Self-hosted tools, internal tools, content sites | Very large pages that are different for each visitor |
| Teams that like Go for the backend | Apps that need streaming or Server Components |
| Apps that must be easy to install | Teams that want a stable framework with many plugins: use Next.js or TanStack Start |

### Other projects

[Bifrost](https://github.com/3-lines-studio/bifrost) also joins Go and React. It draws with Bun, so it has streaming and more features, and it runs Bun processes next to Go. [gotossr](https://github.com/Xwudao/gotossr) draws with QuickJS or V8. Look at them too, and choose Solo if one pure Go program is the most important point.

## Status of the beta

| Part | State |
| --- | --- |
| Server drawing, hydration, layouts, links, forms, cache, 404 and 500 pages | Works, has tests |
| `solo new`, `solo dev`, `solo build` | Works, tested on macOS. It compiles for Windows and Linux, but nobody ran it there |
| Browsers | Tested in Chrome only |
| CSS in `solo dev` | Can show a short flash without styles. The built app does not have this |
| CSS frameworks and MDX through Vite plugins | Should work, not tested |
| React error text on the server | Has no names of your files, because the code is minified |
| Compressed responses | Not included. Use a proxy such as Caddy |

Next, in this order: TypeScript types from Go structs, compressed files, better error text, and tests on Linux and Windows.

## Guide

### Files

```
main.go               routes and data
web/app.tsx           goes around every page (optional)
web/pages/note.tsx    the page "note"
web/pages/blog/post.tsx   the page "blog/post"
web/pages/blog/layout.tsx goes around every page in "blog" (optional)
web/pages/404.tsx     for solo.ErrNotFound and unknown addresses
web/pages/500.tsx     for all other errors
web/public/           files with a fixed address, for example favicon.svg
```

### Go

| Name | Use |
| --- | --- |
| `solo.New(dist, solo.Options{})` | Makes the app. It is an `http.Handler` |
| `app.Page(pattern, component, loader)` | A React page. The pattern is the one of `http.ServeMux` |
| `app.Handle`, `app.HandleFunc` | A normal Go handler, for an API or a form |
| `solo.ErrNotFound` | Shows the 404 page |
| `solo.Redirect("/login")` | Sends the visitor to another address |
| `Page.Cache` | Keeps the HTML for some time. The loader still runs, so new data shows at once |
| `Page.Status`, `Page.Header` | HTTP status and headers, for example a cookie |
| `Page.Title`, `Description`, `Canonical`, `Image`, `NoIndex` | For search engines and social media |
| `Options.Head` | HTML for the head of every page |

**The visitor can read all props in the page source.** Give only the fields that the page needs, not a full database row.

### React

| Name | Use |
| --- | --- |
| `<Link href="/notes/1">` | A link without a full page load |
| `navigate(to)`, `refresh()` | The same from code. `refresh` gets new props for this page |
| `usePage()` | `url`, `component` and `loading` |
| `<ClientOnly>{() => ...}</ClientOnly>` | Draws only in the browser, for example a local date |

### Layouts

A file with the name `layout.tsx` goes around all pages in its folder and in the folders below it. `app.tsx` stays the outer one.

```tsx
// web/pages/blog/layout.tsx
export default function BlogLayout({ user, children }: { user: User; children: ReactNode }) {
  return <><Sidebar user={user} />{children}</>
}
```

- A layout gets **the same props as the page**. Each loader in the folder must give what the layout needs. Use a Go function for the shared part.
- A layout keeps its state while the visitor stays in its folder. The page starts new.
- The folder of the file counts, not the address. The page `blog.tsx` is not in the folder `blog`, but `blog/index.tsx` is.
- The pages `404` and `500` do not get the layout of a folder.
- `layout` is a reserved name, so it cannot be a page.

### Forms

Use a normal HTML form and a `POST` handler that ends with `http.Redirect(w, r, "/notes/1", http.StatusSeeOther)`. It also works without JavaScript. For a form without a page load, use `fetch` and then `refresh()`.

### How it works

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/program-dark.svg">
  <img src=".github/program-light.svg" width="840" alt="One program, bin/my-app, contains the Go server, the JavaScript engine, the React pages and the web files. It sends HTML to the browser, and then React starts there.">
</picture>

1. `vite build` makes two builds: files for the browser, and one `ssr.js` with all pages. Go puts both in the program.
2. For a request, Go runs your loader and turns the props into JSON.
3. An engine from a small pool runs `ssr.js`, and React gives the HTML back.
4. Go sends the head, the HTML and the JSON. The browser starts React on the same HTML.
5. A `<Link>` asks for the same address with the header `X-Solo`. Then Go sends only the JSON.

## Speed

One list page, one processor core, Apple silicon, Go 1.26, Node.js 22, React 19:

| Links on the page | Solo | Solo with cache | The same code in Node.js |
| --- | --- | --- | --- |
| 10 | 0.59 ms | under 0.001 ms | 0.03 ms |
| 100 | 3.3 ms | 0.002 ms | 0.10 ms |
| 1000 | 31 ms | 0.015 ms | 0.85 ms |

The starter app used 36 MB of memory after 400 page loads.

Measure your own app: `SOLO_BENCH=/path/to/app/web/dist go test -bench . -run none` (it needs a page with the name `home`).

## Test

```sh
go test -race ./...
cd e2e && pnpm install && pnpm test   # makes a new app and tests it in Chrome
```

## License

[MIT](LICENSE)
