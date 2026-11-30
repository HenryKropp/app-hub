import { render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { MemoryRouter, Route, Routes } from "react-router-dom"
import { afterEach, beforeEach, expect, test, vi } from "vitest"
import { api, type SkillSummary } from "@/lib/api"
import * as auth from "@/lib/auth"
import { henry } from "@/test/fixtures"
import { SkillsPage } from "./SkillsPage"

export const skill = (o: Partial<SkillSummary> = {}): SkillSummary => ({
  id: 1, name: "PDF em tabela", description: "Converte PDF em planilha", tags: ["pdf"], area_id: 1, area: "Operações",
  owner_name: "Ana", restricted: true, version: 2, has_script: false, users_30d: 12, updated_at: new Date().toISOString(), ...o,
})

beforeEach(() => {
  vi.spyOn(auth, "useAuth").mockReturnValue({ loading: false, needsSetup: false, person: henry, refresh: async () => {}, setPerson: () => {} })
})
afterEach(() => vi.restoreAllMocks())

const mount = () =>
  render(
    <MemoryRouter initialEntries={["/skills"]}>
      <Routes>
        <Route path="/skills" element={<SkillsPage />} />
      </Routes>
    </MemoryRouter>,
  )

test("lists skills with owner, area, usage and the script badge", async () => {
  const user = userEvent.setup()
  vi.spyOn(api, "skills").mockResolvedValue([skill(), skill({ id: 2, name: "E-mail do mês", description: "Monta o e-mail", has_script: true, users_30d: 1, area: "Comercial", area_id: 2 })])
  mount()
  expect(await screen.findByText("PDF em tabela")).toBeInTheDocument()
  expect(screen.getByRole("link", { name: /E-mail do mês/ })).toHaveAttribute("href", "/skills/2")
  expect(screen.getAllByText("tem script")).toHaveLength(1)
  expect(screen.getByText("Ana · Operações · usada por 12 pessoas em 30 dias")).toBeInTheDocument()
  expect(screen.getByText(/usada por 1 pessoa em 30 dias/)).toBeInTheDocument()
  await user.type(screen.getByRole("searchbox", { name: "Buscar skills" }), "planilha")
  expect(screen.queryByText("E-mail do mês")).not.toBeInTheDocument()
})

test("empty state tells how to store the first skill", async () => {
  vi.spyOn(api, "skills").mockResolvedValue([])
  mount()
  expect(await screen.findByText(/Guarde a primeira pelo seu Claude: peça "guarda essa skill no Ziv"\./)).toBeInTheDocument()
})
