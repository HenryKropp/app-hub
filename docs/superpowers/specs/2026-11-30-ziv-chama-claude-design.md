# Ziv chama o Claude: rodar skill no meu Claude (desenho)

Data: 2026-11-30. Base: ADR 052 (Skills no Ziv), ADR 024 (agendamento), ADR 046 (governança), ADR 028 (app com tela no PC).

## 1. Intenção e porquê

Hoje o caminho é **Claude → Ziv**: o Claude Code da pessoa usa o conector (MCP) para achar e usar skills guardadas no Ziv. O Henry quer o caminho de volta, **Ziv → Claude**: apertar um botão numa skill dentro do Ziv e ela rodar no Claude Code do PC da pessoa.

Sinais das entrevistas:
- **Renan:** tem uma rotina diária no Claude (Power BI → relatório no WhatsApp) e quer que ela rode sem ele lembrar de pedir.
- **Matheus:** quer padronizar prompts. A skill guardada no Ziv vira o "jeito certo" de fazer.
- **Fernando:** nem todo mundo do administrativo tem licença de Claude. O resultado tem que chegar a quem não tem licença.

Na proposta do Ziv, segurança é o valor principal. Por isso o servidor do Ziv **continua sem chamar IA**: quem roda é sempre o Claude Code do PC da pessoa, com a licença dela.

## 2. O que a pessoa vê

Na página da skill, um botão **▶ Rodar no meu Claude**. Ele abre uma janelinha:

```
Rodar "Relatório diário Power BI"
  Computador:  [PC do Renan ▾]
  Pasta:       C:\Users\renan\Documents\Relatórios   (trocar)
  Algo a mais para o Claude (opcional):
  [ relatório de hoje, só clientes ativos        ]

  (•) Abrir no Claude Code    - você vê e aprova cada passo
  ( ) Rodar em segundo plano  - sem janela, só o que a skill tem liberado
                                         [Rodar]
```

Ao lado do ▶ fica **Agendar**, com as mesmas frequências do agendamento de apps (ADR 024) e o mesmo "computador fixo".

### Três formas, um caminho só

| Forma | Janela | Quem aprova cada ação | Precisa de versão aprovada? |
|---|---|---|---|
| ▶ Abrir no Claude Code | sim | a pessoa, na janela | não (segue a regra de "guardar") |
| ▶ Rodar em segundo plano | não | ninguém: vale a lista da skill | se a regra de "agendar/segundo plano" da empresa estiver ligada |
| Agendar | não | ninguém: vale a lista da skill | idem |

Nas três, o resultado sobe para o Ziv (§6).

## 3. Decisões do Henry

1. **As duas formas num desenho só, construindo primeiro o ▶ com janela.** (2026-11-30, antes desta sessão)
2. **Uma pasta por skill e por pessoa.** Na primeira vez, o Ziv pergunta a pasta, como já faz com a pasta de saída dos apps, e guarda a escolha. O agendamento usa a mesma pasta.
3. **A pessoa escolhe, no ▶, entre "Abrir no Claude Code" (janela) e "Rodar em segundo plano" (sem janela, agora).**
4. **A lista do que o Claude pode fazer sozinho fica dentro da skill.** Quem aprova a skill aprova a lista junto. Quem agenda não marca nada.
5. **Regra da empresa, escolhida pela TI/administrador de cada empresa:**
   - **Guardar skill:** livre (aparece na hora para a área, como hoje) **ou** precisa de aprovação antes de aparecer.
   - **Rodar sem janela (agendar ou segundo plano):** livre **ou** precisa de versão aprovada.
   
   A aprovação usa o fluxo do ADR 046: líder da área sempre, e TI se a empresa ligar essa etapa. Uma versão nova pede aprovação nova sempre que a regra correspondente estiver ligada.
6. **Três níveis de acesso por skill:**
   1. **Ver a skill:** o que ela faz, o SKILL.md, os arquivos e o botão ▶.
   2. **Ver quem rodou e como:** quem, quando, a forma (janela, segundo plano ou agendada), a situação e a lista de ações que o Claude fez.
   3. **Ver entrada e resultado:** o pedido, o "algo a mais", o texto final do Claude e os arquivos gerados.
