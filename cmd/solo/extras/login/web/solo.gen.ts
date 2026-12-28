// Solo makes this file from the Go types. Do not edit it.
import type { ComponentProps } from "react"
import type pages0 from "./pages/home"
import type pages1 from "./pages/login"
import type pages2 from "./pages/note"
import type pages3 from "./pages/signup"

export interface NoProps {
}

export interface HomeProps {
  notes: Note[]
}

export interface Note {
  id: number
  title: string
  body: string
  at: string
}

export interface NoteProps {
  note: Note
}

export interface SharedProps {
  user: User | null
}

export interface User {
  id: number
  email: string
}

export interface Pages {
  "home": HomeProps
  "login": NoProps
  "note": NoteProps
  "signup": NoProps
}

export interface Layouts {
}

/** The props of a page, for example Props<"home">. */
export type Props<Name extends keyof Pages> = Pages[Name]

/** The props of a layout, for example LayoutProps<"docs">. The outer layout has the name "". */
export type LayoutProps<Name extends keyof Layouts> = Layouts[Name]

declare module "@mcnaveen/solo" {
  interface Shared extends SharedProps {}
}

// The type check fails here when a component wants other props than Go gives.
type Fits<Want, Got extends Want> = Got
export type Checks = [
  Fits<ComponentProps<typeof pages0>, Pages["home"]>,
  Fits<ComponentProps<typeof pages1>, Pages["login"]>,
  Fits<ComponentProps<typeof pages2>, Pages["note"]>,
  Fits<ComponentProps<typeof pages3>, Pages["signup"]>,
]
