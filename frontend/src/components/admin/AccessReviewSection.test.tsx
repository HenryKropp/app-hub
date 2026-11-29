import { render, screen, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { afterEach, expect, test, vi } from "vitest"
import { api, ApiError, type AccessReview } from "@/lib/api"
import { AccessReviewBanner, AccessReviewSection } from "./AccessReviewSection"

vi.mock("sonner", () => ({ toast: { success: vi.fn() } }))
afterEach(() => vi.restoreAllMocks())

const due: AccessReview = { due: true, due_at: "2026-11-01T00:00:00Z", last_finished_at: null, open: null }
const open: AccessReview = {
  ...due,
  open: {
    id: 5, started_at: "2026-11-29T10:00:00Z",
    people: [
      { id: 1, name: "Henry", email: "henry@exemplo.com", role_name: "Administrador", login: "senha", last_login_at: "2026-11-29T10:00:00Z", decision: null },
      { id: 3, name: "Bia", email: "bia@exemplo.com", role_name: "Usuário", login: "microsoft", last_login_at: null, decision: null },
    ],
  },
}

test("the banner shows when the review is due", async () => {
  vi.spyOn(api, "accessReview").mockResolvedValue(due)
  render(<AccessReviewBanner />)
  expect(await screen.findByRole("alert")).toHaveTextContent("Está na hora da revisão de acessos.")
})

test("no banner and no section for who cannot manage people", async () => {
  const get = vi.spyOn(api, "accessReview").mockRejectedValue(new ApiError(403, "Sem permissão."))
  const { container } = render(<><AccessReviewBanner /><AccessReviewSection /></>)
  await vi.waitFor(() => expect(get).toHaveBeenCalledTimes(2))
  await vi.waitFor(() => expect(container).toBeEmptyDOMElement())
})

test("start, decide each person, then finish", async () => {
  const user = userEvent.setup()
  vi.spyOn(window, "confirm").mockReturnValue(true)
  const get = vi.spyOn(api, "accessReview").mockResolvedValueOnce(due).mockResolvedValueOnce(open)
  const start = vi.spyOn(api, "startAccessReview").mockResolvedValue({ id: 5, started_at: "2026-11-29T10:00:00Z" })
  const decide = vi.spyOn(api, "decideAccessReview").mockResolvedValue({ id: 3, decision: "remove" })
  const finish = vi.spyOn(api, "finishAccessReview")
    .mockRejectedValueOnce(new ApiError(400, "Falta decidir sobre 1 pessoa."))
    .mockResolvedValueOnce({ id: 5, finished: true })
  render(<AccessReviewSection />)
  await user.click(await screen.findByRole("button", { name: "Começar revisão" }))
  expect(start).toHaveBeenCalled()
  const bia = within(await screen.findByRole("group", { name: "Decisão sobre Bia" }))
  expect(screen.getByText("Microsoft")).toBeInTheDocument()
  expect(screen.getByText("Nunca entrou")).toBeInTheDocument()
  await user.click(bia.getByRole("button", { name: "Remover" }))
  expect(decide).toHaveBeenCalledWith(5, 3, "remove")
  expect(bia.getByRole("button", { name: "Remover" })).toHaveAttribute("aria-pressed", "true")
  await user.click(screen.getByRole("button", { name: "Concluir revisão" }))
  expect(await screen.findByRole("alert")).toHaveTextContent("Falta decidir sobre 1 pessoa.")
  get.mockResolvedValueOnce({ due: false, due_at: "2027-02-27T00:00:00Z", last_finished_at: "2026-11-29T11:00:00Z", open: null })
  await user.click(within(screen.getByRole("group", { name: "Decisão sobre Henry" })).getByRole("button", { name: "Continua" }))
  await user.click(screen.getByRole("button", { name: "Concluir revisão" }))
  expect(finish).toHaveBeenCalledTimes(2)
  expect(await screen.findByRole("link", { name: "Baixar CSV" })).toHaveAttribute("href", "/api/access-review/5/export")
})
