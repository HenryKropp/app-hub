# 050 - Segurança, Fase 1: quem entra

**Status:** Accepted

## Context
A Fase 1 do roteiro de segurança (`docs/superpowers/specs/2026-11-23-roteiro-seguranca.md`)
trata de quem entra no Ziv. A TI de quem compra pergunta logo: "dá para
entrar com a conta da empresa?", "tem segundo fator?", "como eu tiro alguém?".
O Henry aprovou o desenho em 2026-11-29
(`docs/superpowers/specs/2026-11-29-seguranca-fase1-design.md`). Este ADR
registra as decisões de arquitetura; os detalhes estão no desenho e no plano
(`docs/superpowers/plans/2026-11-29-seguranca-fase1.md`).

## Decision
- **Entrar com Microsoft ou Google (OpenID Connect).** Pacote `internal/sso`,
  com `coreos/go-oidc` e `x/oauth2`, PKCE S256, `state` e `nonce`. Um cadastro
  só da Ziv em cada provedor (`MICROSOFT_CLIENT_ID/SECRET`,
  `GOOGLE_CLIENT_ID/SECRET`), retorno único `<BASE_URL>/api/sso/callback`.
  - Microsoft: qualquer locatário de empresa (`organizations`). O emissor é
    conferido contra o `tid` do próprio token. A identidade é
    `microsoft:{tid}:{oid}`. O e-mail vem do `preferred_username` e só vale
    se o `tid` for o do domínio ligado.
  - Google: exige `email_verified` e `hd` (conta Workspace). O e-mail precisa
    terminar em `@hd`. A identidade é `google:{sub}`.
- **Domínio da empresa.** A empresa liga o domínio (`sso_domains`) entrando
  com uma conta dele. Não há prova por DNS (decisão do Henry): quem liga
  primeiro fica com o domínio, e o Henry solta à mão se houver disputa.
  Domínios pessoais (gmail.com, outlook.com etc.) são recusados. A busca do
  domínio passa por todas as empresas (`WorkspaceOptions.SSOCompany`). Se uma
  empresa não responde, a busca para com erro, para nunca tratar um domínio
  como livre por engano.
- **"Exigir" a conta da empresa.** Ligado, a senha, o "esqueci" e o número
  por e-mail deixam de valer para as pessoas do domínio, e as sessões abertas
  com senha caem. Ficam de fora quem gerencia pessoas (para o caso de o
  provedor cair) e quem é de fora do domínio.
- **Pessoa nova com o @ da empresa:** entra por convite (o administrador já
  escolhe cargo e áreas) ou por pedido de entrada (aprovado na Equipe). A
  identidade é amarrada no primeiro login (`people.sso_subject`), e o
  administrador pode soltá-la. O pedido do login fica guardado na empresa
  principal (`sso_requests`, só o hash do `state`, 10 minutos) com o cookie
  `hub_sso_state`. O retorno (`volta`) só aceita caminho interno.
- **Número por e-mail (segunda etapa)** depois da senha certa, para todos,
  inclusive administradores. São 6 dígitos que valem 10 minutos, com 5
  tentativas, 5 pedidos a cada 15 minutos e até 5 reenvios. O número só é
  pedido em navegador novo: o navegador confirmado ganha o cookie
  `hub_trusted` (`trusted_browsers`, sem prazo; o Henry recusou "confiável
  por 30 dias"). Sem envio de e-mail configurado, o número não é pedido: o
  Admin mostra um aviso, mas ninguém fica trancado fora. Quem entra com
  Microsoft ou Google não recebe o número, porque a segunda etapa é do
  provedor.
- **Esqueci e trocar a senha.** Link de uso único por e-mail
  (`password_resets`, hash do token). O link aparece em todas as empresas em
  que o e-mail tem conta. A resposta é sempre a mesma, para não contar se o
  e-mail existe. O limite é de 3 pedidos por e-mail por hora. Trocar a senha
  derruba as outras sessões e esquece os outros navegadores. Sem e-mail
  ligado, a resposta é 503.
- **Aparelhos conectados.** As sessões ganham `id`, IP, navegador e forma de
  entrada (`method`). Cada pessoa vê e encerra as próprias. O administrador
  desconecta alguém de todos os aparelhos sem desativá-lo. Trocar o cargo
  derruba as sessões da pessoa, menos a atual quando a pessoa troca o próprio
  cargo.
- **Revisão de acessos a cada 3 meses** (`access_reviews`). Quem gerencia
  pessoas marca "continua" ou "remover" para cada pessoa e exporta em CSV
  para a TI. O lembrete vai por e-mail quando o envio está ligado. "Remover"
  desativa a pessoa pela mesma função da Equipe (`turnOffPerson`). A revisão
  não desativa ninguém sozinha.

## Rationale
- Um cadastro só da Ziv deixa a empresa ligar o SSO em 2 minutos. O cadastro
  por empresa (e o SAML) fica para quando um cliente pedir.
- O número por e-mail é mais fraco que o app autenticador: quem invade o
  e-mail recebe o número. O Henry escolheu a simplicidade e reaproveitar o
  código dos links externos (ADR 045). O app autenticador fica para depois.
- Pedir o número a cada entrada faria as pessoas odiarem o Ziv. Em navegador
  novo, ele pega o caso que importa: senha vazada usada em outro lugar.

## Consequences
- **Em produção, hoje, o envio de e-mail está desligado** (falta o domínio
  próprio e a Resend). Até lá não há número por e-mail nem "esqueci minha
  senha", e o Admin avisa.
- O SSO só funciona depois que o Henry registrar o app na Microsoft e no
  Google e colocar as quatro chaves no `ziv.env`
  (`docs/INFRASTRUCTURE.md`). Sem as chaves, os botões não aparecem.
- Quem a TI desliga no provedor não consegue mais entrar. A sessão aberta,
  porém, dura até 7 dias sem uso ou até a revisão (não há SCIM).
- Quem só tem SSO não cria empresa nova logado (o `createWorkspace` pede a
  senha atual). A saída é o cadastro de empresa na entrada principal.
- **Risco aceito:** se a Resend estiver configurada mas fora do ar, ninguém
  entra por um navegador novo, nem os administradores (o envio do número
  falha e o login para). Os navegadores já conhecidos e quem entra com
  Microsoft ou Google continuam entrando. Pular o número quando o envio falha
  abriria a porta para quem tem só a senha.
- Migrações 036 a 040.
