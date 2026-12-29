A [matriz de aceite](../ACEITE.md) acompanha os 155 critérios desta especificação. Um pedido confirmado indica prioridade de produto. A evidência de execução fica na matriz.

São 125 requisitos funcionais (`F-`), 21 regras de acesso e comunicação (`A-`) e 9 requisitos não funcionais (`RNF-`). O identificador não muda quando a regra muda de grupo.

**C** é pedido confirmado. **H** é regra herdada da versão anterior, ainda por validar no ALECE. **P** é solução proposta. O critério de aceite descreve o resultado esperado. O resultado dos testes precisa ser consultado separadamente.

## Instalação e distribuição

| ID | Estado | Critério de aceite |
| --- | --- | --- |
| F-I01 | C | No Windows AMD64, abrir o instalador EXE e iniciar o ALECE pelo menu ou atalho depois de apagar o arquivo baixado. |
| F-I02 | C | No Linux AMD64, dar permissão de execução ao AppImage, abrir sem ferramentas de desenvolvimento e permitir integração ao menu pelo gerenciador escolhido. |
| F-I03 | P | Fora do escopo AMD64 atual. Preservar como proposta histórica a instalação local no macOS. |
| F-I04 | C | Servir o ALECE por Docker em NAS Linux AMD64. Preservar banco, backups, configurações e fotos ao substituir o contêiner com o mesmo volume. |
| F-I05 | C | Reutilizar o mesmo código financeiro e as mesmas telas. Com os mesmos dados de partida, desktop e servidor produzem saldos, vínculos, relatórios e estornos equivalentes. |
| F-I06 | C | Distinguir o arquivo de código-fonte da distribuição pronta. Explicar como compilar a partir de um checkout limpo e onde obter os pacotes. |
| F-I07 | P | Disponibilizar EXE, AppImage, Compose, código-fonte, licenças e hashes da mesma versão, com referência à imagem NAS. |
| F-I08 | P | No primeiro uso local, apresentar criação de administrador, perfil e primeira conta, com opção de restaurar backup. Não pedir host, porta, driver ou senha de banco. |
| F-I09 | P | Manter arquivos do programa separados dos dados. Em uma atualização com falha, preservar a última cópia recuperável. Desinstalar deve preservar os dados por padrão. |
| F-I10 | P | Após a instalação e a resolução das dependências, abrir o aplicativo local sem internet e sem publicar a base na rede. Em servidor, trabalhar pela rede doméstica mesmo sem acesso à internet. |
| F-I11 | P | Ao migrar, conferir perfis, permissões, saldos por origem, lançamentos, parcelas, estornos, imagens e documentos. Qualquer divergência interrompe a substituição da base. |
| F-I12 | P | Exibir sistema, arquitetura, versão e procedência do pacote antes de instalar. Em caso de incompatibilidade ou falha de verificação, explicar como obter o pacote correto sem alterar a instalação anterior. |

### Roteiro de aceite com uma pessoa sem experiência técnica

1. Em cada sistema suportado, entregar só o endereço do projeto a alguém que nunca instalou o ALECE. O computador não tem as ferramentas de desenvolvimento do projeto.
2. Ver se a pessoa acha o pacote certo, reconhece o instalador e abre a primeira tela sem ajuda técnica. Anotar em que ponto pediu ajuda, e por quê.
3. Pedir uma conta fictícia de R$ 500 e um pagamento de R$ 120. Fechar, apagar os arquivos baixados, desligar a internet e reabrir pelo menu. O esperado é R$ 380 e um único pagamento.
4. Atualizar o programa e consultar de novo. Na edição web, recriar o contêiner com o volume preservado. O saldo continua R$ 380.
5. Restaurar uma cópia num destino isolado. Conferir o saldo com o administrador e repetir a consulta com um usuário comum sem acesso àquele perfil. Só o primeiro vê o valor.

Anotar versão do sistema, arquitetura, dependência baixada e se pediu privilégio. Pacote compilado sem teste em máquina limpa continua em avaliação.

## Acesso e perfis

A **conta de usuário** diz quem entrou no ALECE. O **perfil financeiro** junta renda, saldo, despesa e investimento de uma pessoa. Uma conta pode abrir vários perfis. Trocar de perfil não troca quem fez login.

### Cadastro e login

| ID | Estado | Regra e critério de aceite |
| --- | --- | --- |
| A-01 | H | Criar o primeiro administrador apenas na instalação vazia, sem senha padrão. Concluída a configuração, ninguém pode repetir essa etapa para assumir a administração. |
| A-06 | C | Pedir somente nome de exibição, nome de usuário (`username`), e-mail e senha. O papel da conta e as permissões são configurações administrativas. Os códigos de recuperação são gerados pelo sistema. |
| A-07 | C | Oferecer um campo **E-mail ou nome de usuário** e um campo **Senha**. Os dois identificadores devem abrir a mesma conta com os mesmos perfis. O nome de exibição serve apenas para apresentação. |
| A-08 | P | Exigir e-mail e nome de usuário únicos, ignorando maiúsculas e espaços nas extremidades. Reservar `@` para o e-mail. Aceitar endereços de outros provedores. A autenticação é local e dispensa Google, SMS e acesso à internet. |

### Permissões por perfil

| ID | Estado | Regra e critério de aceite |
| --- | --- | --- |
| A-02 | C | Existem apenas dois tipos de usuário. O **administrador** pode ver, editar e excluir todos os perfis atuais e futuros da instalação. Enquanto for administrador, esse acesso é automático e não pode ser desmarcado, nem por outro administrador. O **comum** começa sem acesso e recebe permissões por perfil. |
| A-09 | C | Apenas o administrador gerencia usuários, papéis e permissões. Em **Configurações → Usuários**, selecionar um usuário comum e marcar **Ver**, **Editar** e **Excluir** para cada perfil. A regra vale para o perfil inteiro, sem exceções por campo, conta ou módulo. |
| A-10 | C | **Ver** permite consultar os dados. **Editar** permite cadastrar ou alterar informações do perfil, como renda e saldos. **Excluir** permite remover o perfil ou seus registros, respeitando as regras de histórico. Editar não autoriza excluir. Nenhuma dessas permissões concede administração de acessos. |
| A-11 | P | Exigir **Ver** para habilitar **Editar** ou **Excluir**. Desmarcar **Ver** retira as demais permissões daquele perfil. Com **Ver** ativo, **Editar** e **Excluir** podem ser concedidos separadamente. |
| A-03 | H | Nas visões individual e combinada, incluir apenas perfis autorizados. Registrar o autor e o titular de cada operação. Uma origem compartilhada entra uma única vez no total combinado. |
| A-04 | H | Arquivar perfis, contas e modelos com histórico ao excluí-los. Preservar os registros financeiros e usar estorno para desfazer uma operação liquidada. Proteger o último administrador e o último perfil necessário à instalação. |
| A-12 | P | Conferir a permissão em cada operação no desktop e na web, inclusive importações, relatórios, exportações e API. Uma revogação bloqueia novas consultas ou gravações na sessão aberta. Descartar dados em cache e respostas atrasadas do perfil revogado. |

**Exemplo de configuração para os perfis A e B**

| Usuário | Perfil | Ver | Editar | Excluir | Resultado |
| --- | --- | --- | --- | --- | --- |
| Administrador | A e B | Sim | Sim | Sim | Controles fixos. Um novo perfil C já nasce acessível. |
| Comum 1 | A | Sim | Não | Não | Consulta a renda e o saldo. Não pode alterá-los nem confirmar uma importação. |
| Comum 1 | B | Não | Não | Não | B fica fora do seletor, de buscas e de totais. |
| Comum 2 | A | Sim | Sim | Não | Pode corrigir a renda. Não pode excluir o perfil ou seus registros. |
| Comum 2 | B | Sim | Sim | Sim | Pode administrar os dados de B. Não pode conceder acesso a outra pessoa. |

Se um usuário comum não tiver nenhum perfil liberado, exibir **Nenhum perfil disponível. Solicite acesso ao administrador.** Manter o menu da própria conta acessível para trocar a senha, gerar códigos ou sair.

### Códigos de recuperação

