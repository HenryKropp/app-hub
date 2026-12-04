# TASKS — Ziv (Módulo 1, piloto local)

> Registro histórico do piloto. Os estados abaixo não substituem as tarefas
> atuais do projeto. Para o estado geral em 26/10/2026, consulte o
> [README](../README.md). Em particular, não considere o fluxo Windows completo
> validado nem a execução gerenciada na nuvem entregue.

Status: Pending / In Progress / Done / Blocked

## Fase 0 — Planejamento

| Tarefa | Status | Notas |
|---|---|---|
| Ler especificação e apps de teste | Done | Pasta `8. Programação` analisada: scripts, Streamlit, desktop, agendados, `.exe`, documentos |
| PRD do Módulo 1 | Done | `docs/PRD.md` |
| Decidir onde os apps executam (Windows vs WSL) | Done | ADR 001: Hub no WSL lendo `/mnt/c`; execução pelo Agente do Ziv no Windows (ADR 004) |

## Fase 1 — Fundação

| Tarefa | Status | Notas |
|---|---|---|
| Esqueleto Go + React + Postgres local | Done | Banco `ziv-db` (antes `app-hub-db` e `kova-db`) na porta 5433; Dockerfile pronto |
| Layout base, identidade visual, navegação | Done | Estilo novo (2026-10-02): limpo e neutro como Notion/Vercel, um violeta vivo só no Rodar e no que está aberto agora; claro por padrão, com escuro; Painel e Cofre marcados "em breve" |
| Registrar apps pelo + do catálogo | Done | 2026-10-02, pedido do Henry: saiu da barra lateral; virou o botão "+ Registrar apps" ao lado da busca (só "+" no celular), só para administrador e criador. A página tem "← Catálogo" e o Catálogo fica marcado enquanto se registra |
| Configurações | Done | 2026-10-02, pedido do Henry: item no pé da barra lateral (no celular, no menu do avatar) com Meu computador e Aparência (claro, escuro, igual ao sistema). O endereço antigo `/meu-computador` leva para lá |
| Cadastro de pessoas e login simples (protótipo) | Done | ADR 003. Primeiro acesso cria o administrador; perfis admin/criador/usuário (substituídos por cargos na Etapa 2, ADR 009) |

## Fase 2 — Manifesto e registro (1.1, 1.5)

| Tarefa | Status | Notas |
|---|---|---|
| Especificar o formato do manifesto (genérico, versionado) | Done | ADR 002, `app-hub.yaml` v1 (`internal/manifest`) |
| Diagnóstico por regras | Done | `internal/scanner`; testado nos 19 apps da pasta de teste (só leitura) |
| Detecção de segredos no código | Done | Mostra arquivo e linha, nunca o valor. "Mover para o cofre" entra na Fase 6 |
| Varredura em lote de uma pasta | Done | Um app por subpasta; ignora `.venv`, `node_modules`, pastas ocultas; sugere pular pastas "Old/arquivo" |
| Tela de revisão do diagnóstico + perguntas do incerto | Done | Tela Registrar apps |
| Salvar manifesto e ficha na pasta do app | Done | Cria só `app-hub.yaml` e `FICHA.md`; recusa sobrescrever arquivo que não é do Ziv |
| Aviso de duplicado | Done | Por palavras do nome, contra o catálogo e dentro do lote |

## Roteiro de segurança e governança (2026-11-23)

Roteiro aprovado pelo Henry: `docs/superpowers/specs/2026-11-23-roteiro-seguranca.md`.
Cada fase ganha o próprio desenho antes de construir.

- [x] Fase 0: fechar furos já encontrados. Desenho `docs/superpowers/specs/2026-11-24-seguranca-fase0-design.md`, ADR 048, branch `seguranca-fase0` (2026-11-24). **No ar desde 2026-11-27** (merge 90e08c2).
  - [x] Limite de tentativas pelo endereço real (X-Real-IP só vindo do Caddy); registro de ações com IP e navegador.
  - [x] Ziv atende só em 127.0.0.1 (`LISTEN_HOST`); caixas com `--cap-drop=ALL`, `no-new-privileges`, `--pids-limit 256`; HSTS e CSP `script-src 'self'` no site.
  - [x] Código do Claude vence em 90 dias; OAuth só volta para claude.ai/claude.com/localhost (`OAUTH_REDIRECT_HOSTS` para outros).
  - [x] Desativar e reativar pessoa (Equipe); sessão cai após 7 dias sem uso; computador sem contato há 90 dias perde o acesso.
  - [x] Empresa nova escolhe "aprovações ligadas" (padrão) ou "livre para testar".
  - [x] Chave do cofre com identidade e troca (`HUB_SECRET_KEYS_OLD`, `cmd/trocarchave`).
  - [x] Atualização do Agente assinada (ed25519, chave no PC do Henry, `cmd/agentkey`); token do Agente com DPAPI.
  - [x] Cópia diária do banco cifrada (`age`, chave pública no servidor) e enviada ao bucket (`deploy/backup-banco.sh`, timer `ziv-backup`); ensaio de restauração feito.
  - [x] Checagem no GitHub (testes, govulncheck, npm audit); Go 1.27.4 corrige 14 falhas conhecidas da biblioteca padrão.
  - [x] Chave de assinatura do Agente e chave das cópias geradas em `~/.ziv-producao` (2026-11-27). Falta o Henry guardar a segunda cópia de cada.
  - [x] Bucket `ziv-copias-henry` (us-east1, retenção de 30 dias) e conta `ziv-copias` com só "Criador de objetos" (2026-11-27). Sem arquivo de chave: o Google bloqueia; a VM passa a rodar como `ziv-copias` no deploy.
  - [x] Deploy (2026-11-27); timer da cópia ligado; cron antigo e cópias em texto aberto apagados; cópia chegou ao bucket e abre com a chave do Henry.
  - [x] VM roda como `ziv-copias` (parada e religada; o IP mudou para 34.138.225.174, o DuckDNS acompanhou; `deploy-gcp.sh` usa o nome).
  - [x] Isolamento conferido de dentro de uma caixa: Ziv (8080) não responde, Postgres (5433) responde, `X-Real-IP` é sobrescrito pelo Caddy.
  - [x] Furo achado no teste e fechado: a caixa alcançava o servidor de metadados do Google e podia pegar a identidade da VM. Agora o usuário `ziv` é bloqueado (iptables) e o envio ao bucket roda como root (`ziv-backup-enviar`).
  - [ ] Postgres em `0.0.0.0:5433`: de fora já está fechado pelo firewall do Google (conferido). Publicar só para as caixas exige recriar o `ziv-db`; baixa prioridade.
  - [ ] Henry: guardar a segunda cópia de `agente-assinatura.key` e `backup-chave.txt`.
  - [ ] `--read-only` nas caixas: não testado (sem Podman nesta máquina); testar com os apps no ar antes de ligar.
  - [ ] Bibliotecas do site: sobra 1 falha alta (`undici`, via jsdom e o CLI do shadcn, que não vão para o navegador). Corrigir com versão maior do jsdom e passando o `shadcn` para `devDependencies`.
  - [ ] Testes que falham só no Windows (Podman falso, links simbólicos, tempo esgotado em 3 testes da Equipe): conferir no GitHub, que roda em Linux.
- [ ] Fase 1: quem entra. Desenho `docs/superpowers/specs/2026-11-29-seguranca-fase1-design.md`, plano `docs/superpowers/plans/2026-11-29-seguranca-fase1.md`, ADR 050, branch `seguranca-fase1` (2026-11-29). Juntada ao `main` em 2026-11-30 com as Fases 2 e 4 (testes completos passando); **no ar desde 2026-11-30** (migrações 036–041 aplicadas; SSO desligado até as chaves).
  - [x] Entrar com Microsoft ou Google (um cadastro da Ziv em cada; PKCE, state e nonce); a empresa liga o domínio dela, sem prova por DNS (quem liga primeiro fica com ele); domínios pessoais recusados.
  - [x] "Exigir" a conta da empresa: senha, esqueci e número deixam de valer para o domínio e as sessões com senha caem; quem gerencia pessoas e quem é de fora do domínio continuam com senha.
  - [x] Pessoa nova com o @ da empresa entra por convite (cargo e áreas já escolhidos) ou por pedido de entrada; identidade amarrada no primeiro login, com "soltar" pelo administrador.
  - [x] Número de 6 dígitos por e-mail depois da senha, só em navegador novo e sem prazo; sem e-mail ligado, não é pedido (aviso no Admin).
  - [x] Esqueci minha senha (link em todas as empresas do e-mail, mesma resposta sempre) e trocar a senha (derruba os outros aparelhos).
  - [x] Aparelhos conectados (cada pessoa vê e encerra; administrador desconecta alguém de tudo sem desativar); trocar o cargo derruba as sessões.
  - [x] Revisão de acessos a cada 3 meses (continua/remover, CSV para a TI, lembrete por e-mail).
  - [ ] Henry: domínio próprio + Resend (sem isso, número por e-mail e "esqueci" ficam desligados em produção).
  - [ ] Henry: registrar o app na Microsoft (Entra) e no Google Cloud e pôr as 4 chaves no `ziv.env` (passo a passo em `docs/INFRASTRUCTURE.md`). O Google só sai do modo de teste com domínio verificado.
  - [x] Deploy (2026-11-30, com o "pode" do Henry; cópia do banco feita antes).
  - [ ] Risco aceito (ADR 050): Resend configurada mas fora do ar trava a entrada por navegador novo, inclusive de administradores. Se acontecer, o Henry tira `RESEND_API_KEY` do `ziv.env` e reinicia (o número deixa de ser pedido).
  - [x] 3 testes de `TeamPage.test.tsx` falhavam: o `henry` de exemplo tinha 10 permissões e a lista tem 13. O exemplo agora usa a lista inteira (`PERMISSIONS`), corrigido em 2026-11-30.
  - [ ] Para depois: criar empresa nova estando logado só com Microsoft/Google (hoje pede a senha atual; a saída é o cadastro na entrada principal); app autenticador (TOTP), SAML e SCIM só se um cliente pedir.
- [ ] Fase 2: dados que saem (sites liberados por app com bloqueio, o que vai para a IA e painel de uso, LGPD).
  - [x] Apps acessando fora: desenho `docs/superpowers/specs/2026-11-29-apps-acessando-fora-design.md`, ADR 051, branch `seguranca-fase2-saida` (2026-11-29). **Construída, testada e juntada ao `main` (2026-11-30), sem deploy.**
    - [x] Ficha declara `sites`; risco junta código, ficha e bibliotecas conhecidas; aprovação humana libera os sites da versão.
    - [x] Lista de sites proibidos da empresa; versão com site proibido é recusada por qualquer caminho (`site_proibido`).
    - [x] Trava "Bloquear sites fora da lista": desligada nas empresas que já usam o Ziv, ligada nas novas; ligar reinicia as caixas.
    - [x] Porteiro no servidor (`cmd/porteiro`): proxy, repasse do Postgres, entrada das telas, recusa endereço interno; anotação em `app_site_use`.
    - [x] Teste de versão em rede própria; a TI escolhe se site novo espera ou passa anotado.
    - [x] Agente anota os sites no PC e barra os proibidos; encadeia no proxy da empresa; PAC não anota.
    - [x] Telas: "Sites que este app usa", Admin → Sites, sites no pedido de aprovação.
    - [x] Juntada com Fase 0 e Fase 1 (2026-11-30); migração renumerada para `041_egress.sql` (a Fase 1 usa a 040); Agente sobe para 0.6.0.
    - [x] Deploy (2026-11-30): imagem do porteiro montada, `PORTEIRO_IMAGE` com uma linha só no `ziv.env`.
    - [ ] Resto da lista da VM e dos PCs (porteiro sobe com a 1ª caixa de app) (`docs/superpowers/specs/2026-11-29-apps-acessando-fora-vm.md`), inclusive PC atrás de proxy de empresa.
  - [ ] O que vai para a IA e painel de uso.
  - [ ] LGPD.
