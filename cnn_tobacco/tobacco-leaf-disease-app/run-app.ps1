param(
    [switch]$Tunnel,
    [switch]$Lan,
    [switch]$Preview,
    [string]$CloudflaredPath = "",
    [int]$TunnelRetries = 3,
    [int]$TunnelRetryDelaySeconds = 8
)

$ErrorActionPreference = "Continue"

$ProjectRoot = "D:\cnn_tobacco\tobacco-leaf-disease-app"
if (!(Test-Path -LiteralPath $ProjectRoot)) {
    $ProjectRoot = Split-Path -Parent $MyInvocation.MyCommand.Path
}

$BackendScript = Join-Path $ProjectRoot "run-backend.ps1"
$FrontendScript = Join-Path $ProjectRoot "run-frontend.ps1"
$ModelPath = Join-Path $ProjectRoot "backend-go\models\best_model.onnx"
$BackendUrl = "http://127.0.0.1:8080"

# Mode dev memakai port 5173, mode preview (hasil build) memakai 4173. Seluruh
# skrip mengacu ke variabel ini supaya pengecekan port, URL jaringan, dan
# alamat tunnel tidak pernah saling bertentangan.
$FrontendPort = if ($Preview) { 4173 } else { 5173 }
$FrontendUrl = "http://localhost:$FrontendPort"
$FrontendMode = if ($Preview) { "produksi (hasil build)" } else { "pengembangan" }

function Write-Info($Message) { Write-Host "[INFO] $Message" -ForegroundColor Cyan }
function Write-Ok($Message) { Write-Host "[OK] $Message" -ForegroundColor Green }
function Write-Warn($Message) { Write-Host "[WARN] $Message" -ForegroundColor Yellow }
function Write-Err($Message) { Write-Host "[ERROR] $Message" -ForegroundColor Red }

function Get-CloudflaredExecutable {
    if ($CloudflaredPath -ne "") {
        if (Test-Path -LiteralPath $CloudflaredPath) {
            return (Resolve-Path -LiteralPath $CloudflaredPath).Path
        }
        Write-Err "cloudflared tidak ditemukan di path: $CloudflaredPath"
        return $null
    }

    $command = Get-Command cloudflared -ErrorAction SilentlyContinue
    if ($null -ne $command) {
        return $command.Source
    }

    $ToolsDir = Join-Path $ProjectRoot "tools"
    $LocalExe = Join-Path $ToolsDir "cloudflared.exe"
    if (Test-Path -LiteralPath $LocalExe) {
        return $LocalExe
    }

    try {
        New-Item -ItemType Directory -Force -Path $ToolsDir | Out-Null
        $DownloadUrl = "https://github.com/cloudflare/cloudflared/releases/latest/download/cloudflared-windows-amd64.exe"
        Write-Warn "cloudflared belum ditemukan. Mengunduh ke: $LocalExe"
        Invoke-WebRequest -Uri $DownloadUrl -OutFile $LocalExe -UseBasicParsing
        return $LocalExe
    }
    catch {
        Write-Err "Gagal mengunduh cloudflared: $($_.Exception.Message)"
        Write-Warn "Install manual: winget install Cloudflare.cloudflared"
        return $null
    }
}

# Vite sudah listen di 0.0.0.0 (lihat frontend/vite.config.js) dan Vite
# selalu mengizinkan Host berupa alamat IP, jadi akses dari HP cukup pakai
# IP laptop tanpa mengubah allowedHosts.
function Get-LanIPAddress {
    $candidates = Get-NetIPAddress -AddressFamily IPv4 -ErrorAction SilentlyContinue |
        Where-Object {
            $_.IPAddress -notlike "127.*" -and
            $_.IPAddress -notlike "169.254.*" -and
            $_.PrefixOrigin -in @("Dhcp", "Manual")
        }

    $preferred = $candidates | Where-Object { $_.InterfaceAlias -match "Wi-Fi|WLAN|Ethernet" } | Select-Object -First 1
    if ($null -ne $preferred) { return $preferred.IPAddress }

    $fallback = $candidates | Select-Object -First 1
    if ($null -ne $fallback) { return $fallback.IPAddress }
    return $null
}

