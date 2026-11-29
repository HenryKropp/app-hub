# Segurança, Fase 1: quem entra (desenho)

**Data:** 2026-11-29 · **Roteiro:** `2026-11-23-roteiro-seguranca.md` (Fase 1).
**Antes:** Fase 0 (ADR 048) no ar desde 2026-11-27.

## Por quê

Segurança é o principal argumento de venda da Ziv, e quem compra é a TI de
empresas de 50 a 300 pessoas. A primeira coisa que a TI quer controlar é
**quem entra**. Ela quer três coisas:

- que as pessoas entrem com a conta da empresa (Outlook/Microsoft ou Google);
- que quem sai da empresa perca o acesso quando a TI desliga essa conta;
- que uma senha vazada não baste para entrar.

Hoje o Ziv só tem e-mail e senha. Não há segunda etapa, nem "esqueci minha
senha", e não dá para ver ou derrubar os aparelhos conectados.

## Decisões do Henry (2026-11-29)

1. **A empresa pode exigir a conta dela.** Se a empresa usa Outlook, todo
   mundo entra com o e-mail da empresa no Outlook, com o @ da empresa, e a
   senha deixa de valer para essas pessoas. Exceção que eu propus e o Henry
   aceitou: administradores continuam podendo entrar com senha e número por
   e-mail, para o caso de a Microsoft ou o Google da empresa cair.
2. **Pessoa nova com o @ da empresa:** entra por **convite** ou por **pedido
   de entrada**.
   - No convite, o administrador já escolhe a área e o cargo, e a pessoa
     aceita entrando com a conta da empresa, sem criar senha.
   - No pedido, a pessoa entra com a conta da empresa, o pedido fica
     esperando e o administrador aprova escolhendo o cargo.
3. **Segunda etapa = número de 6 dígitos por e-mail**, para todos, inclusive
   administradores (opção "A"). O Henry ouviu que é mais fraco que o app
   autenticador: quem invade o e-mail recebe o número. Ele escolheu a
   simplicidade. O app autenticador fica para depois, se um cliente pedir.
4. **Quem entra com Microsoft ou Google não recebe o número do Ziv:** a
   segunda etapa é da Microsoft ou do Google.
5. **Abordagens (propostas por mim, "ok" do Henry):**
   - um cadastro só, da Ziv, na Microsoft e no Google, em vez de cada empresa
     registrar o seu;
   - número só em navegador novo (o Henry recusou "confiável por 30 dias": "é um saco");
   - "esqueci minha senha" por e-mail;
   - aparelhos conectados;
   - sessão cai quando o cargo muda;
   - revisão de acessos a cada 3 meses.

## Objetivo

Cada item tem teste automático.

### 1. Entrar com Microsoft ou Google (SSO)

- **Um cadastro só da Ziv** em cada provedor: Microsoft Entra, como
  "multilocatário" e só contas de trabalho ou escola; e Google, como app
  "externo". Chaves em `MICROSOFT_CLIENT_ID/SECRET` e
  `GOOGLE_CLIENT_ID/SECRET`. Sem as chaves, o botão daquele provedor não
  aparece e nada muda.
- **Protocolo:** OpenID Connect com PKCE, `state` e `nonce`. Bibliotecas:
  `github.com/coreos/go-oidc/v3` e `golang.org/x/oauth2` (que já está no
  `go.mod`).
- **Endereço de retorno único:** `<BASE_URL>/api/sso/callback`. O fluxo vive
  no portal (nível acima das empresas), porque é ele que descobre a empresa
  pelo domínio. O pedido em andamento (state, nonce, verificador PKCE,
  finalidade, empresa e volta) fica numa tabela `public.sso_requests` com
  prazo de 10 minutos, e o `state` também vai num cookie curto do navegador.
  O retorno só é aceito se o cookie e a tabela baterem. A tabela funciona com
  vários processos do servidor.
- **Domínio ligado à empresa.** Tabela `public.sso_domains`: `domain`
  (único), `slug` da empresa, `provider` (`microsoft`|`google`), `tenant_id`
  (Microsoft), `required` (bool), quem ligou e quando.
  - Um domínio pertence a uma empresa só. Por isso a empresa sai do
    domínio, sem tela de escolha.
