# Apps acessando fora — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Fazer cada app no servidor sair só para sites liberados (com a trava ligada), anotar todo acesso, barrar proibidos (servidor, PC e na entrada de versões) e mostrar à TI o que cada app usa.

**Architecture:** Um pacote comum `internal/egress` (regras + proxy HTTP CONNECT que decide e anota) é usado por um programa novo `cmd/porteiro` (caixa ligada à rede de cada app) e pelo Agente no PC. O Ziv conversa com o porteiro por arquivos (`regras/`, `registro/`), soma o registro em `app_site_use` e mostra nas telas. Com a trava ligada, a rede do app é `--internal`, a caixa sobe sem `-p` e o Ziv chega nela por um túnel pelo porteiro, devolvido como `HostPort`.

**Tech Stack:** Go 1.27 (stdlib), pgx + sqlc, Postgres, Podman sem root 4.9, React + Vitest.

**Spec:** `docs/superpowers/specs/2026-11-29-apps-acessando-fora-design.md`

## Global Constraints

- Sem dependências Go novas; `cmd/porteiro` é binário estático (`CGO_ENABLED=0`).
- Migração `040_egress.sql` (036–037+ são da Fase 1; não usar 036–039).
- Não mexer em login, sessões, `people`. No MCP só `fichaChanges` copiar `sites` e uma linha no texto da ficha.
- Portas do porteiro: proxy `3128`, Postgres `5433`, entrada `3130` (publicada em `127.0.0.1:3130`).
- Decisões gravadas: `passou`, `barrado_proibido`, `barrado_fora_da_lista`, `barrado_interno`.
- Origens gravadas: `servidor`, `teste`, `pc`.
- Proxy do porteiro só aceita destino nas portas 80 e 443; 64 conexões por app; 2 min sem tráfego fecha; cabeçalho até 8 KB.
- Mensagem de recusa: "Este app usa <site>, que a empresa proibiu. Tire o site do código e da ficha, ou peça à TI." código `site_proibido`, HTTP 422.
- Testes do pacote handler: `-timeout 40m`; carregar `set -a && . ../.env.local && set +a` a partir de `backend/`. Não rodar a bateria ao mesmo tempo que outra sessão (banco de teste compartilhado): usar banco próprio no `DATABASE_URL` se preciso.
- Textos de tela em português simples, sem jargão.

## Review Focus

1. Site liberado cujo DNS aponta para IP interno (rebinding / `169.254.169.254`) → barrado como `barrado_interno` (teste em Task 2).
2. Proibido por domínio acima com maiúsculas, ponto final ou porta (`WWW.WeTransfer.com.:443`) → barrado (Task 1).
3. Curinga `*.exemplo.com` não libera `exemplo.com` nem `xexemplo.com` (Task 1).
4. Porteiro parado e trava ligada → a caixa não sobe e a mensagem diz por quê (Task 9).
5. Agente antigo sem `sites` no resultado e PC com PAC → nada quebra, execução anotada "sites não anotados" (Task 11).

---

### Task 1: Regras de sites (`internal/egress/rules.go`)

**Files:** Create `backend/internal/egress/rules.go`, `backend/internal/egress/rules_test.go`

**Interfaces — Produces:**
- `func Normalize(host string) (string, bool)` — minúsculas, sem ponto final, sem porta, sem colchetes de IPv6; falso se vazio ou com caractere inválido.
- `func ValidEntry(s string) bool` — host válido ou `*.` + host com pelo menos um ponto; sem protocolo, caminho, porta.
- `type Decision string` com consts `Passed="passou"`, `Forbidden="barrado_proibido"`, `NotListed="barrado_fora_da_lista"`, `Internal="barrado_interno"`.
- `type Rules struct { Allowed, Forbidden []string; Block bool }`
- `func (r Rules) Decide(host string) Decision` — proibido (host igual ou subdomínio de uma entrada) vence; liberado (exato, ou subdomínio estrito de `*.x`); senão `NotListed` se `Block`, `Passed` se não.
- `func IsForbidden(host string, forbidden []string) bool`
- `func InternalIP(ip net.IP) bool` — loopback, privado (10/8, 172.16/12, 192.168/16), 100.64/10, link-local v4/v6, ULA fc00::/7, não especificado, multicast.

