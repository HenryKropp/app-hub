import { useEffect, useState } from "react"
import { Link } from "react-router-dom"
import { ChevronRight } from "lucide-react"
import { Button } from "@/components/ui/button"
import { LoadError, PageHeader } from "@/components/bits"
import { RequestCard } from "@/components/governance/RequestCard"
import { SitesSection } from "@/components/governance/SitesSection"
import { api, type ApprovalRequest, type SkillOpenRequest } from "@/lib/api"
import { relativeDate } from "@/lib/runs"

const box = "divide-y divide-border overflow-hidden rounded-xl border border-border bg-card"

/** Aprovações: what waits for me to decide, and what went live with a warning (ADR 046). */
export function ApprovalsPage() {
  const [list, setList] = useState<ApprovalRequest[] | null>(null)
  const [error, setError] = useState("")
  const [notice, setNotice] = useState("")
  const [tries, setTries] = useState(0)

  useEffect(() => {
    let gone = false
    api.approvals().then((l) => !gone && setList(l), (e: Error) => !gone && setError(e.message))
    return () => { gone = true }
  }, [tries])

  const changed = (msg: string) => {
    setNotice(msg)
    setTries((n) => n + 1)
  }
  const open = list?.filter((r) => r.status === "open") ?? []
  const autos = list?.filter((r) => r.status === "auto") ?? []

  return (
    <>
      <PageHeader title="Aprovações" />
      <p className="mt-1 text-sm text-muted-foreground">Apps e artifacts que só vão ao ar depois que você aprovar.</p>
      {notice && <p role="status" className="mt-4 rounded-lg border border-border px-4 py-2.5 text-sm">{notice}</p>}
      {error && <div className="mt-6"><LoadError message={error} onRetry={() => { setError(""); setTries((n) => n + 1) }} /></div>}
      {list === null && !error && <p className="mt-6 text-sm text-muted-foreground">Carregando…</p>}
      {list && (
        <>
          <section className="mt-6">
            <h2 className="mb-2.5 font-heading text-base">
              Esperando você <span className="text-sm text-muted-foreground tabular-nums">{open.length}</span>
            </h2>
            {open.length === 0 ? (
              <p className="rounded-xl border border-dashed border-border px-4 py-5 text-sm text-muted-foreground">Nada esperando sua aprovação.</p>
            ) : (
              <ul className={box}>{open.map((r) => <RequestCard key={r.id} request={r} onChanged={changed} />)}</ul>
            )}
          </section>
          {autos.length > 0 && (
            <details className="group mt-8">
              <summary className="flex cursor-pointer list-none items-center gap-1.5 text-sm font-medium [&::-webkit-details-marker]:hidden">
                <ChevronRight className="size-4 transition-transform group-open:rotate-90" aria-hidden />
                Foram ao ar com aviso <span className="text-muted-foreground tabular-nums">{autos.length}</span>
                <span className="font-normal text-muted-foreground">· últimos 30 dias</span>
              </summary>
              <ul className={`${box} mt-2.5`}>{autos.map((r) => <RequestCard key={r.id} request={r} onChanged={changed} />)}</ul>
            </details>
          )}
        </>
      )}
      <SkillOpenSection onChanged={setNotice} />
      {/* TI decides sites here too, not only admins in Admin (ADR 051). */}
      <SitesSection />
    </>
  )
}

/** Skills whose area people asked to open to the whole company (ADR 052).
 * The server lists only the ones this person may open; hidden when none. */
function SkillOpenSection({ onChanged }: { onChanged: (msg: string) => void }) {
  const [list, setList] = useState<SkillOpenRequest[]>([])
  const [tries, setTries] = useState(0)
  const [busy, setBusy] = useState(0)

  useEffect(() => {
    let gone = false
    api.skillOpenRequests().then((l) => !gone && setList(l), () => !gone && setList([]))
    return () => { gone = true }
  }, [tries])

  if (list.length === 0) return null

  async function openSkill(s: SkillOpenRequest) {
    setBusy(s.id)
    try {
      await api.setSkillAccess(s.id, { restricted: false, area_ids: [], person_ids: [] })
      onChanged(`${s.name} agora aparece para a empresa toda.`)
    } catch (e) {
      onChanged((e as Error).message)
    }
    setBusy(0)
    setTries((n) => n + 1)
  }

  return (
    <section className="mt-8">
      <h2 className="mb-2.5 font-heading text-base">
        Skills pedindo para abrir <span className="text-sm text-muted-foreground tabular-nums">{list.length}</span>
      </h2>
      <ul className={box}>
        {list.map((s) => (
          <li key={s.id} className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
            <div className="min-w-0">
              <Link to={`/skills/${s.id}`} className="font-medium hover:underline">{s.name}</Link>
              <p className="text-sm text-muted-foreground">
                {s.area} · {s.requested_by} pediu {relativeDate(s.at)}
              </p>
            </div>
            <Button type="button" className="h-8" disabled={busy === s.id} onClick={() => void openSkill(s)}>
              Abrir para a empresa
            </Button>
          </li>
        ))}
      </ul>
    </section>
  )
}
