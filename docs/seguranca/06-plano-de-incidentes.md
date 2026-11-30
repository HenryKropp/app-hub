# Ziv: plano de resposta a incidentes

**Versão 0.1 · 29/11/2026** · Dono do plano: Henry Kropp (encarregado e
responsável técnico).

## 1. Para que serve

Dizer o que o Ziv faz quando algo pode ter exposto, alterado, apagado ou
travado dados dos clientes. O objetivo é conter rápido, avisar o cliente a
tempo de ele cumprir a lei e aprender com o ocorrido.

## 2. Papéis

| Papel | Quem | Faz o quê |
|---|---|---|
| Responsável pelo incidente | Henry Kropp | Decide, contém, investiga e fala com o cliente |
| Encarregado (privacidade) | Henry Kropp | Avisa o cliente e ajuda o cliente a avisar a ANPD e os titulares |
| Substituto | **[A DEFINIR]** | Assume se o responsável não puder agir em 4 horas |

O Ziv é **operador** dos dados: quem avisa a ANPD e os titulares é o
**cliente** (controlador), no prazo de **3 dias úteis** da Res. CD/ANPD
nº 15/2024. Por isso o Ziv avisa o cliente bem antes.

## 3. O que conta como incidente

Qualquer evento confirmado ou bem suspeito que afete a confidencialidade, a
integridade, a disponibilidade ou a autenticidade de dados de clientes. Por
exemplo:

- acesso de alguém sem permissão a dados de uma empresa;
- vazamento de senha do cofre, chave do servidor ou chave de assinatura;
- servidor tomado ou com programa estranho;
- dados de uma empresa aparecendo para outra;
- perda de dados ou cópia de segurança que não abre;
- Agente ou app rodando código que ninguém aprovou;
- falha num suboperador (Google Cloud, Resend) que atinja dados do Ziv.

## 4. Como ficamos sabendo

- Aviso de cliente, de pessoa usuária ou de pesquisador, pelo e-mail de
  privacidade.
- Registros de ações do Ziv e do servidor.
- Aviso dos suboperadores.
- **[Planejado]** Monitoramento com alerta automático. Hoje a detecção
  depende dos avisos e da leitura dos registros.

## 5. Passo a passo

### 5.1 Primeira hora: confirmar e classificar
1. Anotar a hora em que soubemos (o relógio das 48 h começa aqui).
2. Confirmar se é incidente e se há dados pessoais envolvidos.
3. Classificar:
   - **Alta:** dados pessoais expostos, chave vazada, servidor tomado.
   - **Média:** suspeita sem confirmação, falha sem exposição comprovada.
   - **Baixa:** tentativa barrada, sem efeito.

### 5.2 Conter (o quanto antes)
Escolher o que vale para o caso:
- desativar a pessoa ou cancelar a conexão do Claude envolvida;
- desconectar computadores do Agente;
- cancelar links externos;
- parar o app compartilhado envolvido;
- trocar a chave do cofre (o Ziv tem um programa que recifra tudo na chave
  nova) e as senhas dos apps afetados;
- tirar o servidor do ar e subir em máquina nova a partir da cópia cifrada.

Antes de apagar ou mudar qualquer coisa, **guardar as provas**: registros de
ações, registros do servidor e, se possível, uma cópia do disco.

### 5.3 Avisar o cliente: até 48 horas
- **Prazo:** em até **48 horas** depois de confirmar que dados pessoais do
  cliente foram atingidos. Se ainda faltar informação, avisamos assim mesmo
  e completamos depois.
- **Para quem:** o contato de privacidade ou de TI que o cliente indicou no
  contrato.
- **Como:** e-mail e telefone.
- **O que o aviso diz** (o que o cliente precisa para avisar a ANPD):
  1. o que aconteceu e a causa, até onde se sabe;
  2. data do incidente e data em que soubemos;
  3. que tipo de dados e de quantas pessoas, aproximadamente;
  4. riscos para as pessoas;
  5. o que já fizemos para conter e o que ainda faremos;
  6. medidas de segurança que existiam antes;
  7. contato do encarregado do Ziv;
  8. se houve atraso, por quê.

### 5.4 Ajudar o cliente
Dar ao cliente o que ele precisar para avisar a ANPD (3 dias úteis) e os
titulares, e para completar a comunicação depois (até 20 dias úteis).
O Ziv não fala com a ANPD nem com os titulares em nome do cliente, salvo
se o cliente pedir por escrito.

### 5.5 Resolver e aprender
- Corrigir a causa e conferir que funcionou.
- Em até 10 dias úteis, mandar ao cliente um relatório final: linha do
  tempo, causa, correção e o que muda para não repetir.
- Registrar a decisão no repositório quando mudar a arquitetura.

## 6. Registro de incidentes

O Ziv mantém um registro de **todos** os incidentes, inclusive os pequenos e
os que não precisaram de aviso, guardado por **pelo menos 5 anos**. Cada
linha tem: data em que soubemos, descrição, dados e pessoas envolvidos,
avaliação de risco, o que foi feito, avisos dados (ou por que não houve
aviso).

**[A CRIAR]** O registro ainda não existe como arquivo; deve ser criado num
lugar fora do servidor do Ziv.

## 7. Contatos

| Quem | Contato |
|---|---|
| Encarregado do Ziv | Henry Kropp, `privacidade@[domínio próprio do Ziv, a criar]` |
| Google Cloud | Console do Google Cloud, suporte |
| Resend | Suporte da Resend |
| ANPD (pelo cliente) | Formulário de comunicação de incidente no site da ANPD |

## 8. Teste do plano

Uma vez por ano, ou quando a arquitetura mudar, simular um incidente
(por exemplo, "a chave do cofre vazou") e conferir se os passos funcionam.
O primeiro teste está **[Planejado]**.
