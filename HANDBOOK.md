# Handbook do ALECE

Este guia descreve como manter o projeto. Quem vai usar o aplicativo pode começar pelo [guia de operação](docs/operacao.md). Quem vai propor uma mudança encontra o fluxo de trabalho em [CONTRIBUTING.md](CONTRIBUTING.md).

## Responsabilidades e decisões

| Papel | Decisão que assume | Evidência que deixa |
| --- | --- | --- |
| Responsável pelo produto | Resolve divergências sobre o comportamento esperado e prioridades. | Critério atualizado e motivo da escolha. |
| Pessoa contribuidora | Define o menor recorte que resolve o problema e implementa a mudança. | Caso reproduzível, testes, limitações e documentação. |
| Pessoa revisora | Confere isolamento de perfis, cálculos e compatibilidade com instalações existentes. | Comentário com cenário, impacto e resultado observado. |
| Manutenção | Decide a integração e coordena a distribuição. | Base de integração, resultado da CI, notas de versão e caminho de recuperação. |

Uma pessoa pode exercer mais de um papel. Identifique a autorrevisão como tal. Discussões de produto ficam na issue pública. Detalhes sensíveis seguem a [política de segurança](SECURITY.md). Diante de desacordo, registre a alternativa, um caso concreto e o impacto de cada escolha. A manutenção registra a decisão e a condição que justificaria reabri-la.

## De uma dúvida a uma entrega

1. **Triagem.** Classifique o relato como erro, mudança de comportamento, documentação ou segurança. Identifique a implementação e o sistema operacional. Priorize perda de dados, exposição entre perfis e lançamentos duplicados.
2. **Aceite.** Procure o ID em [requisitos](docs/requisitos.md). Descreva entrada, ação e resultado observável. Para uma regra nova, use um ID livre e preserve os anteriores.
3. **Desenho.** Se a escolha afetar persistência, confiança, distribuição ou contrato público, acrescente uma decisão em [decisoes.md](docs/decisoes.md). Informe contexto, alternativas, escolha, consequências e forma de revisão.
4. **Implementação.** Entregue um caminho utilizável por vez. Um exemplo é cadastrar uma despesa, pagar parte dela e conferir o resultado na tela, na base e no relatório.
5. **Revisão.** Compare o diff com o critério. Registre o que foi executado e o que depende de outra plataforma. Atualize a [matriz](ACEITE.md) e o [changelog](CHANGELOG.md) quando houver impacto correspondente.
6. **Integração.** Confirme a branch de destino, a revisão do último commit e os checks exigidos. Preserve as proteções existentes. Uma integração concluída não implica versão publicada.

## O que bloqueia uma entrega

| Risco | Verificação mínima |
| --- | --- |
| Saldo ou pagamento incorreto | Comparar os centavos antes e depois. Repetir a confirmação, simular falha parcial e estornar. |
| Acesso indevido | Tentar a mesma operação com o titular, um usuário de consulta e outro perfil sem autorização. Revogar o acesso e repetir. |
| Migração incompatível | Aplicar em base vazia e em cópia de versão anterior. Restaurar em outra pasta e conferir autores, saldos, parcelas e vínculos. |
| Extrato interpretado incorretamente | Usar documento sintético com totais conhecidos. Conferir sinal, moeda, datas, duplicidade e rejeição de linha ambígua. |
| Interface inacessível | Percorrer por teclado, conferir foco ao fechar diálogos, zoom, rótulos, estado de erro, temas e larguras de 320 a 1.920 px. |
| Pacote incompleto | Instalar fora do checkout, iniciar sem ferramentas de desenvolvimento, importar uma amostra e reiniciar com dados preservados. |

Uma falha de integridade impede a publicação do fluxo afetado. Se faltar o ambiente para um teste, documente a limitação no pacote e não declare suporte verificado.

## Preparar uma versão

