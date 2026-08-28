<#
.SYNOPSIS
    Hapus file yang sudah tidak dipakai sistem. Aman dijalankan berulang.

.DESCRIPTION
    Daftar di bawah disusun dari penelusuran rujukan di seluruh kode: tiap
    target sudah dipastikan TIDAK dirujuk config, kode Go, kode Python, maupun
    script PowerShell mana pun.

    Yang SENGAJA TIDAK dihapus beserta alasannya ada di bagian DIPERTAHANKAN.
    Baca itu dulu sebelum menambah target sendiri — beberapa folder yang
    terlihat seperti sampah sebenarnya menahan sistem supaya tetap jalan.

.PARAMETER WhatIf
    Tampilkan apa yang akan dihapus beserta ukurannya, tanpa menghapus.

.EXAMPLE
    .\bersihkan-file-tak-terpakai.ps1 -WhatIf
    .\bersihkan-file-tak-terpakai.ps1
#>

[CmdletBinding(SupportsShouldProcess = $true, ConfirmImpact = 'High')]
param()

$ErrorActionPreference = 'Stop'
$Root = 'D:\cnn_tobacco\cnn_tobacco'

# Tiap entri: alasan kenapa aman dihapus.
$Targets = [ordered]@{
    # --- Duplikat di dalam folder BACKUP 17 Agustus ---------------------
    # Kode di dalam BACKUP TETAP disimpan (66 MB) karena project ini tidak
    # memakai git, jadi folder itu satu-satunya salinan historis kode.
    # Yang dibuang hanya bagian beratnya, yang semuanya masih ada versi
    # aktifnya di tobacco-leaf-disease-app.
    "$Root\BACKUP_tobacco_app_PHASE2C_20260817\training-python\models" =
        'model lama, versi aktifnya ada di training-python\models'
    "$Root\BACKUP_tobacco_app_PHASE2C_20260817\training-python\models_16class_backup" =
        'duplikat persis dari training-python\models_16class_backup yang masih dipakai'
    "$Root\BACKUP_tobacco_app_PHASE2C_20260817\training-python\models_3class_backup" =
        'duplikat model 3 kelas, dua generasi sebelum taksonomi 6 kelas'
    "$Root\BACKUP_tobacco_app_PHASE2C_20260817\backend-go\runtime" =
        'DLL ONNX Runtime, duplikat dari backend-go\runtime yang aktif'
    "$Root\BACKUP_tobacco_app_PHASE2C_20260817\backend-go\storage" =
        'foto unggahan lama, sudah ada di backend-go\storage yang aktif'
    "$Root\BACKUP_tobacco_app_PHASE2C_20260817\backend-go\models" =
        'ONNX lama yang sudah digantikan model 6 kelas'

    # --- Sisa generasi model sebelumnya ---------------------------------
    "$Root\tobacco-leaf-disease-app\training-python\models_3class_backup" =
        'model 3 kelas, nol rujukan di seluruh kode'

    # --- Dataset taksonomi lama -----------------------------------------
    # classification_final memakai kelas alternaria_alternata dan
    # cercospora_nicotianae yang sudah tidak ada di taksonomi 6 kelas.
    "$Root\tobacco_dataset_project\tobacco_data" =
        'dataset 3 kelas taksonomi lama, nol rujukan di seluruh kode'

    # --- Lingkungan dan arsip yang bisa dibuat ulang ---------------------
    "$Root\tobacco_dataset_project\.venv" =
        'venv terpisah; training memakai training-python\.venv'
    "$Root\tobacco_dataset_project.zip" =
        'arsip Juli; isinya sudah ada sebagai folder tobacco_dataset_project'
    "$Root\tobacco-leaf-disease-app\frontend\.svelte-kit" =
        'cache build SvelteKit, dibuat ulang otomatis saat dev/build'
}

function Get-SizeMB($Path) {
    if (-not (Test-Path -LiteralPath $Path)) { return $null }
    if (Test-Path -LiteralPath $Path -PathType Container) {
        $sum = (Get-ChildItem -LiteralPath $Path -Recurse -File -ErrorAction SilentlyContinue |
                Measure-Object -Property Length -Sum).Sum
    } else {
        $sum = (Get-Item -LiteralPath $Path).Length
    }
    if (-not $sum) { return 0 }
    return [math]::Round($sum / 1MB)
}

$freed = 0
$missing = 0

Write-Host ''
Write-Host ('=' * 78)
Write-Host 'PEMBERSIHAN FILE TAK TERPAKAI'
Write-Host ('=' * 78)

foreach ($path in $Targets.Keys) {
    $size = Get-SizeMB $path
    $short = $path.Replace("$Root\", '')

    if ($null -eq $size) {
        Write-Host ("      -  LEWAT   {0}  (sudah tidak ada)" -f $short) -ForegroundColor DarkGray
        $missing++
        continue
    }

    Write-Host ''
    Write-Host ("{0,6:N0} MB  {1}" -f $size, $short) -ForegroundColor Yellow
    Write-Host ("           alasan: {0}" -f $Targets[$path]) -ForegroundColor DarkGray

    if ($PSCmdlet.ShouldProcess($path, 'Hapus permanen')) {
        Remove-Item -LiteralPath $path -Recurse -Force
        $freed += $size
        Write-Host '           DIHAPUS' -ForegroundColor Green
    }
}

Write-Host ''
Write-Host ('=' * 78)
if ($WhatIfPreference) {
    $total = ($Targets.Keys | ForEach-Object { Get-SizeMB $_ } | Where-Object { $null -ne $_ } |
              Measure-Object -Sum).Sum
    Write-Host ("MODE -WhatIf: tidak ada yang dihapus. Potensi dibebaskan: {0:N0} MB" -f $total)
} else {
    Write-Host ("SELESAI. Dibebaskan: {0:N0} MB  ({1} target sudah tidak ada)" -f $freed, $missing)
}
Write-Host ('=' * 78)

Write-Host ''
Write-Host 'DIPERTAHANKAN — jangan hapus tanpa membaca alasannya:' -ForegroundColor Cyan
@(
    'Dataset_citra1                     dibaca langsung oleh backend-go\internal\quality\calibration_test.go,'
    '                                   dan jadi sumber src\rebalance_dataset.py'
    'Dataset_citra1.zip                 satu-satunya arsip data mentah sebelum normalisasi warna'
    'Dataset_citra1_balanced            dataset yang sedang dipakai training (config menunjuk ke sini)'
    'models_16class_backup              dirujuk config: init_backbone_from. Training gagal tanpa ini'
    'TPDD_Honglin_CLS (+ .rar)          asal-usul data yang dikutip di tiga README, bukti provenance skripsi'
    'backend-go\runtime                 DLL ONNX Runtime yang dipakai backend saat inferensi'
    'backend-go\storage                 foto unggahan pengguna, dirujuk baris prediction_history di database'
    'models\snapshots                   asal best_model.keras yang sekarang dipakai produksi'
    'models_BACKUP_sebelum_retrain_*    jaring pengaman model 93,06% sebelum training ulang'
    'models\best\_ensemble_backup_*     versi ensemble, kalau sewaktu-waktu perlu dibandingkan'
    'BACKUP...\ (bagian kode saja)      project tidak memakai git; ini satu-satunya salinan historis kode'
) | ForEach-Object { Write-Host "  $_" -ForegroundColor DarkGray }
Write-Host ''
