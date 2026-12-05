# ============================================================
#  EspejoSync - Script de prueba local (PowerShell)
#  - Compila espejosync.exe (si Go esta instalado)
#  - Arranca en http://localhost:9091/
#  - Usa datos de prueba aislados (no toca ./data ni espejosync.db)
#  - Crea el admin automaticamente la primera vez via la UI de setup
# ============================================================

param(
    [switch]$Release
)

Set-Location -LiteralPath $PSScriptRoot

$Port    = 9091
$Storage = "./data-test"
$DB      = "./espejosync-test.db"
$Exe     = "espejosync.exe"

Write-Host ""
Write-Host "=== EspejoSync - Prueba local ===" -ForegroundColor Cyan
Write-Host ""

if ($Release) {
    # Target RELEASE: GUI de Windows sin terminal. Solo compila: no abre
    # navegador ni arranca el servidor. La version se inyecta por ldflags
    # sobre las variables ya existentes en internal/server/health.go.
    $goCmd = Get-Command go -ErrorAction SilentlyContinue
    if (-not $goCmd) {
        Write-Host "ERROR: no se encontro 'go' en PATH." -ForegroundColor Red
        exit 1
    }
    $Commit = (& git rev-parse --short HEAD 2>$null)
    if (-not $Commit) { $Commit = "none" }
    $BuildDate = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
    # El plan describe el target como "go build -H windowsgui", pero Go 1.27
    # no acepta -H como flag de go build: -H=windowsgui viaja dentro de
    # -ldflags y produce el mismo exe GUI sin terminal.
    # Las comillas simples protegen el espacio de 'beta 0.1.0' dentro de
    # -ldflags; el shell no parte el valor y Go lo reparte en dos tokens.
    $ldflags = "-s -w -H=windowsgui -X 'espejosync/internal/server.Version=beta 0.1.0' -X espejosync/internal/server.Commit=$Commit -X espejosync/internal/server.BuildDate=$BuildDate"
    Write-Host "=== EspejoSync - Release (GUI sin consola) ===" -ForegroundColor Cyan
    Write-Host "    Version: beta 0.1.0  Commit: $Commit"
    & go build -ldflags $ldflags -o $Exe .
    if ($LASTEXITCODE -ne 0) {
        Write-Host "ERROR: la compilacion release fallo." -ForegroundColor Red
        exit 1
    }
    Write-Host "Listo. Binario release en: $Exe (usa --console para diagnostico)." -ForegroundColor Green
    exit 0
}

# Target DEV (por defecto): consola visible, datos de prueba aislados.
# [1/3] Compilar o reusar binario existente
$goCmd = Get-Command go -ErrorAction SilentlyContinue
if ($goCmd) {
    Write-Host "[1/3] Compilando con Go..." -NoNewline
    & go build -ldflags "-H=windowsgui" -o $Exe . 2>&1 | Out-Null
    if ($LASTEXITCODE -ne 0) {
        Write-Host " ERROR" -ForegroundColor Red
        Write-Host "    La compilacion fallo. Resuelve los errores de 'go build' antes de continuar."
        Read-Host "Pulsa Enter para salir"
        exit 1
    }
    Write-Host " OK" -ForegroundColor Green
}
elseif (Test-Path -LiteralPath $Exe) {
    Write-Host "[1/3] Go no encontrado - se usara el $Exe existente." -ForegroundColor Yellow
}
else {
    Write-Host "[1/3] ERROR: no se encontro 'go' en PATH ni el binario '$Exe'." -ForegroundColor Red
    Write-Host "    Instala Go o pon espejosync.exe en esta carpeta."
    Read-Host "Pulsa Enter para salir"
    exit 1
}

# [2/3] Reset opcional de datos de prueba
Write-Host "[2/3] Datos de prueba en: $Storage (puerto $Port, DB $DB)"
$reset = Read-Host "    resetear datos de prueba? (s/N)"
if ($reset.Trim().ToLower() -eq "s") {
    if (Test-Path -LiteralPath $Storage) { Remove-Item -LiteralPath $Storage -Recurse -Force }
    if (Test-Path -LiteralPath $DB)      { Remove-Item -LiteralPath $DB -Force }
    if (Test-Path -LiteralPath "$DB-wal") { Remove-Item -LiteralPath "$DB-wal" -Force }
    if (Test-Path -LiteralPath "$DB-shm") { Remove-Item -LiteralPath "$DB-shm" -Force }
    Write-Host "    Datos reseteados - empezando de cero." -ForegroundColor Green
}
else {
    Write-Host "    Se conservaran los datos existentes." -ForegroundColor DarkGray
}

# [3/3] Arrancar servidor (proceso hijo, parable con Enter)
Write-Host "[3/3] Arrancando servidor..." -NoNewline
$psi = New-Object System.Diagnostics.ProcessStartInfo
$psi.FileName               = (Resolve-Path -LiteralPath $Exe).Path
$psi.Arguments              = "--host 0.0.0.0 --port $Port --storage $Storage --db $DB"
$psi.UseShellExecute        = $false
$psi.RedirectStandardOutput = $true
$psi.RedirectStandardError  = $true
$psi.CreateNoWindow         = $true
$proc = New-Object System.Diagnostics.Process
$proc.StartInfo = $psi
$null = $proc.Start()

Start-Sleep -Milliseconds 400
if ($proc.HasExited) {
    Write-Host " ERROR" -ForegroundColor Red
    Write-Host "    El servidor cerro inmediatamente. Salida de error:" -ForegroundColor Red
    Write-Host $proc.StandardError.ReadToEnd()
    Read-Host "Pulsa Enter para salir"
    exit 1
}
Write-Host " OK" -ForegroundColor Green

Write-Host ""
Write-Host "    URL:   http://localhost:$Port/" -ForegroundColor Cyan
Write-Host "    Admin: la primera vez, la UI pedira crear la contrasena maestra."
Write-Host ""
Write-Host "    Para parar: pulsa Enter en esta ventana." -ForegroundColor DarkGray
Write-Host " --------------------------------------------------"

# Abrir navegador
Start-Process "http://localhost:$Port/"

# Esperar a que el usuario pulse Enter; entonces parar el servidor limpiamente
[void](Read-Host)
if (-not $proc.HasExited) {
    try { $proc.Kill() } catch {}
    $proc.WaitForExit()
}
Write-Host "Servidor detenido. Adios." -ForegroundColor Cyan
