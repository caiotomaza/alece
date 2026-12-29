Esta nota registra a avaliação tecnológica do projeto. A árvore atual usa [Go](../go.mod), [Vue](../web/package.json) e [Python](../tools/importador/pyproject.toml). As comparações com Django dizem respeito à base anterior.

**Alternativa avaliada em 18/12/2026.** Núcleo em **Go e SQLite**, documentos em **Python**, interface em **Vue 3, TypeScript e Vite**, janela com **Wails v3** e servidor Docker com **Go e `net/http`**. A pessoa abre o programa instalado ou entra no endereço do servidor. Telas, cálculos e formato dos dados são os mesmos nos dois casos.

O que importa agora é um programa que a família consiga instalar. A decisão D-005 já apontava Go e SQLite, com navegador até no computador local. Janela própria, integração com o sistema e atualização passaram a fazer parte do produto. Por isso entrou uma camada de desktop.

> [!important] Estado da decisão
> Esta é a arquitetura recomendada para o próximo protótipo. A base recebida usa Django 5.2, PostgreSQL 16 e Docker Compose, conforme `manage.py`, `src/requirements/production.in` e `compose.yaml`. Os instaladores, a imagem oficial e a migração ainda precisam ser construídos e testados.

## Escolha por camada

A comparação abaixo é histórica. A linha AMD64 atual usa o navegador local com servidor Go, sem dependência do Wails. Consulte as [decisões](decisoes.md) e o [guia de compilação](../HANDBOOK.md).

