import { render, screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { MemoryRouter, Route, Routes } from "react-router-dom"
import { afterEach, expect, test, vi } from "vitest"
import { api, ApiError } from "@/lib/api"
import * as auth from "@/lib/auth"
import { henry } from "@/test/fixtures"
import { ResetPasswordPage } from "./ResetPasswordPage"

const original = window.location.pathname
afterEach(() => {
  vi.restoreAllMocks()
  window.history.replaceState({}, "", original)
})

function renderPage() {
  const setPerson = vi.fn()
  vi.spyOn(auth, "useAuth").mockReturnValue({ loading: false, needsSetup: false, person: null, refresh: async () => {}, setPerson })
  render(
    <MemoryRouter initialEntries={["/redefinir-senha"]}>
      <Routes>
        <Route path="/redefinir-senha" element={<ResetPasswordPage />} />
        <Route path="/" element={<p>Início</p>} />
      </Routes>
    </MemoryRouter>,
  )
  return setPerson
}

test("the link sets a new password, signs in and takes the token out of the address", async () => {
  const user = userEvent.setup()
  window.history.replaceState({}, "", "/w/atelier/redefinir-senha#token=tok-1")
  const reset = vi.spyOn(api, "resetPassword").mockResolvedValue(henry)
  const setPerson = renderPage()
  expect(window.location.hash).toBe("")
  await user.type(screen.getByLabelText("Senha nova"), "senha-nova-123")
  await user.type(screen.getByLabelText("Repita a senha nova"), "senha-nova-123")
  await user.click(screen.getByRole("button", { name: "Salvar e entrar" }))
  expect(reset).toHaveBeenCalledWith({ token: "tok-1", password: "senha-nova-123" })
  await waitFor(() => expect(setPerson).toHaveBeenCalledWith(henry))
  expect(await screen.findByText("Início")).toBeInTheDocument()
})

test("different passwords and a used link are explained", async () => {
  const user = userEvent.setup()
  window.history.replaceState({}, "", "/redefinir-senha#token=tok-2")
  vi.spyOn(api, "resetPassword").mockRejectedValue(new ApiError(400, "Este link não vale mais. Peça outro em Esqueci minha senha."))
  renderPage()
  await user.type(screen.getByLabelText("Senha nova"), "senha-nova-123")
  await user.type(screen.getByLabelText("Repita a senha nova"), "outra-senha-12")
  await user.click(screen.getByRole("button", { name: "Salvar e entrar" }))
  expect(screen.getByRole("alert")).toHaveTextContent("As duas senhas não são iguais.")
  await user.clear(screen.getByLabelText("Repita a senha nova"))
  await user.type(screen.getByLabelText("Repita a senha nova"), "senha-nova-123")
  await user.click(screen.getByRole("button", { name: "Salvar e entrar" }))
  expect(await screen.findByRole("alert")).toHaveTextContent("Este link não vale mais")
})

test("without a token the page says the link is incomplete", () => {
  window.history.replaceState({}, "", "/redefinir-senha")
  renderPage()
  expect(screen.getByRole("heading", { name: "Link incompleto" })).toBeInTheDocument()
})
