package main

import (
	"flag"
	"fmt"
	"log"
	"time"

	// 导入所有驱动包以触发 init() 注册
	_ "edge-gateway/internal/driver/bacnet"
	_ "edge-gateway/internal/driver/dlt645"
	_ "edge-gateway/internal/driver/ethernetip"
	_ "edge-gateway/internal/driver/iec104"
	_ "edge-gateway/internal/driver/mitsubishi"
	_ "edge-gateway/internal/driver/modbus"
	_ "edge-gateway/internal/driver/omron"
	_ "edge-gateway/internal/driver/opcua"
	_ "edge-gateway/internal/driver/s7"

	"edge-gateway/internal/test/nec100"
)

func main() {
	channels := flag.Int("channels", 2, "通道数量")
	devices := flag.Int("devices", 5, "每个通道的设备数")
	points := flag.Int("points", 10, "每个设备的测点数")
	mode := flag.String("mode", "normal", "运行模式: normal 或 stress_1m")
	protocol := flag.String("protocol", "modbus-tcp", "协议类型")
	cleanup := flag.Bool("cleanup", false, "是否先清理旧的测试数据")
	withTDengine := flag.Bool("tdengine", false, "是否同时生成 TDengine 北上通道")
	tdengineOnly := flag.Bool("tdengine-only", false, "仅清理 TDengine 北上通道")
	flag.Parse()

	// 测试前缀标识（方便批量删除）
	testPrefix := "TEST_NEC"

	// 如果仅清理 TDengine 通道
	if *cleanup && *tdengineOnly {
		fmt.Println(">>> 仅清理 TDengine 北上通道 <<<")
		nbm, err := nec100.NewLightweightNBM()
		if err != nil {
			log.Fatalf("初始化北向管理器失败: %v", err)
		}
		if err := nec100.CleanupTDengineChannels(nbm, testPrefix); err != nil {
			log.Fatalf("清理 TDengine 通道失败: %v", err)
		}
		fmt.Println("✓ 清理完成!")
		return
	}

	cfg := nec100.NEConfig{
		ChannelCount:  *channels,
		DevicePerCh:   *devices,
		PointPerDev:   *points,
		Protocol:      *protocol,
		BaseIP:        "127.0.0.1", // 所有通道和设备都使用本地地址
		TestPrefix:    testPrefix,
		WithTDengine:  *withTDengine, // 是否生成 TDengine 北上通道
		AutoBalanceNB: *withTDengine, // 自动平衡分配北向通道
	}

	if *mode == "stress_1m" {
		cfg.ChannelCount = 100
		cfg.DevicePerCh = 200
		cfg.PointPerDev = 50
		fmt.Println(">>> 已进入 100 万点位压力测试模式 <<<")
	}

	// 初始化轻量级通道管理器（仅操作 SQLite，不初始化驱动/调度器/采集循环）
	cm, err := nec100.NewLightweightCM()
	if err != nil {
		log.Fatalf("初始化失败: %v", err)
	}

	// 如果需要清理，先删除旧的测试数据
	if *cleanup {
		fmt.Println("\n>>> 步骤 1: 清理旧测试数据 <<<")
		if err := nec100.CleanupTestChannels(cm, testPrefix); err != nil {
			log.Fatalf("清理南向通道失败: %v", err)
		}

		// 如果启用了 TDengine，也清理 TDengine 通道
		if *withTDengine {
			nbm, err := nec100.NewLightweightNBM()
			if err != nil {
				log.Printf("警告: 初始化北向管理器失败: %v", err)
			} else {
				if err := nec100.CleanupTDengineChannels(nbm, testPrefix); err != nil {
					log.Printf("警告: 清理 TDengine 通道失败: %v", err)
				}
			}
		}
		fmt.Println()
	}

	fmt.Println("\n>>> 步骤 2: 构建测试环境 <<<")
	startTime := time.Now()

	if err := nec100.GenerateStructure(cm, cfg); err != nil {
		log.Fatalf("生成失败: %v", err)
	}

	elapsed := time.Since(startTime)
	fmt.Printf("\n✅ 环境构建完成，耗时: %.2f 秒\n", elapsed.Seconds())
}
