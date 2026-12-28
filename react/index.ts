import { createElement, useContext, useSyncExternalStore, type ComponentProps, type MouseEvent, type ReactNode } from "react"
import { getState, PageContext, visit, type PageState } from "./router"

export type { PageState }

/** The address of this page, the name of its component, and if the next page loads now. */
export const usePage = (): PageState => useContext(PageContext)

/** Opens an address of this app. Use it only in the browser, for example in an event. */
export const navigate = (to: string, options?: { replace?: boolean }) => visit(to, options?.replace ? "replace" : "push")

/** Loads the data of this page again. */
export const refresh = () => visit(getState().view.url, "replace")

/** A normal link that opens pages of this app without a full page load. */
export function Link({ onClick, ...props }: ComponentProps<"a"> & { href: string }) {
  return createElement("a", {
    ...props,
    onClick(event: MouseEvent<HTMLAnchorElement>) {
      onClick?.(event)
      const link = event.currentTarget
      if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
      if (link.origin !== location.origin || (link.target && link.target !== "_self") || link.hasAttribute("download")) return
      // The browser moves inside the page by itself.
      if (link.hash && link.pathname + link.search === location.pathname + location.search) return
      event.preventDefault()
      void navigate(link.href)
    },
  })
}

const never = () => () => {}

/** Draws its children only in the browser, for example a date in the time zone of the visitor. */
export function ClientOnly({ children, fallback = null }: { children: () => ReactNode; fallback?: ReactNode }) {
  const ready = useSyncExternalStore(never, () => true, () => false)
  return ready ? children() : fallback
}
