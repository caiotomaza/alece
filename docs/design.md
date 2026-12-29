As primeiras capturas mostram a aplicação local. Os wireframes históricos aparecem no fim da nota. A interface em uso está em [web/src](../web/src). Consulte a [matriz de aceite](../ACEITE.md) antes de considerar uma interação validada.

**Revisão de 22/12/2026.** A direção visual combina a separação entre navegação e área de trabalho do ALECE anterior com a simplicidade dos formulários do Google Agenda e a organização do Google Drive. Fundos sólidos, divisórias finas e espaço entre grupos organizam a leitura. O arquivo FigCraft e os wireframes preservam o histórico. Em caso de divergência visual, prevalece esta revisão.

![Visão geral do ALECE com dados fictícios, saldo atual e distribuição da renda](assets/painel.png)

A captura mostra um exemplo com R$ 7.295,00 em saldo, R$ 4.800,00 recebidos e R$ 1.684,40 em despesas previsíveis. O saldo inclui valores de antes da competência.

## Identidade visual

A assinatura principal é **ALECE**. O símbolo acompanha o nome na navegação ampla. No celular, a marca pode aparecer apenas pelo símbolo. O nome precisa funcionar sem símbolo e em impressão preto e branco. Testar o símbolo em 16, 24 e 32 px antes de aprovar.

A pessoa tem de reconhecer, de imediato, o saldo de hoje, o período em análise e o que ainda falta pagar. Valor e data vêm antes de gráfico ou explicação. Em cada área, o maior destaque fica na próxima ação útil. Pagamento já feito mostra **Ver comprovante**, em vez de oferecer pagar de novo.

