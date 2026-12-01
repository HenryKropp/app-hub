import { useState } from "react"
import { MonitorDown, Share, SquarePlus } from "lucide-react"
import { appleBrowser, useInstall } from "@/lib/install"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog"

/** useInstallAction: what the "Instalar o Ziv" entries do, or null when there
 *  is nothing to offer (already installed, or a browser that cannot). The
 *  dialog it returns explains the iPhone steps and must be rendered. */
export function useInstallAction() {
  const { mode, install } = useInstall()
  const [steps, setSteps] = useState(false)
  const run = mode === "prompt" ? () => void install() : mode === "apple" ? () => setSteps(true) : null
  const dialog = <AppleSteps open={steps} onClose={() => setSteps(false)} />
  return { run, dialog }
}

/** InstallNavItem: the sidebar entry (computer). */
export function InstallNavItem({ className, onClick }: { className: string; onClick: () => void }) {
  return (
    <button type="button" onClick={onClick} className={className}>
      <MonitorDown className="size-[18px]" />
      Instalar o Ziv
    </button>
  )
}

// Where the share button is, per iPhone browser.
const SHARE_PLACE = {
  safari: { browser: "No Safari", where: ", na barra de baixo" },
  chrome: { browser: "No Chrome", where: ", no canto direito da barra de endereço, lá em cima" },
  other: { browser: "No navegador", where: "" },
}

function AppleSteps({ open, onClose }: { open: boolean; onClose: () => void }) {
  const place = SHARE_PLACE[appleBrowser()]
  return (
    <Dialog open={open} onOpenChange={(v) => !v && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Instalar o Ziv no iPhone</DialogTitle>
          <DialogDescription>O Ziv ganha um ícone na tela de início e abre em tela cheia, como um app.</DialogDescription>
        </DialogHeader>
        <ol className="space-y-3 text-sm">
          <li className="flex items-start gap-3">
            <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-secondary text-xs font-semibold">1</span>
            <span>
              {place.browser}, toque em <strong className="font-medium">Compartilhar</strong>{" "}
              <Share className="inline size-4 align-text-bottom" aria-label="(o quadrado com a seta para cima)" />{place.where}.
            </span>
          </li>
          <li className="flex items-start gap-3">
            <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-secondary text-xs font-semibold">2</span>
            <span>
              Escolha <strong className="font-medium">Adicionar à Tela de Início</strong>{" "}
              <SquarePlus className="inline size-4 align-text-bottom" aria-hidden />. Se não aparecer, role a lista ou toque em <strong className="font-medium">Ver mais</strong>.
            </span>
          </li>
          <li className="flex items-start gap-3">
            <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-secondary text-xs font-semibold">3</span>
            <span>Toque em <strong className="font-medium">Adicionar</strong>. Pronto: abra o Ziv pelo ícone.</span>
          </li>
        </ol>
        <DialogFooter>
          <Button onClick={onClose}>Entendi</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
