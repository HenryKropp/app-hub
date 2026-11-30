import { useEffect, useState } from "react"
import { Link, useParams } from "react-router-dom"
import { ArrowLeft, Download } from "lucide-react"
import { LoadError } from "@/components/bits"
import { buttonVariants } from "@/components/ui/button"
import { api, skillRunFileUrl, type SkillRun, type SkillRunFile } from "@/lib/api"
import { formatDuration, formatSize, formatWhen } from "@/lib/runs"
import { cn } from "@/lib/utils"

export const SKILL_RUN_STATUS: Record<SkillRun["status"], string> = {
  waiting: "Esperando o Agente",
  running: "Rodando no Claude",
  done: "Concluída",
  error: "Deu erro",
  interrupted: "Interrompida",
}

const box = "rounded-xl border border-border bg-card p-5"

function day(iso: string) {
  const d = new Date(iso)
  return `${String(d.getDate()).padStart(2, "0")}/${String(d.getMonth() + 1).padStart(2, "0")}`
}

function FileRow({ run, f }: { run: SkillRun; f: SkillRunFile }) {
  return (
    <li className="flex flex-wrap items-center justify-between gap-2 px-4 py-2.5 text-sm">
      {f.deleted_at || f.kept_on_pc ? (
        <>
          <span className="min-w-0 break-all font-mono text-[0.8rem]">{f.path}</span>
          <span className="text-muted-foreground">{f.deleted_at ? `apagado em ${day(f.deleted_at)}` : `ficou no PC de ${run.person_name}`}</span>
        </>
      ) : (
        <>
          <a href={skillRunFileUrl(run.id, f.id)} download className={cn(buttonVariants({ variant: "ghost", size: "sm" }), "h-auto min-w-0 gap-2 px-0 py-0 font-normal hover:underline")}>
            <Download className="size-4 shrink-0" />
            <span className="break-all font-mono text-[0.8rem]">{f.path}</span>
          </a>
          <span className="font-mono text-[0.8rem] text-muted-foreground">{formatSize(f.size)}</span>
        </>
      )}
    </li>
  )
}

export function SkillRunPage() {
  const id = useParams().id ?? ""
  const [run, setRun] = useState<SkillRun | null>(null)
  const [error, setError] = useState("")
  const [offline, setOffline] = useState(false)
  const [tries, setTries] = useState(0)

  useEffect(() => {
    let stop = false
    let live = true
    let loaded = false
    const load = () =>
      api.skillRun(id).then(
        (r) => {
          if (stop) return
          loaded = true
          live = r.status === "waiting" || r.status === "running"
          setRun(r)
          setOffline(false)
        },
        (e: Error) => {
          if (stop) return
          // A run already on screen stays there; polling keeps trying.
          if (loaded) setOffline(true)
          else setError(e.message)
        },
      )
    void load()
    const t = setInterval(() => { if (live) void load() }, 3000)
    return () => {
      stop = true
      clearInterval(t)
    }
  }, [id, tries])

  if (error) return <LoadError message={error} onRetry={() => { setError(""); setTries((n) => n + 1) }} />
  if (!run) return <p className="text-muted-foreground">Carregando…</p>

  const request = run.request || run.extra
  const finished = run.status === "done" || run.status === "error" || run.status === "interrupted"

  return (
    <article>
      <Link to="/execucoes" className="mb-6 inline-flex items-center gap-1.5 text-sm text-muted-foreground hover:text-foreground">
        <ArrowLeft className="size-4" /> Minhas execuções
      </Link>
      <header className="pb-6">
        <h1 className="font-heading text-2xl">
          <Link to={`/skills/${run.skill_id}`} className="hover:underline">{run.skill_name}</Link>
        </h1>
        <p className={cn("mt-2 font-medium", run.status === "error" && "text-destructive", run.status === "done" && "text-ok")}>{SKILL_RUN_STATUS[run.status]}</p>
        {offline && <p role="status" className="mt-1 text-sm text-muted-foreground">Sem conexão com o Ziv. Tentando de novo…</p>}
        {run.status === "waiting" && <p className="mt-1 text-sm text-muted-foreground">O Claude Code abre assim que o Agente do computador pegar o pedido.</p>}
        {run.status === "error" && run.error_message && <p role="alert" className="mt-2 text-sm text-destructive">{run.error_message}</p>}
        <p className="mt-2 text-sm text-muted-foreground">
          {run.person_name} · <span className="font-mono text-[0.8rem]">{formatWhen(run.created_at)}</span>
          {finished && run.started_at && <> · <span className="font-mono text-[0.8rem]">{formatDuration(run.started_at, run.finished_at)}</span></>}
          {run.computer_name && <> · {run.computer_name}</>}
        </p>
        <p className="mt-1 break-all font-mono text-[0.8rem] text-muted-foreground">{run.folder}</p>
      </header>

      {request && (
        <section className={cn(box, "mb-4")}>
          <h2 className="font-heading text-base">Pedido</h2>
          <p className="mt-1.5 whitespace-pre-wrap text-sm">{request}</p>
        </section>
      )}

      {(finished || run.final_text || run.text_unreadable) && (
        <section className={cn(box, "mb-4")}>
          <h2 className="font-heading text-base">Resposta do Claude</h2>
          {run.text_unreadable ? (
            <p className="mt-1.5 text-sm text-muted-foreground">Não consegui ler a conversa do Claude.</p>
          ) : run.final_text ? (
            <p className="mt-1.5 whitespace-pre-wrap text-sm">{run.final_text}</p>
          ) : (
            <p className="mt-1.5 text-sm text-muted-foreground">O Claude não deixou uma resposta final.</p>
          )}
        </section>
      )}

      {run.files.length > 0 && (
        <section>
          <h2 className="mb-2.5 font-heading text-base">Arquivos</h2>
          <ul className="divide-y divide-border overflow-hidden rounded-xl border border-border bg-card">
            {run.files.map((f) => <FileRow key={f.id} run={run} f={f} />)}
            {(run.kept_on_pc_more ?? 0) > 0 && (
              <li className="px-4 py-2.5 text-sm text-muted-foreground">
                e mais {(run.kept_on_pc_more ?? 0).toLocaleString("pt-BR")} arquivos ficaram no PC de {run.person_name}
              </li>
            )}
          </ul>
        </section>
      )}
    </article>
  )
}
