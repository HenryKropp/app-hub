# Documentos de segurança do Ziv

Papéis para a TI de quem avalia o Ziv (Fase 4 do roteiro de segurança,
`docs/superpowers/specs/2026-11-29-seguranca-fase4-design.md`).

**Última conferência contra o código:** 30/11/2026, depois do deploy das
Fases 1 e 2 (`main` em `86c2be8`, Agente 0.6.0). Ao mudar o produto, conferir de novo e subir a versão.

## O que mandar a cada pedido

| A TI pede | Mandar |
|---|---|
| "Como vocês protegem os dados?" | `01-documento-de-seguranca.md` |
| "Mande o DPA" ou "contrato de dados" | `02-dpa.md` (**rascunho, só depois do advogado**) |
| Cliente é banco, corretora ou instituição de pagamento | `03-anexo-financeiro-cmn-4893.md` (**rascunho, só depois do advogado**) |
| "Quem mais acessa os dados?" | `04-suboperadores.md` |
| "Preencha nosso questionário" (CAIQ, SIG, próprio) | Usar as respostas de `05-questionario-caiq.md` |
| "E se vazar?" | `06-plano-de-incidentes.md` |
| "Quais são as políticas?" | `07` a `10` |

## Lista

| Arquivo | Situação |
|---|---|
| `01-documento-de-seguranca.md` | Pronto para enviar (v0.2) |
| `02-dpa.md` | **RASCUNHO**, para advogado |
| `03-anexo-financeiro-cmn-4893.md` | **RASCUNHO**, para advogado |
| `04-suboperadores.md` | Pronto (v0.1) |
| `05-questionario-caiq.md` | Pronto, com 3 itens para o Henry confirmar |
| `06-plano-de-incidentes.md` | Pronto (v0.1); falta indicar substituto |
| `07-politica-de-seguranca.md` | Pronto (v0.1) |
| `08-politica-de-acessos.md` | Pronto (v0.1) |
| `09-politica-de-desenvolvimento-seguro.md` | Pronto (v0.1) |
| `10-politica-de-retencao.md` | Pronto (v0.1); prazos decididos pelo Henry em 29/11/2026 |
| `PENDENCIAS.md` | O que levar ao advogado e o que o Henry decide |

## Regras

- Três marcas em tudo: **[Existe hoje]**, **[Em construção]**,
  **[Planejado]**. Nunca prometer o que não existe.
- Para enviar, exportar para PDF. Os campos `[A PREENCHER]` dependem da
  empresa aberta e do domínio próprio.
