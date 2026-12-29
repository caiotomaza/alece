O [guia de uso](operacao.md) descreve a instalação disponível. Esta nota apresenta a finalidade do ALECE e o produto planejado.

O ALECE é um aplicativo gratuito e de código aberto para organizar as finanças de uma pessoa ou de uma família. Ele junta contas, dinheiro em espécie, despesas, faturas e investimentos para responder a três perguntas do dia a dia.

- Quanto dinheiro tenho agora?
- Quanto ainda preciso pagar neste mês?
- Depois de pagar as contas, quanto posso reservar para os meus objetivos?

Esta coleção reúne as notas técnicas do ALECE. Serve para situar o projeto e para consultar a regra na hora de programar. Cada nota é um assunto inteiro, com capítulos. Não há pasta por camada: interface, regra e instalação não ganham diretório próprio aqui dentro.

A grafia oficial do projeto é **ALECE**, em homenagem a Alice. O projeto é desenvolvido de forma aberta e recebe contribuições da comunidade.

## Como usar o ALECE

A pessoa instala o ALECE, abre o programa e cadastra a primeira conta sem configurar banco de dados, terminal ou ferramenta de programação.

**No computador**, ela escolhe o sistema, baixa o pacote, instala e abre o ALECE pelo menu de aplicativos. A versão instalada para Windows ou Linux roda exclusivamente naquele sistema operacional, com janela e dados na própria máquina. Depois da instalação, consultar saldo, registrar pagamento e importar arquivo local funciona sem internet.

**No servidor**, a família instala o ALECE uma vez com Docker e entra na mesma base pelo navegador. O alvo prioritário é o ZimaOS. Ubuntu Server e Fedora Server também fazem parte do plano. Cada pessoa entra com as próprias credenciais e só vê os perfis que lhe foram autorizados. Como o acesso acontece pela web, a interface se adapta a qualquer tela — navegador no Windows, Linux, tablet ou celular.

| Ambiente | Experiência prevista |
| --- | --- |
| Windows AMD64 | Abrir o instalador e depois iniciar pelo menu ou atalho. |
| Linux AMD64 | Abrir o AppImage local. A integração ao menu é opcional. |
| Servidor doméstico | Importar o Compose, escolher onde os dados ficarão guardados e acessar o endereço da instalação pelo navegador em qualquer aparelho. |

