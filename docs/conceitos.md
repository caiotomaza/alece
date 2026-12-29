As regras abaixo orientam os cálculos. O [mapa da implementação](implementacao.md) identifica os caminhos de código e as limitações atuais.

O ALECE parte de uma pergunta simples. Se eu pagar tudo o que ainda vence neste mês, quanto vai sobrar? Para responder, é preciso separar o que a pessoa tem, o que aconteceu no período e o que ela pretende fazer.

## Rapidez com controle do usuário

O trabalho do mês começa pelo que ainda falta resolver. Quem já cadastrou contas e despesas não refaz a configuração todo mês. O aplicativo reaproveita o que continua valendo e destaca só o que mudou, venceu ou ficou em dúvida.

| Situação | O que o ALECE antecipa | O que depende da pessoa |
| --- | --- | --- |
| Chegou o dia de receber | Recupera a agenda e mostra a última referência. | Informar o valor efetivo e a conta de destino. |
| Uma conta mensal se repete | Prepara a ocorrência com nome e valor previstos. | Confirmar pagamento, corrigir o valor ou deixá-la pendente. |
| O extrato comprova uma despesa | Procura um vínculo único e explica a correspondência. | Resolver conflitos e confirmar o lote. |
| A pessoa quer testar uma compra | Mostra imediatamente como muda o saldo projetado. | Decidir se a hipótese deve virar um compromisso. |

**Uma instalação, uma posição financeira.** O saldo pertence ao conjunto de dados que está aberto. A instalação local e a do servidor podem guardar cópias do mesmo histórico. Somar as duas inventaria um dinheiro que não existe. Uma restauração precisa dizer de onde veio a cópia e de que data ela é. O valor restaurado não entra como renda nova.

## Posição, movimento e intenção

| Conceito | Significado | Exemplo |
| --- | --- | --- |
| Saldo | Dinheiro disponível em uma data e hora, nas fontes conhecidas do perfil | R$ 800 no banco e R$ 50 na carteira somam R$ 850. |
| Renda | Entrada que pertence a uma competência | Salário de dezembro, ainda que recebido em janeiro. |
| Movimentação | Registro de um fato financeiro | Transferência, compra, recebimento, aplicação ou estorno. |
| Compromisso | Obrigação identificada, com ocorrência e vencimento | Conta de internet de R$ 120, ainda em aberto. |
| Simulação | Hipótese para avaliar o efeito de uma escolha | Testar uma compra de R$ 300 sem registrar uma saída. |
| Patrimônio líquido | Ativos menos obrigações na data de corte | Dinheiro, aplicações e bens avaliados, descontadas as dívidas cobertas pelo cadastro. |

**Renda e saldo não se somam sozinhos.** Se o salário já caiu na conta, o saldo já o inclui. A renda explica de onde o dinheiro veio. O saldo diz quanto ainda está disponível.

Uma conta com R$ 0,00 diz uma coisa. Uma conta ainda sem saldo diz outra. No segundo caso, a visão consolidada está incompleta. Se nenhuma fonte tiver valor conhecido, o resultado é “Sem informação”.

## Como classificar uma despesa

A previsibilidade diz se o gasto já era esperado. A finalidade diz por que ele existe. O meio de pagamento diz por onde o dinheiro saiu, ou qual dívida nasceu. As três classificações são independentes.

| Finalidade | Critério | Exemplos |
| --- | --- | --- |
| Essencial | Preserva moradia, alimentação, saúde, segurança ou funcionamento básico | Aluguel, energia, supermercado, remédio necessário. |
| Estratégica | Sustenta trabalho, qualificação ou capacidade produtiva | Curso, ferramenta profissional, certificação, prevenção. |
| Discricionária | Atende a uma escolha de conforto, lazer ou conveniência | Jogo, restaurante, streaming, passeio. |

A conta de energia pode mudar de valor e continuar previsível. Uma compra anual, se já é conhecida, também é previsível. Um conserto emergencial no encanamento é imprevisível e pode ser essencial. O relatório deixa olhar as duas dimensões sem contar a mesma despesa duas vezes.

