# Apps acessando fora: lista da VM e dos PCs

**Para:** Henry. **Só com o seu "pode"**: nada aqui foi rodado. Base: ADR 051,
branch `seguranca-fase2-saida`. Nesta máquina não há Podman; tudo o que
depende dele só foi testado por comparação de argumentos.

## Antes do deploy

1. Juntar o branch com os da Fase 0 e da Fase 1 (a migração desta frente é a
   `040_egress.sql`; a Fase 1 vai até a 039).
2. Subir a versão do Agente (`agentproto.Version`, hoje 0.4.0) no passo de
   junção: sem isso os PCs não pegam o Agente que anota os sites.
3. Fazer cópia do banco (o timer da Fase 0, ou manual).

## Deploy

4. `bash scripts/deploy-gcp.sh`. Agora são 6 passos; o 3º compila o
   porteiro e o 5º monta a imagem na VM e grava `PORTEIRO_IMAGE` no
   `~/ziv/ziv.env`.
   - Conferir: `podman images | grep porteiro` mostra a imagem com o hash.
   - Conferir: `grep PORTEIRO_IMAGE ~/ziv/ziv.env` tem uma linha só.

## Porteiro

5. Ao subir a primeira caixa de app, o Ziv cria a caixa `ziv-porteiro`:
   `podman ps --filter label=ziv.infra=porteiro`. Depois de `sudo reboot`,
   ela volta quando o Ziv sobe de novo a primeira caixa (o Ziv recria se
   faltar ou se a imagem mudou).
   - Num segundo deploy com o porteiro mudado (imagem nova), com um app no
     ar: `podman inspect ziv-porteiro` mostra o mesmo IP de antes em cada
     rede de app, e o app continua saindo e falando com o banco sem
     reiniciar. Se o log do Ziv disser "endereço antigo não voltou",
     reiniciar os apps daquela rede.
6. Memória: `podman stats --no-stream ziv-porteiro` abaixo de 20 MB parado e
   bem abaixo dos 64 MB com apps usando. `free -m` da VM continua com folga.
7. `--userns keep-id`: o porteiro consegue ler `~/.local/share/ziv/shared/porteiro/token`
   e gravar em `registro/` (aparecem arquivos `AAAAMMDD-HH.jsonl` depois
   do primeiro acesso de um app). Se falhar por permissão, me chame: é a
   decisão mais incerta do lado do Podman.

## Empresa Piloto (trava desligada)

8. Admin → Sites mostra a trava **desligada** e o aviso "Hoje o Ziv só
   anota".
9. Cada app no ar abre e funciona como antes.
10. Usar um app que acessa a internet: em até 1 min o quadro "Sites que este
    app usa" mostra o site, com "Servidor", bytes e hora.
11. Proibir um site que esse app usa (botão "Proibir na empresa"): a próxima
    chamada do app a ele falha, e o quadro mostra "Proibido (barrado N×)".
    Tirar da lista depois.
12. Tentar salvar pelo Claude uma versão com o site proibido no código:
    recusa com "Este app usa <site>, que a empresa proibiu".

13a. Uma pessoa da TI sem "gerenciar papéis", com a aprovação da TI
     ligada, vê a seção "Sites" no fim da página Aprovações.

## Trava ligada (empresa de teste, nunca a Piloto)

13. Criar uma empresa de teste (nasce com a trava ligada) e publicar um app
    com tela que chama um site.
14. A tela do app abre pelo endereço normal (entrada pela 3130 do porteiro).
    Anotar também se `-p` funciona numa rede `--internal` no Podman 4.9:
    se funcionar, a entrada pelo porteiro pode ser simplificada depois.
15. De dentro da caixa (`podman exec`):
    - `curl --noproxy '*' https://example.com` **falha** (sem rota).
    - `curl https://<site liberado>` passa (usa `HTTPS_PROXY`).
    - `curl https://<site não liberado>` é barrado e aparece "Sem decisão".
    - `curl http://169.254.169.254/` e `curl https://metadata.google.internal`
      são barrados.
    - O banco do app conecta (`DATABASE_URL` aponta para o porteiro, 5433).
    - DNS: `getent hosts example.com` pode falhar dentro da rede interna; o
      app não precisa dele, quem resolve é o porteiro.
16. "Liberar para este app" num site sem decisão: o próximo acesso passa sem
    reiniciar o app (o porteiro relê as regras em até 2 s).
17. Teste de versão nova com site novo, com a opção "Esperam a TI liberar":
    o teste é barrado nesse site; com "Passam e ficam anotados", passa e o
    site aparece como "Teste".
18. Ligar a trava numa empresa com apps no ar: medir quanto tempo leva o
    reinício das caixas e se todas voltam.
19. `sudo reboot` da VM: apps com a trava ligada voltam e abrem.

## PCs (Agente novo)

20. PC sem proxy: rodar um script que acessa um site. A execução termina
    normal e o quadro do app mostra o site com "PC".
21. Um site proibido no PC: o app recebe recusa (403) e o quadro mostra
    "Proibido".
22. `pip install`/`npm install` de um app com bibliotecas continua
    funcionando (não passa pelo proxy do Agente).
23. **PC atrás do proxy de uma empresa** (o caso que mais preocupa):
    - proxy fixo sem senha: o app funciona e os sites são anotados;
    - proxy com senha: anotar se o app quebra (o Agente não repassa senha);
    - configuração automática (PAC): o app funciona e o quadro "Sites que
      este app usa" diz "Num PC, em <data>: sites não anotados: o PC usa
      configuração automática de proxy".
24. Agente antigo (antes de atualizar): roda como antes, sem anotar.

## Se algo der errado

- Desligar a trava da empresa (Admin → Sites) volta as caixas para a rede
  com internet no próximo reinício.
- Porteiro quebrado com a trava desligada não derruba apps: eles sobem
  direto e só deixam de ser anotados.
- Voltar o deploy: `git checkout` da versão anterior e `bash scripts/deploy-gcp.sh`.
  A migração 040 só acrescenta tabelas e colunas; a versão anterior ignora.
