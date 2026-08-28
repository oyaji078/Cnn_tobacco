<#
.SYNOPSIS
    Menjalankan training pipeline klasifikasi penyakit daun tembakau (6 kelas).

.DESCRIPTION
    Taksonomi final 6 kelas (5 penyakit + 1 daun sehat), dataset Dataset_citra1:

        index 0 = brown_spot   (Alternaria alternata        - jamur udara)
        index 1 = cmv          (Cucumber mosaic virus       - virus)
        index 2 = frog_eye     (Cercospora nicotianae       - jamur udara)
        index 3 = healthy      (daun sehat)
        index 4 = tmv          (Tobacco mosaic virus        - virus)
        index 5 = wildfire     (Pseudomonas syringae tabaci - bakteri)

    Urutan ini menentukan index output softmax/ONNX dan harus sama persis
    dengan disease.Classes di backend Go serta id di migration 003.

    Training bisa di-pause kapan saja dengan Ctrl+C, lalu dilanjutkan dengan
    menjalankan script ini lagi. Progress disimpan setiap akhir epoch.

    Sebelum training panjang, cek konsistensi dulu dengan:
        .venv\Scripts\python.exe src\validate_6class.py

.PARAMETER Fresh
    Hapus checkpoint dan mulai training dari nol.

.EXAMPLE
    .\train-model.ps1
    Mulai training, atau lanjutkan dari checkpoint terakhir.

.EXAMPLE
    .\train-model.ps1 -Fresh
    Buang progress lama, training ulang dari awal.
#>
param(
    [switch]$Fresh
)

$ErrorActionPreference = "Stop"

$ProjectRoot = Split-Path -Parent $MyInvocation.MyCommand.Path
$TrainingDir = Join-Path $ProjectRoot "training-python"
$VenvDir = Join-Path $TrainingDir ".venv"
$PythonExe = Join-Path $VenvDir "Scripts\python.exe"
$RequirementsPath = Join-Path $TrainingDir "requirements.txt"
$InstallMarker = Join-Path $VenvDir ".requirements.installed"
$BackendModelPath = Join-Path $ProjectRoot "backend-go\models\best_model.onnx"
$CheckpointDir = Join-Path $TrainingDir "models\checkpoints"

function Write-Info($Message) { Write-Host "[INFO] $Message" -ForegroundColor Cyan }
function Write-Ok($Message) { Write-Host "[OK] $Message" -ForegroundColor Green }
function Write-Warn($Message) { Write-Host "[WARN] $Message" -ForegroundColor Yellow }
function Write-Err($Message) { Write-Host "[ERROR] $Message" -ForegroundColor Red }
function Wait-BeforeExit {
    Write-Host ""
    Read-Host "Tekan Enter untuk menutup window ini" | Out-Null
}

# TensorFlow 2.15 hanya punya wheel untuk Python 3.9-3.11, jadi interpreter
# harus dipilih eksplisit. "python" di PATH bisa saja versi yang tidak didukung.
function Find-Python311 {
    $candidates = @(
        (Join-Path $env:LOCALAPPDATA "Programs\Python\Python311\python.exe"),
        "C:\Python311\python.exe",
        "C:\Program Files\Python311\python.exe"
    )
    foreach ($candidate in $candidates) {
        if (Test-Path -LiteralPath $candidate) { return $candidate }
    }
    if (Get-Command py -ErrorAction SilentlyContinue) {
        $resolved = & py -3.11 -c "import sys; print(sys.executable)" 2>$null
        if ($LASTEXITCODE -eq 0 -and $resolved) { return $resolved.Trim() }
    }
    return $null
}

function Test-VenvHealthy {
    if (!(Test-Path -LiteralPath $PythonExe)) { return $false }
    & $PythonExe --version *> $null
    return ($LASTEXITCODE -eq 0)
}

