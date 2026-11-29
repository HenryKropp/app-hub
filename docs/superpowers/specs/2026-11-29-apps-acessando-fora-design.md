# Segurança, Fase 2: apps acessando fora

**Status:** para aprovação do Henry (2026-11-29)
**Roteiro:** `docs/superpowers/specs/2026-11-23-roteiro-seguranca.md`, Fase 2, "Apps acessando fora".
**Base:** ADR 046 (governança), ADR 048 (Fase 0).

## Por que

Quem compra a Ziv é a TI. A pergunta que ela faz primeiro é "para onde os
apps mandam os nossos dados?". Hoje a resposta é "para qualquer lugar": a
caixa de um app no servidor sai para a internet sem filtro, e o campo
`external_domains` (`app_security`) é só informativo e não aparece em
nenhuma tela. Esta frente faz o Ziv poder dizer: **nenhum app fala com um
site que a empresa não aprovou, e tudo o que ele acessou fica anotado.**

## O que o Henry decidiu

1. **Primeiro anotar, depois travar.** Cada empresa tem uma chave "Bloquear
   sites fora da lista". Empresas que já usam o Ziv começam com ela
   **desligada** (o Ziv anota o que seria barrado); empresas novas começam
   com ela **ligada**. A TI liga quando a lista estiver completa. Nenhum app
   em uso quebra de surpresa.
2. **Barrar logo de cara o que não pode.** A TI mantém uma lista de **sites
   proibidos** da empresa toda. Proibido é barrado sempre, com a chave
   ligada ou não.
3. **Enxergar o que cada automação usa.** Na página de cada app, um quadro
   com cada site, a situação, a última vez, **quanto o app mandou** (saída)
   e **quanto recebeu** (entrada).
4. **Barrar os proibidos já na entrada.** Se o código ou a ficha de uma
   versão usa um site proibido, o Ziv recusa salvar a versão, por qualquer
   caminho (MCP, site, pasta), com uma mensagem que diz qual site.
5. **Teste de versão com site novo: a TI decide** se o site espera a
   liberação ou passa e fica anotado (item 5).

## Metas, fora do escopo, o que seria fracasso

**Metas**
- Apps no servidor: com a trava ligada, só saem para sites liberados para
  aquele app; o resto é barrado e anotado.
- Apps no PC: o Agente anota os sites que o app acessou e barra os
  proibidos, na medida do possível.
- A lista de sites de cada app passa pela aprovação (ADR 046) e a TI pode
  liberar ou proibir um site com um clique.

**Fora do escopo**
- "Dados indo para a IA" e "LGPD" (outras frentes da Fase 2; mexem no MCP e
  em pessoas e sessões, onde a sessão da Fase 1 trabalha). Esta frente
  não mexe em login, sessões, `people` nem nos arquivos do MCP (ver
  "Restrições").
- Ver o **conteúdo** do que o app manda. A conexão é cifrada (https); o
  porteiro vê só o site e o volume. Abrir o https (interceptar com
  certificado próprio) fica fora: é pesado, quebra apps e assusta a TI.
- O passo de montagem (`podman build`) continua com internet: instalar
  pacotes precisa dela, e a montagem não recebe o cofre do app. Fica como
  risco anotado no ADR.
- Trava real no PC. O Agente não tranca a máquina da pessoa.

**Seria fracasso mesmo funcionando**
- Um app em uso na Empresa Piloto parar sem aviso no dia em que isso vai ao
  ar.
- A TI não conseguir responder "para onde este app manda dados" olhando uma
  tela.
- O servidor de 1 GB ficar sem memória por causa do porteiro.
- Uma caixa conseguir chegar, pelo porteiro, a um endereço interno (o
  próprio servidor, a rede do Google, o servidor de metadados
  `169.254.169.254`, que dá a chave da conta da máquina).

## Restrições

- VM e2-micro, 1 GB, Ubuntu 24.04, Podman **sem root** (4.9 no Ubuntu
  24.04), Caddy na frente. O Ziv escuta só em `127.0.0.1` (ADR 048), então
  nenhuma caixa alcança o Ziv.
