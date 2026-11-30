# Ziv: questionário de segurança respondido (base CAIQ v4.1)

**Versão 0.1 · 29/11/2026**

Respostas organizadas pelos 17 domínios da Cloud Controls Matrix (CCM v4.1)
da Cloud Security Alliance, a base do questionário CAIQ. As perguntas abaixo
são resumos nossos por tema; não são o texto oficial do CAIQ.

**Como usar:** quando um cliente pedir o CAIQ ou o CAIQ-Lite, baixar a
planilha oficial gratuita no site da CSA e preencher com estas respostas.
Se o cliente mandar o próprio questionário (SIG Lite ou outro), as respostas
daqui cobrem a maior parte.

**Legenda:** **Sim** = existe hoje · **Parcial** = existe em parte, explicado ·
**Não** = não existe hoje · **Em construção** / **Planejado** = ver documento
de segurança.

---

## A&A: Auditoria e garantia

| # | Pergunta | Resposta | Explicação |
|---|---|---|---|
| A&A-1 | Há política de auditoria e garantia? | Parcial | Políticas de segurança, acessos, desenvolvimento e retenção escritas (v0.1). Sem programa formal de auditoria. |
| A&A-2 | Há auditoria independente (ISO 27001, SOC 2)? | Não | Decisão de investimento em aberto. |
| A&A-3 | O cliente pode auditar? | Sim | DPA, Cláusula 10: uma vez por ano ou após incidente, com aviso de 30 dias. |
| A&A-4 | Há teste de invasão externo? | Não | Decisão de investimento em aberto. Revisões internas de segurança feitas em 2026-11 (modelo de ameaças e varredura). |

## AIS: Segurança de aplicações e interfaces

| # | Pergunta | Resposta | Explicação |
|---|---|---|---|
| AIS-1 | Há processo de desenvolvimento seguro? | Sim | Política de desenvolvimento seguro: desenho escrito, branch separado, testes, revisão, checagem automática. |
| AIS-2 | Há testes automáticos a cada mudança? | Sim | GitHub Actions: testes do servidor (com Postgres) e do site, `govulncheck`, `npm audit`. Hoje avisam, não bloqueiam. |
| AIS-3 | As APIs exigem autenticação? | Sim | Sessão por cookie (site), token com hash (Agente), OAuth 2.1 + PKCE S256 ou token de 90 dias (Claude/MCP). |
| AIS-4 | Há proteção contra CSRF, XSS e clickjacking? | Sim | Conferência de origem, recusa de pedidos de outro site, só JSON em alterações; CSP `script-src 'self'`, `frame-ancestors 'none'`, `X-Frame-Options: DENY`. Páginas HTML dos clientes (artifacts) abrem em iframe com sandbox. |
| AIS-5 | Há limite de tentativas? | Sim | 10 senhas erradas por e-mail a cada 15 min; limites por endereço em login, cadastro e pareamento. Os contadores ficam na memória e zeram ao reiniciar. |
| AIS-6 | Entradas são validadas no servidor? | Sim | Regras valem no servidor; consultas ao banco com parâmetros. |

## BCR: Continuidade de negócios e resiliência

| # | Pergunta | Resposta | Explicação |
|---|---|---|---|
| BCR-1 | Há cópias de segurança? | Sim | Diária, banco inteiro, cifrada com `age` (chave pública); 7 no servidor e 1 por dia num bucket do Google Cloud. |
| BCR-2 | As cópias ficam fora da máquina principal? | Sim | Bucket do Google Cloud, conta que só grava. Mesma região (EUA). |
| BCR-3 | A restauração foi testada? | Sim | Ensaio em 24/11/2026, sem erros. |
| BCR-4 | Há plano de continuidade e servidor reserva? | Parcial | Restauração a partir da cópia em máquina nova. Sem servidor reserva ligado; sem metas formais de tempo de recuperação. |
| BCR-5 | Há SLA de disponibilidade? | Não | A definir no contrato. |

## CCC: Controle de mudanças e configuração

