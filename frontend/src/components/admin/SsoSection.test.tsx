import { render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { MemoryRouter } from "react-router-dom"
import { afterEach, expect, test, vi } from "vitest"
import { api, ApiError } from "@/lib/api"
import { SsoSection } from "./SsoSection"

vi.mock("sonner", () => ({ toast: { success: vi.fn() } }))
afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

const renderAt = (path = "/admin") => render(<MemoryRouter initialEntries={[path]}><SsoSection /></MemoryRouter>)

test("without keys on the server it says so", async () => {
  vi.spyOn(api, "ssoSettings").mockResolvedValue({ providers: [], domains: [] })
  renderAt()
  expect(await screen.findByText("Login com Microsoft/Google ainda não configurado no servidor.")).toBeInTheDocument()
})

test("linking a domain sends the manager to Microsoft, and the result comes back as a sentence", async () => {
  const user = userEvent.setup()
  const assign = vi.fn()
  vi.stubGlobal("location", { ...window.location, assign })
  vi.spyOn(api, "ssoSettings").mockResolvedValue({ providers: ["google", "microsoft"], domains: [] })
  const link = vi.spyOn(api, "linkSSO").mockResolvedValue({ url: "https://login.microsoftonline.com/x" })
  renderAt("/admin?sso=ligado")
  expect(await screen.findByRole("status")).toHaveTextContent("o domínio foi ligado")
  await user.type(screen.getByLabelText("Domínio da empresa"), " atelier.com.br ")
  await user.click(screen.getByRole("button", { name: "Ligar com Microsoft" }))
  expect(link).toHaveBeenCalledWith("atelier.com.br", "microsoft")
  expect(assign).toHaveBeenCalledWith("https://login.microsoftonline.com/x")
})

test("a linked domain can be required and unlinked", async () => {
  const user = userEvent.setup()
  vi.spyOn(window, "confirm").mockReturnValue(true)
  vi.spyOn(api, "ssoSettings").mockResolvedValue({ providers: ["microsoft"], domains: [{ domain: "atelier.com", provider: "microsoft", required: false, linked_at: "2026-11-29T10:00:00Z" }] })
  const required = vi.spyOn(api, "setSSORequired").mockResolvedValue(undefined)
  const unlink = vi.spyOn(api, "unlinkSSO").mockResolvedValue(undefined)
  renderAt()
  await user.click(await screen.findByRole("checkbox", { name: "Exigir Microsoft" }))
  expect(required).toHaveBeenCalledWith("atelier.com", true)
  expect(screen.getByRole("checkbox", { name: "Exigir Microsoft" })).toBeChecked()
  await user.click(screen.getByRole("button", { name: "Desligar @atelier.com" }))
  expect(unlink).toHaveBeenCalledWith("atelier.com")
  expect(screen.queryByText("@atelier.com")).not.toBeInTheDocument()
})

test("hidden for who cannot manage people", async () => {
  const settings = vi.spyOn(api, "ssoSettings").mockRejectedValue(new ApiError(403, "Sem permissão."))
  const { container } = renderAt()
  await vi.waitFor(() => expect(settings).toHaveBeenCalled())
  await vi.waitFor(() => expect(container).toBeEmptyDOMElement())
})
