import { update } from "./router"

// One connection for all topics of the page, because a browser opens only a few for each site.
// It closes when the visitor looks at another tab.

const users = new Map<string, number>()
let source: EventSource | undefined
let open = ""
let planned = false
let missed = false
let running = false
let again = false

async function reload() {
  if (running) return void (again = true)
  running = true
  do {
    again = false
    await update().catch(() => {}) // the next signal tries again
  } while (again)
  running = false
}

function connect() {
  planned = false
  const topics = document.hidden ? "" : [...users.keys()].sort().map((topic) => "topic=" + encodeURIComponent(topic)).join("&")
  if (topics === open) return
  source?.close()
  source = undefined
  open = topics
  if (!topics) return
  const mine = (source = new EventSource("/_solo/live?" + topics))
  mine.onopen = () => {
    if (missed) void reload() // the data can be old after a break
    missed = false
  }
  mine.onerror = () => {
    missed = true
    if (mine.readyState !== EventSource.CLOSED) return // the browser connects again
    setTimeout(() => {
      if (source !== mine) return
      open = ""
      connect()
    }, 5000)
  }
  mine.onmessage = () => void reload()
}

function plan() {
  if (planned) return
  planned = true
  queueMicrotask(connect)
}

function visibility() {
  if (document.hidden) missed = true
  plan()
}

export function listen(topics: string[]) {
  if (users.size === 0) document.addEventListener("visibilitychange", visibility)
  for (const topic of topics) users.set(topic, (users.get(topic) ?? 0) + 1)
  plan()
  return () => {
    for (const topic of topics) {
      const left = (users.get(topic) ?? 0) - 1
      if (left > 0) users.set(topic, left)
      else users.delete(topic)
    }
    if (users.size === 0) document.removeEventListener("visibilitychange", visibility)
    plan()
  }
}
