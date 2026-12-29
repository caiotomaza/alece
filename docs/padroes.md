Estas são diretrizes de projeto. Para alterar a árvore atual, siga o [guia de contribuição](../CONTRIBUTING.md) e confira os limites de cada módulo no [handbook](../HANDBOOK.md).

**Recomendação de 18/12/2026.** Um repositório só. O núcleo Go é um **monólito modular por domínio**. **Portas e adaptadores** separam a regra financeira da tecnologia de fora. Cada função nasce inteira, de ponta a ponta, em **fatia vertical**.

O primeiro fluxo é cadastrar uma conta, quitar uma despesa, reconhecer o pagamento no extrato e recuperar os dados de uma cópia. A mesma sequência tem de funcionar na janela e no navegador. A stack foi escolhida para o projeto. A estrutura abaixo é proposta para o código novo. A versão de referência usava Django.

## Por que esse modelo

O `AGENTS.md` recebido já pede cálculo no domínio e gravação no serviço transacional. Vale manter essa separação. No legado, o cálculo ficava em `src/model/finance/domain` e modelo persistente em `src/controller/apps/finance/models.py`. Para entender uma quitação, a pessoa já precisa atravessar várias pastas. Na árvore atual, consulte [a regra de quitação](../internal/expenses/settlement.go). Os nomes na estrutura proposta abaixo são ilustrativos.

| Decisão | Aplicação no ALECE |
| --- | --- |
| Monólito modular | Contas, despesas e lançamentos têm responsabilidades distintas e compartilham uma transação SQLite. A família instala um produto. |
| Arquitetura hexagonal | A janela Wails e a API HTTP chamam a mesma operação Go. O caso de uso define o que precisa do armazenamento e o adaptador SQLite atende a esse contrato. |
| Fatias verticais | Entregar “quitar uma despesa” com tela, regras, persistência e testes. O próximo incremento pode ser “conciliar pelo extrato”. |
| MVC | A separação entre apresentação, entrada e modelo ajuda a entender uma tela. Usar pastas globais `models/`, `views/` e `controllers/` espalharia cada operação financeira por toda a árvore. |
| Microsserviços | Só considerar a extração de um módulo se houver demanda comprovada por operação ou escala independente. O leitor Python pode executar sob demanda sem manter uma segunda API. |

## Organização do repositório

Um módulo Go na raiz, com `go.mod` e `go.sum`. O Vue tem o próprio `web/package.json` e o arquivo de dependências travadas. O leitor Python usa `tools/importador/pyproject.toml`, com dependências fixadas. No código, cada linguagem segue as convenções próprias da sua pilha.

### Estrutura inicial

Cada caminho nasce quando a primeira função precisar dele. A tabela mostra onde trabalhar no primeiro fluxo completo. O encaixe nos quatro sistemas, os diagramas e o contrato da tela estão em [arquitetura](arquitetura.md).

| Caminho a partir da raiz | Responsabilidade |
| --- | --- |
| `cmd/desktop/main.go` | Abrir a janela, registrar os métodos Wails e encerrar o programa. |
| `cmd/server/main.go` | Iniciar o HTTP, servir a interface e encerrar as conexões. A compilação do servidor deve dispensar Wails e bibliotecas gráficas. |
| `internal/app/app.go` | Criar os serviços comuns e fornecer as dependências aos dois executáveis. Cada `main.go` conecta seu próprio transporte. |
| `internal/identity/` | Autenticar usuários e verificar permissões por perfil, objeto e operação. |
| `internal/accounts/` | Cadastrar contas, carteira, cartões e faturas. Conferir titularidade e moeda. |
| `internal/expenses/` | Gerir recorrências, ocorrências, gastos imprevistos e quitação. Alterar uma recorrência preserva o histórico. Começar com `occurrence.go`, `settle.go` e `settle_test.go`. |
| `internal/ledger/` | Validar os eventos, as partidas, o equilíbrio por moeda e os estornos. Toda alteração de saldo passa por essas regras. |
| `internal/desktop/` e `internal/httpapi/` | Traduzir pedidos Wails ou HTTP, recuperar a sessão e mapear resultados e erros. |
| `internal/storage/sqlite/` | Implementar consultas e transações. Manter migrações ordenadas em `migrations/` dentro deste pacote. |
| `internal/imports/` | Preparar a prévia, conciliar evidências e coordenar a confirmação do lote. |
| `tools/importador/` | Extrair documentos em Python. Manter o pacote em `src/alece_importador/` e os respectivos testes em `tests/`. |
| `web/src/` | Organizar a interface por tarefa e concentrar a comunicação em adaptadores. |
| `tests/fixtures/` | Compartilhar exemplos sintéticos e resultados esperados entre Go, Python e TypeScript. Testes específicos ficam junto do código que verificam. |

