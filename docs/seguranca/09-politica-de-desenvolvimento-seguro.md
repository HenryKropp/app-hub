# Ziv: política de desenvolvimento seguro

**Versão 0.1 · 29/11/2026** · Aprovada por: Henry Kropp · Revisão: anual.

## 1. Objetivo

Fazer, testar e publicar o Ziv de um jeito que evite falhas de segurança e
que deixe rastro de cada decisão.

## 2. Como uma mudança nasce

1. **Desenho antes do código.** Mudança relevante começa com um desenho
   escrito e aprovado; decisões de arquitetura e segurança viram registro
   numerado no repositório (ADR).
2. **Código num branch separado**, nunca direto no principal.
3. **Testes automáticos** junto com o código. Correções de segurança vêm
   com teste que prova o furo fechado.
4. **Revisão** do código antes de juntar ao principal. Hoje é feita pelo
   responsável técnico com apoio de ferramenta de revisão por IA.
5. **Checagem automática a cada envio ao GitHub:** testes, `govulncheck`
   (falhas conhecidas nas bibliotecas Go) e `npm audit` (bibliotecas do
   site). **[Existe hoje]**
6. **Publicação** só pelo script de deploy, que compila, assina o Agente com
   a chave que fica fora do servidor e reinicia o serviço.

## 3. Regras de código

- Nada de senha, chave ou token no código ou no repositório.
- Toda entrada vinda de fora é conferida no servidor; regra que precisa
  valer sempre fica no servidor, nunca só na tela ou num texto para a IA.
- Consultas ao banco com parâmetros (sem montar SQL com texto do usuário).
- As telas do Ziv não carregam script, fonte ou rastreador de terceiros (CSP
  `script-src 'self'`). Páginas HTML dos clientes abrem isoladas, em
  moldura com sandbox.
- Cabeçalhos de segurança em todas as respostas (HSTS, CSP,
  `X-Frame-Options`, `nosniff`, `Referrer-Policy`).
- Versão do Go fixada no projeto e atualizada quando sai correção de
  segurança.

## 4. Bibliotecas de terceiros

- Preferir poucas bibliotecas e bem mantidas.
- Falha alta ou crítica conhecida numa biblioteca que vai para produção é
  corrigida antes da próxima publicação; falha em ferramenta só de
  desenvolvimento é corrigida no ciclo seguinte.

## 5. Uso de IA no desenvolvimento

O Ziv é desenvolvido com apoio de IA (Claude Code). Dados de clientes não
são usados nesse trabalho; o código gerado passa pelas mesmas regras,
testes e revisão.

## 6. Situação de hoje e próximos passos

| Item | Situação |
|---|---|
| Testes e checagem de bibliotecas a cada envio | **[Existe hoje]** |
| A checagem **bloquear** a junção ao principal e o deploy quando falha | **[Planejado]** (hoje só avisa; o script de deploy não confere a checagem) |
| Atualização automática de bibliotecas (Dependabot ou similar) | **[Planejado]** |
| Teste de invasão por empresa de fora | Decisão de investimento em aberto |
| Assinatura Authenticode do Agente e assinatura do código dos apps | **[Planejado]** |
