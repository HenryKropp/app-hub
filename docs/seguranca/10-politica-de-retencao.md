# Ziv: política de retenção e descarte de dados

**Versão 0.1 · 29/11/2026** · Aprovada por: Henry Kropp (prazos decididos em
29/11/2026) · Revisão: anual.

## 1. Objetivo

Dizer por quanto tempo o Ziv guarda cada tipo de dado e como apaga. Segue o
princípio da LGPD de guardar só enquanto o dado servir à finalidade.

## 2. Prazos

| Dado | Prazo | Como apaga | Situação de hoje |
|---|---|---|---|
| Apps, versões, código, páginas, cofre, pessoas | Enquanto durar o contrato | No fim do contrato (seção 3) | Manual |
| Histórico de execuções (situação, entradas digitadas, nomes de arquivos) | Enquanto durar o contrato; o administrador do cliente decide quando apagar | Botão "apagar execuções mais antigas que N dias" no Admin | **[Existe hoje]** (o botão); apagar sozinho **[Em construção]** |
| Arquivos de entrada enviados para uma execução | Até a execução terminar | Sozinho | **[Existe hoje]** quando a execução termina, é cancelada ou suspensa. Se o PC nunca pegar a execução ou perder a conexão no meio, ficam até o botão de apagar execuções antigas; apagar nesses casos também **[Em construção]** |
| Arquivos gerados pelos apps | Ficam no PC do cliente, não no Ziv | Pelo cliente | **[Existe hoje]** |
| Pacote de evidência de teste de versão nova | 7 dias | Sozinho | **[Existe hoje]** |
| Registro do console do teste | Junto com a versão | Sozinho só para rascunhos cancelados ou recusados (30 dias) | Nas versões publicadas, fica junto da versão **[Existe hoje]** |
| Rascunhos cancelados ou recusados | 30 dias | Sozinho | **[Existe hoje]** |
| Apps arquivados | 30 dias depois de arquivar | Sozinho | **[Existe hoje]** |
| Registros de ações (quem fez o quê) e de aprovações | **5 anos** | Sozinho | Hoje nada é apagado; apagar após 5 anos **[Em construção]** |
| Registro de aberturas de links externos | 5 anos | Sozinho | Hoje nada é apagado **[Em construção]** |
| Sessões vencidas | 30 dias depois de vencer | Sozinho | Hoje ficam na tabela, já sem valer **[Em construção]** |
| Cópias dos bancos dos apps compartilhados | 14 dias (diárias), 30 dias (demais) | Sozinho | **[Existe hoje]** |
| Cópia diária do banco inteiro | 7 no servidor; **30 dias** no bucket | No servidor, sozinho; no bucket, regra de ciclo de vida | Servidor **[Existe hoje]**; bucket **[Planejado]** |
| PCs ligados ao Ziv sem contato | 90 dias | Acesso retirado sozinho | **[Existe hoje]** |
| Registro de incidentes | 5 anos (Res. ANPD 15/2024) | Manual | **[A criar]** |
| Registros do sistema operacional do servidor | Padrão do sistema | Sozinho | **[Existe hoje]** |

## 3. Fim do contrato

1. O cliente tem **30 dias** depois do fim do contrato para baixar seus
   dados (apps, código, páginas e registros), em formato aberto.
2. Depois disso, o Ziv apaga todos os dados do cliente em até **60 dias**,
   inclusive das cópias de segurança (que somem sozinhas no prazo da
   cópia).
3. O Ziv entrega ao cliente uma declaração de exclusão.
4. Ficam guardados só os dados que a lei obrigar (por exemplo, fiscais), e
   só pelo prazo da lei.

**Hoje esses passos são feitos à mão pela equipe do Ziv.** Exportar tudo e
apagar uma empresa inteira com prova estão **[Em construção]** (Fase 2).

## 4. Pedidos de titulares

Quando uma pessoa pedir ao cliente para ver, corrigir ou apagar seus dados,
o Ziv ajuda o cliente em até **15 dias**. Exportar ou apagar os dados de uma
pessoa pelo próprio Ziv está **[Em construção]**; hoje é feito à mão.
Desativar uma pessoa (sem apagar) já existe.

## 5. Descarte

- Dados apagados do banco somem das cópias quando as cópias vencem.
- Dados de clientes nunca são copiados para fora dos sistemas listados.
- Discos e máquinas desligados no Google Cloud são apagados pelo próprio
  Google, conforme os termos dele.