function Show-LanAccessInfo([string]$LanIp) {
    if ([string]::IsNullOrEmpty($LanIp)) {
        Write-Warn "Tidak menemukan IP LAN. Pastikan laptop terhubung ke Wi-Fi atau Ethernet."
        return
    }

    Write-Host ""
    Write-Ok "Akses dari HP / perangkat lain: http://${LanIp}:$FrontendPort"
    Write-Info "Syaratnya HP harus berada di jaringan Wi-Fi yang sama."

    $connectionProfile = Get-NetConnectionProfile -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($null -ne $connectionProfile) {
        Write-Info "Jaringan '$($connectionProfile.Name)' berprofil $($connectionProfile.NetworkCategory)."
    }

    $nodeAllowed = Get-NetFirewallRule -Direction Inbound -Enabled True -Action Allow -ErrorAction SilentlyContinue |
        Where-Object { ($_ | Get-NetFirewallApplicationFilter -ErrorAction SilentlyContinue).Program -like "*node.exe" } |
        Select-Object -First 1
    if ($null -eq $nodeAllowed) {
        Write-Warn "Belum ada aturan firewall inbound untuk node.exe. Kalau HP tidak bisa membuka halaman,"
        Write-Warn "jalankan PowerShell sebagai Administrator lalu:"
        Write-Warn "  New-NetFirewallRule -DisplayName 'Vite $FrontendPort' -Direction Inbound -Protocol TCP -LocalPort $FrontendPort -Action Allow"
    } else {
        Write-Ok "Firewall sudah mengizinkan node.exe menerima koneksi masuk."
    }

    Write-Info "Kalau tetap tidak bisa dibuka, hotspot HP biasanya mengaktifkan 'client isolation'"
    Write-Info "yang memblokir komunikasi antar perangkat. Coba pakai Wi-Fi router biasa."
}

function Test-PortInUse([int]$Port) {
    $connection = Get-NetTCPConnection -LocalPort $Port -ErrorAction SilentlyContinue | Select-Object -First 1
    return $null -ne $connection
}

function Test-BackendHealth {
    try {
        $response = Invoke-RestMethod -Uri "$BackendUrl/health" -TimeoutSec 2
        return $response
    }
    catch {
        return $null
    }
}

function Test-CloudflareTunnelApi {
    Write-Info "Mengecek koneksi ke api.trycloudflare.com..."

    try {
        $tcpOk = Test-NetConnection -ComputerName "api.trycloudflare.com" -Port 443 -InformationLevel Quiet
        if ($tcpOk) {
            Write-Ok "TCP 443 ke api.trycloudflare.com berhasil."
        } else {
            Write-Warn "TCP 443 ke api.trycloudflare.com gagal."
        }
    }
    catch {
        Write-Warn "Tidak bisa mengecek TCP 443: $($_.Exception.Message)"
    }

    try {
        Invoke-WebRequest -Uri "https://api.trycloudflare.com/tunnel" -Method Head -TimeoutSec 15 -UseBasicParsing | Out-Null
        Write-Ok "HTTPS api.trycloudflare.com merespons."
    }
    catch {
        $response = $_.Exception.Response
        if ($null -ne $response -and [int]$response.StatusCode -eq 405) {
            Write-Ok "HTTPS api.trycloudflare.com merespons."
        } else {
            Write-Warn "HTTPS api.trycloudflare.com belum merespons normal: $($_.Exception.Message)"
        }
    }
}

function Start-CloudflaredTunnel {
    param(
        [string]$CloudflaredExe,
        [string]$Url,
        [int]$MaxAttempts,
        [int]$RetryDelaySeconds
    )

    if ($MaxAttempts -lt 1) {
        $MaxAttempts = 1
    }

    for ($attempt = 1; $attempt -le $MaxAttempts; $attempt++) {
        if ($attempt -gt 1) {
            Write-Info "Mencoba ulang tunnel Cloudflare ($attempt/$MaxAttempts)..."
        }

        Write-Info "Menjalankan command: cloudflared tunnel --url $Url --no-autoupdate"
        & $CloudflaredExe tunnel --url $Url --no-autoupdate
        $exitCode = $LASTEXITCODE

        if ($exitCode -eq 0) {
            return 0
        }

        Write-Warn "cloudflared berhenti dengan exit code $exitCode."
        if ($attempt -lt $MaxAttempts) {
            Write-Warn "Quick tunnel Cloudflare kadang timeout sementara. Menunggu $RetryDelaySeconds detik sebelum mencoba lagi."
            Start-Sleep -Seconds $RetryDelaySeconds
        }
    }

    Write-Err "Gagal membuat quick tunnel Cloudflare setelah $MaxAttempts percobaan."
    Test-CloudflareTunnelApi
    Write-Warn "Jika TCP/HTTPS berhasil tetapi quick tunnel tetap timeout, biasanya masalahnya sementara di layanan trycloudflare atau diblokir jaringan/proxy."

    Write-Host ""
    Write-Info "Alternatif tanpa tunnel: akses lewat jaringan lokal."
    Show-LanAccessInfo -LanIp (Get-LanIPAddress)
    return 1
}

