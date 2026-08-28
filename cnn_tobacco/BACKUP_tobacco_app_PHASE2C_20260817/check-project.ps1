$ErrorActionPreference = "Continue"

$ProjectRoot = "D:\cnn_tobacco\tobacco-leaf-disease-app"
if (!(Test-Path -LiteralPath $ProjectRoot)) {
    $ProjectRoot = Split-Path -Parent $MyInvocation.MyCommand.Path
}

$TrainingDir = Join-Path $ProjectRoot "training-python"
$BackendDir = Join-Path $ProjectRoot "backend-go"
$FrontendDir = Join-Path $ProjectRoot "frontend"
$ModelPath = Join-Path $BackendDir "models\best_model.onnx"
$OnnxRuntimeDll = Join-Path $BackendDir "runtime\onnxruntime.dll"
$GoExe = "C:\Program Files\Go\bin\go.exe"
$GccExe = "C:\msys64\ucrt64\bin\gcc.exe"
$FrontendPackage = Join-Path $FrontendDir "package.json"
$FrontendNodeModules = Join-Path $FrontendDir "node_modules"
$BackendGoMod = Join-Path $BackendDir "go.mod"
$BackendUrl = "http://127.0.0.1:8080"
$FrontendUrl = "http://127.0.0.1:5173"

function Write-Ok($Message) { Write-Host "[OK] $Message" -ForegroundColor Green }
function Write-Warn($Message) { Write-Host "[WARN] $Message" -ForegroundColor Yellow }
function Write-Err($Message) { Write-Host "[ERROR] $Message" -ForegroundColor Red }
function Write-Info($Message) { Write-Host "[INFO] $Message" -ForegroundColor Cyan }

function Test-CommandExists($Name) {
    return $null -ne (Get-Command $Name -ErrorAction SilentlyContinue)
}

function Test-PortInUse([int]$Port) {
    $connection = Get-NetTCPConnection -LocalPort $Port -ErrorAction SilentlyContinue | Select-Object -First 1
    return $null -ne $connection
}

function Read-EnvValue($FilePath, $Key) {
    if (!(Test-Path -LiteralPath $FilePath)) {
        return $null
    }
    $line = Get-Content -LiteralPath $FilePath | Where-Object { $_ -match "^\s*$Key\s*=" } | Select-Object -First 1
    if ($null -eq $line) {
        return $null
    }
    return ($line -replace "^\s*$Key\s*=\s*", "").Trim().Trim('"')
}

function Resolve-BackendRelativePath($PathValue) {
    if ([string]::IsNullOrWhiteSpace($PathValue)) {
        return $null
    }
    if ([System.IO.Path]::IsPathRooted($PathValue)) {
        return $PathValue
    }
    return Join-Path $BackendDir $PathValue
}

Write-Host ""
Write-Info "Checklist proyek Tobacco Leaf Disease App"
Write-Info "Project root: $ProjectRoot"
Write-Host ""

if (Test-Path -LiteralPath $ProjectRoot) { Write-Ok "Project path ada: $ProjectRoot" } else { Write-Err "Project path tidak ditemukan: $ProjectRoot" }
if (Test-Path -LiteralPath $TrainingDir) { Write-Ok "Folder training-python ada." } else { Write-Err "Folder training-python tidak ditemukan." }
if (Test-Path -LiteralPath $BackendDir) { Write-Ok "Folder backend-go ada." } else { Write-Err "Folder backend-go tidak ditemukan." }
if (Test-Path -LiteralPath $FrontendDir) { Write-Ok "Folder frontend ada." } else { Write-Err "Folder frontend tidak ditemukan." }
if (Test-Path -LiteralPath $ModelPath) { Write-Ok "best_model.onnx ada: $ModelPath" } else { Write-Err "best_model.onnx tidak ditemukan. Fix: .\train-model.ps1" }
if (Test-Path -LiteralPath $OnnxRuntimeDll) { Write-Ok "onnxruntime.dll ada: $OnnxRuntimeDll" } else { Write-Err "onnxruntime.dll tidak ditemukan. Fix: cd backend-go; .\scripts\setup_onnxruntime.ps1" }

$GoCommand = Get-Command go -ErrorAction SilentlyContinue
if (($null -eq $GoCommand) -and (Test-Path -LiteralPath $GoExe)) {
    $env:PATH = "$(Split-Path -Parent $GoExe);$env:PATH"
    $GoCommand = Get-Command go -ErrorAction SilentlyContinue
    Write-Warn "Go tidak ada di PATH awal, tetapi ditemukan di $GoExe. run-backend.ps1 akan menambahkan path ini otomatis."
}

