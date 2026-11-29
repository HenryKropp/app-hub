import { render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { afterEach, expect, test, vi } from "vitest"
import { api, ApiError } from "@/lib/api"
import { henry } from "@/test/fixtures"
import { ForgotPasswordForm, LoginCodeForm } from "./LoginSteps"

afterEach(() => vi.restoreAllMocks())

const step = { needs_code: true as const, challenge: "ch-1", email_hint: "h***@exemplo.com" }

test("the number goes to the company that asked for it", async () => {
  const user = userEvent.setup()
  const confirm = vi.spyOn(api, "confirmLoginCode").mockResolvedValue(henry)
  const done = vi.fn()
  render(<LoginCodeForm step={step} basePath="/w/filial" onDone={done} onBack={() => {}} />)
  expect(screen.getByText("h***@exemplo.com")).toBeInTheDocument()
  await user.type(screen.getByLabelText("Número"), "123 456")
  await user.click(screen.getByRole("button", { name: "Confirmar" }))
  expect(confirm).toHaveBeenCalledWith({ challenge: "ch-1", code: "123456" }, "/w/filial")
  expect(done).toHaveBeenCalledWith(henry)
})

test("a wrong number says so, and Reenviar asks for a new one", async () => {
  const user = userEvent.setup()
  vi.spyOn(api, "confirmLoginCode").mockRejectedValue(new ApiError(401, "Código errado ou vencido. Confira o e-mail ou peça outro."))
  const resend = vi.spyOn(api, "resendLoginCode").mockResolvedValue(undefined)
  render(<LoginCodeForm step={step} onDone={() => {}} onBack={() => {}} />)
  await user.type(screen.getByLabelText("Número"), "000000")
  await user.click(screen.getByRole("button", { name: "Confirmar" }))
  expect(await screen.findByRole("alert")).toHaveTextContent("Código errado ou vencido")
  await user.click(screen.getByRole("button", { name: "Reenviar número" }))
  expect(resend).toHaveBeenCalledWith("ch-1", undefined)
  expect(await screen.findByRole("status")).toHaveTextContent("Mandamos um número novo")
})

test("forgot password always gives the same answer, and says when e-mail is off", async () => {
  const user = userEvent.setup()
  const forgot = vi.spyOn(api, "forgotPassword")
    .mockResolvedValueOnce({ message: "Se houver uma conta com esse e-mail, enviamos um link para criar uma senha nova." })
    .mockRejectedValueOnce(new ApiError(503, "O envio de e-mail não está ligado. Peça ao administrador da sua empresa."))
  render(<ForgotPasswordForm scope="entry" initialEmail="ana@exemplo.com" onBack={() => {}} />)
  await user.click(screen.getByRole("button", { name: "Mandar link" }))
  expect(forgot).toHaveBeenCalledWith("ana@exemplo.com", "entry")
  expect(await screen.findByRole("status")).toHaveTextContent("Se houver uma conta")
  await user.click(screen.getByRole("button", { name: "Mandar link" }))
  expect(await screen.findByRole("alert")).toHaveTextContent("Peça ao administrador")
})
