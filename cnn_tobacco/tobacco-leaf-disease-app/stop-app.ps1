param(
    [switch]$Force
)

$ErrorActionPreference = "Continue"

# Port yang mungkin dipakai aplikasi:
#   8080  backend Go
#   5173  frontend mode pengembangan
#   5174  dipakai Vite otomatis kalau 5173 sedang terisi
#   4173  frontend mode produksi (npm run preview)
$Ports = @(8080, 5173, 5174, 4173)

function Write-Info($Message) { Write-Host "[INFO] $Message" -ForegroundColor Cyan }
function Write-Ok($Message) { Write-Host "[OK] $Message" -ForegroundColor Green }
function Write-Warn($Message) { Write-Host "[WARN] $Message" -ForegroundColor Yellow }
function Write-Err($Message) { Write-Host "[ERROR] $Message" -ForegroundColor Red }

Write-Info "Mencari proses aplikasi pada port $($Ports -join ', ')..."

$items = @()
foreach ($port in $Ports) {
    $connections = Get-NetTCPConnection -LocalPort $port -ErrorAction SilentlyContinue
    foreach ($connection in $connections) {
        if ($connection.OwningProcess -and $connection.OwningProcess -ne 0) {
            $process = Get-Process -Id $connection.OwningProcess -ErrorAction SilentlyContinue
            if ($null -ne $process) {
                $items += [PSCustomObject]@{
                    Port = $port
                    ProcessId = $process.Id
                    ProcessName = $process.ProcessName
                    Path = $process.Path
                }
            }
        }
    }
}

$items = $items | Sort-Object Port, ProcessId -Unique

if ($items.Count -eq 0) {
    Write-Ok "Tidak ada proses yang memakai port $($Ports -join ', ')."
    exit 0
}

Write-Warn "Proses berikut ditemukan:"
$items | Format-Table -AutoSize

if (!$Force) {
    $answer = Read-Host "Hentikan proses di atas? Ketik Y untuk lanjut"
    if ($answer -notin @("Y", "y")) {
        Write-Warn "Dibatalkan. Tidak ada proses yang dihentikan."
        exit 0
    }
}

foreach ($item in $items) {
    try {
        Stop-Process -Id $item.ProcessId -Force -ErrorAction Stop
        Write-Ok "Proses dihentikan: port=$($item.Port), pid=$($item.ProcessId), name=$($item.ProcessName)"
    }
    catch {
        Write-Err "Gagal menghentikan pid $($item.ProcessId): $($_.Exception.Message)"
    }
}

Write-Ok "Stop app selesai."
