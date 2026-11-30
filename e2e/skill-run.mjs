// The ▶ of a skill end to end (ADR 053, delivery 1) in empresa Teste, with a
// fake Agente: pair, pick a folder, take the claude job, send started, the
// zip of files and finished. Screenshots at 1280×720 and 375×812.
// Run against an isolated DEV_MODE Ziv (never the one on 8080), e.g.:
//   ZIV_API=http://localhost:8091 npx vite --port 5180   (frontend)
//   BASE=http://localhost:5180 OUT=<dir> node skill-run.mjs
import { chromium } from "playwright"
import { mkdirSync } from "node:fs"

const BASE = process.env.BASE ?? "http://localhost:5180"
const W = `${BASE}/w/teste`
const OUT = process.env.OUT ?? "shots/skill-run"
mkdirSync(OUT, { recursive: true })
const hdr = { Origin: BASE, "Content-Type": "application/json" }
const stamp = Date.now().toString(36)
const FOLDER = "C:\\Users\\ana\\Documentos\\Relatorios"
const VERSION = "0.7.0"

const fail = (msg) => { throw new Error(msg) }
const expect = (ok, msg) => { if (!ok) fail(msg); console.log("ok:", msg) }

// ---- a minimal "stored" zip ----
const crcTable = Array.from({ length: 256 }, (_, n) => { let c = n; for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1; return c >>> 0 })
const crc32 = (buf) => { let c = 0xffffffff; for (const b of buf) c = crcTable[(c ^ b) & 0xff] ^ (c >>> 8); return (c ^ 0xffffffff) >>> 0 }
const zipOf = (files) => {
  const parts = [], central = []
  let offset = 0
  for (const [name, text] of Object.entries(files)) {
    const n = Buffer.from(name), d = Buffer.from(text), crc = crc32(d)
    const local = Buffer.alloc(30)
    local.writeUInt32LE(0x04034b50, 0); local.writeUInt16LE(20, 4); local.writeUInt32LE(crc, 14)
    local.writeUInt32LE(d.length, 18); local.writeUInt32LE(d.length, 22); local.writeUInt16LE(n.length, 26)
    const cd = Buffer.alloc(46)
    cd.writeUInt32LE(0x02014b50, 0); cd.writeUInt16LE(20, 4); cd.writeUInt16LE(20, 6); cd.writeUInt32LE(crc, 16)
    cd.writeUInt32LE(d.length, 20); cd.writeUInt32LE(d.length, 24); cd.writeUInt16LE(n.length, 28); cd.writeUInt32LE(offset, 42)
    parts.push(local, n, d); central.push(cd, n)
    offset += 30 + n.length + d.length
  }
  const cdBuf = Buffer.concat(central)
  const end = Buffer.alloc(22)
  end.writeUInt32LE(0x06054b50, 0); end.writeUInt16LE(Object.keys(files).length, 8); end.writeUInt16LE(Object.keys(files).length, 10)
  end.writeUInt32LE(cdBuf.length, 12); end.writeUInt32LE(offset, 16)
  return Buffer.concat([...parts, cdBuf, end])
}

const browser = await chromium.launch()
const as = async (email, viewport = { width: 1280, height: 720 }) => {
  const ctx = await browser.newContext({ viewport, colorScheme: "light" })
  await ctx.addInitScript(() => { try { localStorage.setItem("apphub-theme", "light") } catch { /* ignore */ } })
  const r = await ctx.request.post(`${W}/api/dev/login`, { headers: hdr, data: { email } })
  if (!r.ok()) fail(`login ${email}: ${r.status()}`)
  return ctx
}
const ok = async (ctx, method, path, data) => {
  const r = await ctx.request.fetch(`${W}${path}`, { method, headers: hdr, data })
  const text = await r.text()
  if (r.status() >= 400) fail(`${method} ${path} → ${r.status()} ${text}`)
  return text ? JSON.parse(text) : undefined
}

const admin = await as(process.env.ZIV_ADMIN_EMAIL ?? "admin@exemplo.com")

// ---- the skill ----
const areas = await ok(admin, "GET", "/api/areas")
const skillName = `Relatório do dia ${stamp}`
const skill = await ok(admin, "POST", "/api/skills", {
  area_id: areas[0].id,
  files: [{ path: "SKILL.md", content: `---\nname: ${skillName}\ndescription: Monta o relatório do dia a partir dos arquivos da pasta.\n---\n\nLeia os arquivos da pasta e escreva relatorio.txt com um resumo.\n` }],
})
console.log("skill", skill.id)

