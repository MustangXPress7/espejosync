# test-port-7000.ps1 - Diagnostico del puerto 7000 (FRPS Control) y conectividad FRP
# Ejecutar en la MAQUINA DEL OWNER (donde corre el relay).
# Uso:  .\test-port-7000.ps1 -Domain tu-dominio.dpdns.org
# Nota: la prueba DEFINITIVA desde Internet se hace fuera de esta red
#       (movil 4G/5G sin WiFi o yougetsignal.com) - ver seccion RESULTADO.

param(
    [string]$Domain = "",
    [int]$Port = 7000,
    [int]$TimeoutMs = 3000
)

$ErrorActionPreference = 'SilentlyContinue'

function Write-Step {
    param([string]$Title, [string]$Status, [string]$Detail = "")
    $color = switch ($Status) {
        'PASS' { 'Green' }
        'FAIL' { 'Red' }
        'NOTE' { 'Yellow' }
        default { 'Cyan' }
    }
    Write-Host ("{0,-5} {1}" -f $Status, $Title) -ForegroundColor $color -NoNewline
    if ($Detail) { Write-Host ("  ({0})" -f $Detail) -ForegroundColor 'DarkGray' }
    else { Write-Host "" }
}

function Test-TCP {
    param([string]$Address, [int]$TcpPort, [int]$Ms = $TimeoutMs)
    $client = New-Object System.Net.Sockets.TcpClient
    try {
        $task = $client.ConnectAsync($Address, $TcpPort)
        if (-not $task.Wait($Ms)) { return $false }
        return $client.Connected
    } catch { return $false }
    finally { $client.Dispose() }
}

function Test-CGNATAddr {
    param([string]$Ip)
    $parsed = $null
    if ([System.Net.IPAddress]::TryParse($Ip, [ref]$parsed)) {
        $b = $parsed.GetAddressBytes()
        if ($b.Length -eq 4 -and $b[0] -eq 100 -and ($b[1] -band 0xC0) -eq 0x40) { return $true }
    }
    return $false
}

Write-Host ("=== Diagnostico FRP puerto {0} ===" -f $Port) -ForegroundColor Cyan
Write-Host ("Fecha: {0:yyyy-MM-dd HH:mm}" -f (Get-Date))
Write-Host ""

# 1. Listener local (frps en esta maquina)
Write-Host "--- 1. Listener local (frps en esta maquina) ---" -ForegroundColor Cyan
$listeners = Get-NetTCPConnection -State Listen -LocalPort $Port -ErrorAction SilentlyContinue |
    Select-Object -Unique LocalAddress, LocalPort, OwningProcess
if ($listeners) {
    foreach ($l in $listeners) {
        $proc = Get-Process -Id $l.OwningProcess -ErrorAction SilentlyContinue
        Write-Step ("frps escuchando en {0}:{1}" -f $l.LocalAddress, $l.LocalPort) 'PASS' ("PID {0} ({1})" -f $l.OwningProcess, $proc.ProcessName)
        if ($l.LocalAddress -notin @('0.0.0.0', '::')) {
            Write-Step ("Bind restringido a {0}" -f $l.LocalAddress) 'NOTE' 'debe ser 0.0.0.0 para acceso externo'
        }
    }
} else {
    Write-Step ("Nada escuchando en {0}" -f $Port) 'FAIL' 'activa el relay en la app (pestana Red > Relay FRPS)'
}

# 2. Listener App UI 9091 (solo informativo)
$ui = Get-NetTCPConnection -State Listen -LocalPort 9091 -ErrorAction SilentlyContinue | Select-Object -First 1
if ($ui) {
    $uiNote = if ($ui.LocalAddress -eq '127.0.0.1') { 'cuidado: solo loopback, las invites con URL publica fallaran' } else { '' }
    Write-Step ("App UI 9091 escuchando en {0}" -f $ui.LocalAddress) 'NOTE' $uiNote
}

# 3. Red local: gateway + IPs + CGNAT
Write-Host ""
Write-Host "--- 2. Red local ---" -ForegroundColor Cyan
$gw = (Get-NetRoute -DestinationPrefix '0.0.0.0/0' -ErrorAction SilentlyContinue |
    Sort-Object RouteMetric | Select-Object -First 1).NextHop
if ($gw) {
    Write-Step ("Gateway: {0}" -f $gw) 'NOTE'
    if (Test-CGNATAddr ([string]$gw)) {
        Write-Step 'Gateway en rango CGNAT (100.64.0.0/10)' 'FAIL' 'ISP con CGNAT: ningun port-forward funcionara sin IP publica'
    }
}
$locals = Get-NetIPAddress -AddressFamily IPv4 -ErrorAction SilentlyContinue |
    Where-Object { $_.IPAddress -notlike '127.*' -and $_.IPAddress -notlike '169.254.*' -and $_.PrefixOrigin -in @('Dhcp', 'Manual') } |
    Select-Object -ExpandProperty IPAddress -Unique
