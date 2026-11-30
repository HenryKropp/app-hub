import { render, screen } from "@testing-library/react"
import { MemoryRouter, Route, Routes } from "react-router-dom"
import { afterEach, expect, test, vi } from "vitest"
import { api, type SkillRun } from "@/lib/api"
import { SkillRunPage } from "./SkillRunPage"

afterEach(() => vi.restoreAllMocks())

const base: SkillRun = {
  id: 41, skill_id: 5, version: 1, status: "done", folder: "C:\\Relatorios", mode: "window", extra: "só ativos",
  created_at: "2026-11-30T13:00:00Z", skill_name: "PDF em tabela", person_name: "Renan", computer_name: "PC do Renan",
  request: "Faça o relatório", final_text: "Pronto <b>negrito</b> e **x**", text_unreadable: false, error_message: "",
  started_at: "2026-11-30T13:00:05Z", finished_at: "2026-11-30T13:03:00Z", files: [],
}

const mount = () =>
  render(
    <MemoryRouter initialEntries={["/skills/execucoes/41"]}>
      <Routes>
        <Route path="/skills/execucoes/:id" element={<SkillRunPage />} />
      </Routes>
    </MemoryRouter>,
  )

test("renders the final text as plain text and shows the three file states", async () => {
  vi.spyOn(api, "skillRun").mockResolvedValue({
    ...base,
    files: [
      { id: 1, path: "saida/a.xlsx", size: 2048, change: "new", kept_on_pc: false, deleted_at: null },
      { id: 2, path: "grande.zip", size: 9e9, change: "new", kept_on_pc: true, deleted_at: null },
      { id: 3, path: "velho.csv", size: 10, change: "new", kept_on_pc: false, deleted_at: "2026-11-25T10:00:00Z" },
    ],
  })
  const { container } = mount()
  expect(await screen.findByText("Concluída")).toBeInTheDocument()
  expect(screen.getByText("Pronto <b>negrito</b> e **x**")).toBeInTheDocument()
  expect(container.querySelector("b")).toBeNull()
  expect(screen.getByText("Faça o relatório")).toBeInTheDocument()
  expect(screen.getByRole("link", { name: /saida\/a\.xlsx/ })).toHaveAttribute("href", "/api/skill-runs/41/files/1")
  expect(screen.getByText("ficou no PC de Renan")).toBeInTheDocument()
  expect(screen.getByText(/apagado em 25\/11/)).toBeInTheDocument()
})

test("falls back to extra for the request and explains unreadable text", async () => {
  vi.spyOn(api, "skillRun").mockResolvedValue({ ...base, request: "", final_text: "", text_unreadable: true })
  mount()
  expect(await screen.findByText("só ativos")).toBeInTheDocument()
  expect(screen.getByText("Não consegui ler a conversa do Claude.")).toBeInTheDocument()
})

test("polls while waiting for the Agente", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true })
  const get = vi.spyOn(api, "skillRun").mockResolvedValue({ ...base, status: "waiting", final_text: "", started_at: null, finished_at: null })
  mount()
  expect(await screen.findByText("Esperando o Agente")).toBeInTheDocument()
  await vi.advanceTimersByTimeAsync(3100)
  expect(get.mock.calls.length).toBeGreaterThan(1)
  vi.useRealTimers()
})

test("a failed poll keeps the run on screen and keeps trying (I6)", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true })
  const running = { ...base, status: "running" as const, final_text: "", finished_at: null }
  const get = vi.spyOn(api, "skillRun")
    .mockResolvedValueOnce(running)
    .mockRejectedValueOnce(new Error("Falha de rede"))
    .mockResolvedValue(running)
  mount()
  expect(await screen.findByText("Rodando no Claude")).toBeInTheDocument()
  await vi.advanceTimersByTimeAsync(3100)
  expect(await screen.findByText("Sem conexão com o Ziv. Tentando de novo…")).toBeInTheDocument()
  expect(screen.getByText("Rodando no Claude")).toBeInTheDocument()
  expect(screen.queryByText("Falha de rede")).toBeNull()
  await vi.advanceTimersByTimeAsync(3100)
  expect(get.mock.calls.length).toBeGreaterThanOrEqual(3)
  await vi.waitFor(() => expect(screen.queryByText("Sem conexão com o Ziv. Tentando de novo…")).toBeNull())
  vi.useRealTimers()
})

test("the first load failing still shows the error with retry", async () => {
  vi.spyOn(api, "skillRun").mockRejectedValue(new Error("Execução não encontrada."))
  mount()
  expect(await screen.findByText("Execução não encontrada.")).toBeInTheDocument()
})

test("counts the files left on the PC beyond the list (I3)", async () => {
  vi.spyOn(api, "skillRun").mockResolvedValue({
    ...base,
    kept_on_pc_more: 1234,
    files: [{ id: 2, path: "grande.zip", size: 9e9, change: "new", kept_on_pc: true, deleted_at: null }],
  })
  mount()
  expect(await screen.findByText("e mais 1.234 arquivos ficaram no PC de Renan")).toBeInTheDocument()
})
