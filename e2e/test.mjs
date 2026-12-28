// Tests a new starter app in Chrome: first as one built program, then with "solo dev".
// Needs Go, pnpm and Chrome. Run: pnpm install && pnpm test
import { execFileSync, spawn } from "node:child_process"
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs"
import { tmpdir } from "node:os"
import path from "node:path"
import { chromium } from "playwright-core"

const source = path.resolve(import.meta.dirname, "..")
const tmp = mkdtempSync(path.join(tmpdir(), "solo-e2e-"))
const dir = path.join(tmp, "demo-app")
const solo = path.join(tmp, "solo")
const run = (cwd, name, ...args) => execFileSync(name, args, { cwd, stdio: ["ignore", "ignore", "inherit"] })
let failed = 0
const check = async (name, test) => {
  try {
    const result = await test()
    if (result === false) throw new Error("wrong result")
    console.log("ok  ", name)
  } catch (error) {
    failed++
    console.log("FAIL", name, String(error.message).split("\n").filter((line) => /^\s*[+-] |rror/.test(line)).slice(0, 8).join(" | "))
  }
}
const children = []
async function start(port, name, ...args) {
  const child = spawn(name, args, { cwd: dir, env: { ...process.env, ADDR: `127.0.0.1:${port}` }, stdio: ["ignore", "pipe", "pipe"] })
  child.text = ""
  for (const stream of [child.stdout, child.stderr]) stream.on("data", (data) => (child.text += data))
  children.push(child)
  await until(() => fetch(`http://127.0.0.1:${port}/`).then((r) => r.ok, () => false), 30000)
  return child
}
async function until(test, time = 6000) {
  const end = Date.now() + time
  while (!(await test())) {
    if (Date.now() > end) throw new Error("waited too long")
    await new Promise((done) => setTimeout(done, 100))
  }
}
const edit = (file, from, to) => {
  const name = path.join(dir, file)
  const text = readFileSync(name, "utf8")
  if (!text.includes(from)) throw new Error(`${file} has no ${from}`)
  writeFileSync(name, text.replace(from, to))
}

// Adds pages with layouts to the starter app: docs/layout.tsx, and docs/guide/layout.tsx inside it.
function addLayouts() {
  const files = {
    "docs/layout.tsx": `import { useState, type ReactNode } from "react"
import { Link } from "@mcnaveen/solo"
import "./layout.css"
export default function DocsLayout({ user, children }: { user: string; children: ReactNode }) {
  const [count, setCount] = useState(0)
  return (
    <section id="docs">
      <p>Docs for {user}</p>
      <button onClick={() => setCount(count + 1)}>Count {count}</button>
      <nav><Link href="/docs">Index</Link> <Link href="/docs/guide/one">One</Link> <Link href="/docs/guide/two">Two</Link></nav>
      {children}
    </section>
  )
}`,
    "docs/layout.css": "#docs h1 { color: rgb(255, 0, 0) }",
    "docs/index.tsx": `export default function Docs() { return <h1>Docs index</h1> }`,
    "docs/guide/layout.tsx": `import type { ReactNode } from "react"
export default function GuideLayout({ step, children }: { step: string; children: ReactNode }) {
  return <div id="guide"><p>Step {step}</p>{children}</div>
}`,
    "docs/guide/step.css": "#docs h1 { color: rgb(0, 0, 255) }",
    "docs/guide/step.tsx": `import { useState } from "react"
import "./step.css"
export default function Step({ step }: { step: string }) {
  const [open, setOpen] = useState(false)
  return <><h1>Guide {step}</h1><button onClick={() => setOpen(true)}>{open ? "Opened" : "Closed"}</button></>
}`,
  }
  addPages(files)
  edit("main.go", "\t// The form works", `	app.Page("/docs", "docs/index", func(r *http.Request) (solo.Page, error) {
		return solo.Page{Title: "Docs", Props: map[string]any{"user": "Ann"}}, nil
	})
	app.Page("/docs/guide/{step}", "docs/guide/step", func(r *http.Request) (solo.Page, error) {
		return solo.Page{Title: "Guide", Props: map[string]any{"user": "Ann", "step": r.PathValue("step")}}, nil
	})
	// The form works`)
}

