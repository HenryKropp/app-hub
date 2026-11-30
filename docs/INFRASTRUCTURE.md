# INFRASTRUCTURE — Ziv

## Produção — Google Cloud, grátis (05/11/2026, ADR 022)

**Endereço:** https://zivapp.duckdns.org (apps compartilhados em `https://<app>.zivapp.duckdns.org`).

| Componente | Execução | Configuração |
|---|---|---|
| Máquina | Google Cloud e2-micro, `us-east1`, Ubuntu 24.04, IP efêmero (34.138.225.174 desde 2026-11-27; o DuckDNS acompanha a cada 5 min), roda como a conta `ziv-copias` | SSH `ziv@zivapp.duckdns.org` com `~/.ssh/ziv-gcp` |
| Ziv (site + servidor) | Serviço systemd do usuário `ziv`, porta 8080 | `~/ziv/ziv.env` (fora do git) |
| PostgreSQL | Contêiner Podman `ziv-db` (`postgres:17-alpine`), porta 5433, volume `ziv-pg` | Senha em `~/ziv/.dbpw` |
| HTTPS | Caddy + Let's Encrypt (subdomínios sob demanda, incluindo `link.` dos links externos) | `/etc/caddy/Caddyfile` |
| Endereço | DuckDNS `zivapp`; cron de 5 min atualiza o IP | `~/duckdns/duck.sh` |
| Cópias | `deploy/backup-banco.sh` pelo timer `ziv-backup` às 06:30 UTC: `pg_dumpall` cifrado com a chave **pública** do `age`, últimas 7 em `~/backups`. Às 06:45 UTC o timer de sistema `ziv-backup-enviar` (root, `/usr/local/sbin/ziv-backup-enviar` = `deploy/backup-enviar.sh`) manda as novas para o bucket `ziv-copias-henry` com a identidade da VM (conta `ziv-copias`, só cria objetos; retenção de 30 dias). O usuário `ziv`, que roda os apps, não alcança o servidor de metadados do Google (`ziv-bloqueia-metadados.service`, regra de iptables) | `~/ziv/backup.env` (modelo `deploy/backup.env.example`) e `/etc/ziv-backup-enviar.env` (root, modelo `deploy/backup-enviar.env.example`) |

- **Restaurar uma cópia do banco** (precisa da chave privada das cópias, que fica com o Henry, fora do servidor):
  1. Baixar a cópia: no Console do Google Cloud, bucket `ziv-copias-henry`, pasta `ziv/` (a conta da VM não lê o bucket; ou pegar em `~/backups`).
  2. Abrir: `age -d -i ~/.ziv-producao/backup-chave.txt ziv-AAAAMMDD-HHMM.sql.gz.age | gunzip > copia.sql`.
  3. Num Postgres vazio: `psql -U postgres -f copia.sql`. Ensaio feito em 2026-11-24 num Postgres temporário: zero erros, todas as tabelas de volta.
  4. Apagar `copia.sql` depois de usar (é o banco aberto).
- **Publicar uma versão nova:** `bash scripts/deploy-gcp.sh` (compila aqui, envia e reinicia; as migrações rodam sozinhas).
- **Ver o que o servidor está fazendo:** `ssh -i ~/.ssh/ziv-gcp ziv@zivapp.duckdns.org 'journalctl --user -u ziv -n 100'`.
- **`HUB_SECRET_KEY`:** cópia em `~/.ziv-producao/HUB_SECRET_KEY` no WSL do Henry. Sem ela, o cofre e as cópias dos bancos dos apps não abrem.
- **Trocar a `HUB_SECRET_KEY`** (Fase 0 de segurança): cada valor guardado leva a identidade da chave que o cifrou, então dá para trocar sem perder nada.
  1. Gerar a nova: `cd backend && go run ./cmd/newkey`. Guardar a cópia em `~/.ziv-producao/`.
  2. No `~/ziv/ziv.env`: `HUB_SECRET_KEY=<nova>` e `HUB_SECRET_KEYS_OLD=<antiga>`. Reiniciar o Ziv (`systemctl --user restart ziv`).
  3. Recifrar tudo: `set -a; . ~/ziv/ziv.env; set +a; ~/ziv/trocarchave` (o deploy envia o programa). Ele diz quantas chaves e cópias recifrou; rodar de novo não faz mal.
  4. Tirar `HUB_SECRET_KEYS_OLD` do `ziv.env` e reiniciar. A chave antiga pode ser apagada.
