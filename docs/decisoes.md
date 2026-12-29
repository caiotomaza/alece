O escopo de distribuição ativo inclui Windows AMD64, Linux AMD64 e NAS Linux AMD64. Os registros históricos abaixo documentam alternativas consideradas. Em caso de divergência, prevalecem os [requisitos atuais](requisitos.md) e o [aceite](../ACEITE.md).

## Licenciamento da primeira distribuição

O responsável escolheu `GPL-3.0-only` e confirmou os direitos ou autorizações para os materiais do projeto. O texto de [LICENSE](../LICENSE) coincide com o do commit inicial `bd202b2`. A proposta MIT da cópia de trabalho foi retirada. Preserve os [termos de terceiros](creditos.md) e ofereça as fontes correspondentes junto dos pacotes. Mudanças futuras de licença exigem nova revisão de direitos.

## Distribuição FOSS e responsabilidades

O mesmo servidor Go incorpora a interface Vue e usa SQLite. O navegador acessa o endereço local no desktop e o endereço da rede no NAS. O leitor Python é um processo separado. A janela Wails, os pacotes DEB, RPM e DMG ficam fora desta etapa.

Os módulos Vue em `web/src/features/` separam despesas, planejamento, relatórios, configurações, importação e investimentos. A API preserva as rotas. Os auxiliares de backup permanecem em `internal/app` para coordenar a troca da conexão com o servidor. O modo residente na bandeja do sistema foi desativado no desktop Windows: sem aba ativa no navegador, o servidor inicia uma contagem regressiva de 30 segundos, executa o backup automático e encerra o processo completamente. O registro de renda e a resolução de uma ocorrência compartilham a transação para impedir crédito duplicado. As migrações existentes permanecem intactas. As regras de validação de carteira e orçamento ficam em [investimentos](../internal/investments/entry.go) e [planejamento](../internal/planning/plan.go). O adaptador SQLite confere o perfil, o fuso, a revisão e os vínculos de conta.

No Windows Desktop, os dados em execução (`data/alece.db`, `uploads/`, `config/` e `temp/`) ficam em `%LOCALAPPDATA%\alece` (com migração automática única caso exista base legada em `C:\Program Files\alece\data`), enquanto binários, `backups/` e `logs/` permanecem em `C:\Program Files\alece`. A raiz do volume NAS é `/data`. Consulte o [guia de backup](backup.md).

A documentação versionada em `docs/` é a referência oficial de distribuição. Leve decisões aprovadas aos requisitos e à matriz no mesmo conjunto de mudanças.

Este registro preserva o contexto das escolhas de produto. A [implementação local](implementacao.md) já executa parte do desenho que aparece como proposta nas decisões originais.

Registro das decisões do ALECE, num arquivo só. Cada capítulo é uma decisão, no formato enxuto de um ADR: contexto, escolha, consequência. Não há uma nota por decisão e não há pasta `adr/`.

Só D-005 e D-047 chegaram com número. O restante está datado ou marcado como confirmado, herdado ou proposto. Esta nota preserva o registro histórico sem renumerar entradas antigas nem criar decisões retroativas. O escopo atual fica nos requisitos versionados.

## D-005. Go e SQLite

**Estado.** Citada. A camada de janela entrou depois.

**Contexto.** A decisão apontava Go e SQLite, com acesso pelo navegador até no computador local.

**Escolha.** Go e SQLite continuam. A janela própria, o atalho e a atualização passaram a fazer parte do produto, então existe uma camada desktop.

**Consequência.** O legado usa Django 5.2, PostgreSQL 16 e Compose. O instalador local do Windows já passou por teste em diretório temporário. A imagem oficial e a migração do legado permanecem pendentes. O detalhe da recomendação de 18/12/2026 está em [tecnologias](stacks.md).

## D-047. Meta da reserva pelas essenciais

**Estado.** Citada como referência desta documentação.

**Contexto.** O texto original e o legado não usam a mesma base de cálculo. `docs/DOMAIN.md` soma todas as despesas previsíveis e a média das imprevisíveis.

**Escolha.** Nesta documentação, a meta usa as despesas essenciais mensais. R$ 1.500 por 9 meses dá R$ 13.500. No outro cálculo, a mesma família de números vai a R$ 2.100 e a meta a R$ 18.900.

