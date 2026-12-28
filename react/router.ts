import { createContext, type ComponentType, type ReactNode } from "react"

export interface FormState {
  action: string
  errors: Record<string, string>
  values: Record<string, string>
}

/** The data around the props of a page. */
export interface Extra {
  layouts?: Record<string, Record<string, unknown>>
  shared?: Record<string, unknown>
  flash?: string
  form?: FormState
}

export interface View extends Extra {
  component: string
  url: string
  title: string
  build: string
  props: Record<string, unknown>
  /** The code of the page. Only the answer to a prefetch has it. */
  files?: string[]
}

export interface PageState {
  url: string
  component: string
  /** True while the next page loads. */
  loading: boolean
  /** The text from solo.Flash in Go, or "". */
  flash: string
}

export interface PageData extends PageState {
  shared: object
  form?: FormState
}

export type PageComponent = ComponentType<Record<string, unknown>>

/** A layout gets the props of the page, and the page as children. */
export type LayoutComponent = ComponentType<Record<string, unknown> & { children: ReactNode }>

/** The code of one page. The outer layout is the first. */
export interface PageCode {
  Page: PageComponent
  layouts: { file: string; Layout: LayoutComponent }[]
}

export interface State extends PageCode {
  view: View
  loading: boolean
}

export const PageContext = createContext<PageData>({ url: "/", component: "", loading: false, flash: "", shared: {} })

type Mode = "push" | "replace" | "back"

let state: State | undefined
let loadPage: (component: string) => Promise<PageCode>
let turn = 0
const listeners = new Set<() => void>()

export const subscribe = (listener: () => void) => {
  listeners.add(listener)
  return () => void listeners.delete(listener)
}

export function getState(): State {
  if (!state) throw new Error("The page did not start yet")
  return state
}

function setState(next: State) {
  state = next
  for (const listener of listeners) listener()
}

const address = (url: URL | Location) => url.pathname + url.search

function isView(value: unknown): value is View {
  return typeof value === "object" && value !== null && "component" in value && "props" in value && "build" in value
}

interface Answer {
  /** Undefined when the address is not a page of this build. */
  view?: View
  redirected: boolean
}

async function get(to: string, early = false): Promise<Answer> {
  const response = await fetch(to, { headers: early ? { "X-Solo": "1", "X-Solo-Prefetch": "1" } : { "X-Solo": "1" } })
  const view: unknown = response.headers.has("X-Solo") ? await response.json() : undefined
  // After a deploy the old scripts do not fit the new data.
  return { view: isView(view) && view.build === getState().view.build ? view : undefined, redirected: response.redirected }
}

const fresh = 5000 // milliseconds
const early = new Map<string, { answer: Promise<Answer | undefined>; until: number }>()

/** Forgets the pages that came early, because the data changed. */
export const forget = () => early.clear()

/** Gets a page before the visitor clicks. A page that is older than 5 seconds is not used. */
export function prefetch(to: string) {
  const target = new URL(to, location.href)
  const url = address(target)
  if (target.origin !== location.origin || url === getState().view.url) return
  if ((early.get(url)?.until ?? 0) > Date.now()) return
  const answer = get(url, true).then((found) => {
    // The hints get the files but do not run them, so the styles of the next page do not touch this one.
    for (const name of found.view?.files ?? []) hint("/" + name)
    return found
  }).catch(() => undefined)
  early.set(url, { answer, until: Date.now() + fresh })
}

const hinted = new Set<string>()

function hint(href: string) {
  if (hinted.has(href) || document.querySelector(`link[href="${CSS.escape(href)}"]`)) return
  hinted.add(href)
  const link = document.createElement("link")
  link.rel = href.endsWith(".css") ? "prefetch" : "modulepreload"
  link.href = href
  document.head.append(link)
}

async function take(url: string) {
  const found = early.get(url)
  early.delete(url)
  const answer = found && found.until > Date.now() ? await found.answer : undefined
  return answer?.view ? answer : get(url)
}

const savedScroll = (saved: unknown) =>
  typeof saved === "object" && saved !== null && "scroll" in saved && typeof saved.scroll === "number" ? saved.scroll : 0

/** Opens an address without a full page load. It falls back to a full load when that is not possible. */
export async function visit(to: string, mode: Mode) {
  const target = new URL(to, location.href)
  if (target.origin !== location.origin) return location.assign(target.href)
  const mine = ++turn
  const current = getState()
  const samePage = address(target) === current.view.url
  const full = () => (mode === "push" ? location.assign(target.href) : location.replace(target.href))
  setState({ ...current, loading: true })
  try {
    if (mode === "replace") forget()
    const { view, redirected } = await (mode === "push" ? take(address(target)) : get(address(target)))
    if (mine !== turn) return
    if (!view) return full()
    const code = await loadPage(view.component)
    if (mine !== turn) return
    const href = view.url + (redirected ? "" : target.hash)
    const scroll = mode === "back" ? savedScroll(history.state) : mode === "replace" && samePage ? scrollY : 0
    if (mode === "push") history.pushState({ scroll }, "", href)
    else history.replaceState({ scroll }, "", href)
    document.title = view.title
    setState({ view, ...code, loading: false })
    requestAnimationFrame(() => {
      const anchor = mode !== "back" && target.hash ? document.getElementById(decodeURIComponent(target.hash.slice(1))) : null
      if (anchor) anchor.scrollIntoView()
      else scrollTo(0, scroll)
    })
  } catch {
    if (mine === turn) full()
  }
}

/** Gets new data for this page. The visitor sees no loading, and a click of the visitor always wins. */
export async function update() {
  const mine = turn
  const before = getState()
  if (before.loading) return // the next page has new data
  forget()
  const { view } = await get(before.view.url)
  if (mine !== turn || !view) return
  if (view.url !== before.view.url) return visit(view.url, "replace") // for example to the login
  const code = await loadPage(view.component)
  if (mine !== turn) return
  document.title = view.title
  // A message or the errors of a form stay on the page.
  setState({ view: { ...view, flash: view.flash ?? before.view.flash, form: view.form ?? before.view.form }, ...code, loading: false })
}

export function startRouter(first: State, load: (component: string) => Promise<PageCode>) {
  state = first
  loadPage = load
  history.scrollRestoration = "manual"
  const reload = savedScroll(history.state)
  if (reload > 0) requestAnimationFrame(() => scrollTo(0, reload))
  let timer: ReturnType<typeof setTimeout> | undefined
  addEventListener("scroll", () => {
    clearTimeout(timer)
    // While the next page loads, the address can already be the one of that page.
    timer = setTimeout(() => {
      if (!getState().loading) history.replaceState({ scroll: scrollY }, "")
    }, 100)
  }, { passive: true })
  addEventListener("popstate", (event) => {
    clearTimeout(timer)
    if (address(location) !== getState().view.url) return void visit(location.href, "back")
    turn++ // the visitor went back before the next page came
    if (getState().loading) setState({ ...getState(), loading: false })
    if (event.state) scrollTo(0, savedScroll(event.state))
  })
}
