# 052 - Skills no Ziv: repositório de skills do Claude

**Status:** Accepted

## Context
Muita gente não faz app: tem um processo que vive numa conversa com o
Claude. O processo funciona, mas mora no histórico de uma pessoa: ninguém
mais acha e some quando ela sai. O Henry não quer obrigar ninguém a usar o
Ziv para isso, e sim ter um **repositório** dessas skills ao lado dos apps e
artifacts, para descobrir e usar, não perder o processo e a TI enxergar sem
travar. Desenho aprovado em 2026-11-30
(`docs/superpowers/specs/2026-11-30-skills-no-ziv-design.md`), plano em
`docs/superpowers/plans/2026-11-30-skills-no-ziv.md`. Substitui a ideia 3.12
do PRD. Migração `042_skills.sql`.

## Decision
- **Entrega pelo MCP** (escolha do Henry). Ferramentas `skills` (lista e
  busca), `usar_skill` (devolve o `SKILL.md` e a lista de arquivos e anota o
  uso), `arquivo_skill` (um arquivo de apoio por vez) e `guardar_skill`
  (cria ou manda versão nova). `buscar` também acha skills. Uma linha nas
  instruções do servidor pede ao Claude para olhar `skills` antes de uma
  tarefa repetida; a lista **não** é mandada em toda conversa.
- **Quem vê** (decisão do Henry): a skill aparece na hora para a área de
  quem guardou (sempre começa restrita, com a área como leitora). Abrir para
  a empresa, para outra área ou mudar de área só com a permissão de
  público (líder da área ou quem cuida das áreas). Quem edita pede com
  "Pedir para abrir" (`skills.open_request_*`), e o pedido aparece em
  Aprovações na seção "Skills pedindo para abrir". Não usa a tabela de
  pedidos do ADR 046, que só aceita app e artifact.
- **Guardar:** quem tem o cargo de registrar, numa área de que faz parte ou lidera (quem cuida das áreas guarda em qualquer uma). Mudar a skill de área leva junto a área que a vê. Pelo Claude, os arquivos vão
  dentro da chamada até 200 KB; acima disso, `preparar_envio` e curl, como o
  código de apps. Pela tela, `.zip` da pasta ou só o `SKILL.md`.
- **Pacote** (`internal/skillpack`): `SKILL.md` na raiz com `name` (até 80
  caracteres) no topo; pasta única no topo do zip é tirada; arquivos de
  credencial são descartados; **só texto** (UTF-8, sem byte zero). **Sem
  limite próprio de tamanho** (Henry): vale o teto que o Ziv já usa para
  código (100 arquivos, 10 MB no total, zip até 12 MB). Guardado em
  `code_blobs`.
- **Nome único** por empresa, sem diferença de maiúsculas (409
  `skill_name_taken`). Versão nova com outro nome renomeia se o nome estiver
  livre.
- **"Tem script"**: arquivo `.py`, `.ps1`, `.sh`, `.js` etc. marca a skill.
  Com "Só pelo Claude" ligado, skill com script só entra pelo Claude.
- **Senhas escritas**: o scanner de segredos roda em todos os arquivos;
  achou, 409 `skill_secrets_confirmation_required` e a pessoa confirma.
- **Uso**: cada `usar_skill` grava `skill_uses` (pessoa, versão, canal). A
  tela mostra "usada por N pessoas em 30 dias".
- **Fora desta rodada:** skills como prompts do MCP (`/mcp__ziv__nome`),
  instalar no PC pelo Agente, lista própria em Admin, modelos em Excel.

## Consequences
- Mudança de público de skill não entra em `governance_events` (a tabela só
  aceita app e artifact); o registro de ações (`security_audit`) continua
  anotando cada escrita com quem, quando e IP.
- O `SKILL.md` aparece na tela como texto puro, sem Markdown montado, o que
  evita HTML vindo de fora e mostra exatamente o que o Claude recebe.
- Apagar uma área que ainda tem skills falha pela chave estrangeira; mover
  as skills antes.