- [ ] Step 1: testes `TestDecide` (tabela): `wetransfer.com` proibido barra `www.wetransfer.com` e `WWW.WeTransfer.com.`; `*.exemplo.com` libera `a.exemplo.com`, não `exemplo.com` nem `xexemplo.com`; não listado com `Block=false` → `passou`, `Block=true` → `barrado_fora_da_lista`; IP literal só se listado igual. `TestInternalIP` com `169.254.169.254`, `10.0.0.1`, `127.0.0.1`, `::1`, `fd00::1`, `100.64.0.1` → true; `8.8.8.8` → false. `TestValidEntry`: aceita `api.x.com`, `*.x.com`; recusa `https://x.com`, `x.com/a`, `x.com:443`, `*.com`, `a*.x.com`.
- [ ] Step 2: `cd backend && go test ./internal/egress/` → FAIL (não compila).
- [ ] Step 3: implementar.
- [ ] Step 4: `go test ./internal/egress/` → PASS.
- [ ] Step 5: commit `segurança: regras de sites liberados e proibidos`.

### Task 2: Proxy que decide e anota (`internal/egress/proxy.go`)

**Files:** Create `backend/internal/egress/proxy.go`, `backend/internal/egress/proxy_test.go`

**Interfaces — Produces:**
```go
type Entry struct {
    Scope            string    `json:"scope"` // quem pediu (rede do app no porteiro; "" no PC)
    Host             string    `json:"host"`
    Port             int       `json:"port"`
    Decision         Decision  `json:"decision"`
    BytesOut, BytesIn int64    `json:"bytes_out","bytes_in"`
    Start, End       time.Time `json:"start","end"`
}
type Proxy struct {
    Rules       func(src net.Addr) (scope string, r Rules, ok bool) // !ok → fecha sem resposta
    Record      func(Entry)
    BlockInternal bool                // porteiro: true; PC: false
    Ports       []int                 // vazio = qualquer porta
    Upstream    *url.URL              // PC: proxy da empresa; nil = direto
    MaxPerScope int                   // 0 = sem limite
    Idle        time.Duration         // 0 = 2 min
    Resolver    func(ctx context.Context, host string) ([]net.IP, error) // nil = net.DefaultResolver
}
func (p *Proxy) Serve(l net.Listener) error
```
CONNECT → `200 Connection established` + cópia nos dois sentidos contando bytes; `http://` absoluto → repassa o pedido (sem keep-alive para o destino). Barrado → `403` com corpo `Ziv: site <host> <motivo>` e `Entry` com a decisão. Resolve o nome uma vez, confere cada IP com `InternalIP` quando `BlockInternal`, e conecta no IP já conferido (nunca resolve de novo). Com `Upstream`, manda `CONNECT` ao proxy da empresa em vez de conectar direto (não confere IP interno).

- [ ] Step 1: testes com `httptest` (TLS e http) e um resolvedor falso: `TestConnectAllowedCountsBytes` (Entry `passou`, bytes > 0); `TestConnectForbidden403`; `TestConnectNotListedWhenBlocking`; `TestRebindingToInternalBlocked` (host liberado resolve para `169.254.169.254` → `barrado_interno`, nada conectado); `TestPortNotAllowed` (Ports `[443]`, pedido :25 → 403 `barrado_fora_da_lista`); `TestPlainHTTPForward`; `TestUpstreamChained` (proxy falso upstream recebe o CONNECT); `TestMaxPerScope` (2ª conexão com limite 1 → 403); `TestUnknownSourceClosed`; `TestHeaderTooLarge` (>8 KB → 400).
- [ ] Step 2: `go test ./internal/egress/` → FAIL.
- [ ] Step 3: implementar.
- [ ] Step 4: `go test -race ./internal/egress/` → PASS.
- [ ] Step 5: commit `segurança: proxy de saída que decide e anota`.

### Task 3: Ficha declara sites; risco junta bibliotecas conhecidas

