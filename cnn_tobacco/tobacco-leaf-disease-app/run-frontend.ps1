<#
.SYNOPSIS
    Menjalankan frontend SvelteKit.

.PARAMETER Preview
    Jalankan hasil build (mode produksi) di port 4173, bukan dev server di 5173.

    Dipakai saat memperagakan aplikasi lewat jaringan, tunnel, atau saat
    sidang. Mode dev mengirim ratusan modul terpisah sehingga rapuh pada
    koneksi lambat; mode preview menyajikan berkas yang sudah dibundel.
#>
param(
    [switch]$Preview
)

$ErrorActionPreference = "Stop"

$ProjectRoot = "D:\cnn_tobacco\tobacco-leaf-disease-app"
if (!(Test-Path -LiteralPath $ProjectRoot)) {
    $ProjectRoot = Split-Path -Parent $MyInvocation.MyCommand.Path
}

$FrontendDir = Join-Path $ProjectRoot "frontend"
$NodeModulesDir = Join-Path $FrontendDir "node_modules"
$PackageJson = Join-Path $FrontendDir "package.json"

function Write-Info($Message) { Write-Host "[INFO] $Message" -ForegroundColor Cyan }
function Write-Ok($Message) { Write-Host "[OK] $Message" -ForegroundColor Green }
function Write-Warn($Message) { Write-Host "[WARN] $Message" -ForegroundColor Yellow }
function Write-Err($Message) { Write-Host "[ERROR] $Message" -ForegroundColor Red }
function Wait-BeforeExit {
    Write-Host ""
    Read-Host "Tekan Enter untuk menutup window ini" | Out-Null
}

try {
    Write-Info "Menjalankan frontend SvelteKit."

    if (!(Test-Path -LiteralPath $FrontendDir)) {
        Write-Err "Folder frontend tidak ditemukan: $FrontendDir"
        Wait-BeforeExit
        exit 1
    }

    Set-Location -LiteralPath $FrontendDir
    Write-Ok "Masuk ke folder frontend: $FrontendDir"

    if (!(Test-Path -LiteralPath $PackageJson)) {
        Write-Err "package.json tidak ditemukan: $PackageJson"
        Wait-BeforeExit
        exit 1
    }

    if (!(Get-Command node -ErrorAction SilentlyContinue)) {
        Write-Err "Node.js tidak ditemukan di PATH."
        Write-Warn "Install Node.js untuk Windows, lalu jalankan: node --version"
        Wait-BeforeExit
        exit 1
    }
    Write-Ok "Node.js terdeteksi: $((node --version) -join ' ')"

    if (!(Get-Command npm -ErrorAction SilentlyContinue)) {
        Write-Err "npm tidak ditemukan di PATH."
        Write-Warn "Install Node.js LTS yang sudah menyertakan npm."
        Wait-BeforeExit
        exit 1
    }
    Write-Ok "npm terdeteksi: $((npm --version) -join ' ')"

    if (!(Test-Path -LiteralPath $NodeModulesDir)) {
        Write-Warn "node_modules belum ada. Menjalankan npm install..."
        npm install
        if ($LASTEXITCODE -ne 0) {
            Write-Err "npm install gagal."
            Wait-BeforeExit
            exit $LASTEXITCODE
        }
        Write-Ok "Dependency frontend selesai diinstall."
    } else {
        Write-Ok "node_modules sudah ada."
    }

    if ($Preview) {
        # Build dulu, karena preview hanya menyajikan hasil build terakhir.
        # Tanpa langkah ini, perubahan kode terbaru tidak akan ikut tersaji.
        Write-Info "Menjalankan command: npm run build"
        npm run build
        if ($LASTEXITCODE -ne 0) {
            Write-Err "Build gagal. Frontend tidak dijalankan."
            Write-Warn "Kalau errornya 'out of memory', tutup aplikasi lain lalu ulangi."
            Wait-BeforeExit
            exit $LASTEXITCODE
        }
        Write-Ok "Build selesai."

        Write-Info "Menjalankan command: npm run preview"
        Write-Info "Frontend mode produksi akan tersedia di http://localhost:4173"
        npm run preview
    } else {
        Write-Info "Menjalankan command: npm run dev"
        npm run dev
    }
    $ExitCode = $LASTEXITCODE

    if ($ExitCode -ne 0) {
        Write-Err "Frontend berhenti dengan exit code $ExitCode."
    } else {
        Write-Warn "Frontend berhenti."
    }

    Wait-BeforeExit
    exit $ExitCode
}
catch {
    Write-Err $_.Exception.Message
    Wait-BeforeExit
    exit 1
}
