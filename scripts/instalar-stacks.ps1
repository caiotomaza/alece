<#
.SYNOPSIS
Instala todas as stacks de desenvolvimento necessárias para compilar e testar o ALECE no Windows.
.EXAMPLE
.\scripts\instalar-stacks.ps1
#>
param(
    [switch]$SkipWinget
)
$ErrorActionPreference = 'Stop'
$root = (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '..')).Path

function Get-AleceStamp {
    return (Get-Date).ToString('dd/MM/yyyy HH:mm')
}

function Invoke-AleceStep {
    param(
        [Parameter(Mandatory=$true)][string]$Label,
        [Parameter(Mandatory=$true)][string]$FilePath,
        [string[]]$Arguments = @(),
        [string]$WorkingDirectory = $root
    )
    $stamp = Get-AleceStamp
    $frames = @('|', '/', '-', '\')
    $idx = 0
    $interactive = -not [Console]::IsOutputRedirected

    $psi = New-Object System.Diagnostics.ProcessStartInfo
    $psi.FileName = $FilePath
    $psi.WorkingDirectory = $WorkingDirectory
    $psi.UseShellExecute = $false
    $psi.RedirectStandardOutput = $true
    $psi.RedirectStandardError = $true
    $psi.CreateNoWindow = $true
    if ($Arguments.Count -gt 0) {
        $escaped = foreach ($arg in $Arguments) {
            if ($arg -match '[\s"]') { '"' + ($arg -replace '"', '\"') + '"' } else { $arg }
        }
        $psi.Arguments = ($escaped -join ' ')
    }

    $proc = New-Object System.Diagnostics.Process
    $proc.StartInfo = $psi
    $null = $proc.Start()
    $outTask = $proc.StandardOutput.ReadToEndAsync()
    $errTask = $proc.StandardError.ReadToEndAsync()

    if (-not $interactive) {
        Write-Host "$stamp  ALECE: $Label..."
    }
    while (-not $proc.HasExited) {
        if ($interactive) {
            $ch = $frames[$idx % $frames.Count]
            [Console]::Write("`r$stamp  ALECE: $Label... $ch ")
            $idx++
        }
        Start-Sleep -Milliseconds 120
    }
    $proc.WaitForExit()
    $stdout = $outTask.GetAwaiter().GetResult()
    $stderr = $errTask.GetAwaiter().GetResult()

    if ($proc.ExitCode -eq 0) {
        if ($interactive) {
            [Console]::Write("`r$stamp  ALECE: $Label ")
            Write-Host "[OK]   " -ForegroundColor Green
        } else {
            Write-Host "$stamp  ALECE: $Label [OK]" -ForegroundColor Green
        }
    } else {
        if ($interactive) {
            [Console]::Write("`r$stamp  ALECE: $Label ")
            Write-Host "[ERRO] " -ForegroundColor Red
        } else {
            Write-Host "$stamp  ALECE: $Label [ERRO]" -ForegroundColor Red
        }
        if ($stdout) { Write-Host $stdout.TrimEnd() -ForegroundColor DarkGray }
        if ($stderr) { Write-Host $stderr.TrimEnd() -ForegroundColor Red }
        throw "Falha na etapa: $Label (código $($proc.ExitCode))"
    }
}

function Ensure-WingetPackage([string]$CmdName, [string]$WingetId, [string]$DisplayName) {
    $found = Get-Command $CmdName -CommandType Application -ErrorAction SilentlyContinue | Where-Object { $_.Source -notlike '*\WindowsApps\*' } | Select-Object -First 1
    if ($found) {
        Write-Host "$(Get-AleceStamp)  ALECE: $DisplayName já instalado " -NoNewline
        Write-Host "[OK]" -ForegroundColor Green
        return
    }
    if ($SkipWinget) {
        throw "$DisplayName não encontrado e -SkipWinget foi informado."
    }
    $winget = (Get-Command winget -CommandType Application -ErrorAction Stop | Select-Object -First 1).Source
    Invoke-AleceStep -Label "Instalando $DisplayName via winget" -FilePath $winget -Arguments @(
        'install', '--id', $WingetId, '-e', '--silent', '--accept-package-agreements', '--accept-source-agreements'
    )
}

Push-Location -LiteralPath $root
try {
    Ensure-WingetPackage -CmdName 'go' -WingetId 'GoLang.Go' -DisplayName 'Go'
    Ensure-WingetPackage -CmdName 'node' -WingetId 'OpenJS.NodeJS.LTS' -DisplayName 'Node.js'
    Ensure-WingetPackage -CmdName 'python' -WingetId 'Python.Python.3.12' -DisplayName 'Python 3'

    $nsisFound = (Get-Command makensis -CommandType Application -ErrorAction SilentlyContinue) -or
                 (Test-Path -LiteralPath 'C:\Program Files (x86)\NSIS\makensis.exe') -or
                 (Test-Path -LiteralPath 'C:\Program Files\NSIS\makensis.exe') -or
                 (Test-Path -LiteralPath (Join-Path $env:LOCALAPPDATA 'tauri\NSIS\makensis.exe'))
    if ($nsisFound) {
        Write-Host "$(Get-AleceStamp)  ALECE: NSIS (makensis) já instalado " -NoNewline
        Write-Host "[OK]" -ForegroundColor Green
    } elseif (-not $SkipWinget) {
        $winget = (Get-Command winget -CommandType Application -ErrorAction Stop | Select-Object -First 1).Source
        Invoke-AleceStep -Label 'Instalando NSIS (makensis) via winget' -FilePath $winget -Arguments @(
            'install', '--id', 'NSIS.NSIS', '-e', '--silent', '--accept-package-agreements', '--accept-source-agreements'
        )
    }

    $pyExe = (Get-Command python -CommandType Application -ErrorAction Stop | Where-Object { $_.Source -notlike '*\WindowsApps\*' } | Select-Object -First 1).Source
    $venvDir = Join-Path $root '.venv'
    $venvPy = Join-Path $venvDir 'Scripts\python.exe'
    if (-not (Test-Path -LiteralPath $venvPy)) {
        Invoke-AleceStep -Label 'Criando ambiente virtual Python (.venv)' -FilePath $pyExe -Arguments @('-m', 'venv', $venvDir)
    } else {
        Write-Host "$(Get-AleceStamp)  ALECE: Ambiente virtual Python (.venv) já existe " -NoNewline
        Write-Host "[OK]" -ForegroundColor Green
    }

    Invoke-AleceStep -Label 'Instalando dependências Python do importador' -FilePath $venvPy -Arguments @(
        '-m', 'pip', 'install', '--upgrade', 'pip', 'openpyxl==3.1.5', 'pdfplumber==0.11.11', 'pyinstaller==6.22.3'
    )

    $npmExe = (Get-Command npm.cmd -CommandType Application -ErrorAction Stop | Select-Object -First 1).Source
    Invoke-AleceStep -Label 'Instalando dependências do frontend (web/)' -FilePath $npmExe -Arguments @('--prefix', 'web', 'ci')

    $goExe = (Get-Command go -CommandType Application -ErrorAction Stop | Select-Object -First 1).Source
    Invoke-AleceStep -Label 'Baixando módulos Go do projeto' -FilePath $goExe -Arguments @('mod', 'download')

    Write-Host ""
    Write-Host "$(Get-AleceStamp)  ALECE: Ambiente pronto para build e desenvolvimento" -ForegroundColor Green
    Write-Host "  Para gerar o instalador Windows:"
    Write-Host "  .\packaging\windows\build.ps1 -Python .\.venv\Scripts\python.exe"
} finally {
    Pop-Location
}