7. **O ▶ com janela também sobe tudo:** entrada, resultado e arquivos, como a agendada.
8. **Por quanto tempo o Ziv guarda:** o texto (pedido, "algo a mais", resposta final) fica para sempre. Os arquivos são apagados depois de **90 dias**, e a execução mostra "arquivo apagado em dd/mm". A TI de cada empresa pode mudar o prazo no Admin.

## 4. Minhas decisões (o Henry pode corrigir)

- **Quem dá os acessos 2 e 3:** quem cuida da skill (dono e reserva) e o líder da área. Isso puxa para esta rodada o item já previsto "Quem cuida e acessos na página da skill". O nível 1 continua com o modelo de hoje (`skill_viewers`).
- **Cada pessoa sempre vê as próprias execuções inteiras**, mesmo sem o nível 3.
- **A lista do que pode fazer sozinho é o `allowed-tools` do SKILL.md**, o campo que o próprio Claude Code já usa em skills. Assim a skill continua sendo uma skill normal, que funciona fora do Ziv. O Ziv mostra a lista em palavras simples ("gravar arquivos na pasta", "rodar `python puxa_powerbi.py`", "abrir sites de powerbi.com"). Skill sem `allowed-tools` roda sem janela só com ler e gravar na pasta.
- **Risco da versão:** uma lista que muda conta como "mudou o risco" (para a regra "só quando muda o risco", caso a empresa use essa variação no futuro). Nesta rodada, as regras são as duas do §3.5.
- **Sem janela, nunca há liberação geral.** Não se usa o modo que pula todas as perguntas. Fica só o que a lista libera, a pasta da skill como pasta de trabalho e um tempo máximo (proposta: 30 minutos). Se o Claude pedir algo fora da lista, a execução termina como **Erro** e diz o que faltou ("precisou de permissão para: rodar `powershell …`").
- **A skill chega ao PC pelo Agente, não pelo conector.** O Agente grava a versão escolhida em `<pasta>\.claude\skills\<nome>\`, onde o Claude Code acha skills de projeto, e abre o Claude com o pedido "Use a skill <nome>." mais o "algo a mais". Funciona para quem nunca conectou o Claude Code ao Ziv. O conector continua sendo usado se a própria skill chamar ferramentas do Ziv.
- **Cada execução anota um uso** em `skill_uses` (canal `agente`), e o número "usada por N pessoas" continua certo.
- **Arquivos gerados:** o Agente manda para o Ziv os arquivos novos ou mudados na pasta durante a execução, até 10 MB no total por execução (o mesmo teto do código). Os maiores aparecem na lista como "ficou no PC de <pessoa>". Assim quem não tem licença baixa direto do Ziv, mesmo com o PC desligado.
- **Claude Code ausente ou sem login:** o Agente confere antes de rodar (o comando `claude` existe e responde). Se não, a execução termina como Erro com "Instale o Claude Code e entre com sua conta neste computador", e a página da skill mostra o aviso perto do ▶.
- **PC desligado, agendada:** igual ao ADR 024 (**Perdida**, pausa depois de 5 falhas, atraso de até 1 hora). Segundo plano e janela exigem o Agente ligado na hora, como o Rodar dos apps.
- **Uma execução por pasta de cada vez**, como "pasta em uso" nos apps.
- **Lista larga demais não roda sem janela.** Itens que valem como liberação geral (`Bash` ou `Bash(*)` puros, `Write`/`Edit` com caminho fora da pasta, `WebFetch` sem domínio, `mcp__*` inteiro) não impedem guardar a skill, mas ela só roda com janela. A página da skill e o pedido de aprovação mostram "lista larga demais para rodar sem janela: <item>". Isso vale mesmo com as regras de aprovação desligadas, porque ninguém revisa a skill de um colega antes dela rodar sozinha no PC.
- **Versão esperando aprovação** (com "aprovar antes de aparecer" ligado): a página, as ferramentas do conector (`usar_skill`, `arquivo_skill`, `skills`, `buscar`) e o ▶ entregam a **última versão aprovada**, como nos apps. A versão nova só aparece para quem cuida da skill, quem pode editar e quem aprova. Essas pessoas podem rodar a versão nova **com janela**, para testar, antes da aprovação. Skill nova sem versão aprovada só aparece para essas pessoas.
- **"Pedir para abrir" continua separado.** Ele trata de quem vê (público), e a aprovação nova trata da versão. São dois pedidos que podem existir ao mesmo tempo.
- **Só o Claude Code instalado no Windows.** O Claude Code dentro do WSL não conta nesta rodada.
- **Onde guardar:** no banco, como as evidências dos testes. Assim cada empresa fica separada e entra na cópia do banco. Uma limpeza de hora em hora apaga o conteúdo dos arquivos que passaram do prazo. O texto continua guardado. (Antes do plano eu tinha pensado no disco; mudei para seguir o jeito que o Ziv já guarda evidências.)
- **Fora desta rodada:** claude.ai ou app do Claude por link (o Ziv não veria o resultado), rodar no servidor, e-mail com o resultado (depende do domínio e da Resend, que estão parados), skill que pede coisas no meio da execução sem janela.

## 5. Como funciona por dentro

### 5.1 Ordem nova para o Agente

Um tipo novo de ordem, `claude` (Agente 0.7.0), no mesmo caminho das outras (`GET /api/agent/next` → roda → `Result`). O conteúdo da ordem:
- a execução, a skill, a versão e os arquivos da skill (ou o endereço para baixá-los, como o código dos apps);
- a pasta, a forma (`window` | `background`), o "algo a mais", a lista liberada (só para `background`) e o tempo máximo.

**Com janela:** o Agente grava a skill na pasta e abre uma janela do Windows Terminal (ou `cmd` se não houver) com `claude --session-id <uuid> "<pedido>"`, tendo a pasta como diretório. Ele avisa "começou". Quando a janela fecha, lê a conversa que o Claude Code salva no PC (arquivo da sessão `<uuid>`), tira as mensagens da pessoa e a última resposta do Claude, junta os arquivos novos da pasta e avisa "terminou".

**Sem janela:** `claude -p "<pedido>" --output-format json` (ou `stream-json`) com `--allowedTools` montado da lista e sem liberação geral, na pasta, com tempo máximo. A resposta oficial em JSON traz o texto final e as negações de permissão, e o Agente manda para o Ziv.

A builder confere na documentação atual do Claude Code os nomes exatos das opções, onde fica o arquivo da sessão no Windows e como as negações aparecem no JSON. **Risco conhecido:** o formato do arquivo da conversa (usado só na forma com janela) não é contrato oficial. Se mudar, o Agente sobe só "terminou" e os arquivos, e avisa que o texto não pôde ser lido. Nunca falha a execução por isso.

### 5.2 Servidor

- **Execuções de skill:** guardadas junto com as execuções de apps, para aparecerem em **Minhas execuções** e na página da skill. A builder escolhe entre estender `runs` (que hoje exige `app_id`) ou criar uma tabela irmã. O que importa é que a tela e o relógio do agendamento tratem as duas iguais.
- **Agendamento de skill:** reusa `schedules` e o relógio do ADR 024, com as mesmas regras de Perdida, Pulada, pausa e quem vê.
- **Aprovação de skill:** os pedidos do ADR 046 (`approval_requests`) hoje só aceitam app e artifact. Passam a aceitar skill, com os motivos "nova" e "versão", e a seção "Skills pedindo para abrir" continua separada. Guarda a versão aprovada da skill, como `app_governance.approved_version`. Sem janela, roda sempre a aprovada, mesmo que exista uma mais nova esperando.
- **Regra da empresa:** dois interruptores novos em Admin › Governança ("Skills: aprovar antes de aparecer" e "Skills: aprovar para rodar sem janela"). Empresa nova começa com os dois desligados, igual a hoje.
- **Acessos 2 e 3:** concedidos a áreas ou pessoas, como `skill_viewers`. Ficam na página da skill, na parte "Quem cuida".
- **Auditoria:** criar, terminar e baixar resultado de execução entram em `security_audit`.

### 5.3 Telas

- **Página da skill:** ▶ e Agendar no alto. Aba ou bloco **Execuções** (nível 2 ou mais, ou só as próprias). Cada execução abre a entrada, o resultado e os arquivos para quem tem o nível 3 ou é o dono da execução. Aviso de "precisa de aprovação para rodar sem janela" quando for o caso.
- **Minhas execuções:** as execuções de skill aparecem junto com as de apps, com um ícone de skill.
- **Aprovações:** pedidos de skill com a lista do que pode fazer sozinho, em palavras simples.
- **Admin › Governança:** os dois interruptores.

## 6. O resultado chega a quem não tem licença

Quem tem o nível 3 numa skill vê, no Ziv, cada execução dela: o pedido, o texto final e os arquivos para baixar. Exemplo: o Renan agenda o relatório para as 7h, e o líder dá o nível 3 ao pessoal do administrativo do Fernando. Eles abrem a skill no Ziv e baixam o relatório do dia, sem licença e sem o PC do Renan ligado.

## 7. Objetivos, não-objetivos, anti-objetivos

**Objetivos:**
- ▶ com janela funcionando no Windows de ponta a ponta, com o resultado no Ziv. É a primeira entrega.
- Segundo plano e agendamento com a lista aprovada.
- Resultado visível a quem tem o nível 3.

**Não-objetivos:**
- Rodar IA no servidor do Ziv.
- claude.ai ou o app do Claude.
- E-mail com o resultado.
- Mac e Linux (o Agente é só Windows).

**Anti-objetivos** (falha mesmo que "funcione"):
- Sem janela, o Claude faz algo que não estava na lista aprovada, ou tem liberação geral.
- A conversa ou os arquivos de alguém aparecem para quem não tem o nível 3.
- O Ziv passa a guardar chave ou login do Claude da pessoa.
- Uma execução falha calada (sem Claude Code, sem login, sem permissão): toda falha tem uma frase clara.

## 8. Entregas (ordem)

1. **▶ com janela:** ordem `claude` no Agente, execução de skill no servidor, pasta por skill, upload da entrada, do resultado e dos arquivos, e Minhas execuções. Por enquanto, quem vê é o dono da execução e quem cuida da skill.
2. **Acessos 2 e 3, "Quem cuida", aprovação de skill e os dois interruptores da empresa.**
3. **Segundo plano e Agendar**, com a lista do `allowed-tools` e o tempo máximo.

Cada entrega termina com o teste completo feito por mim antes de pedir o teste prático do Henry.

## 9. Abordagens consideradas

- **A. O Agente cuida de tudo (escolhida):** ele leva a skill para a pasta, abre ou roda o Claude Code e sobe o resultado. Funciona sem o conector, o resultado sobe sempre e é a única que permite janela e segundo plano. O custo é ler o arquivo da conversa na forma com janela, que não é formato oficial.
- **B. Pelo conector (MCP):** o Claude busca a skill e chama "guardar resultado" no fim. Foi descartada porque depende de cada pessoa ter o Claude Code ligado à empresa certa, e o resultado só sobe se o Claude lembrar de chamar (na janela, a pessoa pode fechar antes).
- **C. claude.ai ou o app do Claude por link:** descartada, porque o Ziv não vê o que aconteceu e não dá para subir o resultado.

## 10. Fica para a builder

- O formato exato do conteúdo da ordem, os nomes das tabelas e colunas e as migrações.
- Estender `runs` ou criar uma tabela irmã (§5.2).
- Como detectar os arquivos novos ou mudados na pasta (foto da pasta antes e depois, como o `snapshot.go` dos apps).
- O texto das mensagens de erro, no tom do Ziv.
