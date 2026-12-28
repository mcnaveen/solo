import { createContext, type ComponentType, type ReactNode } from "react"

export interface View {
  component: string
  url: string
  title: string
  build: string
  props: Record<string, unknown>
}

export interface PageState {
  url: string
  component: string
  /** True while the next page loads. */
  loading: boolean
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

export const PageContext = createContext<PageState>({ url: "/", component: "", loading: false })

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
    const response = await fetch(address(target), { headers: { "X-Solo": "1" } })
    if (mine !== turn) return
    if (!response.headers.has("X-Solo")) return full()
    const view: unknown = await response.json()
    // After a deploy the old scripts do not fit the new data.
    if (!isView(view) || view.build !== current.view.build) return full()
    const code = await loadPage(view.component)
    if (mine !== turn) return
    const href = view.url + (response.redirected ? "" : target.hash)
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
