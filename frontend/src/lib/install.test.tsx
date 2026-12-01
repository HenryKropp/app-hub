import { act, render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { afterEach, describe, expect, it, vi } from "vitest"
import { __setDeferredForTest, appleBrowser, isAppleMobile, useInstall } from "./install"

function Probe() {
  const { mode, install } = useInstall()
  return <button onClick={() => void install()}>{mode ?? "nada"}</button>
}

const IPHONE = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 Mobile/15E148 Safari/604.1"
const MAC = "Mozilla/5.0 (Macintosh; Intel Mac OS X 14_0) AppleWebKit/605.1.15 Safari/605.1.15"
const WINDOWS = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/131.0 Safari/537.36"

afterEach(() => {
  act(() => __setDeferredForTest(null))
  vi.restoreAllMocks()
})

describe("isAppleMobile", () => {
  it("knows iPhone and the iPad that says it is a Mac", () => {
    expect(isAppleMobile(IPHONE, 5)).toBe(true)
    expect(isAppleMobile(MAC, 5)).toBe(true)
    expect(isAppleMobile(MAC, 0)).toBe(false)
    expect(isAppleMobile(WINDOWS, 0)).toBe(false)
  })
})

describe("appleBrowser", () => {
  it("tells Safari, Chrome and other iPhone browsers apart", () => {
    expect(appleBrowser(IPHONE)).toBe("safari")
    expect(appleBrowser("Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 CriOS/131.0 Mobile/15E148 Safari/604.1")).toBe("chrome")
    expect(appleBrowser("Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 FxiOS/133.0 Mobile/15E148 Safari/605.1.15")).toBe("other")
    expect(appleBrowser("Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 EdgiOS/131.0 Mobile/15E148 Safari/605.1.15")).toBe("other")
  })
})

describe("useInstall", () => {
  it("offers nothing until the browser offers to install", () => {
    render(<Probe />)
    expect(screen.getByRole("button")).toHaveTextContent("nada")
  })

  it("opens the browser's install box once, then waits for a new offer", async () => {
    const prompt = vi.fn().mockResolvedValue(undefined)
    render(<Probe />)
    act(() => __setDeferredForTest(Object.assign(new Event("beforeinstallprompt"), { prompt, userChoice: Promise.resolve({ outcome: "dismissed" as const }) })))
    expect(screen.getByRole("button")).toHaveTextContent("prompt")
    await userEvent.click(screen.getByRole("button"))
    expect(prompt).toHaveBeenCalledOnce()
    expect(screen.getByRole("button")).toHaveTextContent("nada")
  })

  it("explains the steps on iPhone, where the browser never offers", () => {
    vi.spyOn(navigator, "userAgent", "get").mockReturnValue(IPHONE)
    render(<Probe />)
    expect(screen.getByRole("button")).toHaveTextContent("apple")
  })

  it("offers nothing when already open as the installed app", () => {
    vi.spyOn(navigator, "userAgent", "get").mockReturnValue(IPHONE)
    Object.defineProperty(navigator, "standalone", { value: true, configurable: true })
    render(<Probe />)
    expect(screen.getByRole("button")).toHaveTextContent("nada")
    Reflect.deleteProperty(navigator, "standalone")
  })
})
