import { render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { MemoryRouter } from "react-router-dom"
import { afterEach, expect, test, vi } from "vitest"
import { api, ApiError, type SitesInfo } from "@/lib/api"
import { SitesSection } from "./SitesSection"

afterEach(() => vi.restoreAllMocks())

const show = () => render(<MemoryRouter><SitesSection /></MemoryRouter>)

const info = (o: Partial<SitesInfo> = {}): SitesInfo => ({
  block: false, test_new_sites: "wait",
  forbidden: [{ host: "wetransfer.com", note: "envio de arquivos", added_at: "2026-11-01T10:00:00Z" }],
  undecided: [{ app_id: 4, app_name: "Notas", host: "novo.com", last_at: "2026-11-29T10:00:00Z", bytes_out: 10, bytes_in: 2048 }],
  ...o,
})

test("with the switch off it says the Ziv only notes", async () => {
  vi.spyOn(api, "sites").mockResolvedValue(info())
  show()
  expect(await screen.findByRole("heading", { name: "Sites" })).toBeInTheDocument()
  expect(screen.getByLabelText("Bloquear sites fora da lista")).not.toBeChecked()
  expect(screen.getByText("Hoje o Ziv só anota. Apps que não passam pelo porteiro saem direto e não são anotados.")).toBeInTheDocument()
  expect(screen.getByText("wetransfer.com")).toBeInTheDocument()
  expect(screen.getByText("Sites sem decisão em uso")).toBeInTheDocument()
  expect(screen.getByText("novo.com")).toBeInTheDocument()
  expect(screen.getByLabelText("Esperam a TI liberar")).toBeChecked()
})

test("turning the block on asks first and then saves", async () => {
  vi.spyOn(api, "sites").mockResolvedValue(info())
  const ask = vi.spyOn(window, "confirm").mockReturnValueOnce(false).mockReturnValueOnce(true)
  const save = vi.spyOn(api, "saveSitesSettings").mockResolvedValue({ block: true, test_new_sites: "wait" })
  show()
  const box = await screen.findByLabelText("Bloquear sites fora da lista")
  await userEvent.click(box)
  expect(ask).toHaveBeenCalledWith(expect.stringContaining("Os apps no servidor vão reiniciar."))
  expect(save).not.toHaveBeenCalled()
  await userEvent.click(box)
  expect(save).toHaveBeenCalledWith({ block: true, test_new_sites: "wait" })
  expect(box).toBeChecked()
})

test("new sites in a test can pass and be noted", async () => {
  vi.spyOn(api, "sites").mockResolvedValue(info())
  const save = vi.spyOn(api, "saveSitesSettings").mockResolvedValue({ block: false, test_new_sites: "pass" })
  show()
  await userEvent.click(await screen.findByLabelText(/Passam e ficam anotados/))
  expect(save).toHaveBeenCalledWith({ block: false, test_new_sites: "pass" })
})

test("an invalid forbidden site shows the error", async () => {
  vi.spyOn(api, "sites").mockResolvedValue(info())
  vi.spyOn(api, "forbidSite").mockRejectedValue(new Error("Informe o site sem https://, caminho ou porta."))
  show()
  await userEvent.type(await screen.findByLabelText("Site proibido"), "https://x.com/a")
  await userEvent.click(screen.getByRole("button", { name: "Proibir" }))
  expect(await screen.findByRole("alert")).toHaveTextContent("Informe o site sem https://")
})

test("a forbidden site is added to the list", async () => {
  vi.spyOn(api, "sites").mockResolvedValue(info())
  const forbid = vi.spyOn(api, "forbidSite").mockResolvedValue({ host: "mega.nz" })
  show()
  await userEvent.type(await screen.findByLabelText("Site proibido"), "mega.nz")
  await userEvent.type(screen.getByLabelText("Nota"), "nuvem pessoal")
  await userEvent.click(screen.getByRole("button", { name: "Proibir" }))
  expect(forbid).toHaveBeenCalledWith("mega.nz", "nuvem pessoal")
  expect(await screen.findByText("mega.nz")).toBeInTheDocument()
})

test("whoever may not manage sites does not see the section", async () => {
  vi.spyOn(api, "sites").mockRejectedValue(new ApiError(403, "Só a TI ou o administrador cuidam dos sites."))
  const { container } = show()
  await new Promise((r) => setTimeout(r, 0))
  expect(container).toBeEmptyDOMElement()
})