| # | Pergunta | Resposta | Explicação |
|---|---|---|---|
| CCC-1 | Mudanças são controladas? | Sim | Git, branch por mudança, decisões de arquitetura registradas (ADR), publicação só pelo script de deploy. |
| CCC-2 | Há separação entre quem desenvolve e quem publica? | Não | Equipe de uma pessoa. Compensado por testes automáticos e assinatura do Agente com chave fora do servidor. |
| CCC-3 | A configuração do servidor é documentada? | Sim | Documento de infraestrutura no repositório; segredos fora do repositório. |
| CCC-4 | Mudanças nos apps dos clientes são controladas? | Sim | Versões com histórico, rascunho testado no PC antes, aprovação por líder e TI conforme a regra da empresa, volta para a versão anterior. |

## CEK: Criptografia e gestão de chaves

| # | Pergunta | Resposta | Explicação |
|---|---|---|---|
| CEK-1 | Dados em trânsito são cifrados? | Sim | TLS em todas as conexões externas (Let's Encrypt, HSTS de 1 ano). Portal e banco na mesma máquina, sem passar pela rede. |
| CEK-2 | Dados em repouso são cifrados? | Sim | Disco com criptografia padrão do Google Cloud; cofre em AES-256-GCM; cópias cifradas. |
| CEK-3 | Senhas são guardadas com hash forte? | Sim | bcrypt, custo 12. Sessões e tokens como SHA-256. |
| CEK-4 | Há rotação de chaves? | Sim | Cada valor do cofre leva a identidade da chave; troca com programa que recifra tudo. |
| CEK-5 | Chaves ficam num gerenciador (KMS/HSM)? | Não | Chave do cofre em arquivo de configuração no servidor. KMS **planejado** com o servidor no Brasil. Chaves de assinatura do Agente e de abertura das cópias ficam **fora** do servidor. |
| CEK-6 | Há chave separada por cliente? | Não | Uma chave do cofre para todas as empresas. **Planejado.** |

## DCS: Segurança do datacenter

| # | Pergunta | Resposta | Explicação |
|---|---|---|---|
| DCS-1 | Como é a segurança física? | Herdada | Datacenter do Google Cloud (`us-east1`). O Ziv não opera datacenter próprio. Certificações do Google Cloud disponíveis no site do Google. |

## DSP: Segurança e privacidade dos dados

| # | Pergunta | Resposta | Explicação |
|---|---|---|---|
| DSP-1 | Há inventário e caminho dos dados? | Sim | Documento de segurança, seções 3 e 9; DPA, Anexo I. |
| DSP-2 | Onde ficam os dados? | — | EUA (Google Cloud `us-east1`); arquivos gerados pelos apps ficam nos PCs do cliente. Servidor no Brasil **planejado**. |
| DSP-3 | Há DPA e cláusulas para transferência internacional? | Parcial | DPA em rascunho com as cláusulas-padrão da ANPD (Res. 19/2024), em revisão jurídica. |
| DSP-4 | Há política de retenção? | Sim | Política de retenção. Parte das exclusões ainda é manual (**em construção**). |
| DSP-5 | O cliente consegue apagar e exportar dados? | Parcial | Apagar histórico de execuções antigas pelo Admin: sim. Apagar empresa ou pessoa e exportar dados de uma pessoa: **em construção**; hoje feito à mão pela equipe do Ziv. |
| DSP-6 | Dados do cliente são usados para treinar IA? | Não | O servidor do Ziv não chama nenhuma IA. |
| DSP-7 | Há contato de privacidade (encarregado)? | Sim | Henry Kropp, `privacidade@[domínio, a criar]`. |
| DSP-8 | Há proteção contra senhas no código dos apps? | Sim | Envio com senha aparente é recusado (padrão ligado); `.env` sempre recusado. Busca por padrões. |

## GRC: Governança, risco e conformidade

| # | Pergunta | Resposta | Explicação |
|---|---|---|---|
| GRC-1 | Há política de segurança aprovada? | Sim | v0.1, aprovada pelo responsável em 29/11/2026, revisão anual. |
| GRC-2 | Há responsável pela segurança? | Sim | Henry Kropp. |
| GRC-3 | Há avaliação de riscos? | Parcial | Modelo de ameaças e roteiro de segurança por fases no repositório. Sem metodologia formal de riscos. |
| GRC-4 | O Ziv segue a LGPD? | Sim | Operador de dados; DPA, encarregado, plano de incidentes e retenção. |

## HRS: Segurança de pessoas

| # | Pergunta | Resposta | Explicação |
|---|---|---|---|
| HRS-1 | Há compromisso de sigilo? | Parcial | Exigido pela política para qualquer pessoa da equipe; hoje a equipe é só o fundador. |
| HRS-2 | Há treinamento de segurança? | Não | Planejado quando houver equipe. |
| HRS-3 | Acesso é retirado na saída? | Sim (política) | No mesmo dia, com troca das chaves conhecidas. |

## IAM: Identidade e acesso

| # | Pergunta | Resposta | Explicação |
|---|---|---|---|
| IAM-1 | Há controle de acesso por papéis? | Sim | Cargos com permissões separadas, áreas com líderes, acesso por app, aprovação da TI. |
| IAM-2 | Há SSO (SAML/OIDC)? | Não | Login com Google e Microsoft (OIDC) construído; **em construção** até os cadastros nos provedores. SAML se um cliente pedir. |
| IAM-3 | Há segundo fator (MFA)? | Não | Número por e-mail em navegador novo, para todos, construído; **em construção** até o envio de e-mail ser ligado. Com SSO, vale o segundo fator do provedor. |
| IAM-4 | Há política de senha? | Parcial | Mínimo de 8 caracteres e limite de tentativas. A pessoa troca a própria senha. Recuperação por e-mail: **em construção** (liga com o envio de e-mail). |
| IAM-5 | Sessões expiram? | Sim | 7 dias sem uso, máximo 30 dias. Cookie `HttpOnly`, `Secure`, `SameSite=Lax`. |
| IAM-6 | É possível desligar uma pessoa de uma vez? | Sim | Desativar derruba sessões, PCs e conexões do Claude. |
| IAM-7 | Há revisão periódica de acessos? | Sim | A cada 3 meses: o administrador marca quem continua e exporta em CSV. |
| IAM-8 | Acesso privilegiado da equipe do Ziv é controlado? | Sim | Servidor só por chave SSH; conta das cópias só grava; contas da equipe com segundo fator **[Henry confirmar]**. |

## IPY: Interoperabilidade e portabilidade

| # | Pergunta | Resposta | Explicação |
|---|---|---|---|
| IPY-1 | O cliente consegue levar os dados embora? | Parcial | Código dos apps em formato aberto; exportação completa da empresa **em construção** (hoje manual, em até 30 dias do fim do contrato). |
| IPY-2 | Há API documentada? | Parcial | API usada pelo site e ferramentas MCP para o Claude. |

## IVS: Infraestrutura e virtualização

| # | Pergunta | Resposta | Explicação |
|---|---|---|---|
| IVS-1 | A rede é segmentada? | Parcial | Só HTTPS aberto para fora; portal atende só a própria máquina; banco fechado para fora pelo firewall do Google; rede própria por app. As caixas dos apps alcançam o Postgres (protegido por usuário e senha por banco) e a internet. |
| IVS-2 | Os apps dos clientes ficam isolados? | Sim | Contêiner Podman sem privilégio de administrador, `--cap-drop=ALL`, `no-new-privileges`, limite de processos, memória e CPU; banco próprio por app, sem acesso ao banco do Ziv; sem acesso ao portal por dentro da máquina nem ao servidor de identidade do Google. |
| IVS-3 | Os apps podem acessar a internet? | Sim (limite) | Só pelo porteiro do Ziv, que anota cada site e recusa endereços internos. Sites proibidos pela empresa são barrados. A trava "só sites aprovados" vem ligada em empresas novas; nas antigas, a TI liga. |
| IVS-4 | Os clientes ficam separados entre si? | Sim (lógico) | Schema por empresa. Mesmo usuário de banco e mesma chave para todas; separação por credencial **planejada**. |
| IVS-5 | O sistema operacional é atualizado? | Sim | Ubuntu 24.04 LTS, que instala as atualizações de segurança sozinho no padrão da imagem do Google Cloud. **[Conferir na VM antes de enviar]** |

## LOG: Registros e monitoramento

| # | Pergunta | Resposta | Explicação |
|---|---|---|---|
| LOG-1 | Ações dos usuários são registradas? | Sim | Toda alteração: quem, quando, o quê, IP e navegador. Também entregas de senha ao Agente, ações do Claude que mudam algo, aprovações e aberturas de links externos. |
| LOG-2 | Leituras são registradas? | Não | Só alterações. Registro do que vai à IA **em construção**. |
| LOG-3 | O cliente vê os registros? | Sim | No Admin (os mais recentes). Exportação completa **planejada**. |
| LOG-4 | Registros são protegidos contra alteração? | Parcial | No mesmo banco, cobertos pela cópia diária cifrada; não imutáveis. |
| LOG-5 | Há monitoramento com alerta? | Não | **Planejado.** |
| LOG-6 | Por quanto tempo ficam? | — | Política: 5 anos. Hoje nada é apagado. |

## SEF: Gestão de incidentes

| # | Pergunta | Resposta | Explicação |
|---|---|---|---|
| SEF-1 | Há plano de resposta a incidentes? | Sim | Plano v0.1. |
| SEF-2 | Em quanto tempo o cliente é avisado? | — | Até 48 horas depois de confirmar incidente com dados pessoais. |
| SEF-3 | Há registro de incidentes? | Parcial | Previsto no plano (5 anos); registro a criar. |
| SEF-4 | O plano é testado? | Não | Teste anual **planejado**. |

## STA: Cadeia de fornecedores e transparência

| # | Pergunta | Resposta | Explicação |
|---|---|---|---|
| STA-1 | Há lista de suboperadores? | Sim | Google Cloud e Resend, com país e finalidade. |
| STA-2 | O cliente é avisado de mudanças? | Sim | 30 dias antes (90 dias para clientes do setor financeiro quando mudar país ou nuvem). |
| STA-3 | Há modelo de responsabilidade compartilhada? | Sim | Documento de segurança: o que é do Ziv, do provedor de nuvem e do cliente (pessoas, cargos, aprovações, conta de IA). |
| STA-4 | Que provedor de IA o Ziv usa? | — | Nenhum. A IA é contratada pelo cliente e entra pelo Claude Code de cada pessoa. |

## TVM: Ameaças e vulnerabilidades

| # | Pergunta | Resposta | Explicação |
|---|---|---|---|
| TVM-1 | Há varredura de bibliotecas vulneráveis? | Sim | `govulncheck` e `npm audit` a cada envio de código. |
| TVM-2 | Há prazo para corrigir? | Sim | Falha alta ou crítica em produção corrigida antes da próxima publicação. |
| TVM-3 | Há atualização automática de bibliotecas? | Não | **Planejado** (Dependabot ou similar). |
| TVM-4 | Há canal para relatar falhas? | Sim | `privacidade@[domínio, a criar]`. |

## UEM: Dispositivos (endpoints)

| # | Pergunta | Resposta | Explicação |
|---|---|---|---|
| UEM-1 | O que o Ziv instala nos PCs? | — | O Agente: instala sem administrador, na pasta do usuário, roda com as permissões do usuário e pode ser desinstalado pelo Windows. |
| UEM-2 | O Agente abre porta no PC? | Não | Só conexões de saída por HTTPS para o servidor do Ziv. |
| UEM-3 | Atualizações do Agente são verificadas? | Sim | Atualizações: assinatura ed25519 com chave fora do servidor; sem assinatura válida, não instala. A primeira instalação num PC novo não é conferida assim; assinatura Authenticode da Microsoft **planejada**. |
| UEM-4 | Como o PC é ligado e desligado do Ziv? | — | Pareamento aprovado por pessoa logada; token protegido pelo Windows (DPAPI); perde acesso após 90 dias sem contato ou ao desativar a pessoa. |
| UEM-5 | Os apps no PC rodam isolados? | Não | Rodam com as permissões do usuário do Windows. Código dos apps passa por aprovação, mas ainda não é assinado (**planejado**). |
| UEM-6 | Os computadores da equipe do Ziv são protegidos? | Sim (política) | Disco cifrado, bloqueio de tela, sistema atualizado, segundo fator nas contas. **[Henry confirmar no próprio PC]** |
