import { useState, type FormEvent } from "react"
import { ArrowLeft, CircleAlert } from "lucide-react"
import { useNavigate } from "react-router-dom"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Field } from "@/components/bits"
import { AuthLayout, authBack, authError } from "@/components/AuthLayout"
import { api, workspaceBasePath } from "@/lib/api"
import { useAuth } from "@/lib/auth"

// The token travels after "#", so it never reaches the server's logs; it is
// read once and taken out of the address bar.
function readToken() {
  const hash = window.location.hash.replace(/^#/, "")
  const token = new URLSearchParams(hash).get("token") || ""
  if (token) window.history.replaceState(window.history.state, "", window.location.pathname + window.location.search)
  return token
}

/** /redefinir-senha#token=… : the link of "Esqueci minha senha". */
export function ResetPasswordPage() {
  const { setPerson } = useAuth()
  const navigate = useNavigate()
  const [token] = useState(readToken)
  const [password, setPassword] = useState("")
  const [again, setAgain] = useState("")
  const [error, setError] = useState("")
  const [busy, setBusy] = useState(false)
  const entrar = `${workspaceBasePath()}/entrar`

  const submit = async (event: FormEvent) => {
    event.preventDefault()
    setError("")
    const bytes = new TextEncoder().encode(password).length
    if (bytes < 8 || bytes > 72) return setError("Escolha uma senha com pelo menos 8 caracteres e que não seja muito longa.")
    if (password !== again) return setError("As duas senhas não são iguais.")
    setBusy(true)
    try {
      const person = await api.resetPassword({ token, password })
      setPerson(person)
      navigate("/", { replace: true })
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Não foi possível trocar a senha.")
      setBusy(false)
    }
  }

  return (
    <AuthLayout back={<a className={authBack} href={entrar}><ArrowLeft size={15} /> Entrar</a>}>
      {!token ? (
        <>
          <h1 className="font-heading text-2xl leading-tight">Link incompleto</h1>
          <p role="alert" className="mt-3 flex gap-2 text-sm leading-relaxed text-destructive"><CircleAlert className="mt-0.5 size-4 shrink-0" />Abra o endereço completo que chegou no seu e-mail, ou peça outro em “Esqueci minha senha”.</p>
        </>
      ) : (
        <form onSubmit={submit}>
          <h1 className="font-heading text-2xl leading-tight">Crie uma senha nova</h1>
          <p className="mt-2 text-sm leading-relaxed text-muted-foreground">Depois de salvar, você entra direto. Os outros aparelhos onde você estava conectado vão sair.</p>
          <div className="mt-6 flex flex-col gap-4">
            <Field label="Senha nova" htmlFor="reset-password" hint="Pelo menos 8 caracteres.">
              <Input id="reset-password" type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="new-password" required className="h-9" />
            </Field>
            <Field label="Repita a senha nova" htmlFor="reset-again">
              <Input id="reset-again" type="password" value={again} onChange={(e) => setAgain(e.target.value)} autoComplete="new-password" required className="h-9" />
            </Field>
            {error && <p role="alert" className={authError}>{error}</p>}
            <Button type="submit" size="lg" className="w-full" disabled={busy}>{busy ? "Salvando…" : "Salvar e entrar"}</Button>
          </div>
        </form>
      )}
    </AuthLayout>
  )
}
