<#
.SYNOPSIS
Gera instalador AMD64 em NSIS do ALECE com saída resumida (data/hora, spinner e hash SHA-256).
.EXAMPLE
.\packaging\windows\build.ps1 -Python .\.venv\Scripts\python.exe
#>
param(
    [ValidatePattern('^(dev|v?[0-9]+\.[0-9]+\.[0-9]+[a-zA-Z0-9.-]*)$')]
    [string]$Version='v1.0.0d',
    [string]$Python='python',
    [string]$Makensis=''
)
$ErrorActionPreference='Stop'
$root=(Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '../..')).Path
$py=(Get-Command $Python -CommandType Application -ErrorAction SilentlyContinue | Where-Object { $_.Source -notlike '*\WindowsApps\*' } | Select-Object -First 1).Source
if (-not $py) { $py=(Get-Command $Python -CommandType Application -ErrorAction Stop | Select-Object -First 1).Source }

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
    $logOut = Join-Path ([IO.Path]::GetTempPath()) ("alece-step-out-" + [guid]::NewGuid() + ".log")
    $logErr = Join-Path ([IO.Path]::GetTempPath()) ("alece-step-err-" + [guid]::NewGuid() + ".log")
    $frames = @('|', '/', '-', '\')
    $idx = 0
    $interactive = -not [Console]::IsOutputRedirected
    try {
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
    } finally {
        Remove-Item -LiteralPath $logOut,$logErr -Force -ErrorAction SilentlyContinue
    }
}

function Resolve-Makensis([string]$Explicit) {
    if ($Explicit -and (Test-Path -LiteralPath $Explicit)) { return (Resolve-Path -LiteralPath $Explicit).Path }
    $candidates = @(
        (Get-Command makensis -CommandType Application -ErrorAction SilentlyContinue | Select-Object -ExpandProperty Source),
        (Join-Path $env:LOCALAPPDATA 'tauri\NSIS\makensis.exe'),
        (Join-Path $env:LOCALAPPDATA 'tauri\NSIS\Bin\makensis.exe'),
        'C:\Program Files (x86)\NSIS\makensis.exe',
        'C:\Program Files\NSIS\makensis.exe'
    )
    $tauriCache = Join-Path $env:LOCALAPPDATA 'tauri'
    if (Test-Path -LiteralPath $tauriCache) {
        $candidates += (Get-ChildItem -Path $tauriCache -Filter 'makensis.exe' -Recurse -ErrorAction SilentlyContinue | Select-Object -ExpandProperty FullName)
    }
    $found = $candidates | Where-Object { $_ -and (Test-Path -LiteralPath $_) } | Select-Object -First 1
    if (-not $found) {
        throw "makensis.exe (NSIS) não encontrado. Instale via 'winget install NSIS.NSIS' ou execute .\scripts\instalar-stacks.ps1."
    }
    return $found
}

$makensisExe = Resolve-Makensis $Makensis
$goExe = (Get-Command go -CommandType Application -ErrorAction Stop | Select-Object -First 1).Source
$npmExe = (Get-Command npm.cmd -CommandType Application -ErrorAction Stop | Select-Object -First 1).Source
$normalizedVersion = if ($Version -eq 'dev' -or $Version.StartsWith('v')) { $Version } else { "v$Version" }
$numericVersion = if ($normalizedVersion -match '(\d+\.\d+\.\d+)') { "$($Matches[1]).0" } else { '1.0.0.0' }
$work = Join-Path ([IO.Path]::GetTempPath()) ('alece-windows-' + [guid]::NewGuid())
$stage = Join-Path $work 'files'
$payload = Join-Path $root 'cmd/installer/payload.zip'
$buildDir = Join-Path $root 'build'
$target = Join-Path $buildDir "alece-$normalizedVersion.exe"
$nsiScript = Join-Path $PSScriptRoot 'installer.nsi'
$iconPath = Join-Path $root 'assets\alece.ico'
$previous = @($env:GOOS,$env:GOARCH,$env:CGO_ENABLED)
$owned = $false

Push-Location -LiteralPath $root
try {
    if (Test-Path -LiteralPath $payload) { throw 'Já existe payload.zip. Preserve o pacote em uso.' }
    New-Item -ItemType Directory -Path $stage -Force | Out-Null
    New-Item -ItemType Directory -Path $buildDir -Force | Out-Null

    Invoke-AleceStep -Label 'Gerando ícone oficial' -FilePath $goExe -Arguments @('run', '.\tools\gen_icon.go')
    Invoke-AleceStep -Label 'Compilando interface Vue 3' -FilePath $npmExe -Arguments @('--prefix', 'web', 'run', 'build')
    Invoke-AleceStep -Label 'Empacotando importador Python' -FilePath $py -Arguments @('-B', 'tools/build_importer.py', $stage)

    $env:GOOS = 'windows'
    $env:GOARCH = 'amd64'
    $env:CGO_ENABLED = '0'
    $flags = "-H=windowsgui -X alece/internal/updater.CurrentVersion=$normalizedVersion"
    Invoke-AleceStep -Label "Compilando aplicativo desktop ($normalizedVersion)" -FilePath $goExe -Arguments @('build', '-trimpath', '-tags', 'desktop,production', '-ldflags', $flags, '-o', (Join-Path $stage 'alece.exe'), './cmd/desktop')

    Invoke-AleceStep -Label 'Executando teste de fumaça do pacote' -FilePath $py -Arguments @('-B', 'tools/smoke_package.py', (Join-Path $stage 'alece.exe'))

    Copy-Item -LiteralPath assets/alece.ico,LICENSE,docs/assets/inter-license.txt,docs/assets/lucide-license.txt -Destination $stage
    Invoke-AleceStep -Label 'Gerando avisos e licenças de terceiros' -FilePath $py -Arguments @('-B', 'tools/notices.py', $stage)

    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $archive = Join-Path $work 'payload.zip'
    [IO.Compression.ZipFile]::CreateFromDirectory($stage, $archive)
    [IO.File]::Move($archive, $payload)
    $owned = $true
    $previousPython = $env:ALECE_TEST_PYTHON
    try {
        $env:ALECE_TEST_PYTHON = $py
        Invoke-AleceStep -Label 'Validando ciclo de vida do instalador' -FilePath $goExe -Arguments @('test', '-count=1', '-tags', 'installer_payload', '-run', 'TestPackagedLifecycle', './cmd/installer')
    } finally {
        $env:ALECE_TEST_PYTHON = $previousPython
    }

    Invoke-AleceStep -Label "Gerando instalador NSIS ($normalizedVersion)" -FilePath $makensisExe -Arguments @(
        '/V2',
        '/DPRODUCTNAME=ALECE',
        '/DMANUFACTURER=ALECE',
        "/DVERSION=$normalizedVersion",
        "/DVERSIONWITHBUILD=$numericVersion",
        "/DSTAGEDIR=$stage",
        "/DICONPATH=$iconPath",
        "/DOUTFILE=$target",
        $nsiScript
    )

    $hash = (Get-FileHash -LiteralPath $target -Algorithm SHA256).Hash
    Write-Host ""
    Write-Host "$(Get-AleceStamp)  ALECE: Build concluída com sucesso" -ForegroundColor Green
    Write-Host "  Arquivo : $target"
    Write-Host "  SHA-256 : $hash"
} finally {
    if ($owned -and (Test-Path -LiteralPath $payload)) { Remove-Item -LiteralPath $payload -Force }
    if (Test-Path -LiteralPath $work) { Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction SilentlyContinue }
    $env:GOOS,$env:GOARCH,$env:CGO_ENABLED = $previous
    Pop-Location
}
