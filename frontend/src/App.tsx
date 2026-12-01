import { BrowserRouter, Navigate, Outlet, Route, Routes, useLocation } from "react-router-dom"
import { Toaster } from "@/components/ui/sonner"
import { Layout } from "@/components/Layout"
import { AuthProvider, useAuth } from "@/lib/auth"
import { ThemeProvider } from "@/lib/theme"
import { ArtifactsPage } from "@/pages/ArtifactsPage"
import { NewArtifactPage } from "@/pages/NewArtifactPage"
import { ArtifactPage } from "@/pages/ArtifactPage"
import { SkillsPage } from "@/pages/SkillsPage"
import { NewSkillPage } from "@/pages/NewSkillPage"
import { SkillRunPage } from "@/pages/SkillRunPage"
import { SkillPage } from "@/pages/SkillPage"
import { AppPage } from "@/pages/AppPage"
import { HomePage } from "@/pages/HomePage"
import { ArchivedAppsPage } from "@/pages/ArchivedAppsPage"
import { CatalogPage } from "@/pages/CatalogPage"
import { ConnectPage } from "@/pages/ConnectPage"
import { LoginPage } from "@/pages/LoginPage"
import { canRegister } from "@/lib/permissions"
import { ServerPage } from "@/pages/ServerPage"
import { TeamPage } from "@/pages/TeamPage"
import { RegisterPage } from "@/pages/RegisterPage"
import { MyRunsPage } from "@/pages/MyRunsPage"
import { RunPage } from "@/pages/RunPage"
import { SettingsPage } from "@/pages/SettingsPage"
import { VersionPage } from "@/pages/VersionPage"
import { TestPlanPage } from "@/pages/TestPlanPage"
import { SetupPage } from "@/pages/SetupPage"
import { ApprovalsPage } from "@/pages/ApprovalsPage"
import { AdminPage } from "@/pages/AdminPage"
import { PRODUCT_NAME } from "@/lib/brand"
import { CompanyEntryPage } from "@/pages/CompanyEntryPage"
import { CompanySignupPage } from "@/pages/CompanySignupPage"
import { LandingPage } from "@/pages/LandingPage"
import { InvitationPage } from "@/pages/InvitationPage"
import { ResetPasswordPage } from "@/pages/ResetPasswordPage"
import { ClaudeConsentPage } from "@/pages/ClaudeConsentPage"
import { workspaceBasePath } from "@/lib/api"
import { isStandalone } from "@/lib/install"

// bare: a signed-in page without the sidebar (the Claude consent screen).
function Protected({ bare = false }: { bare?: boolean }) {
  const { loading, person } = useAuth()
  const location = useLocation()
  if (loading) return <div className="mx-auto mt-20 w-full max-w-sm space-y-3 px-4" role="status" aria-label="Verificando acesso"><div className="h-7 w-2/3 animate-pulse rounded bg-muted" /><div className="h-4 w-full animate-pulse rounded bg-muted" /><div className="h-10 w-full animate-pulse rounded bg-muted" /></div>
  if (!person) {
    // The installed app (ADR 054) opens on sign-in, never on the sales page.
    const destination = !workspaceBasePath() && location.pathname === "/" && !isStandalone() ? "/boas-vindas" : "/entrar"
    return <Navigate to={destination} replace state={{ from: location.pathname + location.search }} />
  }
  return bare ? <Outlet /> : <Layout />
}

function CreatorsOnly({ children }: { children: React.ReactNode }) {
  const { person } = useAuth()
  if (!canRegister(person)) return <Navigate to="/" replace />
  return children
}

function Routed() {
  const { loading } = useAuth()
  if (loading) return <div className="mx-auto mt-20 w-full max-w-sm space-y-3 px-4" role="status" aria-label={`Conectando ao ${PRODUCT_NAME}`}><div className="h-7 w-2/3 animate-pulse rounded bg-muted" /><div className="h-4 w-full animate-pulse rounded bg-muted" /><div className="h-10 w-full animate-pulse rounded bg-muted" /></div>
  return (
    <Routes>
      <Route path="/boas-vindas" element={<LandingPage />} />
      <Route path="/acesso" element={<CompanyEntryPage />} />
      <Route path="/cadastre-se" element={<CompanySignupPage />} />
      <Route path="/convite" element={<InvitationPage />} />
      <Route path="/entrar" element={<LoginPage />} />
      <Route path="/redefinir-senha" element={<ResetPasswordPage />} />
      <Route element={<Protected bare />}>
        <Route path="conectar-claude/autorizar" element={<ClaudeConsentPage />} />
      </Route>
      <Route element={<Protected />}>
        <Route index element={<HomePage />} />
        <Route path="apps" element={<CatalogPage />} />
        <Route path="apps/arquivados" element={<ArchivedAppsPage />} />
        <Route path="apps/:id" element={<AppPage />} />
        <Route path="apps/:id/versoes/:n" element={<VersionPage />} />
        <Route path="apps/:id/plano-de-teste" element={<TestPlanPage />} />
        <Route
          path="registrar"
          element={
            <CreatorsOnly>
              <RegisterPage />
            </CreatorsOnly>
          }
        />
        <Route path="artifacts" element={<ArtifactsPage />} />
        <Route path="artifacts/novo" element={<NewArtifactPage />} />
        <Route path="artifacts/:id" element={<ArtifactPage />} />
        <Route path="skills" element={<SkillsPage />} />
        <Route path="skills/nova" element={<NewSkillPage />} />
        <Route path="skills/execucoes/:id" element={<SkillRunPage />} />
        <Route path="skills/:id" element={<SkillPage />} />
        <Route path="equipe" element={<TeamPage />} />
        <Route path="servidor" element={<ServerPage />} />
        <Route path="pessoas" element={<Navigate to="/equipe" replace />} />
        <Route path="configuracoes" element={<SettingsPage />} />
        <Route path="admin" element={<AdminPage />} />
        <Route path="aprovacoes" element={<ApprovalsPage />} />
        <Route path="seguranca" element={<Navigate to="/admin" replace />} />
        <Route path="comecar" element={<SetupPage />} />
        <Route path="meu-computador" element={<Navigate to="/configuracoes" replace />} />
        <Route path="conectar" element={<ConnectPage />} />
        <Route path="instalar-agente" element={<Navigate to="/comecar#computador" replace />} />
        <Route path="execucoes" element={<MyRunsPage />} />
        <Route path="execucoes/:id" element={<RunPage />} />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Route>
    </Routes>
  )
}

export default function App() {
  return (
    <ThemeProvider>
      <AuthProvider>
        <BrowserRouter basename={window.location.pathname.match(/^\/w\/[a-z0-9-]+(?=\/|$)/)?.[0] ?? ""}>
          <Routed />
        </BrowserRouter>
        <Toaster position="bottom-right" />
      </AuthProvider>
    </ThemeProvider>
  )
}
