import { render, screen, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { afterEach, expect, test, vi } from "vitest"
import { api, type Device } from "@/lib/api"
import { DevicesSection } from "./DevicesSection"

vi.mock("sonner", () => ({ toast: { success: vi.fn() } }))
afterEach(() => vi.restoreAllMocks())

const chrome = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36"
const iphone = "Mozilla/5.0 (iPhone; CPU iPhone OS 17_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.1 Mobile/15E148 Safari/604.1"
const devices: Device[] = [
  { id: 1, ip: "10.0.0.1", user_agent: chrome, method: "password", created_at: "2026-11-20T10:00:00Z", last_used_at: "2026-11-29T10:00:00Z", current: true },
  { id: 2, ip: "10.0.0.2", user_agent: iphone, method: "microsoft", created_at: "2026-11-21T10:00:00Z", last_used_at: "2026-11-28T10:00:00Z", current: false },
]

test("lists the devices, marks this one, and signs out of another", async () => {
  const user = userEvent.setup()
  vi.spyOn(api, "mySessions").mockResolvedValue(devices)
  vi.spyOn(window, "confirm").mockReturnValue(true)
  const end = vi.spyOn(api, "endMySession").mockResolvedValue(undefined)
  render(<DevicesSection />)
  const list = await screen.findByRole("list", { name: "Aparelhos conectados" })
  expect(within(list).getByText("Chrome no Windows")).toBeInTheDocument()
  expect(within(list).getByText("Este aparelho")).toBeInTheDocument()
  expect(within(list).getByText(/Entrou com microsoft/)).toBeInTheDocument()
  expect(screen.queryByRole("button", { name: "Sair de Chrome no Windows" })).not.toBeInTheDocument()
  await user.click(screen.getByRole("button", { name: "Sair de Safari no iPhone" }))
  expect(end).toHaveBeenCalledWith(2)
  expect(screen.queryByText("Safari no iPhone")).not.toBeInTheDocument()
  expect(screen.queryByRole("button", { name: "Sair de todos os outros" })).not.toBeInTheDocument()
})

test("Sair de todos os outros keeps only this device", async () => {
  const user = userEvent.setup()
  vi.spyOn(api, "mySessions").mockResolvedValue(devices)
  vi.spyOn(window, "confirm").mockReturnValue(true)
  const endOthers = vi.spyOn(api, "endOtherSessions").mockResolvedValue(undefined)
  render(<DevicesSection />)
  await user.click(await screen.findByRole("button", { name: "Sair de todos os outros" }))
  expect(endOthers).toHaveBeenCalled()
  expect(screen.queryByText("Safari no iPhone")).not.toBeInTheDocument()
  expect(screen.getByText("Chrome no Windows")).toBeInTheDocument()
})
