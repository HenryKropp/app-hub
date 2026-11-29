import { useEffect, useState, type FormEvent, type ReactNode } from "react"
import { Link } from "react-router-dom"
import { toast } from "sonner"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { formatBytes, formatWhen } from "@/components/security/AppSites"
import { api, ApiError, type SitesInfo, type SitesSettings } from "@/lib/api"

const BLOCK_WARNING =
  "Os apps no servidor vão reiniciar. Apps que mandam e-mail direto (SMTP) ou falam com um banco de dados fora do servidor vão parar."

/**
 * Sites (Admin): the block switch, what a version test does with new sites,
 * the company's forbidden sites and the sites in use that no one decided on
 * yet (ADR 051).
 */
export function SitesSection() {
  const [info, setInfo] = useState<SitesInfo | null>(null)
  const [failed, setFailed] = useState("")
  const [hidden, setHidden] = useState(false)
  const [busy, setBusy] = useState(false)
  const [host, setHost] = useState("")
  const [note, setNote] = useState("")
  const [error, setError] = useState("")

  useEffect(() => {
    let live = true
    api.sites().then((i) => live && setInfo(i), (e) => {
      if (!live) return
      // Not TI nor admin (or TI approval is off): the section is not theirs.
      if (e instanceof ApiError && e.status === 403) setHidden(true)
      else setFailed(e instanceof Error ? e.message : "Não foi possível carregar.")
    })
    return () => { live = false }
  }, [])

  if (hidden) return null
  if (failed) return <Frame><p className="text-sm text-destructive">{failed}</p></Frame>
  if (!info) return null

  const save = async (next: SitesSettings) => {
    setBusy(true)
    try {
      const s = await api.saveSitesSettings(next)
      setInfo((i) => (i ? { ...i, ...s } : i))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Não foi possível salvar.")
    } finally {
      setBusy(false)
    }
  }

  const settings: SitesSettings = { block: info.block, test_new_sites: info.test_new_sites }

  const toggleBlock = (on: boolean) => {
    if (on && !window.confirm(BLOCK_WARNING)) return
    void save({ ...settings, block: on })
  }

  const add = async (e: FormEvent) => {
    e.preventDefault()
    setError("")
    try {
      const r = await api.forbidSite(host.trim(), note.trim())
      setInfo((i) => i && {
        ...i,
        forbidden: [{ host: r.host, note: note.trim(), added_at: new Date().toISOString() }, ...i.forbidden.filter((f) => f.host !== r.host)],
        undecided: i.undecided.filter((u) => u.host !== r.host),
      })
      setHost("")
      setNote("")
    } catch (err) {
      setError(err instanceof Error ? err.message : "Não foi possível proibir.")
    }
  }

  const remove = async (h: string) => {
    try {
      await api.unforbidSite(h)
      setInfo((i) => i && { ...i, forbidden: i.forbidden.filter((f) => f.host !== h) })
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Não foi possível remover.")
    }
  }

  return (
    <Frame>
      <div className="flex flex-col gap-6 rounded-xl border border-border bg-card p-4 text-sm">
        <div className="flex flex-col gap-1.5">
          <label className="flex items-center gap-2 font-medium">
            <input type="checkbox" className="size-4 accent-foreground" checked={info.block} disabled={busy} onChange={(e) => toggleBlock(e.target.checked)} />
            Bloquear sites fora da lista
          </label>
          {info.block ? (
            <p className="text-muted-foreground">Apps no servidor só alcançam os sites liberados para eles. Todo acesso fica anotado.</p>
          ) : (
            <p className="text-muted-foreground">Hoje o Ziv só anota. Apps que não passam pelo porteiro saem direto e não são anotados.</p>
          )}
        </div>

        <fieldset className="flex flex-col gap-1.5" disabled={busy}>
          <legend className="mb-1.5 font-medium">No teste de uma versão nova, sites novos:</legend>
          <label className="flex items-center gap-2">
            <input type="radio" className="size-4 accent-foreground" name="test_new_sites" checked={info.test_new_sites === "wait"} onChange={() => void save({ ...settings, test_new_sites: "wait" })} />
            Esperam a TI liberar
          </label>
          <label className="flex items-center gap-2">
            <input type="radio" className="size-4 accent-foreground" name="test_new_sites" checked={info.test_new_sites === "pass"} onChange={() => void save({ ...settings, test_new_sites: "pass" })} />
            Passam e ficam anotados (a senha do cofre pode ir para um site ainda não aprovado)
          </label>
        </fieldset>

        <div className="flex flex-col gap-2">
          <h3 className="font-medium">Sites proibidos</h3>
          <p className="text-muted-foreground">Valem para todos os apps, no servidor e nos PCs. Uma versão que usa um deles é recusada.</p>
          <form className="flex flex-wrap items-end gap-2" onSubmit={(e) => void add(e)}>
            <div className="flex flex-col gap-1">
              <label htmlFor="sites-host" className="text-xs">Site proibido</label>
              <Input id="sites-host" className="w-56" placeholder="exemplo.com" value={host} onChange={(e) => setHost(e.target.value)} />
            </div>
            <div className="flex flex-col gap-1">
              <label htmlFor="sites-note" className="text-xs">Nota</label>
              <Input id="sites-note" className="w-56" value={note} onChange={(e) => setNote(e.target.value)} />
            </div>
            <Button type="submit" size="sm" disabled={!host.trim()}>Proibir</Button>
          </form>
          {error && <p role="alert" className="text-destructive">{error}</p>}
          {info.forbidden.length === 0 ? (
            <p className="text-muted-foreground">Nenhum site proibido.</p>
          ) : (
            <ul className="divide-y divide-border">
              {info.forbidden.map((f) => (
                <li key={f.host} className="flex items-center justify-between gap-3 py-1.5">
                  <span><span className="font-mono text-xs">{f.host}</span>{f.note && <span className="text-muted-foreground"> — {f.note}</span>}</span>
                  <Button size="sm" variant="ghost" aria-label={`Remover ${f.host}`} onClick={() => void remove(f.host)}>Remover</Button>
                </li>
              ))}
            </ul>
          )}
        </div>

        <div className="flex flex-col gap-2">
          <h3 className="font-medium">Sites sem decisão em uso</h3>
          {info.undecided.length === 0 ? (
            <p className="text-muted-foreground">Nenhum.</p>
          ) : (
            <ul className="divide-y divide-border">
              {info.undecided.map((u) => (
                <li key={`${u.app_id}-${u.host}`} className="flex flex-wrap items-center justify-between gap-3 py-1.5">
                  <span>
                    <span className="font-mono text-xs">{u.host}</span>
                    <span className="text-muted-foreground"> em <Link className="underline" to={`/apps/${u.app_id}`}>{u.app_name}</Link></span>
                  </span>
                  <span className="text-xs text-muted-foreground">
                    {formatWhen(u.last_at)} · mandou {formatBytes(u.bytes_out)} · recebeu {formatBytes(u.bytes_in)}
                  </span>
                </li>
              ))}
            </ul>
          )}
        </div>
      </div>
    </Frame>
  )
}

function Frame({ children }: { children: ReactNode }) {
  return (
    <section aria-labelledby="sites" className="mt-10 border-t border-border pt-8">
      <h2 id="sites" className="font-heading text-xl">Sites</h2>
      <div className="mt-4">{children}</div>
    </section>
  )
}
