import { act, cleanup, render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { MemoryRouter, Route, Routes } from "react-router-dom"
import { afterEach, expect, test, vi } from "vitest"
import { api, type Person } from "@/lib/api"
import * as auth from "@/lib/auth"
import { activeRun, bia, henry } from "@/test/fixtures"
import { __setDeferredForTest } from "@/lib/install"
import { Layout } from "./Layout"

afterEach(() => vi.restoreAllMocks())

const mount = (person: Person, at = "/") => {
  vi.spyOn(auth, "useAuth").mockReturnValue({ loading: false, needsSetup: false, person, refresh: async () => {}, setPerson: () => {} })
  render(
    <MemoryRouter initialEntries={[at]}>
      <Routes>
        <Route element={<Layout />}>
          <Route index element={<p>início</p>} />
          <Route path="apps/:id" element={<p>ficha</p>} />
        </Route>
      </Routes>
    </MemoryRouter>,
  )
}

test("Minhas execuções is in the sidebar for everyone and counts open apps", async () => {
  vi.spyOn(api, "activeRuns").mockResolvedValue([activeRun({ id: 1, status: "running" }), activeRun({ id: 2, status: "waiting" }), activeRun({ id: 3, status: "done" })])
  mount(bia)
  expect(screen.getByRole("link", { name: /Minhas execuções/ })).toHaveAttribute("href", "/execucoes")
  expect(await screen.findByLabelText("2 abertos agora")).toHaveTextContent("2")
})

test("no counter when nothing is open", async () => {
  const active = vi.spyOn(api, "activeRuns").mockResolvedValue([activeRun({ status: "done" })])
  mount(henry)
  await vi.waitFor(() => expect(active).toHaveBeenCalled())
  expect(screen.queryByLabelText(/abertos? agora/)).not.toBeInTheDocument()
})

test("Configurações sits at the foot of the sidebar; Meu computador moved into it", async () => {
  vi.spyOn(api, "activeRuns").mockResolvedValue([])
  mount(bia)
  expect(screen.getByRole("link", { name: "Configurações" })).toHaveAttribute("href", "/configuracoes")
  expect(screen.queryByRole("link", { name: "Meu computador" })).not.toBeInTheDocument()
  expect(screen.queryByRole("link", { name: "Registrar apps" })).not.toBeInTheDocument()
  expect(screen.queryByRole("radiogroup", { name: "Tema" })).not.toBeInTheDocument()
})

test("No Em breve items in the menu; a skip link leads to the content", async () => {
  vi.spyOn(api, "activeRuns").mockResolvedValue([])
  mount(bia)
  expect(screen.queryByText("Em breve")).not.toBeInTheDocument()
  expect(screen.getByRole("link", { name: "Pular para o conteúdo" })).toHaveAttribute("href", "#conteudo")
})

test("shows Equipe only to who takes care of the team", async () => {
  vi.spyOn(api, "activeRuns").mockResolvedValue([])
  mount(bia)
  expect(screen.queryByRole("link", { name: /Equipe/ })).toBeNull()
  cleanup()
  mount(henry)
  expect(screen.getAllByRole("link", { name: /Equipe/ }).length).toBeGreaterThan(0)
})

test("shows Servidor only to who can manage the server", async () => {
  vi.spyOn(api, "activeRuns").mockResolvedValue([])
  mount(bia)
  expect(screen.queryByRole("link", { name: /Servidor/ })).toBeNull()
  cleanup()
  mount(henry)
  expect(screen.getAllByRole("link", { name: /Servidor/ })[0]).toHaveAttribute("href", "/servidor")
})

test("shows Artifacts in the sidebar", async () => {
  vi.spyOn(api, "activeRuns").mockResolvedValue([])
  mount(bia)
  expect(screen.getByRole("link", { name: /Artifacts/ })).toHaveAttribute("href", "/artifacts")
})

test("sidebar has Home and Apps, no Catálogo; Apps stays on inside an app", async () => {
  vi.spyOn(api, "activeRuns").mockResolvedValue([])
  mount(bia, "/apps/12")
  expect(screen.getByRole("link", { name: "Home" })).toHaveAttribute("href", "/")
  expect(screen.getByRole("link", { name: "Apps" })).toHaveAttribute("href", "/apps")
  expect(screen.queryByRole("link", { name: "Catálogo" })).toBeNull()
  expect(screen.getByRole("link", { name: "Apps" })).toHaveAttribute("aria-current", "page")
  expect(screen.getByRole("link", { name: "Home" })).not.toHaveAttribute("aria-current")
})

test("Aprovações shows with a count when something waits for me", async () => {
  vi.spyOn(api, "activeRuns").mockResolvedValue([])
  vi.spyOn(api, "approvalsCount").mockResolvedValue({ count: 3 })
  mount(bia)
  expect(await screen.findByLabelText("3 esperando você")).toHaveTextContent("3")
  expect(screen.getByRole("link", { name: /Aprovações/ })).toHaveAttribute("href", "/aprovacoes")
})

test("Aprovações stays hidden for someone who never approves and has nothing waiting", async () => {
  vi.spyOn(api, "activeRuns").mockResolvedValue([])
  const count = vi.spyOn(api, "approvalsCount").mockResolvedValue({ count: 0 })
  mount(bia)
  await vi.waitFor(() => expect(count).toHaveBeenCalled())
  expect(screen.queryByRole("link", { name: /Aprovações/ })).not.toBeInTheDocument()
})

test("an admin always sees Aprovações", async () => {
  vi.spyOn(api, "activeRuns").mockResolvedValue([])
  vi.spyOn(api, "approvalsCount").mockResolvedValue({ count: 0 })
  mount(henry)
  expect(screen.getByRole("link", { name: /Aprovações/ })).toBeInTheDocument()
})

test("Instalar o Ziv shows up only when the browser can install it, and opens its box", async () => {
  vi.spyOn(api, "activeRuns").mockResolvedValue([])
  mount(bia)
  expect(screen.queryByRole("button", { name: "Instalar o Ziv" })).not.toBeInTheDocument()
  const prompt = vi.fn().mockResolvedValue(undefined)
  act(() => __setDeferredForTest(Object.assign(new Event("beforeinstallprompt"), { prompt, userChoice: Promise.resolve({ outcome: "accepted" as const }) })))
  await userEvent.click(screen.getByRole("button", { name: "Instalar o Ziv" }))
  expect(prompt).toHaveBeenCalledOnce()
  expect(screen.queryByRole("button", { name: "Instalar o Ziv" })).not.toBeInTheDocument()
})

test("on iPhone, Instalar o Ziv explains Adicionar à Tela de Início", async () => {
  vi.spyOn(api, "activeRuns").mockResolvedValue([])
  vi.spyOn(navigator, "userAgent", "get").mockReturnValue("Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) Safari/604.1")
  mount(bia)
  await userEvent.click(screen.getByRole("button", { name: "Instalar o Ziv" }))
  const dialog = await screen.findByRole("dialog", { name: "Instalar o Ziv no iPhone" })
  expect(dialog).toHaveTextContent("Adicionar à Tela de Início")
  expect(dialog).toHaveTextContent("No Safari")
})

test("on iPhone with Chrome, the steps point to Chrome's share button", async () => {
  vi.spyOn(api, "activeRuns").mockResolvedValue([])
  vi.spyOn(navigator, "userAgent", "get").mockReturnValue("Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 CriOS/131.0 Mobile/15E148 Safari/604.1")
  mount(bia)
  await userEvent.click(screen.getByRole("button", { name: "Instalar o Ziv" }))
  const dialog = await screen.findByRole("dialog", { name: "Instalar o Ziv no iPhone" })
  expect(dialog).toHaveTextContent("No Chrome")
  expect(dialog).toHaveTextContent("barra de endereço")
  expect(dialog).not.toHaveTextContent("Safari")
})
