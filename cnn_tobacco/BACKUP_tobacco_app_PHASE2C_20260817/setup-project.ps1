param(
    [switch]$InstallSystemDependencies,
    [switch]$IncludeTraining,
    [switch]$IncludeTunnelTool,
    [switch]$Force,
    [switch]$CheckOnly,
    [switch]$StartApp,
    [switch]$Tunnel
)

$ErrorActionPreference = "Continue"

$ProjectRoot = Split-Path -Parent $MyInvocation.MyCommand.Path
$BackendDir = Join-Path $ProjectRoot "backend-go"
$FrontendDir = Join-Path $ProjectRoot "frontend"
$TrainingDir = Join-Path $ProjectRoot "training-python"
$ToolsDir = Join-Path $ProjectRoot "tools"

$EnvExamplePath = Join-Path $ProjectRoot ".env.example"
$EnvPath = Join-Path $ProjectRoot ".env"
$BackendGoMod = Join-Path $BackendDir "go.mod"
$FrontendPackageJson = Join-Path $FrontendDir "package.json"
$FrontendPackageLock = Join-Path $FrontendDir "package-lock.json"
$FrontendNodeModules = Join-Path $FrontendDir "node_modules"
$OnnxRuntimeDll = Join-Path $BackendDir "runtime\onnxruntime.dll"
$OnnxRuntimeSetup = Join-Path $BackendDir "scripts\setup_onnxruntime.ps1"
$BackendModelPath = Join-Path $BackendDir "models\best_model.onnx"
$TrainingModelPath = Join-Path $TrainingDir "models\best\best_model.onnx"
$TrainingVenvDir = Join-Path $TrainingDir ".venv"
$TrainingPythonExe = Join-Path $TrainingVenvDir "Scripts\python.exe"
$TrainingPipExe = Join-Path $TrainingVenvDir "Scripts\pip.exe"
$TrainingRequirements = Join-Path $TrainingDir "requirements.txt"
$TrainingInstallMarker = Join-Path $TrainingVenvDir ".requirements.installed"
$RunAppScript = Join-Path $ProjectRoot "run-app.ps1"

$KnownGoDir = "C:\Program Files\Go\bin"
$KnownGccDir = "C:\msys64\ucrt64\bin"
$KnownNodeDir = "C:\Program Files\nodejs"
$KnownMsysBash = "C:\msys64\usr\bin\bash.exe"

$script:FatalIssues = 0

function Write-Info($Message) { Write-Host "[INFO] $Message" -ForegroundColor Cyan }
function Write-Ok($Message) { Write-Host "[OK] $Message" -ForegroundColor Green }
function Write-Warn($Message) { Write-Host "[WARN] $Message" -ForegroundColor Yellow }
function Write-Err($Message) { Write-Host "[ERROR] $Message" -ForegroundColor Red }

function Add-FatalIssue($Message) {
    $script:FatalIssues++
    Write-Err $Message
}

function Add-ToPathIfExists($PathValue) {
    if ((Test-Path -LiteralPath $PathValue) -and ($env:PATH -notlike "*$PathValue*")) {
        $env:PATH = "$PathValue;$env:PATH"
    }
}

function Test-CommandExists($Name) {
    return $null -ne (Get-Command $Name -ErrorAction SilentlyContinue)
}

function Install-WingetPackage($PackageId, $DisplayName) {
    if ($CheckOnly) {
        Write-Warn "CheckOnly: would install $DisplayName with winget package $PackageId."
        return
    }

    if (!(Test-CommandExists "winget")) {
        Add-FatalIssue "winget is not available. Install $DisplayName manually."
        return
    }

    Write-Info "Installing $DisplayName with winget..."
    winget install --id $PackageId --exact --source winget --accept-package-agreements --accept-source-agreements
    if ($LASTEXITCODE -ne 0) {
        Add-FatalIssue "winget failed while installing $DisplayName."
    }
}

