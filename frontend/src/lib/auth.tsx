import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from "react"
import { api, type Person } from "./api"

type AuthCtx = {
  loading: boolean
  needsSetup: boolean
  statusError?: string
  person: Person | null
  /** E-mail sending is on: login numbers and "Esqueci minha senha" work. */
  mailEnabled?: boolean
  /** Providers with keys on the server ("microsoft", "google"): their buttons show. */
  ssoProviders?: string[]
  refresh: () => Promise<void>
  setPerson: (p: Person | null) => void
}

const Ctx = createContext<AuthCtx>({
  loading: true,
  needsSetup: false,
  statusError: "",
  person: null,
  refresh: async () => {},
  setPerson: () => {},
})

export function AuthProvider({ children }: { children: ReactNode }) {
  const [loading, setLoading] = useState(true)
  const [needsSetup, setNeedsSetup] = useState(false)
  const [statusError, setStatusError] = useState("")
  const [person, setPerson] = useState<Person | null>(null)
  const [mailEnabled, setMailEnabled] = useState(false)
  const [ssoProviders, setSsoProviders] = useState<string[]>([])

  const refresh = useCallback(async () => {
    setLoading(true)
    setStatusError("")
    try {
      const s = await api.status()
      setNeedsSetup(s.needs_setup)
      setPerson(s.person)
      setMailEnabled(Boolean(s.mail_enabled))
      setSsoProviders(s.sso_providers ?? [])
    } catch (e) {
      setStatusError(e instanceof Error ? e.message : "Não foi possível confirmar o estado do Ziv.")
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void refresh()
  }, [refresh])

  const set = (p: Person | null) => {
    setPerson(p)
    if (p) setNeedsSetup(false)
  }

  return <Ctx.Provider value={{ loading, needsSetup, statusError, person, mailEnabled, ssoProviders, refresh, setPerson: set }}>{children}</Ctx.Provider>
}

// eslint-disable-next-line react-refresh/only-export-components
export const useAuth = () => useContext(Ctx)
