import { useEffect, useMemo, useState } from "react"
import { Link } from "react-router-dom"
import { Lock, Plus, Search, Sparkles, X } from "lucide-react"
import { buttonVariants } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { EmptyState, LoadError, NativeSelect, PageHeader } from "@/components/bits"
import { api, type SkillSummary } from "@/lib/api"
import { useAuth } from "@/lib/auth"
import { canRegister } from "@/lib/permissions"
import { cn } from "@/lib/utils"

export const usedBy = (n: number) => `usada por ${n} ${n === 1 ? "pessoa" : "pessoas"} em 30 dias`

/** Skills do Claude guardadas no Ziv (ADR 052): achar e usar pelo Claude. */
export function SkillsPage() {
  const { person } = useAuth()
  const [items, setItems] = useState<SkillSummary[] | null>(null)
  const [error, setError] = useState("")
  const [tries, setTries] = useState(0)
  const [q, setQ] = useState("")
  const [areaId, setAreaId] = useState("")

  useEffect(() => {
    api.skills().then(setItems, (e: Error) => setError(e.message))
  }, [tries])

  const areas = useMemo(() => {
    const m = new Map<number, string>()
    items?.forEach((s) => m.set(s.area_id, s.area))
    return [...m].sort((a, b) => a[1].localeCompare(b[1]))
  }, [items])

  const shown = useMemo(() => {
    const term = q.trim().toLowerCase()
    return (items ?? []).filter((s) => {
      if (areaId && String(s.area_id) !== areaId) return false
      return !term || [s.name, s.description, s.area, ...s.tags].some((t) => t.toLowerCase().includes(term))
    })
  }, [items, q, areaId])

  const canReg = canRegister(person)
  const newButton = (className?: string) => (
    <Link to="/skills/nova" className={cn(buttonVariants(), "h-9 gap-1.5 rounded-lg px-3 [&_svg]:fill-none", className)}>
      <Plus className="size-4" />
      Adicionar skill
    </Link>
  )

  return (
    <>
      <PageHeader title="Skills">
        {items && items.length > 0 && (
          <div className="flex w-full flex-wrap items-center gap-2 md:w-auto">
            <div className="relative w-full md:w-64 md:flex-none">
              <Search className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" />
              <Input
                type="search"
                aria-label="Buscar skills"
                value={q}
                onChange={(e) => setQ(e.target.value)}
                onKeyDown={(e) => e.key === "Escape" && setQ("")}
                placeholder="Buscar skills…"
                className="h-9 rounded-lg bg-card pr-8 pl-8 [&::-webkit-search-cancel-button]:hidden"
              />
              {q && (
                <button type="button" aria-label="Limpar busca" title="Limpar busca" onClick={() => setQ("")} className="absolute top-1/2 right-1.5 -translate-y-1/2 rounded-md p-1 text-muted-foreground hover:bg-accent hover:text-foreground">
                  <X className="size-3.5" />
                </button>
              )}
            </div>
            <NativeSelect aria-label="Área" value={areaId} onChange={(e) => setAreaId(e.target.value)} className="w-auto max-w-44">
              <option value="">Todas as áreas</option>
              {areas.map(([id, name]) => (
                <option key={id} value={id}>
                  {name}
                </option>
              ))}
            </NativeSelect>
            {canReg && newButton()}
          </div>
        )}
      </PageHeader>
      <p className="-mt-2 mb-6 text-sm text-muted-foreground">Instruções prontas para o Claude fazer tarefas do jeito da empresa.</p>

      {error && <LoadError message={error} onRetry={() => { setError(""); setTries((n) => n + 1) }} />}
      {items === null && !error && <p className="text-muted-foreground">Carregando…</p>}

      {items?.length === 0 && (
        <EmptyState title="Nenhuma skill ainda" action={canReg && newButton("mt-2 h-10 px-4")}>
          Nenhuma skill ainda. Guarde a primeira pelo seu Claude: peça "guarda essa skill no Ziv".
        </EmptyState>
      )}

      {items && items.length > 0 && shown.length === 0 && <p className="text-muted-foreground">Nada encontrado para essa busca.</p>}

      <ul className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
        {shown.map((s) => (
          <li key={s.id}>
            <div className="group relative flex h-full min-h-36 flex-col rounded-xl border border-border bg-card p-5 transition-colors hover:border-input hover:bg-[color-mix(in_oklch,var(--card),var(--foreground)_1.5%)]">
              <h2 className="flex items-start gap-2 font-heading text-[1.05rem] leading-snug">
                <Sparkles aria-hidden className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
                <Link to={`/skills/${s.id}`} className="min-w-0 after:absolute after:inset-0 after:rounded-xl focus-visible:outline-none focus-visible:after:ring-2 focus-visible:after:ring-ring">
                  {s.name}
                </Link>
                {s.restricted && <Lock aria-label="Só para a área" className="mt-1 size-3.5 shrink-0 text-muted-foreground" />}
                {s.has_script && <span className="ml-auto shrink-0 rounded-full border border-border px-2 py-0.5 text-xs text-muted-foreground">tem script</span>}
              </h2>
              <p className="mt-1.5 line-clamp-2 text-sm text-muted-foreground">{s.description || "Sem descrição ainda."}</p>
              <p className="mt-auto pt-4 text-xs text-muted-foreground">
                {s.owner_name} · {s.area} · {usedBy(s.users_30d)}
              </p>
            </div>
          </li>
        ))}
      </ul>
    </>
  )
}
