A entrada do ALECE é [cmd/server/main.go](../cmd/server/main.go). O processo abre a base, verifica as migrações e passa a servir a interface e a API no mesmo endereço. O navegador apresenta o resultado. O servidor verifica quem pode consultar ou alterar cada perfil.

## Percurso de um pagamento

Considere R$ 5.000 em caixa e R$ 3.200 em aberto. Pagar R$ 1.500 deixa R$ 3.500 em caixa e R$ 1.700 pendentes. A projeção continua em R$ 1.800. Se cair para R$ 300, investigue se o relatório descontou o pagamento duas vezes.

| Passo | Onde conferir | Pergunta de revisão |
| --- | --- | --- |
| Seleção | [App.vue](../web/src/App.vue) e [Group.vue](../web/src/features/expenses/Group.vue) | A tela identifica perfil, data, itens e conta de origem? |
| Transporte | [API HTTP](../internal/httpapi/api.go) | A sessão foi validada e o pedido chegou com uma chave de idempotência? |
| Regra | [Liquidação](../internal/expenses/settlement.go) | As origens cobrem a saída e pertencem ao perfil? |
| Gravação | [Repositório de despesas](../internal/storage/sqlite/expenses.go) | Se o segundo item falhar, o primeiro também é desfeito? |
| Conferência | [Resumo](../internal/storage/sqlite/finance_summary.go) e [projeção](../web/src/finance.ts) | A saída aparece uma vez no fluxo e reduz a pendência correspondente? |

O [teste de navegador](../web/e2e.mjs) provoca uma falha no segundo item e compara a posição antes e depois. O [teste da projeção](../web/src/finance.test.ts) cobre o efeito do pagamento sobre o saldo final.

## Mapa da árvore

| Responsabilidade | Implementação |
| --- | --- |
| Composição e ciclo de vida | [Aplicação](../internal/app/app.go), [backup](../internal/app/backup.go) e [recursos incorporados](../web/embed.go) |
| Identidade e autorização | [Identidade](../internal/identity) e [sessões e permissões](../internal/storage/sqlite/identity.go) |
| Valores e lançamentos | [Razão financeiro](../internal/ledger), [contas](../internal/accounts), [renda](../internal/income) e [cartões](../internal/cards) |
| Evidências de extrato | [Leitor Python](../tools/importador/src/alece_importador), [protocolo Go](../internal/imports) e [vínculos](../internal/storage/sqlite/evidence.go) |
| Distribuição | [Desktop Wails](../cmd/desktop), [Windows](../packaging/windows/build.ps1), [Linux AppImage](../packaging/linux/build.sh), [Dockerfile](../docker/Dockerfile) e [Compose](../docker/compose.yaml) |

## Persistência e falhas

As [migrações SQL](../internal/storage/sqlite/migrations) descrevem o esquema em ordem de aplicação. O [migrador](../internal/storage/sqlite/migrations.go) calcula uma soma de verificação para cada arquivo. Depois de distribuir uma migração, crie outra para corrigi-la. Alterar a antiga impede a comparação com bancos já instalados.

A [abertura do SQLite](../internal/storage/sqlite/database.go) configura até quatro conexões, WAL e chaves estrangeiras. Evite manter transações abertas durante leitura de documentos ou espera por confirmação. O [executor do leitor](../internal/imports/runner.go) trabalha com uma cópia temporária e confere a identidade do arquivo devolvido pelo processo Python.

## O que ainda depende de decisão

A API atende a interface por sessão. Não há contrato de integração pública com tokens de escopo restrito. O empacotamento exige o leitor nos dois desktops. A homologação das instalações é uma etapa separada. Consulte as [decisões](decisoes.md) antes de introduzir outro adaptador ou outro banco.

## Organização atual

A pasta [features](../web/src/features) concentra os módulos Vue. [Planejamento](../internal/planning) valida limites, soma de centavos e fontes. [Investimentos](../internal/investments) valida categorias, metas e datas. A [agenda de renda](../internal/storage/sqlite/income_schedules.go) autoriza o perfil, valida a competência e registra a ocorrência na mesma transação do crédito. As operações de restauração pela API aguardam a conclusão das requisições anteriores antes de trocar a base.