- O Postgres é a caixa `ziv-db`, publicada na porta 5433 do servidor; as
  caixas chegam por `host.containers.internal:5433`
  (`APPS_DB_HOST_FOR_CONTAINERS`). Cada app só entra no próprio banco
  (`appdb.LockDown`).
- Várias empresas no mesmo servidor (um esquema do Postgres por empresa,
  `tenant`), cada uma com seu `deploy.Service`. Rede de cada app:
  `ziv-apps-<chave>-<id>` (`engine.AppNetwork`), já criada com
  `isolate=true`.
- Só rodam no servidor os apps com tela ou ligados 24h (`shared`); scripts
  rodam no PC pelo Agente (`internal/agent`).
- Não há Podman na máquina de desenvolvimento: o teste real vai para uma
  lista da VM, rodada só com o "pode" do Henry.
- Outras sessões trabalham ao mesmo tempo (Fase 1 em login/sessões/MCP;
  Fase 4 em documentos). Não editar login, sessões, `people`; no MCP, só
  a mudança mínima do item 2. A mensagem de recusa chega ao Claude pelo
  caminho comum de salvar versão. Número de migração: conferir na
  hora o maior número em `main` e nos branches `seguranca-fase1*`; usar o
  próximo livre e anotar no ADR.

## Formas consideradas

| | Como funciona | Prós | Contras |
|---|---|---|---|
| **A. Caixa sem internet + porteiro (escolhida)** | A rede do app vira `--internal` (sem saída). Uma caixa pequena do Ziv, o **porteiro**, fica ligada à rede de cada app e à internet. O app recebe `HTTPS_PROXY`/`HTTP_PROXY` apontando para o porteiro, que confere a lista, deixa passar ou barra, e anota. O porteiro também repassa a porta do Postgres. | Bloqueio garantido pelo próprio Podman (sem rota, nada sai); vê o nome do site (CONNECT); funciona sem root; ~10–15 MB de memória; o mesmo código serve de base no PC. | Uma caixa a mais para manter de pé; apps que ignoram o proxy (SMTP, banco de dados externo, alguns clientes Node) param de sair com a trava ligada. |
| B. Regras dentro da rede do Podman sem root + proxy no Ziv | O Ziv escreve regras de firewall (`podman unshare --rootless-netns nft …`) deixando sair só para o proxy e o Postgres. | Sem caixa a mais. | Frágil: as regras somem quando o Podman recria a rede (reinício, todas as caixas paradas) e o netavark pode reescrevê-las; muda entre Podman 4 e 5. |
| C. Firewall da máquina | Regras no `nftables` do servidor por endereço IP. | Conhecido pela TI. | Precisa de root; não vê nome de site (IPs de CDN mudam); com Podman sem root todo tráfego das caixas sai pelo mesmo usuário do Ziv, que precisa de internet. Descartada. |

A é a única que barra de verdade sem root e sem depender de regras que
somem. O custo (apps que não usam proxy) é exatamente o motivo do modo
"anotar" primeiro.

## O desenho

### 1. Situação de cada site

Para um app, um site (`host`) está em uma de três situações:

- **proibido**: o host, ou um domínio acima dele, está na lista de
  proibidos da empresa (`wetransfer.com` proíbe `www.wetransfer.com`).
  Vale mais que tudo.
- **liberado**: o host está na lista de sites liberados do app,
  `app_security.external_domains` (deixa de ser só informativo). Entram
  nela só por **decisão de uma pessoa** (decisão minha, revisão do
  construtor):
  - quando um pedido de aprovação (ADR 046) é aprovado por pessoas, os
    sites da versão (`risk.domains`: achados no código, declarados na ficha
    e os das bibliotecas conhecidas, item 2) entram na lista. Aprovação
    pelo próprio criador que tem o cargo conta (é uma pessoa com a
    permissão, como no ADR 046);
  - a TI clica "Liberar para este app".
  Pedido **automático** (regra "só a primeira", ou "foi ao ar com aviso")
  **não** libera sites: eles ficam "sem decisão". Assim a promessa "nenhum
  site sem aprovação de alguém" vale em todas as regras de versão.
  `approved_risk` continua servindo só para a regra "muda o risco".
  Na migração, cada app já aprovado ganha na lista os sites do seu
  `approved_risk` atual (foram vistos por alguém no pedido).
  Entrada exata, exceto quando escrita como `*.dominio.com` (vale para os
  subdomínios, não para o próprio). Endereço IP só se estiver escrito
  igual.