function addPages(files) {
  for (const [name, text] of Object.entries(files)) {
    const file = path.join(dir, "web/pages", name)
    mkdirSync(path.dirname(file), { recursive: true })
    writeFileSync(file, text)
  }
}

// Adds pages for the data of a layout, the shared data, live updates, static pages, numbers and mistakes.
function addFeatures() {
  addPages({
    "team/layout.tsx": `import type { ReactNode } from "react"
import { Link, useShared } from "@mcnaveen/solo"
import type { LayoutProps } from "../../solo.gen"
export default function TeamLayout({ team, children }: LayoutProps<"team"> & { children: ReactNode }) {
  return <section><p>Team {team}, by {useShared().site}</p><Link href="/team/2">Second</Link>{children}</section>
}`,
    "team/member.tsx": `import type { Props } from "../../solo.gen"
export default function Member({ name, tags }: Props<"team/member">) {
  return <h1>Member {name} {tags.length}</h1>
}`,
    "live.tsx": `import { useLive } from "@mcnaveen/solo"
import type { Props } from "../solo.gen"
export default function Live({ count }: Props<"live">) {
  useLive("notes")
  return <><h1>Count {count}</h1><input aria-label="Draft" /></>
}`,
    "about.tsx": `import { Link } from "@mcnaveen/solo"
import type { Props } from "../solo.gen"
import "./about.css"
export default function About({ made }: Props<"about">) {
  return <><h1>About</h1><p id="made">{made}</p><Link href="/numbers">Numbers</Link> <Link href="/export">Export</Link></>
}`,
    "about.css": "h1 { letter-spacing: 3px }",
    "numbers.tsx": `import { Link } from "@mcnaveen/solo"
export default function Numbers() {
  return <><h1>{(1234.5).toLocaleString("en-US", { style: "currency", currency: "USD" })}</h1><p>{new Date(0).toLocaleDateString("en-US", { dateStyle: "long", timeZone: "UTC" })}</p><Link href="/about">About</Link></>
}`,
    "mistake.tsx": `interface Deep { value?: { name: string } }

const nameOf = (deep: Deep) => deep.value!.name

export default function Mistake() {
  const text = typeof window === "undefined" ? nameOf({}) : "Drawn in the browser"
  return <h1>{text}</h1>
}`,
  })
  edit("main.go", "type HomeProps struct", `type TeamLayout struct {
	Team string \`json:"team"\`
}

type Member struct {
	Name string   \`json:"name"\`
	Tags []string \`json:"tags"\`
}

type Site struct {
	Site string \`json:"site"\`
}

type Live struct {
	Count int \`json:"count"\`
}

type About struct {
	Made string \`json:"made"\`
}

type HomeProps struct`)
  edit("main.go", "\t// The form works", `	solo.Shared(app, func(r *http.Request) (Site, error) { return Site{"Solo"}, nil })
	solo.Layout(app, "team", func(r *http.Request) (TeamLayout, error) {
		if r.URL.Query().Has("stranger") {
			return TeamLayout{}, solo.Redirect("/")
		}
		return TeamLayout{"Blue"}, nil
	})
	solo.Route(app, "/team/{name}", "team/member", func(r *http.Request) (Member, solo.Page, error) {
		return Member{Name: r.PathValue("name")}, solo.Page{Title: "Member"}, nil // Tags is nil
	})
	solo.Route(app, "/live", "live", func(r *http.Request) (Live, solo.Page, error) {
		notes, err := store.all()
		return Live{len(notes)}, solo.Page{Title: "Live"}, err
	})
	solo.Route(app, "/about", "about", func(r *http.Request) (About, solo.Page, error) {
		return About{strconv.FormatInt(time.Now().UnixNano(), 10)}, solo.Page{Title: "About"}, nil
	})
	app.Static("/about", "/team/static")
	app.Page("/numbers", "numbers", func(r *http.Request) (solo.Page, error) { return solo.Page{Title: "Numbers"}, nil })
	app.Page("/mistake", "mistake", func(r *http.Request) (solo.Page, error) { return solo.Page{}, nil })
	app.HandleFunc("GET /export", func(w http.ResponseWriter, r *http.Request) {
		log.Print("export runs")
		w.Write([]byte("a,b"))
	})
	// The form works`)
  edit("main.go", '\t"strings"\n', '\t"strings"\n\t"time"\n')
  edit("main.go", "\t\tsolo.Flash(", '\t\tapp.Publish("notes")\n\t\tsolo.Flash(')
}