**Referências e limites.** A meta do produto é [WCAG 2.2, nível AA](https://www.w3.org/TR/WCAG22/). Os padrões de interação da WAI-ARIA e as orientações das bibliotecas ajudam a chegar lá. Inter, Lucide, raios, duração das transições e os pontos em que o layout muda são proposta do ALECE. A WCAG não prescreve essas medidas.

## Visão geral

A primeira linha responde quanto existe hoje, quanto entrou na competência e quais despesas eram previsíveis. O saldo recebe o único fundo verde sólido de destaque. Os atalhos de renda e despesa abrem formulários no perfil atual. Uma conta sem valor informado exige aviso junto ao subtotal conhecido.

| Painel | Informação e interação |
| --- | --- |
| Objetivos | Mostrar as primeiras quatro metas por prioridade e oferecer **Ver investimentos**. A reserva usa os essenciais mensais do plano multiplicados pelos meses de cobertura. |
| Planejamento | Mostrar a renda e a composição do plano mensal. Antes do primeiro plano, usar as despesas previsíveis. A legenda traz valores e percentuais. O anel não soma o saldo acumulado das contas ao orçamento do mês. |
| Saldos | Mostrar contas com nome, instituição e valor. **Ver saldos** abre a lista completa. O histórico fica em Movimentações. |
| Este mês | Exibir os próximos itens em aberto, data, valor e ação disponível. A cobrança vinculada ao cartão segue o fluxo da fatura. |

Com renda zero, não há percentual da renda. Se as categorias ultrapassarem a renda, manter o excesso visível e explicar que o gráfico usa o total distribuído como denominador. **Editar plano** abre o formulário sem ocultar o gráfico.

### Navegação e filtros

- No computador, a barra lateral mantém os cantos esquerdos retos e os dois direitos arredondados com raio de 28 px. A navegação principal tem quatro destinos, nesta ordem. **Visão geral**, **Despesas**, **Investimentos** e **Movimentações**. Saldos abre em **Visão geral → Ver saldos**. As faturas ficam em **Despesas → Faturas**.
- O seletor de perfil financeiro troca o conjunto de dados. O menu da pessoa autenticada reúne configurações, ajuda e saída. São controles separados.
- Fora de Despesas e Investimentos, a competência fica no cabeçalho, com nome do mês, ano, anterior, próximo e retorno ao mês atual. Ao consultar outro período, preservar o perfil. A posição atual continua identificada como tal.
- O destino ativo tem fundo próprio e indicação semântica. Uma ação necessária deve funcionar por clique simples, toque e teclado. Duplo clique é apenas um atalho opcional.

### Despesas por competência

**Novo** é a única ação no cabeçalho de Despesas. Os botões, os itens de navegação e os seletores usam o mesmo raio de cápsula, limitado pela metade do lado menor. A inspiração é o [botão arredondado do Material 3](https://developer.android.com/reference/kotlin/androidx/compose/material3/Button.composable). A área clicável de cada mês cobre toda a coluna do gráfico. O rótulo arredondado identifica a seleção.

![Despesas com dados fictícios e comparação mensal](assets/despesas-1440.png)

- O gráfico usa o ano da competência. Para consultar outro ano, selecione uma competência desse ano na Visão geral antes de entrar em Despesas. No ano corrente, abrir Despesas seleciona o mês atual.
- Cada ponto soma as despesas cadastradas, pagas ou pendentes, e as parcelas da competência da fatura. Uma compra vinculada substitui a previsão. A quitação não soma outra despesa. Compras estornadas ficam de fora. Uma prévia de importação sem lançamento confirmado não entra no cálculo.
- A linha usa verde na base, amarelo no meio e vermelho no máximo anual. A cor indica posição na escala, sem definir um limite de orçamento. Um único mês gera um ponto. Meses sem dados ficam fora da série. A variação em reais só aparece quando o mês imediatamente anterior tem dados na série.
- Selecionar o mês atualiza os totais de Essenciais, Estratégicas, Discricionárias e Imprevisíveis e a tabela. Sem valor registrado, indicar “Sem dados”. Valores sem categoria aparecem em aviso separado. No celular, a seleção fica visível e a tabela se reorganiza em linhas rotuladas.
- O cadastro exige nome, categoria, forma de pagamento e valor. Cada campo obrigatório tem asterisco vermelho. A conta escolhida é sugerida ao pagar. Somente a confirmação do pagamento debita o saldo. Periodicidade e parcela descrevem o lançamento do mês. Use **Gerenciar recorrências** para gerar novos lançamentos.

[Conferir a versão compacta](assets/despesas-390.png)

### Investimentos e objetivos

![Investimentos com dados fictícios e uma meta atingida](assets/investimentos-1440.png)

**Novo** abre um [diálogo único](assets/novo-investimento.png) com duas opções lado a lado. **Novo investimento** começa selecionado à esquerda e **Novo objetivo** fica à direita. A tabela de objetivos oferece edição, sem repetir o botão de cadastro. O título da tabela de investimentos e o saldo investido aparecem sem data. Os meses aparecem por extenso no gráfico. A data começa em hoje e aceita dias anteriores. Nome, instituição e categoria identificam a posição. Por exemplo, dois aportes de R$ 1.000 no mesmo CDB formam uma linha de R$ 2.000. Selecione o nome para consultar as datas e os valores individuais. **Aportar** reaproveita a identificação.

O gráfico anual mostra o saldo acumulado até cada mês, incluindo o saldo anterior ao início do ano. A seleção atualiza a tabela e os três totais de Aquisição patrimonial, Consumo planejado e Reserva de emergência. A posição se mantém entre lançamentos. O mês atual inclui os registros até hoje.

**Atualizar saldo líquido** registra o valor total informado pela instituição em uma data. Essa avaliação substitui o saldo calculado até aquele registro e recebe os aportes posteriores. Sem avaliação, a tela identifica a soma dos aportes. O ALECE não consulta cotações, não estima impostos nem movimenta contas ao cadastrar uma aplicação.

**Objetivos** inclui uma reserva emergencial de nove meses por padrão. O prazo editado vale desde a competência selecionada até outra alteração. A meta usa os gastos essenciais do plano. Quando falta essa base, a interface orienta o preenchimento. O saldo disponível para as metas vem das posições da categoria. A conta dedicada no plano continua separada para evitar duplicação.

Cada objetivo adicional tem nome livre, categoria, valor e prioridade de 1 a 3. A prioridade 1 recebe recursos primeiro. Em empate, prevalece a ordem de cadastro, com a reserva padrão em primeiro lugar. Cada real cobre uma única meta dentro da categoria. Com R$ 2.125,44 e uma meta de R$ 1.500 atendida, ficam R$ 625,44 para a seguinte. A tabela mostra o progresso e avisa quando há saldo suficiente.

A estimativa divide a falta acumulada até a meta pela média mensal dos aportes desde o primeiro registro da categoria. Inclui o mês selecionado e meses sem aportes, arredonda o prazo para cima e exige ao menos dois meses de histórico. Não inclui rendimentos futuros. Uma avaliação altera o saldo disponível sem entrar na média de aportes.

[Consultar a tela compacta](assets/investimentos-390.png)

## Layout por largura disponível

| Largura | Navegação | Conteúdo |
| --- | --- | --- |
| A partir de 1.181 px (Desktop) | Barra lateral de 232 px (recolhível para rail de 72 px com preferência salva), com cantos direitos arredondados (`28 px`). | Aproveitamento fluido da largura útil, três indicadores no topo e tabelas `.table-wrap` multi-coluna com cabeçalhos ordenáveis em 3 estados. |
| 901 a 1.180 px (Tablet paisagem) | Rail lateral compacto automático de 72 px (expansível sob demanda), preservando o layout lado a lado. | Duas colunas de painéis, tabelas multi-coluna legíveis e alvos táteis `>= 44×44 px` em dispositivos de toque (`pointer: coarse`). |
| 768 a 900 px (Tablet retrato) | Rail lateral compacto automático de 72 px (expansível sob demanda). | Painéis de visão geral e ranking em coluna única fluida sem espremer colunas, mantendo acesso rápido por toque. |
| Até 767 px (Mobile touch-first) | Cabeçalho compacto (marca, perfil e conta) + **barra de navegação inferior fixa** na zona de polegar (**Início**, **Despesas**, **Investimentos**, **Movimentações**, **Ajustes**) respeitando `env(safe-area-inset-bottom)`. Em Configurações, abas horizontais deslizáveis. | Saldo em largura total, renda e despesas lado a lado, `+ Novo` na zona de polegar, seletores/menus/filtros/diálogos como **bottom sheets** e transformação universal de todas as tabelas `.table-wrap` em **cards estruturados** com zero rolagem horizontal (`overflow-x: clip`). |

No modo **PWA (`display-mode: standalone`)**, a interface respeita `env(safe-area-inset-top|right|bottom|left)`, aplica `overscroll-behavior-y: none` e atualiza `<meta name="theme-color">` dinamicamente (`#f8faf9` no Claro e `#111214` no Escuro Grafite).

A escala de cantos arredondados é centralizada em tokens CSS (`--radius-checkbox: 6px`, `--radius-item: 10px`, `--radius-control: 12px`, `--radius-popover: 14px`, `--radius-surface: 18px`, `--radius-pill: 999px`). Formulários utilizam validação inline acessível (`FieldError`, `aria-invalid`, `aria-describedby`) e erros de requisição ou regra bloqueada são apresentados via `ErrorCard` (o que aconteceu, causa provável, como resolver e diagnóstico técnico sanitizado recolhível).

![Visão geral escura com menu recolhido em 390 px](assets/painel-390.png)

### Critérios para os demais fluxos

| Tarefa | Computador | Tablet e celular |
| --- | --- | --- |
| Consultar extrato | Tabela com cabeçalhos, valores à direita e ordenação identificada. | Lista com nome, data, valor e situação. Expandir para ver conta e categoria. A leitura não depende de rolagem lateral. |
| Dividir pagamento | Origens e valores lado a lado. Mostrar total, quanto falta e o efeito em cada saldo. | Uma origem por bloco. Manter o total visível sem cobrir o campo ativo ou o teclado virtual. |
| Ajustar permissões | Matriz por perfil com **Ver**, **Editar** e **Excluir**. | Um grupo por perfil, com três opções rotuladas. No administrador, explicar o acesso fixo. |
| Comparar perfis | Linhas alinhadas com o nome do titular junto a cada valor. | Blocos com nome próprio e subtotal. Uma origem compartilhada aparece uma vez no total combinado. |

No celular, deixar espaço para a barra do sistema e para as áreas seguras. Voltar fecha primeiro o que está por cima e guarda o rascunho. Testar rotação e teclado virtual com a última ação do formulário. No desktop, janela estreita também reorganiza o conteúdo. Não nasce outro aplicativo por causa disso.

## Tipografia, medidas e espaçamento

### Fonte e valores monetários

A fonte é [Inter Variable](https://rsms.me/inter/), sob **SIL Open Font License 1.1**. O mesmo WOFF2 vai no desktop e no servidor, com a licença. Entram os caracteres de português e inglês, os sinais de dinheiro e os numerais tabulares. Vale a cópia que vem com o ALECE, mesmo que o sistema tenha outra Inter instalada.

| Função | Tamanho e entrelinha na base de 16 px | Peso |
| --- | --- | --- |
| Saldo em destaque | 32/40 px, com alternativa de 24/32 px no painel compacto | 700 |
| Título de página | 28/36 px, 24/32 px no compacto | 700 |
| Título de seção | 20/28 px | 600 |
| Texto, entrada e botão | 16/24 px | 400 no corpo, 500 nos campos e 600 nas ações |
| Rótulo, legenda e apoio | 14/20 px | 500 |
| Valor em lista | 16/24 px, algarismos tabulares | 600 |

A mesma fonte segura a largura dos números e a hierarquia. Cada sistema ainda suaviza e desenha a letra do seu jeito. O que se confere é se a informação continua legível, alinhada e inteira. Comparar pixel a pixel entre sistemas não ajuda.

- Alinhar valores pela direita com `font-variant-numeric: tabular-nums lining-nums`. Manter sinal, moeda e casas decimais visíveis. Quando faltar espaço, deslocar o valor inteiro para a linha seguinte antes de reduzir sua importância.
- Diferenciar **Não informado**, **R$ 0,00** e **−R$ 120,00**. Mudar o idioma altera a apresentação. A moeda da conta permanece a mesma.
- Respeitar o tamanho padrão do navegador. Usar `rem` e entrelinha relativa. Evitar altura fixa em componentes com texto. Testar “Desenvolvimento pessoal e profissional” e “−R$ 1.234.567,89”.

### Espaçamento e cantos

| Elemento | Medida proposta |
| --- | --- |
| Rótulo e ajuda | 4 px |
| Ícone e texto, controles do mesmo conjunto | 8 px |
| Campos consecutivos, linhas de opções | 12 px |
| Intervalo entre painéis | 16 px |
| Margem externa e preenchimento principal | 16 px no compacto, 20 px no intermediário e 24 px no amplo |
| Separação de seções | 24 ou 32 px |
| Raio de seleção pequena, campo e botão comum | 6 px, 12 px e 12 px, respectivamente |
| Raio de superfície interna e painel principal | 16 px e 16 px |
| Raio de diálogo | 24 px no computador e 20 px no celular. |
| Navegação em cápsula e marcadores de estado | Metade da altura. Conservar o texto da ação mesmo quando ela estiver selecionada. |

A escala é de 4 px. Os componentes se distribuem com `gap` e alinhamento de grade. Se faltar espaço em várias telas, corrige-se o componente compartilhado. Margem negativa e ajuste isolado para tampar conteúdo cortado ficam de fora.

## Ícones SVG

Uma família só: [Lucide](https://lucide.dev/guide/vue), em contorno. Podem ser os `.svg` oficiais, locais, ou o componente Vue que gera esse mesmo SVG. Os avisos [ISC e MIT](https://lucide.dev/license) acompanham os arquivos. Nos controles não entram fonte de ícone, emoji, imagem rasterizada nem símbolo de outra coleção.

| Propriedade | Padrão da interface |
| --- | --- |
| Desenho | `viewBox="0 0 24 24"`, proporção preservada, traço 2, pontas e junções arredondadas, `fill="none"` e `stroke="currentColor"`. |
| Caixa visual | 1,25 rem, ou 20 × 20 px na base padrão, em todos os controles. Centralizar nos dois eixos. Impedir deformação e encolhimento em linhas estreitas. |
| Alvo interativo | Pelo menos 44 × 44 px CSS nos controles da aplicação. Preferir 48 × 48 px em telas de toque. O desenho continua com 20 px. |
| Posição | Ícone de ação antes do texto. Indicador de abertura no fim da linha. Mesma coluna e intervalo de 8 px em toda a lista. |
| Estados | Mesma geometria em repouso, foco, toque, seleção, espera e indisponibilidade. Mudar o estado do controle completo. Evitar animar ou engrossar cada ícone por conta própria. |
| Nome acessível | Ícone decorativo com `aria-hidden="true"`. Botão sem texto recebe nome específico, como “Fechar confirmação”. Incluir texto em pagar, excluir, estornar e substituir códigos. |

**Vocabulário inicial.** `LayoutDashboard` para Visão geral, `Wallet` para Saldos, `Receipt` para Despesas, `TrendingUp` para Investimentos, `ArrowLeftRight` para Movimentações, `Users` para Perfis e `User` para Minha conta. Usar `Plus` para criar e `Pencil` para editar. O nome do comando explica qual objeto será afetado. O [traço](https://lucide.dev/guide/basics/stroke-width) acompanha o tamanho do SVG de forma uniforme.

O ALECE centraliza os ícones funcionais em componentes reutilizáveis, mantendo separação clara entre o desenho de 20 px e a área clicável. A biblioteca Lucide oferece leitura consistente nas tarefas financeiras e em telas pequenas. Logotipo e séries de gráfico têm função própria e não substituem o ícone de ação.

## Cores e contraste

As superfícies são lisas. O tema segue o sistema até a pessoa escolher claro ou escuro em **Configurações**. A preferência fica no navegador. O fundo é `#F8FAF9` ou `#101613`. A navegação usa `#EFF4F1` ou `#18211C`. O destaque do saldo usa verde profundo com texto branco. A sombra distingue menus e diálogos do conteúdo de fundo.

| Função | Claro sobre painel branco | Contraste | Escuro sobre painel `#1B2520` | Contraste |
| --- | --- | ---: | --- | ---: |
| Texto | `#182923` | 15,21:1 | `#EDF5EF` | 14,19:1 |
| Texto auxiliar | `#586963` | 5,81:1 | `#AFC1B7` | 8,36:1 |
| Ação e foco | `#096647` | 6,99:1 | `#83E2B4` | 10,14:1 |
| Atenção | `#815311` | 6,61:1 | `#F6C881` | 10,13:1 |
| Erro | `#A43131` | 6,86:1 | `#FFAAA2` | 8,65:1 |

Os pares acima foram calculados por luminância relativa e arredondados somente para exibição. O [contraste mínimo](https://www.w3.org/WAI/WCAG22/Understanding/contrast-minimum.html) é de 4,5:1 para texto comum e 3:1 para texto grande nos casos aplicáveis. Para identificar [controles e elementos gráficos necessários](https://www.w3.org/WAI/WCAG22/Understanding/non-text-contrast.html), conferir 3:1 contra as cores adjacentes. Recalcular em fundos alternativos, transparências e estados de interação.

**Correção do protótipo.** Na matriz de acessos, a caixa vazia em `#CBD5CF` sobre `#F6F7F4` tem contraste de 1,40:1. Usar o contorno indicado na tabela. O dourado antigo `#98752D` sobre branco também fica abaixo do mínimo para texto comum. Manter cores suaves em divisores decorativos.

O verde identifica a ação principal. Combinar estado pago com rótulo e marca de confirmação. Associar insuficiência a sinal, valor e mensagem. O usuário deve entender a situação mesmo sem distinguir as cores.

## Janelas e mensagens

A superfície depende da consequência da ação e de quanto contexto a pessoa precisa ver para decidir.

| Situação | Componente | Comportamento |
| --- | --- | --- |
| Explicar o ícone de ocultar valores | Dica breve | Abrir no foco e no ponteiro, dispensar com Escape. Manter disponível quando o ponteiro passar sobre a dica. No toque, usar um rótulo ou ajuda acionável. |
| Escolher perfil ou mês | Seletor ou painel ancorado | Indicar a opção atual. Fechar ao escolher, clicar fora ou pressionar Escape. Se a lista ficar longa, permitir busca e navegação por teclado. |
| Expandir uma categoria ou ver a origem do saldo | Seção expansível | Usar botão com estado expandido e uma relação clara com o conteúdo. Não interromper a consulta. |
| Conferir um lançamento enquanto se lê o extrato | Painel de detalhe | No amplo, permitir voltar à lista sem fechar o contexto. No compacto, abrir uma página com retorno à mesma linha. |
| Editar renda ou revisar pagamento | Diálogo modal | Mostrar título, período, perfil, valor, origem e ações. Reservar uma única ação principal. A revisão deve permitir corrigir os dados. |
| Substituir códigos ou iniciar restauração | Confirmação de impacto | Informar o que será invalidado ou substituído. Foco inicial na alternativa segura. Identificar o objeto e a consequência no texto do botão. |
| Confirmar que um filtro foi salvo | Aviso breve, ou toast | Anunciar discretamente. Não mover o foco. Não depender do aviso para consultar um comprovante ou corrigir um erro. |
| Servidor indisponível, saldo desatualizado ou ação incerta | Faixa persistente | Manter a explicação junto da área afetada até a resolução. Mostrar última atualização e uma ação segura. |
| Corrigir importação extensa ou restaurar uma base | Página por etapas | Permitir revisar várias linhas, navegar e voltar. Não empilhar diálogos. |
| Abrir ou salvar um arquivo | Seletor do sistema | No desktop usar o diálogo nativo. Na web partir de um gesto explícito e oferecer seleção de arquivo mesmo com suporte a arrastar. |

### Contrato de um diálogo

1. Usar o diálogo nativo com nome acessível. Abrir no contexto da ação e mostrar o perfil e a competência quando pertinentes. O título fica livre de botões de arraste, expansão e fechamento.
2. Direcionar o foco ao primeiro campo útil. Em confirmação destrutiva, preferir **Cancelar**. Tab e Shift+Tab devem permanecer no diálogo.
3. Reservar até 480 px de largura para o editor, com margem lateral mínima de 12 px. Agrupar campos relacionados no computador e empilhar no celular. Permitir rolagem interna. Manter o rodapé visível.
4. Encerrar o formulário com duas ações. **Cancelar** fica à esquerda e **Confirmar** à direita. Usar verbos específicos como **Salvar plano** e **Pagar grupo** quando a consequência precisar ficar explícita. Controles internos de edição continuam no corpo. A ajuda tem apenas **Fechar** no rodapé.
5. Um clique fora, Escape ou **Cancelar** fecha o formulário intacto. Se houver alterações, abrir a [confirmação de descarte](assets/confirmar-descarte.png). **Continuar editando** preserva os campos. **Descartar alterações** encerra a edição. Escape ou clique fora da confirmação mantém a edição. No tema escuro, destacar os limites dos diálogos com borda clara e fundo escurecido. Ao fechar, devolver o foco ao acionador ou ao próximo controle lógico. Evitar envio duplo e manter o erro no contexto do formulário.

![Cadastro de despesa no computador com nome, categoria, tipo, valor e data](assets/despesa.png)

![Cadastro em uma coluna no celular, com Cancelar e Confirmar no rodapé](assets/form-mobile.png)

### Movimento e validação

Usar transições de 120 a 180 ms. O título, os menus e o diálogo entram com deslocamento de até 6 px. A mudança de estado do botão é discreta. Respeitar a [preferência por movimento reduzido](https://developer.mozilla.org/en-US/docs/Web/CSS/@media/prefers-reduced-motion) inclusive ao revelar o plano. O [padrão de diálogo modal da WAI](https://www.w3.org/WAI/ARIA/apg/patterns/dialog-modal/) orienta a ordem de foco, o uso de Escape e o retorno ao acionador.

O teste local de 22/12/2026 no Edge percorreu os quatro destinos em 320, 390, 768, 1.024, 1.440 e 1.920 px. Conferiu largura, posição dos menus, duas ações no editor de despesa, Escape e retorno de foco. Em 320 × 440 verificou a posição do rodapé. São janelas simuladas. Teclado virtual real, leitor de tela, zoom e demais navegadores precisam de ensaio próprio.

## Carregamento e resposta

| Momento | Resposta da interface | Critério de saída |
| --- | --- | --- |
| Primeira abertura | Exibir a estrutura da janela e informar a etapa real se houver espera, como “Abrindo sua base”. Usar tela inteira apenas enquanto a aplicação inteira estiver indisponível. | Abrir a Visão geral ou explicar o que impediu a abertura. Nunca apresentar base vazia como solução automática. |
| Carregamento inicial do resumo | Reservar espaço para títulos e valores. Exibir blocos neutros de tamanho semelhante ao conteúdo se a espera for perceptível. | Substituir pelo dado ou por uma mensagem de erro. Nunca usar R$ 0,00 como valor provisório. |
| Atualização do mesmo contexto | Conservar o último dado confirmado, indicar “Atualizando” e manter a data de referência. | Atualizar sem deslocar a leitura. Se falhar, marcar o dado antigo como desatualizado. |
| Mudança de perfil | Limpar imediatamente dados privados, inclusive gráficos, textos acessíveis, avisos e detalhes abertos. | Só exibir a resposta autorizada do novo perfil. Descartar resultados atrasados. |
| Envio de arquivo e leitura local | Distinguir **Enviando**, **Lendo**, **Conferindo duplicidades** e **Pronto para revisar**. Contar páginas ou linhas quando o total for conhecido. | Concluir a prévia, cancelar sem gravação ou explicar as linhas não lidas. Envio a 100% não significa análise concluída. |
| Pagamento ou aplicação | Ao acionar, sinalizar “Confirmando” no próprio botão e impedir novo envio. Manter a consulta das demais áreas quando for seguro. | Mostrar o resultado confirmado. Sem resposta, exibir “Conferindo o registro” e consultar a mesma operação antes de repetir. |
| Falha de rede no NAS | Preservar o rascunho na sessão autorizada. Informar se a gravação está pendente de verificação. | Ao reconectar, conferir autorização e resultado. Não registrar movimentações locais paralelas à base remota. |

**Tempo e movimento.** Responder ao toque imediatamente. Como ponto inicial, aguardar 200 ms para exibir um indicador de espera, evitando piscadas em respostas rápidas. Usar transições discretas de 120 a 180 ms para abertura e mudança de estado. Medir em máquina modesta. Com movimento reduzido, remover deslizamentos, brilho animado e contadores rolantes. Manter texto de progresso.

**Anúncios.** Ocultar o esqueleto visual dos leitores de tela. Marcar a região ocupada com `aria-busy` e manter fora dela uma região de estado já presente para anunciar mudanças de etapa. Usar `progress` com rótulo e sem `value` se o total for desconhecido. Reservar alertas imediatos para falhas urgentes. Não anunciar cada linha nem cada ponto percentual.

## Controles e estados

- **Botões.** Verbo e objeto, como **Salvar previsão**, **Confirmar recebimento** e **Estornar pagamento**. O botão de adicionar pertence ao grupo que receberá o registro. Separar a ação destrutiva das mais frequentes. Manter o foco visível e o tamanho durante a espera.
- **Formulários.** Rótulo permanente, unidade explícita, ajuda ligada ao campo e erro com sugestão de correção. Se vários campos falharem, levar o foco a um resumo com links. Preservar entradas válidas e não revelar dados de outro usuário.
- **Dinheiro.** Oferecer teclado decimal no toque e aceitar colagem. Em uma convenção brasileira, `12,5` deve representar R$ 12,50. Se o formato for incerto, pedir revisão. Enter conclui uma edição válida de simulação. Só uma ação explícita registra dinheiro.
- **Seleção.** Usar opções exclusivas para escolher uma única origem, caixas para combinar várias e interruptores para preferências de efeito imediato. Indicar **Parcial** em seleções mistas. Nunca exigir gesto de arrastar, passar o ponteiro ou manter pressionado para concluir uma tarefa.
- **Autenticação.** Aceitar gerenciadores de senhas e colagem. Rotular **E-mail ou nome de usuário**. Mostrar os seis códigos de recuperação uma vez, com copiar e baixar. Depois exibir apenas a quantidade restante. Se o Gmail falhar, preservar a operação local e explicar que o aviso não foi enviado.
- **Estados vazios.** “Cadastre sua primeira conta” conduz ao cadastro. “Nenhuma movimentação neste período” oferece mudar o período. “Nenhum resultado” oferece limpar filtros. Falta de autorização nunca aparece como saldo zero.
- **Listas.** Em tabelas comparativas, relacionar cabeçalho, linha e célula. Informar a direção da ordenação. Filtros e paginação mantêm o total e o período explícitos. Depois de excluir ou arquivar um item, encaminhar o foco para a próxima linha útil.

### Gráficos e números

Manter a rosca do wireframe quando as parcelas forem positivas e formarem um todo válido. Exibir nome, valor e percentual também em lista. Se a soma ultrapassar o orçamento ou houver parcela negativa, usar barras com referência de 100% e identificar o excesso. Quando a renda for zero ou desconhecida, explicar a ausência dos percentuais.

Consultar as [paletas para dados do Carbon](https://carbondesignsystem.com/data-visualization/color-palettes/) e a [estrutura de tabela do GOV.UK](https://design-system.service.gov.uk/components/table/) ao comparar as séries e os valores equivalentes. Para a reserva, a barra pode parar no limite visual, mantendo o montante e o percentual reais. Para a evolução mensal, respeitar lacunas sem inventar valores. Não depender de cores ou dicas sob o ponteiro. No tema escuro, verificar também linhas, rótulos, bordas e padrões de cada série.

### Revisão do protótipo

O arquivo FigCraft entregue contém 44 telas e estados em 1.280 × 720, além das três telas originais. A composição é uma referência desktop. Antes de tratá-la como padrão, ampliar os alvos visuais menores, padronizar a iconografia, conferir pesos e substituir textos de 12 e 13 px nas informações essenciais. O botão superior de fechar pertence à prévia antiga e foi retirado dos formulários.

A confirmação financeira, o acesso por perfil e a importação do protótipo usam dados de demonstração. Validar os mesmos fluxos com teclado virtual, leitor de tela e atrasos reais de rede na implementação.

## Primeiro uso

O primeiro contato é a página de download. Os botões são **Baixar para Windows**, **Baixar para Linux**, **Baixar para macOS** e **Instalar no servidor**. No seletor de Linux, dizer que Ubuntu e Debian usam DEB e que Fedora usa RPM. Se o sistema for detectado sozinho, a troca manual continua disponível.

| Momento | O que a pessoa vê | O que precisa ficar claro |
| --- | --- | --- |
| Download | Plataforma, arquitetura, versão e tamanho | Qual arquivo abrir e se a instalação precisa de internet. |
| Instalação | Nome do produto, origem, progresso e resultado | Se houver dependência ausente, indicar qual é e como resolvê-la. |
| Primeira abertura | “Começar” ou “Restaurar uma cópia” | Onde os dados ficarão guardados. Não pedir parâmetros do banco. |
| Configuração | Criar o acesso, definir o perfil e cadastrar uma conta | O saldo pode ser informado depois. Zero deve ser uma escolha explícita. |
| Primeira Visão geral | “Cadastrar conta” ou “Importar extrato” conforme a situação | Como obter o primeiro saldo e quando os dados foram atualizados. |
| Uso recorrente | Abertura pelo ícone local ou pelo endereço da família | Retomar o contexto autorizado e mostrar se a base é local ou do servidor. |

**Mensagens de recuperação**

- “Não foi possível abrir seus dados. A pasta está indisponível.” Oferecer Tentar novamente e Ver localização. Não iniciar um cadastro novo automaticamente.
- “A conexão com o servidor foi interrompida. Vamos conferir se o pagamento foi registrado.” Recuperar o resultado da operação antes de permitir um novo envio.
- “Este backup foi criado em uma versão mais recente.” Informar qual versão é necessária antes de iniciar a restauração.

### A mesma interface em contextos diferentes

No programa instalado, abrir extrato e salvar cópia usam o diálogo nativo. No navegador, são envio de arquivo e download. O mesmo componente mostra a prévia, o conflito, a confirmação e o resultado. Botão de função que aquele ambiente não tem não aparece.

Ao abrir uma janela novamente, preservar o perfil apenas se a permissão continuar válida. Ao trocar de perfil, descartar os valores e as respostas pendentes do contexto anterior. A indicação “Neste computador” ou “Servidor da família” deve ficar acessível na área da conta e na tela de backup.

A janela desktop pode ter dimensões diferentes do monitor. Aplicar o layout responsivo pela área disponível. Conferir atalhos, foco, zoom, alto contraste, separadores decimais e caixas de seleção nos três mecanismos de interface. Os testes do navegador cobrem o frontend compartilhado. Diálogos nativos e instalação exigem verificações próprias.

### Importar extrato ou fatura

**Arraste o arquivo aqui** e **Selecionar arquivo** ficam na mesma área. Os dois caminhos chegam à mesma prévia. Dá para chegar lá pelo teclado e pelo seletor do celular. A lista mostra só os formatos que aquela instalação sabe ler.

| Etapa | O que mostrar | Ação da pessoa |
| --- | --- | --- |
| Recebimento | Perfil, destino sugerido e local de processamento. Na web, informar que o arquivo será enviado ao servidor da família. | Conferir conta ou cartão, trocar o arquivo ou cancelar. |
| Leitura | Etapa atual e progresso real, como “Lendo página 2 de 5”. Quando o total for desconhecido, não inventar porcentagem. | Continuar usando o restante da aplicação ou cancelar. |
| Prévia | Período, instituição, totais por sentido e contagem dos itens. Abrir primeiro as pendências. | Corrigir apenas os campos incertos e conferir a origem. |
| Conclusão | Resumo do que entrou, do que já existia e do que ficou de fora. | Abrir as movimentações ou rever o lote. |

**Exemplo de prévia.** Em uma fatura com 12 compras, mostrar “8 novas, 3 já registradas e 1 para revisar”. Se a moeda estiver ausente, destacar a linha e perguntar “Qual é a moeda desta compra?”. Se o total da fatura não fechar, mostrar a diferença e o documento de origem antes de oferecer a confirmação.

Quando não houver dúvidas, permitir confirmar o conjunto de uma vez. Evitar uma janela para cada compra. Em caso de leitura incompleta, explicar o motivo e como prosseguir sem alterar o saldo.

## Pesquisa aplicada

| Referência | Decisão para o ALECE |
| --- | --- |
| [W3C — pessoas mais velhas](https://www.w3.org/WAI/older-users/), [WCAG 2.2](https://www.w3.org/TR/WCAG22/) e [prevenção de erros financeiros](https://www.w3.org/WAI/WCAG22/Understanding/error-prevention-legal-financial-data.html) | Garantir leitura, revisão e correção antes da confirmação. Exibir autoria e um caminho de estorno quando aplicável. |
| [WAI — diálogos](https://www.w3.org/WAI/ARIA/apg/patterns/dialog-modal/), [alertas de decisão](https://www.w3.org/WAI/ARIA/apg/patterns/alertdialog/), [seções expansíveis](https://www.w3.org/WAI/ARIA/apg/patterns/disclosure/) e [conteúdo ao focar](https://www.w3.org/WAI/WCAG22/Understanding/content-on-hover-or-focus.html) | Escolher a interação pelo impacto da ação. Garantir que o aviso não esconda o botão nem exija ponteiro. |
| [Carbon — carregamento](https://carbondesignsystem.com/patterns/loading-pattern/), [diálogos](https://carbondesignsystem.com/components/modal/usage/) e [espaçamento](https://carbondesignsystem.com/elements/spacing/overview/) | Dar retorno no local da ação, reservar a área das informações e confirmar somente decisões relevantes. |
| [MDN — consultas de contêiner](https://developer.mozilla.org/en-US/docs/Web/CSS/Guides/Containment/Container_queries), [dialog](https://developer.mozilla.org/en-US/docs/Web/HTML/Reference/Elements/dialog) e [Popover API](https://developer.mozilla.org/en-US/docs/Web/API/Popover_API) | Reorganizar o painel pela largura útil. Separar uma ação modal de uma escolha rápida. |
| [Android — classes de janela](https://developer.android.com/develop/ui/compose/layouts/adaptive/use-window-size-classes) e [W3C — orientação](https://www.w3.org/WAI/WCAG22/Understanding/orientation.html) | Responder à janela e à rotação. As medidas web foram calculadas pelo conteúdo do ALECE, sem conversão direta de unidades do Android. |
| [W3C — mudança de estado](https://www.w3.org/WAI/WCAG22/Understanding/status-messages.html), [MDN — progresso](https://developer.mozilla.org/en-US/docs/Web/HTML/Reference/Elements/progress) e [GOV.UK — resumo de erros](https://design-system.service.gov.uk/components/error-summary/) | Informar progresso sem repetir centenas de anúncios e permitir voltar diretamente ao campo inválido. |
| [WAI — tabelas](https://www.w3.org/WAI/tutorials/tables/), [imagens complexas](https://www.w3.org/WAI/tutorials/images/complex/), [seleção mista](https://www.w3.org/WAI/ARIA/apg/patterns/checkbox/) e [Actual Budget — duplicatas](https://actualbudget.org/docs/transactions/importing/) | Preservar a relação entre valor, descrição, origem e estado. Explicar vínculos e pendências, inclusive sem gráfico. |
| [Lucide — desenho](https://lucide.dev/contribute/icons/design-principles), [acessibilidade em Vue](https://lucide.dev/guide/vue/advanced/accessibility), [web.dev — fontes](https://web.dev/articles/font-best-practices) e [MDN — algarismos](https://developer.mozilla.org/en-US/docs/Web/CSS/Reference/Properties/font-variant-numeric) | Distribuir recursos locais, garantir coerência de desenho e alinhar valores por coluna. |

## Validação do design

### Critérios de aceite

| Verificação | Resultado esperado |
| --- | --- |
| [Alvos mínimos](https://www.w3.org/WAI/WCAG22/Understanding/target-size-minimum.html) | WCAG 2.2 AA, critério 2.5.8, estabelece 24 × 24 px CSS com exceções, inclusive por espaçamento. O produto adota 44 px como alvo mínimo para seus controles e prefere 48 px para toque. |
| [Refluxo](https://www.w3.org/WAI/WCAG22/Understanding/reflow.html) e [texto ampliado](https://www.w3.org/WAI/WCAG22/Understanding/resize-text.html) | Testar largura de 320 px CSS e janela inicial de 1.280 px com zoom de 400%. Testar também texto a 200%. Evitar rolagem em dois eixos para tarefas comuns. Uma tabela que exige comparação pode ter rolagem própria e uma leitura compacta equivalente. |
| [Espaçamento personalizado](https://www.w3.org/WAI/WCAG22/Understanding/text-spacing.html) | Não perder texto nem ações com entrelinha de 1,5, intervalo após parágrafo de 2 em, letras de 0,12 em e palavras de 0,16 em. São ajustes para o teste de tolerância. |
| [Foco visível e livre](https://www.w3.org/WAI/WCAG22/Understanding/focus-not-obscured-minimum.html) | Tentar a tarefa inteira com Tab, Shift+Tab, Enter, Espaço e Escape. Nenhuma barra fixa ou teclado virtual cobre o controle ativo. |
| [Autenticação](https://www.w3.org/WAI/WCAG22/Understanding/accessible-authentication-minimum.html) e [alternativa ao arraste](https://www.w3.org/WAI/WCAG22/Understanding/dragging-movements.html) | Colar login e código, recuperar o acesso e selecionar um extrato sem arrastar. Repetir com teclado e leitor de tela. |
| [Movimento reduzido](https://developer.mozilla.org/en-US/docs/Web/CSS/Reference/At-rules/@media/prefers-reduced-motion) e [cores forçadas](https://developer.mozilla.org/en-US/docs/Web/CSS/Reference/At-rules/@media/forced-colors) | Identificar o foco, o item selecionado e o andamento sem depender de transição, sombra ou tonalidade. |

### Ensaio realizado em 18/12/2026

Montei uma amostra isolada: Vue 3.5.48, Inter Variable em WOFF2 local, um SVG Wallet da Lucide, quatro painéis e um diálogo de revisão de pagamento. Usei **−R$ 1.234.567,89** e uma categoria longa. Nenhum dado financeiro real entrou na página.

- **Matriz.** Chromium 161 e WebKit 27.2 pelo Playwright no Windows. Para cada motor, 16 larguras de 320 a 1.920 px CSS, altura de 660 px, dois temas e três modos de texto. Os modos foram padrão, espaçamento ampliado e tamanho base a 200%.
- **Resultado.** As 192 combinações passaram nas verificações da amostra. Não houve estouro horizontal nos elementos medidos. Os botões tinham altura de pelo menos 48 px. O SVG herdou a cor do texto. Enter abriu o diálogo com foco em Cancelar e Escape devolveu o foco ao acionador.
- **Ponto de mudança.** Com texto padrão e margens intermediárias, em 807 px a área central ocupou uma coluna de 767 px. Em 808 px, passaram a caber duas colunas de 376 px com intervalo de 16 px. Em 1.280 px, cada painel ficou com 476 px.
- **Limites.** A amostra verifica apenas essas regras. Não cobre o produto completo, o efeito de zoom real, o leitor de tela nem todas as telas do protótipo. O Firefox e o Edge instalado não concluíram a inicialização do teste. WebKit automatizado não substitui Safari em aparelho real.

### Verificações complementares na aplicação

1. Pedir a pessoas com diferentes níveis de experiência que localizem o saldo, a renda de referência e o saldo projetado. Verificar o que confundiram, sem orientar o clique.
2. Mudar de período e de perfil no meio de uma consulta lenta. Verificar se o dado antigo desaparece e se o usuário sabe qual contexto está aberto.
3. No celular, dividir R$ 120,00 entre duas origens, simular saldo insuficiente, corrigir e confirmar. Interromper a conexão após o envio e verificar que há uma única quitação.
4. Em tablet com tela dividida, importar o mesmo extrato duas vezes, revisar uma compra e conferir a fonte. Testar também uma fatura com erro e o cancelamento.
5. Testar desktop instalado, navegador do NAS e aparelhos reais em retrato e paisagem, com toque, teclado, NVDA, VoiceOver ou TalkBack conforme a plataforma. Repetir em pt-BR e en-US, claro e escuro.

Registrar por tarefa o ambiente, a largura útil, o resultado, a falha e a evidência. Marcar como pendente todo cenário sem execução.

## Wireframes originais

As imagens abaixo documentam a evolução anterior ao FigCraft. As medidas vigentes estão no início desta nota.

### Visão geral e distribuição do espaço

![Wireframe da visão geral](assets/wireframe-visao-geral.png)

Renda e saldo ficam no alto. Embaixo, o planejamento ocupa a esquerda e as ações do mês ficam à direita. A proximidade ajuda a comparar o que se pretendia com o que aconteceu. A tabela de muitas colunas é do desenho anterior.

**O que preservar.** Manter o valor próximo do nome, o planejamento perto dos compromissos e o resultado junto da ação que o altera.

**O que atualizar.** A navegação do novo wireframe segue a lateral no modo amplo. Diferenciar a última renda conhecida da renda recebida na competência. A tabela mensal passa a ter Nome, Valor e uma confirmação. Categoria, datas e origens ficam no detalhamento de cada linha.

### Edição da renda por perfil

![Wireframe renda por perfil](assets/wireframe-renda-por-perfil.png)

O segundo desenho apresenta dois perfis, um campo por pessoa e ações comuns no rodapé. A relação entre nome e valor deve continuar explícita em telas pequenas. O número de linhas acompanha os perfis que o usuário pode editar.

| Situação | Comportamento proposto |
| --- | --- |
| Abertura | Título “Renda de dezembro de 2026”. Informar se a pessoa está editando a renda declarada ou confirmando uma entrada em conta. |
| Campo vazio | Exibir “Não informada”. Não preencher com zero nem repetir automaticamente o salário anterior. |
| Renda zero | Aceitar R$ 0,00 quando informado. Exibir “Sem renda neste mês” e não calcular percentuais com denominador zero. |
| Entrada em conta | Solicitar origem da renda, destino, data e valor. Não lançar o dinheiro uma segunda vez se ele já estiver no extrato. |
| Erro | Manter os demais valores digitados, indicar o perfil afetado e levar o foco ao erro. |
| Saída | Oferecer Cancelar e Salvar. Ao fechar, devolver o foco ao botão que abriu a janela. |

A principal decisão aqui é separar **Editar renda** de **Confirmar recebimento**. A primeira ação ajusta o planejamento. A segunda grava uma movimentação. Um campo com valor preenchido não comprova que o dinheiro chegou.

## O que as telas anteriores ensinam

### Computador, tema claro

![Visão geral clara em 1.280 px](assets/visao-geral-clara-1280.png)

A captura anterior mostra R$ 4.000 de renda e R$ 7.250 de saldo. Os dois valores podem diferir sem que isso seja erro. O desenho novo explica as datas de referência e mantém os números alinhados. O verde já marca ação e destaque. A navegação passa a seguir a largura útil da janela.

O painel de planejamento exibe parte das categorias, enquanto o resumo informa o total alocado. Quando uma área tiver rolagem própria, deixar evidente que há itens abaixo e oferecer acesso à relação completa. O total não deve parecer a soma exclusiva das poucas linhas visíveis.

### Celular, tema escuro

![Visão geral escura em 320 px](assets/visao-geral-escura-320.png)

Nesta captura de 320 px, os blocos empilhados guardam o nome das categorias. A tabela, não: só parte das colunas aparece. A pessoa tem de caçar o valor e a ação fora do que está visível. No fluxo novo, testar a linha compacta com o nome à esquerda, o valor à direita e a confirmação no fim. Se faltar espaço, o nome quebra em duas linhas. Valor e ação continuam juntos.

As quatro imagens são arquivos originais do projeto, em `docs/visao-geral/` e `docs/visao-geral/evidencias/`. Wireframe é intenção. Captura é uma interface que já existiu. Nenhuma das duas aprova sozinha o layout novo.

### Paleta da aplicação anterior

A paleta anterior está em `src/view/static/finance/alece_tokens.css`. A tabela usa o contraste de luminância relativa da WCAG entre cores sólidas, na ordem **cor do elemento / superfície**. Os números foram calculados para esta documentação e arredondados em duas casas.

| Função | Tema claro sobre `#FFFFFF` | Contraste | Tema escuro sobre `#14211A` | Contraste |
| --- | --- | ---: | --- | ---: |
| Texto principal | `#12291F` | 15,41:1 | `#EFF8F0` | 15,33:1 |
| Texto secundário | `#52665A` | 6,16:1 | `#B1C6B7` | 9,21:1 |
| Ação primária | `#146C43` | 6,45:1 | `#6CDFA3` | 10,08:1 |
| Dourado | `#98752D` | 4,27:1 | `#E4C57C` | 9,96:1 |
| Valor negativo | `#C44750` | 4,81:1 | `#F78E97` | 7,35:1 |
| Divisor decorativo | `#E0E9E1` | 1,24:1 | `#30433A` | 1,58:1 |

O CSS anterior usava a fonte do sistema, raios de 8, 12, 17 e 18 px e as superfícies `#F1F6F0` e `#18271F`. Componente novo segue [Cores e contraste](design.md#cores-e-contraste). Esta tabela fica para conferir a migração do tema.
