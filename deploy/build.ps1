param(
    [string]$Out = "dist",
    [Parameter(Mandatory = $true)]
    [string]$WorkflowsRoot
)

$ErrorActionPreference = "Stop"
$RepoRoot = Split-Path -Parent $PSScriptRoot
if (-not (Test-Path -LiteralPath $WorkflowsRoot -PathType Container)) {
    throw "workflows root does not exist: $WorkflowsRoot"
}
if ((Test-Path -LiteralPath $Out) -and (Get-ChildItem -LiteralPath $Out -Force | Select-Object -First 1)) {
    throw "output directory must be new or empty: $Out"
}
New-Item -ItemType Directory -Force -Path $Out | Out-Null
$OutAbs = (Resolve-Path -LiteralPath $Out).Path
$Workflows = (Resolve-Path -LiteralPath $WorkflowsRoot).Path
$env:GOWORK = "off"
if (-not $env:CGO_ENABLED) { $env:CGO_ENABLED = "0" }

function Invoke-BuildCommand {
    param([string]$Directory, [string]$Name)
    Push-Location $Directory
    try {
        & go build -trimpath -o (Join-Path $OutAbs (Join-Path "bin" $Name)) "./cmd/$Name"
        if ($LASTEXITCODE -ne 0) {
            throw "go build failed for $Name"
        }
    } finally {
        Pop-Location
    }
}

New-Item -ItemType Directory -Force -Path (Join-Path $OutAbs "bin"), (Join-Path $OutAbs "config") | Out-Null

foreach ($name in @("lionrpa-dataset-api", "lionrpa-dataset-backfill", "lionrpa-status", "lionrpa-backup", "lionrpa-restore", "lionrpa-media-archive")) {
    Invoke-BuildCommand -Directory $RepoRoot -Name $name
}
foreach ($name in @("wechat-account-api", "wechat-account-admin", "wechat-account-keeper", "wechat-task-enqueue", "wechat-task-worker")) {
    Invoke-BuildCommand -Directory (Join-Path $Workflows "wechat") -Name $name
}
Invoke-BuildCommand -Directory (Join-Path $Workflows "xiaohongshu") -Name "xiaohongshu-task-worker"

Copy-Item -LiteralPath (Join-Path $RepoRoot "deploy\config\rpa.production.example.json") -Destination (Join-Path $OutAbs "config\rpa.example.json")
Copy-Item -LiteralPath (Join-Path $Workflows "wechat\configs\wechat.example.json") -Destination (Join-Path $OutAbs "config\wechat.example.json")
Copy-Item -LiteralPath (Join-Path $Workflows "xiaohongshu\configs\xiaohongshu.example.json") -Destination (Join-Path $OutAbs "config\xiaohongshu.example.json")
New-Item -ItemType Directory -Force -Path (Join-Path $OutAbs "env"), (Join-Path $OutAbs "systemd"), (Join-Path $OutAbs "nginx"), (Join-Path $OutAbs "logrotate") | Out-Null
Get-ChildItem -LiteralPath (Join-Path $RepoRoot "deploy\env") -File | Copy-Item -Destination (Join-Path $OutAbs "env")
Get-ChildItem -LiteralPath (Join-Path $RepoRoot "deploy\systemd") -File | Copy-Item -Destination (Join-Path $OutAbs "systemd")
Copy-Item -LiteralPath (Join-Path $RepoRoot "deploy\nginx\lionrpa.conf") -Destination (Join-Path $OutAbs "nginx\lionrpa.conf")
Get-ChildItem -LiteralPath (Join-Path $RepoRoot "deploy\logrotate") -File | Copy-Item -Destination (Join-Path $OutAbs "logrotate")
Copy-Item -LiteralPath (Join-Path $RepoRoot "deploy\README.md") -Destination (Join-Path $OutAbs "README.md")

$git = Get-Command git -ErrorAction SilentlyContinue
if ($git) {
    $coreVersion = (& git -C $RepoRoot describe --tags --always --dirty 2>$null)
    $workflowVersion = (& git -C $Workflows describe --tags --always --dirty 2>$null)
    if (-not $coreVersion) { $coreVersion = "unknown" }
    if (-not $workflowVersion) { $workflowVersion = "unknown" }
} else {
    $coreVersion = "unknown"
    $workflowVersion = "unknown"
}
Set-Content -LiteralPath (Join-Path $OutAbs "CORE_VERSION") -Value $coreVersion -Encoding ascii
Set-Content -LiteralPath (Join-Path $OutAbs "WORKFLOWS_VERSION") -Value $workflowVersion -Encoding ascii
Write-Host "built LionRPA bundle: $OutAbs"
