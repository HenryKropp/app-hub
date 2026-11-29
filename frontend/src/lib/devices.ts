/** Browser and system read from a user agent, simply ("Chrome no Windows"). */
export function describeDevice(userAgent: string): string {
  const ua = userAgent || ""
  const browser =
    /Edg\//.test(ua) ? "Edge"
      : /OPR\/|Opera/.test(ua) ? "Opera"
        : /Firefox\//.test(ua) ? "Firefox"
          : /Chrome\/|CriOS\//.test(ua) ? "Chrome"
            : /Safari\//.test(ua) ? "Safari"
              : ""
  const system =
    /iPhone/.test(ua) ? "iPhone"
      : /iPad/.test(ua) ? "iPad"
        : /Android/.test(ua) ? "Android"
          : /Windows/.test(ua) ? "Windows"
            : /Mac OS X|Macintosh/.test(ua) ? "Mac"
              : /Linux/.test(ua) ? "Linux"
                : ""
  if (browser && system) return `${browser} no ${system}`
  return browser || system || "Navegador desconhecido"
}

/** How the person entered on that device. */
export function methodLabel(method: string): string {
  switch (method) {
    case "password": return "Senha"
    case "microsoft": return "Microsoft"
    case "google": return "Google"
    case "invite": return "Convite"
    case "reset": return "Link de senha nova"
    case "setup": return "Primeiro acesso"
    default: return "Outro"
  }
}
