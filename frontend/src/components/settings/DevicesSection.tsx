import { useCallback, useEffect, useState } from "react"
import { toast } from "sonner"
import { Button } from "@/components/ui/button"
import { api, type Device } from "@/lib/api"
import { describeDevice, methodLabel } from "@/lib/devices"
import { formatWhen } from "@/lib/runs"

/** Configurações → Aparelhos conectados: where the person is signed in, with a way out of each. */
export function DevicesSection() {
  const [devices, setDevices] = useState<Device[] | null>(null)
  const [loadError, setLoadError] = useState("")
  const [error, setError] = useState("")
  const [busy, setBusy] = useState(false)

  const load = useCallback(() => {
    api.mySessions().then((rows) => { setDevices(rows); setLoadError("") }, (e: Error) => setLoadError(e.message))
  }, [])
  useEffect(load, [load])

  const end = async (d: Device) => {
    if (!window.confirm(`Sair do Ziv em ${describeDevice(d.user_agent)}? Quem estiver usando esse aparelho vai precisar entrar de novo.`)) return
    setError("")
    setBusy(true)
    try {
      await api.endMySession(d.id)
      setDevices((rows) => rows?.filter((r) => r.id !== d.id) ?? rows)
    } catch (e) {
      setError(e instanceof Error ? e.message : "Não foi possível sair desse aparelho.")
    } finally {
      setBusy(false)
    }
  }

  const endOthers = async () => {
    if (!window.confirm("Sair de todos os outros aparelhos? Só este continua conectado.")) return
    setError("")
    setBusy(true)
    try {
      await api.endOtherSessions()
      setDevices((rows) => rows?.filter((r) => r.current) ?? rows)
      toast.success("Pronto. Só este aparelho continua conectado.")
    } catch (e) {
      setError(e instanceof Error ? e.message : "Não foi possível sair dos outros aparelhos.")
    } finally {
      setBusy(false)
    }
  }

  const others = devices?.filter((d) => !d.current).length ?? 0

  return (
    <section aria-labelledby="aparelhos-titulo">
      <h2 id="aparelhos-titulo" className="font-heading text-lg">Aparelhos conectados</h2>
      <p className="mt-1 mb-5 max-w-[68ch] text-muted-foreground">Onde você está conectado ao Ziv agora. Se não reconhecer algum, saia dele e troque sua senha.</p>
      {loadError ? (
        <p role="alert" className="text-sm text-destructive">{loadError}</p>
      ) : devices === null ? (
        <p className="text-sm text-muted-foreground">Carregando…</p>
      ) : (
        <>
          <ul aria-label="Aparelhos conectados" className="divide-y divide-border rounded-xl border border-border bg-card">
            {devices.map((d) => (
              <li key={d.id} className="flex flex-wrap items-center gap-3 px-4 py-3">
                <div className="min-w-0 flex-1">
                  <p className="font-medium">
                    {describeDevice(d.user_agent)}
                    {d.current && <span className="ml-2 rounded-full bg-ok-soft px-2 py-0.5 text-xs font-medium text-ok">Este aparelho</span>}
                  </p>
                  <p className="text-sm text-muted-foreground">
                    Entrou com {methodLabel(d.method).toLowerCase()} em {formatWhen(d.created_at)} · Último uso {formatWhen(d.last_used_at)}{d.ip && ` · Endereço ${d.ip}`}
                  </p>
                </div>
                {!d.current && <Button variant="outline" size="sm" disabled={busy} aria-label={`Sair de ${describeDevice(d.user_agent)}`} onClick={() => void end(d)}>Sair</Button>}
              </li>
            ))}
          </ul>
          {others > 0 && <Button variant="outline" size="sm" className="mt-3" disabled={busy} onClick={() => void endOthers()}>Sair de todos os outros</Button>}
        </>
      )}
      {error && <p role="alert" className="mt-2 text-sm text-destructive">{error}</p>}
    </section>
  )
}
