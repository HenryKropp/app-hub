import { useEffect, useState } from "react"
import { workspaceBasePath } from "@/lib/api"

// Installing the Ziv as an app (ADR 054). The browser offers it once the page
// has a manifest and a service worker; Chrome and Edge also hand us a
// "beforeinstallprompt" event so our own button can open their install box.
// Safari on iPhone/iPad never does: there we explain Compartilhar → Adicionar
// à Tela de Início.

type InstallPrompt = Event & { prompt: () => Promise<void>; userChoice: Promise<{ outcome: "accepted" | "dismissed" }> }

let deferred: InstallPrompt | null = null
const listeners = new Set<() => void>()
const notify = () => listeners.forEach((l) => l())

/** setupInstall links this company's manifest, registers the service worker
 *  and starts listening for the browser's install offer. Call once, early
 *  (the offer can come before React mounts). */
export function setupInstall() {
  const link = document.createElement("link")
  link.rel = "manifest"
  link.href = `${workspaceBasePath()}/manifest.webmanifest`
  document.head.appendChild(link)

  window.addEventListener("beforeinstallprompt", (e) => {
    e.preventDefault()
    deferred = e as InstallPrompt
    notify()
  })
  window.addEventListener("appinstalled", () => {
    deferred = null
    notify()
  })
  // Not in dev: Vite serves its own files and a worker would get in the way.
  if (import.meta.env.PROD && "serviceWorker" in navigator) {
    navigator.serviceWorker.register("/sw.js", { scope: "/" }).catch(() => {})
  }
}

/** isStandalone: the Ziv is open as an installed app, not in a browser tab. */
export function isStandalone(): boolean {
  return (
    window.matchMedia?.("(display-mode: standalone)").matches ||
    (navigator as Navigator & { standalone?: boolean }).standalone === true
  )
}

/** isAppleMobile: iPhone or iPad Safari, where installing is by hand. */
export function isAppleMobile(ua = navigator.userAgent, touch = navigator.maxTouchPoints): boolean {
  return /iPhone|iPad|iPod/.test(ua) || (/Macintosh/.test(ua) && touch > 1)
}

/** appleBrowser: which iPhone browser this is. Since iOS 16.4 Chrome and the
 *  others can also add the Ziv to the home screen, but the share button sits
 *  in a different place than in Safari. */
export function appleBrowser(ua = navigator.userAgent): "safari" | "chrome" | "other" {
  if (/CriOS/.test(ua)) return "chrome"
  if (/FxiOS|EdgiOS|OPiOS|GSA\//.test(ua)) return "other"
  return "safari"
}

export type InstallMode = "prompt" | "apple" | null

/** useInstall says how this browser can install the Ziv now: our button opens
 *  the browser's box ("prompt"), we show the iPhone steps ("apple"), or
 *  nothing to offer (already installed, or a browser that cannot). */
export function useInstall(): { mode: InstallMode; install: () => Promise<void> } {
  const [, force] = useState(0)
  useEffect(() => {
    const l = () => force((n) => n + 1)
    listeners.add(l)
    return () => { listeners.delete(l) }
  }, [])
  let mode: InstallMode = null
  if (!isStandalone()) mode = deferred ? "prompt" : isAppleMobile() ? "apple" : null
  const install = async () => {
    if (!deferred) return
    const offer = deferred
    await offer.prompt()
    await offer.userChoice
    // The browser's offer works once; it sends a new one if it can ask again.
    deferred = null
    notify()
  }
  return { mode, install }
}

/** testing only: pretend the browser offered (or withdrew) the install box. */
export function __setDeferredForTest(e: InstallPrompt | null) {
  deferred = e
  notify()
}
