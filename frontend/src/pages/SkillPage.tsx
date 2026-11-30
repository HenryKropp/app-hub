import { useEffect, useState } from "react"
import { Link, useNavigate, useParams } from "react-router-dom"
import { ArrowLeft, Check, Copy, Lock, Play } from "lucide-react"
import { Button, buttonVariants } from "@/components/ui/button"
import { LoadError, PageHeader } from "@/components/bits"
import { SkillRunDialog } from "@/components/SkillRunDialog"
import { ApiError, api, type RunListItem, type SkillDetail } from "@/lib/api"
import { useComputerStatus } from "@/lib/computer-status"
import { formatWhen, relativeDate } from "@/lib/runs"
import { cn } from "@/lib/utils"
import { SKILL_RUN_STATUS } from "./SkillRunPage"
import { skillSource } from "./NewSkillPage"
import { usedBy } from "./SkillsPage"

const box = "rounded-xl border border-border bg-card p-5"

export function SkillPage() {
  const id = Number(useParams().id)
  const navigate = useNavigate()
  const [d, setD] = useState<SkillDetail | null>(null)
  const [error, setError] = useState("")
  const [notice, setNotice] = useState("")
  const [tries, setTries] = useState(0)
  const [open, setOpen] = useState("SKILL.md")
  const [content, setContent] = useState("")
  const [copied, setCopied] = useState(false)
  const [busy, setBusy] = useState(false)
  const [runOpen, setRunOpen] = useState(false)
  const [runs, setRuns] = useState<RunListItem[]>([])
  const { info, connected } = useComputerStatus()

  useEffect(() => {
    api.skillRuns(id).then((l) => setRuns(l.items), () => {})
  }, [id, tries])

  useEffect(() => {
    api.skill(id).then((s) => { setD(s); setOpen("SKILL.md") }, (e: Error) => setError(e.message))
  }, [id, tries])

  const ask = `use a skill ${d?.name ?? ""} do Ziv`

  async function act(fn: () => Promise<SkillDetail | unknown>, msg: string) {
    setBusy(true)
    setNotice("")
    try {
      const out = await fn()
      if (out && typeof out === "object" && "id" in out) setD(out as SkillDetail)
      else setTries((n) => n + 1)
      setNotice(msg)
    } catch (e) {
      setNotice((e as Error).message)
    }
    setBusy(false)
  }

  async function showFile(path: string) {
    setOpen(path)
    if (path === "SKILL.md") return
    setContent("")
    try {
      setContent((await api.skillFile(id, path)).content)
    } catch (e) {
      setContent((e as Error).message)
    }
  }

  async function newVersion(file: File, confirm = false) {
    setBusy(true)
    setNotice("")
    try {
      setD(await api.skillVersion(id, { ...(await skillSource(file)), ...(confirm ? { confirm_secrets: true } : {}) }))
      setNotice("Versão nova guardada.")
    } catch (e) {
      const data = e instanceof ApiError ? (e.body as { code?: string } | undefined) : undefined
      if (e instanceof ApiError && e.status === 409 && data?.code === "skill_secrets_confirmation_required") {
        if (window.confirm("Encontrei possíveis senhas ou chaves nessa skill. Guardar mesmo assim?")) {
          setBusy(false)
          return newVersion(file, true)
        }
      } else setNotice((e as Error).message)
    }
    setBusy(false)
  }

  if (error) return <LoadError message={error} onRetry={() => { setError(""); setTries((n) => n + 1) }} />
  if (!d) return <p className="text-muted-foreground">Carregando…</p>

  const leaders = d.leaders.length ? d.leaders.join(", ") : "o líder da área"

  return (
    <>
      <Link to="/skills" className="mb-3 inline-flex items-center gap-1.5 text-sm text-muted-foreground hover:text-foreground">
        <ArrowLeft className="size-4" />
        Skills
      </Link>
      <PageHeader title={d.name} />
      <p className="-mt-2 text-sm text-muted-foreground">{d.description || "Sem descrição ainda."}</p>
      <p className="mt-2 text-xs text-muted-foreground">
        {d.owner_name} · {d.area} · versão {d.current} · {relativeDate(d.updated_at)} · {usedBy(d.users_30d)}
        {d.has_script && " · tem script"}
      </p>
      {notice && <p role="status" className="mt-4 rounded-lg border border-border px-4 py-2.5 text-sm">{notice}</p>}

      {d.can.view && (
        <div className="mt-4 flex flex-wrap items-center gap-3">
          <Button type="button" variant="run" className="gap-1.5 [&_svg]:fill-current" disabled={connected === false} onClick={() => setRunOpen(true)}>
            <Play className="size-4" /> Rodar no meu Claude
          </Button>
          {connected === false && <p className="text-sm text-muted-foreground">Conecte seu computador em Configurações › Meu computador.</p>}
        </div>
      )}
      {d.can.view && (
        <SkillRunDialog
          skill={{ id, name: d.name }}
          computerName={(info?.computers.find((c) => c.connected) ?? info?.computers[0])?.name ?? ""}
          open={runOpen}
          onClose={() => setRunOpen(false)}
        />
      )}

      <section className={cn(box, "mt-6")}>
        <h2 className="font-heading text-base">Como usar</h2>
        <p className="mt-1.5 text-sm">
          No seu Claude ligado ao Ziv, peça: <span className="font-medium">{ask}</span>
        </p>
        <Button
          type="button"
          variant="outline"
          className="mt-3 h-8 gap-1.5 [&_svg]:fill-none"
          onClick={() => { void navigator.clipboard?.writeText(ask); setCopied(true) }}
        >
          {copied ? <Check className="size-4" /> : <Copy className="size-4" />}
          Copiar
        </Button>
      </section>

      {d.restricted && (
        <section className={cn(box, "mt-4 flex flex-col gap-3")}>
          <p className="flex items-start gap-2 text-sm">
            <Lock aria-hidden className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
            {d.can.audience ? `Só a área ${d.area} vê esta skill.` : `Só a área ${d.area} vê esta skill. Para abrir para a empresa, peça a ${leaders}.`}
          </p>
          {d.can.audience ? (
            <div className="flex flex-wrap items-center gap-2">
              <Button type="button" disabled={busy} onClick={() => act(() => api.setSkillAccess(id, { restricted: false, area_ids: [], person_ids: [] }), "Skill aberta para a empresa.")}>
                Abrir para a empresa
              </Button>
              {d.open_request && <span className="text-sm text-muted-foreground">{d.open_request.by_name} pediu para abrir.</span>}
            </div>
          ) : d.open_request ? (
            <p className="text-sm text-muted-foreground">Pedido enviado ao líder</p>
          ) : (
            d.can.edit && (
              <Button type="button" variant="outline" className="self-start" disabled={busy} onClick={() => act(() => api.requestSkillOpen(id), "")}>
                Pedir para abrir
              </Button>
            )
          )}
        </section>
      )}

      <section className="mt-6 grid gap-4 lg:grid-cols-[14rem_1fr]">
        <nav aria-label="Arquivos" className="flex flex-col gap-1">
          {d.files.map((f) => (
            <button
              key={f.path}
              type="button"
              onClick={() => void showFile(f.path)}
              className={cn("truncate rounded-md px-2.5 py-1.5 text-left text-sm transition-colors", open === f.path ? "bg-accent text-foreground" : "text-muted-foreground hover:bg-accent hover:text-foreground")}
            >
              {f.path}
            </button>
          ))}
        </nav>
        <pre className={cn(box, "overflow-x-auto font-mono text-[13px] leading-relaxed whitespace-pre-wrap")}>{open === "SKILL.md" ? d.skill_md : content}</pre>
      </section>

      {runs.length > 0 && (
        <section className="mt-8">
          <h2 className="mb-2.5 font-heading text-base">Execuções</h2>
          <ul className="divide-y divide-border overflow-hidden rounded-xl border border-border bg-card">
            {runs.map((r) => (
              <li key={r.id} className="flex flex-wrap items-center justify-between gap-2 px-4 py-2.5 text-sm">
                <Link to={`/skills/execucoes/${r.id}`} className="hover:underline">
                  <span className="font-mono text-[0.8rem]">{formatWhen(r.created_at)}</span> · {r.person_name}
                </Link>
                <span className="text-muted-foreground">{SKILL_RUN_STATUS[r.status as keyof typeof SKILL_RUN_STATUS] ?? r.status}</span>
              </li>
            ))}
          </ul>
        </section>
      )}

      <section className="mt-8">
        <h2 className="mb-2.5 font-heading text-base">Versões</h2>
        <ul className="divide-y divide-border overflow-hidden rounded-xl border border-border bg-card">
          {d.versions.map((v) => (
            <li key={v.number} className="flex flex-wrap items-center justify-between gap-2 px-4 py-2.5 text-sm">
              <span>
                Versão {v.number} · {v.author_name} · {relativeDate(v.created_at)}
                {v.note && <span className="text-muted-foreground"> · {v.note}</span>}
              </span>
              {d.can.restore && v.number !== d.current && (
                <Button type="button" variant="outline" className="h-7" disabled={busy} onClick={() => act(() => api.restoreSkill(id, v.number), `Voltou para a versão ${v.number}.`)}>
                  Voltar a esta
                </Button>
              )}
            </li>
          ))}
        </ul>
        <div className="mt-4 flex flex-wrap items-center gap-2">
          {d.can.edit && (
            <label className={cn(buttonVariants({ variant: "outline" }), "h-9 cursor-pointer")}>
              Mandar versão nova
              <input type="file" accept=".zip,.md" className="sr-only" onChange={(e) => { const f = e.target.files?.[0]; if (f) void newVersion(f); e.target.value = "" }} />
            </label>
          )}
          {d.can.access && (
            <Button
              type="button"
              variant="outline"
              className="h-9 text-destructive"
              disabled={busy}
              onClick={() => { if (window.confirm(`Apagar a skill ${d.name}? Quem usa deixa de achá-la no Ziv.`)) void api.deleteSkill(id).then(() => navigate("/skills"), (e: Error) => setNotice(e.message)) }}
            >
              Apagar skill
            </Button>
          )}
        </div>
      </section>
    </>
  )
}
