import { afterEach, expect, test } from "vitest"
import { providerLabel, ssoMessage, ssoStartUrl, ssoSuccess } from "./sso"

const original = window.location.pathname
afterEach(() => window.history.replaceState({}, "", original))

test("every callback code becomes a plain sentence", () => {
  expect(ssoMessage("pedido")).toBe("Pedido enviado. Um administrador da empresa vai aprovar sua entrada. Depois disso, é só entrar de novo.")
  expect(ssoMessage("sem-empresa", "microsoft")).toBe("Sua empresa ainda não ligou o login com Microsoft no Ziv.")
  expect(ssoMessage("sem-empresa", "google")).toBe("Sua empresa ainda não ligou o login com Google no Ziv.")
  expect(ssoMessage("sem-empresa")).toBe("Sua empresa ainda não ligou o login com Microsoft ou Google no Ziv.")
  expect(ssoMessage("desativado")).toBe("Seu acesso a esta empresa foi desativado. Fale com o administrador.")
  expect(ssoMessage("outra-identidade")).toBe("Esta conta da empresa não é a que está ligada à sua pessoa no Ziv. Peça ao administrador.")
  expect(ssoMessage("expirado")).toBe("A entrada demorou demais. Tente de novo.")
  expect(ssoMessage("erro", "google")).toBe("Não consegui entrar com Google. Tente de novo.")
  expect(ssoMessage("erro")).toBe("Não consegui entrar com Microsoft ou Google. Tente de novo.")
  expect(ssoMessage("ligado")).toBe("Pronto: o domínio foi ligado. Agora as pessoas com esse e-mail podem entrar com a conta da empresa.")
  expect(ssoMessage("dominio-ocupado")).toBe("Esse domínio já está ligado a outra empresa no Ziv. Fale com o suporte da Ziv.")
  expect(ssoMessage("dominio-diferente")).toBe("A conta usada não é do domínio que você digitou. Entre com uma conta desse domínio.")
  expect(ssoMessage("ok")).toBe("")
  expect(ssoMessage("qualquer-coisa")).toBe("Não consegui entrar com Microsoft ou Google. Tente de novo.")
})

test("only linking and asking to join are good news", () => {
  expect(ssoSuccess("ligado")).toBe(true)
  expect(ssoSuccess("pedido")).toBe(true)
  expect(ssoSuccess("erro")).toBe(false)
  expect(ssoSuccess("desativado")).toBe(false)
})

test("provider names", () => {
  expect(providerLabel("microsoft")).toBe("Microsoft")
  expect(providerLabel("google")).toBe("Google")
})

test("the start address uses the company path and encodes volta and convite", () => {
  window.history.replaceState({}, "", "/w/atelier/entrar")
  expect(ssoStartUrl("microsoft", "login")).toBe("/w/atelier/api/sso/microsoft/start?purpose=login")
  expect(ssoStartUrl("google", "login", "/w/atelier/apps/3?x=1&y=2")).toBe(
    "/w/atelier/api/sso/google/start?purpose=login&volta=%2Fw%2Fatelier%2Fapps%2F3%3Fx%3D1%26y%3D2",
  )
  expect(ssoStartUrl("microsoft", "invite", undefined, "abc+/=")).toBe("/w/atelier/api/sso/microsoft/start?purpose=invite&convite=abc%2B%2F%3D")
  window.history.replaceState({}, "", "/acesso")
  expect(ssoStartUrl("microsoft", "login")).toBe("/api/sso/microsoft/start?purpose=login")
})