function Ensure-Command($Name, $DisplayName, $InstallHint, $WingetId = "") {
    if (Test-CommandExists $Name) {
        Write-Ok "$DisplayName found."
        return $true
    }

    if ($InstallSystemDependencies -and $WingetId -ne "") {
        Install-WingetPackage -PackageId $WingetId -DisplayName $DisplayName
        Add-KnownToolPaths
        if (Test-CommandExists $Name) {
            Write-Ok "$DisplayName found after installation."
            return $true
        }
        Write-Warn "$DisplayName may require opening a new PowerShell window after installation."
    }

    Add-FatalIssue "$DisplayName was not found. $InstallHint"
    return $false
}

function Add-KnownToolPaths {
    Add-ToPathIfExists $KnownGoDir
    Add-ToPathIfExists $KnownGccDir
    Add-ToPathIfExists $KnownNodeDir
    Add-ToPathIfExists (Join-Path $BackendDir "runtime")
}

function Ensure-Directory($PathValue) {
    if (Test-Path -LiteralPath $PathValue) {
        Write-Ok "Directory exists: $PathValue"
        return
    }

    if ($CheckOnly) {
        Write-Warn "CheckOnly: directory would be created: $PathValue"
        return
    }

    New-Item -ItemType Directory -Force -Path $PathValue | Out-Null
    Write-Ok "Created directory: $PathValue"
}

function Ensure-EnvFile {
    if (Test-Path -LiteralPath $EnvPath) {
        Write-Ok ".env already exists."
        return
    }

    if (!(Test-Path -LiteralPath $EnvExamplePath)) {
        Add-FatalIssue ".env.example was not found: $EnvExamplePath"
        return
    }

    if ($CheckOnly) {
        Write-Warn "CheckOnly: .env would be created from .env.example."
        return
    }

    Copy-Item -LiteralPath $EnvExamplePath -Destination $EnvPath -Force
    Write-Ok "Created .env from .env.example."
}

function Ensure-Msys2Gcc {
    if (Test-CommandExists "gcc") {
        Write-Ok "GCC found."
        return $true
    }

    if ($InstallSystemDependencies) {
        if (!(Test-Path -LiteralPath $KnownMsysBash)) {
            Install-WingetPackage -PackageId "MSYS2.MSYS2" -DisplayName "MSYS2"
        }

        if ((Test-Path -LiteralPath $KnownMsysBash) -and !$CheckOnly) {
            Write-Info "Installing MSYS2 UCRT64 GCC package..."
            & $KnownMsysBash -lc "pacman -Sy --noconfirm mingw-w64-ucrt-x86_64-gcc"
            if ($LASTEXITCODE -ne 0) {
                Add-FatalIssue "MSYS2 pacman failed while installing GCC."
            }
            Add-KnownToolPaths
        }
    }

    if (Test-CommandExists "gcc") {
        Write-Ok "GCC found."
        return $true
    }

    Add-FatalIssue "GCC was not found. Install MSYS2 UCRT64 and the mingw-w64-ucrt-x86_64-gcc package."
    return $false
}

function Invoke-RequiredCommand($Command, [string[]]$Arguments, $WorkingDirectory, $FailureMessage) {
    if ($CheckOnly) {
        Write-Warn "CheckOnly: would run '$Command $($Arguments -join ' ')' in $WorkingDirectory."
        return
    }

    Push-Location -LiteralPath $WorkingDirectory
    try {
        & $Command @Arguments
        if ($LASTEXITCODE -ne 0) {
            Add-FatalIssue "$FailureMessage Exit code: $LASTEXITCODE"
        }
    }
    finally {
        Pop-Location
    }
}

function Setup-OnnxRuntime {
    if ((Test-Path -LiteralPath $OnnxRuntimeDll) -and !$Force) {
        Write-Ok "ONNX Runtime DLL already exists."
        return
    }

    if (!(Test-Path -LiteralPath $OnnxRuntimeSetup)) {
        Add-FatalIssue "ONNX Runtime setup script was not found: $OnnxRuntimeSetup"
        return
    }

    if ($CheckOnly) {
        Write-Warn "CheckOnly: ONNX Runtime DLL would be downloaded/prepared."
        return
    }

    Write-Info "Preparing ONNX Runtime DLL..."
    powershell.exe -NoProfile -ExecutionPolicy Bypass -File $OnnxRuntimeSetup
    if ($LASTEXITCODE -ne 0) {
        Add-FatalIssue "ONNX Runtime setup failed."
    } elseif (Test-Path -LiteralPath $OnnxRuntimeDll) {
        Write-Ok "ONNX Runtime DLL is ready."
    } else {
        Add-FatalIssue "ONNX Runtime setup finished but DLL was not found."
    }
}

