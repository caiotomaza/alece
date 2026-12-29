<#
.SYNOPSIS
Recompila a interface e o servidor local do ALECE sem alterar a pasta de dados.
.EXAMPLE
.\tools\rebuild_local.ps1
.EXAMPLE
.\tools\rebuild_local.ps1 -Preview
#>
[CmdletBinding()]
param([switch]$Preview)
$ErrorActionPreference = 'Stop'
$project = Split-Path -Parent $PSScriptRoot
$previousCache = $env:GOMODCACHE
Push-Location -LiteralPath $project
try {
    $output = if ($Preview) { 'alece-preview.exe' } else { 'alece-local.exe' }
    $target = Join-Path $project "build/$output"
    $running = Get-Process -Name ([IO.Path]::GetFileNameWithoutExtension($output)) -ErrorAction SilentlyContinue |
        Where-Object { $_.Path -eq $target }
    if ($running) { throw "Feche o processo $output antes de recompilar. Nenhum processo foi encerrado." }
    if (-not $env:GOMODCACHE -and (Test-Path -LiteralPath '.dependencies/go')) {
        $env:GOMODCACHE = Join-Path $project '.dependencies/go'
    }
    if (-not (Test-Path -LiteralPath 'web/node_modules/.bin/vite.cmd')) {
        npm.cmd --prefix web ci
        if ($LASTEXITCODE) { throw 'Falha ao instalar dependencias da interface.' }
    }
    npm.cmd --prefix web run build
    if ($LASTEXITCODE) { throw 'Falha ao compilar a interface.' }
    New-Item -ItemType Directory -Path build -Force | Out-Null
    go build -o $target ./cmd/server
    if ($LASTEXITCODE) { throw 'Falha ao gerar o executavel.' }
    Write-Output "Executavel atualizado em $target"
} finally {
    $env:GOMODCACHE = $previousCache
    Pop-Location
}
