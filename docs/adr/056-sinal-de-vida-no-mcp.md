# 056 - Sinal de vida nos canais do MCP

**Status:** Accepted

## Context
No teste do Henry em 2026-12-01, a caixa "Confirmar o plano de teste" (ADR 047) chegou ao Claude Code do Windows, mas a chamada `enviar_versao` caiu depois de 5 minutos ("transport dropped mid-call"), e a caixa foi cancelada.

Os registros do Claude Code (`mcp-logs-ziv`) mostram a causa. O canal de eventos (SSE) aberto com o Ziv cai por tempo esgotado ("TimeoutError") a cada ~6 minutos sem dados, mesmo sem caixa nenhuma. Quando isso acontece com uma ferramenta em andamento, o Claude Code dá a resposta por perdida e desiste. O Ziv não mandava nada nesses canais enquanto estavam quietos.

## Decision
Enquanto uma resposta do `/mcp` é um canal de eventos, o Ziv escreve um comentário SSE (`: keepalive`) a cada 25 segundos. O comentário passa pela mesma trava das escritas da biblioteca, então nunca cai no meio de uma mensagem, e para quando o pedido termina. Respostas JSON não mudam.

## Rationale
Pelo padrão SSE, o cliente ignora linhas de comentário: nada muda no protocolo, e nenhuma resposta é esperada.

## Trade-offs
**Pros:**
- A caixa pode esperar até o limite dela (10 min) sem derrubar a chamada.
- O canal parado deixa de cair e reconectar a cada 6 minutos.
- Não depende do cliente responder a nada.

**Cons:**
- Alguns bytes a cada 25 s por canal aberto.
- Uma camada a mais entre o servidor HTTP e a biblioteca MCP.

## Alternatives Considered
- `KeepAlive` da go-sdk (ping MCP): o ping pede resposta e, se não vier, a biblioteca fecha a sessão. Um cliente sem o canal de espera (por exemplo, o conector do claude.ai) nunca responderia, e a sessão dele cairia.
- Encurtar o tempo da caixa para menos de 5 minutos: não resolve a queda do canal parado e apressa a pessoa.