- [ ] Fase 3: onde os dados moram (servidor no Brasil → híbrido na nuvem do cliente → Ziv inteiro no cliente).
- [ ] Fase 4: prova para a TI. Desenho `docs/superpowers/specs/2026-11-29-seguranca-fase4-design.md`, branch `seguranca-fase4` (2026-11-29), juntada ao `main` em 2026-11-30. Só documentos, em `docs/seguranca/`, conferidos contra o código do `main` (6aaf336).
  - [x] Documento de segurança (formas de instalação, caminho dos dados, criptografia, cofre, Agente, o que vai para a IA), com as marcas "existe hoje", "em construção" e "planejado".
  - [x] DPA com as cláusulas-padrão da ANPD (Res. 19/2024) e anexo para o setor financeiro (art. 17 da Res. CMN 4.893/2021). **Rascunhos, para advogado.**
  - [x] Lista de suboperadores (Google Cloud e Resend, EUA). IA: o Ziv não contrata; é do cliente (Henry, 2026-11-29).
  - [x] Questionário respondido nos 17 domínios do CAIQ v4.1 (gratuito; SIG Lite é pago).
  - [x] Plano de incidentes (aviso ao cliente em até 48 h) e políticas de segurança, acessos, desenvolvimento seguro e retenção.
  - [x] Decisões do Henry (2026-11-29): sem empresa aberta ainda; ele é o encarregado, com `privacidade@` no domínio próprio; histórico de execuções enquanto durar o contrato, registros 5 anos, cópias 30 dias, fim do contrato 30 + 60 dias.
  - [ ] Henry: advogado, empresa, domínio e e-mail `privacidade@`, ato do encarregado e substituto, regra de 30 dias no bucket, registro de incidentes, confirmações do questionário (`docs/seguranca/PENDENCIAS.md`).
  - [x] Depois do deploy das Fases 1 e 2: marcas atualizadas (2026-11-30, documento v0.2). SSO, número por e-mail e "esqueci" seguem "em construção" até domínio, Resend e cadastros.
  - [ ] Página de segurança no site (é código; depois do documento aprovado).
  - [ ] Teste de invasão, ferramenta de conformidade, ISO 27001: decisões de custo do Henry.

## Skills no Ziv (2026-11-30, ADR 052)

Desenho `docs/superpowers/specs/2026-11-30-skills-no-ziv-design.md`, plano `docs/superpowers/plans/2026-11-30-skills-no-ziv.md`, branch `skills-no-ziv`.

- [x] Tabelas (`042_skills.sql`) e regra de acesso: aparece na hora para a área; só o líder abre para fora.
- [x] Pacote da skill: `SKILL.md` com nome, só texto, teto de 100 arquivos e 10 MB, checagem de senhas, marca "tem script".
- [x] API `/api/skills…`: guardar, versões, voltar versão, arquivos, uso, pedir para abrir, acessos.
- [x] Ferramentas do Claude: `skills`, `usar_skill`, `arquivo_skill`, `guardar_skill`; `buscar` acha skills.
- [x] Telas: aba Skills, página da skill, Adicionar skill, "Skills pedindo para abrir" em Aprovações.
- [x] Merge (1559bf3) e deploy em 2026-11-30 com o OK do Henry; cópia do banco antes (`ziv-20261130-1544`).
- [x] Teste prático do Henry (2026-11-30, empresa Teste): guardou "Resumo de reunião" pelo Claude Code, viu na aba Skills, usou em outra conversa (uso anotado) e abriu para a empresa. O pedido de quem não é líder foi testado só no Ziv local.
- [x] Documento de segurança, seção 9: linha das skills.
- [ ] Próxima rodada: bloco "Quem cuida" (dono, reserva, etiquetas) e acessos na página da skill; trocar o dono; "Recusar" pedido de abrir e contar esses pedidos no número de Aprovações.
- [ ] Depois: skill como comando no Claude Code (prompts do MCP), instalar no PC pelo Agente, lista em Admin, apagar área com skills.

## Lateral e conteúdo no jeito Stripe/Linear (2026-12-01, ADR 055)

Henry: "os botões da lateral tão pequenos e o conteúdo fica muito longe da barra lateral". Comparou 4 jeitos numa página de opções e escolheu o A (Stripe/Linear).

- [x] Botões da lateral maiores (38px de altura, ícone 18px, texto 15px), lateral com 248px; conteúdo encostado à esquerda (40px da lateral, até 1280px), espaço livre fica à direita; faixa de execuções alinhada ao conteúdo.
- [x] Deploy em 2026-12-01 (produção conferida).
- [x] Olhada do Henry no navegador: aprovado (2026-12-01).

## Ziv como app instalável (PWA) (2026-12-01, ADR 054)

Henry: "fiquei pensando se não era melhor o Ziv ser um app ao invés de ser no navegador". Decidido manter o site e deixá-lo instalável.

- [x] Entrega 1: manifest por empresa, ícones oficiais, service worker que só guarda a tela "sem conexão", botão "Instalar o Ziv" (barra lateral e menu da conta) e passos do iPhone; app instalado abre em Entrar. Checado num Chromium de verdade (`e2e/instalar-app.mjs`: instalável sem erros, tela sem conexão, nada da empresa guardado).
- [x] Deploy em 2026-12-01; produção conferida (principal e Teste instaláveis, sem erros).
- [x] Teste do Henry em 2026-12-01: instalado no Windows e no iPhone (pelo Chrome), abre em tela cheia. (Na 1ª tentativa no Windows o PC deu tela azul; problema do Windows, não do Ziv: na 2ª instalou normal.)
- [x] Passos do iPhone conforme o navegador: Chrome aponta o Compartilhar na barra de endereço, Safari na barra de baixo (Henry usa Chrome no iPhone).
- [ ] Entrega 2: avisos do sistema (push). Decidir antes quais eventos merecem aviso.

## Ziv chama o Claude: rodar skill no meu Claude (decidido 2026-11-30, próxima sessão)

Henry: "a conexão Claude → Ziv já funciona; queria Ziv → Claude também: dou play no Ziv e já roda no meu Claude Code". Começar pelo desenho (brainstorming), depois plano.

- Decidido: as duas formas num desenho só. **▶ "Rodar no meu Claude"** na página da skill: o Agente abre o Claude Code numa **janela** no PC com o pedido "use a skill X do Ziv" (a pessoa vê e aprova as ações, como sempre). **Agendar skill**: o mesmo, **sem janela**, no horário marcado, com o resultado em Minhas execuções. Construir primeiro o ▶.
- Sinais das entrevistas: Renan (rotina diária no Claude: Power BI → relatório no WhatsApp); Matheus (padronizar prompts); Fernando (nem todo o administrativo tem licença de Claude: o resultado tem que chegar a quem não tem).
- [x] Desenho aprovado (2026-11-30): `docs/superpowers/specs/2026-11-30-ziv-chama-claude-design.md`. Plano da entrega 1: `docs/superpowers/plans/2026-11-30-rodar-skill-no-meu-claude.md`.
- [x] Entrega 1 (2026-11-30, ADR 053): ▶ com janela (Agente 0.7.0, execuções de skill, Minhas execuções, arquivos por 90 dias). Testada de verdade no Windows. Revisão final corrigida: cabeçalho da skill reconstruído + trava `disableSkillShellExecution` (testada no Windows), pasta dentro de `.claude` recusada, limites de lista/texto, início numa transação. No ar desde 2026-11-30. **Teste do Henry passou (2026-12-01)** na empresa Teste, execução 24, skill "Resumo de reunião": ▶ abriu a janela, o Claude gravou o resumo em Documentos do OneDrive, e depois do /exit o texto final e o arquivo chegaram à página da execução (sem os arquivos de `.claude` e `.ziv`). Observações: o Henry pediu 2 vezes até o Claude salvar (a própria skill manda pedir as anotações antes); e o conector MCP "ziv" sumiu do `.claude.json` do Windows depois da instalação do Claude nativo (recolocar).
  - Ajustes menores adiados: trava de `.claude` contornável com ponto/espaço no fim ou nome curto 8.3; um `CLAUDE.md` dentro da skill pode dar instruções ao Claude; corrida entre checar pasta ocupada e criar; upload uma-vez-por-job não atômico; servidor ainda não recusa a pasta do usuário (o Agente recusa).
- [ ] Entrega 2 (pendente): três acessos por skill, "Quem cuida", aprovação de skill e as duas regras da empresa (TI muda o prazo dos arquivos).
- [ ] Entrega 3 (pendente): rodar em segundo plano e Agendar, com o `allowed-tools` aprovado e tempo máximo.
- (Resolvido no desenho:) o que o Claude sem janela pode fazer sozinho (regra da empresa); PC precisa estar ligado; Claude Code instalado e logado; claude.ai só abrindo com o pedido escrito (confirmar se aceita); o servidor do Ziv continua sem chamar IA.

## Agente visível: ícone e desinstalar (2026-11-27, ADR 049)

- [x] Ícone perto do relógio (verde/cinza) com menu: estado, Abrir o Ziv, Conectar de novo, Sair, Desinstalar.
- [x] "Ziv Agente" em Aplicativos instalados (uma entrada por empresa); desinstalar avisa o Ziv (`POST /api/agent/goodbye`, na auditoria) e apaga só a pasta daquela empresa.
- [x] Baixar e abrir de novo reconecta um PC desconectado.
- [x] Ícone trocado do Z para o i do Ziv, com bolinha de estado (Agente 0.5.1); Henry escolheu o desenho. Bolinha vermelha quando sem conexão (0.5.2).
- [ ] Pequenos, para depois: ícone fantasma ao sair por atualização; clique em Conectar de novo antes da hora se perde; desinstalar não fecha apps abertos nem avisa no fim; `%` no caminho da pasta; voltar para 0.4.0 deixa entrada morta em Aplicativos instalados; a linha em Aplicativos instalados aparece sem ícone (o .exe não tem ícone embutido).
- [x] Desconectado no Ziv: ícone cinza e "Conectar de novo", sem abrir o navegador sozinho.
- [x] Teste do Henry no Windows (2026-11-27): atualizou para 0.5.0, ícone verde, menu, Aplicativos instalados (uma linha por empresa), desconectar → cinza, Conectar de novo → verde, desinstalar a Teste pelo Windows sem afetar a principal.

## Links externos (2026-11-17, ADR 045)

- [x] Projeto 1: link externo para artifact (código por e-mail ou aberto; mais recente ou versão fixa; prazo; Cancelar; lista no Admin; endereço `link.`). Branch `links-externos`.
- [x] Botão Compartilhar no alto da página do artifact, abrindo uma janela (pedido do Henry, 2026-11-17).
- [x] Página de fora com logo inteiro do Ziv, faixa discreta e cartão "Conheça o Ziv" (escolha do Henry, 2026-11-17).
- [x] QR Code do link na janela Compartilhar, com tela cheia (pedido do Henry, 2026-11-17).
- [x] Teste do Henry: criar link e abrir pelo celular, sem login (2026-11-17).
- [x] Teste do Henry: ver a página nova de fora e o QR Code (escanear com o celular), 2026-11-17.
- [ ] Comprar domínio próprio e configurar a Resend (`RESEND_API_KEY`, `MAIL_FROM`) para ligar o código por e-mail em produção.
- [ ] Projeto 2: link externo para output de app (um output específico, ou o output mais recente que vai mudando).
  - **Em espera (Henry, 2026-11-17):** sem caso real ainda; antes, melhorar acessos, segurança e dados. Achado para quando voltar: o Ziv não guarda os arquivos que os apps geram (ficam no PC); o caminho barato é o resultado virar versão nova de um artifact (só HTML) e reusar o link do Projeto 1.

## Governança e aprovações (2026-11-17, ADR 046)

- [x] Pedidos de aprovação com etapas: líder da área sempre, TI se a empresa ligar; o líder escolhe quem usa. Branch `governanca`.
- [x] Regra de versões da empresa (toda / só risco / só a primeira) e por item, mais rígida; afrouxar só o administrador.
- [x] "Só pelo Claude" e chaves do MCP limitadas por cargo, com lista e Cancelar no Admin.
- [x] Artifacts no mesmo fluxo; link externo só de versão aprovada.
- [x] Página Aprovações, bloco no Início, situação e histórico no app e no artifact, seção Governança no Admin.
- [x] Teste no navegador do fluxo inteiro na empresa Teste (`e2e/governanca.mjs`).
- [x] Revisão final do código e no ar (2026-11-18).
- [x] Teste no ar (2026-11-18): app novo pelo Claude esperou a líder de Research e ela aprovou. Corrigido: o ver_versao dizia "no ar" num app novo ainda sem aprovação; o pedido mostrava "sem teste" depois do teste passar.
- [ ] Resto do teste do Henry: rodar o app aprovado **passou** em 2026-12-01 (execução 25, ola.txt). Faltam recusar (precisa da Ana, líder de Research) e só pelo Claude. A versão 4 do app 21 passou e está no ar desde 2026-12-04 (as versões 2 e 3 foram canceladas).
- [ ] Aviso por e-mail aos aprovadores, depois do domínio próprio.