function Ensure-ModelFile {
    if (Test-Path -LiteralPath $BackendModelPath) {
        Write-Ok "Backend model exists: $BackendModelPath"
        return
    }

    if (Test-Path -LiteralPath $TrainingModelPath) {
        if ($CheckOnly) {
            Write-Warn "CheckOnly: model would be copied from training output to backend models."
            return
        }

        Ensure-Directory (Split-Path -Parent $BackendModelPath)
        Copy-Item -LiteralPath $TrainingModelPath -Destination $BackendModelPath -Force
        Write-Ok "Copied training model to backend: $BackendModelPath"
        return
    }

    Write-Warn "best_model.onnx was not found. Prediction requires a model at: $BackendModelPath"
    Write-Warn "If this is a fresh machine, run .\train-model.ps1 after setup, or copy an existing best_model.onnx into backend-go\models."
}

function Setup-FrontendDependencies {
    if (!(Test-Path -LiteralPath $FrontendPackageJson)) {
        Add-FatalIssue "Frontend package.json was not found: $FrontendPackageJson"
        return
    }

    $nodeOk = Ensure-Command "node" "Node.js" "Install Node.js LTS." "OpenJS.NodeJS.LTS"
    $npmOk = Ensure-Command "npm" "npm" "Install Node.js LTS, which includes npm." "OpenJS.NodeJS.LTS"
    if (!($nodeOk -and $npmOk)) {
        return
    }

    Write-Ok "Node.js version: $((node --version) -join ' ')"
    Write-Ok "npm version: $((npm --version) -join ' ')"

    if ((Test-Path -LiteralPath $FrontendNodeModules) -and !$Force) {
        Write-Ok "Frontend node_modules already exists."
        return
    }

    $installArgs = @("install")
    if ((Test-Path -LiteralPath $FrontendPackageLock) -and !(Test-Path -LiteralPath $FrontendNodeModules)) {
        $installArgs = @("ci")
    }

    Write-Info "Installing frontend dependencies with npm $($installArgs -join ' ')..."
    Invoke-RequiredCommand -Command "npm" -Arguments $installArgs -WorkingDirectory $FrontendDir -FailureMessage "Frontend dependency installation failed."
}

function Setup-BackendDependencies {
    if (!(Test-Path -LiteralPath $BackendGoMod)) {
        Add-FatalIssue "Backend go.mod was not found: $BackendGoMod"
        return
    }

    $goOk = Ensure-Command "go" "Go" "Install Go for Windows." "GoLang.Go"
    $gccOk = Ensure-Msys2Gcc
    if (!($goOk -and $gccOk)) {
        return
    }

    $env:CGO_ENABLED = "1"
    $env:GOOS = "windows"
    $env:GOARCH = "amd64"

    Write-Ok "Go version: $((go version) -join ' ')"
    Write-Info "Downloading backend Go modules..."
    Invoke-RequiredCommand -Command "go" -Arguments @("mod", "download") -WorkingDirectory $BackendDir -FailureMessage "Go module download failed."
}

