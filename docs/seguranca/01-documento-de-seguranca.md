# Ziv: segurança e caminho dos dados

**Versão 0.2 · 30/11/2026** · Público: equipes de TI, segurança e privacidade
que avaliam o Ziv. Conferido contra o código em produção nessa data.

Neste documento, cada item leva uma de três marcas:

- **[Existe hoje]**: está no ar.
- **[Em construção]**: está sendo construído agora; ainda não vale para clientes.
- **[Planejado]**: está no roteiro, sem construção iniciada.

Quando algo ainda não existe, dizemos isso. Preferimos que a TI saiba
exatamente o que recebe.

---

## 1. O que é o Ziv

O Ziv é uma plataforma em que a empresa publica e roda seus apps internos
(scripts, planilhas automatizadas, pequenos sistemas). Cada app ganha ficha,
dono, controle de quem usa, aprovações e histórico. Há três partes:

| Parte | O que faz | Onde roda |
|---|---|---|
| **Portal** | Site e servidor: pessoas, apps, versões, aprovações, cofre de senhas, registros | Servidor do Ziv |
| **Agente** | Programa pequeno no Windows que roda os apps no computador de quem clicou | PC de cada pessoa |
| **Conexão com o Claude (MCP)** | Deixa o Claude Code da pessoa consultar e publicar apps no Ziv | Portal (o Claude chama o Ziv) |

Há também os **apps compartilhados**: apps que ficam ligados o tempo todo e
rodam numa caixa isolada (contêiner) no servidor.

## 2. Formas de instalação

| Forma | Situação | O que fica onde |
|---|---|---|
| **Nuvem do Ziv** | **[Existe hoje]** | Portal, banco e apps compartilhados no servidor do Ziv (Google Cloud, Carolina do Sul, EUA). Os apps comuns rodam nos PCs do cliente pelo Agente. |
| **Nuvem do Ziv no Brasil** | **[Planejado]** | Igual à anterior, com servidor em São Paulo, banco cifrado e monitoramento. |
| **Híbrido** | **[Planejado]** | O portal fica com o Ziv; apps, arquivos e senhas rodam numa máquina na nuvem do próprio cliente. |
| **Ziv inteiro no cliente** | **[Planejado]** | Portal, banco e apps na infraestrutura do cliente. |

**Importante sobre a forma de hoje:** os dados ficam nos **Estados Unidos**
(região `us-east1` do Google Cloud). Isso é transferência internacional de
dados pela LGPD. O contrato de tratamento de dados (DPA) cobre esse ponto.

Mesmo hoje, boa parte do trabalho não sai da empresa: os apps comuns rodam no
PC de quem clicou, e **os arquivos que eles geram ficam no PC**. O servidor
guarda só o nome, o tamanho e a data de cada arquivo. Quando a pessoa baixa
um resultado pelo navegador, o arquivo passa pelo servidor direto para o
navegador, sem ser gravado.

## 3. Caminho dos dados

```
 Navegador da pessoa ──HTTPS──┐
                              │
 Claude Code da pessoa ─HTTPS─┤      SERVIDOR DO ZIV (Google Cloud, EUA)
   (MCP, OAuth)               ▼     ┌────────────────────────────────────┐
                         ┌────────┐ │  Portal (só atende a própria       │
                         │ Caddy  │─┼─▶ máquina) ──▶ Postgres (um        │
                         │ (TLS)  │ │                  schema por empresa)│
                         └────────┘ │  Apps compartilhados em caixas     │
                              ▲     │  isoladas, cada uma com seu banco  │
                              │     └──────────────┬─────────────────────┘
 Agente no PC ──HTTPS (o Agente                    │ cópia diária cifrada
   chama; o servidor nunca                         ▼
   abre conexão para o PC)             Bucket no Google Cloud (EUA)
```