Write-Info "Menjalankan Tobacco Leaf Disease App."
Write-Info "Project root: $ProjectRoot"

if (!(Test-Path -LiteralPath $ModelPath)) {
    Write-Warn "best_model.onnx tidak ditemukan: $ModelPath"
    Write-Warn "Backend bisa gagal melakukan prediksi. Jalankan .\train-model.ps1 hanya jika perlu membuat ulang model."
} else {
    Write-Ok "Model ONNX ditemukan."
}

if (!(Test-Path -LiteralPath $BackendScript)) {
    Write-Err "Script backend tidak ditemukan: $BackendScript"
    exit 1
}

if (!(Test-PortInUse 8080)) {
    Write-Info "Membuka window backend..."
    Start-Process powershell.exe -ArgumentList @(
        "-NoExit",
        "-ExecutionPolicy", "Bypass",
        "-File", "`"$BackendScript`""
    ) -WorkingDirectory $ProjectRoot
} else {
    Write-Warn "Port 8080 sudah dipakai. Tidak membuka backend baru."
}

Write-Info "Menunggu backend siap..."
$health = $null
for ($i = 1; $i -le 12; $i++) {
    Start-Sleep -Seconds 2
    $health = Test-BackendHealth
    if ($null -ne $health) {
        break
    }
}

if ($null -ne $health) {
    Write-Ok "Backend merespons di $BackendUrl"
} else {
    Write-Warn "Backend belum merespons /health. Cek window backend untuk detail error."
}

if (!(Test-Path -LiteralPath $FrontendScript)) {
    Write-Err "Script frontend tidak ditemukan: $FrontendScript"
    exit 1
}

if (!(Test-PortInUse $FrontendPort)) {
    Write-Info "Membuka window frontend (mode $FrontendMode)..."

    $frontendArgs = @(
        "-NoExit",
        "-ExecutionPolicy", "Bypass",
        "-File", "`"$FrontendScript`""
    )
    if ($Preview) {
        $frontendArgs += "-Preview"
        Write-Info "Build dijalankan lebih dulu. Proses ini bisa memakan waktu satu-dua menit."
    }

    Start-Process powershell.exe -ArgumentList $frontendArgs -WorkingDirectory $ProjectRoot
} else {
    Write-Warn "Port $FrontendPort sudah dipakai. Tidak membuka frontend baru."
    if ($Preview) {
        Write-Warn "Pastikan yang berjalan di port itu memang hasil build terbaru, bukan sisa proses lama."
    }
}

$LanIp = Get-LanIPAddress

Write-Host ""
Write-Ok "URL backend : $BackendUrl"
Write-Ok "URL frontend: $FrontendUrl  (mode $FrontendMode)"
if (-not [string]::IsNullOrEmpty($LanIp)) {
    Write-Ok "URL jaringan: http://${LanIp}:$FrontendPort"
}
if ($Preview) {
    Write-Info "Mode produksi menyajikan berkas yang sudah dibundel, jadi jauh lebih tahan"
    Write-Info "pada koneksi lambat dibanding mode pengembangan."
} else {
    Write-Info "Untuk demo lewat HP atau tunnel, gunakan -Preview agar lebih stabil."
}
Write-Host ""
Write-Info "Buka browser ke: $FrontendUrl"
Write-Info "Script ini tidak menjalankan training. Gunakan .\train-model.ps1 hanya saat ingin retraining."

if ($Lan) {
    Show-LanAccessInfo -LanIp $LanIp
}

if ($Tunnel) {
    Write-Host ""
    Write-Info "Menyiapkan tunnel HTTPS untuk akses dari HP atau jaringan luar."
    $CloudflaredExe = Get-CloudflaredExecutable
    if ($null -eq $CloudflaredExe) {
        exit 1
    }

    Write-Ok "cloudflared: $CloudflaredExe"
    Write-Warn "Biarkan window ini tetap terbuka. Gunakan URL https://*.trycloudflare.com yang muncul di bawah."
    $tunnelExitCode = Start-CloudflaredTunnel -CloudflaredExe $CloudflaredExe -Url $FrontendUrl -MaxAttempts $TunnelRetries -RetryDelaySeconds $TunnelRetryDelaySeconds
    exit $tunnelExitCode
}