**Consequência.** O perfil guarda a política que vale para ele. Antes de recalcular a meta de um perfil migrado, ler a fórmula que ele usava. As duas políticas não se alternam em silêncio. Conta e exemplo em [Meta e cobertura](conceitos.md#meta-e-cobertura).

## 18/12/2026. Stack do próximo protótipo

**Estado.** Recomendação. Não é versão entregue.

**Contexto.** D-005 já tinha Go e SQLite. Faltava um programa que a família instalasse nos três desktops e no servidor, com as mesmas telas.

**Escolha.** Núcleo em Go. Banco SQLite. Documentos em Python. Telas em Vue 3, TypeScript e Vite. Janela com Wails v3. Servidor Docker com Go e `net/http`.

**Consequência.** Quem usa o ALECE não instala Go, Node, Python nem PostgreSQL. O pacote leva o leitor. Vue foi a escolha inicial pelas tabelas do produto. Svelte serviria. React pesaria se já houvesse componente para reaproveitar. Nada medido aponta a diferença de renderização como gargalo. Rust e Tauri continuam como alternativa estudada em 17/12, sem medição do ALECE que justifique trocar a direção.

## 18/12/2026. Um repositório, fatia por fatia

**Estado.** Recomendação para o código novo. A versão anterior usava Django.

**Contexto.** Para achar uma quitação hoje é preciso atravessar `src/model/finance/domain` e `src/controller/apps/finance/models.py`.

**Escolha.** Monólito modular por domínio. Portas e adaptadores. Uma função de ponta a ponta por vez. Sem pasta global `models/`, `views/` e `controllers/`. Microsserviço só com demanda medida. O leitor Python roda sob demanda e não vira uma segunda API.

**Consequência.** A regra de quitação do código novo começa em `internal/expenses/settle.go`. O primeiro fluxo é conta, pagamento, extrato e recuperação, na janela e no navegador. Ver [padrões](padroes.md).

## Servidor com `net/http`, não com o modo servidor do Wails

**Estado.** Proposta para a edição familiar. O modo servidor do Wails segue válido para um protótipo.

**Contexto.** A documentação do Wails descreve o envio dos eventos globais do backend a todos os navegadores conectados. Um aviso com o valor de uma despesa pode mostrar dado de um perfil a outro.

**Escolha.** `net/http`, com rota, autorização e resposta por sessão.

**Consequência.** Dois adaptadores finos, e um teste para ver se o resultado bate. A tela não precisa saber onde está rodando. O custo e o critério de troca para Chi estão em [O servidor web pode mudar](stacks.md#o-servidor-web-pode-mudar).

## SQLite primeiro

**Estado.** Proposta para a carga de uma casa. A base recebida permanece em PostgreSQL até a comparação acabar.

**Contexto.** Poucos usuários ao mesmo tempo. Uma instância por pasta de dados.

**Escolha.** Um arquivo SQLite no disco do computador ou no volume do servidor. Leituras concorrentes. Escritas em fila. WAL só com medição, não como atalho de desempenho.

**Consequência.** Não abrir o arquivo ativo por SMB, NFS ou pasta sincronizada. PostgreSQL no servidor volta à mesa se, depois de encurtar transação e rever índice, a espera continuar alta, ou se houver mais de uma instância escrevendo. Manter os dois bancos desde o início dobraria teste e migração. Ver [Escolha do banco](stacks.md#escolha-do-banco) e [banco](banco.md).

## Python como leitor na primeira entrega

**Estado.** Recomendação. O custo do interpretador no pacote ainda precisa ser medido.

**Contexto.** `importers.py` já separa CSV, OFX 1, OFX 2 e PDF. Há defeito conhecido na leitura de alguns valores, descrito em [o teste do CSV](stacks.md#o-que-o-leitor-atual-fez-no-teste).

**Escolha.** Extrair os leitores para um pacote independente. Conciliação, permissão e gravação ficam no Go. Sem pandas e sem modelo de IA nos primeiros formatos: em CSV de layout conhecido, regra por coluna é mais fácil de auditar.

**Consequência.** Se o peso do Python inviabilizar o pacote, testar leitores em Go contra os mesmos arquivos e portar só o formato que ganhar. Enquanto o PDF padrão exigir Python, passar só o CSV para Go não tira o interpretador do pacote.

## Instalação por sistema, com dois cliques

**Estado.** F-I01 a F-I04 estão confirmados. F-I07, o instalador pequeno na `main`, é proposta.

**Contexto.** A pessoa baixa um ZIP e não compila nada.

**Escolha.** Na raiz do ZIP, o arquivo que aquele sistema sabe abrir. Windows 11: `instalar-windows.exe`, atalho e desinstalador na lista de aplicativos. Linux: DEB ou RPM, não um `.sh` solto. macOS: DMG para Aplicativos. NAS x86_64: imagem e Compose, sem atalho de desktop.

**Consequência.** O detalhe de cada máquina está em [Implantação](arquitetura.md#implantação). Anunciar um sistema como suportado só depois de instalar, atualizar, desinstalar e restaurar numa máquina limpa.

## Regras de produto que já travam o resto

O estado **C** em [requisitos](requisitos.md) é pedido confirmado. **H** é herança ainda por validar. **P** é proposta. Nenhum dos três é teste aprovado.

O que mais segura o desenho:

- Dois tipos de usuário. Administrador vê, edita e exclui todo perfil, atual e futuro, sem poder desmarcar. Comum começa sem acesso.
- Login com e-mail ou username, mais senha. Sem Google, sem SMS, sem internet.
- Seis códigos de recuperação, uso único, sem depender de e-mail.
- Gmail desligado por padrão. Uma conta secundária pode avisar a família. Sem senha, código ou extrato no corpo da mensagem.
- Desktop e servidor, com os mesmos dados de partida, produzem o mesmo saldo, o mesmo vínculo, o mesmo relatório e o mesmo estorno.

## Em aberto

A lista com o enunciado de cada item está em [Decisões pendentes](requisitos.md#decisões-pendentes). Ainda falta fechar:

- O limite antigo de cinco perfis e o tratamento de conta compartilhada.
- Quais avisos o Gmail pode mandar, além da troca de senha, e como o único administrador volta se perder senha e códigos.
- Semana financeira, 5º dia útil e o corte histórico da projeção.
- Aporte fixo contra sugestão, recebimento parcial e por quanto tempo uma simulação fica guardada.
- Menu lateral do wireframe, navegação estreita, fatura e despesa imprevisível já realizada.
- Primeiros bancos e layouts, tolerância de conciliação, parcela, moeda e retenção do arquivo importado.
- Conferir as fórmulas com a planilha original. Wireframe não mostra fórmula.
- Go ou Rust, se uma medição ou a prática da equipe mudar o quadro da recomendação de 18/12/2026.

Enquanto um item não tiver dono na nota de origem, ele não vira padrão de código.
