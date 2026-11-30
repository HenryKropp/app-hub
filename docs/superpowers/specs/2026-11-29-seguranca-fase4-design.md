# Segurança, Fase 4: prova para a TI (desenho)

**Data:** 2026-11-29 · **Roteiro:** `2026-11-23-roteiro-seguranca.md`, seção
"Fase 4" (aprovado pelo Henry em 2026-11-23).

## Por quê

Quem compra o Ziv é a TI. Antes de um piloto, a TI pede papéis: como o
sistema protege os dados, um contrato de dados (DPA), a lista de quem mais
toca nos dados e um questionário respondido. Hoje não temos nenhum deles.
Esta etapa escreve esses papéis a partir do que **já está no código**, sem
prometer o que ainda não existe.

## Fora desta etapa

- Teste de invasão, ferramenta de conformidade (Vanta, Drata etc.), ISO 27001
  e SOC 2: custam dinheiro e são decisão do Henry.
- A **página** de segurança no site: é código. Fica para quando o documento
  estiver aprovado (o texto já sai pronto para virar página).
- Nenhuma mudança no código, no servidor ou no deploy.

## Regras de escrita

- Toda afirmação técnica conferida no código do `main` (arquivo e linha numa
  nota de conferência, fora dos documentos).
- Três marcas, sempre visíveis: **Existe hoje**, **Em construção** (Fase 1:
  login com Google/Microsoft e segundo fator; Fase 2: sites liberados por
  app, registro do que vai para a IA, LGPD) e **Planejado** (Fase 3: servidor
  no Brasil, híbrido, Ziv inteiro no cliente).
- Português claro e direto, para o gerente de TI. Sem promessas de prazo que
  o Henry não fez.
- DPA e anexo financeiro levam no topo: **RASCUNHO, para revisão de
  advogado. Não assinar nesta forma.**
- Campos que dependem do Henry ficam como `[A PREENCHER: ...]` até ele
  responder.

## Os documentos

Tudo em `docs/seguranca/`, em Markdown (vira PDF ou Word quando for enviar).

| Arquivo | O que é | Tamanho |
|---|---|---|
| `README.md` | Índice, o que entregar a cada pedido da TI, data da última conferência | 1 pág. |
| `01-documento-de-seguranca.md` | Formas de instalação, caminho dos dados (com desenho), criptografia, cofre, Agente, acessos, registros, cópias, o que vai para a IA, o que está em construção | 5–10 pág. |
| `02-dpa.md` | Contrato de tratamento de dados (cliente controlador, Ziv operador), com as cláusulas-padrão da ANPD (Res. 19/2024) para a transferência aos EUA | RASCUNHO |
| `03-anexo-financeiro-cmn-4893.md` | Anexo ao contrato para instituições do BACEN: art. 17 da Res. CMN 4.893/2021 (e Res. BCB 85/2021), item por item | RASCUNHO |
| `04-suboperadores.md` | Quem mais toca nos dados: empresa, país, finalidade, que dados, como avisamos mudanças | 1 pág. |
| `05-questionario-caiq.md` | Questionário respondido no formato CAIQ v4 da Cloud Security Alliance, por domínio | longo |
| `06-plano-de-incidentes.md` | Como detectar, conter e avisar: cliente em até 48 h, contato de privacidade, registro | 2–3 pág. |
| `07-politica-de-seguranca.md` | Política geral de segurança da informação | 2 pág. |
| `08-politica-de-acessos.md` | Quem acessa o quê, no produto e na operação | 1–2 pág. |
| `09-politica-de-desenvolvimento-seguro.md` | Como o código é feito, revisado, testado e publicado | 1–2 pág. |
| `10-politica-de-retencao.md` | Quanto tempo cada dado fica e como é apagado | 1–2 pág. |
| `PENDENCIAS.md` | O que levar ao advogado e o que o Henry decide | 1 pág. |

**Por que CAIQ e não SIG Lite:** o CAIQ é gratuito, feito para serviços em
nuvem e o mais pedido por TI que avalia SaaS. O SIG Lite exige licença paga
da Shared Assessments. Se um cliente mandar o SIG, as respostas do CAIQ
cobrem quase tudo.

## O que o Henry decidiu (2026-11-29)

Desenho aprovado ("pode escrever"). Depois, uma pergunta por vez:

1. **Empresa:** ainda não aberta. Razão social e CNPJ ficam `[A PREENCHER]`.
2. **Encarregado:** o próprio Henry, com `privacidade@` no domínio próprio
   (a criar).
3. **Retenção:** o Henry perguntou se não podia ser para sempre. Resposta:
   durante o contrato, sim, para o histórico de execuções (o cliente decide
   quando apagar); a LGPD e a TI de banco exigem prazo no fim. Ficou:
   histórico de execuções enquanto durar o contrato; registros de ações 5
   anos; cópias do banco 30 dias; fim do contrato, 30 dias para baixar e
   apagar em até 60.
4. **IA:** o Ziv não contrata provedor de IA; a IA é do cliente, pelo Claude
   Code de cada pessoa. Se um dia contratar, entra na lista com aviso.

## Pronto quando

Documentos escritos e conferidos contra o código, commit e push no branch
`seguranca-fase4`, `docs/TASKS.md` atualizado e `PENDENCIAS.md` com a lista
para o advogado e para o Henry.
