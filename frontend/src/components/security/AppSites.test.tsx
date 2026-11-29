import { render, screen, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { afterEach, expect, test, vi } from "vitest"
import { api, type AppSite, type AppSitesPage } from "@/lib/api"
import { AppSites } from "./AppSites"

afterEach(() => vi.restoreAllMocks())

const sites: AppSite[] = [
  { host: "api.x.com", status: "liberado", origins: ["servidor"], last_at: "2026-11-29T10:00:00Z", bytes_out: 2048, bytes_in: 3 * 1024 * 1024, blocked: 0 },
  { host: "wetransfer.com", status: "proibido", origins: ["pc"], last_at: "2026-11-29T10:00:00Z", bytes_out: 0, bytes_in: 0, blocked: 2 },
  { host: "novo.com", status: "sem_decisao", origins: ["pc", "teste"], last_at: "2026-11-29T10:00:00Z", bytes_out: 100, bytes_in: 0, blocked: 0 },
  { host: "nunca.com", status: "liberado", origins: [], last_at: null, bytes_out: 0, bytes_in: 0, blocked: 0 },
]

const page: AppSitesPage = { sites, pc_note: "", pc_note_at: null }

const row = (host: string) => screen.getByText(host).closest("tr")!

test("shows the three situations, where and how much", async () => {
  vi.spyOn(api, "appSites").mockResolvedValue(page)
  render(<AppSites appId={4} canManage={false} />)
  expect(await screen.findByText("Sites que este app usa")).toBeInTheDocument()
  for (const h of ["Site", "Situação", "Onde", "Última vez", "Mandou", "Recebeu"]) expect(screen.getByRole("columnheader", { name: h })).toBeInTheDocument()
  expect(within(row("api.x.com")).getByText("Liberado")).toBeInTheDocument()
  expect(within(row("api.x.com")).getByText("2 KB")).toBeInTheDocument()
  expect(within(row("api.x.com")).getByText("3,0 MB")).toBeInTheDocument()
  expect(within(row("wetransfer.com")).getByText(/Proibido/)).toBeInTheDocument()
  expect(within(row("novo.com")).getByText("Sem decisão")).toBeInTheDocument()
  expect(within(row("novo.com")).getByText("PC, Teste")).toBeInTheDocument()
  expect(within(row("nunca.com")).getByText("Ainda não usado")).toBeInTheDocument()
  expect(screen.queryByRole("button", { name: "Liberar para este app" })).not.toBeInTheDocument()
  expect(screen.queryByRole("button", { name: "Proibir na empresa" })).not.toBeInTheDocument()
})

test("TI frees a site for the app and the row updates", async () => {
  vi.spyOn(api, "appSites").mockResolvedValue(page)
  const allow = vi.spyOn(api, "allowAppSite").mockResolvedValue({ host: "novo.com" })
  render(<AppSites appId={4} canManage />)
  await screen.findByText("novo.com")
  expect(within(row("api.x.com")).queryByRole("button", { name: "Liberar para este app" })).not.toBeInTheDocument()
  await userEvent.click(within(row("novo.com")).getByRole("button", { name: "Liberar para este app" }))
  expect(allow).toHaveBeenCalledWith(4, "novo.com")
  expect(within(row("novo.com")).getByText("Liberado")).toBeInTheDocument()
})

test("TI forbids a site for the whole company", async () => {
  vi.spyOn(api, "appSites").mockResolvedValue(page)
  vi.spyOn(window, "confirm").mockReturnValue(true)
  const forbid = vi.spyOn(api, "forbidSite").mockResolvedValue({ host: "novo.com" })
  render(<AppSites appId={4} canManage />)
  await screen.findByText("novo.com")
  await userEvent.click(within(row("novo.com")).getByRole("button", { name: "Proibir na empresa" }))
  expect(forbid).toHaveBeenCalledWith("novo.com", "")
  expect(within(row("novo.com")).getByText(/Proibido/)).toBeInTheDocument()
})

test("who cannot see the sites gets nothing", async () => {
  const p = Promise.reject(new Error("Você não pode ver os sites deste app."))
  p.catch(() => {})
  vi.spyOn(api, "appSites").mockReturnValue(p)
  const { container } = render(<AppSites appId={4} canManage={false} />)
  await new Promise((r) => setTimeout(r, 0))
  expect(container).toBeEmptyDOMElement()
})

test("says when a PC could not note the sites", async () => {
  vi.spyOn(api, "appSites").mockResolvedValue({ sites: [], pc_note: "sites não anotados: o PC usa configuração automática de proxy", pc_note_at: "2026-11-29T10:00:00Z" })
  render(<AppSites appId={4} canManage={false} />)
  expect(await screen.findByText(/o PC usa configuração automática de proxy/)).toBeInTheDocument()
  expect(screen.getByText(/só o Agente atualizado anota/)).toBeInTheDocument()
})
