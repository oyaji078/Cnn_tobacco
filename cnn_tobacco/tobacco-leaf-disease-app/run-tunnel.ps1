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

.PARAMETER Preview
    Sajikan hasil build (mode produksi, port 4173) alih-alih dev server.

    SANGAT DISARANKAN untuk demo lewat HP atau tunnel. Mode pengembangan
    mengirim ratusan modul terpisah, sehingga pada koneksi lambat halaman
    sering gagal termuat utuh.

.EXAMPLE
    .\run-tunnel.ps1
    Jalankan aplikasi dengan tunnel HTTPS Cloudflare.

.EXAMPLE
    .\run-tunnel.ps1 -Preview
    Build dulu, lalu sajikan lewat tunnel HTTPS. Pilihan paling stabil untuk demo.

.EXAMPLE
    .\run-tunnel.ps1 -Lan
    Jalankan aplikasi dan tampilkan URL akses lewat Wi-Fi lokal.
#>
param(
    [switch]$Lan,
    [switch]$Preview,
    [string]$CloudflaredPath = "",
    [int]$TunnelRetries = 3,
    [int]$TunnelRetryDelaySeconds = 8
)

$ErrorActionPreference = "Stop"

$ProjectRoot = Split-Path -Parent $MyInvocation.MyCommand.Path
$RunAppScript = Join-Path $ProjectRoot "run-app.ps1"

# Opsi diteruskan sebagai hashtable agar tidak ada cabang perintah yang
# terlewat saat parameter baru ditambahkan.
$options = @{
    TunnelRetries            = $TunnelRetries
    TunnelRetryDelaySeconds  = $TunnelRetryDelaySeconds
}
if ($Preview) { $options.Preview = $true }
if ($CloudflaredPath -ne "") { $options.CloudflaredPath = $CloudflaredPath }

if ($Lan) {
    & $RunAppScript -Lan @options
    exit $LASTEXITCODE
}

& $RunAppScript -Tunnel @options
exit $LASTEXITCODE
