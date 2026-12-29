# Como contribuir com o ALECE

Uma boa contribuição pode começar com uma conta que não fecha. Se a projeção cai depois de pagar uma despesa que já estava prevista, mostre o saldo, a pendência e o resultado esperado com números fictícios. Esse exemplo pode virar um teste de regressão.

Leia o [código de conduta](CODE_OF_CONDUCT.md) e consulte as [issues abertas](https://github.com/caiotomaza/alece/issues). Para falhas que possam expor dados, siga [SECURITY.md](SECURITY.md).

## Escolha a base correta

O histórico público contém uma implementação Django. Este guia se aplica à árvore com `go.mod`, `cmd/server` e `web/package-lock.json`. Confira esses arquivos antes de executar comandos. Se estiverem ausentes na branch pública, confirme com a manutenção onde está a linha Go. Evite abrir um PR substituindo uma implementação pela outra.

Em um clone Git, examine `git status --short`, `git remote -v` e `git branch -a`. Parta de `develop` quando for a linha de integração da implementação em questão. Caso contrário, use a base confirmada pela manutenção. Trabalhe em uma branch própria, como `fix/projecao-fatura`. Uma pasta extraída de ZIP não contém necessariamente histórico Git.

## Rodar localmente

Use a versão de Go indicada em [go.mod](go.mod), Node 26 com npm e Python 3.12 ou posterior. O leitor tem dependências nativas. A montagem em Windows foi testada com Python 3.15. Não é necessário usar Docker para desenvolver o núcleo.

Na raiz do projeto, instale as dependências do frontend, gere os arquivos incorporados pelo Go e inicie o servidor com uma pasta exclusiva de desenvolvimento.

```sh
npm --prefix web ci
npm --prefix web run build
go run ./cmd/server -addr 127.0.0.1:19763 -data-dir .local/desenvolvimento
```

Abra [o servidor local](http://127.0.0.1:19763). No PowerShell, use `npm.cmd` se a política local impedir a execução de `npm.ps1`. Depois de alterar a interface, refaça o build e reinicie o servidor. O executável Go incorpora `web/dist`. Para empacotar o leitor e testar a importação pelo navegador, siga [operação](docs/operacao.md).

## Verificar a mudança

```sh
python tools/check_docs.py
npm --prefix web test
npm --prefix web run build
go vet ./...
go test ./...
```

Para trabalhar no leitor, instale as dependências em um ambiente virtual. No Linux, use o seguinte fluxo.

```sh
python3 -m venv .venv
.venv/bin/python -m pip install openpyxl==3.1.5 pdfplumber==0.11.11 pymupdf==1.28.2
PYTHONPATH=tools/importador/src .venv/bin/python -m unittest discover -s tools/importador/tests
```

No Windows, use o PowerShell a partir da raiz.

```powershell
python -m venv .venv
.venv/Scripts/python.exe -m pip install openpyxl==3.1.5 pdfplumber==0.11.11 pymupdf==1.28.2 pyinstaller==6.22.3
$env:PYTHONPATH = "$PWD/tools/importador/src"
.venv/Scripts/python.exe -m unittest discover -s tools/importador/tests
```

Para executar o [fluxo no Edge](web/e2e.mjs), gere o pacote com `./tools/package_windows.ps1` e execute `node e2e.mjs` dentro de `web`. A porta 19762 deve estar livre. O teste cria dados sintéticos.

## Escrever e revisar

- Use português brasileiro em documentação, issues, commits e PRs. Preserve nomes de API, tokens de máquina e identificadores existentes.
- Use [Conventional Commits](https://www.conventionalcommits.org/pt-br/v1.0.0/) com um assunto que descreva o efeito. Exemplo válido em uma linha, `fix(faturas): evitar duplicidade ao repetir pagamento`.
- Nas notas de [docs](docs/README.md), mantenha nomes minúsculos sem acentos, links Markdown relativos e imagens locais em `docs/assets`. Confira a renderização no GitHub antes de abrir o PR.
- Para correções, explique a causa e apresente o teste que falhava. Para alterações de comportamento, cite o requisito, descreva impacto em dados e registre a reversão.
- Não inclua extratos reais, segredos, logs brutos, ambientes virtuais, bancos ou pacotes de distribuição no PR.

## Enviar o pull request

Confira `git diff --check` e revise arquivos novos e modificados. Abra o PR na base correta com o [modelo do projeto](.github/PULL_REQUEST_TEMPLATE.md). Descreva o que não conseguiu testar e indique quais cenários foram validados (`windows-desktop`, `linux-appimage`, `docker-nas`). Mudanças observáveis entram em [Unreleased](CHANGELOG.md). Uma correção puramente editorial pode ficar apenas no histórico do PR.

## Arquitetura e reutilização

O código do ALECE é organizado em módulos coesos e reutilizáveis para facilitar a leitura e o reaproveitamento pela comunidade:

- `cmd/server` e `cmd/installer`: pontos de entrada da aplicação e do instalador Windows.
- `internal/app`, `internal/httpapi`, `internal/updater`, `internal/storage/sqlite`: orquestração, API HTTP, check-up de integridade, atualização multi-cenário e persistência SQLite.
- `internal/{accounts,cards,expenses,finance,identity,imports,income,ledger}`: regras de domínio puras, sem acoplamento com HTTP ou banco.
- `web/src`: interface Vue 3 + TypeScript com componentes reutilizáveis (`AppSelect`, `ExpenseTrend`, modais e tabelas padronizadas).
- `tools/importador`: módulo Python isolado para análise de planilhas e extratos.
- `packaging/` reúne os scripts AMD64. `docker/` e `build/` preservam os pontos de entrada do Compose.

Identifique a origem e os termos das contribuições e dependências. O projeto é distribuído sob **GNU GPL versão 3 (`GPL-3.0-only`)**; consulte [LICENSE](LICENSE) e os [avisos de terceiros](docs/creditos.md). Siga o [handbook](HANDBOOK.md) para preparar pacotes.

## Testes no Edge

A partir da raiz, com o leitor já construído em um diretório novo, use o mesmo servidor nos dois roteiros. As portas locais 19762 e 19877 precisam estar livres. O teste visual grava imagens sintéticas em `build/visual`.

```powershell
.venv/Scripts/python.exe tools/build_importer.py build/reader
$env:ALECE_IMPORTER = "$PWD/build/reader/alece-importador/alece-importador.exe"
$env:ALECE_TEST_BINARY = "$PWD/build/alece-review.exe"
go build -o $env:ALECE_TEST_BINARY ./cmd/server
node web/e2e.mjs
Push-Location web
try { node visual.mjs } finally { Pop-Location }
```
