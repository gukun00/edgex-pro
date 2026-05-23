@echo off
chcp 65001 >nul
setlocal enabledelayedexpansion

REM ========================================
REM   NEC100 Test Tool v2.0 - Enhanced
REM   Southbound + Northbound Auto-Balance
REM ========================================

:menu
cls
echo ========================================
echo   NEC100 Test Tool v2.0
echo   Southbound + Northbound Auto-Balance
echo ========================================
echo.
echo Quick Test Modes:
echo [1] Small test      (2x5x10 = 100 pts)
echo [2] Medium test     (10x20x20 = 4000 pts)
echo [3] Large test      (50x100x30 = 150K pts)
echo [4] Stress 1M       (100x200x50 = 1M pts)
echo.
echo Advanced Options:
echo [T] TDengine auto-balance (max 200 dev/channel)
echo [5] Custom config
echo.
echo Maintenance:
echo [C] Cleanup only
echo [V] Verify database
echo [Q] Quit
echo.
set /p choice=Enter choice: 

if /i "%choice%"=="1" goto test_small
if /i "%choice%"=="2" goto test_medium
if /i "%choice%"=="3" goto test_large
if /i "%choice%"=="4" goto test_stress
if /i "%choice%"=="5" goto test_custom
if /i "%choice%"=="T" goto test_tdengine
if /i "%choice%"=="C" goto do_cleanup
if /i "%choice%"=="V" goto verify_db
if /i "%choice%"=="Q" goto quit
echo Invalid choice!
pause
goto menu

:test_small
set MODE=normal
set CH=2
set DEV=5
set PTS=10
goto ask_cleanup

:test_medium
set MODE=normal
set CH=10
set DEV=20
set PTS=20
goto ask_cleanup

:test_large
set MODE=normal
set CH=50
set DEV=100
set PTS=30
goto ask_cleanup

:test_stress
set MODE=stress_1m
set CH=100
set DEV=200
set PTS=50
goto ask_cleanup

:test_custom
set MODE=normal
echo.
set /p CH=Channels (default 2): 
set /p DEV=Devices/ch (default 5): 
set /p PTS=Points/dev (default 10): 
if "%CH%"=="" set CH=2
if "%DEV%"=="" set DEV=5
if "%PTS%"=="" set PTS=10
goto ask_cleanup

:test_tdengine
echo.
echo ╔════════════════════════════════════════╗
echo ║  TDengine Auto-Balance Configuration  ║
echo ╚════════════════════════════════════════╝
echo.
echo Features:
echo   - Automatically creates northbound TDengine channels
echo   - Max 200 devices per channel (auto-calculated)
echo   - Even distribution across channels
echo.
echo Example: 500 devices → 3 TDengine channels (200+200+100)
echo.
set /p CH=Number of southbound channels (default 5): 
set /p DEV=Devices per channel (default 100): 
set /p PTS=Points per device (default 10): 
if "%CH%"=="" set CH=5
if "%DEV%"=="" set DEV=100
if "%PTS%"=="" set PTS=10

REM Calculate total devices and expected TDengine channels
set /a TOTAL_DEV=%CH% * %DEV%
set /a NB_CHANNELS=(%TOTAL_DEV% + 199) / 200

echo.
echo ┌─────────────────────────────────────┐
echo │ Summary:                            │
echo │   Southbound channels: %CH%
echo │   Devices per channel: %DEV%
echo │   Total devices: %TOTAL_DEV%
echo │   Expected TDengine channels: %NB_CHANNELS%
echo │   Points per device: %PTS%
echo └─────────────────────────────────────┘
echo.
set MODE=tdengine
goto ask_cleanup

:ask_cleanup
echo.
if /i "%MODE%"=="tdengine" (
    echo Note: TDengine northbound channels will be created automatically.
    set /p CL=Cleanup old data first? (Y/N, default Y): 
    if "%CL%"=="" set CL=Y
) else (
    set /p CL=Cleanup old data first? (Y/N, default N): 
    if "%CL%"=="" set CL=N
)
if /i "%CL%"=="Y" goto run_with_cleanup
goto run_without_cleanup

:run_with_cleanup
echo.
echo Running with cleanup...
if /i "%MODE%"=="stress_1m" goto exec_stress_cleanup
if /i "%MODE%"=="tdengine" goto exec_tdengine_cleanup
goto exec_normal_cleanup

:run_without_cleanup
echo.
echo Running without cleanup...
if /i "%MODE%"=="stress_1m" goto exec_stress
if /i "%MODE%"=="tdengine" goto exec_tdengine
goto exec_normal

:exec_stress_cleanup
go run ./cmd/test_nec100 -mode=stress_1m -cleanup
goto check

:exec_normal_cleanup
go run ./cmd/test_nec100 -channels=%CH% -devices=%DEV% -points=%PTS% -cleanup
goto check

:exec_stress
go run ./cmd/test_nec100 -mode=stress_1m
goto check

