package main

import (
	_ "edge-gateway/internal/driver/iec104"
	"edge-gateway/internal/driver"
	"edge-gateway/internal/model"
	"fmt"
)

func main() {
	fmt.Println("=== 测试 IEC 104 驱动注册 ===\n")
	
	// 测试获取 IEC 104 驱动
	drv, ok := driver.GetDriver("iec104")
	if !ok {
		fmt.Println("❌ 失败: IEC 104 驱动未注册")
		return
	}
	
	fmt.Println("✅ 成功: IEC 104 驱动已注册")
	fmt.Printf("驱动类型: %T\n\n", drv)
	
	// 测试初始化
	cfg := map[string]interface{}{
		"ip":             "192.168.1.100",
		"port":           float64(2404),
		"common_address": 1,
	}
	
	err := drv.Init(model.DriverConfig{
		ChannelID: "test_channel",
		Config:    cfg,
	})
	if err != nil {
		fmt.Printf("❌ 初始化失败: %v\n", err)
		return
	}
	
	fmt.Println("✅ 驱动初始化成功")
	
	// 测试健康状态
	health := drv.Health()
	fmt.Printf("健康状态: %v\n", health)
	
	fmt.Println("\n=== 测试完成 ===")
}
