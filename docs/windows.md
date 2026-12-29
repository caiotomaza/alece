O instalador oficial para Windows (AMD64) é `build/alece-v1.0.0d.exe`, compilado em **NSIS Modern UI 2** (`packaging/windows/installer.nsi` + `packaging/windows/PortugueseBR.nsh`) pela [montagem local](../packaging/windows/build.ps1), que também empacota o leitor local (`alece-importador`) e executa a suíte de validação antes de gerar o executável.

## Instalação e registro no sistema

- O assistente em Português do Brasil apresenta as etapas **Boas-vindas**, **Manutenção** (quando já instalado), **Pasta de destino** (`C:\Program Files\alece`), **Progresso** e **Conclusão** (com opções *Executar ALECE* e *Criar atalho na área de trabalho*).
- Executa com elevação administrativa (`RequestExecutionLevel admin` + `SetRegView 64`), aplica permissões de escrita em `C:\Program Files\alece\backups` e `C:\Program Files\alece\logs`, cria atalho no Menu Iniciar e registra o aplicativo em `HKLM\Software\Microsoft\Windows\CurrentVersion\Uninstall\alece` e `App Paths\alece.exe` para aparecer oficialmente em **Aplicativos instalados** e **Programas e Recursos** do Windows.
- **Organização padrão de pastas no Windows:**
  - **Programa, backups e logs:** `C:\Program Files\alece` (`alece.exe`, `alece-importador\`, `backups\` e `logs\`).
  - **Dados em execução do aplicativo:** `%LOCALAPPDATA%\alece` (`data\alece.db`, `uploads\`, `config\` e `temp\`). Ao atualizar de uma instalação antiga que mantinha `data\` dentro de `C:\Program Files\alece`, o ALECE realiza uma migração automática e segura única para `%LOCALAPPDATA%\alece` (preservando eventual arquivo antigo em `AppData` com sufixo `.old-<timestamp>`).
- Em execução desktop (`cmd/desktop` com Wails v2), o ALECE abre em **janela nativa própria** (WebView2), memoriza automaticamente posição, tamanho, monitor ativo e estado maximizado/tela cheia em `%LOCALAPPDATA%\alece\config\window_state.json`, abre links externos diretamente no navegador padrão do sistema operacional e executa o backup automático ao encerrar (seguindo a retenção unificada de 1 arquivo por dia nos 3 dias mais recentes em `C:\Program Files\alece\backups`). O Service Worker de PWA permanece desativado no runtime desktop Wails para evitar cache paralelo em janela nativa. O aplicativo **não** permanece residente na bandeja do sistema.
- Para preparar o ambiente de compilação no Windows, execute `scripts/instalar-stacks.ps1` e depois `packaging/windows/build.ps1`.

## Manutenção e desinstalação

- Ao executar o instalador sobre uma instalação existente, a tela **Manutenção** oferece **Atualizar ou reinstalar (mantém seus dados e backups)** — encerrando a instância em execução e gerando backup preventivo `.zip` em `C:\Program Files\alece\backups` antes de substituir os binários — ou **Desinstalar ALECE**.
- No desinstalador (`uninstall.exe`), a opção **Remover dados do programa** vem desmarcada por padrão, preservando `%LOCALAPPDATA%\alece`, `backups\` e `logs\` caso o usuário não solicite explicitamente a remoção. Veja também [atualização](atualizacao.md) e [backup](backup.md).
