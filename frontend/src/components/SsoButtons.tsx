import { useSearchParams } from "react-router-dom"
import { buttonVariants } from "@/components/ui/button"
import { providerLabel, ssoMessage, ssoStartUrl, ssoSuccess } from "@/lib/sso"
import { cn } from "@/lib/utils"

/**
 * "Entrar com Microsoft" / "Entrar com Google", only for the providers the
 * server has keys for. Each is a plain link: the browser leaves the Ziv,
 * signs in there and comes back.
 */
export function SsoButtons({ providers, purpose = "login", volta, convite, verb = "Entrar", divider = true }: {
  providers: string[]
  purpose?: "login" | "invite"
  volta?: string
  convite?: string
  verb?: string
  divider?: boolean
}) {
  if (providers.length === 0) return null
  return (
    <div className="flex flex-col gap-2">
      {divider && (
        <p className="my-1 flex items-center gap-3 text-xs text-muted-foreground" aria-hidden="true">
          <span className="h-px flex-1 bg-border" />ou<span className="h-px flex-1 bg-border" />
        </p>
      )}
      {providers.map((provider) => (
        <a key={provider} href={ssoStartUrl(provider, purpose, volta, convite)} className={cn(buttonVariants({ variant: "outline", size: "lg" }), "w-full")}>
          {verb} com {providerLabel(provider)}
        </a>
      ))}
    </div>
  )
}

/** The result the server sends back after Microsoft or Google (`?sso=`), as a sentence. */
export function SsoNotice({ className }: { className?: string }) {
  const [params] = useSearchParams()
  const code = params.get("sso")
  const text = code ? ssoMessage(code) : ""
  if (!code || !text) return null
  const good = ssoSuccess(code)
  return (
    <p role={good ? "status" : "alert"} className={cn("rounded-lg px-3 py-2 text-sm leading-relaxed", good ? "bg-ok-soft text-ok" : "bg-destructive/10 text-destructive", className)}>
      {text}
    </p>
  )
}
