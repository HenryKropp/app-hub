# 055 - Lateral maior e conteúdo encostado à esquerda

**Status:** Accepted

## Context
Henry achou os botões da barra lateral pequenos (30px de altura, ícone 16px) e o conteúdo longe da lateral. A causa do vão: o conteúdo ficava centralizado numa caixa de até 1152px; num monitor de 1920px sobravam ~270px entre a lateral e o conteúdo.

## Decision
Seguir o jeito Stripe/Linear: itens da lateral com 38px de altura, ícone 18px e texto 15px, lateral com 248px; o conteúdo começa a 40px da lateral, com largura máxima de 1280px, e o espaço que sobra em tela larga fica à direita. A faixa de execuções (RunStrip) acompanha a mesma borda esquerda.

## Rationale
Henry comparou quatro jeitos numa página com a tela de Apps em 1920px (hoje, Stripe/Linear, Notion/Claude, Vercel/Supabase) e escolheu este. É o padrão de ferramentas de trabalho: o olho não precisa atravessar um vazio entre o menu e o que está fazendo.

## Trade-offs
**Pros:**
- Sem vão entre lateral e conteúdo em qualquer largura de tela.
- Botões mais fáceis de achar e clicar.

**Cons:**
- Em monitores muito largos sobra espaço branco à direita.

## Alternatives Considered
- Notion/Claude (centralizado, caixa de 960px): o vão em tela larga ficaria maior.
- Vercel/Supabase (largura toda): textos longos ficariam com linhas compridas demais.