## Confirmar o plano de teste no chat (2026-11-18, ADR 047)

- [x] Sessões do MCP guardadas e presas à pessoa do token.
- [x] Caixa no Claude Code (enviar_versao e ver_versao); link de reserva; o site mostra "pelo Claude Code".
- [x] Revisão final e no ar (356b331).
- [x] Teste do Henry no Claude Code do Windows (fechado em 2026-12-04 pelo teste do plano em texto, sem a caixa). 2026-12-01: o conector "ziv" foi recolocado (agora por login no navegador, conexão 5). 1ª vez: a caixa apareceu e o Henry a fechou com Esc. 2ª vez: a caixa chegou, mas a chamada caiu aos 5 min, porque o canal de eventos parado cai no Claude Code. Corrigido com o sinal de vida (ADR 056). Falta refazer o teste depois do deploy.
  - Achado: a caixa aparece no terminal como uma pergunta de formulário, e o Henry não reconheceu que era ela; depois de vê-la, achou feia.
- [x] Caixa tirada (ADR 057, pedido do Henry): o Claude mostra o plano em tópicos no chat (onde roda, acessa, pula, chaves) e o link para confirmar no site.
- [x] Deploy do plano em texto (conferido em produção em 2026-12-04; o servidor é de 2026-12-01 e já traz o "Confirme aqui").
- [x] Teste do Henry do plano em texto + link **passou** (2026-12-04): versão 4 do app 21 na empresa Teste; plano em tópicos no chat, confirmado no site no PC nº 4, teste rodou e passou (no ar como versão 2 do app), e o Claude contou o resultado na mesma conversa.
  - Achado (2026-12-04, passo 1): o Claude deu só o link e resumiu o plano, que vinha no fim da resposta do `ver_versao`. Corrigido: o plano vem logo depois da situação, com a ordem de copiar sem resumir. 2ª tentativa: igual. Causa real (Ctrl+O no Claude Code): o Claude Code entrega ao Claude só a resposta em dados (JSON) quando ela existe, e o plano estava só no texto. Agora o plano vai também no campo `plano_de_teste`.
- [ ] Conferir as outras ferramentas do MCP: instruções que estão só no texto (ex.: "não confirme pela pessoa", "acompanhe com ver_versao") não chegam ao Claude no Claude Code.
  - Corrigido na página (2026-12-04, passo 2 do Henry): a página escolhia por baixo o PC do plano antigo (nº 1, desconectado) e recusava "não está ligado"; agora só usa o PC antigo se ele ainda está na lista.
  - Achado: o plano confirmado fica preso ao PC escolhido. Se esse PC for desconectado (ex.: o nº 1 em 27/11) e o plano não mudar, a versão espera "o PC de teste ligar" até falhar em 24 h. Pedir o plano de novo quando o PC do plano for revogado.
- [x] Sinal de vida nos canais do MCP (ADR 056): comentário SSE a cada 25 s.
- [ ] `TestRecordSiteUse` (internal/shared/deploy) falha nesta máquina também no main sem mudanças ("audits 2"; o porteiro local não funciona). Conferir no GitHub e corrigir.

## Prioridade atual (2026-10-01)

Pedido do Henry: **deixar o Ziv redondo com um app só (Eq. Research Files Prep) antes de registrar mais apps.** Fase 4 para apps com janela e `.exe` feita e testada de verdade (2026-09-30). Ordem combinada depois da decisão do Ziv (ADR 005):
1. ~~Atualização automática do Agente~~ Feita e testada de verdade (2026-09-30)
2. ~~**Fase 5:** histórico de mudanças no código e na ficha, e voltar atrás~~ Feita e testada de verdade no Files Prep (2026-10-01)
3. **UX em 3 etapas** (desenho: `docs/superpowers/specs/2026-10-01-etapa-1-rodar-poucos-cliques-design.md`; protótipo: `2026-10-01-prototipo-ux.html`):
   - **Etapa 1, rodar em poucos cliques:** **feita** (código 2026-10-01; telas e teste de verdade com o Henry 2026-10-02). Ficha abre na hora, Rodar no cartão, pasta lembrada, faixa de andamento, Minhas execuções
   - ~~**Estilo visual novo do zero**~~ **feito** (2026-10-02). O Henry escolheu, depois de dois sorteios, o padrão Notion/Vercel com um violeta vivo de destaque (como o verde do Spotify). Letra Geist; barra lateral clara; Rodar como botão violeta arredondado; barrinhas violeta animadas no que está aberto agora; tipos de app em etiqueta cinza. Todas as telas trocadas; no celular, menu da conta (tema e Sair) no avatar. `DESIGN.md` gravado. De quebra: o aviso "Abrindo…" às vezes ficava até 3 s junto com o cartão da execução; corrigido. Decisão em `docs/adr/008-estilo-visual-neutro-com-violeta.md`
   - **Acabamento da Etapa 1** (avaliação Impeccable do catálogo em 2026-10-02, nota 25/40; relatório em `.impeccable/critique/`): ← próxima, já no estilo novo. O Henry escolheu corrigir tudo o que foi achado, começando por "onde ficam os arquivos":
     1. ~~Onde ficam os arquivos~~ **feito** (2026-10-02): "Salva em … · trocar" no pé do cartão (nome da pasta; caminho inteiro ao passar o mouse), "Salva em …" na faixa desde o "Abrindo…", e o caminho inteiro na ficha e na janela. Janela sem pasta padrão: na 1ª vez começa vazia com "Escolher pasta…"; depois lembra
     2. ~~Faixa~~ **feito** (2026-10-02): ordena antes de cortar em 3 (erro e interrompido > terminou > sem arquivos > aberto/abrindo), então o que fica no "+N" são os apps ainda abertos; a faixa fica sempre montada como região que o leitor de tela anuncia, e os erros são alerta; "Ver e baixar" já estava legível no escuro com o estilo novo (conferido em foto)
     3. ~~Mensagens~~ **feito** (2026-10-05): "sem arquivos novos" cinza e explicado na faixa e na página da execução; erros do navegador ("Failed to fetch") e respostas 5xx viram português claro; o erro do Windows ao abrir o app vira uma frase simples (o detalhe técnico fica no `hub.log`); "Tentar de novo" no catálogo, Minhas execuções, ficha e página da execução
     4. ~~Saídas~~ **feito** (2026-10-05), sem o Parar: Cancelar na janela de rodar; "Ver" na faixa enquanto o app está aberto (não tira da faixa); depois de "Ocultar", um lembrete "N aberto oculto · Mostrar". **Parar** ficou para depois, a pedido do Henry: precisa do Agente 0.2.4 e de teste de verdade
     5. ~~Acabamento~~ **feito** (2026-10-05): busca com nome para leitor de tela, X e "Limpar busca", Esc limpa; "Fechar" em vez de "Close"; "Em breve" só para administrador e criador; catálogo vazio com texto próprio para quem só usa; link "Pular para o conteúdo"; contador "abertos agora" no plural; no celular a faixa mostra um cartão só e conta o resto. O selo "Janela", as legendas, o vermelho do título e o contador vermelho já tinham sido resolvidos pelo estilo novo (conferido em foto). Fotos: `e2e/acabamento.mjs` (só leitura)
   - **Vários apps abertos ao mesmo tempo no mesmo computador** (pedido do Henry em 2026-10-28): **código feito** (2026-10-28, ADR 012, Agente 0.3.2). O Agente abre quantos apps a pessoa quiser, desde que em pastas separadas. Pasta igual, de dentro ou de fora de uma pasta em uso é recusada, no Ziv (na hora do Rodar, com "Trocar pasta") e no Agente: "Essa pasta já está sendo usada pelo X, que está aberto agora…". Assim nenhum arquivo vai parar no app errado. Scripts podem dividir a pasta entre si, porque cada um grava na sua Execucao-N. O Parar fecha só o app escolhido. A atualização automática espera todos os apps fecharem sem impedir que outros abram nesse meio-tempo. Testes automáticos passando. Agente do Henry já atualizado sozinho para 0.3.2. **Falta:** teste de verdade com dois apps diferentes abertos juntos; espera um segundo app registrado, que o Henry quer registrar pelo Claude (Fase 2b, MCP)
   - **Parar um app aberto pelo Ziv** (pedido do Henry em 2026-10-05): **código feito** (2026-10-28, ADR 011). Agente 0.3.1 com o pedido de parar (fecha o app e o que ele abriu); botão Parar com confirmação na faixa e na página da execução; estado novo "Parada" que guarda os arquivos criados até ali; pedido ainda não aberto é só cancelado. Testes automáticos passando. **Teste de verdade no PC do Henry (2026-10-28): passou** com a Ferramenta CVM, que abre um segundo programa: os dois fecharam, a execução ficou "Parada" e o Agente seguiu ligado. Antes do teste, o Agente do Henry foi trocado pelo 0.3.1 feito aqui, porque o 0.3.0 do Replit apontava para o endereço privado do Replit e tinha perdido a conexão. **Falta:** parar um script Python de verdade (ainda não há script registrado no Ziv do Henry)
   - Ficha mais limpa (2026-10-02, pedido do Henry): quadro de 5 caixas virou uma linha discreta abaixo do resumo; entradas dizem uma vez de onde vêm ("Você preenche tudo na janela do app"); saídas sem o padrão técnico (fica no passar o mouse); pontos de atenção mostram 3 e "Ver mais N"; histórico mostra os 5 mais novos e "Ver histórico completo", com filtro em abas pequenas e ações das versões discretas; pasta sem fonte de código
   - ~~**Etapa 2, cargos, permissões e ficha editável**~~ **feita** (2026-10-05; desenho: `docs/superpowers/specs/2026-10-05-etapa-2-permissoes-e-ficha-design.md`; ADR 009). As abas Usar/Cuidar foram descartadas; a ficha ficou no desenho B:
     1. **Done:** cargos personalizáveis (Administrador, Criador, Usuário prontos) com 9 permissões; áreas com líderes e membros; acessos extras por app ou área; app aberto ou restrito (quem não vê recebe "App não encontrado"); regra única em `internal/access`; migração 007
     2. **Done:** tela Equipe (Pessoas, Áreas, Cargos); ficha no desenho B com bloco recolhido "Para quem cuida do app" e "Editar" por parte, inclusive os campos do formato v0.2 (opções, "pode marcar mais de uma", outros apps, código-fonte); registro com os mesmos editores; fotos em `e2e/etapa2.mjs` (só leitura)
     3. **Done:** correções da revisão final (2026-10-05): ninguém cadastra com cargo maior que o seu nem muda o cargo de quem tem mais; cargos da empresa toda não revelam app restrito sem "ver todos os apps"; só quem cuida do acesso troca responsável, reserva e área; acessos de app e de área não se apagam; Equipe mais clara no celular
     4. **Pending:** teste de verdade com o Henry (criar área com líder, restringir um app e conferir com um usuário de teste que ele some do catálogo)
     5. **Pending (fora desta etapa):** ~~Parar um app aberto~~ (feito e testado de verdade em 2026-10-28); visibilidade por time como conta separada; aprovação antes de publicar; código de acesso pessoal e MCP
   - Etapa 3, catálogo e primeiro uso (favoritos, filtro por área, status e "usado há…", guia do Agente): **Pending**, depois da Etapa 2
4. Rodar scripts: formulário automático e ambiente preparado sozinho
5. Ziv: ícone perto do relógio, janela própria e instalador único (etapas 2 e 3), antes de o primeiro colega entrar
6. Assinatura digital do Ziv (etapa 4), antes de vender
7. Depois: retomar a Fase 2b (teste com mais 4 apps e MCP)
8. **A decidir: apps para vários ao mesmo tempo** (dúvida do Henry, 2026-10-02). Ideia no PRD 3.3: opção "pessoal" ou "compartilhado" no manifesto; o compartilhado roda uma vez só no servidor central, com um banco de dados só e a senha no cofre. Decidir junto com "Rodar apps web" e antes do primeiro colega usar um app desses
9. **Ideia: compartilhar skills do Claude pelo Ziv** (Henry, 2026-10-26). Ver PRD 3.12. Antes de desenhar: pesquisar como publicar skills no claude.ai
10. **Ideia: gestão de gastos com IA** (Henry, 2026-10-26). Ver PRD 3.13. O nível 2 (chave centralizada no Ziv) é o que mais vale

