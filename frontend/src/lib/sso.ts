import { workspaceBasePath } from "./api"

/** "microsoft" becomes "Microsoft": the names people know. */
export function providerLabel(name: string): string {
  if (name === "microsoft") return "Microsoft"
  if (name === "google") return "Google"
  return name
}

const anyProvider = (provider?: string) => (provider ? providerLabel(provider) : "Microsoft ou Google")

/**
 * The sentence for a `?sso=` code the server sends back after Microsoft or
 * Google. "ok" has no sentence (the person is already in).
 */
export function ssoMessage(code: string, provider?: string): string {
  switch (code) {
    case "ok": return ""
    case "pedido": return "Pedido enviado. Um administrador da empresa vai aprovar sua entrada. Depois disso, é só entrar de novo."
    case "sem-empresa": return `Sua empresa ainda não ligou o login com ${anyProvider(provider)} no Ziv.`
    case "desativado": return "Seu acesso a esta empresa foi desativado. Fale com o administrador."
    case "outra-identidade": return "Esta conta da empresa não é a que está ligada à sua pessoa no Ziv. Peça ao administrador."
    case "expirado": return "A entrada demorou demais. Tente de novo."
    case "ligado": return "Pronto: o domínio foi ligado. Agora as pessoas com esse e-mail podem entrar com a conta da empresa."
    case "dominio-ocupado": return "Esse domínio já está ligado a outra empresa no Ziv. Fale com o suporte da Ziv."
    case "dominio-diferente": return "A conta usada não é do domínio que você digitou. Entre com uma conta desse domínio."
    default: return `Não consegui entrar com ${anyProvider(provider)}. Tente de novo.`
  }
}

/** Good news (green) rather than a problem (red). */
export const ssoSuccess = (code: string) => code === "ligado" || code === "pedido"

/**
 * Where "Entrar com Microsoft/Google" sends the browser (a full page load).
 * volta: an internal path to open after signing in; convite: the invitation token.
 */
export function ssoStartUrl(provider: string, purpose: "login" | "invite", volta?: string, convite?: string): string {
  const q = [`purpose=${purpose}`]
  if (volta) q.push(`volta=${encodeURIComponent(volta)}`)
  if (convite) q.push(`convite=${encodeURIComponent(convite)}`)
  return `${workspaceBasePath()}/api/sso/${encodeURIComponent(provider)}/start?${q.join("&")}`
}