### 3.1 Navegador → portal **[Existe hoje]**
- Todo acesso é por HTTPS (certificado Let's Encrypt, renovado sozinho), com
  HSTS de 1 ano.
- O portal só atende pedidos da própria máquina. Quem chega de fora passa
  pelo Caddy, que cuida do HTTPS e informa o endereço real de quem pediu.

### 3.2 Agente → portal **[Existe hoje]**
- **O Agente sempre inicia a conversa**, por HTTPS de saída. Ele pergunta ao
  portal, a cada até 25 segundos, se há algo a fazer. Não há porta aberta no
  PC nem conexão vinda de fora.
- **O que o portal manda ao Agente:** o código do app a rodar, as entradas
  que a pessoa digitou e os arquivos de entrada que ela enviou.
- **Senhas do app** (do cofre) não vão junto. O Agente as busca uma única vez
  por execução, guarda só na memória e as passa ao app. Cada entrega fica
  registrada.
- **O que o Agente devolve:** se deu certo ou errado, a mensagem de erro e a
  lista dos arquivos gerados (nome, tamanho, data). Em testes de versão nova,
  também o registro do console (com as senhas do cofre trocadas por ••••) e
  um pacote de evidência de até 20 MB, apagado em 7 dias.

### 3.3 Claude → portal (MCP) **[Existe hoje]**
Ver seção 9, "O que vai para a IA".

### 3.4 Apps compartilhados **[Existe hoje]**
- Cada app roda numa caixa (contêiner Podman sem privilégio de administrador)
  com rede própria, limite de memória, de CPU e de processos, sem nenhuma
  permissão especial do sistema (`--cap-drop=ALL`, `no-new-privileges`).
- A caixa não alcança o portal por dentro da máquina e não alcança o
  servidor de identidade do Google (conferido de dentro de uma caixa em
  27/11/2026). Como tem internet, ela chega ao endereço público do Ziv como
  qualquer pessoa de fora, sujeita ao mesmo login.
- Cada app que usa banco ganha um banco só dele, com usuário e senha
  próprios. A caixa alcança o Postgres (é onde fica o banco do app), mas
  nenhum app consegue abrir o banco do Ziv: falta a senha e o acesso ao banco
  do Ziv é negado a outros usuários.
- Para abrir um app compartilhado, a pessoa precisa estar logada no Ziv e ter
  permissão naquele app.
- **Sites que os apps acessam [Existe hoje]:** cada app declara os sites que
  usa; a aprovação de uma pessoa libera esses sites. A empresa mantém uma
  lista de sites proibidos: versão que usa site proibido é recusada. Toda
  saída do servidor passa por um porteiro, que recusa endereços internos
  (inclusive o servidor de metadados da nuvem) e anota site, horário e
  volume (não o conteúdo; https não é aberto). A TI vê isso em "Sites que
  este app usa" e no Admin.
- **Trava "Bloquear sites fora da lista":** ligada nas empresas novas;
  desligada nas que já usavam o Ziv antes de 30/11/2026, que só anotam e
  barram os proibidos até a TI ligar. Ligada, o app não alcança nenhum site
  fora da lista e, se o porteiro falhar, o app fica sem saída (falha
  fechada).
- **No PC** o Agente anota os sites e barra os proibidos, mas não trava: um
  app que ignora o proxy sai direto. Com configuração automática de proxy
  (PAC) o Agente não anota e avisa.

### 3.5 Links externos **[Existe hoje]**
Quem tem a permissão pode gerar um link para mostrar uma página (artifact) a
alguém sem conta no Ziv. O link vence (7, 30, 90 ou 365 dias), pode ser
cancelado e, se exigido, só abre com um código de 6 dígitos enviado por
e-mail (vale 10 minutos, 5 tentativas). Só versões aprovadas podem ser
compartilhadas quando a empresa usa aprovações.

## 4. Separação entre empresas **[Existe hoje]**

- Cada empresa tem um **schema próprio** no Postgres. A conexão de cada
  empresa só enxerga o próprio schema.
- O endereço da empresa (`/w/<empresa>`) só escolhe a empresa; o login e as
  permissões são conferidos dentro dela.
- **Limite conhecido:** a separação é lógica. Um único usuário de banco serve
  todas as empresas e uma única chave cifra o cofre de todas. Uma chave por
  empresa e um usuário de banco por empresa estão no roteiro **[Planejado]**.
  Na forma "Ziv inteiro no cliente", o cliente fica com banco e chave só dele.

## 5. Criptografia

| Onde | Como | Situação |
|---|---|---|
| Na rede (internet) | TLS (HTTPS) em tudo: navegador, Agente, Claude | **[Existe hoje]** |
| Senhas das pessoas | bcrypt, custo 12; o Ziv nunca guarda a senha | **[Existe hoje]** |
| Sessões, tokens do Agente e do Claude | Guardados só como hash SHA-256 | **[Existe hoje]** |
| Cofre de senhas dos apps | AES-256-GCM (ver seção 6) | **[Existe hoje]** |
| Cópias dos bancos dos apps compartilhados | AES-256-GCM em blocos, mesma chave do cofre | **[Existe hoje]** |
| Cópia diária do banco inteiro | `age` com chave pública; a chave que abre fica fora do servidor (seção 8) | **[Existe hoje]** |
| Disco do servidor | Criptografia padrão do Google Cloud em repouso | **[Existe hoje]** |
| Token do Agente no PC | Protegido pelo Windows (DPAPI), preso ao usuário e ao PC | **[Existe hoje]** |
| Banco com chave gerenciada (KMS) | Chave do cofre num gerenciador de chaves | **[Planejado]** (servidor no Brasil) |

A conversa entre o portal e o Postgres não usa TLS porque os dois estão na
mesma máquina e não passam pela rede. O Postgres não é alcançável de fora
(bloqueado pelo firewall do Google).

## 6. Cofre de senhas dos apps **[Existe hoje]**

Os apps precisam de senhas e chaves (de um banco, de um sistema). Elas ficam
no **cofre do app**, nunca no código.

- Cifradas com **AES-256-GCM**. Cada valor leva a identidade da chave que o
  cifrou, o que permite **trocar a chave** sem perder nada (há um programa que
  recifra tudo na chave nova).
- **Depois de salvas, ficam escondidas:** a tela mostra só o nome e se está
  preenchida. Só o dono do app ou um administrador pode clicar em "Mostrar"
  para ver o valor, e cada vez fica registrada.
- Chegam ao app só na hora de rodar: na caixa do app compartilhado, como
  variáveis de ambiente; no PC, entregues uma vez ao Agente, só na memória.
- **Nunca são enviadas ao Claude.** Quando o Claude ajuda a configurar um app,
  os valores vão do PC direto ao Ziv por um link de uso único (30 minutos),
  fora da conversa.
- **Recusa de senhas no código:** ao publicar um app ou uma página, o Ziv
  procura senhas e chaves escritas no código (padrões de chaves de nuvem, de
  IA e atribuições como `senha=`). Com a proteção ligada (o padrão), o envio
  é recusado. Arquivos `.env` são recusados sempre. A busca é por padrões e
  pode deixar passar algo fora deles.

## 7. Quem entra e o que pode fazer

### 7.1 Login **[Existe hoje]**
- E-mail e senha (mínimo de 8 caracteres), com limite de tentativas: 10
  senhas erradas por e-mail a cada 15 minutos, além de limites por endereço.
- Cookie de sessão protegido (`HttpOnly`, `Secure`, `SameSite=Lax`). A
  sessão cai após **7 dias sem uso** e dura no máximo **30 dias**.
- Proteções contra pedidos forjados de outros sites (CSRF): conferência de
  origem, recusa de pedidos de outro site e só JSON nas alterações.

### 7.2 Contas e sessões **[Existe hoje]**
- Trocar a própria senha (derruba os outros aparelhos).
- **Aparelhos conectados:** cada pessoa vê e encerra as próprias sessões; o
  administrador desconecta alguém de todos os aparelhos sem desativá-lo.
  Trocar o cargo derruba as sessões da pessoa.
- **Revisão de acessos a cada 3 meses:** quem gerencia pessoas marca
  "continua" ou "remover" para cada pessoa e exporta em CSV para a TI.

### 7.3 Construído, ligado quando houver envio de e-mail e cadastros **[Em construção]**
O código está em produção, mas estes itens ainda não valem para clientes:
dependem do domínio próprio do Ziv, do envio de e-mail e dos cadastros na
Microsoft e no Google.
- **Entrar com Microsoft ou Google** (OpenID Connect com PKCE). A empresa
  liga o domínio dela e pode exigir a conta da empresa: senha deixa de valer
  para as pessoas do domínio (menos quem gerencia pessoas, para o caso de o
  provedor cair).
- **Segundo fator:** número de 6 dígitos por e-mail depois da senha certa,
  para todos, inclusive administradores, sempre que a pessoa entra por um
  navegador novo. Quem entra com Microsoft ou Google usa o segundo fator do
  provedor.
- **Esqueci minha senha** por link de uso único no e-mail.
- Lembrete da revisão de acessos por e-mail.

**[Planejado]**, se um cliente pedir: app autenticador (TOTP), SAML e SCIM.

### 7.4 Permissões **[Existe hoje]**
- **Cargos** com permissões separadas (registrar apps, ver tudo, gerir
  pessoas, gerir servidor, compartilhar por link, aprovar como TI, usar o
  Claude etc.), **áreas** com líderes e **acesso por app**.
- **Aprovações:** app ou página nova passa pelo líder da área e, se a
  empresa quiser, pela TI. A empresa escolhe se toda versão nova precisa de
  aprovação, só as de risco ou só a primeira. Nas execuções do dia a dia
  roda sempre a versão aprovada. Antes da aprovação, a versão nova é testada
  uma vez no PC de quem a enviou, com as senhas do cofre que ela declara,
  para o aprovador ver o resultado. Empresa nova começa com aprovações ligadas, salvo escolha
  contrária na criação.
- **Desativar pessoa:** derruba as sessões, desconecta os computadores e as
  conexões do Claude dela, de uma vez. Se ela estiver com um app
  compartilhado aberto, perde o acesso em até 5 minutos. Ninguém desativa a
  si mesmo nem o último gestor.

### 7.5 Agente no PC **[Existe hoje]**
- Instala sem administrador, na pasta do usuário, e roda com as permissões do
  usuário do Windows. Pode ser desinstalado pelo Windows.
- **Ligar um PC exige aprovação de uma pessoa logada** no Ziv (o pedido vale
  10 minutos).
- PC sem contato há 90 dias perde o acesso sozinho.
- **Atualizações assinadas:** o Agente só instala versão nova com assinatura
  digital (ed25519) válida. A chave que assina **não fica no servidor**, então
  quem tomasse o servidor não conseguiria trocar o programa nos PCs já
  ligados. O instalador baixado num PC novo ainda não tem essa conferência.
- **Limites conhecidos:** o código dos apps ainda não é assinado; quem
  tomasse o servidor poderia mandar um app rodar nos PCs. O programa do Agente
  ainda não tem a assinatura Authenticode da Microsoft. Os dois estão no
  roteiro **[Planejado]**. Os apps rodam com as permissões do usuário; o
  Agente não é uma caixa isolada.

## 8. Cópias de segurança e continuidade

| Cópia | Como | Guarda | Situação |
|---|---|---|---|
| Banco inteiro (todas as empresas e bancos dos apps) | Diária, cifrada com chave **pública**: o servidor grava, mas **não consegue abrir** as próprias cópias. A chave que abre fica com o responsável técnico do Ziv, fora do servidor. | 7 no servidor; 1 por dia num bucket do Google Cloud (EUA), enviada por uma conta que só grava (não lê nem apaga) | **[Existe hoje]** |
| Bancos dos apps compartilhados | Diárias e antes de cada publicação, cifradas | 14 dias (diárias) e 30 dias (as demais) | **[Existe hoje]** |
| Apagar sozinho as cópias do bucket após 30 dias | Regra de ciclo de vida no bucket | 30 dias | **[Planejado]** |

A restauração foi ensaiada em 24/11/2026 num banco vazio, sem erros.

**Limites conhecidos:** não há servidor reserva; se o servidor cair, o
serviço volta restaurando a cópia em outra máquina. Não há ainda
monitoramento com alerta automático **[Planejado]**.

## 9. O que vai para a IA

**O servidor do Ziv não chama nenhuma IA.** O Ziv não contrata provedor de
IA e não manda dados a nenhum por conta própria.

A IA entra pelo **Claude Code de cada pessoa**, com a conta de IA que **o
cliente contrata** (por exemplo, plano empresarial da Anthropic). O Claude se
conecta ao Ziv por MCP, com login OAuth 2.1 + PKCE, aprovado pela pessoa numa
tela do Ziv. O Claude enxerga só o que aquela pessoa enxerga.

**O que o Ziv pode devolver ao Claude**, quando a pessoa pede:

| Pedido | O que volta |
|---|---|
| Buscar e ver apps e páginas | Nome, resumo, área, entradas, saídas, versão (não o HTML das páginas) |
| Rodar e ver execuções | Situação, mensagem de erro, pasta e **nomes** dos arquivos gerados |
| Ver teste de versão nova | Etapas do teste e registro do console, com senhas mascaradas |
| Baixar arquivo de teste | **Conteúdo** de um arquivo gerado no teste (texto até 200 KB; só dono ou administrador) |
| Ver registro do app compartilhado e problemas | Trechos de registro, com senhas mascaradas |
| Usar uma skill da empresa | Texto da skill e, um por vez, os arquivos de apoio (só as skills que a pessoa vê; cada uso fica anotado) |
| ▶ Rodar uma skill no meu Claude | A skill é copiada para a pasta escolhida no PC e o Claude Code roda lá, com a pessoa aprovando as ações. O Agente recusa a pasta pessoal ou qualquer pasta acima dela e nunca envia `.claude` nem `.claude.json`. Ao fechar, sobem ao Ziv o texto final (lido do arquivo de sessão, quando legível) e os arquivos gerados na pasta (até 10 MB e 100 arquivos), guardados por 90 dias |

"Senhas mascaradas" quer dizer: os valores guardados no cofre daquele app
(com 4 caracteres ou mais) são trocados por •••• antes de sair. Uma senha que
não está no cofre, ou que o app escreveu de outro jeito (codificada, em
partes), não é reconhecida.

**O que nunca vai ao Claude pelo Ziv:** senhas do cofre e o código guardado
dos apps. Ao publicar, o código vai do PC ao Ziv por um envio direto, sem
passar pela conversa (mas o Claude Code da pessoa já leu o código no PC para
ajudar a fazê-lo).

**Controles do cliente [Existe hoje]:** a permissão "usar o Claude" é por
cargo; o administrador vê e cancela as conexões do Claude; a empresa pode
exigir que certos apps só sejam publicados pelo Claude.

**[Em construção] (Fase 2):** registro do que cada pessoa mandou à IA pelo
Ziv, regras que a TI liga (por exemplo, não devolver CPF) e painel de uso de
IA para o gestor. Hoje as leituras feitas pelo Claude **não** entram no
registro de ações; só as alterações entram.

**Sobre o provedor de IA:** retenção, treino com dados e região dependem do
contrato do cliente com o provedor. Nos planos comerciais da Anthropic, por
padrão os dados não são usados para treinar modelos; a TI deve confirmar
isso no contrato dela.

## 10. Registros de ações **[Existe hoje]**

- Toda alteração feita por uma pessoa logada fica registrada **antes** de
  acontecer e é completada com o resultado: quem, quando, o quê, endereço IP
  e navegador. Sem senha, token ou conteúdo.
- Também ficam registradas: cada entrega de senha a um Agente, as alterações
  feitas pelo Claude, mudanças de regras, de acesso e de aprovação (com antes
  e depois) e cada abertura de link externo.
- O administrador vê os registros no Admin.
- **Limites conhecidos:** leituras não são registradas; os registros ficam
  no mesmo banco (protegidos pela cópia diária, mas não imutáveis); a tela
  mostra os mais recentes e ainda não há exportação completa **[Planejado]**.

## 11. Ciclo de vida dos dados

Prazos detalhados na **Política de retenção**. Resumo:

- **Enquanto durar o contrato:** o histórico de execuções fica até o
  administrador do cliente apagar (há um botão para apagar execuções mais
  antigas que N dias). Registros de ações: 5 anos.
- **Já apaga sozinho [Existe hoje]:** evidências de teste (7 dias), rascunhos
  cancelados (30 dias), apps arquivados (30 dias), cópias dos bancos dos apps
  (14 ou 30 dias), PCs sem contato (90 dias), arquivos de entrada das
  execuções (quando a execução termina ou é cancelada).
- **Fim do contrato:** o cliente baixa os dados em até 30 dias; depois, tudo é
  apagado em até 60 dias, inclusive das cópias.
- **[Em construção] (Fase 2):** apagar uma pessoa ou uma empresa inteira com
  prova, apagar sozinho dados antigos, exportar os dados de uma pessoa a
  pedido dela. **Hoje esses passos são feitos à mão** pela equipe do Ziv, a
  pedido do cliente.

## 12. Desenvolvimento e operação **[Existe hoje]**

- A cada mudança no código, o GitHub roda os testes automáticos e procura
  falhas conhecidas nas bibliotecas (`govulncheck` e `npm audit`).
- Versão do Go fixada e atualizada para corrigir falhas conhecidas.
- As telas do Ziv não carregam nenhum script, fonte ou rastreador de
  terceiros (política CSP `script-src 'self'`). As páginas HTML que o
  próprio cliente publica (artifacts) abrem isoladas, numa moldura sem acesso
  ao Ziv, e podem carregar o que o autor delas colocou.
- Mudanças de arquitetura e segurança ficam registradas por escrito
  (decisões numeradas).
- Só o responsável técnico do Ziv acessa o servidor, por chave SSH.
- **Limites conhecidos:** equipe pequena (sem separação de funções entre
  quem escreve e quem publica); sem teste de invasão externo, sem ISO 27001 e
  sem SOC 2 até agora. São decisões de investimento em aberto.

## 13. Quem cuida de quê

| Quem | Cuida de |
|---|---|
| **Ziv** | O portal, o Agente, o servidor, o cofre, as cópias, os registros, as correções de segurança e o aviso de incidentes |
| **Google Cloud** | Datacenter, máquinas, disco cifrado e rede física |
| **Cliente** | Quem entra e com que cargo, quem aprova, quais apps publica e o que eles fazem, os PCs onde o Agente roda, a conta de IA que contrata, desativar quem sai |

## 14. Empresas de fora (suboperadores)

Google Cloud (servidor e cópias, EUA) e Resend (e-mail do código dos links
externos, EUA). Lista completa, com finalidade e dados, no documento
**Suboperadores**.

## 15. Contato

Privacidade e segurança: **Henry Kropp**, encarregado,
`privacidade@[domínio próprio do Ziv, a criar]`.
Avisos de incidente seguem o **Plano de resposta a incidentes** (aviso ao
cliente em até 48 horas).
