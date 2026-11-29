> **RASCUNHO, PARA REVISÃO DE ADVOGADO. NÃO ASSINAR NESTA FORMA.**
> Versão 0.1 · 29/11/2026. As notas "**Para o advogado**" saem da versão
> final.

# Anexo para instituições reguladas pelo Banco Central

**Anexo ao contrato de prestação de serviços da plataforma Ziv e ao DPA**

Este anexo vale quando o Cliente for instituição autorizada a funcionar pelo
Banco Central do Brasil (BCB) e tratar o Ziv como serviço de processamento,
armazenamento de dados ou computação em nuvem, nos termos da **Resolução CMN
nº 4.893/2021** (arts. 11 a 17) ou, conforme o tipo de instituição, da
**Resolução BCB nº 85/2021**.

O Ziv é um serviço em nuvem do tipo **software como serviço (SaaS)** (Res.
CMN 4.893, art. 13, III).

> **Para o advogado:** desde 1º/3/2024 (Res. CMN 5.117/2024), instituições
> de pagamento, corretoras e distribuidoras de títulos e valores mobiliários,
> corretoras de câmbio e administradoras de consórcio seguem a Res. BCB
> 85/2021, não a 4.893. A estrutura parece igual, mas não conferimos o texto
> do art. 17 da Res. BCB 85 item por item. Ajustar a referência ao tipo de
> cliente.

## Cláusula 1. Países e regiões (art. 17, I)

1.1. Os serviços são prestados e os dados armazenados, processados e
gerenciados em:

| País | Região | Para quê |
|---|---|---|
| Estados Unidos | Google Cloud `us-east1` (Carolina do Sul) | Servidor, banco de dados e cópias de segurança |
| Estados Unidos | Resend | Envio de e-mail com código de links externos (só quando usado) |
| Brasil | Computadores do próprio Cliente | Execução dos apps pelo Agente do Ziv; arquivos gerados ficam ali |

1.2. O Ziv não muda os países ou regiões sem aviso prévio de **90 dias**
ao Cliente (ver Cláusula 6), salvo para atender ordem de autoridade.

1.3. **[Planejado]** Servidor no Brasil e instalação na nuvem do próprio
Cliente.

> **Para o advogado:** como os dados ficam nos EUA, o Cliente precisa
> conferir se há convênio de troca de informações entre o BCB e as
> autoridades supervisoras dos EUA (art. 16, I). Sem convênio, o Cliente
> precisa pedir **autorização ao BCB com 60 dias de antecedência** da
> contratação (art. 16, § 1º). A comunicação ao BCB depois de contratar
> (art. 15: até 10 dias) também é do Cliente. O aviso de 90 dias na 1.2 dá
> folga para esses 60 dias; ajustar se preciso.

## Cláusula 2. Medidas de segurança (art. 17, II)

O Ziv adota, na transmissão e no armazenamento dos dados, as medidas do
documento de segurança do Ziv (Anexo II do DPA), entre elas: HTTPS em todas
as conexões, cofre em AES-256-GCM, senhas em bcrypt, cópias cifradas com
chave guardada fora do servidor, criptografia em repouso do provedor de
nuvem e atualização do Agente com assinatura digital.

## Cláusula 3. Segregação e controle de acesso (art. 17, III)

Durante todo o contrato, o Ziv mantém:

a) **segregação lógica** dos dados do Cliente: schema próprio no banco, com
conexão que só enxerga esse schema, e banco próprio para cada app
compartilhado;

b) **controles de acesso**: cargos, áreas, acesso por app, aprovações,
desativação de pessoas, limite de tentativas, sessões que vencem e registro
de ações com IP e navegador.

> **Para o advogado:** a segregação é lógica, não física: um mesmo usuário
> de banco e uma mesma chave de cofre servem a todas as empresas. Isso está
> dito no documento de segurança. A norma aceita "controles físicos ou
> lógicos" (art. 12, II, g).

## Cláusula 4. Fim do contrato (art. 17, IV)

4.1. Na extinção do contrato, o Ziv:

a) **transfere** os dados ao Cliente ou ao novo prestador que o Cliente
indicar, em formato aberto, em até **30 dias**;

b) **exclui** os dados, inclusive das cópias de segurança, em até **60 dias**
depois de o Cliente confirmar que recebeu os dados íntegros e disponíveis, e
entrega declaração de exclusão.

4.2. Hoje a transferência e a exclusão são feitas manualmente pela equipe
do Ziv; ferramentas próprias estão **[Em construção]**.

## Cláusula 5. Acesso do Cliente a informações (art. 17, V)

O Ziv dá ao Cliente acesso a:

a) informações para conferir as Cláusulas 1 a 3: o documento de segurança, a
lista de suboperadores, o questionário de segurança respondido e as
políticas;

b) certificações e relatórios de auditoria independente, **quando houver**.
Hoje o Ziv **não tem** certificação (ISO 27001, SOC 2) nem teste de invasão
externo;

c) informações e ferramentas para acompanhar o serviço: o painel de
administração (pessoas, apps, execuções, aprovações, registros de ações e
conexões do Claude) e relatório de incidentes, a pedido. Monitoramento de
disponibilidade com relatório está **[Planejado]**.

## Cláusula 6. Subcontratação (art. 17, VI)

O Ziv **notifica** o Cliente antes de subcontratar serviço relevante ou de
trocar suboperador, com **90 dias** de antecedência quando a mudança afetar
países, regiões ou o provedor de nuvem, e **30 dias** nos demais casos.

## Cláusula 7. Acesso do Banco Central (art. 17, VII)

O Ziv permite ao **Banco Central do Brasil** acesso a este contrato, à
documentação e às informações sobre os serviços prestados, aos dados
armazenados e às informações sobre seu processamento, às cópias de segurança
dos dados e informações, e aos códigos de acesso aos dados e informações.

## Cláusula 8. Determinações do Banco Central (art. 17, VIII)

O Ziv colabora com as medidas que o Cliente precisar adotar por
determinação do BCB, inclusive mudança de local dos dados, transferência ou
extinção do serviço.

## Cláusula 9. Limitações (art. 17, IX)

O Ziv mantém o Cliente informado, sem demora, sobre limitações que possam
afetar a prestação dos serviços ou o cumprimento da legislação e da
regulamentação, inclusive incidentes (DPA, Cláusula 9: aviso em até 48 h) e
interrupções relevantes.

## Cláusula 10. Regime de resolução (art. 17, parágrafo único)

Se o BCB decretar regime de resolução do Cliente, o Ziv:

a) dá ao responsável pelo regime **acesso pleno** a contratos, dados,
informações, cópias de segurança e códigos de acesso;

b) avisa com **pelo menos 30 dias** de antecedência qualquer intenção de
interromper o serviço, aceita prorrogar esse prazo por mais 30 dias se o
responsável pedir, e cumpre esse aviso inclusive se a interrupção vier de
falta de pagamento do Cliente.

## Cláusula 11. Continuidade (arts. 16, IV, e 19)

O Ziv mantém cópia diária cifrada fora da máquina principal e procedimento
de restauração ensaiado. Não há, hoje, servidor reserva ligado; o tempo de
volta depende de subir nova máquina a partir da cópia. O Cliente deve
considerar isso no seu plano de continuidade.

> **Para o advogado:** o Ziv ainda não tem SLA de disponibilidade nem
> metas de tempo de recuperação. Decidir se entra no Contrato Principal.

## Cláusula 12. Versões de software (art. 12, § 3º)

Cada mudança no código do Ziv passa por testes automáticos e checagem de
falhas conhecidas nas bibliotecas, no GitHub. Hoje essa checagem avisa, mas
não impede a publicação; fazer o deploy exigir a checagem verde está
**[Planejado]**. Versões novas dos apps do Cliente passam pelas aprovações
configuradas por ele: antes da aprovação, a versão é testada uma vez no PC de
quem a enviou; nas execuções do dia a dia roda sempre a versão aprovada.
