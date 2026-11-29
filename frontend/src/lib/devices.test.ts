import { expect, test } from "vitest"
import { describeDevice, methodLabel } from "./devices"

test("reads browser and system from the user agent", () => {
  expect(describeDevice("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36")).toBe("Chrome no Windows")
  expect(describeDevice("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36 Edg/131.0")).toBe("Edge no Windows")
  expect(describeDevice("Mozilla/5.0 (Macintosh; Intel Mac OS X 14_1) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.1 Safari/605.1.15")).toBe("Safari no Mac")
  expect(describeDevice("Mozilla/5.0 (iPhone; CPU iPhone OS 17_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.1 Mobile/15E148 Safari/604.1")).toBe("Safari no iPhone")
  expect(describeDevice("Mozilla/5.0 (X11; Linux x86_64; rv:132.0) Gecko/20100101 Firefox/132.0")).toBe("Firefox no Linux")
  expect(describeDevice("Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Mobile Safari/537.36")).toBe("Chrome no Android")
  expect(describeDevice("curl/8.0")).toBe("Navegador desconhecido")
  expect(describeDevice("")).toBe("Navegador desconhecido")
})

test("names how the person entered", () => {
  expect(methodLabel("password")).toBe("Senha")
  expect(methodLabel("microsoft")).toBe("Microsoft")
  expect(methodLabel("reset")).toBe("Link de senha nova")
  expect(methodLabel("dev")).toBe("Outro")
})
