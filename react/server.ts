/// <reference types="vite/client" />
import { renderToString } from "react-dom/server"
import { file, tree, type AppModule, type PageModule } from "./view"

// The Go program runs this file in its own JavaScript engine.

const pages = import.meta.glob<PageModule>("/pages/**/*.tsx", { eager: true })
const app = import.meta.glob<AppModule>("/app.tsx", { eager: true })

Object.assign(globalThis, {
  soloPages: Object.keys(pages).map((name) => name.slice("/pages/".length, -".tsx".length)),
  soloRender(component: string, url: string, props: string) {
    const page = pages[file(component)]
    if (!page) throw new Error(`web/pages/${component}.tsx does not exist`)
    const view = { component, url, title: "", build: "", props: JSON.parse(props) as Record<string, unknown> }
    return renderToString(tree(app, { view, Page: page.default, loading: false }))
  },
})