No orçamento do mês, as três classes previsíveis ficam separadas dos fatos imprevisíveis. Numa análise por finalidade, a mesma despesa pode aparecer como essencial. Somar os dois relatórios duplicaria o valor.

Uma despesa imprevisível pequena pode caber no orçamento comum. A reserva entra quando o impacto pede proteção a mais. Data sazonal conhecida, viagem e compra já planejada ficam no planejamento regular.

## Prioridades do planejamento

1. Cobrir necessidades essenciais, compromissos vencidos e obrigações cujo atraso traga prejuízo.
2. Formar ou recompor a reserva de emergência.
3. Financiar objetivos de desenvolvimento e aquisição patrimonial, considerando custo, prazo e importância.
4. Reservar espaço para consumo e qualidade de vida dentro do orçamento.

A ordem pode mudar diante de dívida cara, urgência de saúde ou necessidade profissional. Percentuais como 10% ou 15% para despesas discricionárias são exemplos do estudo inicial. O aplicativo não os impõe e não trata uma categoria como desperdício por definição.

### Planejado e realizado

Uma previsão de R$ 150 substituída por uma cobrança de R$ 142 guarda os dois valores, para comparação. A diferença é de R$ 8 a favor do orçamento. O gasto realizado é R$ 142.

Se a verba discricionária do mês é R$ 400 e já inclui R$ 120 de assinatura prevista, sobram R$ 280 dentro desse limite. Contar R$ 400 mais R$ 120 reservaria o mesmo dinheiro duas vezes.

Quando a renda confirmada é positiva, o percentual de cada destinação é o valor da destinação dividido pela renda, vezes 100. Com renda zero ou desconhecida, percentual não ajuda. Se as destinações passarem da renda, o excesso aparece. A composição não precisa fechar em 100% à força.

## Reserva de emergência

Na interface atual, a base da meta é o valor de essenciais do plano revisado, inclusive zero. Sem revisão, some os itens essenciais da competência selecionada. A tela calcula a meta ao consultar o período. A mudança da média histórica para a regra D-047 pode alterar a meta exibida em bases existentes, sem movimentar caixa ou regravar aportes.

A reserva existe para manter o essencial durante uma interrupção de renda ou uma emergência. Quantos meses cobrir depende da estabilidade do trabalho, dos dependentes, dos compromissos, dos seguros e de outras receitas disponíveis.

O texto de origem discute coberturas de três a seis meses, seis a nove e nove a doze ou mais, conforme o cenário. A faixa herdada do aplicativo é mais estreita: de seis a doze meses, com nove como ponto de partida. São parâmetros de planejamento, sem recomendação para uma pessoa específica.

### Meta e cobertura

Para ficar alinhado ao texto original e à decisão D-047, a referência desta documentação usa as **despesas essenciais mensais**. Na migração, é preciso saber qual fórmula o perfil usava antes de recalcular qualquer meta.

| Medida | Cálculo | Exemplo |
| --- | --- | --- |
| Meta | Essenciais × meses de proteção | R$ 1.500 × 9 = R$ 13.500 |
| Reserva atual | Valor efetivamente acumulado | R$ 8.100 |
| Progresso | Reserva atual ÷ meta × 100 | 60% |
| Faltante | Maior entre zero e meta menos reserva atual | R$ 5.400 |
| Cobertura | Reserva atual ÷ essenciais mensais | 5,4 meses |

Se a meta ou a despesa de referência estiver ausente ou zerada, mostrar por que o indicador não fecha. Se a reserva passar da meta, guardar o valor inteiro. A barra pode parar em 100%, mas o texto informa o excedente. Um aporte sugerido só altera a reserva depois da confirmação.

**Diferença encontrada no projeto antigo.** O documento `docs/DOMAIN.md` soma todas as despesas previsíveis e a média das imprevisíveis dos meses que têm registro. Com R$ 1.500 essenciais, R$ 300 estratégicos, R$ 200 discricionários e média de R$ 100, a base vai a R$ 2.100. Em nove meses, R$ 18.900, diferença de R$ 5.400. As duas políticas não se alternam em silêncio.

