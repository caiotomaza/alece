O servidor de [cmd/server](../cmd/server/main.go) serve Vue e a API no mesmo processo. A versão local usa SQLite. A janela nativa e os demais adaptadores descritos abaixo pertencem ao desenho de referência. Veja o [percurso de um pagamento](implementacao.md).

Descrição da arquitetura do ALECE, no sentido da ISO/IEC/IEEE 42010: o que o sistema é, em que máquinas ele vive, quem fala com quem e o que já está fora de escopo. A escolha de linguagem e as medições ficam em [tecnologias](stacks.md). O jeito de alterar o código fica em [padrões](padroes.md). O desenho dos registros fica em [banco](banco.md).

O levantamento original tomou como base o projeto em Django 5.2, PostgreSQL 16 e Docker Compose (`manage.py`, `src/requirements/production.in`, `compose.yaml`). O que segue é a arquitetura recomendada em 18/12/2026 para o próximo protótipo.

## Metas que travam o desenho

O ALECE organiza as finanças de uma pessoa ou de uma família. Três perguntas: quanto tenho agora, quanto ainda pago neste mês, quanto posso reservar. O detalhe do domínio está em [conceitos](conceitos.md).

O desenho obedece a isto:

- Um produto, duas portas de entrada. Janela no Windows 11, no Linux e no macOS. Navegador no NAS e no servidor doméstico.
- As mesmas telas, as mesmas regras e o mesmo formato de dados nas duas portas. Com os mesmos dados de partida, os saldos batem (F-I05).
- Poucos acessos ao mesmo tempo. Computador comum, inclusive o mais antigo.
- Sem telemetria, sem nuvem obrigatória e sem conexão com banco (RNF-03).
- A pessoa instala sem Go, Node, Python, PostgreSQL ou compilador.
- Cada instalação tem a própria base. Duas instalações não se somam.

## Contexto

```mermaid
flowchart LR
  pessoa[Pessoa da família]
  win[Windows 11 x64]
  linux[Linux x64]
  mac[macOS]
  nas[NAS x86_64]
  pessoa --> win
  pessoa --> linux
  pessoa --> mac
  pessoa --> nas
  win --> nucleo[Núcleo Go e SQLite]
  linux --> nucleo
  mac --> nucleo
  nas --> nucleo
```

No desenho proposto, Windows, Linux e macOS abririam uma janela Wails. Hoje o executável abre o navegador local. O NAS serve a mesma interface Vue num processo Go com `net/http`. O arquivo SQLite fica no disco daquela instalação. No NAS, o navegador não abre o arquivo pela rede.

Fora do sistema: o banco da pessoa, o Gmail (opcional, só aviso), o GitHub (só na hora de baixar) e qualquer serviço de telemetria. Nenhum desses entra no fluxo de lançar uma despesa.

## Blocos

```mermaid
flowchart TB
  vue[Telas Vue]
  wails[Adaptador Wails]
  http[Adaptador HTTP]
  casos[Casos de uso Go]
  sqlite[(SQLite)]
  py[Leitor Python]
  vue --> wails
  vue --> http
  wails --> casos
  http --> casos
  casos --> sqlite
  casos --> py
```

A tela chama uma operação, por exemplo `finance.settleExpense`. No computador, o adaptador usa o método do Wails. No servidor, o outro usa HTTP. A função por trás é a mesma. O leitor Python só entra para ler documento. Ele não grava saldo e não é uma segunda API.

