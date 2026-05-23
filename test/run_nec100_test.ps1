# NEC100 Test Tool - PowerShell Script

Write-Host "========================================" -ForegroundColor Cyan
Write-Host "  NEC100 Test Tool" -ForegroundColor Cyan
Write-Host "========================================" -ForegroundColor Cyan
Write-Host ""

while ($true) {
    Write-Host "Select test mode:" -ForegroundColor Yellow
    Write-Host "[1] Small test (2 ch x 5 dev x 10 pts = 100 pts)"
    Write-Host "[2] Medium test (10 ch x 20 dev x 20 pts = 4000 pts)"
    Write-Host "[3] Large test (50 ch x 100 dev x 30 pts = 150000 pts)"
    Write-Host "[4] Stress test 1M (100 ch x 200 dev x 50 pts = 1000000 pts)"
    Write-Host "[5] Custom config"
    Write-Host "[C] Cleanup only"
    Write-Host "[Q] Quit"
    Write-Host ""
    
    $choice = Read-Host "Enter choice (1/2/3/4/5/C/Q)"
    Write-Host ""
    
    $mode = "normal"
    $channels = 0
    $devices = 0
    $points = 0
    $cleanup = $false
    
    switch ($choice.ToUpper()) {
        "1" {
            Write-Host ">>> Running small test..." -ForegroundColor Green
            $channels = 2
            $devices = 5
            $points = 10
        }
        "2" {
            Write-Host ">>> Running medium test..." -ForegroundColor Green
            $channels = 10
            $devices = 20
            $points = 20
        }
        "3" {
            Write-Host ">>> Running large test..." -ForegroundColor Green
            $channels = 50
            $devices = 100
            $points = 30
        }
        "4" {
            Write-Host ">>> Running 1M stress test..." -ForegroundColor Green
            $mode = "stress_1m"
            $channels = 100
            $devices = 200
            $points = 50
        }
        "5" {
            Write-Host ">>> Custom config..." -ForegroundColor Green
            $channels = Read-Host "Enter channel count (default: 2)"
            if ([string]::IsNullOrWhiteSpace($channels)) { $channels = 2 }
            $devices = Read-Host "Enter devices per channel (default: 5)"
            if ([string]::IsNullOrWhiteSpace($devices)) { $devices = 5 }
            $points = Read-Host "Enter points per device (default: 10)"
            if ([string]::IsNullOrWhiteSpace($points)) { $points = 10 }
        }
        "C" {
            Write-Host ">>> Cleanup test data..." -ForegroundColor Green
            & go run ./cmd/test_nec100 -cleanup
            if ($LASTEXITCODE -ne 0) {
                Write-Host "FAILED: Cleanup error!" -ForegroundColor Red
                Write-Host ""
                Write-Host "Press any key to continue..."
                $null = $Host.UI.RawUI.ReadKey("NoEcho,IncludeKeyDown")
            } else {
                Write-Host "SUCCESS: Cleanup done!" -ForegroundColor Green
                Write-Host ""
                Write-Host "Press any key to continue..."
                $null = $Host.UI.RawUI.ReadKey("NoEcho,IncludeKeyDown")
            }
            continue
        }
        "Q" {
            Write-Host "Goodbye!" -ForegroundColor Yellow
            exit
        }
        default {
            Write-Host "Invalid choice, try again" -ForegroundColor Red
            Write-Host ""
            continue
        }
    }
    
    # Check if cleanup needed
    $cleanupChoice = Read-Host "Cleanup old data first? (Y/N, default: N)"
    if ($cleanupChoice.ToUpper() -eq "Y") {
        $cleanup = $true
    }
    
    Write-Host ""
    Write-Host "========================================" -ForegroundColor Cyan
    Write-Host "Test Configuration:" -ForegroundColor Cyan
    Write-Host "  Mode: $mode"
    Write-Host "  Channels: $channels"
    Write-Host "  Devices/Ch: $devices"
    Write-Host "  Points/Dev: $points"
    Write-Host "========================================" -ForegroundColor Cyan
    Write-Host ""
    Write-Host "Starting test..." -ForegroundColor Green
    Write-Host ""
    
    # Build command
    $args = @()
    if ($mode -eq "stress_1m") {
        $args += "-mode=stress_1m"
    } else {
        $args += "-channels=$channels"
        $args += "-devices=$devices"
        $args += "-points=$points"
    }
    if ($cleanup) {
        $args += "-cleanup"
    }
    
    & go run ./cmd/test_nec100 @args
    
    if ($LASTEXITCODE -ne 0) {
        Write-Host ""
        Write-Host "FAILED: Test execution error!" -ForegroundColor Red
    } else {
        Write-Host ""
        Write-Host "========================================" -ForegroundColor Cyan
        Write-Host "SUCCESS: Test completed!" -ForegroundColor Green
        Write-Host "========================================" -ForegroundColor Cyan
    }
    
    Write-Host ""
    Write-Host "Press any key to continue..."
    $null = $Host.UI.RawUI.ReadKey("NoEcho,IncludeKeyDown")
    Write-Host ""
}