### Liquidez, risco e prazo

No cadastro de uma aplicação, separar valor aplicado, valor atual, valor líquido estimado, carência, vencimento e a data em que o recurso pode ser usado. Um investimento pode fazer parte do patrimônio e, ainda assim, não servir para pagar uma conta hoje.

| Horizonte do objetivo | O que avaliar no cadastro |
| --- | --- |
| Até dois anos | Acesso ao recurso, risco de perda e compatibilidade entre carência e data de uso. |
| Acima de dois e até cinco anos | Vencimentos, previsibilidade e rendimento líquido depois de custos e impostos. |
| Acima de cinco anos | Poder de compra, inflação, necessidade de resgate antecipado e exposição a oscilações. |

O estudo inicial cita Tesouro Selic, CDB com liquidez diária, poupança, LCI, LCA e Tesouro IPCA+. São exemplos para classificar produto, sem indicação automática de compra. No CDB, comparar emissor, regra de resgate e a cobertura do FGC que se aplica. Uma taxa de 100% do CDI serve para comparar, mas não diz se o produto cabe naquela pessoa. Em LCI e LCA, conferir carência e vencimento. Em título público, observar prazo de liquidação e preço de venda antecipada. Um título IPCA+ pode perder valor antes do vencimento.

## Objetivos e investimentos

O objetivo diz para que o dinheiro está guardado. A aplicação diz onde ele está. Dá para deixar a reserva e o dinheiro de uma certificação na mesma instituição. O sistema precisa reconhecer as duas finalidades sem duplicar o saldo.

| Destino | O que acompanhar |
| --- | --- |
| Reserva de emergência | Meta calculada, liquidez, saldo e recomposição depois do uso. |
| Desenvolvimento pessoal e profissional | Formação, cursos, materiais e certificações. Avaliar aplicabilidade e custo sem prometer retorno. |
| Aquisição patrimonial | Moradia, veículo ou outro bem durável. Incluir manutenção, seguros, tributos e possível depreciação. |
| Consumo planejado | Viagens, lazer e compras pessoais com prazo e limite definidos. |

O uso predominante orienta a classificação. Um computador de lazer pode ser consumo planejado. O mesmo equipamento, se for para o trabalho, pode atender a um objetivo profissional. Quando a compra acontecer, registrar a finalidade do gasto e encerrar ou atualizar o objetivo.

Cada meta tem nome, categoria, prioridade, valor pretendido, valor acumulado, data desejada e aportes planejados. Se faltam R$ 1.000 e o aporte mensal é R$ 300, a estimativa simples é de quatro meses. A conta arredonda o prazo para cima e ignora mudança de preço, inflação, imposto e retorno futuro. Sem contribuição positiva, mostrar “Sem previsão”. Meta já atingida tem prazo restante zero.

### Distribuição do excedente

Depois de cobrir os compromissos e tirar o que estaria contado duas vezes, a política herdada sugere para a reserva o menor valor entre o excedente positivo e o que ainda falta para a meta. Meta atingida, sugestão zero. O restante pode ser dividido entre os outros três destinos, com pesos configuráveis.

Exemplo: R$ 1.200 livres e R$ 300 faltando para a reserva. Sobram R$ 900. Pesos 2, 1 e 1 destinam R$ 450, R$ 225 e R$ 225. Se todos os pesos forem zero, os R$ 900 ficam sem alocação. Sugestão não cria dívida e não manda dinheiro para o banco.

## Efeito de cada operação