:exec_normal
go run ./cmd/test_nec100 -channels=%CH% -devices=%DEV% -points=%PTS%
goto check

:exec_tdengine_cleanup
go run ./cmd/test_nec100 -channels=%CH% -devices=%DEV% -points=%PTS% -cleanup -tdengine
goto check

:exec_tdengine
go run ./cmd/test_nec100 -channels=%CH% -devices=%DEV% -points=%PTS% -tdengine
goto check

:check
if errorlevel 1 goto failed
echo.
echo SUCCESS!
pause
goto menu

:failed
echo.
echo FAILED! Check the error messages above.
pause
goto menu

:do_cleanup
echo.
echo ╔════════════════════════════════════════╗
echo ║         Cleanup Options               ║
echo ╚════════════════════════════════════════╝
echo.
echo [1] Southbound channels only
echo [2] TDengine northbound channels only
echo [3] Both southbound and TDengine
echo [Q] Back to menu
echo.
set /p CLEAN_OPT=Select option: 

if /i "%CLEAN_OPT%"=="1" goto clean_southbound_only
if /i "%CLEAN_OPT%"=="2" goto clean_tdengine_only
if /i "%CLEAN_OPT%"=="3" goto clean_both
if /i "%CLEAN_OPT%"=="Q" goto menu
echo Invalid choice!
pause
goto do_cleanup

:clean_southbound_only
echo.
echo Cleaning up southbound channels...
go run ./cmd/test_nec100 -cleanup
if errorlevel 1 goto cleanup_fail
echo ✓ SUCCESS! Southbound channels cleaned.
pause
goto menu

:clean_tdengine_only
echo.
echo Cleaning up TDengine northbound channels...
go run ./cmd/test_nec100 -cleanup -tdengine-only
if errorlevel 1 goto cleanup_fail
echo ✓ SUCCESS! TDengine channels cleaned.
pause
goto menu

:clean_both
echo.
echo Cleaning up both southbound and TDengine channels...
go run ./cmd/test_nec100 -cleanup -tdengine
if errorlevel 1 goto cleanup_fail
echo ✓ SUCCESS! All test data cleaned.
pause
goto menu

:cleanup_fail
echo.
echo ✗ FAILED! Check error messages above.
pause
goto menu

:verify_db
echo.
echo ╔════════════════════════════════════════╗
echo ║     Database Verification Report      ║
echo ╚════════════════════════════════════════╝
echo.

REM Check if sqlite3 is available
where sqlite3 >nul 2>&1
if errorlevel 1 (
    echo [Warning] sqlite3 command not found in PATH
    echo Please install SQLite or use a GUI tool to verify
    echo.
    echo Suggested SQL queries:
    echo   SELECT COUNT(*) FROM channels WHERE id LIKE 'TEST_NEC%%';
    echo   SELECT COUNT(*) FROM devices WHERE channel_id LIKE 'TEST_NEC-%%';
    echo   SELECT COUNT(*) FROM points WHERE device_id LIKE 'TEST_NEC-%%';
    echo   SELECT id, name, json_array_length(device_ids) as dev_count FROM northbound_tdengine WHERE id LIKE 'TEST_NEC-%%';
    pause
    goto menu
)

echo Querying database...
echo.

echo --- Southbound Channels ---
sqlite3 data/gateway.db "SELECT id, name, protocol, enable FROM channels WHERE id LIKE 'TEST_NEC-%%' ORDER BY id;"
echo.

echo --- Device Count by Channel ---
sqlite3 data/gateway.db "SELECT channel_id, COUNT(*) as device_count FROM devices WHERE channel_id LIKE 'TEST_NEC-%%' GROUP BY channel_id ORDER BY channel_id;"
echo.

echo --- Point Count Sample (first 10 devices) ---
sqlite3 data/gateway.db "SELECT device_id, COUNT(*) as point_count FROM points WHERE device_id LIKE 'TEST_NEC-%%' GROUP BY device_id LIMIT 10;"
echo.

echo --- Northbound TDengine Channels ---
sqlite3 data/gateway.db "SELECT id, name, enable, json_array_length(device_ids) as device_count FROM northbound_tdengine WHERE id LIKE 'TEST_NEC-%%' ORDER BY id;"
echo.

echo --- Summary ---
sqlite3 data/gateway.db "SELECT 'Southbound Channels' as type, COUNT(*) as count FROM channels WHERE id LIKE 'TEST_NEC-%%' UNION ALL SELECT 'Total Devices', COUNT(*) FROM devices WHERE channel_id LIKE 'TEST_NEC-%%' UNION ALL SELECT 'Total Points', COUNT(*) FROM points WHERE device_id LIKE 'TEST_NEC-%%' UNION ALL SELECT 'TDengine Channels', COUNT(*) FROM northbound_tdengine WHERE id LIKE 'TEST_NEC-%%';"
echo.

pause
goto menu

:quit
echo.
echo Thank you for using NEC100 Test Tool!
echo Goodbye!
exit /b 0
