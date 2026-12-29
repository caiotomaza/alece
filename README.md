<p align="center">
  <img src="docs/assets/alece.svg" alt="Símbolo do ALECE" width="84" height="84">
</p>

<h1 align="center">ALECE</h1>

<p align="center"><strong>Finanças pessoais e familiares, com os dados na sua máquina.</strong></p>

<p align="center">
  <a href="https://caiotomaza.github.io/projetos/alece/">Site do projeto</a> ·
  <a href="https://github.com/caiotomaza/alece/releases">Releases</a> ·
  <a href="docs/README.md">Documentação</a> ·
  <a href="CHANGELOG.md">Novidades</a> ·
  <a href="CONTRIBUTING.md">Contribuir</a>
</p>

Quanto sobra depois de pagar o que vence este mês? O ALECE reúne o saldo das contas, as despesas em aberto e as faturas para você decidir quanto pode reservar. Cada pessoa entra com sua própria conta e vê os perfis financeiros que tem permissão para consultar.

![Visão geral com saldo de R$ 7.295, renda de R$ 4.800 e despesas previsíveis de R$ 1.684,40](docs/assets/painel.png)

[Conheça a carteira de investimentos e os objetivos](docs/design.md#investimentos-e-objetivos)

*Captura da aplicação local com dados fictícios. O saldo inclui R$ 2.495 que já estavam na conta antes da entrada do mês.*

## Começar

**Versão em desenvolvimento.** Esta árvore usa Go, SQLite e Vue. O [projeto anterior em Django](https://github.com/caiotomaza/alece/tree/a62590d2b869d88de211a4a92b6b0cc9e7eb3293) usa PostgreSQL. Ainda não há migração validada entre os dois bancos. Preserve a instalação anterior e experimente esta versão em uma pasta separada.

Os alvos de distribuição são **Windows, Linux e NAS AMD64**. Os pacotes desta árvore estão em preparação. Confira [como instalar](docs/instalacao.md), [como compilar](HANDBOOK.md) e [o que foi validado](docs/validacao.md) antes de usar dados reais.

| Ambiente | Formato | Como funciona |
| --- | --- | --- |
| [Windows](docs/windows.md) | Instalador NSIS (`build/alece-v1.0.0d.exe`) | Assistente Modern UI 2, janela desktop nativa (Wails v2) com memória multimonitor e modo local ou servidor NAS |
| [Linux](docs/linux.md) | AppImage (`build/alece-v1.0.0d.AppImage`) | Janela desktop nativa ou servidor local com integração via GearLever / menu do sistema |
| [NAS](docs/nas.md) | Docker AMD64 (`caiotomaz/alece:latest` + `build/alece.yaml`) | Contêiner na rede doméstica com volume persistente `/data`, painel **Hospedagem** e acesso **PWA instalável** em celular e tablet |

A [matriz de 158 requisitos](ACEITE.md) distingue implementação, testes e pendências. Antes de mudar de versão, [teste a recuperação](docs/backup.md) em outro diretório.

## Do saldo ao planejamento

1. **Visão geral → Saldos.** Cadastre os locais de saldo (ex.: Banco Inter, Itaú, Físico) e o valor inicial. O topo resume **Saldo atual** (*Somatória de todos os saldos*), **Renda** (*Somatória de todas as formas de renda* + indicador *Próx. rendimento*) e **Despesas** (*Somatória de todas as despesas deste mês*), com filtro de competência em `MM/AAAA`.
2. **Este mês e Saldo restante.** Acompanhe as despesas em ordem de vencimento, dê baixa com um clique e veja na linha inferior **`Saldo restante`** quanto sobra se pagar tudo que está em aberto no mês.
3. **Investimentos e Reserva emergencial.** A meta da **Reserva emergencial** soma automaticamente as despesas previsíveis do mês (*Essenciais*, *Estratégicas* e *Discricionárias*) com a média mensal das despesas *Imprevisíveis* nos meses com registro, multiplicando pelos meses de cobertura.
4. **Movimentações e Exportação CSV.** Confira extratos, vincule lançamentos e exporte CSV por intervalo. Para recuperar a instalação completa (incluindo emojis de perfis e fotos de usuário), use o backup `.zip`.

O fluxo financeiro funciona localmente. O leitor de documentos roda sob demanda. O Gmail é opcional e começa desligado. Leia a [política de segurança](SECURITY.md) antes de compartilhar arquivos ou expor o serviço em rede.

## Como o projeto é mantido

O [handbook](HANDBOOK.md) explica quem decide, o que revisar e como preparar uma versão. Os [conceitos financeiros](docs/conceitos.md) dão exemplos dos cálculos. O [mapa da implementação](docs/implementacao.md) mostra onde verificar cada regra no código.

Para relatar um problema, consulte as [issues](https://github.com/caiotomaza/alece/issues) e informe qual ambiente utilizou. Para contribuir com código ou documentação, siga o [guia de contribuição](CONTRIBUTING.md) e o [código de conduta](CODE_OF_CONDUCT.md).

## Licença

Copyright (C) 2026 Caio Tomaz e contribuidores do ALECE.

Distribuído sob a [GNU GPL versão 3](LICENSE) (`GPL-3.0-only`). Consulte os [avisos de terceiros](docs/creditos.md) e o [handbook de distribuição](HANDBOOK.md).
