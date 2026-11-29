import { useState, type FormEvent } from "react"
import { toast } from "sonner"
import { Field } from "@/components/bits"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { api } from "@/lib/api"
import { useAuth } from "@/lib/auth"

/**
 * Configurações → Senha. Who has a password changes it (the other devices
 * leave). Who only enters with Microsoft/Google gets a link by e-mail to
 * create one.
 */
export function PasswordSection() {
  const { person } = useAuth()
  const [current, setCurrent] = useState("")
  const [password, setPassword] = useState("")
  const [again, setAgain] = useState("")
  const [error, setError] = useState("")
  const [message, setMessage] = useState("")
  const [busy, setBusy] = useState(false)
  if (!person) return null
  const hasPassword = person.has_password !== false

  const change = async (event: FormEvent) => {
    event.preventDefault()
    setError("")
    const bytes = new TextEncoder().encode(password).length
    if (bytes < 8 || bytes > 72) return setError("Escolha uma senha com pelo menos 8 caracteres e que não seja muito longa.")
    if (password !== again) return setError("As duas senhas novas não são iguais.")
    setBusy(true)
    try {
      await api.changePassword({ current, password })
      setCurrent("")
      setPassword("")
      setAgain("")
      toast.success("Senha trocada. Os outros aparelhos onde você estava conectado saíram.")
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Não foi possível trocar a senha.")
    } finally {
      setBusy(false)
    }
  }

  const sendLink = async () => {
    setError("")
    setMessage("")
    setBusy(true)
    try {
      await api.forgotPassword(person.email, "company")
      setMessage(`Mandamos um link para ${person.email}. Abra o e-mail para criar sua senha.`)
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Não foi possível mandar o link.")
    } finally {
      setBusy(false)
    }
  }

  return (
    <section aria-labelledby="senha-titulo">
      <h2 id="senha-titulo" className="font-heading text-lg">Senha</h2>
      {hasPassword ? (
        <>
          <p className="mt-1 mb-5 max-w-[68ch] text-muted-foreground">Ao trocar a senha, os outros aparelhos onde você está conectado saem. Este continua.</p>
          <form onSubmit={change} className="flex max-w-md flex-col gap-4 rounded-xl border border-border bg-card p-5">
            <Field label="Senha atual" htmlFor="pw-current">
              <Input id="pw-current" type="password" value={current} onChange={(e) => setCurrent(e.target.value)} autoComplete="current-password" required />
            </Field>
            <Field label="Senha nova" htmlFor="pw-new" hint="Pelo menos 8 caracteres.">
              <Input id="pw-new" type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="new-password" required />
            </Field>
            <Field label="Repita a senha nova" htmlFor="pw-again">
              <Input id="pw-again" type="password" value={again} onChange={(e) => setAgain(e.target.value)} autoComplete="new-password" required />
            </Field>
            {error && <p role="alert" className="rounded-md bg-destructive/10 px-3 py-2 text-sm text-destructive">{error}</p>}
            <Button type="submit" disabled={busy} className="self-start">{busy ? "Salvando…" : "Trocar senha"}</Button>
          </form>
        </>
      ) : (
        <>
          <p className="mt-1 mb-5 max-w-[68ch] text-muted-foreground">Você entra com a conta da empresa (Microsoft ou Google) e ainda não tem senha no Ziv. Se quiser uma, mandamos um link para o seu e-mail.</p>
          <div className="flex max-w-md flex-col gap-3">
            <Button type="button" variant="outline" disabled={busy} className="self-start" onClick={() => void sendLink()}>{busy ? "Enviando…" : "Criar senha"}</Button>
            {message && <p role="status" className="rounded-md bg-ok-soft px-3 py-2 text-sm text-ok">{message}</p>}
            {error && <p role="alert" className="rounded-md bg-destructive/10 px-3 py-2 text-sm text-destructive">{error}</p>}
          </div>
        </>
      )}
    </section>
  )
}