if ($null -ne $GoCommand) {
    Write-Ok "Go terdeteksi: $((go version) -join ' ')"
    $oldCgo = $env:CGO_ENABLED
    $env:CGO_ENABLED = "1"
    $goCgo = (go env CGO_ENABLED 2>$null)
    if ($goCgo -eq "1") {
        Write-Ok "CGO bisa diaktifkan: CGO_ENABLED=1"
    } else {
        Write-Warn "CGO belum terdeteksi aktif. Fix: `$env:CGO_ENABLED='1'"
    }
    $env:CGO_ENABLED = $oldCgo
} else {
    Write-Err "Go tidak ditemukan. Fix: install Go untuk Windows dan buka PowerShell baru."
}

if (Test-Path -LiteralPath $GccExe) {
    Write-Ok "GCC MSYS2 ditemukan: $GccExe"
} else {
    Write-Err "GCC tidak ditemukan di $GccExe. Fix: install MSYS2 UCRT64 dan package gcc."
}

if (Test-CommandExists "node") { Write-Ok "Node.js terdeteksi: $((node --version) -join ' ')" } else { Write-Err "Node.js tidak ditemukan. Fix: install Node.js LTS." }
if (Test-CommandExists "npm") { Write-Ok "npm terdeteksi: $((npm --version) -join ' ')" } else { Write-Err "npm tidak ditemukan. Fix: install Node.js LTS." }
if (Test-Path -LiteralPath $FrontendPackage) { Write-Ok "frontend package.json ada." } else { Write-Err "frontend package.json tidak ditemukan." }
if (Test-Path -LiteralPath $BackendGoMod) { Write-Ok "backend go.mod ada." } else { Write-Err "backend go.mod tidak ditemukan." }
if (Test-Path -LiteralPath $FrontendNodeModules) { Write-Ok "frontend node_modules ada." } else { Write-Warn "frontend node_modules belum ada. Fix: cd frontend; npm install" }

$EnvPath = Join-Path $ProjectRoot ".env"
$EnvExamplePath = Join-Path $ProjectRoot ".env.example"
$DbPathValue = Read-EnvValue $EnvPath "DB_PATH"
if ($null -eq $DbPathValue) {
    $DbPathValue = Read-EnvValue $EnvExamplePath "DB_PATH"
}
$ResolvedDbPath = Resolve-BackendRelativePath $DbPathValue
if ($null -ne $ResolvedDbPath) {
    if (Test-Path -LiteralPath $ResolvedDbPath) {
        Write-Ok "SQLite database ditemukan: $ResolvedDbPath"
    } else {
        Write-Warn "SQLite database belum ada: $ResolvedDbPath"
        Write-Info "Database akan dibuat otomatis saat backend berjalan."
    }
} else {
    Write-Warn "DB_PATH tidak ditemukan di .env atau .env.example."
}

if (Test-PortInUse 8080) {
    try {
        $health = Invoke-RestMethod -Uri "$BackendUrl/health" -TimeoutSec 2
        Write-Ok "Backend sedang berjalan dan /health merespons: status=$($health.status), model_ready=$($health.model_ready)"
    }
    catch {
        Write-Warn "Port 8080 dipakai, tetapi /health tidak merespons. Fix: .\stop-app.ps1 -Force lalu .\run-app.ps1"
    }
} else {
    Write-Warn "Backend belum berjalan di port 8080. Jalankan: .\run-backend.ps1"
}

if (Test-PortInUse 5173) {
    try {
        $response = Invoke-WebRequest -Uri $FrontendUrl -UseBasicParsing -TimeoutSec 3
        if ($response.StatusCode -eq 200) {
            Write-Ok "Frontend sedang berjalan di $FrontendUrl"
        } else {
            Write-Warn "Frontend port 5173 merespons status $($response.StatusCode)."
        }
    }
    catch {
        Write-Warn "Port 5173 dipakai, tetapi frontend tidak merespons. Fix: .\stop-app.ps1 -Force lalu .\run-app.ps1"
    }
} else {
    Write-Warn "Frontend belum berjalan di port 5173. Jalankan: .\run-frontend.ps1"
}

Write-Host ""
Write-Info "Checklist selesai."
