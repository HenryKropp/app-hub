import { render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { MemoryRouter, Route, Routes } from "react-router-dom"
import { afterEach, beforeEach, expect, test, vi } from "vitest"
import { api, type Computer, type SkillDetail } from "@/lib/api"
import * as auth from "@/lib/auth"
import { ALL_CAN, ana, VIEW_ONLY } from "@/test/fixtures"
import { ComputerStatusProvider } from "@/lib/computer-status"
import { SkillPage } from "./SkillPage"

const detail = (o: Partial<SkillDetail> = {}): SkillDetail => ({
  id: 5, name: "PDF em tabela", description: "Converte PDF", tags: [], area_id: 1, area: "Operações", owner_name: "Ana",
  restricted: true, version: 1, has_script: false, users_30d: 0, updated_at: new Date().toISOString(),
  owner_id: 2, backup_id: null, backup_name: "", origin: "mcp", can: { ...ALL_CAN, audience: false }, current: 1,
  versions: [{ number: 1, size: 40, file_count: 2, has_script: false, note: "", author_name: "Ana", restored_from: null, created_at: new Date().toISOString() }],
  files: [{ path: "SKILL.md", size: 30 }, { path: "modelo.csv", size: 3 }],
  skill_md: "---\nname: PDF em tabela\n---\nPasso 1: leia o PDF.", open_request: null, leaders: ["Carla"], ...o,
})

beforeEach(() => {
  vi.spyOn(auth, "useAuth").mockReturnValue({ loading: false, needsSetup: false, person: ana, refresh: async () => {}, setPerson: () => {} })
})
afterEach(() => vi.restoreAllMocks())

const mount = () =>
  render(
    <MemoryRouter initialEntries={["/skills/5"]}>
      <Routes>
        <Route path="/skills/:id" element={<ComputerStatusProvider><SkillPage /></ComputerStatusProvider>} />
      </Routes>
    </MemoryRouter>,
  )

test("shows the SKILL.md text and how to use it", async () => {
  vi.spyOn(api, "skill").mockResolvedValue(detail())
  mount()
  expect(await screen.findByText(/Passo 1: leia o PDF\./)).toBeInTheDocument()
  expect(screen.getByText(/use a skill PDF em tabela do Ziv/)).toBeInTheDocument()
  expect(screen.getByRole("button", { name: "Copiar" })).toBeInTheDocument()
})

test("an editor without audience asks the leader to open it", async () => {
  const user = userEvent.setup()
  vi.spyOn(api, "skill").mockResolvedValue(detail())
  const ask = vi.spyOn(api, "requestSkillOpen").mockResolvedValue(detail({ open_request: { by_name: "Ana", at: new Date().toISOString() } }))
  mount()
  expect(await screen.findByText("Só a área Operações vê esta skill. Para abrir para a empresa, peça a Carla.")).toBeInTheDocument()
  await user.click(screen.getByRole("button", { name: "Pedir para abrir" }))
  expect(ask).toHaveBeenCalledWith(5)
  expect(await screen.findByText("Pedido enviado ao líder")).toBeInTheDocument()
})

test("a viewer only reads: no request button", async () => {
  vi.spyOn(api, "skill").mockResolvedValue(detail({ can: { ...VIEW_ONLY, audience: false } }))
  mount()
  await screen.findByText(/Passo 1/)
  expect(screen.queryByRole("button", { name: "Pedir para abrir" })).not.toBeInTheDocument()
})

test("the leader opens it to the company", async () => {
  const user = userEvent.setup()
  vi.spyOn(api, "skill").mockResolvedValue(detail({ can: ALL_CAN }))
  const open = vi.spyOn(api, "setSkillAccess").mockResolvedValue({} as never)
  mount()
  await user.click(await screen.findByRole("button", { name: "Abrir para a empresa" }))
  expect(open).toHaveBeenCalledWith(5, { restricted: false, area_ids: [], person_ids: [] })
})

test("opens a support file", async () => {
  const user = userEvent.setup()
  vi.spyOn(api, "skill").mockResolvedValue(detail())
  vi.spyOn(api, "skillFile").mockResolvedValue({ path: "modelo.csv", content: "a,b" })
  mount()
  await user.click(await screen.findByRole("button", { name: "modelo.csv" }))
  expect(await screen.findByText("a,b")).toBeInTheDocument()
})

test("the play button opens the dialog when there is a connected computer", async () => {
  const user = userEvent.setup()
  vi.spyOn(api, "skill").mockResolvedValue(detail())
  vi.spyOn(api, "skillRuns").mockResolvedValue({ items: [], more: false })
  vi.spyOn(api, "computers").mockResolvedValue({ computers: [{ id: 1, name: "PC do Renan", connected: true } as Computer], expected_version: "", agent_available: true })
  vi.spyOn(api, "skillRunFolder").mockResolvedValue({ folder: "C:\\R" })
  mount()
  await user.click(await screen.findByRole("button", { name: /Rodar no meu Claude/ }))
  expect(await screen.findByText('Rodar "PDF em tabela" no meu Claude')).toBeInTheDocument()
})

test("without a connected computer the play button is disabled with the reason", async () => {
  vi.spyOn(api, "skill").mockResolvedValue(detail())
  vi.spyOn(api, "skillRuns").mockResolvedValue({ items: [], more: false })
  vi.spyOn(api, "computers").mockResolvedValue({ computers: [], expected_version: "", agent_available: true })
  mount()
  expect(await screen.findByRole("button", { name: /Rodar no meu Claude/ })).toBeDisabled()
  expect(await screen.findByText("Conecte seu computador em Configurações › Meu computador.")).toBeInTheDocument()
})
