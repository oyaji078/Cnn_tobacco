$ErrorActionPreference = "Stop"

$version = "1.25.0"
$root = Split-Path -Parent (Split-Path -Parent $MyInvocation.MyCommand.Path)
$runtimeDir = Join-Path $root "runtime"
$zipPath = Join-Path $runtimeDir "onnxruntime-win-x64-$version.zip"
$extractDir = Join-Path $runtimeDir "onnxruntime-win-x64-$version"
$dllSource = Join-Path $extractDir "lib\onnxruntime.dll"
$dllTarget = Join-Path $runtimeDir "onnxruntime.dll"
$url = "https://github.com/microsoft/onnxruntime/releases/download/v$version/onnxruntime-win-x64-$version.zip"

New-Item -ItemType Directory -Force -Path $runtimeDir | Out-Null

if (!(Test-Path $zipPath)) {
    Invoke-WebRequest -Uri $url -OutFile $zipPath
}

if (!(Test-Path $extractDir)) {
    Expand-Archive -Path $zipPath -DestinationPath $runtimeDir -Force
}

Copy-Item -Path $dllSource -Destination $dllTarget -Force
Write-Host "onnxruntime.dll tersedia di $dllTarget"
