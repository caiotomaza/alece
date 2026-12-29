O nome ALECE homenageia Alice, conforme o [histórico do projeto](sobre.md). A apresentação pública está no [site do ALECE](https://caiotomaza.github.io/projetos/alece/).

## Identidade e documentação

O [símbolo](assets/alece.svg) foi preservado do [favicon do repositório original](https://github.com/caiotomaza/alece/blob/a62590d2b869d88de211a4a92b6b0cc9e7eb3293/src/view/static/finance/favicon.svg). O endereço histórico do favicon não pôde ser confirmado no GitHub. O responsável confirmou os direitos ou autorizações para distribuir o código, o símbolo e as imagens herdadas sob a [GNU GPL versão 3](../LICENSE) (`GPL-3.0-only`). As quatro imagens históricas da [nota de design](design.md) foram incorporadas a partir do acervo histórico do projeto. O [teste visual](../web/visual.mjs) gerou as dez capturas atuais do painel, de Investimentos, de Despesas e dos diálogos com dados fictícios.

## Componentes distribuídos

A fonte [Inter](https://github.com/rsms/inter) e os ícones [Lucide](https://lucide.dev/) têm termos próprios. Consulte os textos de [Inter](assets/inter-license.txt) e [Lucide](assets/lucide-license.txt). A licença do ALECE não altera os termos das dependências.

Antes de publicar binários, confira o conteúdo efetivo de cada pacote, inclusive runtime Python, bibliotecas nativas e licenças transitivas. Os manifestos de [Go](../go.mod), [Node](../web/package-lock.json) e [Python](../tools/importador/pyproject.toml) são o ponto de partida. Esta página não substitui o inventário de distribuição.

## Ferramentas de conferência

Os inventários de desenvolvimento foram gerados com Syft 1.58.0 sobre o diretório montado do Windows e o AppImage extraído. Confira também o lockfile, as dependências Python e os módulos Go. O inventário de arquivos complementa os avisos de terceiros. O actionlint 1.7.12 verificou a sintaxe dos fluxos de integração. Nenhuma dessas ferramentas é necessária para executar o ALECE.

A automação usa [Syft](https://github.com/anchore/syft) sob Apache-2.0 apenas para inventariar candidatos. O download no runner e o tempo de varredura são custos de preparação. O aplicativo continua offline. Confira a origem e o SHA-256 antes de atualizar as versões das ferramentas.