**Files:** Modify `backend/internal/manifest/manifest.go` (campo + validação), `backend/internal/risk/risk.go`; Create `backend/internal/risk/libraries.go`; tests `manifest_test.go`, `risk_test.go`; Modify `backend/internal/handler/mcp_registrar.go` (`fichaChanges` copia `Sites`) e o texto da ficha que o MCP mostra (procurar onde `depends_on`/`keys` são explicados ao Claude).

**Interfaces — Produces:** `Manifest.Sites []string` (`yaml:"sites,omitempty" json:"sites"`); validação usa `egress.ValidEntry`, máx. 50, mensagem "Revise os sites da ficha: sem https://, caminho ou porta; curinga só no começo (*.exemplo.com)."; `risk.Of` junta `m.Sites` (normalizados) e `knownLibrarySites(files)`; `risk.Merge(ficha, prev)` → `Domains = union(ficha.Domains vindos da ficha, prev.Domains)`.
`libraries.go`: `var librarySites = map[string][]string{"openai": {"api.openai.com"}, "anthropic": {"api.anthropic.com"}, "yfinance": {"query1.finance.yahoo.com","query2.finance.yahoo.com","fc.yahoo.com"}, "resend": {"api.resend.com"}, "sendgrid": {"api.sendgrid.com"}, "@sendgrid/mail": {"api.sendgrid.com"}}`, detectados por `import x`/`from x`/`require("x")`/`from "x"`.

- [ ] Step 1: testes `TestSitesValidation` (aceita/recusa como Task 1, 51 itens recusa); `TestRiskIncludesFichaSites`; `TestRiskKnownLibraries` (`import yfinance as yf` → 3 hosts; `const OpenAI = require("openai")` → `api.openai.com`); `TestMergeKeepsFichaSites`; `TestAddedListsNewFichaSite` (`site: api.x.com`). No handler: teste de `fichaChanges` mantendo `sites`.
- [ ] Step 2: rodar → FAIL. Step 3: implementar. Step 4: `go test ./internal/manifest/ ./internal/risk/` + o teste do handler → PASS.
- [ ] Step 5: commit `segurança: ficha declara os sites do app`.

### Task 4: Banco (`040_egress.sql` + sqlc)

**Files:** Create `backend/internal/database/migrations/040_egress.sql`, `backend/internal/database/queries/egress.sql`; regenerar com `~/go/bin/sqlc generate` (de `backend/`).

Migração:
```sql
ALTER TABLE security_settings ADD COLUMN egress_block BOOLEAN NOT NULL DEFAULT TRUE,
  ADD COLUMN egress_test_new_sites TEXT NOT NULL DEFAULT 'wait' CHECK (egress_test_new_sites IN ('wait','pass'));
UPDATE security_settings SET egress_block = FALSE WHERE EXISTS (SELECT 1 FROM apps);
CREATE TABLE forbidden_sites (host TEXT PRIMARY KEY, note TEXT NOT NULL DEFAULT '', added_by BIGINT REFERENCES people(id) ON DELETE SET NULL, added_at TIMESTAMPTZ NOT NULL DEFAULT now());
CREATE TABLE app_site_use (app_id BIGINT NOT NULL REFERENCES apps(id) ON DELETE CASCADE, host TEXT NOT NULL, port INTEGER NOT NULL,
  origin TEXT NOT NULL CHECK (origin IN ('servidor','teste','pc')), day DATE NOT NULL, decision TEXT NOT NULL,
  connections INTEGER NOT NULL DEFAULT 0, bytes_out BIGINT NOT NULL DEFAULT 0, bytes_in BIGINT NOT NULL DEFAULT 0,
  first_at TIMESTAMPTZ NOT NULL, last_at TIMESTAMPTZ NOT NULL, run_id BIGINT,
  PRIMARY KEY (app_id, host, port, origin, day, decision));
-- sites já vistos num pedido aprovado viram liberados
INSERT INTO app_security (app_id, external_domains)
  SELECT g.app_id, ARRAY(SELECT jsonb_array_elements_text(COALESCE(g.approved_risk->'domains','[]')))
  FROM app_governance g WHERE g.ever_approved
ON CONFLICT (app_id) DO UPDATE SET external_domains =
  ARRAY(SELECT DISTINCT unnest(app_security.external_domains || EXCLUDED.external_domains));
```
(Uma empresa nova roda as migrações num esquema vazio, sem apps, então fica com a trava ligada.)

