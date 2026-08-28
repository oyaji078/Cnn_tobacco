<#
.SYNOPSIS
    Menjalankan aplikasi lalu membukanya untuk perangkat lain (HP).

.DESCRIPTION
    Default memakai quick tunnel Cloudflare (HTTPS, bisa diakses dari luar
    jaringan). Kalau tunnel gagal, URL jaringan lokal ditampilkan otomatis
    sebagai alternatif.

.PARAMETER Lan
    Lewati Cloudflare, langsung pakai akses jaringan lokal lewat IP laptop.
    Berguna kalau jaringan memblokir trycloudflare.com.

.EXAMPLE
    .\run-tunnel.ps1
    Jalankan aplikasi dengan tunnel HTTPS Cloudflare.

.EXAMPLE
    .\run-tunnel.ps1 -Lan
    Jalankan aplikasi dan tampilkan URL akses lewat Wi-Fi lokal.
#>
param(
    [switch]$Lan,
    [string]$CloudflaredPath = "",
    [int]$TunnelRetries = 3,
    [int]$TunnelRetryDelaySeconds = 8
)

$ErrorActionPreference = "Stop"

$ProjectRoot = Split-Path -Parent $MyInvocation.MyCommand.Path
$RunAppScript = Join-Path $ProjectRoot "run-app.ps1"

if ($Lan) {
    & $RunAppScript -Lan
    exit $LASTEXITCODE
}

if ($CloudflaredPath -ne "") {
    & $RunAppScript -Tunnel -CloudflaredPath $CloudflaredPath -TunnelRetries $TunnelRetries -TunnelRetryDelaySeconds $TunnelRetryDelaySeconds
} else {
    & $RunAppScript -Tunnel -TunnelRetries $TunnelRetries -TunnelRetryDelaySeconds $TunnelRetryDelaySeconds
}

exit $LASTEXITCODE
