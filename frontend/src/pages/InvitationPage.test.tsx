import { render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { MemoryRouter } from "react-router-dom"
import { afterEach, expect, test, vi } from "vitest"
import { api } from "@/lib/api"
import { InvitationPage } from "./InvitationPage"

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

test("invitation token stays in the fragment and acceptance sends only name and password", async () => {
  const original = window.location.pathname
  try {
    window.history.replaceState({}, "", "/w/atelier/convite#token=frag-chave")
    const preview = vi.spyOn(api, "previewInvitation").mockResolvedValue({ email: "bia@example.com", company_name: "Ateliê Norte" })
    const accept = vi.spyOn(api, "acceptInvitation").mockResolvedValue({ url: "/w/atelier" })
    const assign = vi.fn()
    vi.stubGlobal("location", { ...window.location, assign })
    render(<MemoryRouter><InvitationPage /></MemoryRouter>)
    expect(await screen.findByText("bia@example.com")).toBeInTheDocument()
    expect(preview).toHaveBeenCalledWith("frag-chave")
    await userEvent.type(screen.getByLabelText("Seu nome"), "Bia")
    await userEvent.type(screen.getByLabelText("Crie uma senha"), "senha-forte-123")
    await userEvent.click(screen.getByRole("button", { name: "Aceitar convite" }))
    expect(accept).toHaveBeenCalledWith({ token: "frag-chave", name: "Bia", password: "senha-forte-123" })
    expect(assign).toHaveBeenCalledWith("/w/atelier")
  } finally {
    window.history.replaceState({}, "", original)
  }
})

test("an invitation to a domain that requires Microsoft shows only Aceitar com Microsoft", async () => {
  const original = window.location.pathname
  try {
    window.history.replaceState({}, "", "/w/atelier/convite#token=frag-chave")
    vi.spyOn(api, "previewInvitation").mockResolvedValue({ email: "bia@atelier.com", company_name: "Ateliê", sso_provider: "microsoft", sso_required: true })
    render(<MemoryRouter><InvitationPage /></MemoryRouter>)
    const link = await screen.findByRole("link", { name: "Aceitar com Microsoft" })
    expect(link).toHaveAttribute("href", "/w/atelier/api/sso/microsoft/start?purpose=invite&convite=frag-chave")
    expect(screen.queryByLabelText("Crie uma senha")).not.toBeInTheDocument()
  } finally {
    window.history.replaceState({}, "", original)
  }
})

test("an invitation to a linked domain offers Microsoft and also the password", async () => {
  const original = window.location.pathname
  try {
    window.history.replaceState({}, "", "/w/atelier/convite#token=frag-chave")
    vi.spyOn(api, "previewInvitation").mockResolvedValue({ email: "bia@atelier.com", company_name: "Ateliê", sso_provider: "microsoft", sso_required: false })
    render(<MemoryRouter><InvitationPage /></MemoryRouter>)
    expect(await screen.findByRole("link", { name: "Aceitar com Microsoft" })).toBeInTheDocument()
    expect(screen.getByLabelText("Crie uma senha")).toBeInTheDocument()
  } finally {
    window.history.replaceState({}, "", original)
  }
})
