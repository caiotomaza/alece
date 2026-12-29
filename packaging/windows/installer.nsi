; Instalador oficial do ALECE para Windows (x64) em NSIS Modern UI 2.
; Assistente completo em Português do Brasil com registro oficial
; no sistema Windows (HKLM Uninstall + App Paths + Program Files).

Unicode true
ManifestDPIAware true
ManifestDPIAwareness PerMonitorV2
SetCompressor /SOLID lzma

!include "MUI2.nsh"
!include "FileFunc.nsh"
!include "LogicLib.nsh"
!include "nsDialogs.nsh"
!include "x64.nsh"

!ifndef PRODUCTNAME
  !define PRODUCTNAME "ALECE"
!endif
!ifndef MANUFACTURER
  !define MANUFACTURER "ALECE"
!endif
!ifndef VERSION
  !define VERSION "v1.0.0d"
!endif
!ifndef VERSIONWITHBUILD
  !define VERSIONWITHBUILD "1.0.0.0"
!endif
!ifndef STAGEDIR
  !error "Defina -DSTAGEDIR=<caminho_do_stage>"
!endif
!ifndef ICONPATH
  !error "Defina -DICONPATH=<caminho_do_alece.ico>"
!endif
!ifndef OUTFILE
  !define OUTFILE "alece-v1.0.0d.exe"
!endif

!define HOMEPAGE "https://github.com/caiotomaza/alece"
!define UNINSTKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\alece"
!define APPPATHKEY "Software\Microsoft\Windows\CurrentVersion\App Paths\alece.exe"
!define MAINEXE "alece.exe"

Name "${PRODUCTNAME}"
BrandingText " "
OutFile "${OUTFILE}"
InstallDir "$PROGRAMFILES64\alece"
InstallDirRegKey HKLM "${UNINSTKEY}" "InstallLocation"
RequestExecutionLevel admin

VIProductVersion "${VERSIONWITHBUILD}"
VIAddVersionKey "ProductName" "${PRODUCTNAME}"
VIAddVersionKey "CompanyName" "${MANUFACTURER}"
VIAddVersionKey "FileDescription" "Instalador do ${PRODUCTNAME}"
VIAddVersionKey "LegalCopyright" "GPL-3.0-only - Caio Tomaz e contribuidores do ALECE"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "ProductVersion" "${VERSION}"

; Aparência Modern UI 2
!define MUI_ABORTWARNING
!define MUI_ICON "${ICONPATH}"
!define MUI_UNICON "${ICONPATH}"

; Variáveis de estado
Var ExistingVersion
Var ExistingInstallDir
Var ReinstallDialog
Var ReinstallLabel
Var ReinstallFirstOption
Var ReinstallSecondOption
Var ReinstallChoice
Var DeleteAppDataCheckbox
Var DeleteAppDataChecked
Var InstalledSize
Var InstalledFiles
Var InstalledDirs

; ============================================================================
; Páginas do Instalador
; ============================================================================

; 1. Boas-vindas
!insertmacro MUI_PAGE_WELCOME

; 2. Manutenção (exibida apenas se já houver instalação anterior)
Page custom PageReinstall PageLeaveReinstall

; 3. Escolha da pasta de instalação
Page custom CheckSkipDirectory
!insertmacro MUI_PAGE_DIRECTORY

; 4. Progresso da instalação
!insertmacro MUI_PAGE_INSTFILES

; 5. Conclusão (Executar ALECE + Criar atalho na Área de Trabalho)
!define MUI_FINISHPAGE_NOAUTOCLOSE
!define MUI_FINISHPAGE_RUN
!define MUI_FINISHPAGE_RUN_FUNCTION LaunchAlece
!define MUI_FINISHPAGE_SHOWREADME
!define MUI_FINISHPAGE_SHOWREADME_TEXT "$(createDesktop)"
!define MUI_FINISHPAGE_SHOWREADME_FUNCTION CreateDesktopShortcut
!insertmacro MUI_PAGE_FINISH

; ============================================================================
; Páginas do Desinstalador (com opção explícita de remover dados)
; ============================================================================
!define MUI_PAGE_CUSTOMFUNCTION_SHOW un.ConfirmShow
!define MUI_PAGE_CUSTOMFUNCTION_LEAVE un.ConfirmLeave
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

