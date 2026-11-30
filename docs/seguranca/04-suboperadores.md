# Ziv: suboperadores

**Versão 0.1 · 29/11/2026**

Suboperadores são empresas que o Ziv contrata e que tratam dados pessoais
dos clientes em nome do Ziv. Esta lista é pública e faz parte do contrato de
tratamento de dados (DPA).

## Suboperadores atuais

| Empresa | País e região dos dados | Finalidade | Dados que tratam | Garantia da transferência |
|---|---|---|---|---|
| **Google Cloud** (Google LLC) | EUA, região `us-east1` (Carolina do Sul) | Servidor do Ziv (portal, banco, apps compartilhados) e cópias de segurança cifradas | Todos os dados guardados no Ziv. As cópias de segurança vão cifradas, e o Google não tem a chave para abri-las. | Cláusulas-padrão da ANPD **[a confirmar com o advogado]** |
| **Resend** (Resend, Inc.) | EUA | Envio do e-mail com o código de 6 dígitos dos links externos | E-mail de quem recebe o link, nome da empresa, nome da página compartilhada e o código | Cláusulas-padrão da ANPD **[a confirmar com o advogado]** |

O Resend só é usado quando o cliente cria um link externo do tipo "com
código por e-mail".

## Serviços sem acesso a dados dos clientes

Estes serviços são usados pelo Ziv, mas não recebem dados pessoais dos
clientes:

| Serviço | País | Para quê |
|---|---|---|
| Let's Encrypt | EUA | Certificados HTTPS (recebe só o nome do endereço) |
| DuckDNS | EUA | Endereço do servidor (recebe só o IP do servidor) |
| GitHub | EUA | Código-fonte do próprio Ziv e testes automáticos (sem dados de clientes) |
| Docker Hub, PyPI, npm | EUA | Download de bibliotecas públicas para montar os apps (só downloads) |

## Inteligência artificial

**O Ziv não contrata provedor de IA**, e o servidor do Ziv não chama
nenhuma IA. A IA entra pelo Claude Code de cada pessoa, com a conta de IA
contratada pelo **próprio cliente**. Esse provedor é escolhido e contratado
pelo cliente, por isso não é suboperador do Ziv. Ver o documento de
segurança, seção 9.

Se o Ziv passar a usar um provedor de IA, ele entra nesta lista antes, com o
aviso abaixo.

## Mudanças nesta lista

- O Ziv avisa os clientes por e-mail **com 30 dias de antecedência** antes de
  incluir ou trocar um suboperador.
- O cliente pode se opor dentro desse prazo por motivo razoável ligado à
  proteção de dados. Se não houver acordo, o cliente pode encerrar o contrato
  sem multa.
- **[Planejado]** Servidor no Brasil (região São Paulo do Google Cloud ou
  equivalente). Quando acontecer, a região desta lista muda, com o mesmo
  aviso.

## Contato

`privacidade@[domínio próprio do Ziv, a criar]`