function Setup-TrainingDependencies {
    if (!$IncludeTraining) {
        Write-Info "Skipping Python training dependencies. Use -IncludeTraining to create .venv and install requirements."
        return
    }

    if (!(Test-Path -LiteralPath $TrainingRequirements)) {
        Add-FatalIssue "Training requirements.txt was not found: $TrainingRequirements"
        return
    }

    $pythonOk = Ensure-Command "python" "Python" "Install Python 3.11 for Windows." "Python.Python.3.11"
    if (!$pythonOk) {
        return
    }

    if (!(Test-Path -LiteralPath $TrainingVenvDir)) {
        Write-Info "Creating Python virtual environment for training..."
        Invoke-RequiredCommand -Command "python" -Arguments @("-m", "venv", ".venv") -WorkingDirectory $TrainingDir -FailureMessage "Python venv creation failed."
    } else {
        Write-Ok "Training .venv already exists."
    }

    if (!(Test-Path -LiteralPath $TrainingPipExe)) {
        Add-FatalIssue "Training pip executable was not found: $TrainingPipExe"
        return
    }

    $shouldInstall = $Force
    if (!$shouldInstall) {
        if (!(Test-Path -LiteralPath $TrainingInstallMarker)) {
            $shouldInstall = $true
        } else {
            $marker = Get-Item -LiteralPath $TrainingInstallMarker
            $requirements = Get-Item -LiteralPath $TrainingRequirements
            $shouldInstall = $marker.LastWriteTime -lt $requirements.LastWriteTime
        }
    }

    if (!$shouldInstall) {
        Write-Ok "Training Python requirements already look current."
        return
    }

    Write-Info "Installing Python training requirements. This can take several minutes."
    Invoke-RequiredCommand -Command $TrainingPipExe -Arguments @("install", "-r", $TrainingRequirements) -WorkingDirectory $TrainingDir -FailureMessage "Training requirements installation failed."

    if (!$CheckOnly -and $script:FatalIssues -eq 0) {
        Set-Content -LiteralPath $TrainingInstallMarker -Value (Get-Date).ToString("s")
        Write-Ok "Training Python requirements are ready."
    }
}

function Setup-Cloudflared {
    if (!$IncludeTunnelTool) {
        Write-Info "Skipping cloudflared setup. run-tunnel.ps1 can also download it when needed."
        return
    }

    if (Test-CommandExists "cloudflared") {
        Write-Ok "cloudflared found in PATH."
        return
    }

    $localExe = Join-Path $ToolsDir "cloudflared.exe"
    if ((Test-Path -LiteralPath $localExe) -and !$Force) {
        Write-Ok "cloudflared exists: $localExe"
        return
    }

    if ($CheckOnly) {
        Write-Warn "CheckOnly: cloudflared would be downloaded to $localExe."
        return
    }

    Ensure-Directory $ToolsDir
    $downloadUrl = "https://github.com/cloudflare/cloudflared/releases/latest/download/cloudflared-windows-amd64.exe"
    Write-Info "Downloading cloudflared..."
    try {
        Invoke-WebRequest -Uri $downloadUrl -OutFile $localExe -UseBasicParsing
        Write-Ok "cloudflared is ready: $localExe"
    }
    catch {
        Add-FatalIssue "Failed to download cloudflared: $($_.Exception.Message)"
    }
}

Write-Host ""
Write-Info "Tobacco Leaf Disease App setup"
Write-Info "Project root: $ProjectRoot"
Write-Host ""

Set-ExecutionPolicy -Scope Process -ExecutionPolicy Bypass -Force
Add-KnownToolPaths

Ensure-Directory (Join-Path $BackendDir "data")
Ensure-Directory (Join-Path $BackendDir "models")
Ensure-Directory (Join-Path $BackendDir "runtime")
Ensure-Directory (Join-Path $BackendDir "storage\uploaded_images")
Ensure-Directory (Join-Path $BackendDir "storage\visualizations")
Ensure-EnvFile
Setup-OnnxRuntime
Ensure-ModelFile
Setup-BackendDependencies
Setup-FrontendDependencies
Setup-TrainingDependencies
Setup-Cloudflared

Write-Host ""
if ($script:FatalIssues -gt 0) {
    Write-Err "Setup finished with $script:FatalIssues issue(s). Fix the messages above, then run this script again."
    exit 1
}

Write-Ok "Setup complete."
Write-Info "Run the app with: .\run-app.ps1"
Write-Info "Run HTTPS tunnel with: .\run-tunnel.ps1"

if (($StartApp -or $Tunnel) -and !$CheckOnly) {
    if (!(Test-Path -LiteralPath $RunAppScript)) {
        Add-FatalIssue "run-app.ps1 was not found: $RunAppScript"
        exit 1
    }

    if ($Tunnel) {
        Write-Info "Starting app with HTTPS tunnel..."
        & $RunAppScript -Tunnel
    } else {
        Write-Info "Starting app..."
        & $RunAppScript
    }
    exit $LASTEXITCODE
}