const browser = await chromium.launch(process.env.CHROME ? { executablePath: process.env.CHROME } : { channel: "chrome" })
async function open(url) {
  const page = await browser.newPage()
  page.setDefaultTimeout(8000)
  page.problems = []
  page.loads = 0
  page.on("console", (m) => ["error", "warning"].includes(m.type()) && page.problems.push(m.text().slice(0, 3000)))
  page.on("pageerror", (e) => page.problems.push(e.message.slice(0, 300)))
  page.on("request", (r) => r.isNavigationRequest() && page.loads++)
  await page.goto(url)
  return page
}

async function program() {
  const A = "http://127.0.0.1:4461"
  const app = await start(4461, path.join(dir, "bin", "demo-app"))
  await check("the server sends the full page", async () => {
    const html = await (await fetch(A)).text()
    return html.includes("Go has the data</a>") && html.includes("<title>demo-app</title>")
  })
  const p = await open(A)
  await check("the page works and React kept the server HTML", async () => {
    // React removes this mark if it draws the page again.
    const q = await browser.newPage()
    await q.route("**/assets/client-*.js", async (route) => { await new Promise((r) => setTimeout(r, 300)); await route.continue() })
    await q.goto(A, { waitUntil: "commit" })
    await q.locator("h1").evaluate((e) => e.setAttribute("data-mark", "1"))
    await q.getByLabel("Title").waitFor()
    await q.waitForLoadState("networkidle")
    await q.getByLabel("Title").fill("abc")
    await q.getByText("77 characters left").waitFor()
    return (await q.locator("h1[data-mark]").count()) === 1
  })
  await check("a link opens a page without a full load", async () => {
    await p.getByRole("link", { name: "Go has the data" }).click()
    await p.getByRole("heading", { name: "Go has the data" }).waitFor()
    return p.loads === 1 && p.url() === A + "/notes/1" && (await p.title()) === "Go has the data"
  })
  await check("back and forward work", async () => {
    await p.goBack()
    await p.getByRole("heading", { name: "Notes" }).waitFor()
    await p.goForward()
    await p.getByRole("heading", { name: "Go has the data" }).waitFor()
    return p.loads === 1
  })
  await check("the date shows only in the browser", async () => {
    const html = await (await fetch(A + "/notes/1")).text()
    const day = new Date().toISOString().slice(0, 10)
    return html.includes(`>${day}</p>`) && (await p.locator("article .quiet").innerText()) !== day
  })
  await check("a form adds a note, and text is safe", async () => {
    await p.goto(A)
    await p.getByLabel("Title").fill("<img src=x onerror=alert(1)> é🙏")
    await p.getByRole("button", { name: "Add note" }).click()
    await p.getByRole("heading", { name: "<img src=x" }).waitFor()
    return (await p.locator("img").count()) === 0 && p.url() === A + "/notes/3"
  })
  await check("a form from another site is refused", async () => (await fetch(A + "/notes", { method: "POST", headers: { "Sec-Fetch-Site": "cross-site" } })).status === 403)
  await check("scroll position stays after back", async () => {
    for (let i = 0; i < 40; i++) await fetch(A + "/notes", { method: "POST", body: new URLSearchParams({ title: `Note ${i}` }), redirect: "manual" })
    await p.goto(A)
    await p.getByRole("link", { name: "Note 30" }).scrollIntoViewIfNeeded()
    await p.waitForTimeout(250)
    const before = await p.evaluate(() => scrollY)
    await p.getByRole("link", { name: "Note 30" }).click()
    await p.getByRole("heading", { name: "Note 30" }).waitFor()
    await p.waitForTimeout(250)
    if ((await p.evaluate(() => scrollY)) !== 0) return false
    await p.goBack()
    await p.getByRole("heading", { name: "Notes" }).waitFor()
    await until(async () => Math.abs((await p.evaluate(() => scrollY)) - before) < 2)
    return before > 200
  })
  await check("the server draws the layouts around the page", async () => {
    const html = await (await fetch(A + "/docs/guide/one")).text()
    const parts = ["<main>", 'id="docs"', "Docs for", 'id="guide"', "Guide <!-- -->one</h1>"].map((s) => html.indexOf(s))
    const outside = await (await fetch(A)).text()
    return parts.every((at, i) => at > (parts[i - 1] ?? -1)) && !outside.includes('id="docs"')
  })
  await check("a layout keeps its state, and the page does not", async () => {
    await p.goto(A + "/docs")
    const loads = p.loads
    await p.getByRole("button", { name: "Count 0" }).click()
    await p.getByRole("link", { name: "One" }).click()
    await p.getByRole("heading", { name: "Guide one" }).waitFor()
    await p.getByText("Step one").waitFor()
    await p.getByRole("button", { name: "Closed" }).click()
    await p.getByRole("link", { name: "Two" }).click()
    await p.getByRole("heading", { name: "Guide two" }).waitFor()
    await p.getByRole("button", { name: "Closed" }).waitFor()
    await p.getByRole("button", { name: "Count 1" }).waitFor()
    await p.getByRole("link", { name: "Index" }).click()
    await p.getByRole("heading", { name: "Docs index" }).waitFor()
    return (await p.locator("#guide").count()) === 0 && (await p.getByRole("button", { name: "Count 1" }).isVisible()) && p.loads === loads
  })
  await check("the styles of a page win over the styles of its layout", async () => {
    const color = () => p.locator("#docs h1").evaluate((e) => getComputedStyle(e).color)
    await p.goto(A + "/docs/guide/one")
    const full = await color()
    await p.goto(A)
    await p.evaluate(() => { // the starter page has no link to the docs
      const link = document.querySelector("header a")
      link.setAttribute("href", "/docs/guide/two")
      link.click()
    })
    await p.getByRole("heading", { name: "Guide two" }).waitFor()
    return full === "rgb(0, 0, 255)" && (await color()) === full
  })
  await check("the files are compressed", async () => {
    const script = (await (await fetch(A)).text()).match(/src="(\/assets\/client-[^"]+)"/)[1]
    const ask = async (encoding) => {
      const r = await fetch(A + script, { headers: { "Accept-Encoding": encoding } })
      return { kind: r.headers.get("content-encoding"), type: r.headers.get("content-type"), text: await r.text() }
    }
    const [br, gz, no] = [await ask("gzip, br"), await ask("gzip"), await ask("identity")]
    return br.kind === "br" && gz.kind === "gzip" && !no.kind && br.type.includes("javascript") && br.text === no.text && gz.text === no.text
  })
  await check("a link gets the page before the click, and uses it", async () => {
    await p.goto(A + "/numbers")
    const asked = []
    const note = (r) => r.headers()["x-solo"] && asked.push(r.headers()["x-solo-prefetch"] ? "early" : "click")
    p.on("request", note)
    const loads = p.loads
    await p.getByRole("link", { name: "About" }).hover()
    await until(() => p.evaluate(() => document.querySelectorAll('link[rel="modulepreload"][href*="about"], link[rel="prefetch"][href*="about"]').length === 2))
    const early = await p.locator("h1").evaluate((e) => getComputedStyle(e).letterSpacing)
    await p.getByRole("link", { name: "About" }).click()
    await p.getByRole("heading", { name: "About" }).waitFor()
    p.off("request", note)
    return asked.join() === "early" && early === "normal" && p.loads === loads && p.url() === A + "/about"
  })
  await check("a prefetch does not run a Go handler", async () => {
    await p.getByRole("link", { name: "Export" }).hover()
    await p.waitForTimeout(400)
    return !app.text.includes("export runs") && (await (await fetch(A + "/export")).text()) === "a,b"
  })
  await check("a form shows the mistakes without a page load", async () => {
    await p.goto(A)
    const loads = p.loads
    await p.getByLabel("Text").fill("my text")
    await p.getByRole("button", { name: "Add note" }).click()
    await p.getByText("Write a title.").waitFor()
    if ((await p.getByLabel("Text").inputValue()) !== "my text") return false
    await p.getByLabel("Title").fill("Correct")
    await p.getByRole("button", { name: "Add note" }).click()
    await p.getByRole("heading", { name: "Correct" }).waitFor()
    await p.getByText("The note is saved.").waitFor()
    if (p.loads !== loads) return false
    await p.getByRole("link", { name: "demo-app" }).click()
    await p.getByRole("heading", { name: "Notes" }).waitFor()
    return (await p.getByText("The note is saved.").count()) === 0
  })
  await check("a form shows the mistakes without JavaScript too", async () => {
    const q = await (await browser.newContext({ javaScriptEnabled: false })).newPage()
    await q.goto(A)
    await q.getByLabel("Text").fill("my text")
    await q.getByRole("button", { name: "Add note" }).click()
    await q.getByText("Write a title.").waitFor()
    if (q.url() !== A + "/" || (await q.getByLabel("Text").inputValue()) !== "my text") return false
    await q.reload()
    return (await q.getByText("Write a title.").count()) === 0
  })
  await check("a layout has its own data, and the shared data is on all pages", async () => {
    const html = await (await fetch(A + "/team/1")).text()
    if (!html.includes("Team <!-- -->Blue<!-- -->, by <!-- -->Solo") || !html.includes("Member <!-- -->1<!-- --> <!-- -->0</h1>")) return false
    await p.goto(A + "/team/1")
    await p.getByRole("link", { name: "Second" }).click()
    await p.getByRole("heading", { name: "Member 2 0" }).waitFor()
    await p.getByText("Team Blue, by Solo").waitFor()
    const refused = await fetch(A + "/team/1?stranger", { redirect: "manual" })
    return refused.status === 303 && refused.headers.get("location") === "/"
  })
  await check("a page gets new data live, and the state stays", async () => {
    await p.goto(A + "/live")
    const loads = p.loads
    const count = Number((await p.locator("h1").innerText()).split(" ")[1])
    await p.getByLabel("Draft").fill("keep")
    await p.waitForTimeout(300)
    await fetch(A + "/notes", { method: "POST", body: new URLSearchParams({ title: "From another visitor" }), redirect: "manual" })
    await p.getByRole("heading", { name: "Count " + (count + 1) }).waitFor()
    return (await p.getByLabel("Draft").inputValue()) === "keep" && p.loads === loads
  })
  await check("a static page is from the build, and works as a page", async () => {
    const made = async (at) => (await (await fetch(A + at)).text()).match(/id="made">(\d+)</)[1]
    const [one, two, drawn] = [await made("/about"), await made("/about"), await made("/about?x=1")]
    await p.goto(A + "/about")
    const loads = p.loads
    await p.getByRole("link", { name: "Numbers" }).click()
    await p.getByRole("heading", { name: "$1,234.50" }).waitFor()
    await p.goBack()
    await p.getByText(one).waitFor()
    return one === two && drawn !== one && p.loads === loads
  })
  await check("numbers and dates are in the server HTML", async () => {
    const html = await (await fetch(A + "/numbers")).text()
    return html.includes("$1,234.50</h1><p>January 1, 1970</p>")
  })
  await check("no errors in the browser or on the server", () => {
    const problems = p.problems.filter((text) => !text.includes("422")) // the answer to a form with mistakes
    if (problems.length) throw new Error("error: " + problems.join("; "))
    if (app.text.includes("solo:")) throw new Error("error: " + app.text)
  })
  await check("the log has the file and line of a mistake, and the page still shows", async () => {
    const q = await open(A + "/mistake")
    await q.getByRole("heading", { name: "Drawn in the browser" }).waitFor()
    if (!/web\/pages\/mistake\.tsx:3:\d+/.test(app.text)) throw new Error("error: " + app.text)
    return !(await (await fetch(A + "/mistake")).text()).includes("mistake.tsx")
  })
  await check("an unknown page is a 404", async () => {
    const r = await fetch(A + "/nothing")
    return r.status === 404 && (await r.text()).includes("This page does not exist")
  })
  await check("the page works without JavaScript", async () => {
    const q = await (await browser.newContext({ javaScriptEnabled: false })).newPage()
    await q.goto(A)
    await q.getByRole("link", { name: "Go has the data" }).click()
    return q.getByRole("heading", { name: "Go has the data" }).isVisible()
  })
  await check("the program stops after SIGTERM, also with a live page", async () => {
    const q = await open(A + "/live")
    await q.waitForTimeout(300)
    app.kill("SIGTERM")
    await until(() => app.exitCode === 0, 8000) // Go waits 5 seconds for a connection without a request
  })
}

