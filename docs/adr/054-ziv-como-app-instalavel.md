# 054 - Ziv como app instalável (PWA)

**Status:** Accepted

## Context
Henry perguntou (2026-12-01) se o Ziv não seria melhor como programa em vez
de site. Programa instalado traz cara de produto, mas esbarra no TI das
empresas (instalação bloqueada), em certificado pago, em versões velhas
espalhadas e numa superfície de ataque maior, num produto que vende
segurança. O Agente já cobre o que precisa do PC. Decidido: manter o site e
deixá-lo **instalável como app** (PWA). Entrega 1 = instalar + tela sem
conexão. Avisos do sistema (push) ficam para a entrega 2.

## Decision
- **Cada empresa é um app.** O servidor gera `/<base>/manifest.webmanifest`
  com `start_url` e `scope` da empresa (`/w/teste/`) e nome "Ziv · <empresa>";
  a principal é só "Ziv". O link do manifest é posto pelo `main.tsx`
  (o `index.html` é o mesmo para todas as empresas).
- **Um service worker para o site inteiro** (`/sw.js`, escopo `/`), que
  **não guarda nada da empresa**: só a página `offline.html` (autossuficiente,
  ícone embutido). Abrir página sem internet mostra essa tela; todo o resto
  passa direto para a rede. Só é registrado no build de produção.
- **Ícones** gerados por `scripts/pwa-icons/gerar.go` a partir da geometria
  oficial (BRAND.md): 192, 512, 512 "maskable" (Android) e 180 do iPhone.
- **Botão "Instalar o Ziv"** na barra lateral (computador) e no menu da conta
  (celular). Aparece só quando o navegador oferece instalar (Chrome/Edge) ou
  no iPhone/iPad, onde abre os passos Compartilhar → Adicionar à Tela de
  Início. Desde o iOS 16.4 o Chrome do iPhone também instala; os passos
  dizem onde fica o Compartilhar em cada navegador (Safari: barra de baixo;
  Chrome: barra de endereço, em cima). Some quando o Ziv já está aberto como app.
- O app instalado, sem sessão, abre em **Entrar**, nunca na página de vendas.

## Rationale
Ganha ícone, janela própria e (depois) avisos sem loja, sem certificado e sem
pedido ao TI. Atualização continua instantânea, links e convites continuam
funcionando no navegador, e a proteção é a mesma do site.

## Trade-offs
**Pros:**
- Nada instalado de verdade; nenhum dado guardado no aparelho.
- Uma base de código só para computador e celular.

**Cons:**
- Não fica na App Store/Google Play.
- No iPhone a instalação é à mão e os avisos (entrega 2) são mais limitados.
- Sem internet, só a tela de aviso.

## Alternatives Considered
- Programa de computador (Electron/Tauri): TI, certificado, versões velhas e mais superfície de ataque.
- Service worker que guarda páginas e dados para uso offline: contraria a proposta de segurança; o Ziv depende do servidor de qualquer jeito.
- Um app só para todas as empresas: quem é da Teste abriria na principal.
