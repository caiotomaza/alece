O [esquema executável](../internal/storage/sqlite/migrations) é a referência para consultas. Esta nota descreve o modelo conceitual. Confira as diferenças no [mapa da implementação](implementacao.md).

Desenho lógico dos dados do ALECE: entidades, ligações, integridade, o que não se grava e como a base evolui entre versões.

Uma instalação, um arquivo SQLite, no disco do computador ou no volume do NAS. Quem escreve é o processo do ALECE. O cliente do NAS não abre esse arquivo pela rede.

O SQL ordenado das migrações fica em `internal/storage/sqlite/migrations/` (atualmente 26 migrações sequenciais, incluindo auditoria imutável, backup completo com avatares/emojis e metadados de sessões de hospedagem). Migração já distribuída não se edita.

## Como as peças se ligam

```mermaid
erDiagram
  INSTALACAO ||--o{ USUARIO : possui
  INSTALACAO ||--o{ PERFIL : possui
  USUARIO ||--o{ PERMISSAO : recebe
  PERFIL ||--o{ PERMISSAO : libera
  PERFIL ||--o{ CONTA : tem
  PERFIL ||--o{ CARTAO : tem
  PERFIL ||--o{ FONTE_RENDA : tem
  PERFIL ||--o{ RECORRENCIA : tem
  PERFIL ||--o{ OBJETIVO : tem
  RECORRENCIA ||--o{ OCORRENCIA : gera
  OCORRENCIA ||--o{ EVENTO : sofre
  EVENTO ||--|{ PARTIDA : equilibra
  CONTA ||--o{ PARTIDA : movimenta
  CARTAO ||--o{ COMPRA : origina
  COMPRA }o--o| FATURA : entra
  FATURA ||--o{ EVENTO : liquida
  LOTE ||--|{ EVIDENCIA : contem
  EVIDENCIA }o--o| EVENTO : vincula
  OBJETIVO }o--o{ POSICAO : destina
  PERFIL ||--o{ POSICAO : avalia
  PERFIL ||--o{ RASCUNHO : simula
```

- Um usuário acessa vários perfis. Um perfil é visto por vários usuários. A permissão é do perfil inteiro: Ver, Editar, Excluir. Sem exceção por campo.
- Administrador enxerga os perfis atuais e os que ainda vão nascer. O acesso não depende de uma lista marcada à mão.
- Uma recorrência tem uma ocorrência ativa por competência. Mudar o preço em janeiro não reescreve dezembro.
- Um evento de quitação tem partidas que fecham por moeda. R$ 70 e R$ 50 contra R$ 120 formam um grupo só. Se a segunda origem falha, a primeira não fica debitada.
- Compra no cartão, obrigação e pagamento da fatura são registros diferentes. A compra não tira dinheiro da conta. O pagamento tira, e o consumo não dobra.
- Um lote tem várias evidências. Uma compra pode ter CSV e PDF. Duas compras iguais no mesmo arquivo continuam distintas.
- Objetivo e posição de investimento não duplicam o mesmo ativo. Reservar R$ 300 para um computador, sem mover dinheiro, só aumenta a destinação.
- Rascunho não gera partida. Enter numa linha livre atualiza a simulação. Lançar dinheiro pede uma ação própria.

## Campos que já têm nome

