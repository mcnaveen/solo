import { Link, useForm } from "@mcnaveen/solo"

export default function Signup() {
  const form = useForm("/signup")
  return (
    <>
      <h1>Make an account</h1>
      <form {...form.props}>
        <input name="email" type="email" aria-label="Email" placeholder="Email" autoComplete="email" required defaultValue={form.values.email} />
        {form.errors.email && <p role="alert">{form.errors.email}</p>}
        <input name="password" type="password" aria-label="Password" placeholder="Password" autoComplete="new-password" required />
        {form.errors.password && <p role="alert">{form.errors.password}</p>}
        <button disabled={form.pending}>Make account</button>
        {form.error && <p role="alert">{form.error}</p>}
        <p className="quiet"><Link href="/login">Log in</Link></p>
      </form>
    </>
  )
}
