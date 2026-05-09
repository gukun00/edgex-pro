# IEC 104 驱动测试脚本
# 使用前请确保网关已启动

$BASE_URL = "http://localhost:8080"

Write-Host "=== IEC 104 驱动功能测试 ===" -ForegroundColor Cyan
Write-Host ""

# 1. 创建 IEC 104 通道
Write-Host "1. 创建 IEC 104 通道..." -ForegroundColor Yellow
$channelData = @{
    id = "iec104_test_channel"
    name = "IEC104测试通道"
    protocol = "iec104"
    enable = $true
    config = @{
        ip = "192.168.1.100"
        port = 2404
        common_address = 1
    }
} | ConvertTo-Json -Depth 10

try {
    $response = Invoke-RestMethod -Uri "$BASE_URL/api/channels" -Method Post -Body $channelData -ContentType "application/json"
    Write-Host "   ✅ 通道创建成功" -ForegroundColor Green
} catch {
    Write-Host "   ❌ 通道创建失败: $_" -ForegroundColor Red
}

Write-Host ""

# 2. 添加设备
Write-Host "2. 添加 RTU 设备..." -ForegroundColor Yellow
$deviceData = @{
    id = "rtu_device_001"
    name = "变电站RTU设备"
    enable = $true
    interval = 5000000000  # 5秒
    config = @{
        common_address = 1
    }
} | ConvertTo-Json -Depth 10

try {
    $response = Invoke-RestMethod -Uri "$BASE_URL/api/channels/iec104_test_channel/devices" -Method Post -Body $deviceData -ContentType "application/json"
    Write-Host "   ✅ 设备添加成功" -ForegroundColor Green
} catch {
    Write-Host "   ❌ 设备添加失败: $_" -ForegroundColor Red
}

Write-Host ""

# 3. 添加点位
Write-Host "3. 添加测试点位..." -ForegroundColor Yellow

$points = @(
    @{
        id = "breaker_1_status"
        name = "断路器1状态"
        address = "1"
        data_type = "bool"
        read_write = "R"
        description = "单点信息 - 断路器分合状态"
    },
    @{
        id = "voltage_a"
        name = "A相电压"
        address = "2001"
        data_type = "float32"
        unit = "V"
        scale = 1
        read_write = "R"
        description = "测量值 - A相电压"
    },
    @{
        id = "current_a"
        name = "A相电流"
        address = "2011"
        data_type = "float32"
        unit = "A"
        scale = 1
        read_write = "R"
        description = "测量值 - A相电流"
    },
    @{
        id = "active_power"
        name = "有功功率"
        address = "4001"
        data_type = "float32"
        unit = "kW"
        scale = 1
        read_write = "R"
        description = "测量值 - 总有功功率"
    },
    @{
        id = "breaker_control_1"
        name = "断路器1控制"
        address = "5001"
        data_type = "bool"
        read_write = "RW"
        description = "单命令 - 0=分闸, 1=合闸"
    }
)

foreach ($point in $points) {
    $pointData = $point | ConvertTo-Json -Depth 10
    try {
        $response = Invoke-RestMethod -Uri "$BASE_URL/api/channels/iec104_test_channel/devices/rtu_device_001/points" -Method Post -Body $pointData -ContentType "application/json"
        Write-Host "   ✅ 点位添加成功: $($point.name)" -ForegroundColor Green
    } catch {
        Write-Host "   ❌ 点位添加失败: $($point.name) - $_" -ForegroundColor Red
    }
}

Write-Host ""

# 4. 启动通道
Write-Host "4. 启动通道采集..." -ForegroundColor Yellow
try {
    $response = Invoke-RestMethod -Uri "$BASE_URL/api/channels/iec104_test_channel/start" -Method Post
    Write-Host "   ✅ 通道启动成功" -ForegroundColor Green
} catch {
    Write-Host "   ❌ 通道启动失败: $_" -ForegroundColor Red
}

Write-Host ""

# 5. 查看通道状态
Write-Host "5. 查看通道状态..." -ForegroundColor Yellow
try {
    $response = Invoke-RestMethod -Uri "$BASE_URL/api/channels/iec104_test_channel" -Method Get
    Write-Host "   通道名称: $($response.name)" -ForegroundColor Cyan
    Write-Host "   协议类型: $($response.protocol)" -ForegroundColor Cyan
    Write-Host "   启用状态: $($response.enable)" -ForegroundColor Cyan
    Write-Host "   设备数量: $($response.devices.Count)" -ForegroundColor Cyan
} catch {
    Write-Host "   ❌ 获取通道状态失败: $_" -ForegroundColor Red
}

Write-Host ""

# 6. 查看设备列表
Write-Host "6. 查看设备列表..." -ForegroundColor Yellow
try {
    $response = Invoke-RestMethod -Uri "$BASE_URL/api/channels/iec104_test_channel/devices" -Method Get
    foreach ($device in $response) {
        Write-Host "   设备ID: $($device.id)" -ForegroundColor Cyan
        Write-Host "   设备名称: $($device.name)" -ForegroundColor Cyan
        Write-Host "   点位数量: $($device.points.Count)" -ForegroundColor Cyan
        Write-Host ""
    }
} catch {
    Write-Host "   ❌ 获取设备列表失败: $_" -ForegroundColor Red
}

Write-Host ""
Write-Host "=== 测试完成 ===" -ForegroundColor Cyan
Write-Host ""
Write-Host "提示:" -ForegroundColor Yellow
Write-Host "1. 如果 IEC 104 服务器未运行，连接会失败但配置已保存" -ForegroundColor Gray
Write-Host "2. 可以通过 Web UI 查看实时数据" -ForegroundColor Gray
Write-Host "3. 数据库位置: data/gateway.db" -ForegroundColor Gray
Write-Host "4. 日志文件: logs/gateway.log" -ForegroundColor Gray