| Registro | O que já está definido | O que não se grava |
| --- | --- | --- |
| Usuário | Nome de exibição, username, e-mail, papel, hash de senha | Senha em claro, senha padrão |
| Código de recuperação | Seis códigos de uso único por conta, só o verificador | O código em claro, visível para o administrador |
| Permissão | Ver, Editar, Excluir, por perfil | Permissão por campo ou por módulo |
| Fonte de renda | Nome, perfil, regra de recebimento, valor esperado opcional, conta de destino, vigência | Recebimento automático só porque a data chegou |
| Conta | Nome, tipo, titular, instituição quando houver, moeda, saldo inicial, data de referência | Saldo zero no lugar de saldo desconhecido |
| Cartão | Apelido, instituição, perfil, modalidade, conta associada, quatro dígitos opcionais | Número completo, CVV, senha, credencial do banco |
| Despesa imprevista | Nome, valor, perfil e data do contexto, com correção explícita | Apagar o fato depois do pagamento, sem estorno |
| Pagamento | Ocorrência, data, titular, autor, parcelas por origem, chave de idempotência | Editar uma parcela liquidada fora do grupo |
| Aplicação | Nome, instituição, categoria, data, valor aplicado, valor líquido, meta opcional, carência, vencimento, data em que pode ser usado | Posição inventada para cumprir uma sugestão |
| Objetivo | Nome, categoria, prioridade, valor pretendido, valor acumulado, data desejada, aportes | Prazo que finja inflação ou retorno se a conta não os tem |
| Lote | Identificador, hash do arquivo, perfil, resultado da confirmação | O nome enviado pela pessoa usado como caminho no disco |
| Evidência | Descrição original, linha ou página, valor, moeda, sinal, data, id externo quando existir | Texto normalizado no lugar do texto original |
| Gmail da instalação | Remetente e senha de app cifrada, chave fora do banco | Senha principal do Google, extrato no e-mail |
| Reserva do perfil | Política escolhida e os meses de proteção | Troca silenciosa entre essenciais e a fórmula antiga |

## Dinheiro, data e integridade

BRL fica em centavos inteiros. R$ 0,10 mais R$ 0,20 é R$ 0,30. Zero é um valor. Ausência é nulo. “Sem informação” não vira R$ 0,00.

Competência (`AAAA-MM`), data da compra, data da liquidação e o instante do registro são campos diferentes. O mês usa o fuso do perfil. A data em que o arquivo foi importado não é a data da compra.

Na API, `"12000"` num campo `amount_cents` é R$ 120,00. A tela pode mostrar `R$ 120,00` ou `12,5` conforme o idioma. O arquivo não guarda o texto formatado como fonte da verdade.

1. Chave estrangeira ligada em toda conexão. O teste confere isso.
2. Consulta parametrizada. Unicidade onde o domínio exige um só registro: e-mail, username, uma ocorrência ativa por regra e competência, uma confirmação por chave de idempotência.
3. A transação é da operação inteira. Quitação isolada abre a sua. Lote reaproveita a lógica de quitação dentro da transação do lote. Nenhuma função interna confirma uma parcela sozinha.
4. Leitura de PDF, classificação e espera pela pessoa ficam fora da transação. Na confirmação, reler permissão e vínculo, gravar e fechar.
5. Cópia pela API de backup do SQLite, ou outro jeito que tenha sido medido. Restaurar em pasta isolada. Nunca em cima da única base viva.
6. Log sem senha, código, token, documento ou valor pessoal. Identificador técnico, etapa, duração e resultado bastam para diagnóstico.

## Duas políticas de reserva

A referência desta documentação, decisão D-047, calcula a meta pelas despesas essenciais mensais. R$ 1.500 por 9 meses dá R$ 13.500.

O legado em `docs/DOMAIN.md` soma as previsíveis e a média das imprevisíveis. No mesmo exemplo a base vai a R$ 2.100 e a meta a R$ 18.900. Outro caso de compatibilidade, em [Transição](padroes.md#transição-da-base-python), usa a média de R$ 500, R$ 300 e R$ 200, arredondada para R$ 333,33, somada a R$ 532,90 e R$ 444,28, por sete meses: R$ 9.173,57.

O perfil guarda qual política vale para ele. Migrar sem ler essa política e recalcular a meta por cima mistura as duas contas.

## O índice que o ensaio já mostrou

Em 18/12/2026, uma consulta de totais por categoria, filtrando perfil e mês, caiu de 3,664 ms para 0,311 ms de mediana com índice em perfil, mês e categoria. Com um milhão de movimentos, a mediana foi 9,36 ms. Isso justifica testar o índice em dados parecidos com os de verdade. Não promove o índice a esquema fechado, nem escolhe a linguagem do núcleo. Plano e limites em [O que foi medido](stacks.md#o-que-foi-medido).

## Quando o arquivo deixa de bastar

Leituras concorrentes cabem. Escritas entram em fila. Se, depois de encurtar transação e rever índice, a espera continuar alta, ou se surgir necessidade real de mais de uma instância escrevendo, aí se compara PostgreSQL no servidor. Manter os dois bancos desde o início dobraria migração e teste. A base anterior em PostgreSQL 16 com Django permanece como referência histórica.
