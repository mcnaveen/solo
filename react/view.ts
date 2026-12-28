import { createElement, Fragment, type ComponentType, type ReactElement, type ReactNode } from "react"
import { PageContext, type LayoutComponent, type PageComponent, type State } from "./router"

export type AppComponent = ComponentType<{ children: ReactNode }>
export interface AppModule { default: AppComponent }
export interface PageModule { default: PageComponent }
export interface LayoutModule { default: LayoutComponent }

/** The same tree on the server and in the browser. A new path starts a new page state. */
export function tree(app: Record<string, AppModule>, { view, Page, layouts, loading }: State) {
  const page: ReactElement = createElement(Page, { key: view.component + view.url.split("?")[0], ...view.props })
  // The key is the folder, so a layout keeps its state while the visitor stays in the folder.
  const content = layouts.reduceRight(
    (children, { file, Layout }) => createElement(Layout, { ...view.props, key: file, children }),
    page,
  )
  return createElement(
    PageContext.Provider,
    { value: { url: view.url, component: view.component, loading } },
    createElement(app["/app.tsx"]?.default ?? Fragment, null, content),
  )
}

export const file = (component: string) => `/pages/${component}.tsx`

/** The layouts around a page, the outer one first. Page "a/b" can have /pages/layout.tsx and /pages/a/layout.tsx. */
export function layoutFiles(component: string, all: Record<string, unknown>) {
  const folders = component.split("/").slice(0, -1)
  return ["", ...folders]
    .map((_, depth) => file([...folders.slice(0, depth), "layout"].join("/")))
    .filter((name) => name in all)
}
