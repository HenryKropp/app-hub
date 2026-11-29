import { render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { afterEach, expect, test, vi } from "vitest"
import { api, type Person } from "@/lib/api"
import * as auth from "@/lib/auth"
import { henry } from "@/test/fixtures"
import { PasswordSection } from "./PasswordSection"

vi.mock("sonner", () => ({ toast: { success: vi.fn() } }))
afterEach(() => vi.restoreAllMocks())

const as = (person: Person) => vi.spyOn(auth, "useAuth").mockReturnValue({ loading: false, needsSetup: false, person, refresh: async () => {}, setPerson: () => {} })

test("who has a password changes it with the current one", async () => {
  const user = userEvent.setup()
  as({ ...henry, has_password: true })
  const change = vi.spyOn(api, "changePassword").mockResolvedValue(undefined)
  render(<PasswordSection />)
  await user.type(screen.getByLabelText("Senha atual"), "velha-senha-1")
  await user.type(screen.getByLabelText("Senha nova"), "nova-senha-12")
  await user.type(screen.getByLabelText("Repita a senha nova"), "nova-senha-12")
  await user.click(screen.getByRole("button", { name: "Trocar senha" }))
  expect(change).toHaveBeenCalledWith({ current: "velha-senha-1", password: "nova-senha-12" })
})

test("who only enters with Microsoft or Google gets Criar senha, which sends a link", async () => {
  const user = userEvent.setup()
  as({ ...henry, has_password: false })
  const forgot = vi.spyOn(api, "forgotPassword").mockResolvedValue({ message: "ok" })
  render(<PasswordSection />)
  expect(screen.queryByLabelText("Senha atual")).not.toBeInTheDocument()
  await user.click(screen.getByRole("button", { name: "Criar senha" }))
  expect(forgot).toHaveBeenCalledWith("henry@exemplo.com", "company")
  expect(await screen.findByRole("status")).toHaveTextContent("Mandamos um link para henry@exemplo.com")
})
