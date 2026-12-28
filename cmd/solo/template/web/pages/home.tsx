import { useState } from "react"
import { Link, useForm } from "@mcnaveen/solo"
import type { Props } from "../solo.gen"

export default function Home({ notes }: Props<"home">) {
  const form = useForm("/notes")
  const [title, setTitle] = useState(form.values.title ?? "")
  return (
    <>
      <h1>Notes</h1>
      <ul>
        {notes.map((note) => <li key={note.id}><Link href={`/notes/${note.id}`}>{note.title}</Link></li>)}
      </ul>
      <form {...form.props}>
        <input name="title" aria-label="Title" placeholder="Title" maxLength={80} value={title} onChange={(event) => setTitle(event.target.value)} />
        {form.errors.title && <p role="alert">{form.errors.title}</p>}
        <textarea name="body" aria-label="Text" placeholder="Text" rows={3} defaultValue={form.values.body} />
        <button disabled={form.pending}>Add note</button>
        {form.error && <p role="alert">{form.error}</p>}
        <p className="quiet">{80 - title.length} characters left</p>
      </form>
    </>
  )
}
