// Real check for "Instalar o Ziv" (ADR 054) against a production build (no Vite):
// the browser finds the manifest, the service worker takes over, Chromium has no
// installability errors, the offline page shows when the connection drops, and
// screenshots of the sidebar entry (computer) and the iPhone steps (phone).
// Needs the Go server with DEV_MODE=1 serving frontend/dist.
// Usage: BASE=http://localhost:8091 OUT=/path/to/shots node instalar-app.mjs
import { chromium, devices } from "playwright"
import { mkdirSync } from "node:fs"

const BASE = process.env.BASE ?? "http://localhost:8091"
const OUT = process.env.OUT ?? "shots/instalar-app"
const EMAIL = process.env.ZIV_ADMIN_EMAIL ?? "admin@exemplo.com"
mkdirSync(OUT, { recursive: true })

const fail = (msg) => { console.error("FALHOU:", msg); process.exitCode = 1 }
const browser = await chromium.launch()

// Computer
const ctx = await browser.newContext({ viewport: { width: 1280, height: 800 } })
const r = await ctx.request.post(`${BASE}/api/dev/login`, { headers: { Origin: BASE }, data: { email: EMAIL } })
if (!r.ok()) throw new Error("login " + r.status())
const page = await ctx.newPage()
const errors = []
page.on("pageerror", (e) => errors.push(String(e)))
page.on("console", (m) => m.type() === "error" && errors.push(m.text()))
await page.goto(`${BASE}/`)
await page.getByRole("link", { name: "Home" }).waitFor()

const manifest = await page.evaluate(() => document.querySelector('link[rel="manifest"]')?.getAttribute("href"))
if (manifest !== "/manifest.webmanifest") fail("manifest link: " + manifest)
const sw = await page.evaluate(async () => (await navigator.serviceWorker.ready).active?.scriptURL)
if (!sw?.endsWith("/sw.js")) fail("service worker: " + sw)
const cdp = await ctx.newCDPSession(page)
const inst = await cdp.send("Page.getInstallabilityErrors")
if (inst.installabilityErrors.length) fail("installability: " + JSON.stringify(inst.installabilityErrors))
else console.log("instalável: sem erros")
const appManifest = await cdp.send("Page.getAppManifest")
console.log("manifest lido pelo Chromium:", appManifest.url, appManifest.errors.length ? JSON.stringify(appManifest.errors) : "sem erros")
if (appManifest.errors.length) fail("manifest errors")

// The browser's install offer, simulated (headless Chromium does not fire it).
await page.evaluate(() => {
  const e = new Event("beforeinstallprompt")
  e.prompt = async () => {}
  e.userChoice = Promise.resolve({ outcome: "dismissed" })
  window.dispatchEvent(e)
})
await page.getByRole("button", { name: "Instalar o Ziv" }).waitFor()
await page.screenshot({ path: `${OUT}/1-computador-sidebar.png` })

// No connection: the offline page, not the browser's dinosaur.
await ctx.setOffline(true)
await page.goto(`${BASE}/apps`).catch(() => {})
await page.getByRole("heading", { name: "Sem conexão com a internet" }).waitFor({ timeout: 5000 }).catch(() => fail("offline page did not show"))
await page.screenshot({ path: `${OUT}/2-sem-conexao.png` })
await ctx.setOffline(false)
// Nothing of the company is kept on the device: only the offline page.
const cached = await page.evaluate(async () => {
  const out = []
  for (const k of await caches.keys()) for (const req of await (await caches.open(k)).keys()) out.push(new URL(req.url).pathname)
  return out.sort()
})
if (JSON.stringify(cached) !== JSON.stringify(["/offline.html"])) fail("cache keeps: " + cached)
else console.log("guardado no aparelho:", cached.join(", "))

// Phone (iPhone): the steps dialog.
const phone = await browser.newContext({ ...devices["iPhone 13"] })
await phone.request.post(`${BASE}/api/dev/login`, { headers: { Origin: BASE }, data: { email: EMAIL } })
const p2 = await phone.newPage()
await p2.goto(`${BASE}/`)
await p2.getByRole("button", { name: "Sua conta" }).click()
await p2.getByRole("menuitem", { name: "Instalar o Ziv" }).click()
await p2.getByRole("dialog", { name: "Instalar o Ziv no iPhone" }).waitFor()
await p2.screenshot({ path: `${OUT}/3-iphone-passos.png` })

// iPhone with Chrome: the steps point to Chrome's share button, not Safari's.
const chromeUA = devices["iPhone 13"].userAgent.replace("Version/", "CriOS/131.0 Version/")
const phoneChrome = await browser.newContext({ ...devices["iPhone 13"], userAgent: chromeUA })
await phoneChrome.request.post(`${BASE}/api/dev/login`, { headers: { Origin: BASE }, data: { email: EMAIL } })
const p3 = await phoneChrome.newPage()
await p3.goto(`${BASE}/`)
await p3.getByRole("button", { name: "Sua conta" }).click()
await p3.getByRole("menuitem", { name: "Instalar o Ziv" }).click()
const chromeSteps = p3.getByRole("dialog", { name: "Instalar o Ziv no iPhone" })
await chromeSteps.waitFor()
if (!(await chromeSteps.textContent()).includes("No Chrome")) fail("Chrome no iPhone: passos falam de outro navegador")
await p3.screenshot({ path: `${OUT}/4-iphone-chrome-passos.png` })

if (errors.length) console.log("erros no console:", errors.filter((e) => !/ERR_INTERNET_DISCONNECTED/.test(e)))
await browser.close()
console.log(process.exitCode ? "RESULTADO: falhou" : "RESULTADO: tudo certo")
