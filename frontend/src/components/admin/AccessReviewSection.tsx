import { useCallback, useEffect, useState } from "react"
import { toast } from "sonner"
import { CalendarClock } from "lucide-react"
import { Button, buttonVariants } from "@/components/ui/button"
import { accessReviewExportUrl, api, ApiError, type AccessReview, type ReviewPerson } from "@/lib/api"
import { providerLabel } from "@/lib/sso"

const day = (iso: string) => new Date(iso).toLocaleDateString("pt-BR")
const loginLabel = (login: ReviewPerson["login"]) => (login === "senha" ? "Senha" : providerLabel(login))

function useAccessReview() {
  const [data, setData] = useState<AccessReview | null>(null)
  const [hidden, setHidden] = useState(false)
  const [loadError, setLoadError] = useState("")
  const load = useCallback(() => {
    api.accessReview().then((d) => { setData(d); setLoadError("") }, (e: unknown) => {
      if (e instanceof ApiError && e.status === 403) setHidden(true)
      else setLoadError(e instanceof Error ? e.message : "Não foi possível carregar a revisão de acessos.")
    })
  }, [])
  useEffect(load, [load])
  return { data, setData, hidden, loadError, load }
}

/** Top of the Admin: the quarterly review is due (only for who manages people). */
export function AccessReviewBanner() {
  const { data, hidden } = useAccessReview()
  if (hidden || !data || !data.due) return null
  return (
    <p role="alert" className="mb-6 flex flex-wrap items-center gap-x-2.5 gap-y-1 rounded-xl border border-warn/40 bg-warn-soft px-4 py-3 text-sm">
      <CalendarClock className="size-4 shrink-0 text-warn" />
      <span className="font-medium">Está na hora da revisão de acessos.</span>
      <span className="text-muted-foreground">A cada 3 meses, confira quem ainda deve entrar no Ziv.</span>
      <a href="#revisao" className="font-medium underline underline-offset-4">{data.open ? "Continuar a revisão" : "Ir para a revisão"}</a>
    </p>
  )
}

/**
 * Admin → Revisão de acessos: every active person gets "Continua" or
 * "Remover" (Remover disables, and can be undone in Equipe). Finishing
 * needs a decision for everyone; the finished review downloads as CSV.
 */