- **sem decisão**: o resto.

Decisão do porteiro: proibido → barra; liberado → passa; sem decisão →
passa e anota com a trava desligada, barra com ela ligada.

### 2. A ficha declara os sites

`manifest.Manifest` ganha `sites: [lista]` (yaml/json `sites`). Valida
como hoje `validDomain` (sem protocolo, caminho nem porta; `*.` só no
começo; no máximo 50). `risk.Of` junta esses sites aos achados no código.
Assim, um site novo na ficha **muda o risco** e entra no pedido de
aprovação como "site: X" (já existe em `Set.Added`), e quem aprova a
versão aprova o site. `risk.Merge` (mudança só de ficha) passa a pegar os
sites da ficha nova mais os do código da versão anterior.

**Bibliotecas conhecidas** (decisão minha): muitas bibliotecas acessam um
site sem o endereço aparecer no código. `risk.Of` ganha um mapa pequeno
de `import`/`require` para sites, por exemplo `openai` → `api.openai.com`,
`anthropic` → `api.anthropic.com`, `yfinance` →
`query1.finance.yahoo.com`, `query2.finance.yahoo.com`, `fc.yahoo.com`,
`resend` → `api.resend.com`, `sendgrid` → `api.sendgrid.com`. Esses
sites entram no risco como se estivessem escritos. O mapa fica num
arquivo só, fácil de crescer.

**Pelo MCP** (decisão minha, revisão do construtor): `fichaChanges` em
`handler/mcp_registrar.go` copia só alguns campos da ficha; sem uma
mudança pequena, `sites` seria descartado quando o Claude atualiza um
app. Faço essa mudança mínima (copiar `sites`) e acrescento uma linha sobre
`sites` no texto da ficha que o Claude lê. Os branches da Fase 1 e da
Fase 4 não mexem nesses arquivos hoje (conferido em 2026-11-29); fica
anotado na pasta de notas para quem juntar os branches.

### 3. Recusa na entrada

Em todo caminho que calcula o risco de uma versão nova (`riskOfFolder`,
`draftRisk`, `stored_code` e onde mais o `risk.Set` de uma versão nova é
calculado — os mesmos pontos da regra "ficha que ganha risco" do ADR 046),
se algum site do risco for proibido, a versão **não é salva**: resposta
422, código `site_proibido`, mensagem "Este app usa <site>, que a empresa
proibiu. Tire o site do código e da ficha, ou peça à TI." e a lista
`sites`. Mesmo padrão de `script_secrets_blocked`. Pelo MCP, a mensagem
chega pelo erro que a ferramenta já devolve.

Proibir um site que um app aprovado já usa **não** desaprova o app: o
porteiro barra na hora, e o quadro do app mostra o site em vermelho.

### 4. Lista de proibidos e chave da empresa

