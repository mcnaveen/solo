import { ClientOnly } from "@mcnaveen/solo"
import type { Props } from "../solo.gen"

export default function NotePage({ note }: Props<"note">) {
  return (
    <article>
      <h1>{note.title}</h1>
      <p>{note.body}</p>
      <p className="quiet">
        {/* The server does not know the time zone of the visitor. */}
        <ClientOnly fallback={note.at.slice(0, 10)}>{() => new Date(note.at).toLocaleString()}</ClientOnly>
      </p>
    </article>
  )
}
