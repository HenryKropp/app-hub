import { render, screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { MemoryRouter, Route, Routes } from "react-router-dom"
import { afterEach, expect, test, vi } from "vitest"
import { api, ApiError } from "@/lib/api"
import * as auth from "@/lib/auth"
import { henry } from "@/test/fixtures"
import { LoginPage } from "./LoginPage"

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

function mockAuth(needsSetup: boolean, person: typeof henry | null = null) {
  const setPerson = vi.fn()
  vi.spyOn(auth, "useAuth").mockReturnValue({ loading: false, needsSetup, person, refresh: async () => {}, setPerson })
  return setPerson
}

const renderPage = (path = "/entrar") =>
  render(
    <MemoryRouter initialEntries={[path]}>
      <LoginPage />
    </MemoryRouter>,
  )

function stubAssign() {
  const assign = vi.fn()
  vi.stubGlobal("location", { ...window.location, assign })
  return assign
}

async function signIn() {
  const user = userEvent.setup()
  await user.type(screen.getByLabelText("E-mail"), "henry@exemplo.com")
  await user.type(screen.getByLabelText("Senha"), "senha-forte-1")
  await user.click(screen.getByRole("button", { name: "Entrar" }))
}

test("first access creates the administrator", async () => {
  const user = userEvent.setup()
  const setPerson = mockAuth(true)
  const setup = vi.spyOn(api, "setup").mockResolvedValue(henry)
  renderPage()
  expect(screen.getByText("Configure o primeiro acesso")).toBeInTheDocument()
  await user.type(screen.getByLabelText("Seu nome"), "Henry")
  await user.type(screen.getByLabelText("E-mail"), "henry@exemplo.com")
  await user.type(screen.getByLabelText("Senha"), "senha-forte-1")
  expect(screen.getByText("Está no arquivo de configuração do servidor (SETUP_CODE).")).toBeInTheDocument()
  await user.type(screen.getByLabelText("Código de instalação"), "codigo-123")
  await user.click(screen.getByRole("button", { name: "Criar conta e entrar" }))
  expect(setup).toHaveBeenCalledWith({ name: "Henry", email: "henry@exemplo.com", password: "senha-forte-1", setup_code: "codigo-123" })
  expect(setPerson).toHaveBeenCalledWith(henry)
})

test("the installation code field exists only on first access", () => {
  mockAuth(false)
  renderPage()
  expect(screen.queryByLabelText("Código de instalação")).not.toBeInTheDocument()
})

test("login shows the error from the server", async () => {
  const user = userEvent.setup()
  mockAuth(false)
  vi.spyOn(api, "login").mockRejectedValue(new ApiError(401, "E-mail ou senha não conferem."))
  renderPage()
  expect(screen.queryByLabelText("Seu nome")).not.toBeInTheDocument()
  await user.type(screen.getByLabelText("E-mail"), "henry@exemplo.com")
  await user.type(screen.getByLabelText("Senha"), "errada")
  await user.click(screen.getByRole("button", { name: "Entrar" }))
  expect(await screen.findByRole("alert")).toHaveTextContent("E-mail ou senha não conferem.")
})

test("an auth status failure does not guess whether this Hub needs setup", async () => {
  const refresh = vi.fn()
  vi.spyOn(auth, "useAuth").mockReturnValue({ loading: false, needsSetup: false, statusError: "O Ziv não respondeu.", person: null, refresh, setPerson: vi.fn() })
  renderPage()
  expect(screen.getByText("Não consegui confirmar o estado do Ziv")).toBeInTheDocument()
  expect(screen.queryByLabelText("E-mail")).not.toBeInTheDocument()
  expect(screen.getByRole("link", { name: "Abrir esta página em outra aba" })).toHaveAttribute("target", "_blank")
  await userEvent.setup().click(screen.getByRole("button", { name: "Tentar novamente" }))
  expect(refresh).toHaveBeenCalled()
})

test("tenant sign-in lets a person send an access request without a password", async () => {
  const original = window.location.pathname
  try {
    window.history.replaceState({}, "", "/w/atelier/entrar")
    mockAuth(false)
    vi.spyOn(api, "workspace").mockResolvedValue({ slug: "atelier", name: "Ateliê Norte", base_path: "/w/atelier", can_manage: false, local_execution_is_sandboxed: false })
    const request = vi.spyOn(api, "requestCompanyAccess").mockResolvedValue({ message: "A solicitação foi enviada." })
    renderPage()
    await userEvent.click(await screen.findByRole("button", { name: "Solicitar acesso" }))
    await userEvent.type(screen.getByLabelText("Seu nome"), "Lia")
    await userEvent.type(screen.getByLabelText("E-mail de trabalho"), "lia@example.com")
    await userEvent.click(screen.getByRole("button", { name: "Enviar solicitação" }))
    expect(request).toHaveBeenCalledWith({ name: "Lia", email: "lia@example.com" })
    expect(await screen.findByRole("status")).toHaveTextContent("A solicitação foi enviada.")
  } finally {
    window.history.replaceState({}, "", original)
  }
})

test("goes back to the shared app after signing in", async () => {
  const assign = stubAssign()
  mockAuth(false)
  const login = vi.spyOn(api, "login").mockResolvedValue(henry)
  renderPage("/entrar?volta=%2Fapi%2Fshared%2Fauthorize%3Fapp%3Dnotas")
  await signIn()
  await waitFor(() => expect(assign).toHaveBeenCalledWith("/api/shared/authorize?app=notas"))
  expect(login).toHaveBeenCalled()
})

test("ignores a volta that is not a shared app", async () => {
  for (const volta of ["https%3A%2F%2Fevil.com", "%2Fapi%2Fshared%2Fauthorizer", "%2F%2Fevil.com%2Fapi%2Fshared%2Fauthorize"]) {
    const assign = stubAssign()
    const setPerson = mockAuth(false)
    vi.spyOn(api, "login").mockResolvedValue(henry)
    const { unmount } = renderPage("/entrar?volta=" + volta)
    await signIn()
    await waitFor(() => expect(setPerson).toHaveBeenCalledWith(henry))
    expect(assign).not.toHaveBeenCalled()
    unmount()
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  }
})

test("already signed in goes straight to the shared app", async () => {
  const assign = stubAssign()
  mockAuth(false, henry)
  renderPage("/entrar?volta=%2Fapi%2Fshared%2Fauthorize%3Fapp%3Dnotas%26teste%3D1")
  await waitFor(() => expect(assign).toHaveBeenCalledWith("/api/shared/authorize?app=notas&teste=1"))
})

test("after signing in to a company with steps left, lands on Começar", async () => {
  window.history.pushState({}, "", "/w/acme/entrar")
  try {
    mockAuth(false)
    vi.spyOn(api, "login").mockResolvedValue(henry)
    const o = { company_name: "Acme", can_manage: true, agent_available: true, computer_connected: false, has_apps: false, has_successful_run: false, has_team: false, claude_connected: false, has_artifacts: false }
    const spy = vi.spyOn(api, "onboardingAt").mockResolvedValue(o)
    render(<MemoryRouter initialEntries={["/entrar"]}><Routes><Route path="/entrar" element={<LoginPage />} /><Route path="/comecar" element={<p>Tela Começar</p>} /></Routes></MemoryRouter>)
    await signIn()
    expect(await screen.findByText("Tela Começar")).toBeInTheDocument()
    expect(spy).toHaveBeenCalledWith("/w/acme")
  } finally {
    window.history.pushState({}, "", "/")
  }
})

test("a new browser asks for the number by e-mail before entering", async () => {
  const user = userEvent.setup()
  const setPerson = mockAuth(false)
  vi.spyOn(api, "workspace").mockRejectedValue(new Error("x"))
  vi.spyOn(api, "login").mockResolvedValue({ needs_code: true, challenge: "ch-1", email_hint: "h***@exemplo.com" })
  const confirm = vi.spyOn(api, "confirmLoginCode").mockResolvedValue(henry)
  renderPage()
  await signIn()
  expect(await screen.findByRole("heading", { name: "Confira seu e-mail" })).toBeInTheDocument()
  expect(setPerson).not.toHaveBeenCalled()
  await user.type(screen.getByLabelText("Número"), "123456")
  await user.click(screen.getByRole("button", { name: "Confirmar" }))
  expect(confirm).toHaveBeenCalledWith({ challenge: "ch-1", code: "123456" }, undefined)
  await waitFor(() => expect(setPerson).toHaveBeenCalledWith(henry))
})

test("Microsoft and Google buttons show only for providers with keys, and the result comes back as a sentence", () => {
  const setPerson = vi.fn()
  vi.spyOn(auth, "useAuth").mockReturnValue({ loading: false, needsSetup: false, person: null, refresh: async () => {}, setPerson, ssoProviders: ["microsoft"] })
  vi.spyOn(api, "workspace").mockRejectedValue(new Error("x"))
  renderPage("/entrar?sso=pedido")
  expect(screen.getByRole("link", { name: "Entrar com Microsoft" })).toHaveAttribute("href", "/api/sso/microsoft/start?purpose=login")
  expect(screen.queryByRole("link", { name: "Entrar com Google" })).not.toBeInTheDocument()
  expect(screen.getByRole("status")).toHaveTextContent("Pedido enviado")
})

test("Esqueci minha senha asks this company for a link", async () => {
  const user = userEvent.setup()
  mockAuth(false)
  vi.spyOn(api, "workspace").mockRejectedValue(new Error("x"))
  const forgot = vi.spyOn(api, "forgotPassword").mockResolvedValue({ message: "Se houver uma conta com esse e-mail, enviamos um link para criar uma senha nova." })
  renderPage()
  await user.click(screen.getByRole("button", { name: "Esqueci minha senha" }))
  await user.type(screen.getByLabelText("E-mail"), "ana@exemplo.com")
  await user.click(screen.getByRole("button", { name: "Mandar link" }))
  expect(forgot).toHaveBeenCalledWith("ana@exemplo.com", "company")
})
