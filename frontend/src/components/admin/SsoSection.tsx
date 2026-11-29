import { useCallback, useEffect, useState, type FormEvent } from "react"
import { toast } from "sonner"
import { Field } from "@/components/bits"
import { SsoNotice } from "@/components/SsoButtons"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { api, ApiError, type SsoDomain, type SsoSettings } from "@/lib/api"
import { providerLabel } from "@/lib/sso"

/**
 * Admin → Entrar com a conta da empresa. The manager types the company's
 * domain and signs in once with Microsoft or Google to prove it. Hidden for
 * who cannot manage people.
 */
export function SsoSection() {
  const [data, setData] = useState<SsoSettings | null>(null)
  const [hidden, setHidden] = useState(false)
  const [loadError, setLoadError] = useState("")
  const [domain, setDomain] = useState("")
  const [error, setError] = useState("")
  const [busy, setBusy] = useState("")

  const load = useCallback(() => {
    api.ssoSettings().then((d) => { setData(d); setLoadError("") }, (e: unknown) => {
      if (e instanceof ApiError && e.status === 403) setHidden(true)
      else setLoadError(e instanceof Error ? e.message : "Não foi possível carregar.")
    })
  }, [])
  useEffect(load, [load])

  if (hidden) return null

  const link = async (event: FormEvent, provider: string) => {
    event.preventDefault()
    setError("")
    setBusy(`link-${provider}`)
    try {
      const { url } = await api.linkSSO(domain.trim(), provider)
      window.location.assign(url)
    } catch (e) {
      setError(e instanceof Error ? e.message : "Não foi possível ligar o domínio.")
      setBusy("")
    }
  }

  const setRequired = async (d: SsoDomain) => {
    const on = !d.required
    const name = providerLabel(d.provider)
    if (on && !window.confirm(`Exigir ${name} para quem tem e-mail @${d.domain}? Essas pessoas passam a entrar só com ${name}, e quem estiver conectado com senha sai agora. Administradores e pessoas de fora do domínio continuam podendo usar senha.`)) return
    setError("")
    setBusy(`req-${d.domain}`)
    try {
      await api.setSSORequired(d.domain, on)
      setData((x) => x && { ...x, domains: x.domains.map((y) => (y.domain === d.domain ? { ...y, required: on } : y)) })
      toast.success(on ? `Agora @${d.domain} entra só com ${name}.` : `@${d.domain} pode entrar com senha de novo.`)
    } catch (e) {
      setError(e instanceof Error ? e.message : "Não foi possível salvar.")
    } finally {
      setBusy("")
    }
  }

  const unlink = async (d: SsoDomain) => {
    if (!window.confirm(`Desligar @${d.domain}? Quem entra com ${providerLabel(d.provider)} vai precisar de uma senha (pelo "Esqueci minha senha").`)) return
    setError("")
    setBusy(`del-${d.domain}`)
    try {
      await api.unlinkSSO(d.domain)
      setData((x) => x && { ...x, domains: x.domains.filter((y) => y.domain !== d.domain) })
      toast.success(`@${d.domain} foi desligado.`)
    } catch (e) {
      setError(e instanceof Error ? e.message : "Não foi possível desligar.")
    } finally {
      setBusy("")
    }
  }

  return (
    <section aria-labelledby="sso-titulo" className="mb-10 border-t border-border pt-8">
      <h2 id="sso-titulo" className="font-heading text-xl">Entrar com a conta da empresa</h2>
      <p className="mt-1 mb-4 max-w-[68ch] text-sm text-muted-foreground">Ligue o domínio do e-mail da empresa para as pessoas entrarem com a conta Microsoft (Outlook) ou Google que já usam. Quem sai da empresa e perde essa conta deixa de entrar.</p>
      <SsoNotice className="mb-4" />
      {loadError ? (
        <p role="alert" className="text-sm text-destructive">{loadError}</p>
      ) : !data ? (
        <p className="text-sm text-muted-foreground">Carregando…</p>
      ) : (
        <div className="flex flex-col gap-4">
          {data.domains.length > 0 && (
            <ul aria-label="Domínios ligados" className="divide-y divide-border rounded-xl border border-border bg-card">
              {data.domains.map((d) => (
                <li key={d.domain} className="flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between">
                  <span className="min-w-0">
                    <span className="block font-medium">@{d.domain}</span>
                    <span className="block text-xs text-muted-foreground">Entra com {providerLabel(d.provider)}</span>
                  </span>
                  <span className="flex flex-wrap items-center gap-4">
                    <label className="inline-flex cursor-pointer items-center gap-2 text-sm">
                      <input type="checkbox" className="size-4 accent-foreground" checked={d.required} disabled={busy !== ""} onChange={() => void setRequired(d)} />
                      Exigir {providerLabel(d.provider)}
                    </label>
                    <Button size="sm" variant="outline" disabled={busy !== ""} aria-label={`Desligar @${d.domain}`} onClick={() => void unlink(d)}>Desligar</Button>
                  </span>
                </li>
              ))}
            </ul>
          )}
          {data.providers.length === 0 ? (
            <p className="rounded-xl border border-dashed border-input p-4 text-sm text-muted-foreground">Login com Microsoft/Google ainda não configurado no servidor.</p>
          ) : (
            <form onSubmit={(e) => void link(e, data.providers[0])} className="flex flex-col gap-3 rounded-xl border border-border bg-card p-4 sm:flex-row sm:items-end">
              <Field label="Domínio da empresa" htmlFor="sso-domain" hint="Por exemplo empresa.com.br. Você vai entrar uma vez com a sua conta desse domínio para provar que é da empresa." className="flex-1">
                <Input id="sso-domain" value={domain} onChange={(e) => setDomain(e.target.value)} placeholder="empresa.com.br" required />
              </Field>
              <div className="flex flex-wrap gap-2">
                {data.providers.map((p) => (
                  <Button key={p} type="button" disabled={busy !== "" || !domain.trim()} onClick={(e) => void link(e, p)}>
                    {busy === `link-${p}` ? "Abrindo…" : `Ligar com ${providerLabel(p)}`}
                  </Button>
                ))}
              </div>
            </form>
          )}
          {error && <p role="alert" className="rounded-md bg-destructive/10 px-3 py-2 text-sm text-destructive">{error}</p>}
        </div>
      )}
    </section>
  )
}