Um módulo Go na raiz. O Vue mora em `web/`. O leitor mora em `tools/importador/`. Pasta nasce quando a primeira função precisar dela. Sem diretório vazio e sem um pacote `utils`. A responsabilidade de cada caminho está em [Organização do repositório](padroes.md#organização-do-repositório). O mapa é este:

```text
alece/
  cmd/desktop/main.go       janela. Pode usar Wails
  cmd/server/main.go        HTTP do contêiner. Sem biblioteca gráfica
  internal/app/             liga os dois executáveis
  internal/identity/        login e permissão
  internal/accounts/        conta, carteira, cartão, fatura
  internal/expenses/        recorrência, ocorrência, quitação
  internal/ledger/          partida, equilíbrio, estorno
  internal/imports/         prévia, vínculo, confirmação do lote
  internal/desktop/         pedido da janela para o caso de uso
  internal/httpapi/         pedido HTTP para o mesmo caso de uso
  internal/storage/sqlite/  SQL, transação, migrations/
  web/                      um só conjunto de telas
  tools/importador/         Python, sob demanda
  tests/fixtures/           exemplos sintéticos
```

`cmd/server` não pode depender de Wails. A conferência é `go list -deps` em `./cmd/server`. Pacote financeiro não importa Wails, rota, driver SQLite nem o executável Python.

Quando a fatia existir, entram `internal/planning/`, `internal/investments/` e `internal/reports/`. Relatório só lê o que a pessoa pode ver.

Não há pasta `windows/`, `linux/`, `macos/` ou `nas/` com regra financeira copiada. O ambiente muda a porta de entrada, não o domínio.

## Execução

### Quitar R$ 120 em duas origens

Caso F-M13: R$ 70 da conta corrente e R$ 50 da carteira, na conta de internet. O passo a passo escrito está em [Ordem de execução](padroes.md#ordem-de-execução).

```mermaid
sequenceDiagram
  actor Pessoa
  participant Tela
  participant Adaptador
  participant Quitacao
  participant Livro
  participant SQLite
  Pessoa->>Tela: Confirma R$ 70 e R$ 50
  Tela->>Adaptador: ocorrência, perfil, data, origens, chave
  Adaptador->>Quitacao: identidade da sessão
  Quitacao->>SQLite: abre a transação e relê saldos
  Quitacao->>Livro: partidas que fecham em R$ 120
  alt Carteira sem R$ 50
    Quitacao->>SQLite: desfaz as duas origens
    Quitacao-->>Tela: nada foi debitado
  else Cabe nas duas origens
    Quitacao->>SQLite: confirma o grupo inteiro
    Quitacao-->>Tela: saldo, pendência e projeção
  end
```

A mesma confirmação, reenviada, devolve o resultado anterior. O extrato que chegar depois procura a parcela de R$ 70, não o total da categoria.

### Importar extrato ou fatura

```mermaid
sequenceDiagram
  actor Pessoa
  participant Tela
  participant Nucleo
  participant Leitor
  Pessoa->>Tela: Arrasta ou seleciona o arquivo
  Tela->>Nucleo: bytes, perfil, destino
  Nucleo->>Nucleo: tamanho, formato, hash, id do lote
  Nucleo->>Leitor: executável conhecido, sem shell
  Leitor-->>Nucleo: uma linha JSON por movimento
  Nucleo->>Nucleo: centavos, vínculo um a um, prévia
  Pessoa->>Tela: Confirma o que aceitou
  Nucleo->>Nucleo: revalida permissão e grava numa transação
```

Prévia, cancelamento e falha de leitura não debitam conta. CSV e PDF do mesmo documento são duas evidências, não dois gastos.

Uma linha que o leitor devolve, quando o identificador bancário falta:

```json
{"versao":1,"tipo":"movimento","origem":{"linha":2},"data":"2026-12-18","descricao":"Mercado","valor_original":"-12,5","valor":"12.50","moeda":"BRL","sentido":"debito","id_banco":null}
```

Go converte o valor para centavos sem ponto flutuante. O processo auxiliar não recebe credencial de banco, token de sessão nem acesso à API.

### Estado de uma ocorrência

```mermaid
stateDiagram-v2
  [*] --> Pendente
  Pendente --> Parcial: pagamento identificado, soma incompleta
  Pendente --> Pago: soma exata das origens
  Parcial --> Pago: restante quitado
  Pago --> Pendente: estorno integral
  Parcial --> Pendente: estorno do que já entrou
```

Desmarcar uma linha paga pede confirmação e cria um evento inverso. O pagamento original fica. Compra no cartão não passa por esses estados da conta: ela cria a obrigação. Quem reduz o caixa é o pagamento da fatura, e o consumo não dobra.

## Implantação

A pessoa baixa um ZIP. Na raiz está o arquivo que o sistema dela abre. Dois cliques começam a instalação. Os nomes dos artefatos e a diferença entre o ZIP da `main` e o da release estão em [O que a pessoa baixa](stacks.md#o-que-a-pessoa-baixa).

| | Windows 11 x64 | Linux x64 | macOS | NAS x86_64 |
| --- | --- | --- | --- | --- |
| O que abre | Janela | Janela | Janela | Navegador, no endereço da instalação |
| Arquivo na raiz do ZIP | `instalar-windows.exe` | `instalar-linux.deb` ou `instalar-linux.rpm` | `alece-macos-universal.dmg` | `alece-zimaos.yml` ou `compose.yml` |
| Depois dos dois cliques | Assistente, atalho e desinstalador na lista de aplicativos | Instalador da distribuição e entrada no menu | Copiar para Aplicativos | Sem atalho. O Compose sobe a imagem |
| Dados | `%LOCALAPPDATA%\ALECE\data` | `$XDG_DATA_HOME/alece` ou `~/.local/share/alece` | `~/Library/Application Support/ALECE/` | `/data` no contêiner, volume que sobrevive à troca da imagem |
| Apagar a pasta do ZIP | Não desinstala | Não desinstala | Não desinstala | Não apaga o volume |

No Linux o arquivo da raiz é o pacote da distribuição, não um `.sh`. Ubuntu e Debian usam DEB. Fedora usa RPM. Terminal só quando não houver instalador gráfico, com instrução curta (F-I02). Permissão de execução e gerenciador de arquivos variam demais para depender de script solto.

No NAS não há script de área de trabalho. A release traz a imagem e o Compose que aponta para ela. ZimaOS importa `alece-zimaos.yml`. Outro servidor Linux usa `compose.yml`. A primeira arquitetura é a que tiver sido testada. O alvo citado é x86_64 (`linux/amd64`). `linux/arm64` espera a mesma bateria de testes. O contêiner não leva Wails, WebView, X11 nem Wayland, não monta o socket do Docker e não pede modo privilegiado.

O ZIP da `main` traz, na raiz, o instalador pequeno do Windows e `instalar.html` com os links oficiais. O instalador pequeno mostra versão, tamanho e origem, baixa o pacote da release, confere a assinatura e só então abre o assistente. Esse atalho só pode ser anunciado depois de testado à parte (F-I06, F-I07).

Instalar sem internet e usar sem internet são critérios diferentes. O instalador pequeno precisa de rede. O ZIP da release já traz o programa. Depois de instalado, a janela local abre sem rede. No servidor, o navegador precisa alcançar o NAS da família.

Os dados ficam fora da pasta do programa. Atualização troca binário ou imagem. Desinstalar, por padrão, deixa os dados (F-I09). O caminho completo e a regra de não criar base vazia em silêncio estão em [Armazenamento por ambiente](padroes.md#armazenamento-por-ambiente).

## Contrato entre a tela e o núcleo

Os dois adaptadores expõem os mesmos campos, os mesmos centavos, os mesmos códigos de erro e a mesma regra de repetição. A tela não envia papel de administrador, identidade do autor nem saldo como prova. A autorização acontece dentro do caso de uso.

Na edição web, uma rota possível para a quitação é `POST /api/occurrences/{id}/settlements`. A URL é ilustrativa. O contrato ainda precisa fechar moeda, formato, repetição, autenticação, erros e campos de volta. O que já está proposto:

| Condição | Resposta | Efeito |
| --- | --- | --- |
| Operação válida | `201`, com identificador e totais | Um grupo completo |
| Reenvio equivalente | `200`, com o mesmo identificador | Nenhum débito a mais |
| Chave reutilizada com outro corpo, ou versão vencida | `409` | Nenhum efeito parcial |
| Rateio incompleto ou valor inválido | `422`, erro no campo | Dá para corrigir e reenviar |
| Sessão ausente ou acesso negado | `401` ou `403` | Não revela conteúdo de outro perfil |

`"12000"` num campo `amount_cents` significa R$ 120,00. BRL fica em centavos inteiros. R$ 0,10 mais R$ 0,20 é R$ 0,30 (RNF-01).

RNF-06 pede API com escopo explícito para integração. Autenticação e rotas dessa API ainda estão em aberto. Enquanto isso, exportação e consulta externa obedecem às mesmas permissões do aplicativo.

## Confiança e dados sensíveis

Isto reúne as regras de privacidade e controle definidas na especificação do projeto. Não é uma análise de ameaça nova.

| Bem | Onde vive | Regra já escrita |
| --- | --- | --- |
| Base financeira | SQLite da instalação | Uma base por instalação. Sem SMB, NFS ou pasta sincronizada no arquivo ativo |
| Senha e código de recuperação | Só o verificador, ligado à conta | Seis códigos de uso único. O administrador não lê o código de outra pessoa |
| Senha de app do Gmail | Cifrada, chave fora do banco | Envio desligado por padrão. Sem a senha principal do Google |
| Extrato e fatura | Fora da pasta pública, no perfil autorizado | Sem macro, sem recurso externo, sem envio a terceiro |
| Log | Identificador técnico, etapa, duração, resultado | Sem senha, código, token, documento ou valor pessoal |
| Sessão web | Cookie, quando for o caso | CSRF, atributo de cookie e origem conferida |
| Shell PWA (`sw.js`, `manifest.webmanifest`, ícones) | Embutido em `web/embed.go` | Ativo apenas em navegador web (inativo no desktop Wails); cache estrito de ativos estáticos com exclusão obrigatória de `/api/*` e `/healthz` (`Cache-Control: no-store`) e CSP com `manifest-src 'self'; worker-src 'self'` |

O primeiro visitante da rede não pode tomar a instalação. No servidor, a credencial fica fora da imagem, e o primeiro cadastro usa uma autorização de uso único controlada por quem opera.

SQLite, sozinho, não cifra o arquivo. Proteção de disco, backup e restauração estão em [Persistência e recuperação](padroes.md#persistência-e-recuperação).

Um aviso com valor de despesa não pode ir para todos os navegadores conectados. Por isso a edição familiar não usa o modo servidor do Wails, que a documentação descreve como emissor de eventos globais. O caminho proposto é `net/http`, com resposta por sessão. Se no futuro houver notificação, ela respeita destinatário e permissão da hora.

## O que esta arquitetura ainda não cobre

- Sincronização nos dois sentidos e trabalho offline sobre a base do servidor. Ficam fora do primeiro ciclo.
- Aplicativo móvel nativo. Celular e tablet entram pelo navegador do servidor (F-U21).
- PostgreSQL nas instalações novas. Volta à mesa só se a medição de [Escolha do banco](stacks.md#escolha-do-banco) pedir.
- Rust no núcleo. A comparação continua aberta, com o mesmo pagamento, a mesma consulta e a mesma importação.
- Os itens de [Decisões pendentes](requisitos.md#decisões-pendentes): limite de perfis, avisos além da troca de senha, semana financeira, primeiros layouts de banco.

As decisões que já têm nome ou data estão em [decisões](decisoes.md).