**Para a próxima sessão (deixado em 2026-10-01, à noite):**
- Etapa 1: Hub da 8080 reiniciado em 2026-10-02 (migração 006 aplicada, `DEV_MODE=1`, registro em `backend/hub.log`). Telas conferidas com `e2e/etapa1.mjs` (só leitura; faixa e pasta lembrada simuladas): catálogo com Rodar, janela com "Lembrar esta pasta", faixa, Minhas execuções e "De todos", ficha com "salva em … · trocar", claro/escuro/celular. A barra lateral acompanha a rolagem. Sobras visuais: no celular, 3 cartões na faixa cobrem quase meia tela; o espaço embaixo da página (`pb-32`) é menor que a faixa com 3 cartões.
- Teste de verdade no Files Prep com o Henry (2026-10-02), conferido nos dados do Ziv: sem faixa ao abrir; 1ª vez pela janela com "Lembrar esta pasta" (pasta gravada); dispensar com ✕ não volta no F5; 2ª vez direto do cartão, sem janela; Rodar de novo por Minhas execuções; "terminou: 4 arquivos novos" → Ver e baixar abre a página e tira a faixa. Execuções 3 a 5 deram "sem arquivos novos" porque o app foi fechado antes de baixar algo novo (comportamento certo).
- Observar: na 1ª tentativa o ✕ sumiu com a faixa, mas a dispensa não chegou ao Ziv (não se repetiu). A faixa "sem arquivos novos" usa o ícone vermelho de alerta, que parece erro para um resultado normal.
- Seguir o fluxo: desenho → plano → implementação para a Etapa 2.
- O Agente no PC do Henry está na **0.2.3** e se atualiza sozinho. O código do Ziv também está na 0.2.3, e `dist/agent/AppHubAgente.exe` da pasta principal já é essa versão.
- Para publicar um Agente novo: subir `agentproto.Version`, rodar `scripts/build-agent.sh` e reiniciar o Ziv.
- Nunca ligar um Hub de teste (com outro banco) na porta 8080: o Agente real fala com ele e esquece a conexão.
- Ainda falta o Henry conferir a janela de pastas moderna (item da Fase 4).

## Nome novo: Ziv (2026-10-29, ADR 014)

Kova saiu no mesmo dia porque, dito em voz alta, soa como "cova". O símbolo também mudou: o "i" do nome com o pingo coral e três raios finos, como um farol.

| Tarefa | Status | Notas |
|---|---|---|
| Nome, ícone, nome desenhado e ícone da aba | Done | `lib/brand.ts`, `internal/brand`, `Logo` e `Wordmark` em `bits.tsx`; desenho no BRAND.md |
| Nomes técnicos com convivência de três gerações | Done | Escreve `ziv`, lê `kova` e `app-hub`; `kova-db` e a pasta `kova/shared` foram adotados na primeira subida (2026-10-29, conferido) |
| Agente com os textos novos | Pending | Só uma mensagem rara mudou; entra no próximo Agente publicado (subir `agentproto.Version`) |
| Checar a marca Ziv no INPI (classes 9 e 42) | Pending | Busca manual em busca.inpi.gov.br. Domínios `ziv.com`/`.com.br` têm dono; `zivhub.com`/`.com.br` estavam livres |
| Atualizar o design system publicado | Todo | Tokens, README, capa, logo e prévias do artifact |
| Renomear o repositório no GitHub e o módulo Go | Todo | Depende do Henry (Settings › Rename); depois trocar `go.mod` e imports |
| Migração forçada dos manifestos antigos e fim da convivência | Todo | Quando nenhum app registrado usar mais `kova.yaml` nem `app-hub.yaml` (ver ADR 013 e 014) |

## Nova identidade: Kova (2026-10-29, ADR 013; trocada pelo Ziv no mesmo dia)

| Tarefa | Status | Notas |
|---|---|---|
| Nome num lugar só, cores, símbolo, textos "o Kova" | Done | `lib/brand.ts`, `internal/brand`; coral só como preenchimento; `scripts/contrast-check.mjs` |
| Nomes técnicos com convivência (manifesto, lixeira, etiquetas, banco, pasta de dados) | Done | Escreve o novo, lê o antigo; `app-hub-db` e a pasta de dados são adotados na subida |

## Entrada por e-mail e Começar em 6 passos (2026-11-05, ADR 023)

| Tarefa | Status | Notas |
|---|---|---|
| Onboarding: `claude_connected` e `has_artifacts` | Done | |
| `POST /api/entry/login`: e-mail e senha em todas as empresas, menos a principal | Done | |
| `SETUP_CODE` no primeiro acesso da principal | Done | |
| Tela Entrar só com e-mail e senha; cadastro leva ao Começar | Done | |
| Começar em lista com 6 passos | Done | |
| Configurações só com o status | Done | |
| Cabeçalho maior na página inicial | Done | |
| Henry testa no servidor | Done | 2026-11-05: cadastro → Começar, Entrar só com e-mail, Configurações só status |
| Entrar com Google e Microsoft | Pending | "eventualmente" |

## Servidor 24h grátis no Google Cloud (2026-11-05, ADR 022)

| Tarefa | Status | Notas |
|---|---|---|
| Conta e máquina e2-micro (`us-east1`) | Done | A Oracle recusou o cadastro (antifraude) |
| Endereço `zivapp.duckdns.org` + HTTPS (Caddy) | Done | Subdomínios dos apps com certificado sob demanda |
| Banco `ziv-db`, serviço do Ziv, cópia diária | Done | `scripts/deploy-gcp.sh` publica versões novas |
| Henry testa: cadastro, Agente novo, rodar um app | Pending | Agente baixado do próprio site novo |
| Conector do claude.ai (MCP OAuth) no endereço novo | Pending | Etapa que dependia do deploy |
| Cópia do banco fora da máquina | Pending | Hoje fica no mesmo disco |
| `ask` do TLS só para apps existentes | Pending | Hoje aceita qualquer subdomínio |
| Conferir a fatura do Google nos primeiros dias | Pending | Deve dar zero |
| Primeiro acesso da empresa principal protegido | Done | `SETUP_CODE` no `ziv.env` (ADR 023) |

## News Scrapper no servidor do Ziv, sempre ligado (← próxima sessão, decidido em 2026-10-28)

Pedido do Henry: o objetivo é as pessoas pararem de rodar apps no PC e usarem pelo Ziv. O News Scrapper (`C:\Users\user\OneDrive - Empresa Piloto\PILOTO\5. Operacional\8. Programação\News Scrapper`) hoje é um script Python (`scraper.py`, que grava `news_data.json`, `dashboard.html` e `scraper.log` na própria pasta e lê `config.json` e `watchlist.json`) rodado a cada 5 min pela tarefa agendada "NewsScrapper", mais o `server.py`, que mostra o dashboard na porta 8080. Desenho combinado:

| Tarefa | Status | Notas |
|---|---|---|
| Modo "sempre ligado" para app compartilhado | Pending | Hoje o app dorme após 30 min sem acesso; este não pode dormir. Botão Ligar/Desligar |
| Adaptar o News Scrapper como app compartilhado | Pending | Dados em `APPHUB_DATA_DIR`; ciclo de 5 min 24/7; serve o dashboard em `PORT`; sem auto-instalação por pip nem notificações do Windows (plyer); dependências: requests, beautifulsoup4, feedparser, Pillow |
| Publicar e testar de verdade | Pending | Precisa da 8080 livre (o research-hub-v2 usa a mesma porta) e do Podman respondendo (em 2026-10-28 `podman version` estava sendo morto) |
| Henry desliga a tarefa agendada do PC | Pending | Depois de o app estar no ar |

## Teste combinado do MCP (2026-11-11)
- [x] Passo 1 "problemas": achou os 3 erros em linguagem simples. Ajuste: conferir em qual PC a execução rodou antes de dizer que a pasta foi digitada errada (C:\Users\hkrop era outro PC).
- [x] Passo 2 (E): sessão nova criou "Mostra as notícias do dia de uma empresa" (app 14 da Teste) do jeito Ziv sozinho, mensagem no padrão.
- [x] Passo 3: rodou pelo site, página boa. Passo 4: Claude rodou e conferiu sozinho.
- [x] Passo 5: app com tela de notícias no ar de primeira (meta de 1 versão atingida). Antes travou no limite de 2 apps publicados por empresa; subido para 5 (prod `SHARED_APPS_PER_COMPANY=5` e padrão no código, ADR 025).
- [ ] Ajuste pequeno: em `problemas`, dizer em qual PC a execução rodou, para o Claude não chutar "pasta digitada errada".

## Página do app em abas (2026-11-11, ADR 039)
Henry achou a página do app confusa ("abrir ou no meu computador"). Revisão e 5 opções em https://claude.ai/artifact/4qtVwxi6RjcsydxxQJMz9m; escolhida a A (abas).

| Tarefa | Status | Notas |
|---|---|---|
| Trocar Usar · Cuidar por abas (Início, Execuções, Documentação, Configurações, Servidor, Histórico) | Done | Selo de estado ao lado do nome; um botão principal; "Testar no meu computador" em Mais, explicado |
| Teste do Henry em apps reais (script e app com tela no servidor) | Done | 2026-11-11 no zivapp: Início, Documentação (editou Pontos de atenção), Mais → Testar no meu computador e selo, tudo OK |
| Ilustração da landing ainda mostra "Usar · Cuidar" | Pending | Desenho de marketing em `LandingPage.tsx`; trocar quando mexer na landing |

## Rodar pelo celular ou de outro PC (decidido 2026-11-11, depois do teste do MCP)

Decisões do Henry (ainda sem documento de projeto escrito):
- Por padrão o app roda no **servidor** (do celular, sem Agente). Só vai para o PC se marcado **"precisa do PC"**: usa pasta do PC/rede, controla o programa Excel (macros, COM, Bloomberg), outro programa do Windows/sistema interno, ou login com pessoa na tela. Excel só com .xlsx (openpyxl/pandas) roda no servidor. O Claude marca pela receita do Ziv; o Henry muda na página do app.
- App "precisa do PC": roda no **PC fixo do app** (escolhido uma vez, como no agendamento, ADR 024). PC desligado → avisa e não roda (sem fila).
- App de outra pessoa: mesma regra; "precisa do PC" roda no PC fixo do dono, resultado na pasta do dono; quem clicou vê avisos e resultado no Ziv.
- Resultado no celular: certo/errado + texto do app; execução no servidor que gerou arquivo → botão baixar; no PC o arquivo fica na pasta e o Ziv mostra onde (não sobe ao servidor).
- Decisão do cofundador: limite por execução no servidor (palpite 5 min, 256 MB), uma por vez; se não der, aumentar a máquina.
- [ ] 1. Rodar no servidor pelo celular (marca "precisa do PC" + execução no servidor + resultado) — resolve "ver notícias"
- [ ] 2. PC fixo por app + Rodar à distância pelo Agente — resolve "baixar relatórios"
- [ ] 3. Baixar o arquivo gerado no servidor
- Próximo passo: escrever o design do projeto 1 em docs/superpowers/specs/, revisor, aprovação, plano.

## Fase 2b — Claude conectado ao Ziv (MCP, 3.11)

Desenho aprovado pelo Henry em 2026-11-04 (`docs/superpowers/specs/2026-11-04-mcp-design.md`). A ordem mudou: primeiro conectar, achar, rodar e publicar; depois registrar, criar e agendar.

### Próximo — Claude entender e usar o Ziv ("jeito Ziv")

Plano aprovado em 2026-11-11, a construir: `docs/superpowers/specs/2026-11-11-mcp-jeito-ziv-plano.md`. A apresentação nova, a receita "como fazer app para o Ziv", o passo "adaptar" no registro, o jeito Ziv de falar (dicionário, respostas prontas, ficha padrão, guia de escolha) e o teste numa sessão nova.

