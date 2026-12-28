import { createElement, useContext, useEffect, useRef, useState, useSyncExternalStore, type ComponentProps, type FormEvent, type MouseEvent, type ReactNode } from "react"
import { listen } from "./live"
import { forget, getState, PageContext, prefetch, visit, type PageState } from "./router"

export type { PageState }

/** The data from solo.Shared in Go. The file web/solo.gen.ts gives the type. */
export interface Shared {}

/** The address of this page, the name of its component, the flash text, and if the next page loads now. */
export function usePage(): PageState {
  const { url, component, loading, flash } = useContext(PageContext)
  return { url, component, loading, flash }
}

/** The data that all pages get from solo.Shared in Go. */
export const useShared = () => useContext(PageContext).shared as Shared

/** Opens an address of this app. Use it only in the browser, for example in an event. */
export const navigate = (to: string, options?: { replace?: boolean }) => visit(to, options?.replace ? "replace" : "push")

/** Loads the data of this page again. */
export const refresh = () => visit(getState().view.url, "replace")

/** Loads the data of this page again after each app.Publish(topic) in Go. */
export function useLive(...topics: string[]) {
  const key = JSON.stringify(topics)
  useEffect(() => listen(JSON.parse(key) as string[]), [key])
}

type LinkProps = ComponentProps<"a"> & {
  href: string
  /** Gets the page when the pointer is on the link, so it opens faster. The default is true. */
  prefetch?: boolean
}

const savesData = () => "connection" in navigator && (navigator.connection as { saveData?: boolean } | undefined)?.saveData === true

// One timer for all links, because there is one pointer. Hooks in each link make the server slower.
let timer: ReturnType<typeof setTimeout> | undefined

function plan(link: HTMLAnchorElement, wait: number) {
  clearTimeout(timer)
  if (savesData() || (link.target && link.target !== "_self") || link.hasAttribute("download")) return
  timer = setTimeout(() => prefetch(link.href), wait)
}

/** A normal link that opens pages of this app without a full page load. */
export function Link({ onClick, onPointerEnter, onPointerLeave, onTouchStart, onFocus, prefetch: early = true, ...props }: LinkProps) {
  if (typeof document === "undefined") return createElement("a", props) // the server needs no events
  return createElement("a", {
    ...props,
    // A pointer that only moves over the link gets nothing.
    onPointerEnter(event) {
      onPointerEnter?.(event)
      if (early && event.pointerType === "mouse") plan(event.currentTarget, 60)
    },
    onPointerLeave(event) {
      onPointerLeave?.(event)
      clearTimeout(timer)
    },
    onTouchStart(event) {
      onTouchStart?.(event)
      if (early) plan(event.currentTarget, 0)
    },
    onFocus(event) {
      onFocus?.(event)
      if (early) plan(event.currentTarget, 60)
    },
    onClick(event: MouseEvent<HTMLAnchorElement>) {
      onClick?.(event)
      clearTimeout(timer)
      const link = event.currentTarget
      if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
      if (link.origin !== location.origin || (link.target && link.target !== "_self") || link.hasAttribute("download")) return
      // The browser moves inside the page by itself.
      if (link.hash && link.pathname + link.search === location.pathname + location.search) return
      event.preventDefault()
      void navigate(link.href)
    },
  } satisfies ComponentProps<"a">)
}

/** A form for app.Action in Go. */
export interface Form {
  /** Give these to the form element: <form {...form.props}>. */
  props: { action: string; method: "post"; onSubmit: (event: FormEvent<HTMLFormElement>) => void }
  /** The mistakes from solo.FormErrors, with the name of the field as the key. */
  errors: Record<string, string | undefined>
  /** The mistake of the whole form, from the key "". */
  error: string | undefined
  /** What the visitor wrote before. Use it for defaultValue, for browsers without JavaScript. */
  values: Record<string, string | undefined>
  /** True while the form is on its way. */
  pending: boolean
}

function mistakes(answer: unknown): Record<string, string> | undefined {
  if (typeof answer !== "object" || answer === null || !("errors" in answer)) return
  if (typeof answer.errors !== "object" || answer.errors === null) return
  return Object.fromEntries(Object.entries(answer.errors).map(([name, text]) => [name, String(text)]))
}

/** Sends a form to app.Action without a page load. Without JavaScript the browser sends the same form. */
export function useForm(action: string): Form {
  const { form: server } = useContext(PageContext)
  const first = server?.action === action ? server : undefined
  const [errors, setErrors] = useState<Record<string, string | undefined>>(first?.errors ?? {})
  const [pending, setPending] = useState(false)
  const busy = useRef(false)

  async function submit(form: HTMLFormElement, button: HTMLElement | null) {
    const data = new FormData(form, button)
    const body = form.enctype === "multipart/form-data" ? data : new URLSearchParams([...data].map(([name, value]) => [name, typeof value === "string" ? value : value.name]))
    busy.current = true
    setPending(true)
    try {
      const response = await fetch(action, { method: "POST", body, headers: { "X-Solo": "1" } })
      const answer: unknown = response.headers.has("X-Solo") ? await response.json() : undefined
      forget()
      if (response.ok && typeof answer === "object" && answer !== null && "to" in answer) {
        setErrors({})
        const to = new URL(String(answer.to), location.href)
        await visit(to.href, to.pathname + to.search === getState().view.url ? "replace" : "push")
        form.reset()
      } else setErrors(mistakes(answer) ?? { "": "The server refused the form. Try again." })
    } catch {
      setErrors({ "": "No connection to the server. Try again." })
    } finally {
      busy.current = false
      setPending(false)
    }
  }

  return {
    props: {
      action,
      method: "post",
      onSubmit(event) {
        event.preventDefault()
        const { submitter } = event.nativeEvent as SubmitEvent
        if (!busy.current) void submit(event.currentTarget, submitter)
      },
    },
    errors,
    error: errors[""],
    values: first?.values ?? {},
    pending,
  }
}

const never = () => () => {}

/** Draws its children only in the browser, for example a date in the time zone of the visitor. */
export function ClientOnly({ children, fallback = null }: { children: () => ReactNode; fallback?: ReactNode }) {
  const ready = useSyncExternalStore(never, () => true, () => false)
  return ready ? children() : fallback
}
