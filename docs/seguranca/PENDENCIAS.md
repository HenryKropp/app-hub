# O que falta para os documentos de segurança valerem

**29/11/2026.** Lista para o Henry: o que levar ao advogado, o que decidir e
o que providenciar. Nada aqui foi feito no servidor.

## A. Levar ao advogado

1. **DPA (`02-dpa.md`) inteiro**, em especial:
   - quem é o "exportador" na transferência aos EUA (nossa leitura: o Ziv,
     como operador, ao Google, por ordem do cliente; Opção B da Cláusula 4
     das cláusulas-padrão);
   - anexar o **texto oficial, sem alteração**, das Seções I a III das
     cláusulas-padrão da ANPD (Res. CD/ANPD nº 19/2024, Anexo II, com a
     retificação de 18/08/2025); citar não basta;
   - conferir se o Google Cloud e a Resend já oferecem essas cláusulas nos
     termos deles ou se é preciso assinar à parte (o prazo de adaptação
     acabou em agosto de 2025);
   - limite de responsabilidade e foro (Cláusulas 12 e 13);
   - se o Ziv dá ao cliente um modelo do aviso sobre transferência que ele
     precisa publicar no site.
2. **Anexo financeiro (`03-anexo-financeiro-cmn-4893.md`)**:
   - conferir o art. 17 da **Res. BCB 85/2021** (corretoras, instituições
     de pagamento, distribuidoras), que não conferimos item por item;
   - os prazos de aviso (90 dias para mudar país ou nuvem) e a cláusula de
     acesso do Banco Central;
   - se entra SLA de disponibilidade.
3. **Contrato de prestação de serviços e termos de uso**: ainda não existem.
   O DPA é um anexo deles.

## B. Henry decide ou providencia

1. **Abrir a empresa** (razão social, CNPJ, endereço). Sem ela, nenhum
   contrato pode ser assinado. Os documentos têm `[A PREENCHER]` nesses
   lugares.
2. **Domínio próprio e e-mail `privacidade@`**. Já estava na lista (links
   externos). Até lá, os documentos dizem "a criar".
3. **Ato de nomeação do encarregado**: documento simples, datado e
   assinado, dizendo que o Henry é o encarregado (Res. ANPD 18/2024,
   art. 3º). Indicar também um **substituto**.
4. **Publicar no site** o nome e o contato do encarregado e a lista de
   suboperadores (pode ser junto com a futura página de segurança).
5. **Bucket das cópias:** criar a regra que apaga cópias com mais de 30 dias
   (regra de ciclo de vida no console do Google Cloud). Hoje as cópias no
   bucket nunca são apagadas, e a política de retenção promete 30 dias.
   (A política de 30 dias que existe hoje só impede apagar **antes**.)
6. **Segunda cópia das chaves** (assinatura do Agente e abertura das
   cópias), que já estava pendente da Fase 0.
7. **Confirmar** antes de mandar o questionário a um cliente: segundo fator
   ligado nas contas Google Cloud, GitHub e e-mail; BitLocker no PC; e que a
   VM instala as atualizações de segurança sozinha.
8. **Criar o registro de incidentes** (uma planilha fora do servidor basta).
9. **Decisões de investimento** (fora desta etapa): teste de invasão,
   ferramenta de conformidade, ISO 27001, servidor no Brasil.

## C. O que os documentos dizem que ainda não existe

Para ninguém prometer mais do que o produto faz. Cada item está marcado nos
documentos como "em construção" ou "planejado":

- Login com Google/Microsoft, segundo fator por e-mail e "esqueci minha
  senha" (Fase 1): construídos e no ar desde 30/11/2026, mas só ligam com
  domínio próprio, Resend e os cadastros na Microsoft e no Google.
- Registro do que vai para a IA;
  apagar pessoa ou empresa; exportar dados de uma pessoa; apagar dados
  antigos sozinho (Fase 2).
- Servidor no Brasil, híbrido, Ziv inteiro no cliente, chave por empresa,
  KMS (Fase 3).
- Monitoramento com alerta, servidor reserva, SLA.
- Assinatura do código dos apps e Authenticode do Agente.
- Checagem do GitHub que bloqueia a mudança quando falha; Dependabot.

## D. Achados da conferência que valem uma correção no código

Não são desta etapa (só documentos). Ficam anotados para o roteiro:

- `threat_model.md` diz que criar empresa exige senha de administrador; hoje
  o cadastro de empresa é aberto (com limite de 20 empresas no total e 10 por
  dia).
- O ADR 048 fala em "trava de retenção" do bucket; o passo a passo manda não
  travar (só política de 30 dias).
- Leituras feitas pelo Claude não entram no registro de ações (Fase 2 já
  prevê).
- Registros de ações, aberturas de links e sessões vencidas nunca são
  apagados (Fase 2, "apagar dados antigos sozinho").
- O token dos links externos fica guardado sem hash.
- Execuções que o PC nunca pegou, ou em que o PC perdeu a conexão, guardam
  os arquivos de entrada até alguém apagar as execuções antigas.
- O registro do console do teste fica para sempre nas versões publicadas.
- O mascaramento de senhas só reconhece valores do cofre com 4 caracteres ou
  mais.
- O script de deploy não confere se a checagem do GitHub passou.