try {
    Write-Warn "Script ini hanya untuk training/retraining model."
    Write-Warn "Untuk menjalankan aplikasi normal, gunakan: .\run-app.ps1"

    if (!(Test-Path -LiteralPath $TrainingDir)) {
        Write-Err "Folder training-python tidak ditemukan: $TrainingDir"
        Wait-BeforeExit
        exit 1
    }

    Set-Location -LiteralPath $TrainingDir
    Write-Ok "Masuk ke folder training: $TrainingDir"

    if (!(Test-VenvHealthy)) {
        if (Test-Path -LiteralPath $VenvDir) {
            Write-Warn ".venv rusak atau dibuat di mesin lain. Membuat ulang..."
            Remove-Item -LiteralPath $VenvDir -Recurse -Force
        }

        $Python311 = Find-Python311
        if (-not $Python311) {
            Write-Err "Python 3.11 tidak ditemukan."
            Write-Warn "TensorFlow 2.15 butuh Python 3.9-3.11 (3.12+ tidak didukung)."
            Write-Warn "Install dengan: winget install -e --id Python.Python.3.11 --scope user"
            Wait-BeforeExit
            exit 1
        }

        Write-Info "Membuat .venv dengan: $Python311"
        & $Python311 -m venv $VenvDir
        if ($LASTEXITCODE -ne 0) {
            Write-Err "Gagal membuat virtual environment."
            Wait-BeforeExit
            exit $LASTEXITCODE
        }
        Remove-Item -LiteralPath $InstallMarker -Force -ErrorAction SilentlyContinue
        Write-Ok ".venv berhasil dibuat."
    } else {
        Write-Ok ".venv siap."
    }

    $ShouldInstall = $true
    if ((Test-Path -LiteralPath $InstallMarker) -and (Test-Path -LiteralPath $RequirementsPath)) {
        $marker = Get-Item -LiteralPath $InstallMarker
        $requirements = Get-Item -LiteralPath $RequirementsPath
        if ($marker.LastWriteTime -ge $requirements.LastWriteTime) {
            $ShouldInstall = $false
        }
    }

    if ($ShouldInstall) {
        Write-Info "Menginstall requirements training (unduhan besar, sabar ya)..."
        & $PythonExe -m pip install -r $RequirementsPath
        if ($LASTEXITCODE -ne 0) {
            Write-Err "pip install gagal."
            Wait-BeforeExit
            exit $LASTEXITCODE
        }
        Set-Content -LiteralPath $InstallMarker -Value (Get-Date).ToString("s")
        Write-Ok "Requirements training siap."
    } else {
        Write-Ok "Requirements training sudah pernah diinstall."
    }

    $TrainArgs = @("src\train_pipeline.py")
    if ($Fresh) { $TrainArgs += "--fresh" }

    Write-Info "Menjalankan training pipeline: python $($TrainArgs -join ' ')"
    Write-Host ""
    Write-Host "  PAUSE : tekan Ctrl+C, atau buat file '$CheckpointDir\STOP'" -ForegroundColor Yellow
    Write-Host "  LANJUT: jalankan lagi .\train-model.ps1" -ForegroundColor Yellow
    Write-Host ""

    & $PythonExe @TrainArgs
    $ExitCode = $LASTEXITCODE

    # 130 = pipeline berhenti atas permintaan user; progress sudah tersimpan.
    if ($ExitCode -eq 130) {
        Write-Warn "Training di-pause. Progress tersimpan di: $CheckpointDir"
        Write-Info "Lanjutkan kapan saja dengan: .\train-model.ps1"
        Wait-BeforeExit
        exit 0
    }

    if ($ExitCode -ne 0) {
        Write-Err "Training gagal dengan exit code $ExitCode."
        Wait-BeforeExit
        exit $ExitCode
    }

    if (Test-Path -LiteralPath $BackendModelPath) {
        Write-Ok "Model ONNX tersedia untuk backend: $BackendModelPath"
    } else {
        Write-Err "Training selesai, tetapi best_model.onnx belum ditemukan di backend: $BackendModelPath"
        Wait-BeforeExit
        exit 1
    }

    Write-Ok "Training selesai."
    Wait-BeforeExit
}
catch {
    Write-Err $_.Exception.Message
    Wait-BeforeExit
    exit 1
}
