# 051 - Apps acessando fora: sites liberados, porteiro e anotação

**Status:** Accepted

## Context
A primeira pergunta da TI que compra a Ziv é "para onde os apps mandam os
nossos dados?". Até aqui a caixa de um app no servidor saía para qualquer
site, e `app_security.external_domains` era só informativo. A Fase 2 do
roteiro de segurança (`docs/superpowers/specs/2026-11-23-roteiro-seguranca.md`)
pede que nenhum app fale com um site que a empresa não aprovou e que tudo
fique anotado. O Henry aprovou o desenho em 2026-11-29
(`docs/superpowers/specs/2026-11-29-apps-acessando-fora-design.md`); este
ADR registra as decisões. O número 049 já é do Agente visível (Fase 1) e o
050 fica livre para a outra frente em andamento; esta frente usa o 051.
Migração: `041_egress.sql` (a Fase 1 vai até a 040; renumerada ao juntar, 2026-11-30).

## Decision
- **Três situações por site e app.** *Proibido* (o host ou um domínio
  acima dele está em `forbidden_sites` da empresa) vence tudo. *Liberado*
  (está em `app_security.external_domains`, que agora vale de verdade;
  `*.dominio.com` vale para os subdomínios). *Sem decisão*: o resto. Um
  site só fica liberado por decisão de uma pessoa: aprovação humana de uma
  versão (ADR 046) libera os sites da versão; pedido automático não libera.
  Na migração, cada app aprovado ganha os sites do seu `approved_risk`.
- **A ficha declara os sites** (`sites` no manifesto, até 50). Eles, os
  achados no código e os de bibliotecas conhecidas (`risk/libraries.go`:
  `openai`, `anthropic`, `yfinance`…) formam o risco da versão. Site novo
  muda o risco e aparece no pedido de aprovação.
- **Recusa na entrada.** Versão que usa site proibido não é salva, por
  nenhum caminho (site, MCP, pasta): 422 `site_proibido`, com a lista de
  sites. Uma versão de pasta já gravada com site proibido não abre.
- **Primeiro anotar, depois travar.** `security_settings.egress_block`
  ("Bloquear sites fora da lista"): empresas que já tinham apps começam
  desligadas, empresas novas ligadas. Desligada: o Ziv só anota e barra os
  proibidos de quem usa o proxy; quem não usa sai direto sem anotação (a
  tela diz isso). Ligar reinicia as caixas da empresa (Sleep + Wake).
- **Porteiro no servidor.** Caixa `ziv-porteiro` (rótulo
  `ziv.infra=porteiro`, imagem `localhost/ziv/porteiro:<hash do binário>`,
  `FROM scratch`, `--cap-drop=ALL`, `no-new-privileges`, `--read-only`,
  `--memory 64m`, `--pids-limit 64`, `--userns keep-id:uid=65534`). Ligado
  à rede padrão e à rede de cada app. Portas: 3128 proxy HTTP/CONNECT (só
  80 e 443; recusa sempre endereço interno, inclusive o metadados do
  Google), 5433 repasse ao Postgres, 3130 entrada das telas (CONNECT com
  token, só para IPs dentro de uma faixa de app conhecida). Recriado por
  imagem nova, o porteiro volta com o mesmo IP em cada rede de app (os
  apps no ar têm esse IP no `HTTPS_PROXY` e no `DATABASE_URL`). Com a trava
  ligada, a rede do app é `--internal`, a caixa sobe sem `-p` e o Ziv abre
  uma porta local que chega ao app pela 3130; `DATABASE_URL` passa pelo
  porteiro. O app recebe `HTTPS_PROXY`/`HTTP_PROXY` (e minúsculas),
  `NO_PROXY` e `NODE_USE_ENV_PROXY=1` nos dois modos.
- **Conversa por arquivos.** `<SHARED_DATA_DIR>/porteiro/`: `regras/<rede>.json`
  (escrita atômica pelo Ziv; o porteiro relê a cada 2 s), `registro/*.jsonl`
  (o porteiro escreve uma linha por conexão; o Ziv lê a cada 30 s, soma em
  `app_site_use` e apaga o que tem mais de 2 dias) e `token`.
- **Teste de versão em rede própria** (`…-teste`). A TI escolhe
  (`egress_test_new_sites`): sites novos do rascunho "esperam a TI liberar"
  (padrão) ou "passam e ficam anotados".
- **Agente no PC.** Durante cada execução e teste, um proxy em
  `127.0.0.1:<porta livre>` (mesmo pacote `internal/egress`) barra os
  proibidos (que vêm em `RunPayload.forbidden_sites`), deixa o resto
  passar, encadeia no proxy fixo do PC (variável ou Internet Settings do
  Windows) e devolve as somas em `Result.sites`. Com configuração
  automática de proxy (PAC) não anota, e diz isso. A instalação de pacotes
  não usa o proxy. O servidor descarta linhas estranhas vindas do PC.
- **Onde fica anotado.** `app_site_use` (app, site, porta, origem
  servidor/teste/pc, dia, decisão; conexões, bytes de saída e entrada,
  primeira e última vez, última execução). Some após `retention_days`.
  Tentativa de site proibido vai para `security_audit` uma vez por app,
  site e dia.
- **Telas.** Página do app → "Sites que este app usa" (situação, onde,
  última vez, mandou, recebeu; "Liberar para este app" e "Proibir na
  empresa" para o admin ou a TI com aprovação ligada; e, se um PC não
  conseguiu anotar, o motivo mais recente). "Sites" (trava, opção do
  teste, proibidos, sites sem decisão em uso) fica no Admin e no fim de
  Aprovações, para a TI que não gerencia papéis. O pedido de aprovação
  lista os sites da versão e os já usados sem decisão.
- **Deploy.** O binário do porteiro é compilado estático fora do servidor;
  a VM só monta a imagem (`podman build`) e o `ziv.env` recebe
  `PORTEIRO_IMAGE`.

## Consequences
- Com a trava ligada, apps que não respeitam proxy (SMTP direto, banco de
  dados fora do servidor, alguns clientes Node) param de sair. Por isso as
  empresas em uso começam desligadas.
- O porteiro vê só o site e o volume, não o conteúdo (https não é aberto).
- A montagem das caixas (`podman build`) continua com internet; ela não
  recebe o cofre do app.
- No PC é anotação, não trava: um app que ignora o proxy sai direto. O
  proxy do Agente encadeia no proxy da empresa sem senha; proxy que exige
  login quebra apps naquele PC (conferir na lista da VM e dos PCs).
- Com a trava desligada, um porteiro quebrado não derruba apps: eles sobem
  direto, sem anotação, até o porteiro voltar. Com ela ligada, falha
  fechada.
- O Agente precisa de versão nova (0.6.0, ao juntar no `main` em 2026-11-30) para anotar; os
  antigos continuam funcionando sem anotar.
- Nada disso foi testado com Podman de verdade: a lista está em
  `docs/superpowers/specs/2026-11-29-apps-acessando-fora-vm.md`.
