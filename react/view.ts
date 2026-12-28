import { createElement, Fragment, type ComponentType, type ReactNode } from "react"
import { PageContext, type PageComponent, type State } from "./router"

export type AppComponent = ComponentType<{ children: ReactNode }>
export interface AppModule { default: AppComponent }
export interface PageModule { default: PageComponent }

/** The same tree on the server and in the browser. A new path starts a new page state. */
export function tree(app: Record<string, AppModule>, { view, Page, loading }: State) {
  const page = createElement(Page, { key: view.component + view.url.split("?")[0], ...view.props })
  return createElement(
    PageContext.Provider,
    { value: { url: view.url, component: view.component, loading } },
    createElement(app["/app.tsx"]?.default ?? Fragment, null, page),
  )
}

export const file = (component: string) => `/pages/${component}.tsx`
