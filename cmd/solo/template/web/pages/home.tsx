import { useState } from "react"
import { Link } from "@mcnaveen/solo"
import type { Note } from "../types"

export default function Home({ notes }: { notes: Note[] }) {
  const [title, setTitle] = useState("")
  return (
    <>
      <h1>Notes</h1>
      <ul>
        {notes.map((note) => <li key={note.id}><Link href={`/notes/${note.id}`}>{note.title}</Link></li>)}
      </ul>
      <form method="post" action="/notes">
        <input name="title" aria-label="Title" placeholder="Title" required maxLength={80} value={title} onChange={(event) => setTitle(event.target.value)} />
        <textarea name="body" aria-label="Text" placeholder="Text" rows={3} />
        <button>Add note</button>
        <p className="quiet">{80 - title.length} characters left</p>
      </form>
    </>
  )
}
