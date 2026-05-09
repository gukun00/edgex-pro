# 三包重构脚本 - 安全地移动文件并修改 package 声明

$ErrorActionPreference = "Stop"
$corePath = "C:\Users\77414\GolandProjects\edgex\internal\core"

Write-Host "开始三包重构..." -ForegroundColor Green

# 1. 创建子目录
Write-Host "创建子目录..." -ForegroundColor Yellow
New-Item -ItemType Directory -Force -Path "$corePath/managers", "$corePath/scheduler", "$corePath/services" | Out-Null

# 2. 定义文件分组
$managersFiles = @(
    "channel_manager.go", "channel_manager_v2.go",
    "northbound_manager.go", "northbound_manager_ext.go",
    "device_manager.go", "system_manager.go",
    "driver_manager.go", "config_persister.go",
    "channel_registry.go", "device_storage_manager.go"
)

$schedulerFiles = @(
    "device_scheduler.go", "collection_scheduler.go",
    "state_coordinator.go", "node_status.go",
    "rtt_manager.go", "mtu_manager.go", "gap_optimizer.go",
    "protocol_adapter.go", "device_adapter.go", "scheduler.go"
)

$servicesFiles = @(
    "edge_compute_manager.go", "shadow_core.go",
    "shadow_ingress.go", "virtual_shadow_engine.go",
    "shadow_device_optimizer.go", "pipeline.go"
)

# 3. 移动文件并修改 package 声明 (使用正确的 UTF-8 编码)
function Move-AndUpdatePackage {
    param([string[]]$files, [string]$destDir, [string]$newPackage)
    
    foreach ($file in $files) {
        $srcPath = Join-Path $corePath $file
        if (Test-Path $srcPath) {
            Write-Host "  处理: $file -> $newPackage" -ForegroundColor Cyan
            
            # 读取文件内容 (保持原始编码)
            $content = Get-Content $srcPath -Raw -Encoding UTF8
            
            # 替换 package 声明
            $content = $content -replace '^package core(\s*$)', "package $newPackage`$1"
            
            # 写回文件 (UTF-8 without BOM)
            $utf8NoBom = New-Object System.Text.UTF8Encoding $false
            [System.IO.File]::WriteAllText($srcPath, $content, $utf8NoBom)
            
            # 移动到目标目录
            Move-Item -Path $srcPath -Destination (Join-Path $destDir $file) -Force
        }
    }
}

Write-Host "移动 managers 文件..." -ForegroundColor Yellow
Move-AndUpdatePackage $managersFiles "$corePath/managers" "managers"

Write-Host "移动 scheduler 文件..." -ForegroundColor Yellow  
Move-AndUpdatePackage $schedulerFiles "$corePath/scheduler" "scheduler"

Write-Host "移动 services 文件..." -ForegroundColor Yellow
Move-AndUpdatePackage $servicesFiles "$corePath/services" "services"

Write-Host "File move complete!" -ForegroundColor Green
Write-Host "Next: Fix imports and compilation errors" -ForegroundColor Yellow
