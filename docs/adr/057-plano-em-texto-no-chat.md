# 057 - Plano de teste em texto no chat, sem caixa

**Status:** Accepted

## Context
O ADR 047 abria uma caixa de confirmação no Claude Code (pedido de formulário do MCP) para a pessoa confirmar o plano de teste sem sair do chat. No teste do Henry em 2026-12-01: na 1ª vez ele não reconheceu a caixa e a fechou; na 2ª a chamada caiu (corrigido no ADR 056); na 3ª a caixa chegou durante uma reconexão e foi recusada sozinha. Quando enfim a viu, o Henry achou a caixa feia e pediu: "pode ser só texto no chat, de uma forma organizadinha, e o link".

## Decision
O Ziv não abre mais caixa. Quando uma versão espera a confirmação do plano, `enviar_versao` e `ver_versao` devolvem ao Claude o plano em tópicos curtos (onde roda, o que acessa, o que pula, chaves do cofre) e o link da página do plano. A confirmação acontece só no site, por quem pode (responsável pelo app ou administrador). O Claude é instruído a não confirmar pela pessoa nem dizer que está confirmado.

## Rationale
O texto aparece igual em qualquer cliente (Claude Code, claude.ai, Desktop), não depende de canal de eventos aberto e não tem o visual de formulário do terminal. O site já mostra o plano completo e a escolha do computador.

## Trade-offs
**Pros:**
- Nada a reconhecer: é a resposta normal do Claude, com o link.
- Menos código: sem caixa, sem lista de caixas já mostradas, sem tempo de espera.
- Funciona igual em todos os clientes.

**Cons:**
- Um clique a mais: a pessoa vai ao site para confirmar.

## Alternatives Considered
- Manter a caixa com texto melhor: o formato é do Claude Code e não muda; o Henry achou o visual ruim.
- Confirmar por uma ferramenta chamada pelo Claude: o Claude poderia confirmar sozinho, sem a pessoa ver; contraria a regra de que o plano é confirmado por uma pessoa.

## Ajuste (2026-12-04)

No teste do Henry, o Claude resumiu a resposta do `ver_versao` e mostrou só o link, porque o plano vinha no fim, depois das conferências e do log. Agora o plano vem logo depois da situação da versão, com a instrução de copiar os tópicos e o link sem resumir.

Na 2ª tentativa o Claude resumiu de novo. A causa real: quando a ferramenta devolve dados estruturados, o Claude Code passa ao Claude só esses dados (o JSON), e não o texto. Por isso `enviar_versao` e `ver_versao` levam o plano, com a instrução de mostrar, também no campo `plano_de_teste`.