foreach ($lip in $locals) {
    $ok = Test-TCP $lip $Port
    $st = if ($ok) { 'PASS' } else { 'FAIL' }
    Write-Step ("LAN {0}:{1}" -f $lip, $Port) $st
}

# 4. DNS
Write-Host ""
Write-Host "--- 3. DNS ---" -ForegroundColor Cyan
if ($Domain) {
    $base = Resolve-DnsName $Domain -Type A -ErrorAction SilentlyContinue |
        Where-Object { $_.IPAddress } | Select-Object -ExpandProperty IPAddress -Unique
    if ($base) {
        Write-Step ("DNS {0} -> {1}" -f $Domain, ($base -join ', ')) 'PASS'
    } else {
        Write-Step ("DNS {0} no resuelve" -f $Domain) 'FAIL' 'registro A inexistente o DNS roto'
    }
    $rnd = Get-Random -Minimum 1000 -Maximum 9999
    $wild = Resolve-DnsName ("probe-{0}.{1}" -f $rnd, $Domain) -Type A -ErrorAction SilentlyContinue |
        Where-Object { $_.IPAddress }
    if ($wild) {
        Write-Step ("Wildcard *. {0} resuelve" -f $Domain) 'PASS' ("probe-{0} -> {1}" -f $rnd, ($wild.IPAddress -join ', '))
    } else {
        Write-Step ("Wildcard *. {0} NO resuelve" -f $Domain) 'FAIL' 'registro A *.<dominio> inexistente'
    }
} else {
    Write-Step 'Dominio no indicado (-Domain)' 'NOTE' 'las pruebas con dominio se omiten'
}

# 5. IP publica + CGNAT
Write-Host ""
Write-Host "--- 4. IP publica / CGNAT ---" -ForegroundColor Cyan
$publicIP = ""
foreach ($svc in @('https://api.ipify.org', 'https://ifconfig.me/ip', 'https://icanhazip.com')) {
    try {
        $publicIP = (Invoke-RestMethod -Uri $svc -TimeoutSec 5).ToString().Trim()
        if ($publicIP) { break }
    } catch {}
}
if ($publicIP) {
    Write-Step ("IP publica: {0}" -f $publicIP) 'PASS'
    if (Test-CGNATAddr $publicIP) {
        Write-Step 'IP publica en rango CGNAT' 'FAIL' 'tu ISP asigna IPs compartidas (100.64.0.0/10)'
    } elseif ($base) {
        $match = $publicIP -in $base
        $st = if ($match) { 'PASS' } else { 'FAIL' }
        $d = if ($match) { 'DNS coherente con tu IP actual' } else { 'DNS apunta a otra IP: actualizalo o tu IP es dinamica' }
        Write-Step 'Dominio vs IP publica' $st $d
    }
    Write-Step ('COMPARA con la WAN IP del router') 'NOTE' ("si el router muestra otra IP distinta de {0} = CGNAT" -f $publicIP)
} else {
    Write-Step 'No se pudo obtener IP publica' 'FAIL' 'sin acceso a Internet o servicio bloqueado'
}

# 6. Prueba puerto desde esta maquina (hairpin)
Write-Host ""
Write-Host "--- 5. Prueba puerto desde esta maquina ---" -ForegroundColor Cyan
if ($Domain) {
    $ok = Test-TCP $Domain $Port
    $st = if ($ok) { 'PASS' } else { 'FAIL' }
    $note = if ($ok) { 'hairpin: puede ser True aunque desde fuera falle' } else { 'no llega a este host' }
    Write-Step ("TCP {0}:{1}" -f $Domain, $Port) $st $note
}
if ($publicIP) {
    $ok = Test-TCP $publicIP $Port
    $st = if ($ok) { 'PASS' } else { 'FAIL' }
    $note = if ($ok) { 'hairpin: solo prueba el router, no Internet' } else { 'no llega (router/servicio)' }
    Write-Step ("TCP {0}:{1}" -f $publicIP, $Port) $st $note
}

Write-Host ""
Write-Host "=== RESULTADO ===" -ForegroundColor Cyan
Write-Host '1) Listener local en :7000 + LAN True        -> app y firewall en esta maquina OK.'
Write-Host '2) yougetsignal.com o movil 4G sin WiFi       -> la prueba DEFINITIVA desde fuera.'
Write-Host '3) Gateway o IP publica en 100.64.0.0/10      -> CGNAT, necesitas VPS o Cloudflare Tunnel.' -ForegroundColor Yellow
Write-Host '4) Nada escuchando en 7000                    -> activa el relay o arranca con LOG_LEVEL=debug para ver logs.'