| Tarefa | Status | Notas |
|---|---|---|
| F0 Estabilidade | Done | 2026-11-11 (ADR 034). O servidor não caiu: memória sobrando, Ziv ligado sem reinício, e os ECONNREFUSED nunca chegaram ao servidor (rede do PC). Achados extras: Playwright no app com tela falha sem `libatomic` (receita automática sem navegador); imagens antigas iguais (mesmo ID, várias tags) não são apagadas (`rmi` por ID recusa) |
| F1 Publicar sem ficar no escuro | Done | 2026-11-11 (ADR 034): o Ziv percebe em segundos que o programa morreu (código e tempo); falha traz o fim do log com senhas apagadas e diz se a anterior está de fato no ar; etapa e tempo enquanto publica; `ver_app` com `no_ar`/`versao_no_ar`/`ultima_publicacao`; ferramenta `ver_log_app`. **Falta:** deploy no servidor e teste do Henry |
| Limpeza de imagens com várias tags | Done | 2026-11-11: apaga primeiro pela tag da implantação e depois pelo ID (podman recusa apagar por ID uma imagem com duas tags; conferido). As imagens que já sobraram no servidor pedem limpeza cuidadosa, só das implantações aposentadas (não usar `prune -a`: apagaria a imagem guardada para voltar à versão anterior) |
| F1 resto: `ver_app_no_ar` (GET como a pessoa) | Pending | Revisar segurança: só leitura, só apps que a pessoa vê |
| F2 Chaves sem falso positivo | Done | 2026-11-11, ADR 035: leitura com padrão é opcional, constante não é chave, lista refeita a cada versão, `keys` vale para app com tela, `enviar_chaves` ignora nome que o código não lê, `apagar_chave` com confirmação. Adiado: "não é chave, ignorar" no cofre |
| F3a `problemas` | Done | 2026-11-11, ADR 036: execução com erro, agenda pausada/pulada, app com tela fora do ar, publicação que falhou, ajuste faltando; só leitura, como a pessoa |
| A+B Apresentação nova + `receita_app_ziv` | Done | 2026-11-11, ADR 037 |
| C Passo "adaptar" no protocolo | Done | 2026-11-11, ADR 037: detectar padrões errados, mudar só com OK, testar numa cópia (F4b) |
| D Jeito Ziv de falar (`mensagem_para_pessoa`, teste de palavras, ficha padrão, guia de escolha) | Done | 2026-11-11, ADR 037 |
| E Teste de verdade numa sessão nova | Pending | No teste final com o Henry |
| F4 app com tela: conferir um texto na página antes de trocar de versão | Done | 2026-11-11, ADR 038: `check_text` na ficha, `conferir_texto` no MCP; não serve para Streamlit |
| F4 resto: "como testar" de scripts (entradas de exemplo + ensaio), campo no site, vigia periódica | Pending | Ver plano, adendo 3 |

### Etapa 1 — conectar, achar, rodar e publicar artifacts (ADR 021)

| Tarefa | Status | Notas |
|---|---|---|
| Conexões, códigos pessoais e origem "pelo Claude" | Done | Migração 019; `mcp_connections` só com hash; `runs.origin` |
| Endereço `/mcp` por empresa, com chave obrigatória | Done | SDK oficial em Go; `callAPI` limitado a 11 rotas; `Cache-Control: no-store` |
| OAuth 2.1 para o claude.ai e o app do Claude | Done | DCR, PKCE S256, chave de renovação troca a cada uso; descoberta por empresa com sufixo de caminho; limite por endereço |
| Ferramentas: buscar, ver app/artifact, rodar, ver execução (espera 30 s), minhas execuções, publicar artifact, guia de visual | Done | Rodar e publicar gravam auditoria `mcp.request.*`; nada de segredos nas respostas |
| Tela Conectar o Claude e confirmação de acesso | Done | Em Configurações (`#claude`), passo opcional em Começar; aviso quando o destino não é do Claude; selo "pelo Claude" |
| Teste real com o Claude Code | Done | 2026-11-04: `claude mcp add` na empresa Teste, conectado, `buscar` devolveu os 7 apps |
| Teste com as mãos do Henry | Done | 2026-11-04 na empresa Teste: código gerado, Claude Code listou os apps, rodou o Olá Ziv (agora pergunta a pasta antes de rodar, pedido do Henry), publicou o artifact "Calculadora de Fita" pelo Claude, e cancelar cortou o acesso. O claude.ai fica para depois de publicar |
| Recusa por senhas no código diz onde | Done | 2026-11-09: a recusa (bloqueio ou confirmação) traz arquivo, linha e nome de cada trecho, nunca o valor, para o Claude corrigir. Antes vinha só a quantidade e o Claude tentava às cegas |
| Cofre do app (chaves de scripts) | Done | 2026-11-09, ADR 027. Cada script declara `keys` na ficha; dono ou administrador preenche, mostra (registrado), troca e apaga na parte "Cofre"; o Agente 0.3.4 pega as chaves uma vez por execução e entrega só ao script. Pelo Claude: `keys` no registro e link `#chaves`. Desde 2026-11-09 a parte Cofre aparece em todo script e o dono adiciona chaves pelo site ("Adicionar chave": nome + valor); o item "Cofre em breve" saiu do menu |
| Cofre também nos apps de navegador | Done | 2026-11-09 (ADR 028): Cofre em todo app que roda; mesma linha de `app_config` das Configurações (vale no PC e na versão 24h, com aviso de reiniciar); app com tela abre no computador pelo Agente 0.3.5 com as chaves; MCP `enviar_chaves` manda o `.env` direto ao Ziv sem passar pela conversa. No ar e testado pelo Henry em 2026-11-09 com o app `ziv-exemplo-cofre`: cofre pelo Claude, versão 24h, "No meu computador" (127.0.0.1, chaves e pasta) e Parar |
| Teste no claude.ai | Pending | Só depois de o Ziv estar publicado na internet |
| Pendências pequenas do MCP | Pending | Sem detecção de reuso da chave de renovação; parâmetro `resource` ignorado; `ver_app` carrega o catálogo inteiro; sem teste de concorrência do código OAuth; erro ao atualizar "último uso" dá 500; clientes OAuth cadastrados nunca são limpos; quando o Ziv ganhar "desativar pessoa", é preciso revogar as `mcp_connections` dela, e `mcpConnection`, a chave de renovação e o código de acesso precisam checar que a pessoa está ativa (hoje só apagar a pessoa corta o acesso) |

### Etapa 2 — registrar apps prontos

| Tarefa | Status | Notas |
|---|---|---|
| Protocolo de registro pelo Claude | Done | `docs/PROTOCOLO-REGISTRO.md` v0.3 aponta para o texto do MCP (`formato_do_app`, `mcp_protocolo.md`) |
| Teste local do protocolo em 4 apps da Empresa Piloto | In Progress | Rodada 1 (Eq. Research Files Prep, app extra) aprovada. Faltam: Python Rentabilidade fundos, Research Platform, transcritor-calls, CVM Downloader (decidir aí a relação com o Files Prep) |
| Formato v0.2 do manifesto | Done | Origem `window`, `multiple`, `depends_on`, `build`, todos opcionais; comando `cmd/validate-manifest` para validar rascunhos |
| Tela de revisão: mostrar/editar `depends_on`, `build` e várias escolhas | Done | Etapa 2 (2026-10-05): a tela de registro usa os mesmos editores da ficha |
| Ferramentas de registrar pelo Claude | Done | 2026-11-06, no ar desde 2026-11-09 (merge 07223cc), ADR 026. O Claude Code lê a pasta no PC, a pessoa confere na conversa, e o código vai por um endereço de uso único (`preparar_envio`). `formato_do_app` traz o protocolo, `registrar_app` registra scripts e apps com tela, ou manda uma versão nova de um app com código guardado. `publicar_app_com_tela` põe o app no ar como o botão Publicar. Valores de chaves só pelo site; versões "Código enviado · pelo Claude" no histórico |
| Teste com as mãos do Henry (5 cenários do desenho, §6) | In Progress | 2026-11-09: Streamlit no link próprio e atualizar passaram. Na empresa Teste: script novo e rodar; versão 2 sem app duplicado; pasta com dois programas; Streamlit no link próprio e atualizar; pasta com `.env` |

### Etapa 3 — criar apps para o Ziv · Etapa 4 — agendar

| Tarefa | Status | Notas |
|---|---|---|
| Criar apps com `ziv.yaml` pronto | Pending | Depois da Etapa 2 |
| Agendamento no Ziv | Done | Entrega 1 em 2026-11-06 (ADR 024); ver "Agendar apps" |
| Ferramentas de agendar pelo Claude | Pending | Depois do agendamento no Ziv |

## Fase 3 — Catálogo e ficha (1.2, 1.4)

| Tarefa | Status | Notas |
|---|---|---|
| Catálogo em cartões com busca e filtro por área/status | In Progress | Cartões, busca simples e botão Rodar no cartão prontos (Etapa 1 da UX); faltam filtros por área/status (Etapa 3) |
| Favoritos por pessoa | Pending | |
| Ficha do app (visualização e edição) | Done | Etapa 2 (2026-10-05): desenho B, "Editar" por parte, grava `app-hub.yaml` e `FICHA.md` e registra no histórico |

## Fase 4 — Execução (1.3), feature central

| Tarefa | Status | Notas |
|---|---|---|
| Agente do Ziv no Windows (instalar, conectar, ligar com o Windows) | Done | ADR 004. `scripts/build-agent.sh`; Meu computador e Conectar. Testado de verdade em 2026-09-30 (A-HKROPP01) |
| Rodar app com janela/`.exe` pelo Agente, com pasta escolhida | Done | Padrão: pasta do app; outra pasta: cópia temporária do `.exe`. Eq. Research Files Prep rodado de verdade em 2026-09-30 na pasta do app. Janela de pastas moderna (Agente 0.1.1): falta o Henry conferir |
| Resultados agrupados pelo manifesto | Done | Arquivos novos ou alterados; grupos pelas `outputs` + "Outros arquivos". Padrões aceitam `**`; grupos calculados pela ficha atual. Ficha do Files Prep corrigida após o 1º teste (`*/*/**/*.pdf`, `*_secoes.pdf`) |
| Baixar resultados pelo Agente (arquivo e .zip) | Done | Sob demanda; só arquivos da execução. Um arquivo, grupo inteiro, ou arquivos marcados ("Baixar selecionados", pedido do Henry). Erros viram página legível |
| Atualização automática do Agente | Done | 2026-09-30, testada no PC do Henry (0.2.0 → 0.2.1 sozinho; 0.2.2 com defeito voltou 3 vezes e o Ziv parou; 0.2.3 entrou). Para publicar: subir `agentproto.Version`, rodar `scripts/build-agent.sh` e reiniciar o Ziv. Sem número novo, nada atualiza. A 0.1.x precisa de uma última instalação manual |
| Ziv: ícone, janela própria e instalador único (B) | Pending | Decidido na ADR 005 (2026-09-30): o Agente vira o Ziv, mostrando as mesmas telas do site numa janela, com o Ziv sempre num servidor central. Etapas 2 e 3, antes do primeiro colega |
| Assinatura digital do Ziv | Pending | Etapa 4, antes de vender (certificado pago) |
| Pendências menores da atualização automática | Pending | "Atualizando…" aparece enquanto o Agente espera um app fechar (pode durar horas); espera pelo app não é cancelada se o Agente fechar; uma execução nova pode passar na frente da atualização; `install()` chama `/quit` sem limite de tempo; poucos testes para falha ao abrir a versão nova e para download 404/401; uma atualização bem-sucedida antiga pode virar "falha" se outra entrar em menos de 10 min (só histórico) |
| Pendências menores da revisão da Fase 4 | Pending | Cópia do `.exe` que sobra bloqueia a próxima execução; `entrypoint` com subpasta; pasta sem permissão interrompe a leitura; nomes com `..`; trava rara no download; trava de instância única por porta TCP; erro de uma consulta fica na tela; espera de 5 min na janela de pastas se o Agente caiu; apps em pasta do WSL; limpeza de pedidos de conexão vencidos |
| Registro das execuções | Done | Quem, quando, duração, pasta, computador, versão do app (data e tamanho do `.exe`); Interrompida quando o Agente reinicia ou o computador não responde |
| Executor genérico isolado da pasta original | Pending | Para scripts: roda numa cópia de trabalho; coleta arquivos novos como saídas |
| Ambiente reproduzível por app | Pending | Versão da linguagem e bibliotecas fixadas, preparado na 1ª vez |
| Formulário automático a partir do manifesto | Pending | Arquivo, data, número, texto, lista |
| Progresso ao vivo e resultado (texto, tabela, downloads) | Pending | |
| Apps web: subir e abrir; desktop/executável: abrir | Pending | |
| Repetir execução | In Progress | Apps com janela: **Rodar de novo** na mesma pasta, em Minhas execuções e na página da execução (Etapa 1 da UX). Scripts: falta repetir com as mesmas entradas |
| Rodar em poucos cliques (Etapa 1 da UX) | Done | Feito: Rodar no cartão, pasta lembrada por pessoa e app ("Lembrar esta pasta"), faixa de andamento embaixo (sobrevive a recarregar), Minhas execuções (50 por vez, "De todos" para admin), ficha abre sem esperar a pasta (ADR 007). Telas e teste de verdade com o Henry feitos em 2026-10-02 |

