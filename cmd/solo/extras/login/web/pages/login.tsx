import { Link, useForm } from "@mcnaveen/solo"

export default function Login() {
  const form = useForm("/login")
  return (
    <>
      <h1>Log in</h1>
      <form {...form.props}>
        <input name="email" type="email" aria-label="Email" placeholder="Email" autoComplete="email" required defaultValue={form.values.email} />
        {form.errors.email && <p role="alert">{form.errors.email}</p>}
        <input name="password" type="password" aria-label="Password" placeholder="Password" autoComplete="current-password" required />
        {form.errors.password && <p role="alert">{form.errors.password}</p>}
        <button disabled={form.pending}>Log in</button>
        {form.error && <p role="alert">{form.error}</p>}
        <p className="quiet"><Link href="/signup">Make an account</Link></p>
      </form>
    </>
  )
}