async function development() {
  const B = "http://127.0.0.1:4462"
  const dev = await start(4462, solo, "dev")
  const d = await open(B)
  await check("the server draws the page in dev too", async () => (await (await fetch(B)).text()).includes("Go has the data</a>"))
  await check("a change in React shows without a reload, and the state stays", async () => {
    await d.getByLabel("Title").fill("keep")
    await d.getByText("76 characters left").waitFor()
    edit("web/pages/home.tsx", "<h1>Notes</h1>", "<h1>All notes</h1>")
    await d.getByRole("heading", { name: "All notes" }).waitFor()
    return (await d.getByLabel("Title").inputValue()) === "keep" && d.loads === 1
  })
  await check("the server page has the change", () => until(async () => (await (await fetch(B)).text()).includes("All notes</h1>")))
  await check("a picture has the same address on the server and in the browser", async () => {
    writeFileSync(path.join(dir, "web/dot.svg"), '<svg xmlns="http://www.w3.org/2000/svg" width="8" height="8"><rect width="8" height="8"/></svg>')
    edit("web/pages/home.tsx", "export default", 'import dot from "../dot.svg"\n\nexport default')
    edit("web/pages/home.tsx", "<h1>All notes</h1>", '<h1>All notes</h1><img src={dot} alt="dot" />')
    await until(async () => (await (await fetch(B)).text()).includes('src="/dot.svg"'))
    await d.goto(B)
    await until(() => d.getByAltText("dot").evaluate((e) => e.naturalWidth === 8))
  })
  await check("a change in a layout shows without a reload, and the state stays", async () => {
    await d.goto(B + "/docs/guide/one")
    const loads = d.loads
    await d.getByRole("button", { name: "Count 0" }).click()
    await d.getByRole("button", { name: "Count 1" }).waitFor()
    edit("web/pages/docs/layout.tsx", "Docs for", "Manual for")
    await d.getByText("Manual for Ann").waitFor()
    await until(async () => (await (await fetch(B + "/docs/guide/one")).text()).includes("Manual for"))
    return (await d.getByRole("button", { name: "Count 1" }).isVisible()) && d.loads === loads
  })
  await check("no errors in dev", () => {
    if (d.problems.length) throw new Error(d.problems.join("; "))
  })
  await check("a mistake on the server shows over the page in dev, with the source", async () => {
    const q = await open(B + "/mistake")
    const window = q.locator("vite-error-overlay")
    await window.waitFor()
    const text = await window.evaluate((e) => e.shadowRoot.textContent)
    return text.includes("web/pages/mistake.tsx:3:") && text.includes("const nameOf = (deep: Deep)")
  })
  await check("a change of a Go type changes the TypeScript type", async () => {
    edit("main.go", "json:\"team\"", "json:\"group\"")
    await until(() => readFileSync(path.join(dir, "web/solo.gen.ts"), "utf8").includes("group: string"), 20000)
    let text = ""
    try { execFileSync("pnpm", ["run", "check-types"], { cwd: path.join(dir, "web"), encoding: "utf8", stdio: "pipe" }) } catch (error) { text = error.stdout }
    edit("main.go", "json:\"group\"", "json:\"team\"")
    return text.includes("team/layout.tsx") && text.includes("'team'")
  })
  await check("a change in Go restarts the program", async () => {
    edit("store.go", "Go has the data", "Go has new data")
    await until(() => fetch(B).then((r) => r.text(), () => "").then((t) => t.includes("Go has new data</a>")), 20000)
  })
  await check("a page that uses window still shows, and the log says why", async () => {
    edit("web/pages/home.tsx", "return (", "const wide = window.innerWidth\n  return (")
    await until(async () => { await fetch(B); return dev.text.includes("window is not defined") })
    const q = await open(B)
    await q.getByRole("heading", { name: "All notes" }).waitFor()
  })
  await check("a mistake in the code does not stop dev", async () => {
    edit("web/pages/home.tsx", "return (", "return ((")
    await until(async () => { await fetch(B); return dev.text.includes("the server build failed") })
    edit("web/pages/home.tsx", "return ((", "return (")
    edit("web/pages/home.tsx", "const wide = window.innerWidth\n", "")
    await until(async () => (await (await fetch(B)).text()).includes("All notes</h1>"))
  })
  await check("Ctrl+C stops everything", async () => {
    dev.kill("SIGINT")
    await until(() => dev.exitCode !== null || dev.signalCode !== null)
    return fetch(B).then(() => false, () => true)
  })
  if (failed) console.log("\nLog of solo dev:\n" + dev.text.slice(-1500))
}