- **Como a empresa liga o domínio** (Admin → Segurança → "Entrar com a conta
  da empresa"):
  1. O administrador digita o domínio e clica "Ligar com Microsoft" (ou
     Google).
  2. Ele mesmo entra no provedor. Isso prova a posse do domínio:
     - **Microsoft:** o `preferred_username` (o UPN, que só pode usar domínio
       verificado no locatário) termina em `@domínio`. Guarda-se o `tid` do
       locatário.
     - **Google:** `email_verified=true` e `hd` igual ao domínio (conta do
       Google Workspace).
  3. Se o domínio já for de outra empresa, ele é recusado com uma mensagem
     clara. Só quem tem `manage_people` liga, desliga ou muda.
- **Disputa de domínio:** quem liga primeiro fica com ele. Não há prova pelo
  registro do domínio (TXT). Decisão do Henry em 2026-11-29: "não precisa
  desse negócio de prova", porque é improvável um funcionário criar uma
  empresa no Ziv só para tomar o domínio. Se acontecer, o Henry solta o
  domínio à mão, apagando a linha em `public.sso_domains`, e isso fica
  registrado.
- **Como alguém entra:** em `/acesso` (entrada principal) e em `/entrar` de
  cada empresa aparecem "Entrar com Microsoft" e "Entrar com Google". Depois
  do provedor:
  1. **Conferir o token.** Assinatura, emissor, público, prazo e nonce.
     - **Microsoft:** o emissor tem o formato
       `https://login.microsoftonline.com/{tid}/v2.0`. O `tid` precisa ser o
       do domínio ligado. O e-mail usado é o `preferred_username`, em
       minúsculas.
     - **Google:** exige `email_verified` e `hd` igual ao domínio ligado.
     - Conta pessoal (gmail.com, outlook.com) ou domínio não ligado
       nenhuma empresa é recusada com "Sua empresa ainda não ligou o login
       com Microsoft/Google no Ziv".
  2. **Achar a empresa pelo domínio** e, nela, a pessoa pelo e-mail:
     - **Pessoa ativa:** abre a sessão naquela empresa (cookie com o caminho
       da empresa, como hoje) e volta para `volta` (só caminho interno).
     - **Pessoa desativada:** recusa, com a mesma mensagem de hoje.
     - **Pessoa sem conta e com convite pendente para o e-mail:** o convite é
       aceito. A pessoa é criada com o cargo do convite, sem senha, e a
       sessão abre.
     - **Pessoa sem conta e sem convite:** cria um pedido de entrada
       (`membership_requests`, nome vindo do token) e mostra "Pedido enviado.
       O administrador vai aprovar." Na aprovação de um pedido feito por SSO,
       a pessoa é **criada direto**, sem convite nem senha: o e-mail já foi
       provado pelo provedor. Pedido feito pelo formulário antigo segue
       gerando convite.
  3. **Amarrar a identidade.** No primeiro SSO, `people.sso_subject` guarda
     `provider:emissor:sub` (na Microsoft, use o `oid` com o `tid`). Nas
     entradas seguintes, o subject precisa bater. Se a empresa reaproveitar o
     e-mail para outra pessoa, a entrada é recusada, até um administrador
     "soltar" a identidade na Equipe. Essa ação fica registrada e derruba as
     sessões da pessoa.
  4. **Área no convite e na aprovação.** O convite e a aprovação de pedido
     passam a escolher a área (ou áreas), além do cargo:
     `membership_invitations.area_ids BIGINT[]`, gravado em `area_members` ao
     criar a pessoa. Isso atende ao "convidar já na área certa" do Henry.
  5. **Pedido aprovado:** se houver e-mail configurado, a pessoa recebe "Seu
     acesso foi aprovado, entre com Microsoft/Google". Senão, basta ela tentar
     de novo. O convite também passa a ir por e-mail quando houver Resend; o
     link para copiar continua existindo.
- **A empresa "livre para testar" ou "com aprovações"** (ADR 048) trata das
  aprovações de apps, não da entrada de pessoas: o SSO sempre cria pedido.
- **O número por e-mail é pedido no passo da empresa**
  (`/w/<slug>/api/auth/login`), não em `/acesso`, que só lista as empresas.
  Quem entra em duas empresas recebe um número por empresa, uma vez por navegador.
- **Exigir a conta da empresa** (`sso_domains.required`): para quem tem
  e-mail num domínio exigido, o login por senha, o "esqueci minha senha" e a
  troca de senha respondem "Entre com Microsoft". **Exceção:** quem tem
  `manage_people` continua podendo usar senha + número por e-mail. Pessoas
  com e-mail de fora do domínio (terceiros) continuam com senha + número.
  - A exigência vale **só dentro da empresa dona do domínio**. O mesmo e-mail
    como convidado de outra empresa continua com senha lá.
  - Ao ligar "exigir", as sessões abertas **por senha** (`method=password`) de
    quem passa a ser obrigado caem na mesma transação.
- **Pessoa que só tem SSO (sem senha):** se não for obrigada ao SSO
  (administrador, ou empresa que desligou a exigência ou o domínio), pode
  **criar** uma senha pelo "esqueci minha senha". Assim um administrador
  criado por SSO nunca fica sem a saída da senha. Em Configurações, quem não
  tem senha vê "Criar senha", que manda o link por e-mail, em vez de
  "Trocar senha".
- **Convite com SSO:** a página do convite mostra "Aceitar com Microsoft"
  quando o domínio do e-mail convidado está ligado. Se o domínio for
  exigido, só esse botão aparece. O e-mail do provedor precisa ser o do
  convite.
- **Registro (`security_audit`):** login por SSO (com provedor), recusa
  (com motivo), domínio ligado/desligado/exigido e identidade solta.

### 2. Número por e-mail ao entrar com senha

- **Quando:** depois da senha certa em `/api/auth/login` (de qualquer
  empresa, inclusive a principal), se o navegador não for confiável, o Ziv
  manda um número de 6 dígitos ao e-mail da pessoa e responde
  `{needs_code: true, challenge: <id>}`, sem abrir sessão.
- **Confirmação:** `POST /api/auth/login/code {challenge, code}` abre
  a sessão.
- **Regras do número:** vale 10 minutos, aceita 5 tentativas erradas e o
  erro é reservado antes de comparar, tudo como no link externo (ADR 045).
  Reusar `extlink.NewCode`/`Hash`. Reenviar gera um número novo e anula o
  anterior, com limite de 5 envios por 15 minutos por pessoa.
- **Navegador conhecido (decisão do Henry, 2026-11-29):** o número é pedido
  **uma vez por navegador, sem prazo e sem caixinha**. Prazo de 30 dias foi
  recusado ("é um saco").
  - Depois do número certo, fica um cookie `hub_trusted` (HttpOnly, caminho
    da empresa, `Max-Age` de 400 dias, o máximo dos navegadores, renovado a
    cada login) e uma linha em `trusted_browsers` (hash, `person_id`,
    navegador, criado e último uso), sem prazo no servidor.
  - Os confiáveis caem quando a pessoa troca ou recupera a senha, é
    desativada ou clica "sair de todos os aparelhos".
- **Sem e-mail configurado** (`RESEND_API_KEY` vazio, que é o caso de
  produção hoje): o número **não é pedido**, para não trancar todo mundo
  fora. O Admin mostra um aviso vermelho "Verificação por e-mail desligada:
  configure o envio de e-mail". Em `DEV_MODE`, o número sai no log (`mail.Log`).
- **Criação de conta não pede número:** cadastro de empresa, primeiro
  administrador e convite aceito entram direto, como hoje.
- **Registro:** número enviado, número errado, número certo e navegador
  confiado.

### 3. Esqueci minha senha e trocar a senha

- **Esqueci (`/acesso` e `/entrar`):**
  - A pessoa digita o e-mail e recebe a mesma resposta exista ou não a
    conta.
  - Para cada empresa onde o e-mail tem conta ativa com senha, e que não
    exige SSO para ele, vai **um e-mail só** com um link por empresa:
    `/w/<slug>/redefinir-senha#token=…`.
  - O link vale 30 minutos e serve uma vez (tabela `password_resets` em cada
    empresa, só o hash).
  - Ao redefinir: a senha nova é gravada, todas as sessões e navegadores
    confiáveis caem, e um aviso por e-mail diz "sua senha foi trocada". A
    sessão abre sem número, porque o link já provou o e-mail.
  - Limite: 3 pedidos por e-mail por hora, além do limite por endereço que já
    existe. Sem e-mail configurado, a tela diz "peça ao administrador".
- **Trocar (Configurações → Senha):**
  - Pede a senha atual e a nova (8–72 bytes, como hoje).
  - Derruba as outras sessões e os navegadores confiáveis, e mantém a sessão
    atual.
  - Manda um aviso por e-mail.
- **O administrador redefinindo a senha de outra pessoa:** não entra. O
  caminho é ela usar o "esqueci".

### 4. Aparelhos conectados

- **Banco:** a tabela `sessions` ganha `id` (BIGSERIAL), `ip`, `user_agent`
  (cortado em 300 caracteres) e `method` (`password`|`microsoft`|`google`|
  `invite`|`reset`|`setup`). O `created_at` já existe.
- **Configurações → Aparelhos conectados:** lista com navegador e sistema
  (lidos do user agent, de forma simples), endereço, como entrou, quando
  entrou e o último uso, e "este aparelho" marcado.
  - "Sair" em cada aparelho e "Sair de todos os outros".
  - Rotas: `GET /api/me/sessions`, `DELETE /api/me/sessions/{id}` (só as
    próprias) e `POST /api/me/sessions/others/end`.
- **Equipe (quem tem `manage_people`):** botão "Desconectar de todos os
  aparelhos" numa pessoa. Apaga as sessões e os navegadores confiáveis dela,
  mas não mexe em computadores nem no Claude. Para isso existe "desativar".
- **Cargo trocado** (`setPersonRole`): as sessões da pessoa caem na mesma
  transação. Os navegadores conhecidos ficam: ela entra de novo só com a
  senha. Se for o próprio
  administrador trocando o próprio cargo, a sessão atual fica.
- **Registro:** cada saída.

### 5. Revisão de acessos a cada 3 meses

- **Admin → Revisão de acessos:** lista todas as pessoas ativas com cargo,
  como entra (senha ou SSO) e último acesso (`people.last_login_at`, novo,
  gravado a cada login).
  - Cada pessoa recebe "Continua" ou "Remover". "Remover" é o
    `disablePerson` de hoje, que pode ser desfeito.
  - "Concluir revisão" exige uma decisão para cada pessoa.
- **Banco:** `access_reviews` (`id`, `started_at`, `started_by`,
  `finished_at`, `finished_by`) e `access_review_items` (`review_id`,
  `person_id`, `decision`, `decided_by`, `decided_at`).
- **Prazo:** a revisão vence 90 dias depois da última concluída, ou da
  criação da empresa. Vencida:
  - aviso no topo do Admin para quem tem `manage_people`;
  - um e-mail para essas pessoas, uma vez por vencimento, mandado pelo
    agendador já existente (`scheduler.go`), se houver e-mail configurado.
- **Ninguém é desativado sozinho.** Pessoa sem decisão impede concluir, mas
  não perde acesso.
- **A exportação da revisão concluída** (CSV com quem, cargo, decisão, quem
  decidiu e quando) é a prova para o auditor da TI.
- **Registro:** revisão iniciada e concluída, e cada "Remover".

## Fora do escopo

- **SAML e app próprio por empresa.** Só se um cliente pedir.
- **App autenticador (TOTP) e chave de segurança.** Decisão do Henry: ficam
  para depois.
- **Desligar a pessoa no Ziv quando a TI a desliga no provedor (SCIM).**
  Ela já não consegue *entrar*. A sessão aberta dura até 7 dias sem uso, ou
  até a revisão.
- **Administrador trocando a senha de outra pessoa.**
- **Criar empresa nova estando logado só por SSO.** O `createWorkspace` pede a
  senha atual. Quem não tem senha recebe "use o cadastro de empresa na
  entrada principal". Anotar em TASKS.
- **Domínio próprio e configuração da Resend:** é tarefa do Henry, abaixo.

## Anti-objetivos

- Trancar todo mundo fora por falta de e-mail configurado ou queda do
  provedor. Por isso há a exceção dos administradores e o número desligado
  sem Resend.
- Contar a quem não está logado se um e-mail tem conta.
- Aceitar conta pessoal ou de outro locatário porque o e-mail "parece" da
  empresa.

## Abordagens

1. **SSO com um cadastro da Ziv** (escolhida) **ou um por empresa.**
   - O cadastro único deixa a empresa ligar em 2 minutos.
   - O cadastro por empresa dá mais controle à TI, mas custa meia hora de
     configuração técnica por cliente.
   - O segundo pode vir junto com o SAML.
2. **Segunda etapa por e-mail** (escolhida pelo Henry) **ou app
   autenticador.**
   - O app é mais forte.
   - O e-mail não exige instalar nada e já tem as peças (ADR 045).
3. **Número a cada entrada ou só em navegador novo** (escolhido: só em navegador
   novo, sem prazo; o Henry recusou o prazo de 30 dias).
   - A cada entrada é mais seguro, mas faz as pessoas odiarem o Ziv.

## O que é código e o que precisa do Henry

**Código:** todos os itens acima, com testes, migrações e telas.

**Henry, fora do código:**

1. **Domínio próprio + Resend.** Sem eles, o número por e-mail e o "esqueci
   minha senha" ficam desligados em produção. Já está em TASKS.
2. **Registrar o app na Microsoft** (portal Entra, com uma conta Microsoft
   qualquer):
   - "Contas em qualquer diretório organizacional";
   - endereço de retorno `<BASE_URL>/api/sso/callback`;
   - criar um segredo;
   - colar `MICROSOFT_CLIENT_ID/SECRET` no `.env` de produção.
3. **Registrar o app no Google** (Google Cloud Console):
   - tela de consentimento "Externo", com os escopos `openid email profile`;
   - credencial "Aplicativo da Web" com o mesmo retorno;
   - `GOOGLE_CLIENT_ID/SECRET`.
   - Para sair do modo de teste, o Google pede um domínio verificado, de
     novo o domínio próprio.
4. **Deploy** com o "pode" dele.

## Ordem de entrega

1. Sessões com id, endereço e navegador; aparelhos conectados; queda ao
   trocar cargo; `last_login_at`.
2. Número por e-mail + navegador confiável.
3. Esqueci/trocar senha.
4. SSO: domínios, login, convite, pedido, amarração e exigir.
5. Revisão de acessos.
6. Telas, ADR 050 e TASKS.

## Minhas decisões (para o Henry conferir)

- Um domínio pertence a uma empresa só. Quem liga primeiro fica com ele, e o
  Henry solta à mão em caso de disputa.
- A exigência de SSO vale só na empresa dona do domínio.
- Quem só tem SSO e não é obrigado a usá-lo pode criar senha pelo "esqueci".
- Ligar "exigir" e "soltar identidade" derrubam as sessões afetadas.
- O convite e a aprovação de pedido escolhem também a área.
- O convite e o aviso de aprovação vão por e-mail quando houver Resend.
- Microsoft: e-mail pelo `preferred_username` só com o `tid` do domínio
  ligado.
- Identidade amarrada no primeiro SSO, com "soltar" pelo administrador.
- Pessoa de fora do domínio (terceiro) continua com senha + número, mesmo
  com o SSO exigido.
- Sem Resend, o número não é pedido. É um aviso no Admin, não um bloqueio.
- O administrador desconecta uma pessoa de todos os aparelhos sem desativá-la.
- A revisão não desativa ninguém sozinha.
- Criar empresa estando só com SSO fica fora desta fase.