// ---- the fake Agente ----
const agent = { token: "", jobs: [], stop: false }
const api = (path, init = {}) => fetch(`${W}${path}`, { ...init, headers: { Origin: BASE, "Content-Type": "application/json", ...(agent.token ? { Authorization: `Bearer ${agent.token}` } : {}), ...init.headers } })
const post = async (path, body) => { const r = await api(path, { method: "POST", body: JSON.stringify(body) }); if (r.status >= 400) fail(`${path} → ${r.status} ${await r.text()}`); return r }
const pair = await (await api("/api/agent/pair/start", { method: "POST", body: JSON.stringify({ computer_name: "PC da Ana" }) })).json()
await ok(admin, "POST", `/api/pairings/${pair.code}/approve`)
const polled = await (await api("/api/agent/pair/poll", { method: "POST", body: JSON.stringify({ secret: pair.secret }) })).json()
expect(polled.status === "approved" && polled.token, "computer paired")
agent.token = polled.token
await post("/api/agent/hello", { name: "PC da Ana", version: VERSION, can_update: true, can_stop: true })

let onTaken
const taken = new Promise((res) => { onTaken = res })
let claudeJob
const loop = (async () => {
  while (!agent.stop) {
    let r
    try { r = await api("/api/agent/next") } catch { continue }
    if (r.status === 204) continue
    if (r.status !== 200) { await new Promise((s) => setTimeout(s, 500)); continue }
    const job = await r.json()
    if (job.kind === "choose_folder") await post(`/api/agent/jobs/${job.id}/result`, { event: "done", folder: FOLDER })
    else if (job.kind === "claude") { claudeJob = job; await post(`/api/agent/jobs/${job.id}/result`, { event: "started" }); onTaken(job) }
    else await post(`/api/agent/jobs/${job.id}/result`, { event: "failed", error: "fake agent" })
  }
})()

const shot = async (page, name) => {
  await page.waitForTimeout(800)
  await page.screenshot({ path: `${OUT}/${name}.png` })
  const over = await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth)
  console.log("saved", name, over ? "OVERFLOW-X" : "ok")
  if (over) fail(`horizontal overflow in ${name}`)
}

try {
  for (const [tag, viewport] of [["desk", { width: 1280, height: 720 }], ["mobile", { width: 375, height: 812 }]]) {
    const ctx = await as(process.env.ZIV_ADMIN_EMAIL ?? "admin@exemplo.com", viewport)
    const page = await ctx.newPage()
    await page.goto(`${W}/skills/${skill.id}`)
    await page.getByRole("button", { name: /Rodar no meu Claude/ }).waitFor()
    await shot(page, `${tag}-1-skill`)
    await page.getByRole("button", { name: /Rodar no meu Claude/ }).click()
    const pick = page.getByRole("button", { name: /Escolher pasta|Trocar/ })
    await pick.waitFor()
    await shot(page, `${tag}-2-dialogo-vazio`)
    await pick.click()
    await page.getByText(FOLDER).waitFor()
    await page.getByLabel(/Algo a mais/).fill("Use só os arquivos de novembro.")
    await shot(page, `${tag}-3-dialogo-pasta`)

    let started
    if (tag === "desk") { started = taken } else { started = new Promise((res) => { onTaken = res }) }
    await page.getByRole("button", { name: "Rodar", exact: true }).click()
    await page.waitForURL(/\/skills\/execucoes\/\d+/)
    const job = await started
    await page.waitForTimeout(2500)
    await shot(page, `${tag}-4-rodando`)

    const payload = job.payload
    expect(payload.folder === FOLDER && payload.extra === "Use só os arquivos de novembro.", "job carries folder and extra")
    expect(Object.keys(payload.files).some((p) => p.includes("SKILL.md")), "job carries the skill files")
    const zip = zipOf({ "relatorio.txt": "Resumo do dia: tudo certo.\n" })
    const up = await api(`/api/agent/jobs/${job.id}/skill-files`, { method: "POST", body: zip, headers: { "Content-Type": "application/zip" } })
    expect(up.status === 204, `skill-files accepted (${up.status})`)
    await post(`/api/agent/jobs/${job.id}/result`, {
      event: "finished", request: `/ziv-skill Use só os arquivos de novembro.`,
      final_text: "Pronto. Montei o relatório do dia em relatorio.txt com o resumo dos arquivos de novembro.\n\n- 12 arquivos lidos\n- 1 arquivo gerado",
      files: [{ path: "relatorio.txt", size: 27, modified: new Date().toISOString(), change: "new" }],
      kept_on_pc: [{ path: "videos/gravacao-grande.mp4", size: 52428800, modified: new Date().toISOString(), change: "new" }],
    })
    await page.getByText("Pronto. Montei o relatório").waitFor({ timeout: 15000 })
    await page.getByText(/ficou no PC de/).waitFor()
    await shot(page, `${tag}-5-execucao`)

    await page.goto(`${W}/execucoes`)
    await page.getByText(skillName).first().waitFor()
    await shot(page, `${tag}-6-minhas-execucoes`)
    await ctx.close()

    if (tag === "desk") {
      // second run for the phone pass
      onTaken = () => {}
    }
  }
  console.log("done")
} finally {
  agent.stop = true
  await post("/api/agent/goodbye", {}).catch(() => {})
  await ok(admin, "DELETE", `/api/skills/${skill.id}`).catch(() => {})
  await browser.close()
  process.exit(0)
}
