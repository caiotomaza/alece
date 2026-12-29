Este guia cobre a árvore Go e SQLite. Para preparar uma versão pública, consulte o [handbook](../HANDBOOK.md).

## Primeiros passos

Consulte a [instalação por plataforma](instalacao.md). No desktop, o endereço padrão é http://127.0.0.1:19761. No NAS, confira o endereço do servidor e a porta publicada.

1. Crie o administrador e guarde os seis códigos de recuperação fora da pasta do programa. O arquivo de códigos baixado é texto simples.
2. Crie um perfil em **Perfil**. A zona adotada para novos perfis é America/Fortaleza. As datas da tela seguem o relógio do navegador.
3. Em **Visão geral → Ver saldos**, cadastre uma conta com o saldo inicial. O formulário atual usa zero quando o valor fica em branco. Saldos desconhecidos de bases existentes continuam distintos de zero.
4. Em **Visão geral**, informe rendas efetivamente recebidas e despesas. Em **Editar plano**, configure previsões, feriados da fonte e contas dedicadas aos objetivos. O plano é mensal. Defina as contas de cada objetivo por competência.
5. Uma compra parcelada produz obrigações por fatura. Pague a fatura em **Despesas → Faturas**. Confira os vínculos antes de repetir qualquer registro.
6. Em **Movimentações**, confira o histórico, estorne e concilie extratos. Na mesma tela, escolha o intervalo e exporte CSV.

## Importação e exportação

A etapa **Movimentações → Análises** aceita múltiplos extratos e faturas em OFX (XML ou SGML em BRL), CSV/TXT (UTF-8, UTF-8 BOM, UTF-16 e CP1252), XLSX e PDF (com campo opcional de senha para faturas protegidas), detectando bancos por cabeçalho/COMPE/ISPB, transferências entre contas próprias, pagamentos de fatura, rendimentos, parcelas e estornos. Não há OCR. Alterações na revisão ficam salvas automaticamente como rascunho (`localStorage` + SQLite), mas nada entra na base financeira antes da confirmação explícita. O vínculo guarda a descrição, o identificador da linha e o hash do arquivo. Guarde os originais separadamente.

O CSV exportado em **Movimentações** usa UTF-8 com BOM, ponto e vírgula e as seis colunas (`Data`, `Nome`, `Fonte`, `Tipo`, `Categoria`, `Valor` com sinal obrigatório `+`/`−`), filtradas pelo perfil e competência selecionados. O CSV não substitui o backup completo `.zip`.

## Backup e restauração

Substitua ALECE-teste pela raiz de uma instalação de teste já inicializada e encerrada. Exemplos no PowerShell a partir da raiz do projeto, com nomes de destino inéditos. A restauração exige uma pasta sem banco. Em uma instalação, use o executável apontado pelo atalho.

```powershell
.\build\alece-local.exe -data-dir "$HOME\ALECE-teste" -backup "$HOME\alece-copia.zip"
.\build\alece-local.exe -data-dir "$HOME\ALECE-restaurado" -restore "$HOME\alece-copia.zip"
.\build\alece-local.exe -data-dir "$HOME\ALECE-restaurado" -addr 127.0.0.1:19763
```

Abra http://127.0.0.1:19763 para conferir a cópia. O arquivo contém dados sensíveis sem criptografia adicional. Guarde-o em local protegido. O processo valida integridade e referências do SQLite, remove sessões e recusa sobrescrita. O destino precisa permitir links físicos. O [ZIP](backup.md) inclui os registros e os arquivos auxiliares. Originais dos extratos, preferências do navegador e senha temporária do Gmail ficam fora dela. Antes de atualizar, faça backup e teste a restauração. Para reverter, preserve a base atual e abra uma cópia anterior em outra pasta com a versão correspondente.

## Outros ambientes

- O [AppImage](linux.md) é o alvo Linux AMD64.
- O Compose publica apenas em loopback e mantém o banco no volume alece-data. Use `docker compose -f docker/compose.yaml up --build` em um host com Docker ativo. O contêiner ainda precisa ser homologado. Não exponha este servidor diretamente à internet.
- O Gmail fica desligado até configuração explícita por administrador e perde a configuração ao encerrar o processo. Só existe envio de teste por solicitação do administrador.

## Recompilar o aplicativo local no Windows

Com Go, Node.js e npm instalados, encerre o servidor ALECE pela janela em que ele está rodando. Fechar a aba do navegador mantém o servidor ativo. Na raiz do projeto, execute no PowerShell

```powershell
.\tools\rebuild_local.ps1
```

Abra `build/alece-local.exe` novamente. O comando incorpora a interface ao servidor sem alterar o banco, o importador ou o instalador. Se o executável estiver em uso, o script interrompe a compilação.

Para executar os dois roteiros no Edge, consulte [contribuição](../CONTRIBUTING.md#testes-no-edge). O teste visual usa dados fictícios em uma instalação temporária.

## Desenvolvimento

Veja a [compilação por plataforma](../HANDBOOK.md) e as [verificações](../CONTRIBUTING.md).