Queries (nomes): `GetEgressSettings`, `SetEgressSettings(block, test_new_sites)`, `ListForbiddenSites`, `AddForbiddenSite(host,note,added_by)`, `RemoveForbiddenSite(host)`, `GetAppAllowedSites(app_id) → []string`, `AddAppAllowedSites(app_id, hosts []string)` (upsert em `app_security`, une sem repetir), `UpsertSiteUse(...)` (soma conexões/bytes, `first_at=LEAST`, `last_at=GREATEST`, `run_id` = novo se não nulo), `ListAppSiteUse(app_id, since)`, `ListUndecidedSiteUse(since)` (junta com `apps.name`), `DeleteSiteUseBefore(day)`.

- [ ] Step 1: teste de migração em `backend/internal/database` (padrão dos testes de migração existentes): esquema com um app aprovado com `approved_risk {"domains":["a.com"]}` → `external_domains` contém `a.com` e `egress_block=false`; esquema sem apps → `egress_block=true`.
- [ ] Step 2: FAIL. Step 3: escrever migração e queries, gerar sqlc. Step 4: PASS.
- [ ] Step 5: commit `segurança: tabelas de sites proibidos e uso de sites`.

### Task 5: Recusa `site_proibido` na entrada

**Files:** Modify `backend/internal/handler/governance_versions.go`, `stored_code.go` e todo caminho que calcula `risk.Set` de versão nova (achar com `grep -n "risk.Of\|riskOfFolder\|draftRisk\|risk.Merge" internal/handler`); Create `backend/internal/handler/egress_gate.go`, test `egress_gate_test.go`.

**Interfaces — Produces:** `func (h *Handler) forbiddenSites(ctx context.Context, rs risk.Set) ([]string, error)`; `func writeForbiddenSites(w http.ResponseWriter, sites []string)` (422, `{"code":"site_proibido","error":<mensagem com o primeiro site>,"sites":[...]}`); erro sentinela `errForbiddenSites{Sites []string}` para caminhos que não escrevem resposta direto (ex.: salvar versão achada na pasta, que só registra e marca o app).

- [ ] Step 1: testes de handler, um por caminho (envio de código pelo site/MCP via `stored_code`, salvar ficha com `sites`, rascunho, versão da pasta): proibir `wetransfer.com`, mandar código com `https://www.wetransfer.com/x` → 422 `site_proibido`, nenhuma versão nova gravada; ficha com `sites: [wetransfer.com]` → 422; sem proibido → passa como antes.
- [ ] Step 2: `go test ./internal/handler/ -run ForbiddenSite -timeout 40m` → FAIL. Step 3: implementar. Step 4: PASS.
- [ ] Step 5: commit `segurança: versão com site proibido é recusada`.

### Task 6: Liberar, proibir, chave da empresa e uso (API)

**Files:** Create `backend/internal/handler/egress.go`, `egress_test.go`; Modify `governance.go` (`applyRequest`), rotas (onde `/api/governance/settings` é registrado), `security.go` (`validDomain` → `egress.ValidEntry`).

