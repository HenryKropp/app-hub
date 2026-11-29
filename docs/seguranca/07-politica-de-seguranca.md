# Ziv: política de segurança da informação

**Versão 0.1 · 29/11/2026** · Aprovada por: Henry Kropp · Revisão: anual ou
quando a arquitetura mudar.

## 1. Objetivo

Proteger os dados dos clientes do Ziv contra acesso indevido, alteração,
perda e indisponibilidade, e cumprir a LGPD e os contratos.

## 2. Abrangência

Vale para o produto Ziv (portal, Agente, conexão com o Claude, apps
compartilhados), para o servidor, para as cópias de segurança, para os
computadores e contas de quem trabalha no Ziv e para os suboperadores.

## 3. Responsáveis

- **Responsável pela segurança e encarregado:** Henry Kropp.
- Toda pessoa que trabalhar no Ziv, inclusive prestadores, assina
  compromisso de sigilo antes de ter acesso e segue esta política.

## 4. Princípios

1. **Menor acesso possível.** Cada pessoa e cada sistema recebe só o acesso
   de que precisa (ver Política de acessos).
2. **Segredos fora do código.** Senhas e chaves ficam no cofre ou em arquivos
   de configuração fora do repositório, nunca no código.
3. **Chaves críticas fora do servidor.** A chave que assina o Agente e a
   chave que abre as cópias de segurança não ficam no servidor e têm segunda
   cópia guardada em lugar separado.
4. **Criptografia em trânsito e em repouso** (ver documento de segurança,
   seção 5).
5. **Registro do que acontece.** Alterações no Ziv ficam registradas com
   quem, quando, de onde e o quê.
6. **Dizer só o que é verdade.** Documentos para clientes descrevem o que
   existe; o que falta aparece como "em construção" ou "planejado".

## 5. Regras

### 5.1 Computadores e contas da equipe
- Disco cifrado (BitLocker ou equivalente), tela com bloqueio automático e
  sistema atualizado.
- Senha única por serviço, guardada num gerenciador de senhas, e segundo
  fator ligado em Google Cloud, GitHub, e-mail e registrador de domínio.
- Acesso ao servidor só por chave SSH, nunca por senha.

### 5.2 Servidor
- Só as portas de HTTPS ficam abertas para a internet; o banco não.
- O portal só atende pedidos da própria máquina; o Caddy faz a ponte.
- Atualizações de segurança do sistema aplicadas com frequência.
- Toda publicação de versão nova passa pelos testes automáticos antes.

### 5.3 Dados dos clientes
- Ninguém da equipe olha dados de clientes sem motivo de suporte ou
  incidente; quando olhar, anota o motivo.
- Dados de clientes nunca vão para computadores pessoais, e-mail ou
  ferramentas fora da lista de suboperadores.
- Cópias de segurança sempre cifradas.

### 5.4 Suboperadores
- Só entram na lista depois de conferir que oferecem segurança compatível
  e contrato de dados, com aviso prévio de 30 dias aos clientes.

### 5.5 Incidentes
- Seguem o Plano de resposta a incidentes (aviso ao cliente em até 48 h).

## 6. Exceções

Qualquer exceção a esta política é decidida pelo responsável pela segurança,
por escrito, com prazo para acabar.

## 7. Situação de hoje

Pontos desta política que ainda dependem de providência estão em
`PENDENCIAS.md` (por exemplo, segunda cópia das chaves e compromisso de
sigilo para prestadores).