**Quando o produto crescer.** Aí entram `internal/planning/` (agenda de renda, orçamento, simulação), `internal/investments/` (posição, objetivo, resgate) e `internal/reports/` (consulta consolidada e exportação). Relatório só lê o que a pessoa pode ver. Decisão que acompanha o código vai para `docs/`. Automação reutilizável vai para `scripts/`. Sem diretório vazio e sem um pacote genérico `utils`.

### Organização do frontend

| Caminho dentro de `web/` | O que fica ali |
| --- | --- |
| `src/features/expenses/` | `SettleExpense.vue` para o formulário, `useSettlement.ts` para envio e estados da tela e `useSettlement.spec.ts` para os testes. |
| `src/features/imports/` | Seleção do arquivo, progresso, prévia e revisão dos conflitos. |
| `src/adapters/` | `finance.ts` descreve as operações disponíveis. `http.ts` e `wails.ts` implementam o contrato. Carregar apenas o adaptador do destino compilado. |
| `src/components/` | Controles realmente reutilizados, como campo de valor ou seletor de perfil. Um componente de uso exclusivo fica junto da funcionalidade. |
| `src/stores/` | Estado compartilhado de sessão, perfil e período em Pinia. Manter rascunhos locais no formulário. Limpar dados sensíveis na troca de perfil. |
| `assets.go` e `dist/` | Gerar `dist/` com Vite antes de compilar Go. Incorporar a saída correspondente ao destino com `//go:embed` em `web/assets.go`. Gerar cada pacote em área de compilação própria. |

A tela pode avisar um preenchimento errado. Autorizar o pagamento, devolver o saldo e calcular a projeção oficial cabe ao Go. Mudar o layout de um PDF mexe no leitor e nos testes dele, não no formulário de quitação.

## Componentes da interface