## Fase 5 — Versões (1.6)

| Tarefa | Status | Notas |
|---|---|---|
| Versão 1 no registro + detecção de mudança na pasta | Done | Versão 1 na primeira conferência; conferência ao abrir a ficha e o histórico, antes de rodar e ao publicar. ADR 006 |
| Histórico, comparação e voltar atrás | Done | Página da versão (O que mudou / Como estava); voltar com prévia, versão de segurança e lixeira. Testado de verdade no Files Prep (2026-10-01) |
| Histórico de mudanças na ficha | Done | Campo por campo, só registrado (não se restaura) |
| Linha do tempo única: código + ficha + execuções | Done | Seção Histórico na ficha, com filtro e "Carregar mais"; execução mostra a versão usada |
| Sobras da Fase 5 | Pending | Manifesto do Files Prep não lista os `.zip` que o app baixa (entram no histórico como binários); limpar versões antigas; página da versão: respostas fora de ordem ao trocar de versão, erro esconde a página inteira, sem teste de quem vê Descrever/Voltar; leitura travada do OneDrive dentro da trava do app pode segurar a ficha; erro ao gravar a versão depois de voltar devolve um erro genérico; a máscara de chaves esconde um pouco a mais (ex.: `token = settings.TOKEN`); um arquivo que some no meio da conferência faz a conferência falhar; duas restaurações no mesmo segundo usam a mesma lixeira; a primeira conferência lê todos os arquivos, inclusive os que estão só na nuvem |

## Fase 6 — Acesso e cofre (1.7)

| Tarefa | Status | Notas |
|---|---|---|
| Empresa e times (time = área; pessoa em uma empresa só) | In Progress | Áreas com líderes e membros feitas na Etapa 2 (ADR 009). Falta a empresa como conta, vários times com configurações próprias, limites e aprovação antes de publicar |
| Permissões por app (usar / editar) | Done | Etapa 2 (2026-10-05, ADR 009): cargos, líderes de área, acessos extras e app restrito. Parar um app aberto: feito e testado de verdade em 2026-10-28 (Agente 0.3.1) |
| Arquivos de senhas (`.env`) fora do histórico de versões | Done | 2026-10-26 (ADR 006). Migração 010 limpou as versões já guardadas |
| Cofre local criptografado + injeção na execução | Pending | Hoje as senhas dos apps que rodam no computador ficam no `.env` da pasta. Os scripts importados pelo navegador guardam seus arquivos no Ziv (`script_sources`) |
| Registro de uso de chaves | Pending | |

## Fase 7 — Saúde, continuidade e painel (1.8, 1.9, 1.10)

| Tarefa | Status | Notas |
|---|---|---|
| Status por app a partir das execuções | Pending | |
| Responsável/reserva obrigatórios + lista de apps em risco | Pending | |
| Painel: inventário, uso, risco | Pending | |

## Fase 8 — IA

| Tarefa | Status | Notas |
|---|---|---|
| Configurar chave da Claude API | Blocked | Decisão adiada pelo Henry |
| Diagnóstico e ficha escritos por IA | Pending | Resolvido pelo MCP (Fase 2b) para o registro; dentro do Ziv ainda depende da chave |
| Explicação de erros em português | Blocked | Depende da chave |
| Busca em linguagem natural, "pergunte ao app" | Blocked | Depende da chave |

## Fase 9 — MCP completo

| Tarefa | Status | Notas |
|---|---|---|
| MCP: criar app do zero, rodar, ler saúde, usar cofre | Pending | Depois das Fases 4–7; registro já coberto na Fase 2b |

## Apps compartilhados (2026-10-06, ADR 010)


| Tarefa | Status | Notas |
|---|---|---|
| Tasks 1 a 18 (manifesto, cofre, motor Podman, bancos por app, receitas, checagem, implantação, porteiro, vigia, API da ficha, uso e custo, catálogo, parte "Compartilhado" da ficha, página Servidor e gastos) | Done | Juntado à versão principal (`main`) em 2026-10-26, com todos os testes passando |
| Task 19: ADR 010, PRD, TASKS, INFRASTRUCTURE e script de fotos (`e2e/compartilhados.mjs`) | Done | As fotos só rodam depois que o Henry reiniciar o Ziv com o código novo |
| Teste de ponta a ponta com o Podman de verdade (2026-10-07, num Hub de teste separado) | Done | 12 de 12 passos passaram. Os 5 defeitos achados foram corrigidos: parada do app levava 10 s (o app não recebia o sinal de parar), o vigia religava depois de uma só checagem de saúde que falhava (agora pede 2 seguidas e confere de novo antes de religar), disco "usado" contava os blocos reservados, `PUT /api/server/cost` com corpo errado gravava zero, e a resposta de `POST /api/apps` vinha sem permissões nem versão |
| Cópias dos bancos criptografadas (2026-10-26) | Done | Com a chave do cofre, em pedaços autenticados; as cópias antigas são criptografadas quando o Ziv liga. Restaurar lê as duas. "Baixar" entrega a cópia já aberta (`pg_restore` lê); cópia danificada dá aviso em vez de arquivo quebrado |
| Task 19: teste de verdade com o Henry (Streamlit de exemplo, testar, publicar, descansar, voltar versão, custo, checagem do Sistema Empresa Piloto V2) | Pending | Um passo por vez, conferindo pelos dados do Ziv |

### Depois
- Subir na nuvem (por último).
- Revisão de 2026-10-26, itens pequenos: o resumo das versões antigas ainda pode citar nomes como `.env.local` (o conteúdo já saiu); amarrar cada cópia ao seu app (identificador no cabeçalho); criptografar também arquivos `.dump` soltos na pasta sem registro no banco.
- A montagem da caixa ainda copia o `.env` da pasta para dentro da imagem. Tirar, e a checagem pedir que as senhas passem pelas configurações do app (cofre).
- Sistema Empresa Piloto V2 para a equipe (antes, só a checagem).
- Linha "Versão nova pronta para publicar" na ficha (spec 4.3).
- Nome da versão no ar montado a partir da pasta publicada (hoje vem do número da implantação).
- Cofre: amarrar cada segredo ao seu app (dados associados por app) e permitir trocar a chave (`HUB_SECRET_KEY`).
- Uso do computador (`hostinfo`) fora do Linux: hoje a página Servidor e gastos mostra zero em outros sistemas.
- Fotos do porteiro (páginas "acordando", "entre de novo", "teste encerrado") no script `e2e/compartilhados.mjs`.
- Rodar os testes com `-race` num computador com `gcc`.
- Pequenas sobras guardadas na revisão (baixa prioridade):
  - Motor: `Fake` com `sync.Mutex` sobrando; `Inspect`/`Logs`/`Exec` aceitam caixa desconhecida; "no such image" vira "não encontrado"; motor fora do ar soma até 10 s por comando.
  - Bancos: testes do `appdb` mais firmes (erros ignorados, sem teste de senha errada); `Fake` aceitar só nomes válidos; bancos de teste também trancados; `LockDown` tira `CONNECT` de `PUBLIC` no banco do Ziv a cada início (avisar o Henry).
  - Receitas e checagem: subpasta no módulo (`src/app.py`), imports separados por vírgula, `requirements.txt` com comentários, `process.env["X"]`, arquivos acima de 1 MB ignorados sem aviso, porta 0 sem `EXPOSE`.
  - Montagem: `.dockerignore` simples (sem `**`); `Wait` pode passar do tempo em até 5 s.
  - Implantação: "Voltar para a anterior" não marca acesso (pode descansar logo); `Unshare` ignora erros ao remover caixa e imagem (registrar); `deploy.go` grande (separar); imagens de montagens que falharam ficam para trás.
  - Porteiro: `stripCookie` também tirar `hub_session`; vigia de WebSocket com tempo-limite; "fail closed" contar do primeiro erro; testes de não acordar em pedido cancelado e da página de teste encerrado.
  - Vigia: app que caiu depois de "Ligar" manual não é tentado de novo.
  - Telas: "Abrir" aparece também para app parado ou que caiu; ficha guarda informação velha sem avisar quando um GET falha depois; quem só vê o app recebe erro em vez da linha com "Abrir" se a primeira leitura falha; `hostinfo` com erro dá custo zero sem aviso (falta `host_ok`); testes de permissão e de "Ligar" na página Servidor e gastos.

## Portal multiempresa — correções da revisão (2026-11-03, ADR 015)

| Tarefa | Status | Notas |
|---|---|---|
| Apps compartilhados de volta na empresa principal | Done | Desligados nas outras empresas até ficarem por empresa |
| Limite de login por conta (não por rede) | Done | 10 senhas erradas por e-mail; 300 tentativas por endereço |
| Cadastro: endereços reservados, teto e cota diária | Done | `RESERVED_COMPANY_SLUGS`, `COMPANY_LIMIT`, `COMPANY_SIGNUPS_PER_DAY` |
| Apps em uso aprovados uma vez (migração 015) | Done | Conferido no banco local: o app da Empresa Piloto ficou aprovado |
| Deploy do Replit e empresas criadas em outra cópia do servidor | Done | Confirmar na primeira publicação |
| Teste de credencial um por vez; auditoria sem anônimos | Done | |
| Testes das telas estáveis (304/304) | Done | |
| Cadastro sem campo de endereço | Done | O servidor gera o endereço do nome da empresa; se já existe ou é reservado, usa o próximo número (`horizonte-2`) |
| Confirmação de e-mail no cadastro | Pending | Precisa de SMTP |
| Limite de login compartilhado entre cópias do servidor | Pending | Hoje é por cópia |
| Apps compartilhados por empresa | In Progress | Código feito em 2026-11-06 na branch `etapa-2-registrar`: nomes de containers, redes, bancos e pastas por empresa; endereço `app.empresa.dominio`; chave liga/desliga por empresa no Admin da principal. Falta: Caddy com os endereços por empresa, ADR 025, deploy e conferir o isolamento na VM |

## Agente sem atrito (2026-11-03, ADR 016)

| Tarefa | Status | Notas |
|---|---|---|
| Agente das empresas em um EXE só, com o endereço dentro | Done | Sem ZIP; `ZivAgente-<empresa>.exe` |
| Tela "Conecte seu computador" logo após o cadastro | Done | `/instalar-agente`; acompanha a conexão ao vivo; dá para pular |
| Aviso de computador desconectado (faixa + diálogo no Rodar) | Done | "Sem o Agente, não será possível rodar os apps do catálogo." |
| Começar sem a etapa do nome da empresa | Done | 4 etapas |
| Teste no Windows do EXE com endereço dentro | Pending | Precisa recompilar o Agente |

## Aba Admin no lugar de Segurança (2026-11-03, ADR 017)

| Tarefa | Status | Notas |
|---|---|---|
| Letras do app um pouco menores | Done | Base de 15px |
| Painel Admin: apps por área com uso e situação, computadores, quem mais usa, atividade | Done | `/admin`, `GET /api/admin/overview` |
| Aprovar / suspender / reativar na página do app | Done | `PUT /api/apps/{id}/control`; quem não administra vê só o motivo |
| Controles da empresa: pausar todos, exigir aprovação, apagar histórico | Done | No fim do Admin |
| Aba Segurança removida (`/seguranca` leva ao Admin) | Done | Classificação, domínios e exportação ficam só no servidor |
| Cofre de credenciais escondido | Pending | Volta quando a chave `CREDENTIAL_VAULT_KEYRING` for configurada e um app precisar |
| "Bloquear segredos embutidos" não tem efeito | Pending | A opção é salva mas nada a usa; decidir se implementa ou remove |

## Teste com os apps de teste e tipos de arquivo aceitos (2026-11-03)

