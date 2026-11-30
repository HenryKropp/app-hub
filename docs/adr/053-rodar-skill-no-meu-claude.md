# 053 - Rodar skill no meu Claude (▶ com janela)

**Status:** Accepted

## Context
A skill (ADR 052) já se usa pelo Claude → Ziv. Faltava o caminho de volta:
a pessoa aperta ▶ no Ziv e o Claude Code do PC dela abre, numa janela, já
com o pedido de usar aquela skill. Desenho aprovado em 2026-11-30
(`docs/superpowers/specs/2026-11-30-ziv-chama-claude-design.md`), plano da
entrega 1 em `docs/superpowers/plans/2026-11-30-rodar-skill-no-meu-claude.md`.
Entrega 1 = só o ▶ com janela (Agente 0.7.0). Entregas 2 (acessos, "Quem
cuida", aprovação de skill) e 3 (segundo plano e Agendar) seguem pendentes.
Migração `043`.

## Decision
- **Tabela irmã `skill_runs`**, com ids tirados da mesma sequência
  (`runs_id_seq`) das execuções de app. Um só espaço de ids: a lista Minhas
  execuções mistura as duas sem colisão, e o job do Agente aponta para um id
  sem ambiguidade. A Home não mostra execuções de skill.
- **Arquivos de resultado** guardados no banco como `bytea`
  (`skill_run_files`) e **apagados após 90 dias**. Teto por execução:
  **10 MB e 100 arquivos**; o que passa disso fica só no PC
  (`kept_on_pc`) e a tela mostra o nome.
- **O texto extra do pedido vai num arquivo**
  (`.ziv/pedido-<id>.txt` na pasta), nunca na linha de comando: evita
  limite de tamanho, aspas e o texto aparecer na lista de processos. A linha
  de comando só diz para usar a skill e ler o arquivo.
- **A skill é copiada como `ziv-<slug>`** em `<pasta>\.claude\skills`. O
  prefixo evita bater com uma skill que a pessoa já tenha na pasta e deixa
  claro de onde veio.
- **O texto final vem do arquivo de sessão do Claude Code**
  (`~\.claude\projects\...\*.jsonl`), lido pelo Agente depois que a janela
  fecha. **Isso não é oficial** e o formato pode mudar: se não achar ou não
  entender, a execução termina normalmente com `text_unreadable` e os
  arquivos gerados ainda sobem. Linhas de contexto injetado pelo próprio
  Claude (meta, resumo de compactação, subagente, resultado de ferramenta,
  `<system-reminder>`) são ignoradas.
- **A janela abre com `CreateProcess`, sem os handles padrão.** O
  `os/exec` do Go liga `STARTF_USESTDHANDLES`; com isso o Claude rodou sem
  janela e sem teclado (stdin/stdout em NUL), e as escritas foram negadas
  sozinhas. Com `CreateProcess` direto, o console próprio e sem handles, a
  janela aparece e a pessoa conduz.
- **Trava da pasta:** o Agente **recusa a pasta pessoal da pessoa ou
  qualquer pasta acima dela**, e **`.claude` e `.claude.json` nunca
  sobem** (em nenhum nível da pasta). Assim as credenciais e as conversas do
  Claude não vão para o Ziv. A pasta escolhida também não pode se sobrepor a
  um app ou outra skill rodando nela. **Revisão final:** pasta dentro de
  qualquer `.claude` (ou de `~\.claude` / `CLAUDE_CONFIG_DIR`) é recusada no
  Ziv, antes de criar a execução, e de novo no Agente.
- **A skill de outra pessoa não executa nada sem a pessoa aprovar
  (revisão final, C1):** o cabeçalho do `SKILL.md` é refeito só com `name`
  (`ziv-<slug>`), `description` e `argument-hint`; `allowed-tools`, `hooks`,
  `model`, `shell` e o resto caem (no Ziv e de novo no Agente). O corpo
  fica igual. O Claude abre com `--settings .ziv/settings-<id>.json`
  contendo `{"disableSkillShellExecution": true}`, que troca os blocos
  `` !`cmd` `` por um aviso em vez de rodar. Nada em `.ziv` sobe.
- **Agente compilado com `-H=windowsgui`**: sem isso o Agente vive no
  console e morre quando o Terminal que hospeda a janela do Claude fecha.

## Consequences
- O texto final é "melhor esforço": pode faltar mesmo com a execução ok.
- O Claude Code precisa estar instalado e logado no PC (instalador nativo;
  o do Claude Desktop não fica no PATH).
- A execução depende de a pessoa estar na frente do PC e aprovar as ações.
- Execução de skill ainda não passa pela governança de skills (entrega 2).
- Ajustes adiados: linha da sessão acima de 16 MB aborta a leitura toda;
  falha de consulta na página da execução troca o conteúdo por erro.

## Teste real (Windows, 2026-11-30)
- O formato do arquivo de sessão foi confirmado em sessões reais.
- O Windows Terminal hospeda o console do Claude.
- A pessoa precisa aprovar a confiança na pasta e conduzir a janela ela
  mesma (aprovar por teclas simuladas foi barrado pelo classificador de
  segurança, e é como deve ser).
- Se o Terminal fecha cedo, pode não existir arquivo de sessão: é o caminho
  de falha suave (`text_unreadable`).
- Teste com Agente compilado como console: morreu junto com o Terminal;
  com `-H=windowsgui` passou de ponta a ponta (janela, aprovação, arquivo
  criado, texto final e arquivo recebidos, Agente vivo).
