#Requires -Version 5.1
<#
.SYNOPSIS
    Línea base y gate completo de fase 24.3.
.DESCRIPTION
    Gate de herramientas de verificación, no superficie de producto: no registra
    ningún endpoint, ajuste ni estado. Ejecuta desde la raíz del repo:

    Línea base (siempre):
      - go vet ./...
      - go test -race ./... -count=1

    Gate completo de fase (-FullPhase):
      - go test ./... -count=1
      - npm test
      - npm --prefix e2e test

    Comprueba $LASTEXITCODE después de cada comando. Si un comando falla, registra
    el código real y lanza error (no silencia, no sustituye por subconjunto, no
    sube timeouts). Si -ReportPath se indica, añade una fila con comando, exit
    code y fecha UTC.

    Nota: `go test -race` requiere CGO_ENABLED=1 y un compilador de C en la
    máquina donde se ejecuta; el binario de producto sigue siendo puro Go sin
    dependencias C.
.EXAMPLE
    powershell -NoProfile -ExecutionPolicy Bypass -File scripts\gates-baseline.ps1
    powershell -NoProfile -ExecutionPolicy Bypass -File scripts\gates-baseline.ps1 -FullPhase -ReportPath .planning/phases/24.3-endurecimiento-de-integridad-y-confianza-inserted/24.3-GATE-REPORT.md
#>
param(
    [switch]$FullPhase,
    [string]$ReportPath = ""
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

function Write-GateReportLine {
    param(
        [string]$Path,
        [string]$Command,
        [int]$ExitCode,
        [string]$Note
    )
    if ([string]::IsNullOrWhiteSpace($Path)) { return }
    $dir = Split-Path -Parent $Path
    if (-not [string]::IsNullOrWhiteSpace($dir) -and -not (Test-Path $dir)) {
        New-Item -ItemType Directory -Force -Path $dir | Out-Null
    }
    if (-not (Test-Path $Path)) {
        @(
            '# 24.3 Gate Report'
            ''
            'Registro de gates de la fase 24.3. Los códigos de salida son reales; un código distinto de cero no se registra como verde.'
            ''
            '| Fecha (UTC) | Comando | Exit code | Resultado | Nota |'
            '|---|---|---:|---|---|'
        ) | Set-Content -Path $Path -Encoding UTF8
    }
    $ts = (Get-Date).ToUniversalTime().ToString('yyyy-MM-ddTHH:mm:ssZ')
    $result = if ($ExitCode -eq 0) { 'PASS' } else { 'FAIL' }
    $safeNote = $Note -replace '\|', '/'
    "| $ts | ``$Command`` | $ExitCode | $result | $safeNote |" | Add-Content -Path $Path -Encoding UTF8
}

function Invoke-GateCommand {
    param(
        [string]$Label,
        [string]$Command,
        [scriptblock]$Action,
        [string]$ReportPath
    )
    Write-Host "== $Label =="
    $failed = $false
    $note = ''
    try {
        & $Action
    } catch {
        $failed = $true
        $note = $_.Exception.Message
    }
    $code = [int]$LASTEXITCODE
    if ($failed -and $code -eq 0) { $code = 1 }
    Write-GateReportLine -Path $ReportPath -Command $Command -ExitCode $code -Note $note
    if ($code -ne 0) {
        throw "$Label falló (código $code). Revisa el diagnóstico anterior."
    }
}

# Ejecutar siempre desde la raíz del repo, sin importar el cwd del llamador.
$repoRoot = Split-Path -Parent $PSScriptRoot
Push-Location $repoRoot
try {
    Invoke-GateCommand -Label 'go vet ./...' -Command 'go vet ./...' -ReportPath $ReportPath -Action {
        go vet ./...
    }
    Invoke-GateCommand -Label 'go test -race ./... -count=1' -Command 'go test -race ./... -count=1' -ReportPath $ReportPath -Action {
        go test -race ./... -count=1
    }

    if ($FullPhase) {
        Invoke-GateCommand -Label 'go test ./... -count=1' -Command 'go test ./... -count=1' -ReportPath $ReportPath -Action {
            go test ./... -count=1
            if ($LASTEXITCODE -ne 0) { throw "go test ./... -count=1 falló (código $LASTEXITCODE)" }
        }
        Invoke-GateCommand -Label 'npm test' -Command 'npm test' -ReportPath $ReportPath -Action {
            npm test
            if ($LASTEXITCODE -ne 0) { throw "npm test falló (código $LASTEXITCODE)" }
        }
        Invoke-GateCommand -Label 'npm --prefix e2e test' -Command 'npm --prefix e2e test' -ReportPath $ReportPath -Action {
            npm --prefix e2e test
            if ($LASTEXITCODE -ne 0) { throw "npm --prefix e2e test falló (código $LASTEXITCODE)" }
        }
    }

    Write-Host 'Gates de línea base correctos.'
}
finally {
    Pop-Location
}

