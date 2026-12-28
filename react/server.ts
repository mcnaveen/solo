/// <reference types="vite/client" />
import { renderToString } from "react-dom/server"
import type { Extra } from "./router"
import { file, folderOf, layoutFiles, tree, type AppModule, type LayoutModule, type PageModule } from "./view"

// The Go program runs this file in its own JavaScript engine.

const pages = import.meta.glob<PageModule>(["/pages/**/*.tsx", "!/pages/**/layout.tsx"], { eager: true })
const layouts = import.meta.glob<LayoutModule>("/pages/**/layout.tsx", { eager: true })
const app = import.meta.glob<AppModule>("/app.tsx", { eager: true })

Object.assign(globalThis, {
  soloPages: Object.keys(pages).map((name) => name.slice("/pages/".length, -".tsx".length)),
  soloLayouts: Object.keys(layouts).map(folderOf),
  soloRender(component: string, url: string, props: string, extra: string) {
    const page = pages[file(component)]
    if (!page) throw new Error(`web/pages/${component}.tsx does not exist`)
    const view = { ...(JSON.parse(extra) as Extra), component, url, title: "", build: "", props: JSON.parse(props) as Record<string, unknown> }
    const around = layoutFiles(component, layouts).map((name) => ({ file: name, Layout: layouts[name].default }))
    return renderToString(tree(app, { view, Page: page.default, layouts: around, loading: false }))
  },
})