**Interfaces — Consumes:** Task 4 queries. **Produces:**
- `GET /api/governance/sites` → `{block, test_new_sites, forbidden:[{host,note,added_at}], undecided:[{app_id,app_name,host,last_at,bytes_out,bytes_in}]}`
- `PUT /api/governance/sites/settings {block, test_new_sites}` → ao mudar `block`, chama `h.egress.RestartCompany(ctx)` (Task 10) e grava auditoria `trava de sites ligada/desligada`.
- `POST /api/governance/sites/forbidden {host, note}` / `DELETE /api/governance/sites/forbidden/{host}`
- `POST /api/apps/{id}/sites/allow {host}` ; `GET /api/apps/{id}/sites` → `[{host, status:"liberado"|"proibido"|"sem_decisao", origins:[...], last_at|null, bytes_out, bytes_in, blocked:int}]` (30 dias; inclui liberados nunca usados).
- Permissão de escrita: `ApproveIT` com TI ligada **ou** `ManageRoles`; leitura de `/api/apps/{id}/sites`: quem vê o técnico do app (`SeeTechAnyApp` ou cuida do app) e os que escrevem.
- Toda escrita: `security_audit` (`site proibido: x`, `site liberado para <app>: x`, ...) e `h.egress.RefreshRules(ctx, appID|0)`.
- `applyRequest`: depois de aplicar um pedido de app com `req.Status != "auto"` e motivo ≠ área, `AddAppAllowedSites(app, risk.domains do pedido)` e `RefreshRules`.
- `h.egress` é uma interface `egressControl { RefreshRules(ctx, appID int64) error; RestartCompany(ctx) error }`, nil-safe (sem Podman: não faz nada).

- [ ] Step 1: testes: sem permissão → 403; TI liga/desliga, proibir/remover, liberar → lista atualizada e auditoria gravada; `GET sites` mostra as 3 situações; pedido aprovado por pessoa libera os sites; pedido `auto` (regra "first", versão 2 com site novo) **não** libera; `validDomain` aceita `*.x.com` no endpoint antigo.
- [ ] Step 2: FAIL. Step 3: implementar. Step 4: PASS (`-timeout 40m`).
- [ ] Step 5: commit `segurança: TI libera e proíbe sites`.

### Task 7: Arquivos de regras e registro (`internal/shared/porteiro`)

**Files:** Create `backend/internal/shared/porteiro/files.go`, `files_test.go`

**Interfaces — Produces:**
```go
type RulesFile struct { Workspace string; AppID int64; Test bool; Subnet string; AppIP string
    Block bool; Allowed, Forbidden []string }
func WriteRules(dir, network string, f RulesFile) error   // dir/regras/<network>.json, temp+rename, 0644
func RemoveRules(dir, network string) error
func LoadRules(dir string) (map[string]RulesFile, error)  // usado pelo porteiro
type LogWriter struct{ Dir string }                       // dir/registro/AAAAMMDD-HH.jsonl, append
func (w *LogWriter) Write(e egress.Entry) error
type LogReader struct{ Dir string; State string }         // State: arquivo com {arquivo: offset}
func (r *LogReader) Next() ([]egress.Entry, error)        // só linhas completas; apaga lidos > 48h
func ParseNetwork(name string) (workspace string, appID int64, test bool, ok bool) // ziv-apps-<chave>-<id>[-teste]
```
Também `engine.AppTestNetwork(key, appID)` = `AppNetwork(...)+"-teste"` (em `engine.go`), e `HubNetwork` aceita o sufixo.

- [ ] Step 1: testes: escrita atômica (arquivo nunca meio escrito: ler durante escrita repetida), round-trip; LogReader ignora linha incompleta e continua do offset; apaga arquivo velho; `ParseNetwork` para principal (`ziv-apps-12`), empresa (`ziv-apps-wabc-12`), teste, nome estranho → !ok.
- [ ] Step 2–4: FAIL → implementar → PASS. Step 5: commit `segurança: arquivos de conversa com o porteiro`.

### Task 8: Programa `cmd/porteiro`

**Files:** Create `backend/cmd/porteiro/main.go`, `backend/cmd/porteiro/porteiro.go`, `porteiro_test.go`, `deploy/porteiro/Containerfile` (`FROM scratch`, copia o binário, `USER 65534`, `ENTRYPOINT ["/porteiro"]`).

