#Requires -Version 5.1
<#
.SYNOPSIS
    Línea base reproducible de calidad: go vet + go test -race.
.DESCRIPTION
    Gate de herramientas de verificación, no superficie de producto: no registra
    ningún endpoint, ajuste ni estado. Ejecuta, en orden y desde la raíz del
    repo, `go vet ./...` y `go test -race ./... -count=1`, con comprobación
    explícita de $LASTEXITCODE. Si -race destapa una carrera real, se atiende
    como bug de esta rebanada; no se relaja el gate.

    Nota: `go test -race` requiere CGO_ENABLED=1 y un compilador de C en la
    máquina donde se ejecuta; el binario de producto sigue siendo puro Go sin
    dependencias C.
.EXAMPLE
    powershell -NoProfile -ExecutionPolicy Bypass -File scripts\gates-baseline.ps1
#>
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

# Ejecutar siempre desde la raíz del repo, sin importar el cwd del llamador.
$repoRoot = Split-Path -Parent $PSScriptRoot
Push-Location $repoRoot
try {
    Write-Host '== go vet ./... =='
    go vet ./...
    if ($LASTEXITCODE -ne 0) {
        throw "go vet falló (código $LASTEXITCODE). Revisa el diagnóstico anterior."
    }

    Write-Host '== go test -race ./... -count=1 =='
    go test -race ./... -count=1
    if ($LASTEXITCODE -ne 0) {
        throw "go test -race falló (código $LASTEXITCODE). Revisa el diagnóstico anterior."
    }

    Write-Host 'Gates de línea base correctos.'
}
finally {
    Pop-Location
}