| Evento | Caixa disponível | Resultado ou posição |
| --- | --- | --- |
| Transferir R$ 200 do banco para a carteira | Total inalterado | A origem diminui e o destino aumenta. |
| Aplicar R$ 500 de uma conta que tinha R$ 2.000 | R$ 1.500 na conta | R$ 500 na aplicação. Patrimônio financeiro de R$ 2.000 antes de custos. |
| Reservar R$ 300 para um computador, sem mover dinheiro | Sem alteração | Aumenta a destinação ao objetivo. |
| Resgatar uma aplicação e comprar o computador | O resgate aumenta o caixa e a compra o reduz | Só a compra representa uso do recurso para o objetivo. Separar o principal de eventual rendimento. |
| Comprar R$ 200 no crédito | Sem débito bancário imediato | Reconhecer a compra e a obrigação no cartão. |
| Pagar a fatura de R$ 200 | Caixa reduzido em R$ 200 | A dívida diminui. O consumo segue em R$ 200. |
| Estornar um pagamento | Repor o valor às origens conforme o evento | Manter o pagamento original e a correção vinculada. |

Uma aquisição pode trocar dinheiro por um bem. Se o patrimônio incluir esse bem, separar o valor de avaliação do preço pago. Sem a cobertura dos passivos ou dos ativos, a posição fica marcada como parcial.

## Saldo final projetado

Começar pelo saldo conhecido na data de corte. Tirar só as saídas futuras que ainda estão pendentes dentro do período. A simulação aparece à parte. Incluir renda prevista que ainda não entrou exige uma decisão explícita sobre o horizonte.

| Etapa | Saldo conhecido | Pendências | Projeção |
| --- | ---: | ---: | ---: |
| Antes do pagamento | R$ 5.000 | R$ 3.200 | R$ 1.800 |
| Após pagar R$ 1.500 | R$ 3.500 | R$ 1.700 | R$ 1.800 |
| Após importar o comprovante desse pagamento | R$ 3.500 | R$ 1.700 | R$ 1.800 |
| Com uma compra simulada de R$ 100 | R$ 3.500 | R$ 1.700 | R$ 1.700 na simulação |

O pagamento reduz caixa e pendência na mesma medida. A projeção só muda quando chega informação nova ou quando a hipótese muda. Resultado negativo continua visível.

## O que uma fatura comprova

Uma fatura com compras de R$ 80 e R$ 40 registra R$ 120 de consumo. A linha “Total a pagar” serve para conferir. Quando o extrato do banco traz o débito de R$ 120 do pagamento, o caixa diminui e a dívida se quita. O consumo continua em R$ 120.

O mesmo documento pode chegar em CSV e em PDF. Cada arquivo é uma evidência. Uma compra pode ter duas evidências, e duas compras iguais podem estar no mesmo arquivo. A [conciliação](requisitos.md#contrato-do-lote) precisa preservar essa diferença.

## Revisão mensal

Conferir a data do último extrato, as contas sem saldo conhecido, a diferença entre previsto e realizado, os pagamentos ainda em aberto e os itens sem categoria. Depois, olhar a cobertura da reserva, o ritmo dos aportes e a evolução dos objetivos. Se os dados bastarem, acompanhar o patrimônio líquido e a rentabilidade real, já descontados custos, tributos e a inflação do período.

## Referências para consulta

- [CVM — Planejamento de gastos](https://www.gov.br/investidor/pt-br/investir/antes-de-investir/organize-a-sua-vida-financeira/passo-03-planeje-os-seus-gastos), [reservas para emergências](https://www.gov.br/investidor/pt-br/investir/antes-de-investir/defina-seus-objetivos/emergencias-e-aposentadoria) e [gestão de reservas](https://www.gov.br/investidor/pt-br/penso-logo-invisto/planejamento-e-gestao-de-reservas-financeiras).
- [CVM — Liquidez](https://www.gov.br/investidor/pt-br/investir/antes-de-investir/entenda-as-caracteristicas-dos-investimentos/liquidez).
- [Tesouro Direto — Regras e regulamento](https://www.tesourodireto.com.br/sobre-o-tesouro/regras-e-regulamento) e [efeitos da venda antecipada](https://www.tesourodireto.com.br/b/rentabilidade-negativa-calma-entenda-).
- [FGC — Garantia e condições de cobertura](https://www.fgc.org.br/sobre-garantia-fgc).
