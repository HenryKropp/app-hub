import { PageHeader, ThemeToggle } from "@/components/bits"
import { ClaudeConnections } from "@/components/ClaudeConnections"
import { DevicesSection } from "@/components/settings/DevicesSection"
import { PasswordSection } from "@/components/settings/PasswordSection"
import { ComputerSection } from "./ComputerSection"

export function SettingsPage() {
  return (
    <>
      <PageHeader title="Configurações" />
      <div className="flex flex-col gap-12">
        <ComputerSection />
        <ClaudeConnections />
        <PasswordSection />
        <DevicesSection />
        <section aria-labelledby="aparencia">
          <h2 id="aparencia" className="font-heading text-lg">Aparência</h2>
          <p className="mt-1 mb-5 max-w-[68ch] text-muted-foreground">Vale só para este navegador.</p>
          <div className="max-w-md">
            <ThemeToggle size="lg" />
          </div>
        </section>
      </div>
    </>
  )
}
