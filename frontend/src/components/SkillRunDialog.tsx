import { useEffect, useState } from "react"
import { useNavigate } from "react-router-dom"
import { FolderOpen, LoaderCircle } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { Textarea } from "@/components/ui/textarea"
import { api } from "@/lib/api"

const MAX_EXTRA = 4000

/** ▶ Rodar no meu Claude: the folder and an optional extra ask, then the run page opens. */
export function SkillRunDialog({ skill, computerName, open, onClose }: { skill: { id: number; name: string }; computerName: string; open: boolean; onClose: () => void }) {
  const navigate = useNavigate()
  const [folder, setFolder] = useState("")
  const [extra, setExtra] = useState("")
  const [error, setError] = useState("")
  const [choosing, setChoosing] = useState(false)
  const [submitting, setSubmitting] = useState(false)

  useEffect(() => {
    if (!open) return
    let mounted = true
    setExtra("")
    setError("")
    setSubmitting(false)
    api.skillRunFolder(skill.id).then(
      (r) => mounted && setFolder(r.folder),
      () => mounted && setFolder(""),
    )
    return () => { mounted = false }
  }, [open, skill.id])

  const choose = async () => {
    setError("")
    setChoosing(true)
    try {
      const r = await api.chooseFolder(folder)
      if (!r.canceled) setFolder(r.folder)
    } catch (e) {
      setError(e instanceof Error ? e.message : "Não foi possível abrir a janela de pastas.")
    } finally {
      setChoosing(false)
    }
  }

  const submit = async () => {
    setError("")
    setSubmitting(true)
    try {
      const run = await api.startSkillRun(skill.id, { folder: folder.trim(), extra })
      onClose()
      navigate(`/skills/execucoes/${run.id}`)
    } catch (e) {
      setError(e instanceof Error ? e.message : "Não consegui começar a execução.")
      setSubmitting(false)
    }
  }

  return (
    <Dialog open={open} onOpenChange={(v) => !v && onClose()}>
      <DialogContent className="max-h-[90dvh] overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle className="pr-6">Rodar "{skill.name}" no meu Claude</DialogTitle>
        </DialogHeader>
        <dl className="grid grid-cols-[auto_1fr] items-center gap-x-4 gap-y-3 text-sm">
          <dt className="text-muted-foreground">Computador</dt>
          <dd className="font-medium">{computerName}</dd>
          <dt className="text-muted-foreground">Pasta</dt>
          <dd className="flex min-w-0 items-center justify-between gap-3">
            {folder ? <span className="min-w-0 break-all font-mono text-[0.8rem]">{folder}</span> : <span className="text-muted-foreground">Nenhuma ainda</span>}
            <Button type="button" size="sm" variant={folder ? "outline" : "default"} className="shrink-0 gap-1.5" onClick={() => void choose()} disabled={choosing || submitting}>
              <FolderOpen className="size-4" /> {folder ? "Trocar" : "Escolher pasta"}
            </Button>
          </dd>
        </dl>
        {choosing && <p className="text-sm text-muted-foreground">A janela de pastas abriu no seu computador.</p>}
        <div className="flex flex-col gap-1.5">
          <label htmlFor="skill-extra" className="text-sm font-medium">Algo a mais para o Claude (opcional)</label>
          <Textarea id="skill-extra" value={extra} maxLength={MAX_EXTRA} rows={4} onChange={(e) => setExtra(e.target.value)} disabled={submitting} />
          <p className="text-right font-mono text-xs text-muted-foreground">{extra.length}/{MAX_EXTRA}</p>
        </div>
        <p className="text-sm text-muted-foreground">O Claude Code abre numa janela no seu computador. Você vê e aprova cada passo.</p>
        <p className="text-sm text-muted-foreground">
          O que você escrever nesta conversa, a resposta final do Claude e os arquivos novos desta pasta vão para o Ziv. Você, quem cuida da skill e o líder da área podem ver. A execução termina quando você fechar a janela.
        </p>
        {error && <p role="alert" className="rounded-md bg-destructive/10 px-3 py-2 text-sm text-destructive">{error}</p>}
        <DialogFooter>
          <Button variant="outline" onClick={onClose} disabled={submitting}>Cancelar</Button>
          <Button variant="run" className="px-4" onClick={() => void submit()} disabled={submitting || choosing || folder.trim() === ""}>
            {submitting && <LoaderCircle className="size-4 animate-spin" />} Rodar
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
