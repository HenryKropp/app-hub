# Ziv: política de controle de acessos

**Versão 0.1 · 29/11/2026** · Aprovada por: Henry Kropp · Revisão: anual.

## 1. Objetivo

Garantir que só quem precisa acesse os dados e os sistemas, e que o acesso
acabe quando não for mais necessário.

## 2. Acesso dos clientes ao Ziv (dentro do produto)

Quem decide é o **administrador do cliente**. O Ziv oferece as ferramentas:

| Controle | Situação |
|---|---|
| Cargos com permissões separadas, áreas com líderes e acesso por app | **[Existe hoje]** |
| Aprovação de apps novos pelo líder da área e, se a empresa quiser, pela TI | **[Existe hoje]** |
| Permissão de usar o Claude por cargo; lista e cancelamento das conexões do Claude | **[Existe hoje]** |
| Ligar um PC ao Ziv exige aprovação de uma pessoa logada | **[Existe hoje]** |
| Desativar pessoa (derruba sessões, PCs e conexões do Claude de uma vez) | **[Existe hoje]** |
| Sessão cai após 7 dias sem uso (máximo 30 dias); PC sem contato por 90 dias perde o acesso; conexão "código" do Claude vence em 90 dias | **[Existe hoje]** |
| Limite de tentativas de senha | **[Existe hoje]** |
| Trocar a própria senha (derruba os outros aparelhos) | **[Existe hoje]** |
| Lista de aparelhos conectados; sessões caem ao trocar o cargo | **[Existe hoje]** |
| Revisão de acessos a cada 3 meses (o administrador confirma quem continua; CSV para a TI) | **[Existe hoje]** |
| Login com Google e Microsoft; segundo fator por e-mail em navegador novo, para todos; esqueci minha senha | **[Em construção]**: construído, liga quando houver domínio próprio, envio de e-mail e cadastros na Microsoft e no Google |

**Recomendação ao cliente:** revisar a lista de pessoas e de cargos a cada 3
meses e desativar no mesmo dia quem sair da empresa.

## 3. Acesso da equipe do Ziv

### 3.1 Quem acessa o quê

| Sistema | Quem | Como |
|---|---|---|
| Servidor (Google Cloud) | Responsável técnico | Chave SSH; conta Google com segundo fator |
| Bucket das cópias | A conta do servidor só grava (não lê nem apaga); o responsável técnico administra | Conta de serviço restrita |
| Chave que abre as cópias | Responsável técnico | Fora do servidor, com segunda cópia em lugar separado |
| Chave que assina o Agente | Responsável técnico | Fora do servidor, com segunda cópia em lugar separado |
| Chave do cofre | O servidor (para funcionar) e uma cópia com o responsável técnico | Arquivo de configuração fora do repositório |
| Código do Ziv (GitHub) | Equipe de desenvolvimento | Conta com segundo fator |

### 3.2 Regras
- Cada pessoa tem conta própria; contas compartilhadas não são permitidas.
- Acesso novo só com aprovação do responsável pela segurança e registrado.
- Quando alguém sai da equipe, o acesso é retirado no mesmo dia, e as chaves
  que ela conhecia são trocadas.
- A equipe do Ziv não entra na conta de um cliente sem pedido do cliente;
  quando entra para suporte, anota o motivo.
- Revisão dos acessos da equipe a cada 6 meses.

### 3.3 Situação de hoje
Hoje a equipe é uma pessoa (o responsável técnico). As regras acima passam a
valer integralmente quando houver mais pessoas.