O projeto adota [SemVer](https://semver.org/lang/pt-BR/) para os contratos que oferece ao usuário. Eles incluem CLI, configuração, formato de exportação, recuperação e compatibilidade de dados. Durante a série 0.x, registre incompatibilidades explicitamente e reserve correções de patch para mudanças compatíveis. Valores provisórios nos empacotadores não constituem uma tag oficial.

1. Selecione o commit e confira licença, autoria, dependências, plataformas e instruções de compilação. Remova segredos, cópias pessoais e documentos de teste reais do conjunto de distribuição.
2. Gere os artefatos em ambiente limpo conforme o [guia de operação](docs/operacao.md). Registre versões das ferramentas e arquivos incluídos. Compare a instalação com o código-fonte correspondente.
3. Execute os cenários de instalação, atualização, restauração e desinstalação por plataforma. No Docker, substitua o contêiner sem remover o volume e confira os dados.
4. Separe a seção `Unreleased` por versão e data. Descreva a migração, os riscos, a reversão e as limitações. Garanta que a versão dos pacotes coincida com a tag.
5. Prepare código-fonte correspondente, scripts de build, avisos de terceiros, licença e hashes dos pacotes finais. Um hash permite comparar bytes. A procedência exige uma cadeia de publicação confiável.
6. Com autorização para publicar, disponibilize os arquivos em [Releases](https://github.com/caiotomaza/alece/releases), confira os downloads e atualize o [site](https://caiotomaza.github.io/projetos/alece/). Preserve as versões anteriores.

## Incidentes e reversão

Se uma atualização alterar saldos inesperadamente, interrompa novas escritas na instalação afetada. Preserve a base e registre versão, horário, operação e diferença em dados fictícios equivalentes. Restaure a última cópia conhecida em outro diretório com uma versão compatível. Compare os totais por perfil e trate os lançamentos posteriores à cópia antes de voltar a operar.

Para um defeito em release publicada, indique a versão afetada e publique a correção em uma versão nova. Evite substituir um binário já distribuído mantendo o mesmo nome e número.

## Instalação rápida das stacks de desenvolvimento

Para preparar o ambiente do zero dentro da pasta do repositório (Go, Node.js, Python 3.12+, NSIS no Windows, `.venv` com `openpyxl`, `pdfplumber` e `pyinstaller`, dependências `web/` e módulos Go), execute o script pronto do projeto:

**Windows (PowerShell):**

```powershell
.\scripts\instalar-stacks.ps1
```

**Linux (Bash):**

```bash
bash scripts/instalar-stacks.sh
```

> Os scripts exibem o andamento resumido com data/hora, spinner e `[OK]` por etapa. Quem quiser apenas usar o ALECE sem compilar pode baixar os instaladores prontos em [Releases](https://github.com/caiotomaza/alece/releases).

## Construir candidatos AMD64

### Windows (instalador NSIS + app desktop Wails v2)

No PowerShell, na raiz do repositório, execute a [receita Windows](packaging/windows/build.ps1). Ela gera o ícone, compila a interface Vue 3, empacota o importador Python, compila o aplicativo desktop nativo (`cmd/desktop`, Wails v2), executa `smoke_package.py` e `TestPackagedLifecycle`, e gera o instalador NSIS em `build/alece-<versão>.exe` exibindo o progresso resumido (`DD/MM/AAAA HH:MM  ALECE: ... [OK]`) e o hash SHA-256 final:

```powershell
.\packaging\windows\build.ps1 -Python .\.venv\Scripts\python.exe
```

### Linux (AppImage portátil)

No Linux x86-64, com `appimagetool` disponível no `PATH` (ou via `APPIMAGETOOL`), execute a [receita Linux](packaging/linux/build.sh) para gerar `build/alece-<versão>.AppImage` com o mesmo formato resumido de log e hash SHA-256:

```bash
bash packaging/linux/build.sh
```

Para build cruzado de desenvolvimento, `LINUX_BIN` aponta para um binário Linux AMD64 já compilado e `SKIP_FRONTEND_BUILD=1` reutiliza `web/dist`.

### Servidor / NAS (Docker)

O modo servidor utiliza o mesmo núcleo financeiro e habilita a aba **Configurações → Hospedagem** (para copiar a URL do servidor para clientes Windows/Linux e monitorar/bloquear conexões ativas). Valide os modelos e suba o container:

```bash
docker compose -f docker/compose.yaml config -q
docker compose -f build/alece.yaml config -q
docker compose -f docker/compose.yaml up -d --build
```

Para compilar a imagem AMD64 pronta para publicação:

```bash
docker build --platform linux/amd64 -f docker/Dockerfile -t caiotomaz/alece:latest .
```

## Preparação e publicação

A [automação de candidatos](.github/workflows/release.yml) recebe uma tag selecionada manualmente no formato `vMAJOR.MINOR.PATCH`. Os dois runners conferem a árvore. Windows testa o Edge. Linux gera o AppImage, testa a troca de contêiner em [volume descartável](packaging/docker/test.sh) e prepara o código-fonte, a imagem local e o modelo NAS. Os arquivos e hashes ficam nos artefatos do job. A automação não cria tag, release ou publicação no registro.

Para instalar a imagem exportada sem registro, carregue o arquivo com `docker load` e ajuste `image` e `ALECE_DOCKER_IMAGE` no modelo para a referência local `alece-local:<versão>`. A referência pública só funciona após publicação autorizada. Confirme [procedência e licenças](docs/creditos.md), inventário dos componentes, restauração e revisão independente antes de distribuir.
