// Tests a new starter app in Chrome: first as one built program, then with "solo dev".
// Needs Go, pnpm and Chrome. Run: pnpm install && pnpm test
import { execFileSync, spawn } from "node:child_process"
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs"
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

const browser = await chromium.launch({ channel: "chrome" })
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
  await check("no errors in the browser or on the server", () => {
    if (p.problems.length) throw new Error(p.problems.join("; "))
    if (app.text.includes("solo:")) throw new Error(app.text)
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
  await check("no errors in dev", () => {
    if (d.problems.length) throw new Error(d.problems.join("; "))
  })
  await check("a change in Go restarts the program", async () => {
    edit("main.go", "Go has the data", "Go has new data")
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
  run(source, solo, "new", dir)
  run(dir, "go", "mod", "tidy")
  run(path.join(dir, "web"), "pnpm", "install", "--reporter=silent")
  await check("types are correct", () => run(path.join(dir, "web"), "pnpm", "run", "check-types"))
  await check("solo new keeps a folder that has files", () => {
    try { execFileSync(solo, ["new", dir], { stdio: "ignore" }) } catch { return true }
    return false
  })
  run(dir, solo, "build")

  await Promise.all([program(), development()])
} finally {
  await browser.close()
  for (const child of children) child.kill()
  rmSync(tmp, { recursive: true, force: true })
}
console.log(failed ? `\n${failed} failed` : "\nAll passed")
process.exitCode = failed ? 1 : 0