Os mesmos componentes Vue servem a janela do Wails e o navegador. O que muda é a distribuição, conforme o espaço. Nesta etapa não há aplicativo móvel nativo. Valores, permissão e confirmação continuam no Go. Medida e estado visual ficam em [Design](design.md#tipografia-medidas-e-espaçamento).

| Local proposto em `web/src/` | Responsabilidade |
| --- | --- |
| `styles/tokens.css` | Definir medidas, raios, tipografia, foco, tempos de movimento e cores por função. Sobrescrever as cores no tema escuro sem duplicar componentes. |
| `assets/fonts/` e `assets/icons/` | Distribuir o WOFF2 e os SVGs usados, com seus avisos de licença. Versionar o conjunto junto do frontend. |
| `components/AppIcon.vue` | Buscar o desenho no catálogo permitido. Fixar proporção, traço e tamanho. O botão pai fornece o alvo e o nome acessível. |
| `components/` | Compartilhar campo de dinheiro, diálogo, aviso, seletor de período e estados de carregamento quando houver uso em mais de uma tela. |
| `features/` | Manter a revisão da fatura, o rateio e a matriz de permissões nos respectivos módulos. Testar os estados específicos ao lado de cada tarefa. |
| `adapters/` | Mapear abrir arquivo, progresso, cancelamento e resultado para o mesmo contrato nos dois ambientes. |

### Regras de implementação

1. **Composição.** Preferir HTML semântico, rótulos nativos e botões reais. Usar Grid e Flexbox, `minmax(0, 1fr)` e consultas de contêiner para responder ao espaço do painel. O ponto de mudança depende da largura disponível. Não detectar o tipo de aparelho pelo nome do navegador.
2. **Fontes e SVGs.** Usar `@font-face` com arquivo empacotado pelo Vite, `font-display: swap` e fallback `system-ui, sans-serif`. Referenciar apenas a cópia escolhida de Inter, sem `local()` ou CDN. Os SVGs oficiais podem entrar como arquivos locais ou [componentes Vue da Lucide](https://lucide.dev/guide/vue/getting-started) com importações explícitas. Escolher uma via por catálogo e conferir o SVG final. Nunca injetar uma string SVG recebida do usuário por `v-html`.
3. **Janelas.** Preferir `<dialog>` aberto com `showModal()` quando a tarefa for modal. Para uma superfície não modal, avaliar `popover` com detecção de suporte. [Teleport](https://vuejs.org/guide/built-ins/teleport.html) muda o local de renderização e não cuida sozinho do foco. Se o comportamento nativo não bastar, avaliar [Dialog](https://reka-ui.com/docs/components/dialog) e [Popover](https://reka-ui.com/docs/components/popover) do Reka UI em um componente comum. Evitar duas implementações concorrentes.
4. **Navegação.** Usar `nav`, título de página e link para pular a navegação. Indicar o destino ativo com `aria-current="page"`. Após mudar de rota, atualizar o título e posicionar o foco no conteúdo. Uma atualização de saldo não desloca o foco. Permitir sair de um menu com Escape.
5. **Concorrência.** Identificar cada consulta por sessão, perfil, período e filtros. No HTTP, cancelar leituras obsoletas com `AbortController`. No Wails, ignorar a resposta se o contexto tiver mudado. Uma escrita interrompida exige reconciliação por chave de idempotência. Cancelar a espera do cliente não prova que a operação foi revertida.
6. **Retorno visual.** Manter estados distintos para inicialização, atualização, vazio, erro e dado desatualizado. Reunir mensagens repetidas, manter falhas relevantes visíveis e nunca incluir dados de outro perfil em anúncios. O importador informa a etapa real e, quando possível, o total processado.
7. **Desempenho.** Abrir o resumo antes de carregar gráficos detalhados. Paginar movimentações. Se for necessária virtualização, testar foco, leitura da posição e acesso ao conteúdo fora da área visível. Carregar dados sob demanda sem alterar o saldo consolidado.

### Critérios para integrar uma mudança visual

- Revisar os estilos compartilhados antes de adicionar uma nova medida ou cor. Verificar IDs de ícones permitidos, peso, licença e ausência de fontes remotas. Rastrear o requisito em [Interface adaptável](requisitos.md#interface-adaptável-e-acessibilidade).
- Em Vitest e Vue Test Utils, testar propriedades, estados, cancelamento, emissão de eventos, textos e erros. No navegador, usar Playwright para teclado, toque, tema, idiomas e navegação. Conferir o resultado financeiro nos dois adaptadores.
- Rodar verificações automáticas de acessibilidade e completar a [matriz manual](design.md#validação-do-design). Guardar capturas de regressão por motor com dados sintéticos. Comparar o mesmo motor com a própria referência.
- Nos pacotes reais, testar WebView2 no Windows, WebKitGTK no Linux e WebKit no macOS. Na web do NAS, testar também Safari no iOS e iPadOS, Chrome no Android e Firefox no desktop. A emulação de viewport não comprova suporte ao teclado virtual, leitor de tela ou seletor de arquivo nativo.

Referências técnicas de [acessibilidade no Vue](https://vuejs.org/guide/best-practices/accessibility.html), [desempenho no Vue](https://vuejs.org/guide/best-practices/performance.html), [arquivos estáticos no Vite](https://vite.dev/guide/assets.html), [motores do Wails](https://wails.io/faq/), [testes do Wails](https://wails.io/guides/e2e-testing/), [emulação com Playwright](https://playwright.dev/docs/emulation) e [limites dos testes automáticos](https://playwright.dev/docs/accessibility-testing).

## Regras de dependência

1. **O caso de uso pertence ao módulo que decide.** `expenses.Settle` decide se a ocorrência pode ser quitada. `ledger` verifica o lançamento. `imports` pode pedir uma quitação ou associar uma evidência a uma partida existente. `expenses` não importa `imports`.
2. **O núcleo desconhece a tecnologia de entrada.** Um pacote financeiro não importa Wails, rotas HTTP, implementações SQLite ou o executável Python. O método da janela e a rota entregam à operação a identidade autenticada e os mesmos dados de negócio.
3. **Definir interfaces pequenas onde forem consumidas.** Se `expenses` precisar de uma operação transacional, declarar o contrato perto de `settle.go`. Implementá-lo em `internal/storage/sqlite/` e conectá-lo em `internal/app/`. Para um cálculo puro, basta uma função com testes.
4. **Manter uma única direção de dependência.** `expenses` pode usar `ledger`. O pacote `ledger` recebe partidas sem depender de despesas. Se dois módulos precisarem importar um ao outro, identificar quem coordena a operação ou extrair apenas o conceito comum. Evitar uma camada obrigatória de controlador, serviço e repositório para cada tabela.
5. **A operação externa define a transação.** Uma quitação isolada abre uma transação. Ao confirmar um lote, reutilizar a lógica de quitação dentro da transação do lote. Nenhuma função interna confirma uma parcela por conta própria. Se uma etapa falhar, reverter o conjunto.
6. **Testar os limites.** No Go, conferir a árvore de dependências de `./cmd/server` com `go list -deps` e rejeitar uma dependência de Wails nesse destino. Testar a regra de quitação sem inicializar o navegador, o SQLite ou o Python. Testar o adaptador de persistência separadamente com SQLite real.

## Primeira entrega

| Ordem | Funcionalidade e requisito | Como verificar |
| --- | --- | --- |
| 1 | Perfil e conta local. A-01, A-02 e F-M08 | Abrir a aplicação, cadastrar uma conta com R$ 500 e reabrir. Mostrar R$ 500 ao titular e negar acesso a outro perfil. |
| 2 | Quitação. F-M07 e F-M13 | Pagar R$ 120 de internet e verificar R$ 380. Repetir a confirmação sem outro débito. Depois testar o rateio em duas origens. |
| 3 | Mesma operação pela web. F-I04 e F-I05 | Rodar o servidor em Docker com uma cópia independente dos dados iniciais. Repetir o pagamento e comparar saldo, eventos e permissões com o desktop. |
| 4 | Importação de um CSV. F-C03, F-C07 e F-C13 a F-C16 | Arrastar ou selecionar o extrato com o débito já pago. Vincular a linha ao pagamento. O saldo continua em R$ 380 mesmo após nova importação. |
| 5 | Recuperação. RNF-05 e RNF-07 | Restaurar a cópia em destino vazio. Conferir saldo, permissões e vínculo com o extrato. Atualizar e reabrir sem perder os dados. |

Primeiro a regra em Go, com dado sintético. Depois a persistência, a interface e os dois acessos, em passos curtos. Empacotar o mínimo em Windows, Linux e macOS cedo, antes de portar o Django inteiro. Os [critérios de migração](stacks.md#ensaio-para-decidir-a-migração) vêm antes de aposentar a versão em uso.

## Dois programas e um núcleo financeiro

Cada versão do ALECE gera pacotes de desktop e uma imagem de servidor. No desktop abre uma janela do Wails. No servidor sobe um serviço Go para o navegador. Os dois usam as mesmas funções para checar permissão, validar entrada, calcular e gravar.

| Fronteira | Desktop | Servidor |
| --- | --- | --- |
| Entrada | Método Go autorizado chamado pela janela | Rota HTTP autenticada |
| Identidade | Sessão da aplicação vinculada à janela e ao usuário | Sessão de cada requisição, com proteção contra CSRF quando houver cookies |
| Regra | `expenses.Settle` | A mesma função `expenses.Settle` |
| Retorno | Resultado tipado entregue à janela que solicitou a ação | Resposta JSON entregue ao solicitante |
| Documento | Arquivo arrastado ou escolhido no seletor nativo | Arquivo arrastado ou selecionado, enviado em requisição autorizada e limitada |
| Persistência | Diretório privado da conta do sistema operacional | Diretório persistente montado no contêiner |

### Contrato entre a tela e o serviço

A tela Vue chama algo como `finance.settleExpense(request)`. Um adaptador TypeScript usa as funções geradas pelo Wails. O outro usa `fetch`. Os campos, os centavos, os códigos de erro e a regra de repetição são os mesmos. Na inicialização, o programa registra a implementação daquele destino.

O Go recebe a identidade que o adaptador já validou, mais a operação e os parâmetros. A autorização financeira acontece dentro do caso de uso. Identidade, permissão ou saldo vindos da tela não provam nada. Usuário e perfil atuais não ficam numa variável global do servidor.

O resultado de um pagamento volta só para a sessão que pediu. Se a edição familiar precisar refrescar outras telas, o primeiro passo é consultar de novo, com autorização, ao reabrir a aba. Uma notificação futura respeita o destinatário e a permissão da hora. Saldo e nome de despesa não saem num evento global.

### Integração com o sistema

- **Desktop.** Servir a interface local empacotada. Disponibilizar somente métodos necessários à janela. Não expor execução de comandos, SQL arbitrário ou leitura livre do disco. Links externos devem abrir fora da janela privilegiada.
- **Servidor.** Manter o executável independente de GTK, WebView e diálogos nativos. O navegador envia os dados do arquivo. Um caminho recebido do cliente nunca identifica um arquivo a abrir no servidor.
- **Ambos.** Compartilhar as validações de arquivos, os limites de processamento, o controle de acesso, o histórico e a resposta de erro. Um relatório longo deve permitir acompanhar o progresso sem bloquear a navegação.

### Comunicação com o leitor Python

O módulo Go em `internal/imports/` controla o lote. O leitor em `tools/importador/` é um programa auxiliar com versão própria, distribuído com o ALECE. Em uma instalação local ele roda no computador. Na web, roda dentro da instalação do servidor da família. O navegador transmite o arquivo selecionado ao servidor autorizado.

1. **Receber.** O núcleo verifica usuário, perfil, destino, tamanho e formato. Cria um identificador de lote e calcula o hash dos bytes. Não usar o nome fornecido pelo usuário como caminho de gravação.
2. **Ler.** Iniciar o executável conhecido sem passar por um shell. Fornecer os bytes por entrada padrão ou por cópia temporária privada. Limitar páginas, linhas, bytes descompactados, memória, saída e tempo. Começar com um leitor por vez em máquinas modestas.
3. **Responder.** Devolver registros JSON por linha, com versão do contrato, leitor, layout, página ou linha, texto original, data, moeda, valor decimal como texto, sentido e referência do banco quando existir. Informar erros por campo e terminar com contagens e totais. Uma resposta interrompida invalida a prévia completa.
4. **Validar.** Go confere o contrato, converte o valor para a menor unidade da moeda sem passar por ponto flutuante e atribui o efeito financeiro conforme o tipo de documento. Rejeitar valores inconsistentes. Uma compra no cartão cria obrigação, sem débito imediato na conta bancária.
5. **Conciliar.** Resolver o identificador bancário dentro da instituição e da conta. Na ausência dele, a posição no arquivo distingue as ocorrências do lote. Comparar arquivos sobrepostos por evidências e correspondência um a um. Uma assinatura calculada com texto, data e valor só indica semelhança.
6. **Confirmar.** Revalidar autorização e versão da prévia. Gravar os itens aceitos e o resultado da confirmação na mesma transação, protegida por uma chave de idempotência. Depois de uma resposta perdida, a repetição deve devolver o mesmo resultado.

**Exemplo de uma linha devolvida pelo leitor.** O identificador bancário pode faltar. O ALECE conserva essa distinção.

```json
{"versao":1,"tipo":"movimento","origem":{"linha":2},"data":"2026-12-18","descricao":"Mercado","valor_original":"-12,5","valor":"12.50","moeda":"BRL","sentido":"debito","id_banco":null}
```

O processo auxiliar não recebe credenciais do banco, tokens de sessão ou acesso direto à API. Aplicar restrições de rede e arquivos compatíveis com cada sistema. Um processo separado, sozinho, não garante isolamento. Remover temporários ao concluir, cancelar ou recuperar uma falha. Não registrar documentos ou valores brutos em logs.

Testar a mesma amostra no desktop e no servidor. Comparar as linhas de origem, exceções, vínculos, totais e estornos. Incluir encerramento do leitor no meio de uma página, permissão revogada antes da confirmação e duas confirmações simultâneas do mesmo lote.

### Armazenamento por ambiente

| Sistema | Local proposto para os dados |
| --- | --- |
| Windows | `%LOCALAPPDATA%\ALECE\data`, separado da pasta do programa |
| Linux | `$XDG_DATA_HOME/alece` ou `~/.local/share/alece` quando a variável estiver vazia |
| macOS | `~/Library/Application Support/ALECE/` para distribuição direta, respeitando o contêiner da aplicação se houver sandbox |
| Docker | `/data` no contêiner, ligado a um diretório persistente. No ZimaOS, conferir o caminho efetivo de AppData antes de propor `/DATA/AppData/alece` |

Na criação da base, gravar uma identidade da instalação e a versão do esquema. Reabrir uma instalação existente sem acesso ao diretório deve resultar em erro claro. Não criar silenciosamente uma base vazia em outro caminho. Uma segunda abertura local deve trazer a janela existente para frente ou informar que os dados já estão em uso.

## Publicação e manutenção

1. Integrar mudanças revisadas em `develop` e promover a versão validada para `main`. Marcar o commit estável com uma tag e compilar todos os destinos a partir dessa revisão.
2. Compilar a interface para os dois adaptadores. Empacotar o leitor Python por sistema e arquitetura e testar o contrato com o executável distribuído. Executar testes dos contratos antes de gerar os pacotes do sistema e a imagem Docker.
3. Assinar os artefatos conforme a plataforma, gerar hashes SHA-256 e publicar a procedência verificável. Validar os pacotes em sistemas limpos. Não sugerir que o usuário desative proteções para concluir a instalação.
4. Publicar uma release com os downloads por sistema e arquitetura. Manter o ZIP de código identificável e separado do pacote para instalação. No README, direcionar a pessoa diretamente ao pacote apropriado.
5. Publicar a imagem no GHCR com a tag da versão e atualizar `latest` somente depois dos testes da versão estável. O Compose do ZimaOS deve ser completo, com volume, porta configurável, política de reinício, verificação de saúde e metadados `x-casaos`. Não montar o socket Docker nem solicitar modo privilegiado.
6. Ao atualizar, identificar a versão anterior, criar uma cópia consistente, executar migrações e conferir a integridade. Se o esquema novo impedir a abertura pelo programa anterior, restaurar a cópia compatível em um destino isolado antes de retornar.
7. Em servidor, manter as credenciais fora da imagem e proteger o primeiro cadastro com uma autorização de uso único controlada pelo operador. O primeiro visitante da rede não pode reivindicar a instalação.

## Transição da base Python

Django e PostgreSQL continuam como referência até a comparação acabar. Quando a migração começar, as instruções do repositório separam o comando do legado dos testes em Go, Vue e Python. O primeiro protótipo usa dado sintético e não escreve na base antiga.

- **Cálculos.** Comparar operações de `src/model/finance/domain/calculations.py`, inclusive `ROUND_HALF_UP`, valores ausentes, rateio e metas, com testes equivalentes em Go.
- **Reserva.** O teste antigo de média usa R$ 500, R$ 300 e R$ 200. A média arredondada é R$ 333,33. Somada a R$ 532,90 e R$ 444,28, vezes sete meses, dá R$ 9.173,57. É compatibilidade da política antiga, não a meta por essenciais de [Conceitos](conceitos.md#meta-e-cobertura).
- **Importação.** Comparar resultados esperados dos leitores em `src/controller/apps/finance/services/importers.py` e os vínculos em `imports.py`. Preservar identificadores de origem, linhas ignoradas, sinais e explicações de conflito.
- **Conversão.** Importar uma exportação validada do PostgreSQL para uma nova base SQLite. Mapear chaves, casas decimais, valores nulos, titularidade, autorizações e vínculos. Não converter senhas em texto puro. Se os hashes não forem compatíveis, prever redefinição segura sem bloquear o único administrador.
- **Aceite.** Comparar os resultados por perfil e competência. Demonstrar que a migração interrompida pode ser refeita sem duplicação e que a origem continua disponível. Só então planejar a troca da instalação real.

## Dados e invariantes

| Conceito | Identidade e vínculo | Restrição |
| --- | --- | --- |
| Núcleo, usuário e perfil | Associação ao núcleo e permissões por operação | O núcleo revalida o perfil em cada consulta e alteração. |
| Recorrência e ocorrência | Regra, competência, titular e vigência | Uma ocorrência ativa para cada regra e competência. |
| Evento e partida | Identificador, moeda, valor em centavos, conta e origem | Os débitos e créditos do grupo precisam fechar por moeda. |
| Compra e liquidação | Cartão, compra, fatura e pagamento | A compra reconhece a obrigação. O pagamento reduz a dívida e o caixa. |
| Importação | Hash do lote, linha, conta, descrição original, identificador externo e vínculo | Preservar a linha importada e separar evidência de efeito financeiro. |
| Objetivo e posição | Titular, categoria, valor alocado e data de avaliação | Não duplicar o mesmo ativo em objetivos e patrimônio. |
| Rascunho | Autor, escopo, competência e hipótese | Não gravar partidas até a conversão explícita. |

### Dinheiro e tempo

- Armazenar BRL em centavos inteiros com limites explícitos. Rejeitar valores ambíguos, estouro numérico e precisão excedente onde não houver regra de conversão. Não usar ponto flutuante binário como fonte de verdade.
- Aceitar formatação local na interface e usar representação inequívoca na API. `"12000"` em um campo chamado `amount_cents` significa R$ 120,00. Se a API usar números JSON, validar também a faixa exata do cliente.
- Guardar valor ausente como nulo. Zero é um valor válido. Definir o arredondamento dos cálculos derivados e conservar o total dos rateios em centavos.
- Separar competência `AAAA-MM`, data civil da compra, data de liquidação e instante do registro. Usar o fuso do perfil para determinar o mês. Não presumir que a data de importação é a data da compra.

## Exemplo de implementação de um pagamento

**Caso de uso F-M13.** Confirmar R$ 120 de internet, R$ 70 da conta corrente e R$ 50 da carteira. Pagamento dividido veio do sistema anterior e ainda precisa ser validado na aplicação nova.

| Ao trabalhar em… | Abrir primeiro | Pergunta que o teste deve responder |
| --- | --- | --- |
| Formulário de quitação | `web/src/features/expenses/SettleExpense.vue` | A pessoa consegue escolher as duas origens e conferir o total antes de pagar? |
| Entrada pelo aplicativo ou pelo servidor | `internal/desktop/expenses.go` ou `internal/httpapi/expenses.go` | Os dois caminhos passam o mesmo pedido à operação e respeitam o perfil autenticado? |
| Regra de quitação | `internal/expenses/settle.go` | O rateio fecha a obrigação e respeita a vigência e o valor em aberto? |
| Partidas financeiras | `internal/ledger/posting.go` | Os débitos e créditos fecham para a moeda escolhida? |
| Persistência | `internal/storage/sqlite/settlement.go` | Uma falha na segunda origem desfaz a alteração na primeira? |
| Conciliação posterior | `internal/imports/match.go` | O débito de R$ 70 do extrato encontra a parcela bancária sem duplicar a despesa? |

### Ordem de execução

1. A tela envia a ocorrência, o perfil, a data, as origens e uma chave de idempotência. A aplicação identifica o usuário pela sessão.
2. O serviço valida os campos e abre a transação. Confere a permissão de edição, a titularidade e o acesso às origens antes de revelar qualquer resultado anterior.
3. O serviço consulta a chave no escopo da operação, do autor e do perfil. Em um reenvio idêntico, devolve o resultado anterior. Com outro conteúdo, retorna conflito. Em um pedido novo, relê a ocorrência e os saldos, valida moeda e parcelas e impede uma nova quitação de uma ocorrência encerrada.
4. O módulo financeiro grava o evento, as partidas, os vínculos e o resultado da confirmação. Se a carteira não tiver R$ 50 disponíveis, nenhuma das origens é debitada.
5. Depois da confirmação da transação, a tela atualiza o saldo, o total pendente e a projeção a partir do resultado persistido.
6. Quando o extrato da conta chegar, a linha de R$ 70 deverá ser comparada com a parcela bancária. Comparar apenas com os R$ 120 da categoria impediria a conciliação correta.

| Partida do exemplo | Débito | Crédito |
| --- | ---: | ---: |
| Despesa de internet, se reconhecida no ato da quitação | R$ 120,00 | — |
| Conta corrente | — | R$ 70,00 |
| Carteira | — | R$ 50,00 |
| Total | R$ 120,00 | R$ 120,00 |

Se a obrigação já tiver sido reconhecida, o débito baixa o passivo correspondente. Registrar outra despesa duplicaria o consumo. Na interface, o usuário escolhe as origens e vê o resultado em linguagem comum.

### Contrato de integração

Na edição web, uma possível rota é `POST /api/occurrences/{id}/settlements`. A URL é ilustrativa. O contrato precisa definir moeda, formato de valor, comportamento de repetição, autenticação, erros e campos retornados. Não aceitar no corpo o papel de administrador nem a identidade do autor como prova de autorização.

| Condição | Resposta proposta | Efeito nos dados |
| --- | --- | --- |
| Operação válida | `201` com identificador e totais atualizados | Um grupo completo. |
| Reenvio equivalente | `200` com o mesmo identificador | Nenhum débito adicional. |
| Versão vencida ou chave reutilizada com outro corpo | `409` com instrução para atualizar os dados | Nenhum efeito parcial. |
| Rateio incompleto ou valor inválido | `422` com erro associado ao campo | Permitir correção antes de reenviar. |
| Sessão ausente ou acesso negado | `401` ou `403`, conforme a política de exposição | Não revelar conteúdo de outro perfil. |

## Persistência e recuperação

1. Configurar chaves estrangeiras em cada conexão SQLite e verificar a configuração em teste. Usar consultas parametrizadas, restrições de unicidade e validações no banco para invariantes locais.
2. Ler documentos e fazer cálculos demorados antes da escrita. No adaptador SQLite, usar o mesmo `sql.Tx` para todas as consultas e gravações da confirmação. Uma chamada direta a `sql.DB` nesse trecho pode executar fora da transação. Tratar contenção sem duplicar efeitos.
3. Aplicar migrações ordenadas e registradas. Testar instalação vazia e atualização a partir de uma cópia da versão anterior. Não alterar uma migração já distribuída.
4. Criar cópia consistente pela API de backup do SQLite ou procedimento equivalente validado. Incluir anexos, configuração necessária e manifesto com versão do esquema e hashes. Tratar chaves e permissões separadamente.
5. Restaurar em diretório isolado. Conferir integridade do banco, referências, usuários, permissões, saldos, totais por competência e recuperação de anexos. Nunca testar a restauração sobre a única base ativa.

Estorno corrige uma operação. Restauração recupera a instalação. Voltar o binário corrige uma versão do programa. Cada um tem pré-condição e limite próprios.

## Segurança e privacidade

- Proteger o cadastro inicial e armazenar apenas hashes adequados de senhas e códigos de recuperação. Limitar tentativas e revogar sessões quando necessário.
- Verificar autorização por objeto no serviço, inclusive em exportações e sugestões de conciliação. Para sessões por cookie, tratar proteção contra CSRF, atributos de cookie e validação de origem.
- Restringir tipo, tamanho, páginas, quantidade de linhas e recursos de processamento dos arquivos. Guardar documentos fora da pasta pública. Não executar macros nem buscar recursos externos embutidos.
- Evitar segredos, documentos bancários, valores pessoais e descrições completas nos logs. Registrar identificador técnico, etapa, duração e resultado para diagnóstico.
- Testar a operação sem internet. Publicar a aplicação na rede somente com controles de acesso e transporte apropriados.

## Como trabalhar em cada mudança

1. **Analisar.** Localizar o requisito e reproduzir o comportamento com dados sintéticos. Identificar a regra afetada e o risco de migração.
2. **Planejar.** Delimitar a alteração, o resultado esperado e como desfazê-la. Registrar decisões estruturais nesta nota com data, alternativas, justificativa e consequência.
3. **Implementar.** Fazer a menor mudança completa. Separar em commits distintos o que for migração de dados, regra de negócio ou ajuste visual quando isso facilitar a revisão.
4. **Validar localmente.** Executar os testes aplicáveis, registrar falhas e indicar o que permaneceu sem verificação. Não usar uma captura de tela como prova de consistência contábil.

### Critérios de revisão

| Nível | Evidência mínima para o caso de pagamento |
| --- | --- |
| Regra isolada | Soma exata, saldo insuficiente, valor zero e ordem de rateio. |
| Integração com SQLite | Falha na segunda origem reverte a primeira. Duas confirmações simultâneas não duplicam a quitação. |
| API e autorização | Usuário sem acesso não lê nem altera a ocorrência. Um reenvio equivalente devolve o mesmo evento. |
| Interface | Foco, cancelamento, erro em campo, origem do dinheiro e confirmação por teclado e toque. |
| Regressão financeira | A importação posterior vincula a parcela. O estorno devolve os valores às contas corretas. |
| Entrega | Instalação limpa, atualização, integridade do backup e recuperação em ambiente isolado. |

No código Go, adotar formatação padrão, testes de pacote e análise estática. No frontend, verificar tipos, componentes e fluxos reais no navegador. Antes de publicar, conferir as dependências, a licença dos recursos, o manifesto dos artefatos e o procedimento de atualização. Esses controles são propostos para o futuro repositório e não atestam a execução de uma suíte nesta revisão.

## Pesquisa e referências

- [Martin Fowler — Model View Controller](https://martinfowler.com/eaaCatalog/modelViewController.html) e [Django — organização de modelos, templates e views](https://docs.djangoproject.com/en/5.2/faq/general/). Fundamentam a separação de apresentação e controle.
- [Alistair Cockburn — Hexagonal Architecture](https://alistair.cockburn.us/hexagonal-architecture/). Fundamenta o uso de adaptadores para chamar o mesmo comportamento por caminhos diferentes.
- [Go — organização de módulos](https://go.dev/doc/modules/layout), [transações](https://go.dev/doc/database/execute-transactions), [consultas parametrizadas](https://go.dev/doc/database/sql-injection) e [práticas de segurança](https://go.dev/doc/security/best-practices).
- [SQLite — precisão numérica](https://www.sqlite.org/floatingpoint.html), [chaves estrangeiras](https://www.sqlite.org/foreignkeys.html) e [backup consistente](https://www.sqlite.org/backup.html).
- [OWASP — autorização](https://cheatsheetseries.owasp.org/cheatsheets/Authorization_Cheat_Sheet.html) e [recebimento de arquivos](https://cheatsheetseries.owasp.org/cheatsheets/File_Upload_Cheat_Sheet.html).
- [Martin Fowler — Monolith First](https://martinfowler.com/bliki/MonolithFirst.html) e [Jimmy Bogard — Vertical Slice Architecture](https://www.jimmybogard.com/vertical-slice-architecture/). Critérios para escolher o tamanho das entregas e os limites entre módulos.
- [Go — interfaces](https://go.dev/wiki/CodeReviewComments#interfaces) e [arquivos incorporados](https://pkg.go.dev/embed). Organização dos contratos e da interface compilada.
- [Wails — arquitetura](https://wails.io/concepts/architecture/), [Vue — composables](https://vuejs.org/guide/reusability/composables.html) e [estado compartilhado](https://vuejs.org/guide/scaling-up/state-management.html).
- [Python — organização do código em src](https://packaging.python.org/en/latest/discussions/src-layout-vs-flat-layout/). Separação entre pacote importável e arquivos do projeto.