- `security_settings.egress_block BOOLEAN NOT NULL DEFAULT TRUE` ("Bloquear
  sites fora da lista"). A migração põe `FALSE` nas empresas que já têm
  algum app; esquema novo nasce `TRUE`. (Conferir como um esquema de
  empresa nova roda as migrações, para que o `UPDATE` não pegue a empresa
  nova.)
- Tabela `forbidden_sites(host TEXT PRIMARY KEY, note TEXT, added_by,
  added_at)`.
- Quem mexe (chave, proibidos, liberar site para um app): quem tem
  `ApproveIT` com a TI ligada, ou o administrador (`ManageRoles`). Cada
  mudança vai para `security_audit`.
- Ligar a trava: o Ziv avisa que os apps no servidor vão reiniciar e
  mostra os sites "sem decisão" ainda em uso. Ao confirmar, reinicia as
  caixas da empresa (mesmo caminho de "remonta sozinho", ADR 041) para
  elas subirem na rede fechada.

### 5. O porteiro (servidor)

**Programa:** `cmd/porteiro`, Go puro, sem dependências novas. Imagem
`localhost/ziv/porteiro:<versão>` montada pelo deploy (binário estático
`FROM scratch`). Caixa `ziv-porteiro`, rótulo `ziv.infra=porteiro` (o Ziv
só mexe em caixas com rótulo; `guard` aceita este também), com
`--cap-drop=ALL`, `no-new-privileges`, `--read-only`, `--pids-limit 64`,
`--memory 64m`, ligada à rede padrão do Podman (tem internet e chega ao
host).

**O Ziv garante o porteiro** ao ligar e antes de subir qualquer caixa com
a trava ligada (como `ensureNetwork`): se não existe ou parou, cria; se a
imagem mudou de versão, troca. Se o porteiro não sobe, a caixa do app com
a trava ligada **não sobe** (falha fechada) e a mensagem diz isso.

**Redes por modo:**
- Trava ligada: a rede do app é criada com `--internal`. Uma rede que já
  existe sem `--internal` é recriada (com as caixas paradas, no reinício
  do item 4). Depois de criar a caixa, o Ziv faz
  `podman network connect <rede do app> ziv-porteiro` e lê o IP do porteiro
  naquela rede. Sem `--add-host host.containers.internal`.
- Trava desligada: rede como hoje (com internet), também ligada ao
  porteiro do mesmo jeito, e o proxy também é passado ao app. Quem respeita o proxy é anotado e os proibidos são
  barrados; quem não respeita sai direto, sem anotação. Isso é dito na
  tela ao lado da chave.
- Testes (rascunho rodando no servidor, `j.test`) usam uma **rede própria**
  `…-teste`, para terem uma lista própria. **A TI escolhe** (decisão do
  Henry: "deixar pra TI decidir"), numa opção da empresa ao lado da trava,
  `security_settings.egress_test_new_sites`:
  - **"Esperam a TI liberar"** (padrão): o teste só alcança os liberados
    do app. Um site novo do rascunho é barrado; o resultado do teste diz
    "o site X ainda não foi liberado pela TI" e a TI pode liberar com um
    clique (no pedido ou no quadro de sites), antes de aprovar a versão.
  - **"Passam e ficam anotados"**: o teste alcança os liberados mais os
    sites do rascunho (menos proibidos); tudo fica anotado e aparece no
    pedido. Mais fácil para quem cria; o risco é a senha do cofre ir para
    um site ainda não aprovado. A tela diz isso ao lado da opção.
  Com a trava desligada, a opção não muda nada (tudo passa e é anotado).
  No PC a opção não se aplica (lá só os proibidos são barrados).

**Entrada das telas com a trava ligada.** Hoje o Ziv chega a cada app por
`127.0.0.1:<HostPort>` (porta publicada com `-p`), usado no `gateway`, no
`supervisor`, em `progress` e em `lifecycle`. Não se sabe se `-p` funciona
numa rede `--internal` com o Podman sem root 4.9, e o teste na VM não foi
autorizado agora. Para não depender disso: com a trava ligada, a caixa do
app sobe **sem** `-p`, e o Ziv abre ele mesmo um ouvinte em
`127.0.0.1:<porta livre>` por app, que leva cada conexão ao app através
do porteiro (`CONNECT <IP do app>:<porta>` numa porta de entrada do
porteiro, `127.0.0.1:3130`, publicada normalmente porque o porteiro está
na rede padrão; o porteiro só aceita destinos que são IPs de caixas de
apps conhecidas e exige um token gravado num arquivo que só o Ziv e o
porteiro leem). Essa porta local vira o `HostPort` do app, então o resto
do Ziv não muda. O Ziv recria esses ouvintes ao ligar (a partir das caixas
que estão rodando). Com a trava desligada, continua o `-p` de hoje.

**Variáveis passadas à caixa** (sempre, nos dois modos): `HTTPS_PROXY`,
`HTTP_PROXY`, `https_proxy`, `http_proxy` = `http://<IP do porteiro na
rede>:3128` (IP, não nome, para não depender do DNS da rede interna), `NO_PROXY` =
o IP do porteiro e `localhost,127.0.0.1`, `NODE_USE_ENV_PROXY=1`. Com a
trava ligada, o `DATABASE_URL` usa `<IP do porteiro>:5433` no lugar de
`APPS_DB_HOST_FOR_CONTAINERS`.

**O que o porteiro faz:**
- Proxy HTTP na 3128: `CONNECT host:porta` (https) e pedidos `http://`
  com endereço completo. Portas de destino: 80 e 443 apenas.
- Descobre de qual app é a conexão pelo **IP de origem** comparado às
  faixas (subnets) de cada rede, que vêm no arquivo de regras.
- Resolve o nome ele mesmo e **recusa sempre** destino em endereço
  interno: loopback, privado (10/8, 172.16/12, 192.168/16, 100.64/10),
  link-local (169.254/16, inclui o metadados do Google), IPv6 equivalentes,
  e o nome `metadata.google.internal`. Vale mesmo para site liberado (evita
  um site liberado apontar o DNS para dentro).
- Repasse TCP na 5433 para `host.containers.internal:5433` (o Postgres),
  só para IPs de origem de redes conhecidas.
- Limites: 64 conexões simultâneas por app, 2 min sem tráfego fecha,
  cabeçalho CONNECT até 8 KB.
- Anota cada conexão: hora de início e fim, rede, host, porta, decisão
  (`passou`, `barrado_proibido`, `barrado_fora_da_lista`, `barrado_interno`),
  bytes enviados e recebidos.

**Conversa Ziv ↔ porteiro por arquivos** (o porteiro não alcança o Ziv):
pasta `<SHARED_DATA_DIR>/porteiro/` montada na caixa.
- `regras/<rede>.json` (somente leitura para o porteiro): empresa, app,
  teste ou não, faixa da rede, trava, liberados, proibidos. O Ziv
  reescreve (escrita atômica: arquivo temporário + rename) ao subir uma
  caixa, ao aprovar uma versão, ao mudar liberados/proibidos/chave. O
  porteiro relê quando muda (a cada 2 s).
- `registro/AAAAMMDD-HH.jsonl` (escrita pelo porteiro, uma linha por
  conexão). O Ziv lê a cada 30 s, guarda até onde leu, soma no banco da
  empresa certa (a rede diz a empresa e o app) e apaga arquivos lidos com
  mais de 2 dias.

### 6. O Agente (PC)

- O Agente abre um proxy próprio em `127.0.0.1:<porta livre>` (mesmo
  código de decisão e anotação do porteiro, num pacote comum, ex.
  `internal/egress`) só enquanto roda um app, e passa `HTTPS_PROXY`,
  `HTTP_PROXY`, minúsculas, `NO_PROXY=localhost,127.0.0.1` e
  `NODE_USE_ENV_PROXY=1` ao processo do app (`runner.go`, `web.go`,
  `test_run.go`). A instalação de pacotes (`pip`, `npm install`) não usa o
  proxy.
- Decide: proibido → barra; o resto → passa (no PC não há "fora da lista"
  barrado). Destinos internos passam (no PC, a rede da empresa é legítima)
  e são anotados como tal.
- **Proxy da empresa:** se o PC já usa um proxy fixo (variável
  `HTTPS_PROXY` existente ou `ProxyServer` do Windows em
  `HKCU\...\Internet Settings` com `ProxyEnable=1`), o proxy do Agente
  repassa para ele. Se o Windows usa script automático (PAC,
  `AutoConfigURL`), o Agente **não** põe proxy (não dá para repassar com
  segurança) e anota na execução "sites não anotados: o PC usa
  configuração automática de proxy".
- A lista de proibidos vai no `RunPayload` (campo novo `forbidden_sites`).
- O resultado (`agentproto.Result`) ganha `sites: [{host, port, decision,
  bytes_out, bytes_in, count, first_at, last_at}]`, somado por site, no
  evento final da execução. O servidor guarda na mesma tabela, origem
  `pc`.
- Agente antigo (sem o campo) simplesmente não anota; nada quebra.

### 7. Onde fica anotado

Tabela `app_site_use` no esquema da empresa:
`(app_id, host, port, origem ['servidor','teste','pc'], dia DATE,
decisão) UNIQUE`, com `conexoes INT`, `bytes_saida BIGINT`,
`bytes_entrada BIGINT`, `primeira_vez`, `ultima_vez`, `run_id` (o último,
para o PC). Some sozinho após `security_settings.retention_days`
(o mesmo limpador que já respeita esse prazo, se houver; senão um novo
no ciclo diário).

Tentativa de site **proibido** (servidor ou PC) também vai para
`security_audit` uma vez por app, site e dia ("site proibido barrado").

### 8. Telas

- **Página do app → "Sites que este app usa"** (para quem vê o técnico do
  app, `SeeTechAnyApp` ou quem cuida): por site, situação (liberado /
  proibido / sem decisão), onde (servidor, teste, PC), última vez, mandou,
  recebeu (últimos 30 dias). Para TI/admin, botões "Liberar para este app"
  e "Proibir na empresa". Sites declarados ou aprovados que nunca foram
  usados também aparecem ("ainda não usado").
- **Admin → Governança → "Sites"**: a chave "Bloquear sites fora da
  lista" com o aviso do modo desligado, a lista de proibidos (adicionar com
  nota, remover) e "Sites sem decisão em uso", de todos os apps, com os
  mesmos dois botões.