; Idioma Português do Brasil
!insertmacro MUI_LANGUAGE "PortugueseBR"
!include "PortugueseBR.nsh"

; ============================================================================
; Inicialização
; ============================================================================
Function .onInit
  SetShellVarContext all
  ${If} ${RunningX64}
    SetRegView 64
  ${EndIf}

  StrCpy $ReinstallChoice 1
  StrCpy $ExistingVersion ""
  StrCpy $ExistingInstallDir ""

  ReadRegStr $ExistingVersion HKLM "${UNINSTKEY}" "DisplayVersion"
  ReadRegStr $ExistingInstallDir HKLM "${UNINSTKEY}" "InstallLocation"
  ${If} $ExistingInstallDir != ""
    StrCpy $INSTDIR $ExistingInstallDir
  ${ElseIf} ${FileExists} "$PROGRAMFILES64\alece\${MAINEXE}"
    StrCpy $ExistingInstallDir "$PROGRAMFILES64\alece"
    StrCpy $INSTDIR "$PROGRAMFILES64\alece"
    ${If} $ExistingVersion == ""
      StrCpy $ExistingVersion "instalada"
    ${EndIf}
  ${EndIf}
FunctionEnd

Function un.onInit
  SetShellVarContext all
  ${If} ${RunningX64}
    SetRegView 64
  ${EndIf}
  StrCpy $DeleteAppDataChecked 0
FunctionEnd

; ============================================================================
; Página de Manutenção (quando já instalado)
; ============================================================================
Function PageReinstall
  ${If} $ExistingInstallDir == ""
    Abort
  ${EndIf}

  !insertmacro MUI_HEADER_TEXT "$(alreadyInstalled)" "$(chooseMaintenanceOption)"

  nsDialogs::Create 1018
  Pop $ReinstallDialog
  ${If} $ReinstallDialog == error
    Abort
  ${EndIf}

  ${NSD_CreateLabel} 0 0 100% 30u "$(alreadyInstalledLong)"
  Pop $ReinstallLabel

  ${NSD_CreateRadioButton} 16u 44u 100% 14u "$(addOrReinstall)"
  Pop $ReinstallFirstOption

  ${NSD_CreateRadioButton} 16u 64u 100% 14u "$(uninstallApp)"
  Pop $ReinstallSecondOption

  ${If} $ReinstallChoice == 2
    ${NSD_Check} $ReinstallSecondOption
  ${Else}
    ${NSD_Check} $ReinstallFirstOption
  ${EndIf}

  nsDialogs::Show
FunctionEnd

Function PageLeaveReinstall
  ${NSD_GetState} $ReinstallSecondOption $0
  ${If} $0 == ${BST_CHECKED}
    StrCpy $ReinstallChoice 2
    ${If} ${FileExists} "$ExistingInstallDir\uninstall.exe"
      ExecWait '"$ExistingInstallDir\uninstall.exe" _?=$ExistingInstallDir'
    ${ElseIf} ${FileExists} "$ExistingInstallDir\desinstalador.exe"
      ExecWait '"$ExistingInstallDir\desinstalador.exe" -uninstall'
    ${EndIf}
    Quit
  ${Else}
    StrCpy $ReinstallChoice 1
  ${EndIf}
FunctionEnd

Function CheckSkipDirectory
  ; Página auxiliar vazia: apenas pula se quiser no futuro; por padrão exibe MUI_PAGE_DIRECTORY.
  Abort
FunctionEnd

; ============================================================================
; Ações da Página de Conclusão
; ============================================================================
Function CreateDesktopShortcut
  CreateShortcut "$DESKTOP\alece.lnk" "$INSTDIR\${MAINEXE}" "" "$INSTDIR\alece.ico" 0 SW_SHOWNORMAL "" "ALECE - Finanças pessoais e familiares"
FunctionEnd

Function LaunchAlece
  ; Executa pelo Explorer para abrir no contexto do usuário logado (%LOCALAPPDATA% e navegador)
  Exec '"$WINDIR\explorer.exe" "$INSTDIR\${MAINEXE}"'
FunctionEnd