| Tarefa | Status | Notas |
|---|---|---|
| Teste manual dos 7 apps de teste na empresa Teste | Done | Conexão, rodar, suspensão, erro, Parar, número, data e arquivo ok no Windows |
| Tipos de arquivo aceitos por campo de arquivo (`accept`) | Done | A janela de escolha filtra; o Ziv recusa outros tipos no navegador e no servidor; aparece na ficha |
| Contador de palavras recusa PDF, Word e Excel | Done | `exemplos/apps-de-teste`; o importador já envia `accept` |
| Python no Windows quebrava ao escrever ✓, emoji ou letras fora do cp1252 | Done | Agente 0.3.3 usa `PYTHONIOENCODING=utf-8`; o registro `.apphub-console.txt` sai em UTF-8 |
| Atualização automática do Agente de uma empresa (`/w/<empresa>`) falhava e voltava atrás | Done | O Ziv mandava o EXE sem o endereço da empresa; agora a atualização leva o mesmo final de arquivo do download. Testado no Windows: 0.3.2 → 0.3.3 em 5 s |
| Ao reabrir um app importado depois de o PC reiniciar, duas leituras ao mesmo tempo recriam a pasta e uma dá erro | Pending | Visto no log (`restore imported working copy`); some na segunda leitura; corrigir com trava |
| Nome da subpasta de resultados ("Execucao-N") | Pending | Henry: depende de cada app; nada decidido |
| Botão Baixar na faixa de andamento | Done | Quando o app termina com arquivos, a faixa mostra "Baixar" (1 arquivo, vem ele mesmo) ou "Baixar tudo" (vários, num .zip), além de "Ver arquivos". Rota `GET /api/runs/{id}/download`. Traz só o resultado: o registro do console (`.apphub-console.txt`) fica de fora, a não ser que seja o único arquivo |

## Artifacts (2026-11-03, ADR 018)

| Tarefa | Status | Notas |
|---|---|---|
| Artifacts: link ou arquivo `.html`, etiquetas, busca, versões, acesso como nos apps, sem aprovação | Done | `/artifacts`; HTML numa caixa isolada; conferência visual em `e2e/artifacts.mjs` |
| "Exigir aprovação" começa desligado em empresa nova | Done | Empresas que já existiam mantêm a opção |
| Aba Home | Done | Ver a seção "Home" abaixo (ADR 019) |
| Correções da revisão final: prévia recarrega na versão nova, acessos de área técnicos/execuções não alcançam artifacts, "Editar quem cuida" (responsável, reserva, área), busca no celular, trava na versão nova | Done | 2026-11-03 |
| Link que aceita frame aparece dentro da página; link do Claude sugere subir o HTML | Done | 2026-11-03, pedido do Henry após o teste; `artifact_versions.embeddable` (migração 017) |
| Publicar artifact pelo MCP | Done | 2026-11-04, Etapa 1 do MCP (ADR 021) |
| Pendências pequenas dos Artifacts | Pending | Sem teste de que empresa antiga mantém a aprovação; grant de restaurar e `see_tech_any_app` sem teste; lista de artifacts duplica `artifactRef`; PUT troca resumo e etiquetas (o front manda a ficha toda); URL do link sem limite de tamanho; permissão duplicada dá 500; blobs órfãos em `code_blobs` nunca limpos; sem teste de `setArtifactGrants`; dicas e ARIA das abas da tela nova; página não reinicia ao trocar de `:id`; sem teste de editar Sobre, rolar para `#acesso` e apagar |

## Home (2026-11-04, ADR 019)

| Tarefa | Status | Notas |
|---|---|---|
| Favoritos e registro de aberturas de artifacts | Done | Migração 018 (`favorites`, `artifact_opens`); `PUT/DELETE /api/favorites/{kind}/{id}`; abertura registrada no máximo a cada 30 min |
| `GET /api/home` (Meu dia): atenção, favoritos, recentes, últimas execuções | Done | Tudo passa pela checagem de acesso; favorito que virou restrito ou foi apagado some sem erro |
| Home esconde execuções de apps que a pessoa não vê | Done | Correção da revisão da tarefa 2 |
| `GET /api/home/team` (Meu time) | Done | Administrador = empresa toda; líder = soma das áreas; os demais recebem 404 |
| Estrela de favorito e catálogo em `/apps` | Done | `/` passa a ser a Home; "Apps" fica marcado em `/apps` e `/apps/:id` |
| Página Home: Meu dia e Meu time | Done | Partes vazias somem, menos "Favoritos" |
| Conferência visual e documentação | Done | `e2e/home.mjs` (claro, escuro, celular 390 px, pessoa sem nada); PRD 3.15; ADR 019 |
| "Apps e artifacts sem responsável ativo" em Pendências de gestão | Pending | Volta quando existir "desativar pessoa" |

## Visual preto e branco (2026-11-04, ADR 020)

| Tarefa | Status | Notas |
|---|---|---|
| Tokens neutros do `DESIGN.md` de volta; coral só em Rodar, "+ Registrar apps", marca da navegação ativa, seleção e indicadores ao vivo | Done | Revertida a deriva creme/petróleo de 2026-10-30 (commit 942c2d9) |
| Páginas públicas no visual neutro com `AuthLayout` | Done | `/boas-vindas`, `/entrar`, `/cadastre-se`, `/acesso`, `/convite`; catálogo de exemplo honesto, sem produto falso |
| Palavras simples ("Hub" vira "Ziv", "Escolher arquivos", "Endereço da empresa no Ziv") | Done | |
| Erros com próximo passo (Conectar e mensagem geral) | Done | "Algo deu errado. Tente de novo; se continuar, avise quem administra o Ziv." |
| Conferência visual | Done | `e2e/visual-neutro.mjs` (somente leitura; 1440 e 390 px; claro e escuro em Home, Apps e Entrar); sem defeito novo |
| Banners demais e faixa de execução velha | Pending | Crítica de 2026-11-04 (22/40): empilham no topo e no rodapé |
| Fonte base 14px e Home mais limpa | Done | Linhas compactas em vez de cartões; Home em duas colunas (favoritos e recentes; últimas execuções); avisos do mesmo computador aparecem uma vez e o de computador desconectado some quando a faixa do topo já avisa; "O que estão criando" e pendências mostram 5 |
| Home sem botão Rodar | Pending | Favoritos e recentes só abrem a ficha |
| Nomes duplicados no catálogo | Pending | |
| Tela Admin muito longa | Pending | |
| Botão de voltar versão | Pending | Hoje a volta de versão está escondida |

## Texto da landing page (2026-11-06)

| Tarefa | Status | Notas |
|---|---|---|
| Abertura falando do risco: "As ferramentas que sua equipe cria com IA viram ferramentas da empresa." | Done | Público principal: dono/sócio |
| Parte de baixo em 4 passos com telas de exemplo (ficha, Rodar, versões, documentos) | Done | Substitui os 5 blocos de texto; exemplos marcados como ilustrativos |
| Botões "Criar o espaço da empresa" e aviso para convidados usarem Entrar | Done | Evita que um convidado crie uma segunda empresa |
| Fontes menores, avisos em 12 px, margem de 16 px no celular | Done | Crítica impeccable + ux-copy: 23/32 |
| Passo próprio para o sócio ("Você sabe o que existe e quem cuida") | Pending | Sugerido na crítica; Henry não escolheu nesta rodada |

## Agendar apps (2026-11-06, ADR 024)

| Tarefa | Status | Notas |
|---|---|---|
| Tabela de agendamentos, status Perdida e origem "agendada" | Done | Migração 020 |
| Cálculo de horários em Brasília (minutos, horas, dia, dias da semana, mês) | Done | `internal/schedule` e `lib/schedules.ts` |
| Rodar e agendamento pelo mesmo caminho de checagens | Done | `launchRun` |
| API de agendamentos e quem vê o quê | Done | Dados de outra pessoa ficam escondidos |
| Relógio que dispara, Perdida, Pulada, espera e pausas automáticas | Done | 5 falhas seguidas pausam; atraso de até 1 h |
| Telas: Agendar, seção Agendamentos, selo "agendada", aviso na Home | Done | `e2e/agendar.mjs` (1366 e 390 px) |
| Teste do Henry com o Agente ligado | Pending | Agendar a cada 5 min e ver as execuções; desligar o PC e ver Perdida |
| Peça 2: rodar no servidor | Pending | Para apps que não precisam do PC (ex.: News Scrapper) |
| Peça 3: e-mail opcional por agendamento | Pending | Precisa escolher um serviço de envio |
| Faixa de execuções abertas sem as agendadas que já terminaram | Done | Revisão final; ficam no histórico |

## Ficha em duas faces: Usar e Cuidar (2026-11-09, ADR 029)

| Tarefa | Status | Notas |
|---|---|---|
| 5 opções de organização da página do app | Done | Henry escolheu misturar "Usar · Cuidar" com "Menu de seções" (opção 6) |
| Faces Usar e Cuidar, menu de seções, Pendências com etapas | Done | `CareMenu.tsx`; quem cuida abre em Cuidar |
| Um coral só na página (Publicar e Abrir do servidor neutros) | Done | |
| Testes da página atualizados e novos (faces, pendências, aprovação) | Done | |
| Publicado em zivapp.duckdns.org | Done | 2026-11-09 |
| Teste do Henry na página de um app real | Pending | Script e app de navegador |

## Landing nova no estilo da Pluggy (2026-11-09, ADR 030)

| Tarefa | Status | Notas |
|---|---|---|
| Prévias A, B, C e variações até a B5 | Done | Henry escolheu B5: Poppins + destaque em Instrument Serif, escala de tamanhos da Pluggy |
| Topo: título curto e desenho animado (apps espalhados → Ziv → áreas) | Done | Versão em pé no celular; animação desliga com "reduzir movimento" |
| Faixa de ferramentas rodando numa linha (Claude, ChatGPT, Gemini, Python…) | Done | Logos do simple-icons guardados no app |
| Blocos Catalogado e Documentado com telas de exemplo | Done | Marcadas como exemplo ilustrativo |
| Como funciona em 4 passos verticais, com uma imagem que acompanha o passo | Done | Avança sozinho a cada 3,5 s; clicar escolhe o passo |
| Fontes servidas pelo próprio app (sem Google Fonts) | Done | `@fontsource/poppins`, `@fontsource/instrument-serif` |
| Publicado em zivapp.duckdns.org | Done | 2026-11-09 |
| Logos de Excel e Windows na faixa | Pending | Não existem no simple-icons; precisariam de outra fonte |

## Arquivar, Configurações e Execuções (2026-11-09, ADRs 031, 032, 033)

| Tarefa | Status | Notas |
|---|---|---|
| Arquivar app: botão no pé da página do app, para quem controla o acesso (responsável, reserva, líder da área) | Done | Some do catálogo, da Home, da busca e do Claude; não roda; agendamentos pausados; versão no servidor parada |
| Apps › Arquivados com "Trazer de volta"; apagado de vez depois de 30 dias | Done | Limpeza de hora em hora; a pasta no computador nunca é mexida |
| Aba Configurações (junta o Cofre e as configurações do servidor) | Done | Blocos "Chaves e senhas" e "Outros ajustes"; os mesmos valores valem no computador e no servidor |
| Pendência "Preencher as configurações" quando falta valor obrigatório | Done | |
| Aba Execuções na face Cuidar, com "Rodando agora" e relógio | Done | |
| "Rodando agora" em Minhas execuções e na Home | Done | Só as execuções da própria pessoa |
| Página da execução: o que foi preenchido, tempo correndo e registro do app | Done | Valores com cara de senha não são guardados |
| Publicado em zivapp.duckdns.org | Done | 2026-11-09 |
| Teste do Henry no Ziv publicado | Pending | |

## Navegador na receita automática (2026-11-12, ADR 040)

