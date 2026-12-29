A árvore de desenvolvimento AMD64 foi exercitada localmente com dados fictícios. As verificações abaixo são da cópia de trabalho e não atestam uma versão publicada. O [histórico de requisitos](../ACEITE.md) acompanha cada critério.

## Verificações da preparação FOSS

| Escopo | Ensaio e resultado |
| --- | --- |
| Go no Windows AMD64 | `go vet ./...` e `go test -count=1 ./...` passaram nos **18 pacotes testáveis (155 funções `Test*`)**, cobrindo invariantes financeiros (idempotência divergente, rollback atômico em pagamento agrupado, transferência sem renda), fronteiras de autorização (comum vs. admin, perfil alheio, sessão bloqueada em NAS), limites de payload (`413`/`415`), integridade de backup/restauração `.zip` e headers/ativos PWA (`manifest.webmanifest`, `sw.js`, ícones PNG, CSP e `no-store` em `/api/*`). |
| Renda | Repetir a mesma chave retorna o recibo original. Outra chave, valor conflitante e ocorrência pulada são rejeitados. Falha induzida na resolução reverte o crédito. |
| Recuperação | Falhas nos quatro movimentos do teste de troca preservaram o usuário e o avatar. A restauração em outra raiz recuperou a foto e invalidou sessões anteriores preservando os saldos exatos. A cópia manual existente foi preservada. |
| Windows | Instalador NSIS Modern UI 2 de desenvolvimento gerado via `packaging/windows/build.ps1` (UTF-8 com BOM). Testes de falha na manutenção, prévia de R$ 12,34 e preservação de dados na desinstalação passaram. O pacote contém o leitor. |
| Linux | AppImage gerado com servidor Linux AMD64 compilado no Windows e leitor Python 3.14 no Arch Linux via WSL. AppRun extraído, login, perfil e prévia de R$ 12,34 passaram fora do checkout. Cinco testes Go no WSL cobriram a raiz dos dados, snapshot, restauração, retenção de backups e o ciclo da renda agendada. |
| NAS | Dois arquivos Compose válidos. Em raiz Linux isolada sob UID e GID 10001, banco em `/data/alece.db`, perfil e R$ 500 persistiram após reinício. Integridade, referências e ZIP automático conferidos nos dois ciclos. |
| Vue, Vitest e E2E multi-resolução | `npm --prefix web run build` (`vue-tsc` + Vite 8), `npm --prefix web test` (**9 arquivos · 40 testes** cobrindo validações, erros detalhados, ordenação em 3 estados, PWA e importação) e `npm --prefix web run test:responsive` (**6 viewports: `360×800`, `390×844`, `768×1024`, `1024×768`, `1280×800`, `1920×1080` × 5 telas = 30 verificações sem overflow horizontal**, bottom nav `< 768 px`, rail tablet, PWA manifest/sw e `theme-color` dinâmico) passaram sem erros. |
| Importador | **51 testes Python** (`unittest` no ambiente virtual do projeto, 0 skips) cobrindo CSV/TSV/CP1252/UTF-16/OFX/XLSX/PDF protegido por senha, detecção de bancos (COMPE/ISPB), isolamento de arquivo corrompido em lote e regras aprendidas com fixtures 100% sintéticas. |
| Documentação | `python tools/check_docs.py` validou links relativos, âncoras e sincronização entre `docs/requisitos.md` e `ACEITE.md` (**158 requisitos**). |
| Automação | actionlint verificou os workflows. A execução hospedada ainda precisa de um commit e de uma tag. |

## Limites

A verificação de corrida com `-race` não foi executada no Go local, configurado com CGO desativado. O Docker Desktop estava parado. O ensaio Linux não executou o Dockerfile, o painel NAS ou a troca de contêiner. Faltam instalação, atualização, desinstalação e reinstalação em máquinas limpas, instalação física do PWA em iOS/Android sob HTTPS no NAS, abertura gráfica do AppImage, testes com leitor de tela, zoom e avaliação independente. A licença do projeto está definida como `GPL-3.0-only`; os inventários SPDX gerados por varredura dos arquivos ainda não substituem a revisão manual completa de todas as bibliotecas transitivas incorporadas pelo PyInstaller ou agrupadas pelo Vite.

## Registro anterior

O registro abaixo pertence a outra revisão. Os hashes e o resultado se aplicam exclusivamente aos arquivos daquela execução.

### Registro de validação do ALECE

Data: 2026-12-22 11:48:26

### Verificacoes executadas com sucesso

- Integridade dos arquivos de entrada.
- Integridade dos modulos Go.
- Arvore de dependencias diretas do frontend.
- TypeScript: verificacao de tipos.
- Frontend: testes automatizados.
- Frontend: compilacao de producao.
- Backend: go vet.
- Backend: suite completa de testes.
- Regressoes de despesas e recorrencias.
- Suite de permissoes incluida nos testes Go.
- Compilacao do servidor.
- Suite E2E no navegador.
- Autenticacao e links institucionais.

### Integridade dos artefatos

- App.vue: F0F56CAAA8FC66891009010EF069F3540D382E11E6BD3721A699D12A14AE936D
- e2e.mjs: 9E02605D5AA7B313BC44C070685C623A4E6ECA67A718F6EBD006C1E368232677
- Executavel: 60EE016CD565ECF2B6D7E9096E6B42F014DC9115874E178074F7C5ABDBB4261F
- Arquivo: alece-final-20261222-114647.exe

### Limites da validacao

- Testes automatizados nao equivalem a auditoria integral de seguranca.
- Aceite visual completo permanece independente.
- Vulnerabilidades conhecidas exigem consulta a bases atualizadas.
- Exclusao indevida da reserva pela API exige teste dedicado.
- Empacotamento Windows, Linux e NAS nao foi validado nesta execucao.
- Executavel anterior e dados reais foram preservados.

### Resultado

APROVADO NAS VERIFICACOES EXECUTADAS.
