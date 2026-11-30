import { render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { MemoryRouter, Route, Routes } from "react-router-dom"
import { afterEach, beforeEach, expect, test, vi } from "vitest"
import { api, type SkillDetail } from "@/lib/api"
import * as auth from "@/lib/auth"
import { ana, henry } from "@/test/fixtures"
import { NewSkillPage } from "./NewSkillPage"

beforeEach(() => {
  vi.spyOn(auth, "useAuth").mockReturnValue({ loading: false, needsSetup: false, person: henry, refresh: async () => {}, setPerson: () => {} })
  vi.spyOn(api, "areas").mockResolvedValue([{ id: 1, name: "Operações", app_count: 0, leaders: [], members: [] }])
})
afterEach(() => vi.restoreAllMocks())

test("a SKILL.md is sent as files", async () => {
  const user = userEvent.setup()
  const create = vi.spyOn(api, "createSkill").mockResolvedValue({ id: 9 } as SkillDetail)
  render(
    <MemoryRouter initialEntries={["/skills/nova"]}>
      <Routes>
        <Route path="/skills/nova" element={<NewSkillPage />} />
        <Route path="/skills/:id" element={<p>página da skill</p>} />
      </Routes>
    </MemoryRouter>,
  )
  await screen.findByRole("option", { name: "Operações" })
  const md = "---\nname: PDF\n---\nPasso"
  await user.upload(screen.getByLabelText("Pasta (.zip) ou SKILL.md"), new File([md], "SKILL.md", { type: "text/markdown" }))
  await user.click(screen.getByRole("button", { name: "Guardar skill" }))
  expect(await screen.findByText("página da skill")).toBeInTheDocument()
  expect(create).toHaveBeenCalledWith({ area_id: 1, tags: [], files: [{ path: "SKILL.md", content: md }] })
})

test("only the person's own areas are offered", async () => {
  vi.spyOn(auth, "useAuth").mockReturnValue({ loading: false, needsSetup: false, person: ana, refresh: async () => {}, setPerson: () => {} })
  vi.spyOn(api, "areas").mockResolvedValue([
    { id: 1, name: "Operações", app_count: 0, leaders: [], members: [] },
    { id: 2, name: "Gestão", app_count: 0, leaders: [], members: [] },
  ])
  render(<MemoryRouter><NewSkillPage /></MemoryRouter>)
  await screen.findByRole("option", { name: "Operações" })
  expect(screen.queryByRole("option", { name: "Gestão" })).not.toBeInTheDocument()
})
