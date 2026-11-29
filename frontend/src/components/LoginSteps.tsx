import { useState, type FormEvent } from "react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Field } from "@/components/bits"
import { authError, authLink } from "@/components/AuthLayout"
import { api, type LoginCodeStep, type Person } from "@/lib/api"

/**
 * The second step on a new browser: the 6-digit number the Ziv sent by
 * e-mail. basePath is the company that asked for it.
 */
export function LoginCodeForm({ step, basePath, onDone, onBack }: {
  step: LoginCodeStep
  basePath?: string
  onDone: (person: Person) => void | Promise<void>
  onBack: () => void
}) {
  const [code, setCode] = useState("")
  const [error, setError] = useState("")
  const [info, setInfo] = useState("")
  const [busy, setBusy] = useState(false)

  const submit = async (event: FormEvent) => {
    event.preventDefault()
    setError("")
    setInfo("")
    setBusy(true)
    try {
      const person = await api.confirmLoginCode({ challenge: step.challenge, code: code.replace(/\D/g, "") }, basePath)
      await onDone(person)
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Não foi possível confirmar o número.")
      setBusy(false)
    }
  }

  const resend = async () => {
    setError("")
    setInfo("")
    try {
      await api.resendLoginCode(step.challenge, basePath)
      setCode("")
      setInfo("Mandamos um número novo. O anterior não vale mais.")
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Não foi possível mandar outro número.")
    }
  }

  return (
    <form onSubmit={submit}>
      <h1 className="font-heading text-2xl leading-tight">Confira seu e-mail</h1>
      <p className="mt-2 text-sm leading-relaxed text-muted-foreground">
        Mandamos um número de 6 dígitos para <span className="font-medium text-foreground">{step.email_hint}</span>. Ele vale por 10 minutos. Só pedimos isso na primeira vez neste navegador.
      </p>
      <div className="mt-6 flex flex-col gap-4">
        <Field label="Número" htmlFor="login-code">
          <Input
            id="login-code" value={code} onChange={(event) => setCode(event.target.value)}
            inputMode="numeric" autoComplete="one-time-code" maxLength={7} pattern="[0-9 ]*" required autoFocus
            className="h-11 text-center font-mono text-xl tracking-[0.4em]"
          />
        </Field>
        {error && <p role="alert" className={authError}>{error}</p>}
        {info && <p role="status" className="rounded-lg bg-ok-soft px-3 py-2 text-sm text-ok">{info}</p>}
        <Button type="submit" size="lg" className="w-full" disabled={busy}>{busy ? "Confirmando…" : "Confirmar"}</Button>
        <div className="flex flex-wrap justify-between gap-3 text-sm">
          <button type="button" className={authLink} onClick={() => void resend()}>Reenviar número</button>
          <button type="button" className="text-muted-foreground underline-offset-4 hover:text-foreground hover:underline" onClick={onBack}>Voltar</button>
        </div>
      </div>
    </form>
  )
}

/**
 * "Esqueci minha senha": the same answer whether or not the e-mail has an
 * account. scope "entry" looks in every company (main entry).
 */
export function ForgotPasswordForm({ scope, initialEmail = "", onBack }: { scope: "entry" | "company"; initialEmail?: string; onBack: () => void }) {
  const [email, setEmail] = useState(initialEmail)
  const [error, setError] = useState("")
  const [message, setMessage] = useState("")
  const [busy, setBusy] = useState(false)

  const submit = async (event: FormEvent) => {
    event.preventDefault()
    setError("")
    setMessage("")
    setBusy(true)
    try {
      const result = await api.forgotPassword(email.trim(), scope)
      setMessage(result.message || "Se houver uma conta com esse e-mail, enviamos um link para criar uma senha nova.")
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Não foi possível pedir a senha nova.")
    } finally {
      setBusy(false)
    }
  }

  return (
    <form onSubmit={submit}>
      <h1 className="font-heading text-2xl leading-tight">Esqueci minha senha</h1>
      <p className="mt-2 text-sm leading-relaxed text-muted-foreground">Digite seu e-mail. Vamos mandar um link para você criar uma senha nova. O link vale por 30 minutos.</p>
      <div className="mt-6 flex flex-col gap-4">
        <Field label="E-mail" htmlFor="forgot-email">
          <Input id="forgot-email" type="email" value={email} onChange={(event) => setEmail(event.target.value)} autoComplete="email" required className="h-9" />
        </Field>
        {error && <p role="alert" className={authError}>{error}</p>}
        {message && <p role="status" className="rounded-lg bg-ok-soft px-3 py-2 text-sm text-ok">{message}</p>}
        <Button type="submit" size="lg" className="w-full" disabled={busy}>{busy ? "Enviando…" : "Mandar link"}</Button>
        <button type="button" className={`${authLink} self-start text-sm`} onClick={onBack}>Voltar para entrar</button>
      </div>
    </form>
  )
}