O download principal leva ao instalador da versão estável. Quem baixa o ZIP da `main` também consegue iniciar a instalação com dois cliques. O instalador pequeno busca o pacote na internet. A diferença entre os dois downloads está em [Distribuição](stacks.md#o-que-a-pessoa-baixa).

As duas edições usam as mesmas telas e as mesmas regras financeiras. Cada instalação tem a própria base. Para consultar os mesmos saldos em mais de um aparelho, a família usa a edição do servidor. Trocar de computador, ou passar os dados para o servidor, exige uma transferência conferida.

## Backup, atualização e logs

Para proteger os dados sem exigir terminal nem ferramenta externa, o núcleo do ALECE já nasce com três rotinas padrão:

- **Backup automático e manual.** No desktop, ao fechar o programa, um processo em segundo plano gera um backup daquele dia dentro da pasta isolada de dados do próprio ALECE, mantendo os **3 dias mais recentes** (ao abrir em um novo dia, o mais antigo é removido quando já houver três). Nas configurações, apenas o **administrador** vê **Exportar e importar** para gerar ou restaurar a base completa, além da opção de **resetar** o ALECE com **duas confirmações** (apagando os registros e mantendo apenas os usuários).
- **Atualização automática.** Como o repositório no GitHub é público, o ALECE verifica a release estável mais recente (`latest`), valida o pacote e aplica a atualização sem alterar nem excluir dados já gravados.
- **Logs por execução.** A cada inicialização, o programa cria um arquivo de log próprio na pasta `logs/` no formato `AAAA-MM-DD-HH-MM.log` e escreve nele até ser fechado. Ao abrir de novo — mesmo no mesmo dia —, um novo arquivo é iniciado com o novo horário.

## Para quem

O ALECE cabe numa pessoa ou numa família: poucos acessos ao mesmo tempo, em computadores de uso comum, inclusive nos mais antigos. Quem administra as contas de um filho cuida desse perfil com o próprio login.

A interface tem de ser compreensível para quem usa planilha há anos e para quem está começando. A faixa de 16 a 80 anos ou mais orienta os testes de usabilidade. Ela não limita quem pode usar o programa.

**Estágio atual.** O código analisado usa Python, Django e PostgreSQL. Os instaladores descritos aqui são requisitos da próxima implementação. A [proposta técnica](stacks.md) explica como chegar a eles e o que precisa ser validado antes de substituir a versão que existe hoje.

## Como o projeto funciona

Imagine uma conta de internet de R$ 120 já prevista no mês. Quando você paga, registra a saída. Quando o extrato chega, o ALECE procura a mesma operação e amarra o comprovante. O gasto continua sendo de R$ 120. A previsão, o pagamento e a linha do extrato são três registros do mesmo compromisso.

O planejamento segue o mesmo cuidado. Uma simulação muda a projeção. Uma confirmação muda o histórico e, se houver movimento de caixa, o saldo. O aplicativo não envia ordem a banco e não aplica dinheiro por conta própria.

Para registrar as compras do mês, arraste um extrato ou uma fatura para o ALECE, ou escolha o arquivo no dispositivo. Ele reconhece o formato, prepara as movimentações e destaca o que pede revisão. A pessoa confere o lote e confirma de uma vez. No computador, o arquivo é lido na máquina. Na versão web, quem lê é o servidor da família. O detalhe está em [como a importação deve funcionar](requisitos.md#leitura-automática).

## Princípios

- **Controle local.** O uso do dia a dia dispensa telemetria, conta em nuvem e envio de documento financeiro a terceiros.
- **Pouco trabalho manual.** Reaproveitar cadastro, sugerir vínculo e pedir revisão quando houver dúvida.
- **Transparência.** Mostrar de onde veio cada total, quais fontes estão incompletas e quando os dados foram atualizados.
- **Recuperação.** Corrigir lançamento, manter backups automáticos e manuais, exportar os dados e restaurar a instalação sem perder o histórico.
- **Planejamento conservador.** Primeiro as obrigações, a proteção financeira e os objetivos que a família definiu.

## Como consultar a documentação

| Nota | Pergunta que responde |
| --- | --- |
| [conceitos](conceitos.md) | Como classificar uma movimentação e calcular o que sobra? |
| [requisitos](requisitos.md) | O que cada função deve fazer e como verificar o resultado? |
| [tecnologias](stacks.md) | Qual tecnologia usar em cada ambiente e como validar a migração? |
| [Padrões de desenvolvimento](padroes.md) | Como organizar o código, proteger as regras financeiras e testar uma mudança? |
| [design](design.md) | Como traduzir os conceitos em identidade visual, navegação e controles? |
| [arquitetura](arquitetura.md) | Como as partes se ligam, onde o programa roda e o que cada máquina instala? |
| [banco](banco.md) | Quais registros existem e como se ligam? |
| [decisões](decisoes.md) | O que já foi escolhido, com contexto e consequência? |

## Origem e manutenção

O [repositório oficial](https://github.com/caiotomaza/alece) distribui o projeto sob a licença **GPL-3.0-only**. A documentação técnica acompanha a evolução da implementação e distingue comportamento atual, requisitos confirmados e propostas em avaliação.

**Convenção de nomes em `docs/`.** Minúsculas, sem acento e sem cedilha, sem prefixo do produto no nome do arquivo. As notas ficam na raiz de `docs/` e as imagens em `docs/assets/`. No texto das notas, adota-se a ortografia padrão do português brasileiro.