- **Pedido de aprovação** (ADR 046): já mostra "site: X" para sites novos;
  passa a mostrar também a lista completa de sites da versão e, para app
  que já roda, os sites "sem decisão" que ele usou nos últimos 30 dias.
- O endpoint antigo `PUT /api/security/apps/{id}` continua aceitando
  `external_domains` (agora com efeito); a validação passa a aceitar
  `*.dominio`.

## O que fica para o construtor

- Nomes exatos de tabelas, colunas, códigos e rotas; formato dos arquivos
  de regras e de registro.
- Como descobrir a faixa da rede e o IP do porteiro (`podman network
  inspect` / `container inspect`).
- Onde encaixar o leitor do registro (um por servidor, que acha a empresa
  pela rede) e a limpeza.
- Desenho das telas seguindo os componentes que já existem.
- Mensagens em português simples, no tom do resto do Ziv.

## Testes

- Sem Podman aqui: testes de unidade do pacote comum (decisão, curinga,
  proibido por domínio acima, endereço interno recusado, IP literal,
  porta fora de 80/443, limites, anotação de bytes) com servidores de teste
  locais; do `startArgs`/rede (`--internal`, variáveis, `DATABASE_URL`) por
  comparação de argumentos, como já é feito; do handler (recusa
  `site_proibido` em cada caminho, telas, permissões); do Agente (variáveis,
  repasse ao proxy da empresa, PAC → sem proxy, resultado com sites).
- **Lista para a VM** (só com o "pode" do Henry): porteiro sobe e cabe na
  memória; a tela do app abre pela entrada do porteiro; `-p` numa rede
  `--internal` (se funcionar, a entrada pelo porteiro pode ser simplificada depois); caixa com a trava ligada não sai direto (curl sem proxy falha),
  sai pelo proxy para site liberado, é barrada no resto e no metadados;
  Postgres pelo repasse; DNS e rede interna no Podman 4.9; reinício da VM
  recria o porteiro; apps da Empresa Piloto continuam com a trava
  desligada; tempo de ligar a trava (reinício das caixas).