| Camada | Padrão proposto | Motivo |
| --- | --- | --- |
| Núcleo financeiro | Go, linha estável suportada, módulos Go | A mesma implementação atende o programa instalado e o servidor. Compilar por sistema e arquitetura no processo de entrega. |
| Desktop | Wails v3 estável, com janela e WebView do sistema | Integração com menus, arquivos e instaladores sem precisar abrir uma aba no navegador. |
| Servidor | Go `net/http`, API JSON, recursos compilados com `go:embed` | Servir a interface e a API na mesma origem, sem ambiente gráfico no contêiner. |
| Integrações | Contrato OpenAPI para a API web | Autorizar por perfil, operação e objeto. Avaliar Chi se simplificar as rotas do `net/http`. |
| Interface | Vue 3, Composition API, componentes `.vue`, TypeScript estrito e Vite | Uma única árvore de telas para perfis, tabelas, edição e simulação. Entregar HTML, CSS e JavaScript já compilados. |
| Estado e navegação | Vue Router, Pinia para sessão, perfil e competência, `Intl` para apresentação | Manter estado de formulário perto da tela. Invalidar consultas ao trocar de perfil. O serviço determina os valores financeiros. |
| Estilos | CSS com propriedades personalizadas, Grid, Flexbox e consultas de contêiner | Compartilhar a [interface adaptável](design.md#layout-por-largura-disponível) entre Wails e navegador. Reservar bibliotecas extras para necessidades demonstradas. |
| Tipografia e iconografia | Inter Variable em WOFF2 local e Lucide em SVG (proposta) | Uma versão de fonte e um catálogo de ícones para os dois temas. Distribuir licenças. Consultar [componentes Vue](padroes.md#componentes-da-interface). |
| Banco | SQLite no disco local da instalação, `database/sql` e `modernc.org/sqlite` como primeiro driver | Uma base por instalação. O driver não exige CGO, mas a janela e o empacotamento ainda podem exigir ferramentas nativas no ambiente de compilação. |
| Consultas e alterações de esquema | SQL parametrizado, migrações ordenadas e transações explícitas | Conferir os valores e o plano das consultas. Avaliar `sqlc` quando os contratos estabilizarem. |
| Documentos | [Python sob demanda](stacks.md#importação-e-documentos) com leitores por formato e instituição | Reaproveitar os leitores atuais, corrigir valores ambíguos e entregar uma prévia ao núcleo Go. |
| Testes | `go test`, `pytest` para os leitores, testes de integração em SQLite, Vitest, Vue Test Utils e Playwright | Verificar o mesmo caso de uso pelos dois caminhos. Testar a janela e os pacotes reais em cada sistema. |
| Entrega | GitHub Actions, GitHub Releases, GHCR e Docker Compose | Gerar os pacotes e a imagem a partir do mesmo commit. Distribuir somente o que passou na matriz de testes. |

Go e Wails v3 ficam em versões estáveis e compatíveis entre si. As versões exatas vão para `go.mod`, `go.sum`, o arquivo de dependências do frontend e o ambiente de compilação. Quem usa o ALECE não instala Go, Node.js, Python nem PostgreSQL. O pacote já traz o leitor Python e as dependências dele.

## O que a pessoa baixa

A [instalação atual](instalacao.md) prevê EXE, AppImage e Compose para NAS. O ZIP da árvore traz o código-fonte.

### Proposta anterior de entrega

Os parágrafos a seguir registram o estudo original e não definem suporte. A proposta era manter o código estável na branch `main`. O botão **Code → Download ZIP** do GitHub baixa uma cópia dessa branch. A página de releases também oferece o código empacotado pelo próprio GitHub. Nenhum dos dois gera instalador.

A página inicial do repositório destaca **Baixar para Windows**, **Baixar para Linux**, **Baixar para macOS** e **Instalar no servidor**. Cada botão aponta para o pacote de uma release publicada a partir de uma tag da `main`.

| Destino | Arquivo proposto na release | O que acontece após o download |
| --- | --- | --- |
| Windows x64 | `alece-windows-x64.zip` | Extrair e dar dois cliques em `instalar-windows.exe`. O assistente NSIS instala o programa, registra o desinstalador e oferece um atalho. |
| Ubuntu e Debian compatíveis | `alece-linux-amd64-deb.zip` | Abrir `instalar-linux.deb` no instalador gráfico da distribuição e confirmar. |
| Fedora e derivados compatíveis | `alece-linux-amd64-rpm.zip` | Abrir `instalar-linux.rpm` com o gerenciador de pacotes e confirmar. |
| macOS | `alece-macos-universal.dmg` | Abrir a imagem, copiar ALECE para Aplicativos e iniciar pelo sistema. O pacote universal exige validar Intel e Apple Silicon. |
| ZimaOS | `alece-zimaos.yml` | Importar a configuração do aplicativo personalizado, conferir o destino dos dados e abrir o endereço da instalação. |
| Outros servidores Linux | `compose.yml` | Iniciar a imagem oficial com volume persistente e acesso pela rede configurada. |

Os nomes da tabela pertencem à proposta anterior. Dá para simplificar e publicar o executável ou o pacote direto, sem a etapa de extrair. O nome do artefato pode ficar fixo por plataforma: a tag, o manifesto e a tela Sobre é que identificam a versão.

### Se a pessoa baixar o ZIP da main

Para o instalador abrir direto do ZIP da `main`, o arquivo de entrada precisa estar no repositório. A proposta é um **instalador pequeno e assinado** para Windows, `instalar-windows.exe`. Ao abrir, ele mostra a versão estável compatível, o tamanho e a origem do pacote. Depois da confirmação, baixa o instalador completo da release, confere a assinatura e só então abre o assistente. Se falhar, deixa a instalação atual como está e oferece o link oficial.

No Linux, o caminho previsível é abrir o DEB ou o RPM da release. Para ter o mesmo clique inicial na `main`, avaliar um pacote pequeno por distribuição, que abra um assistente e busque o pacote completo. Não depender de um `.sh` executável depois da extração. Permissão e gerenciador de arquivos mudam o resultado.

`instalar.html` fica na raiz como alternativa, em qualquer sistema, com links oficiais para os pacotes completos. É um passo a mais. O instalador pequeno e a página de links precisam de internet. O ZIP da release evita baixar o programa uma segunda vez.

**Custo dessa escolha.** Instalador dentro da branch pede revisão do binário, publicação do código correspondente e teste da verificação de cada pacote. Na primeira entrega, os pacotes completos das releases vêm primeiro. O atalho da `main` só entra no anúncio depois de testado à parte.

### Dependências que afetam o primeiro uso

- **Windows.** Verificar o WebView2 antes de abrir a janela. O instalador padrão do Wails pode baixar o componente se ele estiver ausente. Para prometer instalação sem internet, disponibilizar e testar um pacote que inclua o instalador offline apropriado. Assinar o executável e o instalador.
- **Linux.** A linha atual do Wails v3 usa GTK4 e WebKitGTK 6.0 por padrão. Há um caminho de compatibilidade com GTK3 e WebKit2GTK 4.1. A existência dele não garante suporte a toda distribuição. Declarar dependências no DEB e no RPM. O duplo clique depende da associação do gerenciador gráfico. Oferecer instrução curta de terminal quando necessário. Um AppImage opcional facilita o uso portátil, mas não equivale à instalação registrada.
- **macOS.** Usar WebKit do sistema. Assinar e notarizar a aplicação para distribuição direta. Testar a abertura em outro Mac sem ferramentas de desenvolvimento. Se a equipe preferir um assistente, avaliar um `.pkg` assinado.
- **Docker.** Publicar inicialmente a arquitetura efetivamente testada. Adicionar `linux/arm64` quando o mesmo conjunto de testes passar nesse destino. O servidor não precisa de Wails, WebView, X11 ou Wayland.

**Instalar sem internet e usar sem internet são critérios diferentes.** Depois de instalado, o fluxo local abre sem rede. No modo servidor, o navegador precisa alcançar o servidor da família. Internet não é obrigatória para registrar uma movimentação.

## Como reaproveitar o código

| Componente | Aplicativo instalado | Servidor doméstico |
| --- | --- | --- |
| Tela de pagamento | Componente Vue | O mesmo componente Vue |
| Comunicação | Adaptador TypeScript chama métodos Go pelo Wails | Adaptador TypeScript envia uma requisição HTTP autenticada |
| Regras, autorização e transação | Pacotes Go da aplicação | Os mesmos pacotes Go |
| Armazenamento | SQLite da instalação local | SQLite no volume local do servidor |
| Arquivos | Arrastar ou selecionar. Leitura no computador. | Arrastar ou selecionar. Envio autorizado e leitura no servidor. |
| Atualização | Instalador do sistema | Recriação do contêiner preservando o volume |

**Quem é dono dos dados?** A instalação local é dona da própria base. O servidor é dono da base da família. Para várias pessoas verem os mesmos lançamentos, todas entram no mesmo servidor. Instalar o ALECE em dois computadores não junta os dados. Passar de uma instalação para outra exige uma cópia restaurável, já conferida. Sincronização nos dois sentidos, e trabalho offline em cima de uma base remota, ficam fora do primeiro ciclo.

### Por que separar o servidor do Wails

O Wails v3 também compila um servidor. Serve para um protótipo. O cuidado é outro: a documentação descreve o envio dos eventos globais do backend para todos os navegadores conectados. Um aviso com o valor de uma despesa pode mostrar dado de um perfil a outro, se sair sem isolamento.

Na edição familiar, a proposta é `net/http` com rotas, autorização e resposta por sessão. Assim o que é do sistema operacional fica fora da rede, e a API de integração futura fica mais fácil de testar. O custo é manter dois adaptadores finos e conferir se o resultado bate. O contrato da interface não deixa o código da tela precisar saber onde está rodando.

## Comparação técnica

| Caminho | Onde ganha | Onde custa mais para o ALECE |
| --- | --- | --- |
| **Go, Wails v3, Vue, SQLite e leitor Python** | Mesmas regras e telas, empacotamento de desktop e servidor Go independente. Preserva a direção anterior de Go e SQLite. | Migração do domínio, diferenças entre WebViews e empacotamento do leitor em cada plataforma. |
| **Django atual e PostgreSQL** | Menor trabalho imediato para evoluir a edição web. Já há código de autenticação, cálculos e importação. | Distribuir o banco, o processo Django e uma janela local em três sistemas exige trabalho adicional de instalação e atualização. |
| **Django, SQLite e Python empacotado** | Caminho mais curto para testar o legado localmente. PyInstaller permite incluir o interpretador. | Exige rever transações, dependências nativas, janela, ciclo de vida do serviço e pacotes por plataforma. É a alternativa a testar se o custo da reescrita crescer. |
| **Rust, Tauri 2, Svelte ou Vue, Axum e SQLite** | Boa opção para janela própria e integração nativa. O mesmo domínio Rust pode atender à web. | Exige a mesma migração financeira, mais a adoção de Rust, seus adaptadores e ferramentas. Não há medição do ALECE que demonstre ganho suficiente para trocar a direção já escolhida. |
| **TypeScript e Electron** | Chromium uniforme nos três sistemas e ampla oferta de bibliotecas. | Distribui o navegador junto com o aplicativo. O tamanho e o consumo do conjunto precisam justificar esse custo em máquinas modestas. |
| **.NET, ASP.NET Core e Avalonia** | Bom compartilhamento de regras em C# e publicação autossuficiente por plataforma. | Uma interface Avalonia nativa e outra web aumentam o custo de manter as mesmas telas. Usar a variante web exigiria medir inicialização e peso no navegador. |
| **Go com navegador local ou PWA** | Menos componentes de desktop e ótima reutilização da web. | O fluxo de instalação, atalhos e integração com o sistema fica mais dependente do navegador. Pode servir como alternativa de compatibilidade. |

A alternativa estudada em 17/12 junta [SvelteKit com saída estática](https://v2.tauri.app/start/frontend/sveltekit/), Tauri 2, Rust e [SQLx](https://docs.rs/sqlx/latest/sqlx/). No servidor, o Axum pode expor o mesmo domínio com um contrato [OpenAPI](https://www.openapis.org/what-is-openapi). Antes de adotar, testar as [permissões](https://v2.tauri.app/security/permissions/), o armazenamento de segredos com [Stronghold](https://v2.tauri.app/plugin/stronghold/) e as [atualizações assinadas](https://v2.tauri.app/plugin/updater/). FastAPI daria uma API Python nova, mas repetiria trabalho que o Django já faz, sem resolver a instalação local.

**Vue, React ou Svelte?** Os três dariam conta do produto. Vue 3 é a escolha inicial: componentes, formulário reativo, TypeScript e teste num modelo que cabe nas tabelas do ALECE. Svelte com Vite também serviria, principalmente se a equipe preferir o modelo de componente dele. React pesa se já houver componente ou experiência para reaproveitar. Nada indica que a diferença de renderização entre eles seja o gargalo. O aplicativo autenticado não pede página renderizada no servidor.

Já existir uma base Python muda a ordem. Se a pressa for só a web, seguir no Django se defende. Para entregar os três desktops e o servidor como o mesmo produto, o caminho é provar Go e Wails num fluxo financeiro completo antes de migrar o resto.

### Go ou Rust para o núcleo

Importar documento muda a divisão do trabalho. A escolha do leitor de PDF pode ser separada da linguagem que calcula saldo. A recomendação é começar com **Go nas operações financeiras e Python nos documentos**. A parte em Python aproveita código que já existe e pode servir tanto a Go quanto a Rust.

| Critério | Go | Rust |
| --- | --- | --- |
| Aplicativo e servidor | Wails v3 e `net/http` | Tauri 2 e Axum sobre Tokio |
| Cálculos | Centavos inteiros, limites explícitos, testes de arredondamento e rateio | Mesma representação, tipos específicos e operações verificadas para detectar estouro |
| Uso de memória | O coletor de lixo exige medir alocações, pausas e pico de memória | O modelo de propriedade dispensa um coletor de lixo geral. O custo da janela e do leitor de documentos permanece |
| Leitura sem Python | `encoding/csv`, Excelize e bibliotecas de PDF | `csv`, Calamine e bibliotecas de PDF |
| Trabalho de migração | Portar as regras de Django para Go e testar a interface Wails | Portar as mesmas regras para Rust, integrar Tauri e testar o serviço Axum |

Go é a primeira opção porque a casa tem poucos usuários ao mesmo tempo, o servidor cabe na biblioteca padrão e a arquitetura prevista já usa Go. Ainda não há uma base Go pronta que feche a escolha. A comparação com Rust continua aberta. Se a equipe tiver mais prática em Rust, ou se uma medição apontar o núcleo como gargalo, comparar o mesmo pagamento, a consulta mensal e a importação nos dois protótipos, com interface, leitor, arquivos e máquina iguais.

### O servidor web pode mudar

Na edição desktop, a janela chama o núcleo pelos métodos do Wails. No servidor, o navegador chama a API. A rota autentica o pedido e entrega o trabalho ao mesmo caso de uso.

| Necessidade | Escolha inicial | Quando mudar |
| --- | --- | --- |
| Servir a interface e a API no Docker | `net/http` com `ServeMux` no próprio programa Go | Adotar Chi se grupos de rotas e verificações comuns ficarem difíceis de manter. Chi continua usando `net/http`. |
| Colocar o serviço atrás de um domínio com HTTPS | Usar o proxy reverso do servidor quando disponível | Um proxy pode cuidar dos certificados e do encaminhamento sem mudar o núcleo ou a API. |
| Usar Rust em todo o núcleo | Axum com Tokio e Tauri no desktop | Testar o conjunto antes de migrar. Usar Axum apenas para encaminhar chamadas a Go criaria outra integração sem benefício demonstrado. |

O leitor Python roda sob demanda. Abrir uma segunda API com FastAPI significaria outro serviço, outra autenticação, outra atualização e outro tratamento de falha. Só voltar a essa divisão se o trabalho pedir fila e capacidade independente do servidor da casa.

### Tempo até a primeira ação

Abrir a Visão geral com os totais do perfil e do período escolhidos. O detalhe carrega quando a lista abre, com paginação e ordenação estável. Relatório e gráfico entram sob demanda. Ao trocar de perfil, cancelar a consulta anterior ou jogar a resposta fora, para um resultado atrasado não aparecer na tela errada.

## Escolha do banco

Para a carga de uma casa, começar com uma instância do programa por pasta de dados. O SQLite fica no disco do computador ou no armazenamento local do servidor. No NAS, a família entra pelo navegador. Não abrir o arquivo ativo em vários computadores por SMB, NFS ou pasta sincronizada.

SQLite deixa várias leituras ao mesmo tempo e põe as escritas em fila. Preparar arquivo fora da transação, confirmar em blocos curtos e tratar a espera sem repetir o efeito. Avaliar WAL com medição e com cópia de segurança consistente. Não ligar WAL como atalho genérico de desempenho.

**Quando rever PostgreSQL.** Medir espera de escrita, conflito e latência quando uma importação e um pagamento acontecem juntos. Se a fila continuar depois de encurtar transação e rever índice, ou se realmente houver mais de uma instância escrevendo, comparar PostgreSQL no servidor. Manter os dois bancos desde o início dobraria parte dos testes e das migrações.

Na escolha do driver, conferir licença, tamanho do pacote, compilação e se a chave estrangeira liga em cada conexão. Proteção do arquivo, backup e restauração seguem [Persistência e recuperação](padroes.md#persistência-e-recuperação). SQLite, sozinho, não cifra a base.

## O que foi medido

Em 18/12/2026 rodei um ensaio local, isolado, com SQLite 3.53.4 chamado por Python 3.15.3. A pergunta era quanto custa a consulta de totais mensais por categoria. Nenhum dado pessoal entrou.

| Consulta | Mediana | Percentil 95 | Arquivo do banco |
| --- | ---: | ---: | ---: |
| Sem o índice composto | 3,664 ms | 3,916 ms | 1.728.512 bytes |
| Com índice em perfil, mês e categoria | 0,311 ms | 0,348 ms | 3.067.904 bytes |

A mediana caiu cerca de **91,5%**. O arquivo cresceu **1.339.392 bytes**. O plano deixou de varrer a tabela e passou a ir pelo índice. Totais e contagens bateram nas duas execuções. Uma cópia feita pela API de backup passou na verificação de integridade e devolveu as mesmas respostas.

### Como repetir

Gerar 100.000 linhas em uma tabela local com identificador inteiro e quatro colunas inteiras obrigatórias. Usar `random.Random(42)` em Python e sortear, nesta ordem, perfil de 1 a 4, mês de 1 a 60, categoria de 1 a 7 e valor de 1 a 100.000 centavos. Os meses são ordinais sintéticos. Depois, sortear 110 pares de perfil e mês com o mesmo gerador e reutilizar a sequência nos dois cenários.

```sql
SELECT categoria, SUM(centavos), COUNT(*)
FROM movimento
WHERE perfil = ? AND mes = ?
GROUP BY categoria
ORDER BY categoria;
```

Executar primeiro sem índice adicional e depois de criar `CREATE INDEX m1 ON movimento(perfil, mes, categoria)`. Medir até a leitura das linhas de resultado, ignorar as dez primeiras consultas de cada rodada e calcular mediana e percentil 95 das cem restantes. Comparar os planos com `EXPLAIN QUERY PLAN`.

**Limite da medição.** É uma consulta sintética, numa máquina, com cache quente, uma conexão e ordem fixa. Não mede instalação, importação, escrita concorrente, memória, renderização nem o driver Go. O ganho justifica testar o índice com dados parecidos com os reais. Não serve para eleger a linguagem mais rápida.

### Ensaio com um milhão de movimentos

Num segundo teste local, criei um SQLite 3.53.4 em modo WAL com 1.000.000 de movimentos fictícios, quatro perfis, 120 meses e 13 categorias. Cada registro tinha identificador, perfil, mês, categoria, valor inteiro e descrição curta. O índice cobria perfil, mês e categoria. O arquivo principal ficou com 47.509.504 bytes depois do checkpoint, sem documento anexo.

A soma e a contagem por categoria, de um perfil num mês, levaram **9,36 ms de mediana e 10,61 ms no percentil 95**. Cada seleção tinha 2.083 ou 2.084 linhas. Fiz 110 consultas, descartei as dez primeiras e medi até receber todas as linhas. Os dois ensaios não têm a mesma distribuição nem o mesmo esquema. O tempo de um não diz, sozinho, como a mesma consulta cresce com o volume.

Com uma conexão segurando uma gravação aberta, a segunda ainda leu os dados anteriores. Ao tentar escrever sem tempo de espera, recebeu `SQLITE_BUSY`. Depois que a primeira confirmou, a segunda gravou. O teste terminou com 1.000.002 registros e `quick_check` sem erro.

**O que isso muda no ALECE.** Ler o PDF, classificar e esperar a pessoa ficam fora da transação de escrita. Na confirmação, revalidar permissão e vínculo, gravar o lote e fechar a transação. Medir a espera com importação real e pagamento concorrente antes de trocar de banco. Este teste não simula o custo de todos os índices, anexos, relacionamentos e telas.

## Importação e documentos

**Python continua como leitor local na primeira entrega.** O código em `src/controller/apps/finance/services/importers.py` já separa CSV, OFX 1, OFX 2 e PDF em classes. A integração com o Django aparece, por exemplo, em `ValidationError`. Extrair os leitores e os testes para um pacote independente, corrigir a leitura dos valores e conservar a origem de cada campo. Conciliação, permissão e gravação ficam no núcleo Go.

| Entrada | Leitor proposto | O que precisa ser demonstrado |
| --- | --- | --- |
| CSV e TSV | `csv` e `decimal.Decimal` em Python, com validação da convenção decimal antes da conversão | Separador, aspas, acentuação, sinal, cabeçalho e colunas separadas de crédito e débito. Validar TSV antes de incluí-lo no seletor. |
| OFX 1 e 2 | Adaptar os leitores Python existentes de SGML e XML | Conferir datas, moeda, identificadores bancários e extratos sobrepostos. Homologar QFX por instituição. |
| XLSX | `openpyxl` em modo de leitura por linhas | Escolher aba e cabeçalho, conferir datas e células calculadas. Não executar fórmulas nem macros. Avaliar XLS e ODS separadamente. |
| PDF com texto | `pdfplumber` para texto, posições e tabelas. O código recebido usa também `fitz` para verificar senha e número de páginas. | Diferenciar compras, estornos, parcelas, saldos anteriores, encargos e totais. Testar faturas com páginas em layouts distintos. |
| PDF digitalizado e imagem | Avaliar OCR local com Tesseract depois de validar os layouts textuais | Conferir os números contra os totais do documento. Se o leitor não puder distinguir dois valores, pedir revisão. |

Não há motivo medido para pandas, nem para um modelo de IA, nos primeiros formatos. Num CSV de layout conhecido, regra por coluna é mais fácil de repetir e de auditar. No PDF, o difícil é saber o que cada linha significa, mesmo quando o texto saiu certo. Um leitor de PDF não sabe, sozinho, o que aquele banco chama de pagamento ou de estorno.

**O custo de levar Python.** O instalador inclui o interpretador e as dependências do leitor. Avaliar PyInstaller em modo pasta no desktop e um Python enxuto na imagem Docker. Medir o que isso acrescenta no download, no disco, na abertura do primeiro documento e no pico de memória. Não subir o interpretador ao abrir o painel. Conferir licença e dependência nativa antes de distribuir.

Se esse peso inviabilizar o pacote, testar os leitores de [CSV em Go](https://pkg.go.dev/encoding/csv), [OFX](https://pkg.go.dev/github.com/aclindsa/ofxgo) e [Excelize](https://xuri.me/excelize/en/sheet.html) contra os mesmos arquivos. Portar só o formato que ganhar com a troca. Enquanto o PDF padrão exigir Python, passar só o CSV para Go não tira o peso do interpretador.

### O que o leitor atual fez no teste

Rodei a classe `CSVParser` isolada, com sete arquivos fictícios, em UTF-8, separados por ponto e vírgula, colunas Data, Descrição e Valor. Troquei só a classe base de exceção do Django por `ValueError`, para rodar o trecho sem instalar Django. O teste para na saída do leitor. Não houve gravação de dinheiro, nem a aplicação completa, nem PDF.

| Entrada | Saída observada | Resultado exigido |
| --- | --- | --- |
| `-1.234,56` | Débito de R$ 1.234,56 | Preservar esse caso. |
| `-12,5` | Débito de R$ 125,00 | Em layout com vírgula decimal, reconhecer R$ 12,50 de débito. Se a convenção for incerta, suspender a linha. |
| `N/D` | Valor zero com aviso | Marcar valor ausente ou inválido. Nunca inferir R$ 0,00. |
| Marcador UTF-8 BOM antes de Data | Data ausente e linha descartada | Ler o primeiro cabeçalho sem o marcador. |
| Crédito e débito de R$ 120,00 na mesma data, com a mesma descrição | As duas linhas geraram a mesma referência sintética | Manter os dois sentidos. O efeito líquido é zero. |
| `(120,00)` | Crédito de R$ 120,00 | Se o banco usar parênteses para débito, respeitar essa regra. Sem layout conhecido, pedir revisão. |
| Duas viagens idênticas de R$ 5,00 sem identificador | As duas linhas geraram a mesma referência sintética | Preservar ambas no lote. Uma segunda importação do mesmo arquivo não pode criar outras duas. |

Em `parse_decimal_safe`, uma vírgula seguida de um único dígito é removida. O identificador de reserva em `_parse_row` usa o valor absoluto, a data, a descrição e um complemento. Não inclui o sentido e não separa ocorrências iguais. A colisão aconteceu no leitor. Ainda é preciso testar a conciliação inteira para saber se o passo seguinte perderia movimento.

O fluxo está especificado em [Contrato do lote](requisitos.md#contrato-do-lote), [Comunicação com o leitor](padroes.md#comunicação-com-o-leitor-python) e [Tela de importação](design.md#importar-extrato-ou-fatura).

## Ensaio para decidir a migração

A primeira entrega de engenharia mostra **uma conta, um pagamento, um extrato e uma recuperação** nos dois modos. Essa sequência passa pela interface, pelas regras, pela gravação, pelo arquivo e pela repetição segura.

| Dimensão | Como medir | Condição para avançar |
| --- | --- | --- |
| Instalação | Máquinas limpas, usuário comum, sem compiladores. Contar etapas, pedidos de privilégio, downloads extras e reinicializações. | Abrir pelo atalho ou menu do sistema após a instalação. O servidor deve iniciar sem interface gráfica. |
| Inicialização | Medir do clique até a primeira ação utilizável. Separar abertura a frio de reabertura. No servidor, medir prontidão e carregamento no navegador separadamente. | Identificar se a espera vem da janela, do banco, da rede ou da leitura inicial. |
| Memória e CPU | Medir em repouso, na Visão geral e durante a importação. Somar o Go, os processos do WebView no desktop e o leitor Python durante a importação. Medir também cada processo separadamente. | A máquina continua responsiva. Comparar os mesmos dados e tarefas no legado e no protótipo. |
| Uso doméstico | Testar histórico pequeno e de 100 mil movimentos. Abrir a visão mensal, trocar perfil e conciliar um extrato enquanto outra pessoa paga uma despesa. | Medir mediana e p95. Não aceitar efeito duplicado, vazamento de perfil ou bloqueio persistente. |
| Integridade | Comparar saldos por perfil, competência, partidas, vínculos, históricos e estornos em centavos. | Nenhuma divergência financeira inexplicada. |
| Recuperação | Restaurar em destino vazio, validar o resultado e ensaiar retorno à versão anterior. | A origem permanece utilizável e a cópia restaurada abre com as permissões corretas. |

As metas antigas, 64 MB em repouso, 128 MB em uso normal, prontidão em 3 s e imagem de até 100 MB, continuam como hipótese. Medir à parte o processo da aplicação, a janela completa e a imagem Docker descompactada. Não usar a memória isolada do processo Go para anunciar o custo do aplicativo inteiro.

### Ordem de entrega

1. **Registrar exemplos do sistema atual.** Extrair casos sintéticos de `tests/finance/test_calculations.py` e `tests/imports/`. Identificar o que manter, corrigir ou converter. Registrar explicitamente as duas políticas de reserva descritas em [Conceitos](conceitos.md#meta-e-cobertura).
2. **Provar uma entrega completa.** Produzir um instalador Windows e uma imagem de teste para o ZimaOS com o mesmo pagamento e o mesmo banco sintético. Construir também um pacote mínimo para Fedora, Debian ou Ubuntu e macOS antes de comprometer a reescrita com uma tecnologia de janela.
3. **Comparar o custo real.** Medir a versão de referência e o protótipo nas mesmas condições. Se o maior obstáculo for o instalador ou o leitor de PDF, corrigir esse ponto antes de ampliar o domínio.
4. **Migrar por funcionalidade.** Perfis, contas, pagamentos, planejamento, importações e relatórios. Comparar em cópias isoladas. Não manter dois sistemas gravando na base real durante a transição.
5. **Publicar por destino.** Só anunciar compatibilidade onde instalação, atualização, desinstalação e restauração tiverem evidências. Manter o código anterior e uma cópia recuperável até a aceitação da migração.

## Referências técnicas

Pesquisa consultada em 18/12/2026. Os links descrevem o que cada ferramenta faz. A combinação proposta e os critérios de entrega são decisão de engenharia do ALECE.

- **Desktop.** [Arquitetura do Wails](https://wails.io/concepts/architecture/), [plataformas e requisitos](https://wails.io/faq/), [modo servidor e eventos](https://wails.io/guides/server-build/) e [segurança](https://wails.io/guides/security/).
- **Instaladores.** [Windows](https://wails.io/guides/build/windows/), [Linux](https://wails.io/guides/build/linux/), [macOS](https://wails.io/guides/build/macos/), [assinatura](https://wails.io/guides/build/signing/), [distribuição do WebView2](https://learn.microsoft.com/en-us/microsoft-edge/webview2/concepts/distribution) e [notarização da Apple](https://developer.apple.com/documentation/security/notarizing-macos-software-before-distribution).
- **Web.** [Introdução ao Vue](https://vuejs.org/guide/introduction.html), [Vue com TypeScript](https://vuejs.org/guide/typescript/overview), [desempenho no Vue](https://vuejs.org/guide/best-practices/performance), [Vite](https://vite.dev/guide/build), [Pinia](https://pinia.vuejs.org/introduction.html) e [recursos incorporados em Go](https://pkg.go.dev/embed).
- **Banco.** [Acesso a bancos em Go](https://go.dev/doc/database/), [driver Go](https://pkg.go.dev/modernc.org/sqlite), [isolamento](https://www.sqlite.org/isolation.html), [cenários de uso](https://www.sqlite.org/whentouse.html), [plano de consulta](https://www.sqlite.org/eqp.html) e [backup do SQLite](https://www.sqlite.org/backup.html).
- **Distribuição.** [Arquivos de código-fonte no GitHub](https://docs.github.com/en/repositories/working-with-files/using-files/downloading-source-code-archives), [releases](https://docs.github.com/en/repositories/releasing-projects-on-github/about-releases), [links de download](https://docs.github.com/en/repositories/releasing-projects-on-github/linking-to-releases), [Docker Compose](https://docs.docker.com/compose/), [Docker multiplataforma](https://docs.docker.com/build/building/multi-platform/) e [Compose no ZimaOS](https://www.zimaspace.com/docs/developer/app-store-compose-x-casaos).
- **Alternativas.** [PyInstaller](https://pyinstaller.org/en/stable/operating-mode.html), [Django e bancos de dados](https://docs.djangoproject.com/en/5.2/ref/databases/), [Tauri 2](https://v2.tauri.app/distribute/), [Axum](https://docs.rs/axum/latest/axum/), [Electron](https://www.electronjs.org/docs/latest/tutorial/process-model) e [Avalonia](https://docs.avaloniaui.net/docs/supported-platforms).
- **Arquivos e testes.** [CSV em Go](https://pkg.go.dev/encoding/csv), [OFX em Go](https://pkg.go.dev/github.com/aclindsa/ofxgo), [Excelize](https://xuri.me/excelize/en/sheet.html), [Wails e testes de ponta a ponta](https://wails.io/guides/e2e-testing/), [Vitest](https://vitest.dev/guide/) e [Playwright](https://playwright.dev/docs/browsers).
- **Importador Python.** [CSV](https://docs.python.org/3/library/csv.html), [Decimal](https://docs.python.org/3/library/decimal.html), [codificações](https://docs.python.org/3/library/codecs.html), [openpyxl](https://openpyxl.readthedocs.io/en/stable/optimized.html), [pdfplumber](https://github.com/jsvine/pdfplumber) e [Tesseract](https://tesseract-ocr.github.io/tessdoc/).
- **Execução e arquivos.** [Processos em Go](https://pkg.go.dev/os/exec), [binários auxiliares no Tauri](https://v2.tauri.app/develop/sidecar/) e [tratamento de arquivos recebidos](https://cheatsheetseries.owasp.org/cheatsheets/File_Upload_Cheat_Sheet.html).
- **Servidor e alternativas de leitura.** [HTTP em Go](https://pkg.go.dev/net/http), [rotas](https://go.dev/blog/routing-enhancements), [Chi](https://github.com/go-chi/chi), [CSV em Rust](https://docs.rs/csv/latest/csv/), [Calamine](https://docs.rs/calamine/latest/calamine/), [PDF em Rust](https://docs.rs/pdf-extract/latest/pdf_extract/) e [PDF em Go](https://pkg.go.dev/github.com/ledongthuc/pdf).