**Interfaces — Consumes:** Tasks 1, 2, 7. **Produces:** `func run(ctx context.Context, cfg config) error` com `config{Dir string; ProxyAddr, DBAddr, EntryAddr string; DBTarget string; TokenFile string}` (padrões `:3128`, `:5433`, `:3130`, `host.containers.internal:5433`, `/porteiro/token`).
- Recarrega regras a cada 2 s (`LoadRules`); `Rules(src)` acha a regra cujo `Subnet` contém o IP de origem; scope = nome da rede.
- Repasse 5433: aceita só origem dentro de alguma `Subnet` conhecida; cópia TCP.
- Entrada 3130: lê `CONNECT <ip>:<porta>` + cabeçalho `X-Ziv-Token`; aceita só se o token bate (comparação de tempo constante) e o IP é o `AppIP` de alguma regra; senão 403.
- Registro com `LogWriter`.

- [ ] Step 1: testes com listeners locais: origem fora das faixas → fecha; repasse 5433 recusa origem desconhecida; entrada sem token / token errado / IP desconhecido → 403; certo → túnel funciona; regra nova no arquivo vale após recarga.
- [ ] Step 2–4. Step 5: commit `segurança: porteiro de saída das caixas`.

### Task 9: Motor (Podman) com trava

**Files:** Modify `backend/internal/shared/engine/engine.go` (tipos), `podman.go`, `fake.go`; Create `backend/internal/shared/engine/porteiro.go`, `entrada.go`; tests `podman_test.go`, `entrada_test.go`.

**Interfaces — Produces:**
- `StartSpec.Egress *Egress` com `type Egress struct{ Block bool; PorteiroIP string }`. Com `Block`: rede criada com `--internal` (sem `isolate`? manter `-o isolate=true` também), sem `--add-host`, sem `-p`, rótulo `ziv.entrada=porteiro` e `ziv.port=<porta>`.
- `Engine` ganha `PrepareEgress(ctx context.Context, network string, labels map[string]string, block bool) (Egress, error)`: garante rede (recria se `--internal` não bate e não há caixas nela; se há, erro "pare o app antes"), garante o porteiro, `podman network connect` (ignora "already connected"), devolve o IP do porteiro na rede.
- `EnsurePorteiro(ctx) error`: caixa `ziv-porteiro` (rótulo `ziv.infra=porteiro`), imagem `PORTEIRO_IMAGE` (config, padrão `localhost/ziv/porteiro:latest`), `--cap-drop ALL --security-opt no-new-privileges --read-only --pids-limit 64 --memory 64m -p 127.0.0.1:3130:3130 -v <dir>:/porteiro:Z --restart always`; se a imagem da caixa difere da configurada, recria. Falha → `ErrPorteiro` com mensagem "O porteiro de saída do servidor não está funcionando; com a trava de sites ligada o app não liga.".
- `guard`/`hubOwned` aceitam `ziv.infra=porteiro` só para `Stop`/`Remove` internos do porteiro (nunca pelo caminho de apps).
- `Inspect`: caixa com rótulo `ziv.entrada=porteiro` → `HostPort` = porta de um ouvinte local do Ziv (`entrada.go`: `type Entradas struct` com `Port(ctx, containerID, appIP string, port int) (int, error)`, cria `127.0.0.1:0` e para cada conexão abre `127.0.0.1:3130`, manda `CONNECT ip:porta` + `X-Ziv-Token`, e copia; `Close(containerID)` no `Remove`).
- Token: `<SHARED_DATA_DIR>/porteiro/token` (32 bytes aleatórios hex, 0600, criado se faltar).
- `Fake` implementa o mesmo (sem rede real; `PrepareEgress` devolve `10.0.0.2`).

- [ ] Step 1: testes por argumentos (como os de `startArgs` existentes): com `Block` → contém `--internal` na criação da rede, não contém `-p` nem `--add-host`, contém os rótulos; sem `Block` → igual a hoje. `TestEnsurePorteiroArgs` (todas as travas). `TestEntradaTunnel` (porteiro falso em listener local valida token e destino). `TestInspectUsesEntrada`. Porteiro que não sobe → `ErrPorteiro`.
- [ ] Step 2–4. Step 5: commit `segurança: caixas sem internet passando pelo porteiro`.

### Task 10: Deploy usa a trava, escreve regras, lê o registro