| ID | Estado | Regra e critério de aceite |
| --- | --- | --- |
| A-05 | C | Cada conta, inclusive a de administrador, recebe **seis códigos distintos de uso único**. Usar um invalida apenas aquele código. A recuperação funciona sem envio de e-mail. |
| A-13 | H | Na primeira entrada após definir a senha, apresentar seis códigos aleatórios de seis caracteres. Permitir copiar ou baixar o conjunto. Depois de fechar, mostrar apenas a quantidade restante. Nem o administrador pode consultar os códigos de outra pessoa. |
| A-14 | H | Em **Esqueci minha senha**, pedir e-mail cadastrado, um código, nova senha e confirmação. Ao concluir, consumir o código, revogar as sessões anteriores e solicitar novo login. Manter o papel e as permissões. Se a alteração falhar, preservar o código. |
| A-15 | C | Em **Minha conta → Códigos de recuperação**, permitir gerar outros seis. O novo conjunto invalida todos os códigos anteriores, inclusive os ainda disponíveis. Após usar o sexto, solicitar nova geração na próxima entrada autenticada. |
| A-16 | H | Para substituir o conjunto por iniciativa do usuário, confirmar a senha atual. Quando a emissão estiver pendente, aceitar autenticação recente de até dois minutos. Fora desse prazo, pedir a senha novamente. |
| A-17 | H | Armazenar apenas verificadores protegidos, vinculados à conta. Validar o código e gravar a nova senha na mesma transação. Duas solicitações simultâneas com o mesmo código produzem no máximo uma troca. Após cinco tentativas inválidas por e-mail em 15 minutos, bloquear novas tentativas até o fim da janela. Responder **E-mail ou código inválido** sem indicar qual campo falhou. |

### Avisos opcionais pelo Gmail

O e-mail cadastrado identifica o usuário e pode receber aviso. O remetente é outra configuração, da instalação. Uma única conta Gmail secundária pode enviar os avisos da família inteira.

| ID | Estado | Regra e critério de aceite |
| --- | --- | --- |
| A-18 | C | Manter o envio desligado por padrão. Só o administrador pode ativar, testar, trocar ou desativar o remetente. Sem Gmail configurado, cadastro, login, recuperação e gestão financeira continuam disponíveis. |
| A-19 | H | Em **Configurações → E-mail**, pedir endereço do remetente, senha de app do Google e senha atual do administrador no ALECE para confirmar a alteração. Não pedir a senha principal do Google. Ao trocar o remetente, exigir uma nova senha de app. |
| A-20 | H | Oferecer **Enviar teste** para o e-mail do administrador. Exibir se o envio está desativado, se o Gmail aceitou a mensagem ou se houve falha. Uma falha no envio não desfaz a operação local. |
| A-21 | P | Começar pelo aviso de troca de senha solicitada pela administração. Orientar o destinatário a abrir o ALECE pelo caminho habitual. Não enviar senhas, códigos, saldos, extratos ou anexos financeiros. |