export function AccessReviewSection() {
  const { data, setData, hidden, loadError, load } = useAccessReview()
  const [busy, setBusy] = useState("")
  const [error, setError] = useState("")
  const [finishedId, setFinishedId] = useState<number | null>(null)
  if (hidden) return null

  const start = async () => {
    setError("")
    setBusy("start")
    try {
      await api.startAccessReview()
      setFinishedId(null)
      load()
    } catch (e) {
      setError(e instanceof Error ? e.message : "Não foi possível começar a revisão.")
    } finally {
      setBusy("")
    }
  }

  const decide = async (p: ReviewPerson, decision: "keep" | "remove") => {
    if (!data?.open) return
    if (decision === "remove" && !window.confirm(`Remover ${p.name}? A pessoa é desativada agora e não entra mais. Nada é apagado, e dá para reativar na Equipe.`)) return
    setError("")
    setBusy(`p-${p.id}`)
    const reviewId = data.open.id
    try {
      await api.decideAccessReview(reviewId, p.id, decision)
      setData((d) => d && d.open ? { ...d, open: { ...d.open, people: d.open.people.map((x) => (x.id === p.id ? { ...x, decision } : x)) } } : d)
    } catch (e) {
      setError(e instanceof Error ? e.message : "Não foi possível salvar.")
    } finally {
      setBusy("")
    }
  }

  const finish = async () => {
    if (!data?.open) return
    setError("")
    setBusy("finish")
    const reviewId = data.open.id
    try {
      await api.finishAccessReview(reviewId)
      setFinishedId(reviewId)
      toast.success("Revisão de acessos concluída.")
      load()
    } catch (e) {
      setError(e instanceof Error ? e.message : "Não foi possível concluir a revisão.")
    } finally {
      setBusy("")
    }
  }

  const open = data?.open
  const missing = open ? open.people.filter((p) => !p.decision).length : 0

  return (
    <section id="revisao" aria-labelledby="revisao-titulo" className="mb-10 border-t border-border pt-8">
      <h2 id="revisao-titulo" className="font-heading text-xl">Revisão de acessos</h2>
      <p className="mt-1 mb-4 max-w-[68ch] text-sm text-muted-foreground">A cada 3 meses, confira quem ainda deve entrar no Ziv. Ninguém é removido sozinho: você decide pessoa por pessoa.</p>
      {loadError ? (
        <p role="alert" className="text-sm text-destructive">{loadError}</p>
      ) : !data ? (
        <p className="text-sm text-muted-foreground">Carregando…</p>
      ) : !open ? (
        <div className="flex flex-col gap-3 rounded-xl border border-border bg-card p-4 sm:flex-row sm:items-center sm:justify-between">
          <p className="text-sm">
            {data.last_finished_at ? <>Última revisão concluída em {day(data.last_finished_at)}. </> : <>Nenhuma revisão feita ainda. </>}
            <span className={data.due ? "font-medium text-warn" : "text-muted-foreground"}>{data.due ? `Venceu em ${day(data.due_at)}.` : `A próxima vence em ${day(data.due_at)}.`}</span>
          </p>
          <div className="flex shrink-0 flex-wrap gap-2">
            {finishedId && <a className={buttonVariants({ variant: "outline", size: "sm" })} href={accessReviewExportUrl(finishedId)} download>Baixar CSV</a>}
            <Button size="sm" variant={data.due ? "default" : "outline"} disabled={busy !== ""} onClick={() => void start()}>{busy === "start" ? "Começando…" : "Começar revisão"}</Button>
          </div>
        </div>
      ) : (
        <div className="flex flex-col gap-3">
          <p className="text-sm text-muted-foreground">Começou em {day(open.started_at)}. {missing > 0 ? `Falta decidir sobre ${missing} ${missing === 1 ? "pessoa" : "pessoas"}.` : "Todas as pessoas têm decisão."}</p>
          <div className="overflow-x-auto rounded-xl border border-border bg-card">
            <table className="w-full min-w-[640px] text-sm">
              <thead className="text-left text-xs text-muted-foreground">
                <tr><th className="px-4 py-2 font-normal">Pessoa</th><th className="px-4 py-2 font-normal">Cargo</th><th className="px-4 py-2 font-normal">Como entra</th><th className="px-4 py-2 font-normal">Último acesso</th><th className="px-4 py-2 font-normal">Decisão</th></tr>
              </thead>
              <tbody className="divide-y divide-border">
                {open.people.map((p) => (
                  <tr key={p.id}>
                    <td className="px-4 py-2.5"><span className="block font-medium">{p.name}</span><span className="block text-xs text-muted-foreground">{p.email}</span></td>
                    <td className="px-4 py-2.5">{p.role_name}</td>
                    <td className="px-4 py-2.5">{loginLabel(p.login)}</td>
                    <td className="px-4 py-2.5 text-muted-foreground">{p.last_login_at ? day(p.last_login_at) : "Nunca entrou"}</td>
                    <td className="px-4 py-2.5">
                      <div className="flex gap-1.5" role="group" aria-label={`Decisão sobre ${p.name}`}>
                        <Button size="sm" variant={p.decision === "keep" ? "default" : "outline"} aria-pressed={p.decision === "keep"} disabled={busy !== ""} onClick={() => void decide(p, "keep")}>Continua</Button>
                        <Button size="sm" variant={p.decision === "remove" ? "destructive" : "outline"} aria-pressed={p.decision === "remove"} disabled={busy !== ""} onClick={() => void decide(p, "remove")}>Remover</Button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <Button className="self-start" disabled={busy !== ""} onClick={() => void finish()}>{busy === "finish" ? "Concluindo…" : "Concluir revisão"}</Button>
        </div>
      )}
      {error && <p role="alert" className="mt-3 rounded-md bg-destructive/10 px-3 py-2 text-sm text-destructive">{error}</p>}
    </section>
  )
}