**Files:** Modify `backend/internal/shared/deploy/deploy.go` (`start`), `env.go`; Create `backend/internal/shared/deploy/egress.go`, `egress_test.go`; Modify `backend/cmd/server/main.go` (leitor do registro), `backend/internal/config/config.go` (`PORTEIRO_IMAGE`), wiring de `h.egress` (Attach por empresa).

**Interfaces — Consumes:** Tasks 4, 7, 9. **Produces:**
- `func (s *Service) RefreshRules(ctx context.Context, appID int64) error` (0 = todos os apps da empresa com caixa) — escreve `RulesFile` para a rede de produção e a de teste.
- `func (s *Service) RestartCompany(ctx context.Context) error` — reinicia as caixas da empresa pelo caminho existente de reinício/remontagem.
- `start`: `block := settings.egress_block`; `eg, err := s.eng.PrepareEgress(ctx, network, labels, block)` antes de `env`; rede de teste = `engine.AppTestNetwork` quando `j.test`; `env` recebe `eg` e põe `HTTPS_PROXY`/`HTTP_PROXY`/minúsculas = `http://<eg.PorteiroIP>:3128`, `NO_PROXY=<eg.PorteiroIP>,localhost,127.0.0.1`, `NODE_USE_ENV_PROXY=1`; com `block`, `DATABASE_URL` usa `<eg.PorteiroIP>:5433`. Regras do teste: liberados + (sites do rascunho − proibidos) se `test_new_sites='pass'`, senão só liberados.
- Leitor: `func RecordSiteUse(ctx, q *sqlc.Queries, appID int64, origin string, entries []egress.Entry) error` (soma por host/porta/dia/decisão, chama `UpsertSiteUse`; proibido → `security_audit` uma vez por app/site/dia). Em `main.go`, goroutine a cada 30 s: `LogReader.Next` → `ParseNetwork` → empresa (pelo registro feito no `Attach`) → `RecordSiteUse`. Limpeza diária: `DeleteSiteUseBefore(hoje - retention_days)` por empresa, no ciclo diário existente.

- [ ] Step 1: testes com `engine.Fake`: trava ligada → env com proxy e `DATABASE_URL` no IP do porteiro, `RulesFile` escrito com liberados/proibidos/`Block`; trava desligada → `DATABASE_URL` como hoje e proxy presente; teste com `wait` vs `pass`; `RecordSiteUse` soma duas entradas do mesmo dia; proibido gera 1 auditoria só.
- [ ] Step 2–4 (`-timeout 40m` onde precisar). Step 5: commit `segurança: Ziv liga a trava de sites nas caixas`.

### Task 11: Agente anota (e barra proibidos) no PC

**Files:** Modify `backend/internal/agentproto/proto.go`, `backend/internal/agent/runner.go`, `web.go`, `test_run.go`; Create `backend/internal/agent/sites.go`, `sites_windows.go`, `sites_other.go`, `sites_test.go`; Modify o handler que monta o `RunPayload` e o que recebe o `Result` (achar com `grep -n "RunPayload{\|agentproto.Result" internal/handler`).

**Interfaces — Produces:**
- `RunPayload.ForbiddenSites []string` (`json:"forbidden_sites,omitempty"`).
- `type SiteUse struct{ Host string; Port int; Decision egress.Decision; BytesOut, BytesIn int64; Count int; FirstAt, LastAt time.Time }` e `Result.Sites []SiteUse` (`json:"sites,omitempty"`), `Result.SitesNote string` (`json:"sites_note,omitempty"`).
- `func startSiteProxy(forbidden []string) (env []string, finish func() ([]SiteUse, string), err error)` — `egress.Proxy` em `127.0.0.1:0`, `BlockInternal=false`, `Rules` com `Block=false`; `upstreamProxy() (*url.URL, pac bool)`: variável `HTTPS_PROXY`/`https_proxy` existente; no Windows `HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings` `ProxyEnable=1` + `ProxyServer` (formato `host:porta` ou `https=host:porta;...`); `AutoConfigURL` não vazio → pac=true → sem proxy, `SitesNote="sites não anotados: o PC usa configuração automática de proxy"`.
- Env do app: `HTTPS_PROXY`, `HTTP_PROXY`, minúsculas, `NO_PROXY=localhost,127.0.0.1`, `NODE_USE_ENV_PROXY=1`; instalação de pacotes sem essas variáveis.
- Servidor: grava `Result.Sites` com `RecordSiteUse(..., "pc", ...)` e `run_id`; `SitesNote` aparece no detalhe da execução se houver campo de aviso (senão só log).

