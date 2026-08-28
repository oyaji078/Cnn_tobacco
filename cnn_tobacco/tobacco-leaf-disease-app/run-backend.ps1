$ErrorActionPreference = "Stop"

$ProjectRoot = "D:\cnn_tobacco\tobacco-leaf-disease-app"
if (!(Test-Path -LiteralPath $ProjectRoot)) {
    $ProjectRoot = Split-Path -Parent $MyInvocation.MyCommand.Path
}

$BackendDir = Join-Path $ProjectRoot "backend-go"
$RuntimeDir = Join-Path $BackendDir "runtime"
$ModelPath = Join-Path $BackendDir "models\best_model.onnx"
$OnnxRuntimeDll = Join-Path $RuntimeDir "onnxruntime.dll"
$GoDir = "C:\Program Files\Go\bin"

function Write-Info($Message) { Write-Host "[INFO] $Message" -ForegroundColor Cyan }
function Write-Ok($Message) { Write-Host "[OK] $Message" -ForegroundColor Green }
function Write-Warn($Message) { Write-Host "[WARN] $Message" -ForegroundColor Yellow }
function Write-Err($Message) { Write-Host "[ERROR] $Message" -ForegroundColor Red }

# onnxruntime_go membungkus library C lewat cgo, jadi butuh gcc. Lokasinya
# dicari otomatis supaya tidak terkunci ke satu distribusi (WinLibs/MSYS2/TDM).
function Get-GccDirectory {
    $command = Get-Command gcc -ErrorAction SilentlyContinue
    if ($null -ne $command) { return (Split-Path -Parent $command.Source) }

    $candidates = @(
        "C:\msys64\ucrt64\bin",
        "C:\msys64\mingw64\bin",
        "C:\TDM-GCC-64\bin",
        "C:\mingw64\bin"
    )
    $wingetPackages = Join-Path $env:LOCALAPPDATA "Microsoft\WinGet\Packages"
    if (Test-Path -LiteralPath $wingetPackages) {
        $found = Get-ChildItem -Path $wingetPackages -Filter "gcc.exe" -Recurse -ErrorAction SilentlyContinue |
            Select-Object -First 1
        if ($null -ne $found) { $candidates = @($found.DirectoryName) + $candidates }
    }

    foreach ($candidate in $candidates) {
        if (Test-Path -LiteralPath (Join-Path $candidate "gcc.exe")) { return $candidate }
    }
    return $null
}
function Wait-BeforeExit {
    Write-Host ""
    Read-Host "Tekan Enter untuk menutup window ini" | Out-Null
}

try {
    Write-Info "Menjalankan backend Go untuk Tobacco Leaf Disease App."

    if (!(Test-Path -LiteralPath $BackendDir)) {
        Write-Err "Folder backend tidak ditemukan: $BackendDir"
        Wait-BeforeExit
        exit 1
    }

    Set-Location -LiteralPath $BackendDir
    Write-Ok "Masuk ke folder backend: $BackendDir"

    $GccDir = Get-GccDirectory
    if ($null -eq $GccDir) {
        $env:PATH = "$RuntimeDir;$GoDir;$env:PATH"
    } else {
        $env:PATH = "$RuntimeDir;$GoDir;$GccDir;$env:PATH"
    }
    $env:CGO_ENABLED = "1"
    $env:GOOS = "windows"
    $env:GOARCH = "amd64"

    Write-Info "PATH sudah ditambah runtime ONNX, Go, dan GCC."
    Write-Info "CGO_ENABLED=$env:CGO_ENABLED, GOOS=$env:GOOS, GOARCH=$env:GOARCH"

    if (!(Get-Command go -ErrorAction SilentlyContinue)) {
        Write-Err "Go tidak ditemukan di PATH."
        Write-Warn "Install Go untuk Windows, lalu buka PowerShell baru dan jalankan: go version"
        Wait-BeforeExit
        exit 1
    }
    Write-Ok "Go terdeteksi: $((go version) -join ' ')"

    if (!(Get-Command gcc -ErrorAction SilentlyContinue)) {
        Write-Err "gcc tidak ditemukan. Backend butuh cgo untuk memuat ONNX Runtime."
        Write-Warn "Install salah satu:"
        Write-Warn "  winget install -e --id BrechtSanders.WinLibs.POSIX.UCRT"
        Write-Warn "  atau MSYS2 UCRT64 di C:\msys64\ucrt64\bin\gcc.exe"
        Write-Warn "Setelah install, buka PowerShell baru agar PATH ter-refresh."
        Wait-BeforeExit
        exit 1
    }
    Write-Ok "GCC terdeteksi: $((gcc --version | Select-Object -First 1) -join ' ')"

    if (!(Test-Path -LiteralPath $ModelPath)) {
        Write-Err "Model ONNX tidak ditemukan: $ModelPath"
        Write-Warn "Jalankan .\train-model.ps1 hanya jika perlu retraining."
        Wait-BeforeExit
        exit 1
    }
    Write-Ok "Model ONNX ditemukan: $ModelPath"

    if (!(Test-Path -LiteralPath $OnnxRuntimeDll)) {
        Write-Err "onnxruntime.dll tidak ditemukan: $OnnxRuntimeDll"
        Write-Warn "Jalankan dari backend-go: .\scripts\setup_onnxruntime.ps1"
        Wait-BeforeExit
        exit 1
    }
    Write-Ok "ONNX Runtime DLL ditemukan: $OnnxRuntimeDll"

    Write-Info "Menjalankan command: go run .\cmd\server"
    go run .\cmd\server
    $ExitCode = $LASTEXITCODE

    if ($ExitCode -ne 0) {
        Write-Err "Backend berhenti dengan exit code $ExitCode."
    } else {
        Write-Warn "Backend berhenti."
    }

    Wait-BeforeExit
    exit $ExitCode
}
catch {
    Write-Err $_.Exception.Message
    Wait-BeforeExit
    exit 1
}
