import { useEffect, useMemo, useState, type FormEvent } from "react"
import { Link, useNavigate } from "react-router-dom"
import { ArrowLeft } from "lucide-react"
import { Button, buttonVariants } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Field, NativeSelect, PageHeader } from "@/components/bits"
import { readAsBase64 } from "@/components/ArtifactSourceField"
import { ApiError, api, type Area, type SkillInput } from "@/lib/api"
import { useAuth } from "@/lib/auth"
import { canRegister, has } from "@/lib/permissions"
import { parseTags } from "@/lib/tags"
import { cn } from "@/lib/utils"

/** The body for one skill version from the chosen file: a .zip goes whole, a .md is the SKILL.md. */
export async function skillSource(file: File): Promise<SkillInput> {
  if (file.name.toLowerCase().endsWith(".zip")) return { zip_base64: await readAsBase64(file) }
  return { files: [{ path: "SKILL.md", content: await file.text() }] }
}

export function NewSkillPage() {
  const { person } = useAuth()
  const navigate = useNavigate()
  const [file, setFile] = useState<File | null>(null)
  const [tagsText, setTagsText] = useState("")
  const [areaId, setAreaId] = useState("")
  const [areas, setAreas] = useState<Area[]>([])
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState("")
  const [secrets, setSecrets] = useState(0)

  useEffect(() => {
    api.areas().then((all) => {
      // A skill starts in one of the person's areas (ADR 052).
      const a = has(person, "manage_areas") ? all : all.filter((x) => person?.areas.includes(x.id) || person?.leads.includes(x.id))
      setAreas(a)
      if (a.length === 0) setError("Você ainda não está em nenhuma área. Peça a quem cuida das áreas para incluir você em uma.")
      const mine = a.find((x) => person?.areas.includes(x.id))
      setAreaId((cur) => cur || String((mine ?? a[0])?.id ?? ""))
    }, (e: Error) => setError(e.message))
  }, [person])

  const tags = useMemo(() => parseTags(tagsText), [tagsText])

  if (!canRegister(person)) {
    return (
      <>
        <PageHeader title="Adicionar skill" />
        <p className="mb-4 text-muted-foreground">Você não tem permissão para guardar skills.</p>
        <Link to="/skills" className={cn(buttonVariants({ variant: "outline" }), "h-9 gap-1.5")}>
          <ArrowLeft className="size-4" />
          Voltar às skills
        </Link>
      </>
    )
  }

  async function send(confirm: boolean) {
    if (!file) return
    setBusy(true)
    setError("")
    try {
      const body = { area_id: Number(areaId), tags, ...(await skillSource(file)), ...(confirm ? { confirm_secrets: true } : {}) }
      const made = await api.createSkill(body)
      navigate(`/skills/${made.id}`)
    } catch (e) {
      const data = e instanceof ApiError ? (e.body as { code?: string; secret_count?: number } | undefined) : undefined
      if (e instanceof ApiError && e.status === 409 && data?.code === "skill_secrets_confirmation_required") setSecrets(data.secret_count ?? 1)
      else setError((e as Error).message)
      setBusy(false)
    }
  }

  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (file && areaId && !busy) void send(false)
  }

  return (
    <>
      <PageHeader title="Adicionar skill" />
      <p className="-mt-2 mb-6 max-w-2xl text-sm text-muted-foreground">
        O jeito mais fácil é pelo seu Claude: peça "guarda essa skill no Ziv". Aqui, suba a pasta da skill em .zip ou só o arquivo SKILL.md.
        Ela aparece na hora para a sua área.
      </p>
      <form onSubmit={submit} className="flex max-w-2xl flex-col gap-6">
        <Field label="Pasta (.zip) ou SKILL.md" htmlFor="skill-file" hint="O SKILL.md começa com name: e description:. Só arquivos de texto.">
          <Input id="skill-file" type="file" accept=".zip,.md" onChange={(e) => { setFile(e.target.files?.[0] ?? null); setSecrets(0) }} />
        </Field>
        <Field label="Área" htmlFor="skill-area">
          <NativeSelect id="skill-area" value={areaId} onChange={(e) => setAreaId(e.target.value)}>
            {areas.map((a) => (
              <option key={a.id} value={a.id}>
                {a.name}
              </option>
            ))}
          </NativeSelect>
        </Field>
        <Field label="Etiquetas" htmlFor="skill-tags" hint="Opcional. Separe por vírgula.">
          <Input id="skill-tags" value={tagsText} onChange={(e) => setTagsText(e.target.value)} placeholder="pdf, relatórios" />
        </Field>
        {secrets > 0 && (
          <div role="alertdialog" aria-label="Possíveis senhas" className="flex flex-col gap-3 rounded-xl border border-border bg-card p-4">
            <p className="text-sm">Encontrei {secrets} possíveis senhas ou chaves nessa skill. Quem usar a skill poderá vê-las.</p>
            <div className="flex gap-2">
              <Button type="button" disabled={busy} onClick={() => { setSecrets(0); void send(true) }}>
                Guardar mesmo assim
              </Button>
              <Button type="button" variant="outline" onClick={() => setSecrets(0)}>
                Cancelar
              </Button>
            </div>
          </div>
        )}
        {error && (
          <p role="alert" className="text-sm whitespace-pre-line text-destructive">
            {error}
          </p>
        )}
        <div className="flex gap-2">
          <Button type="submit" disabled={!file || !areaId || busy}>
            Guardar skill
          </Button>
          <Link to="/skills" className={cn(buttonVariants({ variant: "outline" }))}>
            Cancelar
          </Link>
        </div>
      </form>
    </>
  )
}
