# Skills no Ziv (repositório de skills do Claude)

> Desenho de 2026-11-30. Liga-se à ideia 3.12 do PRD ("Skills do Claude no
> catálogo"), que fica substituída por este documento.

## Por quê

Muita gente não faz app: tem um processo que vive numa conversa com o Claude
("pega esse relatório, compara com o mês passado, escreve o e-mail"). O
processo funciona, mas mora na cabeça ou no histórico de uma pessoa: ninguém
mais acha, ninguém reaproveita, e some quando a pessoa sai (Henry,
2026-11-30).

O Henry **não** quer que as pessoas parem de usar o Claude do jeito delas nem
que coisas simples ("converter PDF em tabela") passem a exigir o Ziv. Quer um
**repositório** dessas skills no Ziv, ao lado dos apps e artifacts, que sirva
para três coisas (todas aceitas, nesta ordem):

1. **Descobrir e usar**: achar a skill que alguém já fez e usar no próprio
   Claude.
2. **Não perder o processo**: dono, reserva, versões e área, como nos apps.
3. **A TI enxergar sem travar**: lista completa, quem usa, checagem de senhas
   escritas no texto.

Uma skill é uma pasta com `SKILL.md` (nome e descrição no topo, depois as
instruções em texto) e, às vezes, arquivos de apoio (modelos, textos de
referência, scripts).

## Onde as pessoas usam o Claude

Claude Code no PC e, talvez, no celular (Henry). Por isso a entrega é pela
ligação Claude–Ziv (MCP), que já funciona no Claude Code e no claude.ai
(navegador e app do celular) com o login OAuth que existe (ADR 026 e
seguintes).

## Abordagens consideradas

| | Como a skill chega ao Claude | Prós | Contras |
|---|---|---|---|
| **A. Pelo MCP (escolhida pelo Henry)** | O Claude lista e pede a skill ao Ziv na hora de usar | PC e celular; sempre a versão nova; quem perde o acesso deixa de ver na hora; o Ziv sabe quem usou o quê (base do painel de IA) | O Claude precisa estar ligado ao Ziv; a skill não "dispara sozinha" tão bem quanto uma instalada |
| B. Agente copia para `.claude/skills` no PC | Skill instalada de verdade | Disparo automático do Claude Code | Só PC com Agente; não chega ao celular; o Ziv não sabe do uso; tirar de quem perdeu acesso depende do Agente |
| C. Ziv como loja de plugins do Claude Code | `/plugin install` | Jeito oficial | Só PC; atualização por comando; loja privada com login é complicada |

B pode vir depois, como "instalar no PC" para quem quer o disparo automático.

## Metas

- Aba **Skills** no Ziv com busca, área, dono e "quantas pessoas usam".
- Guardar uma skill **pelo Claude** ("guarda essa skill no Ziv") e pela tela
  (subir a pasta em `.zip` ou um `SKILL.md`).
- Usar uma skill **pelo Claude**: o Claude vê as skills que a pessoa pode usar,
  pede a que serve e segue as instruções.
- Versões: cada envio é uma versão; abrir uma antiga e voltar a ela.
- Acesso: a skill aparece **na hora para a área** de quem guardou; abrir
  para a empresa toda ou para outra área **precisa do OK do líder** (Henry,
  2026-11-30). Dono, reserva, restrita e acessos extras como nos artifacts.
- Registro de cada uso (quem, qual skill, qual versão, quando, de onde).
- Checagem de senhas/chaves escritas, como na importação de scripts e nos
  artifacts.

## Fora (não-metas)

- Obrigar alguém a usar o Ziv para ter skill.
- Aprovação para a skill existir ou ser usada na própria área (só abrir
  para fora da área pede OK do líder).
- Avaliar se a skill é boa, nota, comentários.
- Skill que roda sozinha em horário marcado (isso é app + agenda).
- Instalar no PC pelo Agente (abordagem B) e loja de plugins: depois.

## Anti-metas (seria fracasso mesmo funcionando)

- Virar mais uma burocracia: guardar uma skill tem que levar menos de um
  minuto pelo Claude.
- O Claude da pessoa ficar mais lento ou confuso por ter dezenas de skills
  empurradas em toda conversa.
- Uma skill de outra área ou restrita aparecer para quem não tem acesso.

## Como funciona

### Dados

Novo tipo no catálogo, no mesmo molde dos artifacts (`016_artifacts.sql`):
`skills`, `skill_versions`, `skill_viewers`, `skill_grants` e `skill_uses`.

- `skills`: nome (o do topo do `SKILL.md`), descrição, etiquetas, área, dono,
  reserva, restrita, origem (`manual` | `mcp`), quem criou, datas.
- `skill_versions`: número, pacote guardado em `code_blobs` (o `.zip` da
  pasta), tamanho, nota, voltou de, autor, se tem script, aviso de segredo
  confirmado.
- `skill_uses`: skill, versão, pessoa, quando, canal (`mcp`).

### Pacote

- Uma pasta com `SKILL.md` na raiz. **Sem limite próprio de tamanho**
  (Henry, 2026-11-30): vale só o teto técnico que o Ziv já usa para receber
  o código de um app, para o servidor não cair com um envio gigante.
- Só arquivos de texto (Markdown, txt, csv, json, yaml, py, js, ps1, sh etc.).
  Binários são recusados com motivo. **(chamada do cofundador:** simples de
  checar e de mostrar à TI; modelos em Excel ficam para depois.)
- Se tiver script, a skill ganha a marca **"tem script"** na tela e no
  registro, porque o Claude pode rodá-lo no PC da pessoa.
- Checagem de segredos em todos os arquivos (mesma regra do scanner).
  Achou: o Ziv avisa e pede confirmação, como em `publicar_artifact`.

### Pelo Claude (MCP)

Ferramentas novas:

- `skills`: lista as skills que a pessoa pode usar (nome, descrição, área,
  id), com busca por texto. `buscar` passa a trazer skills também.
- `usar_skill`: devolve o `SKILL.md` e a lista de arquivos da versão atual,
  e anota o uso. Os arquivos de apoio vêm por `arquivo_skill` (um por vez),
  para não encher a conversa.
- `guardar_skill`: cria uma skill nova ou manda versão nova (com `skill_id`).
  Área pelo nome; sem área, a da pessoa. **Envio (chamada do cofundador):**
  os arquivos vão dentro da chamada até 200 KB no total (funciona no PC e no
  celular; quase toda skill é só texto). Acima disso, o mesmo caminho do
  código de apps (`preparar_envio`: endereço de uma vez só, `.zip` por curl),
  que só existe no Claude Code.
- **Nome (chamada do cofundador):** único por empresa (sem diferença de
  maiúsculas). `usar_skill` aceita id ou nome. Versão nova com outro nome no
  `SKILL.md` renomeia a skill, se o nome novo estiver livre; se não, recusa
  com o motivo.

As instruções do servidor MCP ganham uma linha: **antes de uma tarefa que
pareça repetida de empresa, veja em `skills` se já existe uma; quando a
pessoa disser "guarda isso no Ziv", use `guardar_skill`.** A lista de skills
**não** é mandada em toda conversa (anti-meta de lentidão).

**(chamada do cofundador, a confirmar na construção):** expor cada skill
também como *prompt* do MCP, o que no Claude Code vira um comando
`/mcp__ziv__<nome>`. Se o claude.ai não mostrar prompts, fica só no PC.

### Na tela

- Aba **Skills** (ao lado de Apps e Artifacts): cartões com nome, descrição,
  dono, área, "usada por N pessoas nos últimos 30 dias", marca "tem script".
  Busca e filtro por área e etiqueta.
- Página da skill: o `SKILL.md` mostrado como texto formatado, a lista de
  arquivos (abrir cada um), versões, "Quem cuida", acessos e um bloco
  **"Como usar"**: "No seu Claude ligado ao Ziv, peça: *use a skill
  <nome> do Ziv*", com botão Copiar.
- **+ Adicionar skill**: subir `.zip` ou `SKILL.md`; área e acesso.
- Admin: lista de todas as skills da empresa, com uso e "tem script".

### Permissões e quem vê (decisão do Henry, 2026-11-30)

- **Na área, na hora:** skill nova e versões novas aparecem sem esperar
  ninguém para a área de quem guardou (ou só para as pessoas escolhidas, se
  restrita). Nunca entra em "Esperando aprovação".
- **Para fora da área, com OK:** abrir para a empresa toda, para outra área
  ou mudar a skill de área vira um pedido ao líder da área (no mesmo lugar de
  "Esperando aprovação" do ADR 046). Até o OK, segue só na área. Só o líder ou
  quem cuida das áreas aprova; quem edita a skill não alarga o acesso sozinho.
- Guardar skill nova: quem tem a permissão de cargo de registrar (a mesma
  dos artifacts). **(chamada do cofundador)**
- Editar, versões, dono: as mesmas regras dos artifacts.
- Skill **com script** e empresa com "Só pelo Claude" ligado: pela tela só
  entra skill sem script; com script, só pelo Claude. **(chamada do
  cofundador:** mesma lógica do código de apps.)

### Registro

- Guardar, versão nova, voltar versão, mudar acesso: entram no registro de
  ações (como hoje).
- Cada `usar_skill` entra em `skill_uses`. É o primeiro pedaço do "o que a
  IA pediu ao Ziv", que a fase de IA vai ampliar.

## Restrições

- Uma empresa por schema, como tudo no Ziv.
- MCP é o único caminho de uso; a tela só guarda, mostra e organiza.
- Sem aprovação para a própria área; abrir para fora passa pelo líder.
- Visual oficial preto e branco (DESIGN.md).

## Deixado para quem constrói

- Nome exato das colunas e a migração (042).
- Como mostrar o Markdown com segurança (sem HTML cru).
- Limites de taxa das ferramentas novas (seguir os do MCP).
- Texto exato das descrições das ferramentas.
