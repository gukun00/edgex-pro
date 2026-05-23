@echo off
chcp 65001 >nul
echo ========================================
echo   NEC100 测试工具 - TDengine 自动分配
echo ========================================
echo.

REM 清理旧数据
echo [步骤 1] 清理旧测试数据...
go run .\cmd\test_nec100\main.go -cleanup -tdengine
if errorlevel 1 (
    echo ❌ 清理失败
    pause
    exit /b 1
)
echo.

REM 生成小规模测试数据 (10 台设备 → 1 个 TDengine 通道)
echo [步骤 2] 生成小规模测试数据 (10 台设备)...
go run .\cmd\test_nec100\main.go -channels=2 -devices=5 -points=10 -tdengine
if errorlevel 1 (
    echo ❌ 生成失败
    pause
    exit /b 1
)
echo.

REM 查询数据库验证
echo [步骤 3] 验证生成的 TDengine 通道...
echo 请在 SQLite 中执行以下 SQL:
echo.
echo SELECT id, name, enable, json_array_length(device_ids) as device_count
echo FROM northbound_tdengine
echo WHERE id LIKE 'TEST_NEC-td-%%'
echo ORDER BY id;
echo.

echo ========================================
echo   ✅ 测试完成!
echo ========================================
pause