| Tarefa | Status | Notas |
|---|---|---|
| Receita Python com Playwright traz Chromium, bibliotecas, Xvfb e libatomic1 | Done | Base bookworm; passo do navegador compartilhado entre apps; montado de verdade e o Chromium abriu com janela em 512 MB |
| App com navegador recebe pelo menos 512 MB, mesmo com teto da empresa menor | Done | |
| Checagem antes de publicar: "Navegador ok" no lugar do aviso | Done | Selenium, Puppeteer e Playwright em Node ainda avisam |
| Guia do MCP: Playwright em Python vem pronto | Done | |
| Memória somada no servidor: 512 → 768 MB (`SHARED_APPS_MEMORY_BUDGET_MB`) | Done | Um app com navegador + um app comum |
| Correções da revisão de código (9 pontos) | Done | 2026-11-13: memória ao republicar, aviso de memória, piso de 512 visível, pasta ilegível, Playwright travado em 1.64.1 (ou o do app), `--with-deps` no 2º passo, `playwright-stealth` não conta, Selenium junto com Playwright ainda avisa. Imagem montada e Chromium abriu |
| Publicar no zivapp | Done | 2026-11-13 |
| O Ziv remonta sozinho quando a receita muda (ADR 041) | Done | 2026-11-13. O supervisor confere cada app ligado uma vez por início do Ziv e remonta um por vez, só se o código no ar for o último |
| Conferência espera até 15 s por tentativa; mensagem própria para página lenta | Done | 2026-11-13. A página do app de relatórios leva mais de 4 s no servidor gratuito |
| Tela virtual: com `DISPLAY` definido, o Ziv liga o Xvfb antes do app (ADR 040) | Done | 2026-11-13. Conferido no servidor: Chromium com janela em 512 MB |
| Supervisor não reinicia app ocupado (página lenta) antes de ~10 min | Done | 2026-11-13. O primeiro teste do BTG foi interrompido por um reinício |
| Guardar a camada do navegador quando a versão nova é recusada | Pending | Hoje a próxima montagem baixa tudo de novo (cerca de 28 min) |
| App de relatórios (BTG/BBA) remontado com o navegador | Done | Remontado sozinho (ADR 041). Chromium e login no BTG funcionam no servidor, mas o e2-micro é lento demais: as páginas do BTG passam de 60 s |
| BTG do app de relatórios rodando no PC do Henry pelo Agente | Done | Escolha do Henry em 2026-11-13; o resto do app continua no servidor. 2026-11-16: código do app ajustado (commit 5c773c2 na pasta do app no OneDrive): só os relatórios de hoje (nunca acumula), andamento "BTG 3 de 12" com botão Parar, BTG só no Windows (`BR_BTG` força), BBA primeiro, navegador que não abre não derruba os próximos. Versão 11 publicada no zivapp em 2026-11-16 (servidor confirmado com o BTG desligado). No teste do Henry o BTG pediu o código de acesso de 6 dígitos por e-mail: versão 12 (commit bba47d9) procura o código no e-mail "BTG Pactual Research: Access Code" do research@ pelo Graph e preenche; a tela mostra um campo para o Henry digitar, vale o que chegar primeiro; 3 minutos sem código, o BTG fica para a próxima. Publicada 2026-11-16. Versão 13 (06eead1): no Windows o navegador nunca é headless. Versão 14 (459409f): o BTG ignora o Enter, o login clica no botão "Access"; log diz o motivo quando o login não passa. Versão 15 (76bda2f): no PC a pasta de trabalho era "/tmp/baixar-relatorios" sem letra de disco e o Chromium cancelava todo download; agora fica em %LOCALAPPDATA%\BaixarRelatorios. Busca completa rodada no PC do Henry com o código da v15 em 2026-11-16: login, código pelo e-mail e os 12 do BTG de hoje na fila de aprovação. Henry conferiu a fila no app em 2026-11-16: os relatórios do BTG aparecem. |
| App de relatórios: o que travava em 2026-11-16 | Done | Diagnóstico: a busca automática das 9h no servidor rodou o BTG junto com a do PC; a tela não mostrava andamento (log só no fim); um Chromium que não abriu deixou todos os outros BTG em "Sync API inside the asyncio loop"; os 75 eram acúmulo de 10-11/11. Lição para o Ziv: app de longa duração precisa mostrar andamento e ter Parar (entra no "teste extenso") |
| App de relatórios: histórico dos salvos e escolher qualquer pasta (versão 16) | Done | 2026-11-16, pedido do Henry. A tela mostra os arquivos salvos nos últimos 7 dias (hoje aberto), com Abrir (o PDF lido da pasta onde foi salvo) e Pasta (abre a pasta no SharePoint); o botão "Outra pasta…" navega por 4. Investimentos inteira. Tirei da fila os 11 BBA antigos que restavam. Commit 3b4e24f na pasta do app; conferido por mim no PC com as pastas reais e no servidor. Henry abriu um PDF pelo Abrir e conferiu. |
| Teste extenso antes de publicar (qualquer app) | Pending | Pedido do Henry em 2026-11-13: antes de dizer "pronto", o Ziv põe o app para trabalhar de verdade no servidor (não só abrir a página) e avisa antes do que não vai dar certo, como lentidão, memória e sites que não abrem. Vale para todo app futuro. Desenhar primeiro |
| Fechar furo: Dockerfile do app lê imagens de outra empresa | Done | 2026-11-13 (ADR 042): toda montagem usa `--pull=always`, então FROM, COPY --from, RUN --mount from e ONBUILD só pegam imagens da internet, nunca do depósito local. Testado de verdade no Podman: nome completo, nome curto, número da imagem, COPY --from e mount from recusados; etapas do mesmo Dockerfile seguem funcionando. Mensagem própria quando a receita usa imagem do servidor. Publicado no zivapp em 2026-11-13 (Podman 4.9.3, a mesma versão testada) |
| Agente na nuvem do cliente | Pending | Ideia do Henry em 2026-11-13: segurança de dados é a maior proposta de valor. O portal fica com a gente; os apps e os dados rodam numa máquina do cliente (GCP/AWS/Azure) com um Agente de servidor. "Seus dados nunca saem da sua nuvem." Também resolve app pesado como o BTG. Começar pelo desenho (brainstorming) |
| Mensagem de segurança para o cliente | Pending | Depois do furo fechado: cofre por app, isolamento por empresa, registro de quem fez o quê, e a opção de rodar na nuvem do cliente |
| Playwright em Node e Selenium | Pending | Depois |

## Lições do app de relatórios (2026-11-16)

Revisão do Henry e do cofundador depois de pôr o app de relatórios no ar (versões 11 a 16). Ordem combinada: primeiro o projeto "Testar e publicar sem o Henry".

| Task | Status | Notes |
|------|--------|-------|
| MCP: publicar em um passo | In Progress | Desenho em docs/superpowers/specs/2026-11-16-testar-e-publicar-sem-o-henry-design.md (aprovado 2026-11-16). Dividido em 4 etapas: 1 rascunho, 2 teste de script no PC + enviar_versao, 3 apps com tela, 4 troca no PC. Hoje são cinco (preparar_envio, zip, envio, registrar_app, publicar_app_com_tela em repetição). Projeto "Testar e publicar sem o Henry" |
| Testar e publicar — Etapa 1 rascunho | Done | 2026-11-16, no main (f2743b2) e no ar em zivapp.duckdns.org (ADR 043). Rascunho de versão (criar, ver, publicar) sem mudar o app no ar; marca "não testada"/"testada" no Histórico; "Publicar" de app com tela avisa "Esta versão vai ao ar sem teste". Plano: docs/superpowers/plans/2026-11-16-etapa-1-rascunho.md. Falta: conferência do Henry |
| Testar e publicar — Etapa 2 teste de script no PC + enviar_versao | Done | 2026-11-16, branch `etapa-2-teste-script` (ADR 044). O Claude manda um script por `enviar_versao`: o Ziv guarda a versão, o dono confirma o plano de teste uma vez no site (`/apps/N/plano-de-teste`, com o PC de teste dele), o Agente 0.4.0 roda em modo teste (`ZIV_TESTE`, pasta própria, senhas mascaradas), o Ziv confere e põe no ar sozinho como "testada", com aviso na Home. Versão que falha não vai ao ar. Também: `ver_versao`, `baixar_arquivo_teste`, `registrar_app` recusa script, faixa "Versão nova em teste" na página do app, app novo nasce "em teste" (só dono e admins). Entraram os pontos adiados da Etapa 1 (trava, /sources e voltar versão cancelam rascunho, autor e canal, rascunho igual ao no ar, limpeza de 30 dias). Fluxo real com o Agente de verdade: `scripts/e2e-teste-script.sh`; fotos: `e2e/teste-script.mjs`. Falta: merge, deploy (o Agente 0.4.0 vai junto) e teste do Henry |
| Testar e publicar — Etapa 3 app com tela | Pending | `enviar_versao` para apps com tela: teste no servidor com `acao` e `tela_contem`, foto da tela, app que roda em dois lugares (servidor + PC). Desenho já no spec de 2026-11-16 |
| MCP: testar_app (versão de rascunho no PC ou no servidor, sem publicar) | Pending | Devolve log, arquivos gerados e foto da tela. Junta com "Teste extenso antes de publicar". Mesmo projeto |
| Teste usa as chaves do Cofre sem ninguém ver as senhas | Pending | Hoje o cofundador lê as senhas de dentro do servidor para testar no PC. Mesmo projeto |
| Ziv fecha e reabre o app no PC sozinho quando chega versão nova | Pending | Hoje registrar_app recusa com o app aberto e o Henry tem que clicar em Parei. Mesmo projeto |
| MCP: ver o log do app que roda no PC | Pending | ver_log_app só lê o servidor |
| Erros do MCP dizem o próximo passo | Pending | Ex.: versão recusada porque o servidor estava dormindo |
| Ver fácil em qual versão o app está | Pending | Pedido do Henry: hoje é difícil saber a versão no ar e no PC |
| Ver o que está rodando agora | Pending | Pedido do Henry: o que roda agora, onde (PC ou servidor) e há quanto tempo; andamento ao vivo ("BTG 3 de 12") |
| Sininho de notificações | Pending | Pedido do Henry: tirar os avisos de baixo da tela e ter um botão de notificações (sininho) |
| Ziv guarda o código e o histórico de cada versão | Pending | "O que mudou na versão 16" e voltar para a anterior; hoje o código fica numa pasta do OneDrive sem cópia |
| Receita diz onde cada parte roda; uma rodada por vez | Pending | Às 9h o servidor e o PC buscaram o BTG ao mesmo tempo |
| Peças prontas para apps: pastas do SharePoint, código por e-mail ou digitado, fila de aprovação | Pending | O app de relatórios construiu as três sozinho |
| Servidor mais rápido | Pending | O e2-micro é lento para navegador; montagem leva cerca de 28 min |

## Ideias das palestras do AI Engineer para o MCP (2026-11-24)

Fontes: "Rethinking Claude Code Best Practices" (Lydia Hallie, Anthropic) e "All Code Is Slop (Except Mine)" (Lauren Tan, SpaceXSI), lidas pelos resumos do ai.engineer, sem a transcrição. Ideia comum às duas: regra escrita em texto é a proteção mais fraca; o que precisa valer sempre fica no servidor, em checagens ou no desenho, e o agente precisa de um jeito de provar que terminou. Só pendências, nada decidido. Já cobertos por tarefas acima: "Erros do MCP dizem o próximo passo", o projeto "Testar e publicar sem o Henry" e o "Roteiro de segurança e governança".

| Task | Status | Notes |
|------|--------|-------|
| Regras "nunca/sempre" do texto do MCP garantidas pelo servidor | Pending | Ler `mcp_protocolo.md`, `formato_do_app` e a receita e listar cada regra que só está no texto. Para cada uma: o servidor já impede? Se não, ou vira checagem no servidor, ou fica no texto sabendo que pode falhar |
| Classificar as ferramentas por "dá para desfazer?" | Pending | Tabela com cada ferramenta do MCP: livre (só leitura), muda mas dá para voltar (versão nova, rascunho) ou sem volta (rodar no PC de alguém, publicar, mudar acesso, apagar chave). Toda ação sem volta precisa de confirmação no servidor. Conferir se as marcas `ReadOnlyHint`/`DestructiveHint` de `mcp_tools.go` batem com a tabela (o modo automático do Claude Code usa essas marcas) |
| Texto do MCP mais curto | Pending | Tirar do protocolo e da receita o que o Claude descobre sozinho lendo o app e as frases enfáticas (IMPORTANTE, NUNCA). Ficam as regras da empresa e o que não está no código. O que der para checar vai para validação (`validate-manifest`, recusa do registro com o motivo) |
| Correção repetida vira regra | Pending | Anotar toda vez que o Henry corrige o Claude na mesma coisa. Na segunda vez, virar checagem no servidor, na receita automática ou mudança na ferramenta, não mais uma linha no texto |
| Exemplos limpos no catálogo ("jardinagem") | Pending | O Claude copia o que vê: apps de exemplo (Olá Ziv, `ziv-exemplo-cofre`), fichas e manifestos antigos (`kova.yaml`, `app-hub.yaml`). Revisar e deixar no formato atual o que ele pode usar de modelo, sobretudo antes de registrar os 4 apps que faltam da Etapa 2 |
| Medir a qualidade do que vem "pelo Claude" | Pending | Junto com o painel de uso: das versões enviadas pelo Claude, quantas falharam no teste, quantas voltaram para a anterior e em quantas a ficha foi corrigida à mão depois. Acompanhar junto com o volume |
| Proteção do lado do Claude Code (Conectar o Claude) | Pending | O Claude Code lê a pasta do app no PC antes de `preparar_envio`, então lê o `.env` e manda o valor ao modelo; a recusa de senhas do Ziv só age depois. Avaliar sugerir na tela Conectar o Claude uma regra de bloqueio (ex.: ler `.env`) e a sandbox do Claude Code. Conferir a sintaxe na documentação antes |
