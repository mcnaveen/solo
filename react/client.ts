/// <reference types="vite/client" />
import { createElement, useSyncExternalStore } from "react"
import { createRoot, hydrateRoot } from "react-dom/client"
import { getState, startRouter, subscribe, type View } from "./router"
import { file, tree, type AppModule, type PageModule } from "./view"

const pages = import.meta.glob<PageModule>("/pages/**/*.tsx")
const app = import.meta.glob<AppModule>("/app.tsx", { eager: true })

async function loadPage(component: string) {
  const load = pages[file(component)]
  if (!load) throw new Error(`web/pages/${component}.tsx does not exist`)
  return (await load()).default
}

function Root() {
  return tree(app, useSyncExternalStore(subscribe, getState, getState))
}

const root = document.getElementById("solo-root")
const data = document.getElementById("solo-data")?.textContent
if (root && data) {
  const view = JSON.parse(data) as View
  startRouter({ view, Page: await loadPage(view.component), loading: false }, loadPage)
  // The element is empty when the server could not draw the page.
  if (root.hasChildNodes()) hydrateRoot(root, createElement(Root))
  else createRoot(root).render(createElement(Root))
}