- [ ] Step 1: testes: `TestSiteProxyRecordsAndBlocksForbidden` (servidor local liberado passa e soma; proibido 403); `TestUpstreamFromEnv`; `TestPACSkipsProxy` (com função de leitura de registro injetável); `TestInstallEnvHasNoProxy`; handler: resultado com `sites` grava `app_site_use` origem `pc`; resultado sem `sites` não quebra.
- [ ] Step 2–4. Step 5: commit `segurança: Agente anota os sites que o app acessou`.

### Task 12: Telas

**Files:** Modify `frontend/src/lib/api.ts`; Create `frontend/src/components/security/AppSites.tsx`, `AppSites.test.tsx`, `frontend/src/components/governance/SitesSection.tsx`, `SitesSection.test.tsx`; Modify `frontend/src/pages/AppPage.tsx` (quadro "Sites que este app usa"), a seção Governança do Admin (onde `RuleSection` é usado), `RequestCard.tsx` (lista completa de sites do pedido e "sem decisão" usados).

Textos fixos: título "Sites que este app usa"; situações "Liberado", "Proibido", "Sem decisão"; colunas "Site", "Situação", "Onde", "Última vez", "Mandou", "Recebeu"; "Ainda não usado"; botões "Liberar para este app", "Proibir na empresa"; Admin: "Sites", chave "Bloquear sites fora da lista", aviso com a chave desligada "Hoje o Ziv só anota. Apps que não passam pelo porteiro saem direto e não são anotados.", aviso ao ligar "Os apps no servidor vão reiniciar. Apps que mandam e-mail direto (SMTP) ou falam com um banco de dados fora do servidor vão parar."; opção "No teste de uma versão nova, sites novos:" com "Esperam a TI liberar" / "Passam e ficam anotados (a senha do cofre pode ir para um site ainda não aprovado)"; "Sites proibidos" com campo e nota; "Sites sem decisão em uso". Bytes em KB/MB.

- [ ] Step 1: testes Vitest: quadro mostra as 3 situações e os botões só para quem pode; clicar "Liberar" chama a API e atualiza; Admin liga a chave pedindo confirmação; adicionar proibido inválido mostra erro.
- [ ] Step 2: `cd frontend && npx vitest run src/components/security/AppSites.test.tsx src/components/governance/SitesSection.test.tsx` → FAIL. Step 3: implementar. Step 4: PASS + `npx tsc --noEmit`.
- [ ] Step 5: commit `segurança: telas de sites dos apps`.

### Task 13: Deploy, documentos e lista da VM

**Files:** Modify `scripts/deploy-gcp.sh` (compilar `cmd/porteiro` estático, copiar com o `Containerfile`, `podman build -t localhost/ziv/porteiro:<versão>` na VM e pôr `PORTEIRO_IMAGE` no `ziv.env`; **não rodar**), `docs/INFRASTRUCTURE.md`, `docs/TASKS.md`; Create `docs/adr/049-apps-acessando-fora.md`, `docs/superpowers/specs/2026-11-29-apps-acessando-fora-vm.md` (lista da VM do desenho, passo a passo para o Henry).

- [ ] Step 1: `bash -n scripts/deploy-gcp.sh` → sem erro.
- [ ] Step 2: commit `docs: ADR 049, lista da VM e TASKS dos sites dos apps`.

### Final

- [ ] Bateria completa: `cd backend && set -a && . ../.env.local && set +a && go vet ./... && go test ./... -timeout 40m`; `cd frontend && npx vitest run && npx tsc --noEmit`.
- [ ] Revisão final independente (subagente novo lendo o diff do branch contra o desenho).
- [ ] `git push -u origin seguranca-fase2-saida`.
