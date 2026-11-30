import { render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { MemoryRouter, Route, Routes } from "react-router-dom"
import { afterEach, expect, test, vi } from "vitest"
import { ApiError, api, type SkillRun } from "@/lib/api"
import { SkillRunDialog } from "./SkillRunDialog"

afterEach(() => vi.restoreAllMocks())

const created = { id: 41, skill_id: 5, status: "waiting" } as SkillRun

const mount = (onClose = vi.fn()) => {
  render(
    <MemoryRouter initialEntries={["/skills/5"]}>
      <Routes>
        <Route path="/skills/5" element={<SkillRunDialog skill={{ id: 5, name: "PDF em tabela" }} computerName="PC do Renan" open onClose={onClose} />} />
        <Route path="/skills/execucoes/:id" element={<p>página da execução</p>} />
      </Routes>
    </MemoryRouter>,
  )
  return onClose
}

test("posts folder and extra, closes and opens the run page on 201", async () => {
  const user = userEvent.setup()
  vi.spyOn(api, "skillRunFolder").mockResolvedValue({ folder: "C:\\Relatorios" })
  const start = vi.spyOn(api, "startSkillRun").mockResolvedValue(created)
  const onClose = mount()
  expect(await screen.findByText('Rodar "PDF em tabela" no meu Claude')).toBeInTheDocument()
  expect(screen.getByText("PC do Renan")).toBeInTheDocument()
  expect(await screen.findByText("C:\\Relatorios")).toBeInTheDocument()
  expect(screen.getByText("O Claude Code abre numa janela no seu computador. Você vê e aprova cada passo.")).toBeInTheDocument()
  await user.type(screen.getByLabelText("Algo a mais para o Claude (opcional)"), "só clientes ativos")
  await user.click(screen.getByRole("button", { name: "Rodar" }))
  await vi.waitFor(() => expect(start).toHaveBeenCalledWith(5, { folder: "C:\\Relatorios", extra: "só clientes ativos" }))
  expect(onClose).toHaveBeenCalled()
  expect(await screen.findByText("página da execução")).toBeInTheDocument()
})

test("shows the server message as is, for example folder_busy", async () => {
  const user = userEvent.setup()
  vi.spyOn(api, "skillRunFolder").mockResolvedValue({ folder: "C:\\Relatorios" })
  vi.spyOn(api, "startSkillRun").mockRejectedValue(new ApiError(409, "Já tem uma execução nessa pasta.", { code: "folder_busy" }))
  const onClose = mount()
  await screen.findByText("C:\\Relatorios")
  await user.click(screen.getByRole("button", { name: "Rodar" }))
  expect(await screen.findByRole("alert")).toHaveTextContent("Já tem uma execução nessa pasta.")
  expect(onClose).not.toHaveBeenCalled()
})

test("with no remembered folder the button asks to choose one and Rodar waits", async () => {
  const user = userEvent.setup()
  vi.spyOn(api, "skillRunFolder").mockResolvedValue({ folder: "" })
  vi.spyOn(api, "chooseFolder").mockResolvedValue({ folder: "D:\\Nova", canceled: false })
  mount()
  const choose = await screen.findByRole("button", { name: "Escolher pasta" })
  expect(screen.getByRole("button", { name: "Rodar" })).toBeDisabled()
  await user.click(choose)
  expect(await screen.findByText("D:\\Nova")).toBeInTheDocument()
  expect(screen.getByRole("button", { name: "Trocar" })).toBeInTheDocument()
})

test("tells who will see the conversation and the new files (I4)", async () => {
  vi.spyOn(api, "skillRunFolder").mockResolvedValue({ folder: "C:\\Relatorios" })
  mount()
  expect(
    await screen.findByText(
      "O que você escrever nesta conversa, a resposta final do Claude e os arquivos novos desta pasta vão para o Ziv. Você, quem cuida da skill e o líder da área podem ver. A execução termina quando você fechar a janela.",
    ),
  ).toBeInTheDocument()
})