- **Entrar com Microsoft ou Google** (Fase 1 de segurança, ADR 050). Um cadastro só da Ziv em cada provedor, feito uma vez. Sem as chaves, os botões não aparecem.
  1. **Microsoft** (https://entra.microsoft.com, com qualquer conta Microsoft): *Registros de aplicativo* → *Novo registro*. Em tipos de conta, escolher **"Contas em qualquer diretório organizacional"**. Em URI de redirecionamento, escolher *Web* e colar `https://zivapp.duckdns.org/api/sso/callback` (ou o `BASE_URL` do momento + `/api/sso/callback`). Copiar o *ID do aplicativo (cliente)*. Em *Certificados e segredos*, criar um segredo e copiar o **Valor** (aparece uma vez só; vence, então anotar a data para trocar).
  2. **Google** (https://console.cloud.google.com, no projeto da VM): *APIs e serviços* → *Tela de consentimento OAuth*, tipo **Externo**, escopos `openid`, `email`, `profile`. Depois, *Credenciais* → *Criar credencial* → *ID do cliente OAuth* → **Aplicativo da Web**, com o mesmo endereço de retorno. Enquanto o app estiver "em teste", só entram os e-mails cadastrados como testadores. Para publicar, o Google pede um domínio verificado (o domínio próprio).
  3. No `~/ziv/ziv.env`: `MICROSOFT_CLIENT_ID`, `MICROSOFT_CLIENT_SECRET`, `GOOGLE_CLIENT_ID` e `GOOGLE_CLIENT_SECRET` (o `BASE_URL` precisa estar certo). Reiniciar o Ziv. No log aparece se algum provedor não carregou.
  4. Cada empresa liga o próprio domínio em **Admin → Entrar com a conta da empresa**.
- **Número por e-mail e "esqueci minha senha"** só funcionam com `RESEND_API_KEY` e `MAIL_FROM` no `ziv.env` (domínio próprio verificado na Resend). Sem eles, o Admin mostra um aviso e o login segue só com a senha.

## Replit (26/10/2026, substituído pela produção acima)

| Componente | Execução | Configuração |
|---|---|---|
| Interface React/Vite | Arquivos compilados servidos pelo backend | Mesma origem das APIs |
| Backend Go | Workflow `Start application` | `bash scripts/run-replit.sh`, porta 5000 neste ambiente |
| PostgreSQL | Banco conectado ao projeto Replit | `DATABASE_URL`, sem valor no repositório |
| Agente Windows | Computador de cada usuário | Binário compilado para o endereço do Ziv |

- Consulte [replit.md](../replit.md) para inicialização e requisitos.
- `BASE_URL` precisa corresponder à origem HTTPS acessível do Ziv; é usada,
  inclusive, no link de aprovação da conexão do agente. Não reutilize o endereço
  de outro ambiente.
- `AGENT_BINARY_PATH` aponta para o binário disponibilizado pelo Ziv.
- O endereço do agente é incorporado na compilação por `HUB_URL` (ou pelo domínio
  de desenvolvimento) e pode ser substituído por `APPHUB_URL` no computador.
  Ao mudar de endereço, recompile o agente; a verificação de datas do script de
  inicialização não detecta, por si só, uma mudança de domínio.
- O servidor não acessa as pastas Windows por `/mnt/c` no Replit. Scripts
  importados pelo navegador ficam no PostgreSQL e são enviados ao agente.
- A inicialização aplica as migrações embutidas. Publicação e migrações de
  produção exigem planejamento separado; um push ao GitHub não as executa.

### Acesso externo ao ambiente de desenvolvimento

No teste Windows, uma chamada externa ao endereço de desenvolvimento recebeu
redirecionamento para a proteção de acesso do Replit (`__replshield`), enquanto o
pedido feito do workspace chegou ao Ziv. O navegador autenticado no Replit não
comprova que o agente tem acesso ao mesmo endereço.

Ajustar a privacidade do endereço de desenvolvimento é uma decisão de exposição
do ambiente, não uma correção das permissões do Ziv. Se houver liberação pública
temporária para teste, mantenha a autenticação do Ziv e restaure a proteção ao
terminar. Não trate esse endereço temporário como URL de produção.

## Rodar no próprio computador (Windows, Mac ou Linux) — 01/11/2026

Serve para testar o fluxo inteiro sem o Replit: cadastro, login, importação e
execução pelo agente, tudo em `http://localhost:8080`.

1. Instale Go, Node 24 e PostgreSQL 16 (no Windows, o PostgreSQL pode ser o zip
   portátil da EDB, sem serviço). Crie um banco vazio, por exemplo `ziv`.
2. Crie `.env.local` na raiz (fica fora do git):

   ```sh
   DATABASE_URL=postgres://postgres@localhost:5433/ziv?sslmode=disable
   # Opcional: o script liga o PostgreSQL portátil se ele estiver desligado.
   PG_BIN=/c/caminho/pgsql/bin
   PG_DATA=/c/caminho/pgdata
   ```

3. No Git Bash (Windows) ou no terminal: `bash scripts/run-local.sh`.

O script compila o site, o servidor e um agente apontado para
`http://localhost:8080` (`dist/agent/AppHubAgente.exe`, que o próprio Ziv local
oferece para download). Fora do Linux, a tela do servidor não mostra memória e
disco (`hostinfo` só lê esses dados no Linux).

Para mexer nas telas com recarga automática, deixe o script rodando e, em outro
terminal, `npm run dev --prefix frontend`: o site abre em `http://localhost:5173`
e repassa ao servidor as chamadas de `/api` e de `/w/<empresa>/api`. Nesse modo,
`BASE_URL` precisa ser `http://localhost:5173`, senão os envios são recusados
como "Origem da solicitação não autorizada".

## Piloto local original — histórico

As informações abaixo descrevem o ambiente WSL anterior, não os requisitos do
workflow atual no Replit.

| Name | Image | Local Port | Env Var | Type |
|------|-------|-----------|---------|------|
| db | supabase/postgres:17.6.1.160 | 5433 | DATABASE_URL | backend |

Notas:
- Container local: `ziv-db` (porta 5433; antes se chamava `app-hub-db` e depois `kova-db`; o servidor renomeia o mais novo sozinho na primeira subida, ver ADR 013 e 014, porque a 5432 é usada por outro projeto nesta máquina).
- O Ziv lê e escreve nas pastas dos apps no Windows via `/mnt/c` (ver ADR 001). Isso não é um serviço, mas é uma dependência do ambiente.
- **Agente do Ziv** (baixado como `ZivAgente.exe`; no disco continua instalado como `AppHubAgente.exe`, ADR 004, 013 e 014): instalado em cada computador Windows, não é um container. Fala com o Ziv pela porta 8080. Compilado por `scripts/build-agent.sh` em `dist/agent/`; o Ziv serve o arquivo pelo caminho em `AGENT_BINARY_PATH` (`.env`). Desde a 0.2.0, o Agente baixa esse arquivo sozinho por `GET /api/agent/binary` (chave do computador) quando a versão do Ziv muda. Guarda a versão anterior em `%LOCALAPPDATA%\AppHub\AppHubAgente.anterior.exe` e escreve o registro em `agente.log` na mesma pasta. Não ligue um Hub de teste na porta 8080: o Agente real conversa com ele. Desde a 0.5.0 (ADR 049): ícone perto do relógio, entrada `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\ZivAgente` em Aplicativos instalados (desinstala com `--desinstalar`) e, quando o computador é desconectado no Ziv, a marca `desconectado` na pasta (o Agente espera o "Conectar de novo").
- Testes do backend usam o banco `apphub_test` no mesmo container (criado sozinho), nunca o banco de desenvolvimento.

## Apps compartilhados

- **Podman** roda as caixas dos apps (`CONTAINER_ENGINE`, padrão `podman`). Rede `ziv-apps-<id>`; toda caixa e imagem criada pelo Ziv leva o rótulo `ziv.app=<id do app>` (as do Kova e do App Hub, com `kova.app`/`app-hub.app` e redes `kova-apps-<id>`/`app-hub-apps-<id>`, continuam reconhecidas) (nome `ziv-<slug>-<implantação>`, imagem `localhost/ziv/<slug>:<implantação>`). O Ziv nunca mexe em caixa sem esse rótulo; a única exceção é entrar (`exec`) no `ziv-db` para fazer e restaurar cópias de banco.
- **`SHARED_DATA_DIR`** (padrão `~/.local/share/ziv/shared`; a pasta antiga `kova/shared`, ou `app-hub/shared`, é adotada na subida): `stage/` (pasta montada antes de cada publicação), `apps/<id>/data` (montada em `/data` no app) e `backups/<id>/` (cópias diárias, antes de publicar/restaurar e manuais).
- **Bancos dos apps**: cada app que pede banco ganha o banco `app_<id>` (com usuário próprio) no `ziv-db`. Ao ligar, o Ziv tira de `PUBLIC` o acesso ao seu próprio banco, para nenhum app conseguir abri-lo.
- **Variáveis** (`.env`, ver `.env.example`): `HUB_SECRET_KEY` (obrigatória para os compartilhados; gerar com `cd backend && mise x -- go run ./cmd/newkey`; **guardar uma cópia fora do servidor**: sem ela, as senhas do cofre e as cópias dos bancos não podem ser abertas), `APPS_DB_ADMIN_URL` (padrão `DATABASE_URL`), `APPS_DB_HOST_FOR_CONTAINERS` (padrão `host.containers.internal:5433`), `APPS_DB_CONTAINER` (padrão `ziv-db`; um `kova-db` ou `app-hub-db` antigo é renomeado sozinho), `SHARED_APPS_DOMAIN` (padrão `localhost:8080`), `SHARED_DATA_DIR` (padrão `~/.local/share/ziv/shared`; a pasta antiga do Kova ou do App Hub é adotada sozinha), `CONTAINER_ENGINE`, `LISTEN_HOST` (padrão `127.0.0.1`: o Ziv só atende pedidos da própria máquina, como os do Caddy, e as caixas dos apps não o alcançam; `0.0.0.0` abre para a rede), `OAUTH_REDIRECT_HOSTS` (endereços extras, separados por vírgula, para onde o login do Claude pode voltar além de claude.ai, claude.com e o próprio computador), `SETUP_CODE` (código pedido no primeiro acesso da empresa principal num servidor novo; sem ele, e fora do `DEV_MODE`, o primeiro acesso é recusado). `RESEND_API_KEY` e `MAIL_FROM` (e-mail do código dos links externos, ADR 045; sem chave, o código por e-mail fica desligado e, em `DEV_MODE`, os e-mails vão para o log). `BASE_URL` precisa estar preenchida: é para lá que o endereço do app manda a pessoa entrar (`/api/shared/authorize`).
- **Endereços**: cada app responde em `<slug>.localhost:8080` (e a caixa de teste em `<slug>--teste.localhost:8080`), servidos pelo próprio Hub na 8080. Subdomínios `*.localhost:8080` funcionam no Chrome/Edge sem configurar nada.
- **Porteiro** (ADR 051): caixa `ziv-porteiro` (rótulo `ziv.infra=porteiro`, imagem `PORTEIRO_IMAGE`, padrão `localhost/ziv/porteiro:latest`; o deploy monta `localhost/ziv/porteiro:<hash do binário>` na VM a partir de `deploy/porteiro/Containerfile` e grava `PORTEIRO_IMAGE` no `ziv.env`). O Ziv cria ou troca a caixa antes de subir a caixa de um app e a liga à rede de cada app. Portas dentro das redes: 3128 (proxy dos sites), 5433 (repasse ao Postgres); publicada só em `127.0.0.1:3130` (entrada das telas com a trava ligada, exige o token). Conversa com o Ziv por arquivos em `<SHARED_DATA_DIR>/porteiro/` (`regras/`, `registro/`, `token`). Com a trava da empresa ligada, a rede do app é `--internal` e a caixa sobe sem `-p`; rede de teste própria (`…-teste`).
- **Sites no PC**: o Agente abre um proxy em `127.0.0.1` só durante a execução, encadeia no proxy fixo do Windows (ou `HTTPS_PROXY`) e devolve as somas por site; com configuração automática de proxy (PAC) não anota.
- Sem `HUB_SECRET_KEY` ou sem Podman o Ziv liga normalmente; só os apps compartilhados ficam indisponíveis.
