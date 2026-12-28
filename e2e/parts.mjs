// Tests a starter app with all parts: solo new --with tailwind,sqlite,login. Run: pnpm test:parts
import { execFileSync, spawn } from "node:child_process"
import { mkdtempSync, readFileSync, rmSync } from "node:fs"
import { tmpdir } from "node:os"
import path from "node:path"
import { chromium } from "playwright-core"

const source = path.resolve(import.meta.dirname, "..")
const tmp = mkdtempSync(path.join(tmpdir(), "solo-parts-"))
const dir = path.join(tmp, "parts-app")
const solo = path.join(tmp, "solo")
const run = (cwd, name, ...args) => execFileSync(name, args, { cwd, stdio: ["ignore", "ignore", "inherit"] })
const A = "http://127.0.0.1:4463"
let failed = 0
const check = async (name, test) => {
  try {
    if ((await test()) === false) throw new Error("wrong result")
    console.log("ok  ", name)
  } catch (error) {
    failed++
    console.log("FAIL", name, String(error.message).slice(0, 600))
  }
}
let browser, app
try {
  run(source, "go", "build", "-o", solo, "./cmd/solo")
  run(source, solo, "new", "--framework", source, dir, "--with", "tailwind,sqlite,login")
  run(dir, "go", "mod", "tidy")
  run(path.join(dir, "web"), "pnpm", "install", "--reporter=silent")
  const types = readFileSync(path.join(dir, "web/solo.gen.ts"), "utf8")
  run(dir, solo, "build")
  await check("the types file is correct", () => readFileSync(path.join(dir, "web/solo.gen.ts"), "utf8") === types)
  await check("types are correct", () => run(path.join(dir, "web"), "pnpm", "run", "check-types"))

  browser = await chromium.launch(process.env.CHROME ? { executablePath: process.env.CHROME } : { channel: "chrome" })
  app = spawn(path.join(dir, "bin/parts-app"), { cwd: dir, env: { ...process.env, ADDR: "127.0.0.1:4463", DB: path.join(tmp, "test.db") }, stdio: "inherit" })
  for (let i = 0; i < 100 && !(await fetch(A).then(() => true, () => false)); i++) await new Promise((done) => setTimeout(done, 100))

  const visitor = async () => {
    const page = await (await browser.newContext()).newPage()
    page.setDefaultTimeout(8000)
    return page
  }
  const p = await visitor()
  const sign = async (page, email, password, button) => {
    await page.getByLabel("Email").fill(email)
    await page.getByLabel("Password").fill(password)
    await page.getByRole("button", { name: button }).click()
  }
  await check("a visitor without an account comes to the login", async () => {
    await p.goto(A)
    await p.getByRole("heading", { name: "Log in" }).waitFor()
    return p.url() === A + "/login" && (await fetch(A + "/notes", { method: "POST", body: new URLSearchParams({ title: "x" }), redirect: "manual" })).headers.get("location") === "/login"
  })
  await check("a new account opens the app", async () => {
    await p.getByRole("link", { name: "Make an account" }).click()
    await p.getByRole("heading", { name: "Make an account" }).waitFor()
    await sign(p, "ann@example.com", "short", "Make account")
    await p.getByText("Use 10 to 72 characters.").waitFor()
    await sign(p, "ann@example.com", "a long password", "Make account")
    await p.getByRole("heading", { name: "Notes" }).waitFor()
    await p.getByRole("button", { name: "Log out" }).waitFor()
  })
  await check("a note is only for its user", async () => {
    await p.getByLabel("Title").fill("Private")
    await p.getByRole("button", { name: "Add note" }).click()
    await p.getByRole("heading", { name: "Private" }).waitFor()
    const q = await visitor()
    await q.goto(A + "/signup")
    await sign(q, "bob@example.com", "a long password", "Make account")
    await q.getByRole("heading", { name: "Notes" }).waitFor()
    if (await q.getByText("Private").count()) return false
    return (await q.goto(p.url())).status() === 404
  })
  await check("log out and log in work", async () => {
    await p.getByRole("button", { name: "Log out" }).click()
    await p.getByRole("heading", { name: "Log in" }).waitFor()
    if (await p.getByRole("button", { name: "Log out" }).count()) return false
    await sign(p, "ann@example.com", "a wrong password", "Log in")
    await p.getByText("The email address or the password is wrong.").waitFor()
    await sign(p, "ann@example.com", "a long password", "Log in")
    await p.getByRole("link", { name: "Private" }).waitFor()
  })
  await check("the base layer of Tailwind has the starter styles", async () => (await p.locator(".app").evaluate((e) => getComputedStyle(e).maxWidth)) === "576px")
} finally {
  await browser?.close()
  app?.kill()
  rmSync(tmp, { recursive: true, force: true })
}
console.log(failed ? `\n${failed} failed` : "\nAll passed")
process.exitCode = failed ? 1 : 0
