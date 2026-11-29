import { useEffect, useState } from "react"
import { toast } from "sonner"
import { Button } from "@/components/ui/button"
import { Section } from "@/components/ficha/Part"
import { api, type AppSite, type SiteOrigin, type SiteStatus } from "@/lib/api"

const STATUS: Record<SiteStatus, string> = { liberado: "Liberado", proibido: "Proibido", sem_decisao: "Sem decisão" }
const ORIGIN: Record<SiteOrigin, string> = { servidor: "Servidor", teste: "Teste", pc: "PC" }

/** 2048 → "2 KB", 3 MiB → "3,0 MB". */
export function formatBytes(n: number): string {
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${Math.round(n / 1024)} KB`
  return `${(n / (1024 * 1024)).toFixed(1).replace(".", ",")} MB`
}

export const formatWhen = (at: string) =>
  new Date(at).toLocaleString("pt-BR", { dateStyle: "short", timeStyle: "short" })

/**
 * Sites que este app usa (Configurações of an app): every site the app is
 * allowed to reach or did reach, where from and how much went each way.
 * Who manages sites frees one for the app or forbids it company-wide (ADR 051).
 */
export function AppSites({ appId, canManage }: { appId: number; canManage: boolean }) {
  const [sites, setSites] = useState<AppSite[] | null>(null)
  const [pcNote, setPcNote] = useState<{ note: string; at: string } | null>(null)
  const [busy, setBusy] = useState<string | null>(null)

  useEffect(() => {
    let live = true
    api.appSites(appId).then((p) => {
      if (!live) return
      setSites(p.sites)
      setPcNote(p.pc_note && p.pc_note_at ? { note: p.pc_note, at: p.pc_note_at } : null)
    }, () => live && setSites(null))
    return () => { live = false }
  }, [appId])

  if (!sites) return null

  const mark = (host: string, status: SiteStatus) =>
    setSites((all) => all?.map((s) => (s.host === host ? { ...s, status } : s)) ?? null)

  const act = async (host: string, fn: () => Promise<unknown>, status: SiteStatus) => {
    setBusy(host)
    try {
      await fn()
      mark(host, status)
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Não foi possível salvar.")
    } finally {
      setBusy(null)
    }
  }

  const forbid = (host: string) => {
    if (!window.confirm(`Proibir ${host} em todos os apps da empresa?`)) return
    void act(host, () => api.forbidSite(host, ""), "proibido")
  }

  return (
    <Section title="Sites que este app usa" id={`sites-app-${appId}`}>
      {pcNote && (
        <p className="mb-3 text-sm text-muted-foreground">
          Num PC, em {formatWhen(pcNote.at)}: {pcNote.note}. Os sites usados ali não aparecem aqui.
        </p>
      )}
      {sites.length === 0 ? (
        <p className="text-sm text-muted-foreground">Este app ainda não usou nenhum site. Nos PCs, só o Agente atualizado anota os sites.</p>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full text-sm">
            <thead className="text-left text-xs text-muted-foreground">
              <tr>
                <th className="py-1.5 pr-3 font-medium">Site</th>
                <th className="py-1.5 pr-3 font-medium">Situação</th>
                <th className="py-1.5 pr-3 font-medium">Onde</th>
                <th className="py-1.5 pr-3 font-medium">Última vez</th>
                <th className="py-1.5 pr-3 font-medium">Mandou</th>
                <th className="py-1.5 pr-3 font-medium">Recebeu</th>
                {canManage && <th className="py-1.5"><span className="sr-only">Ações</span></th>}
              </tr>
            </thead>
            <tbody>
              {sites.map((s) => (
                <tr key={s.host} className="border-t border-border align-top">
                  <td className="py-2 pr-3 font-mono text-xs">{s.host}</td>
                  <td className="py-2 pr-3">
                    {s.status === "proibido" && s.blocked > 0 ? `${STATUS.proibido} (barrado ${s.blocked}×)` : STATUS[s.status]}
                  </td>
                  <td className="py-2 pr-3">{s.origins.length ? s.origins.map((o) => ORIGIN[o]).join(", ") : "—"}</td>
                  <td className="py-2 pr-3">{s.last_at ? formatWhen(s.last_at) : "Ainda não usado"}</td>
                  <td className="py-2 pr-3">{formatBytes(s.bytes_out)}</td>
                  <td className="py-2 pr-3">{formatBytes(s.bytes_in)}</td>
                  {canManage && (
                    <td className="py-2">
                      <div className="flex flex-wrap justify-end gap-2">
                        {s.status === "sem_decisao" && (
                          <Button size="sm" variant="outline" disabled={busy === s.host}
                            onClick={() => void act(s.host, () => api.allowAppSite(appId, s.host), "liberado")}>
                            Liberar para este app
                          </Button>
                        )}
                        {s.status !== "proibido" && (
                          <Button size="sm" variant="ghost" disabled={busy === s.host} onClick={() => forbid(s.host)}>
                            Proibir na empresa
                          </Button>
                        )}
                      </div>
                    </td>
                  )}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Section>
  )
}