**Configuração técnica.** Usar `smtp.gmail.com` na porta `465` com TLS desde a conexão e validação do certificado. Proteger a senha de app com criptografia e manter a chave separada do banco. Após salvar, exibir apenas se a credencial está configurada. A [senha de app do Google](https://support.google.com/accounts/answer/185833?hl=pt-BR) depende da verificação em duas etapas e da disponibilidade do recurso na conta. Consulte a [documentação SMTP do Gmail](https://developers.google.com/workspace/gmail/imap/imap-smtp).

**Implementação das regras.** Login, códigos de recuperação, permissões por perfil e envio SMTP opcional estão implementados em `internal/identity`, `internal/storage/sqlite/identity.go` e `internal/httpapi`. Ver também [Segurança e privacidade](padroes.md#segurança-e-privacidade).

## Ciclo mensal

A competência é o mês a que a operação pertence. A data efetiva do movimento, o vencimento e o horário em que o sistema recebeu o registro ficam em campos separados.

| ID | Estado | Comportamento e aceite |
| --- | --- | --- |
| F-M01 | C | Abrir a Visão geral na competência atual do perfil. Mudar de contexto atualiza o resumo inteiro sem misturar titulares. |
| F-M02 | C | Cadastrar e editar a agenda de cada fonte de renda, inclusive dia fixo, 5º dia útil e única. Quando uma renda for registrada com data futura, ativar automaticamente uma fonte agendada a partir daquela data sem creditar o saldo antes da hora. Na data configurada ou depois dela, exibir pop-up automático ao abrir o `alece` para confirmar ou pular o recebimento do mês. |
| F-M03 | C | Registrar renda por competência. Uma confirmação informa perfil, fonte, valor, data efetiva e conta de destino. A entrada aparece uma vez em Movimentações. |
| F-M04 | C | Recalcular valores e percentuais ao alterar renda ou compromissos. O recálculo não cria pagamento, crédito nem aplicação. |
| F-M05 | H | Classificar previsíveis em essenciais, estratégicas e discricionárias. Registrar imprevisíveis no mês do fato, preservando a finalidade quando conhecida. |
| F-M06 | H | Separar reserva, desenvolvimento pessoal e profissional, aquisição patrimonial e consumo planejado. Distinguir aporte do mês de posição acumulada. |
| F-M07 | C | Cadastrar recorrência com perfil, nome, valor previsto, dia, finalidade, vigência e meio de pagamento. Uma assinatura no cartão deve gerar uma única ocorrência no mês. |
| F-M08 | C | Cadastrar contas, saldos e cartões. Para o crédito, propõe-se registrar emissor, nome de exibição, fechamento, vencimento e conta habitual de pagamento. Permitir usar esses cadastros nas operações. |
| F-M09 | H | Sugerir à reserva apenas o menor valor entre excedente disponível e faltante da meta. Ratear a sobra pelos pesos. Sem recursos livres, sugerir zero. |
| F-M10 | P | Aceitar várias fontes, inclusive renda variável e recebimento parcial. Sinalizar pendências. Uma segunda confirmação com a mesma chave não cria outro crédito. |
| F-M11 | P | Considerar o calendário da fonte pagadora. Se a aplicação estiver desligada, recuperar o aviso na próxima abertura, uma única vez. |
| F-M12 | P | Separar compra no crédito, obrigação e liquidação. Compra de R$ 100 e quitação da fatura correspondem a R$ 100 de consumo. |
| F-M13 | H | Permitir pagamento por uma ou mais contas do mesmo perfil. Exigir valores conhecidos e suficientes. Registrar todas as parcelas e vínculos de uma vez ou cancelar tudo. |
| F-M14 | P | Consultar períodos anteriores sem zerar o patrimônio, transportar renda como recebida ou alterar a competência dos eventos. |
| F-M15 | P | Separar previsão e realização. Mostrar déficit, percentual acima de 100% e cobertura parcial. Se a renda for zero ou desconhecida, não calcular participação percentual. |
| F-M16 | P | Versionar recorrências por vigência. Mudar o preço em janeiro não altera o valor já pago em dezembro. |

### Dados mínimos dos cadastros

| Registro | Campos e restrições propostas |
| --- | --- |
| Fonte de renda | Nome, perfil, regra de recebimento, valor esperado opcional, conta de destino e vigência. Permitir valor realizado diferente do previsto. |
| Conta ou local | Nome, tipo, titular, instituição quando aplicável, moeda, saldo inicial e data de referência. Arquivar bloqueia novas operações e preserva as anteriores. |
| Cartão | Apelido, instituição, perfil, modalidade e conta associada. Últimos quatro dígitos opcionais. Não armazenar número completo, CVV, senha nem credenciais do banco. No débito, identificar a conta debitada. |
| Despesa imprevista | Pedir nome e valor. Usar o perfil e a data do contexto, com correção explícita. Na importação, respeitar a data de origem. Se já houve pagamento, exigir estorno antes de excluir ou mudar o fato financeiro. |
| Pagamento | Vincular ocorrência, data, titular, autor e parcelas por origem. Não permitir editar uma única parcela liquidada à margem do grupo. |

### Regras que afetam o cálculo

- **Renda.** Uma agenda gera um lembrete. O usuário pode informar zero, corrigir uma previsão ou remover a agenda sem apagar recebimentos anteriores. Um pagamento atrasado conserva competência e data de recebimento.
- **Vencimentos.** Aceitar dias de 1 a 31. Para dia inexistente, a proposta é usar o último dia do mês. A ocorrência de fevereiro não muda o dia do modelo de março. Sábados, feriados e exceções do pagador ainda precisam de política explícita.
- **Quitação.** O valor em aberto resulta das parcelas válidas menos os estornos vinculados. Exibir pendente, parcial ou pago. A cobertura integral exige soma exata das origens. Um pagamento parcial só pode ocorrer como ação identificada.
- **Estorno.** Desmarcar uma linha paga deve pedir confirmação. Criar um evento inverso por origem, manter o original e reabrir somente o saldo devido. Se a reversão integral for inviável, interromper antes da primeira escrita.
- **Objetivos.** Criar a reserva padrão de nove meses por perfil. Permitir editar a cobertura e cadastrar metas por categoria com prioridade de 1 a 3. Mostrar progresso, saldo suficiente e prazo estimado conforme o histórico de aportes.
- **Investimentos.** Agrupar aportes por nome, instituição e categoria, com histórico expansível e posição acumulada por mês. Registrar nome, instituição, categoria, data, aplicado, valor líquido e meta opcional. Aplicação, resgate e avaliação são eventos diferentes. Não criar uma posição real em silêncio para satisfazer uma sugestão.
- **Rateio.** A proposta herdada aceita pesos de 0 a 1.000, inicialmente 1:1:1. Usar maiores restos em centavos e desempate por ordem estável. Se todos forem zero, manter a sobra sem alocação. Não sugerir novamente um aporte já realizado.
- **Reserva.** Usar a política registrada no perfil. A fórmula de referência e a divergência do legado estão em [Meta e cobertura](conceitos.md#meta-e-cobertura). Evitar combinar as duas bases de cálculo.

## Importação e relatórios

| ID | Estado | Comportamento e aceite |
| --- | --- | --- |
| F-C01 | C | Em Saldos, aceitar Conta bancária, Dinheiro em espécie e Outros. Criar 25 locais nomeados no mesmo perfil sem bloqueio artificial. |
| F-C02 | C | Reunir movimentos manuais, extratos e faturas. Mostrar descrição, instituição ou local, valor, data, instrumento e origem. Filtrar por período e titular. |
| F-C03 | C | Importar extratos e faturas em PDF, planilhas e formatos bancários. Identificar quais layouts são compatíveis e explicar as rejeições. |
| F-C04 | C | Exibir relatório mensal e semanal na tela inicial. O total deve conferir com os eventos da seleção, sem somar duas vezes um movimento conciliado. |
| F-C05 | C | Vincular automaticamente cobranças recorrentes com evidência inequívoca por nome, valor, data e contexto. Mostrar o vínculo criado e sua justificativa. |
| F-C06 | P | Se dois candidatos forem plausíveis, solicitar revisão. Não escolher apenas porque o valor coincide. |
| F-C07 | H | Preservar a origem do dado e detectar arquivos repetidos. Reimportar o mesmo arquivo não gera efeitos. Duas compras legítimas de mesmo valor continuam distintas. |
| F-C08 | P | Conciliar as duas pontas de uma transferência e separar compra, fatura e pagamento. Verificar caixa, dívida e consumo individualmente. |
| F-C09 | P | Comparar o saldo informado com o calculado na mesma data. Exibir a diferença. Um ajuste exige motivo e autoria. |
| F-C10 | P | Informar período coberto, última atualização, fontes ausentes e linhas não validadas. Marcar o total como parcial quando faltar cobertura. |
| F-C11 | P | Processar arquivos localmente, sem envio a terceiros nem execução de macros. Documentos e candidatos ficam restritos ao perfil autorizado. |
| F-C12 | P | Desvincular uma evidência sem apagar o pagamento manual. Se o lote tiver criado um evento, oferecer estorno rastreável conforme suas dependências. |

### Leitura automática

| ID | Estado | Comportamento e aceite |
| --- | --- | --- |
| F-C13 | C | Arrastar o documento ou usar o seletor de arquivos do sistema no aplicativo e no navegador. A mesma entrada produz a mesma prévia nos dois caminhos. |
| F-C14 | C | Identificar o formato, reconhecer o layout e converter as linhas de extratos e faturas compatíveis em movimentações propostas. Em um layout conhecido, dispensar o mapeamento manual das colunas. |
| F-C15 | P | Quando faltarem campos ou houver ambiguidade, destacar a linha ou página e permitir corrigir só o que estiver pendente. Guardar um mapeamento confirmado para reutilização na mesma instituição, tipo e versão de layout. Invalidá-lo se a estrutura mudar. |
| F-C16 | P | Comparar o total calculado com os valores de controle disponíveis. Expor a diferença e o motivo. Impedir que uma leitura incompleta seja confirmada como completa. Cancelamento ou falha do leitor não altera os saldos. |

Os casos do [leitor CSV](stacks.md#o-que-o-leitor-atual-fez-no-teste) se repetem em cada versão e nos dois modos de execução. A [prévia](design.md#importar-extrato-ou-fatura) guarda a origem de cada valor.

### Contrato do lote

1. Usar o perfil ativo. Sugerir conta ou cartão quando a origem for reconhecível e pedir confirmação se houver dúvida. Conferir tamanho e formato real. Gerar identificador do lote e hash do arquivo.
2. Preservar a descrição original, a referência de linha ou página e os valores de origem. Normalizar textos em campo separado para a busca. Guardar valor, moeda, sinal, data e identificador externo quando existir.
3. Procurar uma operação já registrada antes de criar outra. Usar o identificador no escopo da instituição e da conta. Sem identificador estável, comparar evidências independentes e exigir correspondência de um para um.
4. Mostrar a prévia com itens novos, vinculados, já existentes, ambíguos, não classificados e rejeitados. Não interpretar automaticamente uma compra desconhecida como imprevisível.
5. Gravar as linhas aceitas em transação. A mesma confirmação repetida devolve o resultado anterior. A prévia, uma falha de leitura ou o cancelamento não podem debitar a conta.
6. Permitir abrir a origem de cada item e conferir o relatório do lote. Um movimento confirmado, mas ainda sem categoria, conta nos totais identificados como tal.

| Entrada | Tratamento previsto |
| --- | --- |
| OFX ou QFX | Interpretar a variante suportada, as datas e o identificador bancário. Validar por instituição. |
| CSV ou TSV | Escolher codificação, separador, sinal, colunas e convenção decimal. Mostrar amostra antes de confirmar. |
| XLSX, ODS e XLS | Priorizar XLSX. Ler dados sem executar fórmulas ou macros. Validar as demais variantes antes de oferecê-las. |
| PDF textual | Reconhecer o layout, distinguir linhas da fatura de subtotais, saldo inicial e total a pagar. |
| PDF digitalizado | OCR local é uma possibilidade futura. Se a leitura não for confiável, pedir conferência ou rejeitar o documento. |

Aceitar a extensão não significa aceitar qualquer banco. Cada adaptador pede exemplo anonimizado, caso de borda e uma versão conhecida do layout.

### Conferência do relatório

Renda prevista e recebida ficam separadas. O mesmo vale para despesa prevista e realizada, aplicação sugerida e confirmada, fatura, vencimento, ajuste de saldo e resultado do período. Abrir um total mostra as operações que o formam. Períodos só se comparam quando a cobertura é equivalente. Relatório por competência e fluxo por liquidação dizem qual data estão usando.

## Navegação e filtros

**Revisão de 18/12/2026.** O wireframe do FigCraft passou a orientar a composição no desktop. A especificação anterior pedia uma barra horizontal fixa. A distribuição abaixo mantém as funções e propõe a posição conforme a largura, ainda sujeita à validação visual. Tela de protótipo não aprova mudança de regra financeira.

| ID | Estado | Comportamento e aceite |
| --- | --- | --- |
| F-U01 | P | Manter apenas Visão geral, Despesas, Investimentos e Movimentações na navegação principal. Em telas compactas, conservar os mesmos quatro destinos no menu. |
| F-U02 | C | Após autenticação e seleção de perfil válido, abrir a Visão geral no mês atual. |
| F-U03 | C | Abrir Saldos por Visão geral → Ver saldos. Exibir nome, categoria, saldo e histórico dos locais autorizados. |
| F-U04 | C | Em **Configurações → Conta**, oferecer edição **inline** (sem popup) dos próprios dados pessoais, alteração de senha em bloco separado, códigos de recuperação e **foto de perfil opcional** (PNG/JPEG até 5 MB, sanitizada e armazenada localmente, com remoção e fallback de iniciais). *Revisão de 22/12/2026: revogada a restrição anterior contra envio de foto.* |
| F-U05 | C | Manter a identidade do ALECE, a hierarquia dos valores e os estados dos componentes em claro e escuro, com o mesmo conjunto de ícones e a mesma fonte. |
| F-U06 | P | Acessar faturas por Movimentações, recorrências por Despesas e Configurações pelo menu da conta. Não criar itens de navegação principal para Saldos ou Cartões. |
| F-U07 | P | Verificar a janela de 320 a 1.920 px CSS e em tela dividida. Testar retrato, paisagem, zoom e teclado virtual. Nenhuma ação essencial pode ficar inacessível. |
| F-U08 | P | Separar cartões e faturas das disponibilidades em Saldos. O limite de crédito nunca aumenta o saldo bancário. |
| F-U09 | C | No modo amplo, exibir apenas o símbolo da marca ALECE centralizado no topo da lateral (sem texto `"ALECE Finanças pessoais"` ao lado), os destinos principais sem bolinha indicadora no item ativo e, no rodapé, somente os dois menus em popover (**Perfis** e **Usuário**), sem rótulo `"Sem perfil"` nem botão `"Sair"` solto. No compacto, preservar a identificação do perfil e a possibilidade de voltar à Visão geral. |
| F-U10 | C | Manter o seletor financeiro exclusivamente no menu **Perfis** da barra lateral (sem repetir seletor de perfil nem botão **`+ Perfil`** no cabeçalho das páginas). A troca de perfil não muda o usuário autenticado. |
| F-U11 | C | Em Investimentos, reunir **Novo investimento** e **Novo objetivo** no diálogo **Novo**, com destaque visual claro no botão selecionado (`aria-pressed="true"`) e botão de envio **Salvar**. Incluir **Desenvolvimento pessoal e profissional** nas categorias de investimentos e objetivos; nunca permitir criar objetivo na categoria **Reserva de emergência** (reservada à cobertura emergencial automática). Manter os títulos sem competência e os nomes por extenso. Em Despesas e Investimentos, selecionar a competência pelo gráfico anual, sem duplicar o filtro no cabeçalho. Nos demais painéis financeiros, usar um único seletor de competência. |
| F-U12 | C | Consultar renda, análise, planejamento e relatório da competência escolhida. Dezembro de anos diferentes não pode compartilhar totais. |
| F-U13 | P | Preservar o perfil ao trocar de módulo. Revalidar o acesso no servidor e descartar respostas atrasadas do contexto anterior. |
| F-U14 | P | Manter o mês atual acessível mesmo vazio. Oferecer seleção visível e navegação por teclado quando os meses ultrapassarem a largura. |
| F-U15 | P | Exibir a data de corte dos valores históricos. Filtrar nunca cria, paga nem altera lançamentos. |
| F-U16 | C | Permitir alternância mensal e semanal. Identificar a semana por ordinal, mês e ano e mostrar o intervalo completo. |
| F-U17 | C | Usar linguagem direta e controles compreensíveis por pessoas de 16 a 80 anos ou mais, sem exigir conhecimento financeiro especializado. |
| F-U18 | P | Avaliar semanas financeiras nos blocos 1–7, 8–14, 15–21, 22–28 e 29 até o fim. Dezembro tem cinco blocos. Fevereiro com 28 dias tem quatro. |
| F-U19 | P | Ao trocar o intervalo, conservar perfil e mês. Marcar períodos incompletos e futuros. Não dividir o orçamento mensal pelo número de semanas. |
| F-U20 | P | Testar com teclado, leitor de tela, zoom e toque. Verificar se o usuário entende a diferença entre saldo atual e projetado. |

## Interface adaptável e acessibilidade

O requisito confirmado diz o resultado esperado. [Design](design.md) registra medida, família e componente propostos. [Padrões](padroes.md#componentes-da-interface) orienta o desenvolvimento e os testes.

| ID | Estado | Critério de aceite |
| --- | --- | --- |
| F-U21 | C | No acesso pelo servidor, consultar, cadastrar, pagar, importar e administrar os perfis autorizados em celular, tablet e computador. Em janela estreita, reorganizar as tarefas sem perder ações, contexto ou permissões. |
| F-U22 | C | Manter uma única família gratuita e de código aberto para os ícones funcionais. Usar somente SVGs vetoriais com o mesmo estilo, proporção, traço, alinhamento e resposta aos estados nos dois temas. |
| F-U23 | C | Distribuir com a aplicação uma fonte livre e legível. Exibir acentos, números, sinais e valores monetários completos no Windows, Linux e nos navegadores móveis. O carregamento não pode depender de fontes externas. |
| F-U24 | C | Aplicar a mesma escala de espaçamento, cantos, posicionamento dos ícones e hierarquia de texto em todas as telas. Componentes equivalentes seguem as mesmas regras nos temas claro e escuro. |
| F-U25 | P | Adotar WCAG 2.2 AA como meta. Percorrer as tarefas sem mouse, com foco visível, ampliação, leitor de tela e alternativa ao arraste. Registrar falhas por tarefa e ambiente. |
| F-U26 | P | Distinguir dica, menu, detalhe, diálogo e página. Clique fora, Escape e Cancelar devem pedir confirmação antes de descartar alterações. Em confirmação modal, conter o foco, permitir cancelar antes de gravar e devolver o foco à origem. Verificar o fluxo também com teclado virtual. |
| F-U27 | P | Comunicar espera, andamento, vazio, falha, reconexão e conclusão. Não deixar o usuário confirmar duas vezes nem interpretar um erro de rede como pagamento recusado. |
| F-U28 | P | Seguir o tema do sistema por padrão e permitir claro ou escuro manual. Testar sem cor, com movimento reduzido e com modo de alto contraste. Conservar os nomes, estados e ações dos componentes. |
| F-U29 | C | Quando o administrador autenticar sem nenhum perfil financeiro cadastrado, exigir a criação obrigatória do primeiro perfil (**nome obrigatório** e **emoji opcional**) antes de abrir a Visão geral. |
| F-U30 | C | No rodapé da lateral, exibir o botão **Perfis** em formato cilíndrico com o emoji (ou ícone) e o nome do perfil ativo e chevron à direita apontando **para a esquerda** quando recolhido e **para cima** quando aberto. Ao clicar, abrir um popover **acima do botão** listando **Todos os perfis**, os perfis cadastrados e **Novo perfil** (somente para administrador). |
| F-U31 | C | No rodapé da lateral, exibir o botão do usuário autenticado (não o rótulo genérico `"Usuário"`) em formato cilíndrico com avatar/iniciais e **nome de exibição**, além de chevron à direita apontando **para a esquerda** quando recolhido e **para cima** quando aberto. Ao clicar, abrir um popover **acima do botão** com **Configurações**, **Ajuda e feedback** (com abas **Ajuda** e **Feedback**, canal de suporte e links para documentação, site e issues do repositório) e **Sair**. |
| F-U32 | C | No desktop, manter a barra lateral **fixa na altura da janela** com **divisão visual** à direita (borda sutil) enquanto apenas a área principal de conteúdo rola verticalmente. Expandir seções internas (ex.: Configurações → E-mail) nunca deve esticar ou deslocar a barra lateral. |
| F-U33 | C | Manter a escala visual e a densidade de desktop proporcionais em telas Full HD (`1920×1080`), usando como referência a proporção do Google Drive e do Google Agenda (barra lateral compacta ~`224 px`, logo `38 px`, fonte base `14 px` e botões/pills compactos ~`36–38 px`). |
| F-U34 | C | Na **Visão geral → Planejamento**, exibir diretamente o gráfico de distribuição da renda total (valor e percentual de cada categoria cadastrada/alocada, separando **Essenciais**, **Estratégicas** e **Discricionárias** quando houver plano revisado), **sem** botão **Ver plano** / **Ocultar plano** e **sem** seção colapsável. Ocultar totalmente categorias zeradas (não exibir nome nem zero); quando não houver dados positivos suficientes, exibir apenas `"Não há dados suficientes para realizar o planejamento."`. |
| F-U35 | C | Na **Visão geral**, no card **Saldos**, posicionar **`Ver saldos`** no canto direito abrindo diretamente o pop-up **Saldos** (com tabela `.table-wrap` de **Local**, **Valor** e **Ações**, e botão **`+ Novo`** que abre formulário sobreposto para cadastrar local e valor). No card **Este mês**, substituir **`Ver despesas`** pelo botão **`+`** que abre **Nova despesa** já com a categoria **Imprevisíveis** (`Unexpected`) selecionada, e exibir tabela dinâmica `.table-wrap` com 4 colunas (**Despesa**, **Periodicidade**, **Valor** e **Pago** com checkbox). Despesas recorrentes (**Essenciais**, **Estratégicas**, **Discricionárias**) aparecem todo mês e resetam o status de pagamento na virada do mês; **Imprevisíveis** aparecem apenas no mês em que foram cadastradas. Marcar o checkbox de uma despesa pendente abre **Pagar despesa** para escolher o saldo de origem e debitar a conta automaticamente. |
| F-U36 | C | Adotar um sistema visual consistente em **três camadas de superfície planas** (sem gradientes agressivos) para claro (`#E4E6E2` / sidebar `#D8DCD6` / cards `#F8F9F7`) e escuro (`#0D1713` / sidebar `#08100D` / cards `#16241D`), com a barra lateral fixa exibindo **cantos esquerdos retos** e **cantos direitos arredondados** (`20 px`). |
| F-U37 | C | Padronizar **dropdowns (`select`)**, **popovers**, **cards** e **modais** em todas as telas com mesma altura, raio de borda, chevron SVG adaptado ao tema, rótulos acima dos campos, botões alinhados à direita nos diálogos e sombras suaves (inspirado em Google Drive, Google Agenda e nas referências visuais aprovadas). |
| F-U38 | C | Na navegação lateral principal, exibir **Visão geral**, **Despesas**, **Investimentos** e **Movimentações** (substituindo **Cartões**). Em **Movimentações**, remover os botões redundantes (**Registrar renda**, **Transferir** e **Faturas** solto), exibir tabela padrão Excel (`.table-wrap`) com filtro de intervalo, **Exportar CSV** e botão **Importar** no cabeçalho que abre um **pop-up em duas etapas** (1: arrastar/escolher arquivo sem `<input type="file">` exposto; 2: ajuste de colunas e prévia/conciliação em tabela `.table-wrap`). |
| F-U39 | C | Na navegação contextual de **Configurações**, manter a ordem fixa **Voltar, Aparência, Conta** e, exclusivamente para administradores, **Contas, Perfis, E-mail, Logs, Backup**. Abrir sempre em **Aparência** por padrão (tema Automático padrão, Claro e Escuro). |
| F-U40 | C | Padronizar as setas de dropdown: recolhido aponta para o texto selecionado; aberto aponta para o sentido da expansão (para cima no popover do rodapé e para baixo em menus descendentes). |
| F-U41 | C | Em **Configurações → Contas** (somente administrador), exibir tabela largura total com divisões por célula, cabeçalhos e colunas alinhados à esquerda, avatar/iniciais, nome, login, e-mail, papel e ações (lápis/lixeira SVG + duplo clique). A própria conta aparece marcada como `Você` com a célula de ações vazia (sem texto "Edite em Conta"). Proteger o último administrador ativo contra rebaixamento ou desativação e usar desativação lógica preservando autoria e histórico. **Padrão global:** todas as tabelas de dados da aplicação (**Objetivos**, **Registro de investimentos**, **Registro de despesas**, **Saldos** e telas de Configurações) seguem exatamente esse mesmo estilo Excel (`.table-wrap`) com divisões por célula, cabeçalho sombreado e alinhamento à esquerda; e botões primários de criação ao lado de um título de seção usam apenas ícone de mais + **`Novo`** (sem repetir o nome da seção, ex.: sem `"Novo usuário"` ou `"Novo perfil"`). |
| F-U42 | C | Em **Configurações → Perfis** (somente administrador), agrupar **Novo perfil**, **Renomear** e **Arquivar** à esquerda; exibir tabela de usuários com acesso, botão **Adicionar usuário** (somente elegíveis não vinculados), modal com níveis **Visualização** ou **Edição** (lápis/duplo clique) e revogação imediata pela lixeira sem excluir conta nem registros financeiros. |
| F-U43 | C | Em **Configurações → E-mail** (somente administrador), renderizar o formulário (remetente Gmail, senha de app e senha atual do administrador) e botões diretamente na tela, sem wrapper colapsável `<details>`. Nunca exibir de volta nem registrar a senha de app. |
| F-U44 | C | Em **Configurações → Logs** (somente administrador), manter trilha de auditoria funcional imutável (append-only com cadeia SHA-256 e triggers SQLite bloqueando `UPDATE`/`DELETE`), sem edição, exclusão ou importação, com filtros por mês, usuário e ação, ordenação por data, paginação, seleção de linhas e exportação `.log` UTF-8, sem nunca gravar senhas, tokens ou códigos. |
| F-U45 | C | Em **Configurações → Backup** (somente administrador), oferecer backup completo `.zip` (snapshot `VACUUM INTO` sem sessões preservando emojis de perfis financeiros em `profiles.emoji` e fotos de perfil em `uploads/avatars/` + `users.avatar_data` BLOB + `config/` + `manifest.json` SHA-256), restauração segura com seletor estilizado, validação de zip-slip/symlinks/hashes/integridade, backup preventivo automático, rollback em falha e invalidação de sessões, além de rotação unificada para todos os backups (automáticos, manuais, preventivos e pré-atualização) mantendo apenas **1 arquivo por dia** (o mais recente do dia) nos **3 dias mais recentes** (máximo de 3 arquivos) e abertura direta da pasta de backups (`C:\Program Files\alece\backups` no Windows Desktop) no Explorer com o arquivo selecionado (`/select,"<caminho>"`). |
| F-U46 | C | O instalador Windows (`build/alece-v1.0.0d.exe`) utiliza **NSIS Modern UI 2 (`packaging/windows/installer.nsi`)**, com textos em Português do Brasil (`PortugueseBR.nsh`) e fluxo completo (Boas-vindas, Manutenção quando já instalado, Pasta de destino padrão `C:\Program Files\alece`, Progresso de instalação e Conclusão com opções **Executar ALECE** e **Criar atalho na área de trabalho**). A pasta de distribuição `build/` mantém exclusivamente os três artefatos finais (`alece-v1.0.0d.exe`, `alece.yaml` e `alece-v1.0.0d.AppImage`), sem arquivos auxiliares ou pastas temporárias. Executa com elevação administrativa (`RequestExecutionLevel admin` + `SetRegView 64`), mantém binários, `backups\` e `logs\` em `C:\Program Files\alece` (com permissão de escrita em `backups\` e `logs\`) e armazena todos os dados em execução do usuário (`data\alece.db`, `uploads\`, `config\` e `temp\`) no padrão Windows **`%LOCALAPPDATA%\alece`**, com migração automática segura e única caso exista banco legado em `C:\Program Files\alece\data` (preservando eventual banco antigo em AppData com sufixo `.old-<timestamp>`). Cria atalho no Menu Iniciar e registra o aplicativo em `HKLM\Software\Microsoft\Windows\CurrentVersion\Uninstall\alece` e `App Paths\alece.exe` para aparecer oficialmente em **Aplicativos instalados** e **Programas e Recursos** do Windows. |
| F-U47 | C | No modo desktop Windows, o `alece` abre diretamente no navegador (`http://127.0.0.1:19761`) e **não** permanece em segundo plano nem na bandeja do sistema. Enquanto houver aba aberta, o navegador envia batimento periódico (`/api/heartbeat` a cada 5 s). Quando nenhuma aba está ativa (fechamento da aba via `/api/bye` ou ausência de atividade no navegador), inicia uma contagem regressiva de **30 segundos**; ao zerar sem retorno de atividade, executa o backup automático `.zip` (seguindo a retenção unificada de 1 por dia nos 3 dias mais recentes em `C:\Program Files\alece\backups`) e encerra o processo completamente, voltando a executar apenas quando aberto novamente pelo atalho da Área de Trabalho ou do Menu Iniciar. Na tela **Entrar**, exibir a caixa **Relembrar meu acesso** marcada por padrão, criando sessão persistente sem prazo curto de 30 dias (renovada automaticamente no navegador até sair manualmente ou trocar de navegador). |
| F-U48 | C | Em **Configurações → Atualização** (somente administrador), detectar automaticamente o cenário de execução (`windows-desktop`, `linux-appimage` ou `docker-nas`), exibir o **check-up silencioso de integridade** (`PRAGMA quick_check`, permissões de escrita e quantidade de backups) e adaptar o fluxo de atualização: no **Windows Desktop**, oferecer atualização automática em segundo plano com backup preventivo e aviso de progresso caso reinicie durante update; no **Linux Desktop (AppImage exclusivo)**, oferecer controle visual completo com link direto para o `.AppImage` visando integração via **GearLever** ou gerenciador de AppImage; no **NAS / Docker (`linux/amd64`)**, exibir a imagem Docker Hub (`caiotomaz/alece:latest`) e instrução de atualização preservando `/data`. Projeto licenciado sob **GNU GPL versão 3 (`GPL-3.0-only`)** com builds limpos sem ofuscação/UPX e cabeçalhos HTTP reforçados (`CSP`, `X-Frame-Options`, `Referrer-Policy`, `Permissions-Policy`). |
| F-U49 | C | Quando o instalador Windows NSIS detectar uma instalação existente, exibir a página de **Manutenção** com **Atualizar ou reinstalar (mantém seus dados e backups)** — criando backup preventivo `.zip` automático em `C:\Program Files\alece\backups` a partir de `%LOCALAPPDATA%\alece` (ou `C:\Program Files\alece\data` se legado) antes de atualizar — ou **Desinstalar ALECE**. No desinstalador (`uninstall.exe`), exibir a caixa **Remover dados do programa** desmarcada por padrão, preservando `%LOCALAPPDATA%\alece`, `backups\` e `logs\` caso o usuário não marque explicitamente a remoção. |
| F-U50 | C | O cliente desktop nativo do ALECE suporta **dois modos de operação** selecionáveis na tela de acesso (**Este computador** vs. **Servidor NAS**): (1) **Modo Local**, com armazenamento local isolado (`%LOCALAPPDATA%\alece` no Windows) e suporte a múltiplos usuários e perfis locais; (2) **Modo NAS / Servidor**, conectando-se à URL de uma instância Docker/NAS via `Authorization: Bearer <token>` com CORS controlado no backend `internal/httpapi`. |
| F-U51 | C | **Aproveitamento total de tela, barra lateral recolhível e tema escuro Grafite + Esmeralda:** ocupar toda a largura útil da janela desktop com padding fluido e `overflow-x: clip`; reservar `<dialog>` modal para formulários curtos e confirmações enquanto fluxos densos de análise/revisão ocupam a área inteira; oferecer barra lateral recolhível (`232 px` ↔ `72 px`) com persistência em `localStorage`; e aplicar tema escuro em superfícies neutras Grafite com acento Esmeralda mantendo o modo claro. |
| F-U52 | C | **Alternância Tabela / Gráfico circular com ranking em Registro de despesas:** botão de ícone quadrado (`36×36 px`) alternando entre **Tabela** e **Gráfico e ranking** (gráfico donut interativo com destaque sincronizado no hover e tabela `.table-wrap` ordenada do maior para o menor valor). |
| F-U53 | C | **Ordenação global em 3 estados, tabela Este mês e Saldo restante consolidados na Visão geral:** ciclo de 3 cliques nos cabeçalhos ordenáveis (padrão → invertida → ordem original), coluna unificada **Valor** na tabela **Este mês** exibindo apenas o saldo em aberto nos grupos parcialmente pagos (sem somar subitens já quitados nem `Ajuda de custo`) e a previsão quando ainda não há lançamento, além de despesas imprevisíveis individuais, garantindo que **Saldo restante** seja exatamente `Saldo atual − soma dos itens não pagos em Este mês`. |
| F-U54 | C | **Linha fixa Imprevisíveis, rodapé Total previsto / Total gasto e consolidação do gráfico de despesas:** manter a linha **Imprevisíveis** sempre fixa na tabela, bloqueando edição/exclusão na linha-mãe (permitindo apenas quitação), exibir o rodapé com **Total previsto** e **Total gasto**, e consolidar o gráfico **Total de despesas** (e cards de categoria/Visão geral) usando o gasto atual quando houver registro (`> 0`) e o previsto apenas quando zerado, sem somar ambos em duplicidade. |
| F-U55 | C | **Reorganização da etapa Nova análise e seletor de fonte (extrato vs. fatura):** posicionar o seletor padrão de fonte (**Automático**, **Extrato bancário**, **Fatura de cartão**) e o campo opcional de senha abaixo da área de seleção e acima da fila de arquivos, exibindo os arquivos em tabela padrão `.table-wrap` com cabeçalho fixo (`#`, `Arquivo`, `Fonte`, `Formato`, `Tamanho` e `Ações`), além de filtro por fonte na revisão e ajuste por arquivo em **Ver resumo por arquivo**, mantendo entradas positivas (`Ajuda de custo`) fora da aba **Despesas**. |
| F-U56 | C | **Sinal obrigatório (`+` / `−`) em valores de Movimentações e Análises:** exibir obrigatoriamente o sinal explícito em todos os valores positivos (`+R$ ...`) e negativos (`−R$ ...`) na tabela **Movimentações**, na exportação CSV e na revisão de lançamentos em **Análises**. |
| F-U57 | C | **Nome da análise por data e hora e busca rápida profunda em Análises:** identificar cada análise salva pela data e hora (`DD/MM/AAAA HH:MM`) e oferecer busca instantânea em tempo real por destino, descrição, banco/arquivo, valor e data com destaque nos subitens. |
| F-U58 | C | **Rascunho automático contínuo em Análises:** salvar automaticamente alterações manuais em cache local (`localStorage`) e no histórico SQLite (`/api/import/analyses/save` como `Rascunho`) com recuperação automática em caso de fechamento inesperado, sem aplicar lançamentos na base financeira antes da confirmação explícita. |
| F-U59 | C | **Rolagem única e padronização visual das tabelas em Análises:** manter rolagem interna única com cabeçalho fixo nas tabelas de **Análises** sem expandir caixas vazias e padronizar ações em linha com botões somente ícone (`.row-actions`). |
| F-U60 | C | **Demarcação visível de grade em todas as tabelas e subtabelas `.table-wrap`:** aplicar token dedicado `--table-line` para bordas horizontais, verticais e externas em todas as tabelas e subtabelas expansíveis nos temas claro e escuro. |
| F-U61 | C | **Estrutura de colunas em Movimentações:** padronizar a tabela **Movimentações** e sua exportação CSV com as 6 colunas ordenáveis `Data`, `Nome`, `Fonte`, `Tipo` (`Despesa`, `Investimentos` ou `Renda`), `Categoria` e `Valor` com sinal obrigatório. |
| F-U62 | C | **Persistência multimonitor da janela desktop, abertura de links externos no navegador padrão e link de Documentação:** salvar e restaurar `config/window_state.json` (posição, tamanho, monitor ativo e estado maximizado/tela cheia com fallback seguro), abrir links externos no navegador padrão do sistema operacional via Wails e exibir acesso direto à documentação oficial no painel de ajuda, login e atualizações. |
| F-U63 | C | **Aba Configurações → Hospedagem (modo servidor/NAS), hardening backend e scripts de build/stacks:** exibir a aba **Hospedagem** somente para administradores em `docker-nas` com URL copiável do servidor e gestão de sessões conectadas (`0026_hosting_sessions.sql`), reforçar `internal/httpapi` (cache de `IdentityRepository`, `http.MaxBytesReader` e proteção CRLF) e padronizar os scripts de build (`packaging/windows/build.ps1`, `packaging/linux/build.sh`) e instalação de stacks (`scripts/instalar-stacks.ps1`, `scripts/instalar-stacks.sh`). |
| F-U64 | C | **Blindagem de formulários, erros amigáveis e interações claras de negação:** validar entradas monetárias BRL em centavos inteiros, datas válidas de calendário (incluindo anos bissextos e virada de ano), limites de texto/parcelas, URL de NAS e proteção contra envio duplo em todos os formulários com feedback inline acessível (`FieldError`, `aria-invalid`, `aria-describedby`), exibindo erros estruturados em português natural (`ErrorCard` com o que aconteceu, causa provável, como resolver e detalhe técnico sanitizado recolhível) e interações explícitas de negação para regras bloqueadas. |
| F-U65 | C | **Arquitetura responsiva mobile touch-first e tablet adaptativo:** no celular (`< 768 px`), substituir a navegação lateral por barra inferior fixa respeitando `env(safe-area-inset-bottom)`, posicionar ações primárias e confirmações na zona de polegar, converter seletores, menus, filtros e diálogos em bottom sheets com alvos mínimos de `44×44 px` e transformar todas as tabelas `.table-wrap` em cards verticais estruturados com zero rolagem horizontal; no tablet (`768–1180 px`), ativar automaticamente o rail lateral compacto expansível (`72 px`) mantendo paridade funcional completa sem depender de hover ou duplo clique. |
| F-U66 | C | **Suporte a PWA instalável com isolamento de dados financeiros:** distribuir `manifest.webmanifest` em `pt-BR` (`display: "standalone"`), ícones PNG oficiais (`192×192`, `512×512`, `maskable` e `apple-touch-icon` `180×180`), `<meta name="theme-color">` dinâmico por tema, respeito às áreas seguras (`safe-area-inset-*`) e Service Worker (`sw.js`) restrito ao navegador web (inativo no cliente desktop Wails), fazendo cache apenas do shell estático com exclusão estrita de `/api/*` e `/healthz` (mantendo `Cache-Control: no-store` na API) e exibindo banner amigável com botão **Tentar reconectar** quando o servidor estiver inacessível. |
| F-U67 | C | **Edição direta de Saldos na Visão geral (Nome e Quantia):** tratar cada saldo listado no card **Saldos** da **Visão geral** como item clicável abrindo diretamente o diálogo **Editar saldo** com duplo clique (`@dblclick.stop`), padronizar os rótulos para **Nome** e **Quantia** e permitir editar tanto o nome quanto a quantia diretamente via ajuste contábil equilibrado no livro-razão (`UpdateAccount` com `balance_cents`). |
| F-U68 | C | **Diálogo dedicado Editar lançamento em Registro de despesas:** ao clicar em **Editar** (lápis ou duplo clique) em um subitem da subtabela expansível de **Registro de despesas**, abrir o formulário **Editar lançamento** (e não **Editar despesa**) com seletor dropdown **Despesa** permitindo mover o lançamento para qualquer despesa cadastrada ou para **Imprevisíveis**, além de editar nome (em Imprevisíveis), data, forma de pagamento e valor em R$. |
| F-U69 | C | **Seletor Situação em Editar despesa e Editar lançamento:** disponibilizar o dropdown **Situação** (**Para pagar**, **Pago**, **Atrasado**) tanto em **Editar despesa** (aplicando à despesa como um todo no mês) quanto em **Editar lançamento** (aplicando individualmente ao lançamento selecionado), efetuando quitação real (`pay`) ao mudar para **Pago**, estorno real (`reverse`) ao sair de **Pago** e persistindo a classificação explícita entre **Para pagar** e **Atrasado** enquanto em aberto. |
| F-U70 | C | **Duplo clique em lançamentos, coluna Observação e detalhes de Ajuda de custo em Editar lançamento:** permitir abrir **Editar despesa** e **Editar lançamento** por duplo clique em qualquer linha editável da tabela e da subtabela de **Registro de despesas**; adicionar a coluna ordenável **Observação** na subtabela de lançamentos exibindo o selo **Ajuda de custo** quando houver cobertura ou abatimento por ajuda de custo; e, ao editar um lançamento com ajuda de custo, ampliar o diálogo **Editar lançamento** exibindo um card dedicado com a origem, data, conta/fonte e valor de cada registro de ajuda de custo aplicado. |
| F-U71 | C | **Preservação do nome próprio do lançamento e propagação ao renomear despesa:** persistir a coluna `description` em `expenses` (migração `0027_expense_description.sql`) para manter o nome individual cadastrado em cada **Lançamento** (ex.: `TIM`, `Vivo`) separado do nome da despesa-mãe; exibir e permitir editar esse nome em **Editar lançamento** (respeitando também alterações de data sem transformar lançamentos `Única` em séries recorrentes); e, ao renomear ou recategorizar uma despesa previsível em **Editar despesa**, propagar automaticamente o novo nome e categoria para todos os lançamentos filhos (`Única`) da competência em diante sem duplicar a despesa. |
| F-U72 | C | **Fonte única de verdade para o seletor Despesa em Lançamentos:** derivar o dropdown **Despesa** em **Novo lançamento** e **Editar lançamento** (`buildExpenseTargetOptions` em `finance.ts`) exclusivamente das despesas ativas da competência atual (`groupedExpenseRows`), sem puxar nomes de despesas excluídas ou renomeadas de meses anteriores via `expenseTrend`, e reajustar reativamente a seleção ativa quando a lista mudar. |
| F-U73 | C | **Restaurar para o modo de fábrica em Backup com senha do administrador:** disponibilizar na aba **Backup** a ação **Restaurar para o modo de fábrica** (`POST /api/backup/factory-reset`), exigindo confirmação explícita com a senha do usuário administrador (`VerifyAdminPassword` com proteção contra força bruta), gerando automaticamente um backup preventivo completo (`.zip`) antes de zerar banco de dados, anexos e configurações com troca atômica e rollback seguro, encerrando todas as sessões e retornando o aplicativo ao estado inicial de criação do administrador. |

## Visão geral

| ID | Estado | Comportamento e aceite |
| --- | --- | --- |
| F-V01 | C | Mostrar em Atual o saldo consolidado dos locais autorizados. O detalhamento individual fica em Saldos. |
| F-V02 | C | Somar no indicador Despesas de Atual apenas as previsíveis vigentes. As imprevisíveis continuam nos relatórios do período. |
| F-V03 | C | Exibir separadamente o acumulado em desenvolvimento, aquisição patrimonial e consumo planejado. |
| F-V04 | C | Mostrar a reserva efetivamente constituída. Uma sugestão de aplicação não aumenta esse valor. |
| F-V05 | C | Exibir progresso da reserva sobre a meta configurada. R$ 8.100 de R$ 13.500 representam 60%. Tratar meta ausente e meta zero. |
| F-V06 | C | Separar Atual da Análise mensal. Consultar um mês anterior não substitui a posição mais recente pela histórica. |
| F-V07 | C | Exibir a última renda mensal informada e sua referência. Não atribuir recebimento ao mês corrente sem confirmação. |
| F-V08 | C | Manter visíveis reserva esperada, reserva atual e progresso, com as relações definidas em Conceitos. |
| F-V09 | C | Em Este mês, usar Nome, Valor e confirmação. Uma linha por categoria com compromisso existente. Incluir aportes fixos e omitir categorias sem cadastro pertinente. |
| F-V10 | C | Confirmar uma categoria registra as operações reais correspondentes em Movimentações. Não criar um único débito genérico sem ligação com os itens. |
| F-V11 | C | Permitir linhas livres. Enter conclui uma edição válida, atualiza a simulação e avança. Oferecer ação equivalente no toque. |
| F-V12 | C | Exibir o saldo final projetado no rodapé, inclusive quando for zero ou negativo. |
| F-V13 | P | Antes da confirmação agrupada, apresentar os itens restantes, a data, os valores e as origens. Cancelar preserva tudo. Indicar estado parcial quando parte dos itens estiver quitada. |
| F-V14 | P | Deduzir apenas o efeito futuro ainda ausente do saldo. O exemplo de R$ 5.000 em [Conceitos](conceitos.md#saldo-final-projetado) deve manter a projeção após o pagamento. |
| F-V15 | P | Enter não gera lançamento. Converter simulação em compromisso exige ação própria. Remover um rascunho não estorna dinheiro. |
| F-V16 | P | Conciliar cada evento real mesmo quando a tela agrupar a categoria. Uma assinatura já paga não se duplica. Duas assinaturas distintas continuam independentes. |
| F-V17 | P | Manter a imprevisível já debitada nos relatórios e no histórico. A proposta é não criar uma segunda linha automática em Este mês. A apresentação continua em aberto. |
| F-V18 | P | Deduzir uma fatura exigível uma vez na projeção. A liquidação reduz o caixa e encerra a obrigação sem repetir a despesa. |

## Integridade e operação

| ID | Condição de aceite |
| --- | --- |
| RNF-01 | Processar BRL em centavos exatos. R$ 0,10 + R$ 0,20 = R$ 0,30. Definir arredondamento para cálculos derivados e rejeitar entradas ambíguas. |
| RNF-02 | Disponibilizar pt-BR, en-US, temas claro e escuro e navegação acessível. Alterar a região muda a apresentação, sem converter moeda nem modificar valores. |
| RNF-03 | Executar o fluxo principal sem telemetria, conexão bancária ou nuvem obrigatória. Nenhum extrato deve sair da instalação para ser interpretado. |
| RNF-04 | Oferecer exportação completa ou filtrada, conforme acesso, para planilhas e Power BI. Documentar colunas, datas, moeda e período. Validar totais e evitar interpretação de conteúdo não confiável como fórmula. |
| RNF-05 | Diferenciar exportação analítica de backup restaurável. Em ambiente vazio, recuperar dados, anexos e configuração necessários e conferir saldos, vínculos, permissões e histórico. |
| RNF-06 | Disponibilizar integração por API com escopo explícito. Exportações e consultas externas obedecem às mesmas restrições do aplicativo. Autenticação e rotas ainda exigem definição. |
| RNF-07 | Instalar em Windows e Linux AMD64 ou como serviço em NAS Linux AMD64. Reiniciar, atualizar e restaurar sem perder a instalação financeira. |
| RNF-08 | Guardar autoria e encadeamento de eventos sem gravar senhas, códigos, tokens ou conteúdo bruto de extratos nos logs. |
| RNF-09 | Conferir consumo de recursos, tempo de abertura e concorrência em máquina modesta. As metas de [desempenho](stacks.md#ensaio-para-decidir-a-migração) são provisórias. |

## Testes de ponta a ponta

| Exemplo | Ação | Resultado esperado |
| --- | --- | --- |
| Duas formas de entrar | Entrar com o nome de usuário e depois com o e-mail da mesma conta, com o envio desligado. | Os dois acessos exibem os mesmos perfis e permissões. |
| Novo perfil | Criar C após cadastrar um administrador e um usuário comum com acesso a A. | O administrador já vê, edita e pode excluir C. O comum não vê C até receber acesso. |
| Acesso revogado | Abrir uma edição de renda em A, retirar a permissão de editar e tentar salvar pela janela e pela API. | Nenhuma gravação. Se Ver continuar ativo, o usuário ainda consulta A. |
| Recuperação sem internet | Gerar seis códigos, redefinir a senha com um deles e repetir a tentativa com o mesmo código. | O login anterior perde a validade, o código usado falha e restam cinco. Os perfis ficam inalterados. |
| Substituição de códigos | Emitir um segundo conjunto enquanto restam cinco do primeiro. | Os cinco antigos deixam de funcionar. Apenas os seis novos podem ser usados. |
| Último código | Redefinir a senha com o sexto código e entrar com a nova senha. | Solicitar um novo conjunto sem exigir acesso ao Gmail. |
| Falha no Gmail | Simular indisponibilidade do remetente durante o envio de um aviso. | Indicar falha de envio. A alteração local permanece válida e a conta continua acessível. |
| Renda pendente | Abrir após o 5º dia útil com renda anterior de R$ 4.000 | Mostrar a referência anterior e pedir atualização. Não criar crédito fictício. |
| Rateio de R$ 120 | Selecionar R$ 70 de uma conta e R$ 50 de outra. Reenviar a mesma confirmação. | Um pagamento, duas origens, R$ 120 de saída. Se a segunda conta falhar, a primeira permanece intacta. |
| Estorno | Reverter o pagamento anterior | Devolver R$ 70 e R$ 50 às origens. Manter os eventos originais e reabrir a obrigação. |
| Uma fatura em dois formatos | Importar CSV com compras de R$ 80 e R$ 40. Depois, importar o PDF da mesma fatura com as duas compras e a linha de total de R$ 120. | R$ 120 de consumo. Não criar despesa pela linha de total. Ligar as duas evidências ou pedir revisão se os vínculos forem incertos. |
| Crédito e débito | Importar duas linhas de mesmo dia e descrição, uma de R$ 120 e outra de -R$ 120, sem ID bancário. | Exibir duas operações com efeito líquido zero. A reimportação não cria outras duas. |
| Extrato sobreposto | Confirmar manualmente uma assinatura de R$ 39,90 e importar dois extratos que a incluem | Um único gasto, com as evidências ligadas. Na dúvida, pedir revisão. |
| Despesa inesperada | Saldo de R$ 1.000, pendências de R$ 300. Conciliar um novo débito de R$ 200. | Saldo R$ 800, projeção R$ 500. Reimportar não muda os valores. |
| Compra a crédito | Saldo de R$ 1.000, compra de R$ 200, fatura no período, nenhuma outra obrigação | Antes de pagar, saldo R$ 1.000 e projeção R$ 800. Depois, ambos R$ 800. Consumo R$ 200. |
| Simulação | Com R$ 80 projetados, digitar R$ 100 em linha livre e pressionar Enter | Simulação de −R$ 20. O saldo real e o histórico permanecem iguais. |
| Mudança de perfil | Solicitar dados do perfil A, mudar para B e receber a resposta atrasada de A | A interface mantém B. Não reapresenta dados do perfil anterior. |
| Semana curta | Abrir fevereiro de 2028 no modelo de blocos proposto | Semana 5 contém apenas 29/02. Nenhum movimento de março entra no relatório. |

## Decisões pendentes

- Rever o limite antigo de cinco perfis ativos por núcleo familiar e definir a divisão de contas compartilhadas. O cadastro de contas por perfil continua sem teto de negócio.
- Definir quais avisos, além do pedido de troca de senha, poderão ser enviados pelo Gmail. Prever como o único administrador poderá recuperar o acesso se perder a senha e todos os códigos.
- Confirmar a convenção de semanas, o calendário do 5º dia útil e o corte histórico das projeções.
- Definir precedência entre aporte fixo e sugestão, tratamento de recebimentos parciais e retenção de simulações.
- Validar o menu lateral do wireframe, a navegação compacta e a apresentação de faturas e despesas imprevisíveis já realizadas.
- Escolher os primeiros bancos e layouts, as tolerâncias de conciliação, a política para parcelas, moedas e retenção dos arquivos.
- Conferir as fórmulas com a planilha original antes de homologá-las. Os wireframes mostram a organização visual e não revelam as fórmulas.

### Correspondência com a numeração inicial

Os antigos RF-01 a RF-06 cobriam acesso, saldo, despesa, importação, exportação e investimento. Hoje isso está em A-01 a A-21, F-C01, F-M05 a F-M08, F-C03 a F-C16, RNF-04 a RNF-06 e F-M09. As regras RN-01 a RN-04 continuam em [conceitos](conceitos.md) e na quitação. Os códigos F-M, F-C, F-U e F-V seguem a matriz funcional.
