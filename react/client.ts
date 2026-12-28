/// <reference types="vite/client" />
import { createElement, useSyncExternalStore } from "react"
import { createRoot, hydrateRoot } from "react-dom/client"
import { getState, startRouter, subscribe, type View } from "./router"
import { file, layoutFiles, tree, type AppModule, type LayoutModule, type PageModule } from "./view"

const pages = import.meta.glob<PageModule>(["/pages/**/*.tsx", "!/pages/**/layout.tsx"])
const layouts = import.meta.glob<LayoutModule>("/pages/**/layout.tsx")
const app = import.meta.glob<AppModule>("/app.tsx", { eager: true })

async function loadPage(component: string) {
  const load = pages[file(component)]
  if (!load) throw new Error(`web/pages/${component}.tsx does not exist`)
  // The layouts start first, so the styles of a page come after the styles of its layouts.
  const around = layoutFiles(component, layouts).map(async (name) => ({ file: name, Layout: (await layouts[name]()).default }))
  const [loaded, page] = await Promise.all([Promise.all(around), load()])
  return { Page: page.default, layouts: loaded }
}

function Root() {
  return tree(app, useSyncExternalStore(subscribe, getState, getState))
}

const root = document.getElementById("solo-root")
const data = document.getElementById("solo-data")?.textContent
if (root && data) {
  const view = JSON.parse(data) as View
  startRouter({ view, ...(await loadPage(view.component)), loading: false }, loadPage)
  // The element is empty when the server could not draw the page.
  if (root.hasChildNodes()) hydrateRoot(root, createElement(Root))
  else createRoot(root).render(createElement(Root))
}