try {
  run(source, "go", "build", "-o", solo, "./cmd/solo")
  run(source, solo, "new", "--framework", source, dir)
  // Tests the package as npm gets it, and not the folder.
  const packed = JSON.parse(execFileSync("npm", ["pack", "--json", "--pack-destination", tmp], { cwd: path.join(source, "react"), encoding: "utf8" }))
  edit("web/package.json", `file:${source}/react`, `file:${path.join(tmp, packed[0].filename)}`)
  run(dir, "go", "mod", "tidy")
  run(path.join(dir, "web"), "pnpm", "install", "--reporter=silent")
  const types = readFileSync(path.join(dir, "web/solo.gen.ts"), "utf8")
  run(dir, solo, "build")
  await check("the starter app has the correct types file", () => readFileSync(path.join(dir, "web/solo.gen.ts"), "utf8") === types)
  addLayouts()
  addFeatures()
  run(dir, solo, "build")
  await check("types are correct", () => run(path.join(dir, "web"), "pnpm", "run", "check-types"))
  await check("solo new keeps a folder that has files", () => {
    try { execFileSync(solo, ["new", dir], { stdio: "ignore" }) } catch { return true }
    return false
  })
  await check("solo routes and solo doctor know the app", () => {
    const text = execFileSync(solo, ["routes"], { cwd: dir, encoding: "utf8" })
    const health = execFileSync(solo, ["doctor"], { cwd: dir, encoding: "utf8" })
    return /static +\/about +web\/pages\/about\.tsx +main\.About/.test(text) && /static +\/team\/static/.test(text) && !/problem|warning/.test(health)
  })

  await Promise.all([program(), development()])
} finally {
  await browser.close()
  for (const child of children) child.kill()
  rmSync(tmp, { recursive: true, force: true })
}
console.log(failed ? `\n${failed} failed` : "\nAll passed")
process.exitCode = failed ? 1 : 0