; ============================================================================
; Seção Principal de Instalação
; ============================================================================
Section "Instalar" SecInstall
  SetShellVarContext all
  ${If} ${RunningX64}
    SetRegView 64
  ${EndIf}

  ; 1. Encerra instância em execução de forma graciosa primeiro
  DetailPrint "$(appRunningClosing)"
  nsExec::ExecToLog 'taskkill /IM ${MAINEXE}'
  Sleep 800
  nsExec::ExecToLog 'taskkill /IM ${MAINEXE} /F'
  Sleep 400

  ; 2. Backup preventivo se já houver banco de dados em %LOCALAPPDATA%\alece ou na pasta legada de instalação
  SetShellVarContext current
  StrCpy $0 "$LOCALAPPDATA\alece"
  SetShellVarContext all
  ${If} ${FileExists} "$INSTDIR\${MAINEXE}"
    ${If} ${FileExists} "$0\data\alece.db"
      DetailPrint "$(creatingBackup)"
      CreateDirectory "$INSTDIR\backups"
      nsExec::ExecToLog '"$INSTDIR\${MAINEXE}" -data-dir "$0" -backup "$INSTDIR\backups\pre-update-${VERSION}.zip"'
    ${ElseIf} ${FileExists} "$INSTDIR\data\alece.db"
      DetailPrint "$(creatingBackup)"
      CreateDirectory "$INSTDIR\backups"
      nsExec::ExecToLog '"$INSTDIR\${MAINEXE}" -data-dir "$INSTDIR" -backup "$INSTDIR\backups\pre-update-${VERSION}.zip"'
    ${EndIf}
  ${EndIf}

  ; 3. Copia os arquivos compilados (preservando backups/, logs/ e eventuais dados legados para migração)
  SetOutPath "$INSTDIR"
  File /r "${STAGEDIR}\*.*"

  ; Remove resquício do desinstalador antigo em Go se existir
  Delete "$INSTDIR\desinstalador.exe"

  ; 4. Garante pastas de backups e logs em Arquivos de Programas com permissão de escrita
  ;    (os dados em execução do usuário — banco, uploads, config e temp — ficam em %LOCALAPPDATA%\alece)
  DetailPrint "$(configuringPermissions)"
  CreateDirectory "$INSTDIR\backups"
  CreateDirectory "$INSTDIR\logs"

  nsExec::ExecToLog 'icacls "$INSTDIR\backups" /grant *S-1-5-32-545:(OI)(CI)M /T /Q'
  nsExec::ExecToLog 'icacls "$INSTDIR\logs" /grant *S-1-5-32-545:(OI)(CI)M /T /Q'

  ; Se houver pasta legada data/ de versão anterior, mantém permissão para migração automática ao abrir
  ${If} ${FileExists} "$INSTDIR\data\*.*"
    nsExec::ExecToLog 'icacls "$INSTDIR\data" /grant *S-1-5-32-545:(OI)(CI)M /T /Q'
  ${EndIf}

  ; 5. Gera o desinstalador oficial
  WriteUninstaller "$INSTDIR\uninstall.exe"

  ; 6. Registro completo no Windows (Programas e Recursos + Aplicativos Instalados + App Paths)
  DetailPrint "$(registeringSystem)"
  WriteRegStr HKLM "${UNINSTKEY}" "DisplayName" "${PRODUCTNAME}"
  WriteRegStr HKLM "${UNINSTKEY}" "DisplayIcon" "$INSTDIR\alece.ico"
  WriteRegStr HKLM "${UNINSTKEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKLM "${UNINSTKEY}" "Publisher" "${MANUFACTURER}"
  WriteRegStr HKLM "${UNINSTKEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKLM "${UNINSTKEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKLM "${UNINSTKEY}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
  WriteRegStr HKLM "${UNINSTKEY}" "URLInfoAbout" "${HOMEPAGE}"
  WriteRegStr HKLM "${UNINSTKEY}" "URLUpdateInfo" "${HOMEPAGE}/releases"
  WriteRegDWORD HKLM "${UNINSTKEY}" "NoModify" 1
  WriteRegDWORD HKLM "${UNINSTKEY}" "NoRepair" 1

  ${GetSize} "$INSTDIR" "/S=0K" $InstalledSize $InstalledFiles $InstalledDirs
  IntFmt $InstalledSize "0x%08X" $InstalledSize
  WriteRegDWORD HKLM "${UNINSTKEY}" "EstimatedSize" "$InstalledSize"

  ; App Paths (permite abrir via Win+R -> alece e melhora detecção pelo sistema)
  WriteRegStr HKLM "${APPPATHKEY}" "" "$INSTDIR\${MAINEXE}"
  WriteRegStr HKLM "${APPPATHKEY}" "Path" "$INSTDIR"

  ; 7. Atalho no Menu Iniciar
  CreateShortcut "$SMPROGRAMS\alece.lnk" "$INSTDIR\${MAINEXE}" "" "$INSTDIR\alece.ico" 0 SW_SHOWNORMAL "" "ALECE - Finanças pessoais e familiares"

  ; Em modo silencioso (/S), garante também o atalho na área de trabalho
  ${If} ${Silent}
    Call CreateDesktopShortcut
  ${EndIf}
SectionEnd

; ============================================================================
; Confirmação de Desinstalação (checkbox "Remover dados do programa")
; ============================================================================
Function un.ConfirmShow
  FindWindow $0 "#32770" "" $HWNDPARENT
  System::Call 'user32::CreateWindowExW(i 0, w "BUTTON", w "$(deleteAppData)", i ${WS_VISIBLE}|${WS_CHILD}|${WS_TABSTOP}|${BS_AUTOCHECKBOX}, i 12, i 148, i 430, i 24, p $0, p 0, p 0, p 0) p .s'
  Pop $DeleteAppDataCheckbox
  SendMessage $HWNDPARENT ${WM_GETFONT} 0 0 $1
  SendMessage $DeleteAppDataCheckbox ${WM_SETFONT} $1 1
FunctionEnd

Function un.ConfirmLeave
  SendMessage $DeleteAppDataCheckbox ${BM_GETCHECK} 0 0 $0
  ${If} $0 == ${BST_CHECKED}
    StrCpy $DeleteAppDataChecked 1
  ${Else}
    StrCpy $DeleteAppDataChecked 0
  ${EndIf}
FunctionEnd

; ============================================================================
; Seção de Desinstalação
; ============================================================================
Section "Uninstall"
  SetShellVarContext all
  ${If} ${RunningX64}
    SetRegView 64
  ${EndIf}

  nsExec::ExecToLog 'taskkill /IM ${MAINEXE}'
  Sleep 700
  nsExec::ExecToLog 'taskkill /IM ${MAINEXE} /F'
  Sleep 300

  ; Remove binários e licenças
  Delete "$INSTDIR\${MAINEXE}"
  Delete "$INSTDIR\alece.ico"
  Delete "$INSTDIR\LICENSE"
  Delete "$INSTDIR\inter-license.txt"
  Delete "$INSTDIR\lucide-license.txt"
  Delete "$INSTDIR\THIRD-PARTY.txt"
  Delete "$INSTDIR\uninstall.exe"
  Delete "$INSTDIR\desinstalador.exe"
  RMDir /r "$INSTDIR\alece-importador"

  ; Remove dados, backups e logs somente se o usuário marcou explicitamente o checkbox
  ${If} $DeleteAppDataChecked == 1
    RMDir /r "$INSTDIR\backups"
    RMDir /r "$INSTDIR\logs"
    RMDir /r "$INSTDIR\data"
    RMDir /r "$INSTDIR\dados"
    RMDir /r "$INSTDIR\uploads"
    RMDir /r "$INSTDIR\temp"
    RMDir /r "$INSTDIR\config"
    SetShellVarContext current
    RMDir /r "$LOCALAPPDATA\alece"
    SetShellVarContext all
  ${EndIf}

  ; Remove pasta principal somente se estiver vazia
  RMDir "$INSTDIR"

  ; Remove atalhos e registros do Windows
  Delete "$DESKTOP\alece.lnk"
  Delete "$SMPROGRAMS\alece.lnk"
  DeleteRegKey HKLM "${UNINSTKEY}"
  DeleteRegKey HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\ALECE"
  DeleteRegKey HKLM "${APPPATHKEY}"
SectionEnd
