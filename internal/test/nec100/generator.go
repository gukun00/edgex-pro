package nec100

import (
	"context"
	"edge-gateway/internal/model"
	"edge-gateway/internal/sqlite"
	"encoding/json"
	"fmt"
	"time"
)

// NEC100 测试环境默认配置常量
const (
	// DefaultChannelConfig 通道级别的 Modbus 连接配置
	DefaultChannelConfig = `{
		"baudRate": 9600,
		"byte_order_4": "ABCD",
		"connectionType": "serial",
		"dataBits": 8,
		"enableSmartProbe": true,
		"instruction_interval": 10,
		"max_retries": 3,
		"parity": "E",
		"probeEnableMTU": false,
		"probeMaxConsecutive": 20,
		"probeMaxDepth": 6,
		"probeTimeout": 3000,
		"retry_interval": 100,
		"start_address": 0,
		"stopBits": 1,
		"url": "tcp://127.0.0.1:502",
		"batchSize": 100
	}`

	// DefaultDeviceSlaveID 设备默认的从机 ID
	DefaultDeviceSlaveID = 1

	// DefaultCollectionInterval 默认采集间隔（5秒）
	DefaultCollectionInterval = 5 * time.Second

	// MaxDevicesPerNorthboundChannel 每个北上通道最多设备数
	MaxDevicesPerNorthboundChannel = 200
)

// NEConfig 定义测试场景的配置参数
type NEConfig struct {
	ChannelCount  int    // 通道数量
	DevicePerCh   int    // 每个通道的设备数
	PointPerDev   int    // 每个设备的测点数
	Protocol      string // 协议类型
	BaseIP        string // 基础 IP 地址
	TestPrefix    string // 测试标识前缀（用于批量删除）
	WithTDengine  bool   // 是否同时生成 TDengine 北上通道
	AutoBalanceNB bool   // 是否自动平衡分配北向通道(动态新增)
}

// ChannelManagerIface 定义接口以解耦
type ChannelManagerIface interface {
	AddChannel(ch *model.Channel) error
	RemoveChannel(channelID string) error
	GetChannels() []model.Channel
	AddDevice(channelID string, dev *model.Device) error
	AddPoints(channelID, deviceID string, points []model.Point) error
}

// NorthboundManagerIface 北向通道管理接口
type NorthboundManagerIface interface {
	AddTDengineConfig(cfg model.TDengineConfig) error
	RemoveTDengineConfig(id string) error
	GetTDengineConfigs() []model.TDengineConfig
}

// LightweightCM 轻量级通道管理器，仅操作 SQLite 数据库
// 用于测试工具，不初始化驱动、调度器、采集循环等
type LightweightCM struct {
	svc *sqlite.ChannelService
	ctx context.Context
}

// NewLightweightCM 创建轻量级通道管理器
func NewLightweightCM() (*LightweightCM, error) {
	svc, err := sqlite.NewChannelService()
	if err != nil {
		return nil, fmt.Errorf("初始化 SQLite 服务失败: %w", err)
	}
	return &LightweightCM{svc: svc, ctx: context.Background()}, nil
}

func (l *LightweightCM) AddChannel(ch *model.Channel) error {
	// ✅ 简化逻辑: 直接创建,如果已存在则先删除再创建
	// 避免 Get + Update 导致的死锁问题
	_ = l.svc.DeleteChannel(l.ctx, ch.ID) // 忽略错误(可能不存在)
	return l.svc.CreateChannel(l.ctx, ch)
}

func (l *LightweightCM) RemoveChannel(channelID string) error {
	return l.svc.DeleteChannel(l.ctx, channelID)
}

func (l *LightweightCM) GetChannels() []model.Channel {
	channels, err := l.svc.GetAllChannelsWithDevices(l.ctx)
	if err != nil {
		return nil
	}
	result := make([]model.Channel, 0, len(channels))
	for _, ch := range channels {
		result = append(result, *ch)
	}
	return result
}

func (l *LightweightCM) AddDevice(channelID string, dev *model.Device) error {
	return fmt.Errorf("not implemented: use AddChannel with devices included")
}

func (l *LightweightCM) AddPoints(channelID, deviceID string, points []model.Point) error {
	return fmt.Errorf("not implemented: use AddChannel with points included")
}

// LightweightNBM 轻量级北向通道管理器
type LightweightNBM struct {
	tdengineRepo sqlite.NorthboundTDengineRepository
	ctx          context.Context
}

// NewLightweightNBM 创建轻量级北向通道管理器
func NewLightweightNBM() (*LightweightNBM, error) {
	repo, err := sqlite.NewNorthboundTDengineRepository()
	if err != nil {
		return nil, fmt.Errorf("初始化 TDengine Repository 失败: %w", err)
	}
	return &LightweightNBM{tdengineRepo: repo, ctx: context.Background()}, nil
}

func (l *LightweightNBM) AddTDengineConfig(cfg model.TDengineConfig) error {
	return l.tdengineRepo.Create(l.ctx, cfg)
}

func (l *LightweightNBM) RemoveTDengineConfig(id string) error {
	return l.tdengineRepo.Delete(l.ctx, id)
}

func (l *LightweightNBM) GetTDengineConfigs() []model.TDengineConfig {
	configs, err := l.tdengineRepo.GetAll(l.ctx)
	if err != nil {
		return nil
	}
	return configs
}

// GenerateStructure 执行层级结构的生成
func GenerateStructure(cm ChannelManagerIface, cfg NEConfig) error {
	fmt.Printf("开始生成新能源测试环境: %d 通道 x %d 设备 x %d 测点\n",
		cfg.ChannelCount, cfg.DevicePerCh, cfg.PointPerDev)

	totalDevices := 0
	totalPoints := 0
	var allDeviceIDs []string // 收集所有设备 ID,用于北向通道分配

	for i := 1; i <= cfg.ChannelCount; i++ {
		// 使用测试前缀标识，方便后续批量删除
		chID := fmt.Sprintf("%s-ch-%03d", cfg.TestPrefix, i)
		chName := fmt.Sprintf("%s-新能源链路-%d", cfg.TestPrefix, i)

		// 1. 创建设备列表
		var devices []model.Device
		for j := 1; j <= cfg.DevicePerCh; j++ {
			devID := fmt.Sprintf("%s-dev-%04d", chID, j)
			devName := fmt.Sprintf("%s-逆变器-%d-%d", cfg.TestPrefix, i, j)

			// 2. 创建设备（每个设备只有 slave_id）
			dev := model.Device{
				ID:       devID,
				Name:     devName,
				Interval: model.Duration(DefaultCollectionInterval), // 5秒采集间隔
				Enable:   true,
				Config: map[string]any{
					"slave_id": DefaultDeviceSlaveID, // 设备级配置：从机 ID
				},
			}

			// 3. 批量生成并添加测点
			points := createNEPoints(devID, cfg.PointPerDev)
			dev.Points = points

			devices = append(devices, dev)
			allDeviceIDs = append(allDeviceIDs, devID) // 收集设备 ID
			totalDevices++
			totalPoints += len(points)

			if totalDevices%100 == 0 {
				fmt.Printf("进度: 已构建 %d 设备, %d 测点\n", totalDevices, totalPoints)
			}
		}

		// 4. 创建通道（包含所有设备）
		ch := &model.Channel{
			ID:       chID,
			Name:     chName,
			Protocol: cfg.Protocol,
			Enable:   true,
			Config:   parseChannelConfig(), // 使用默认通道配置
			Devices:  devices,
		}

		// 5. 一次性添加通道（会同时保存设备和测点到数据库）
		if err := cm.AddChannel(ch); err != nil {
			return fmt.Errorf("创建通道 %s 失败: %w", chID, err)
		}
	}

	fmt.Printf("生成完成: %d 通道, %d 设备, %d 测点\n", cfg.ChannelCount, totalDevices, totalPoints)

	// 6. 如果启用了北向通道且需要自动平衡,则动态分配
	if cfg.WithTDengine && cfg.AutoBalanceNB {
		fmt.Println("\n>>> 步骤 2.5: 自动分配北向 TDengine 通道 <<<")
		nbm, err := NewLightweightNBM()
		if err != nil {
			return fmt.Errorf("初始化北向管理器失败: %w", err)
		}

		if err := GenerateTDengineChannels(nbm, allDeviceIDs, cfg.TestPrefix); err != nil {
			return fmt.Errorf("生成 TDengine 通道失败: %w", err)
		}
	}

	return nil
}

// CleanupTestChannels 清理所有带有测试前缀的通道
func CleanupTestChannels(cm ChannelManagerIface, testPrefix string) error {
	fmt.Printf("开始清理测试数据（前缀: %s）...\n", testPrefix)

	channels := cm.GetChannels()
	deletedCount := 0

	for _, ch := range channels {
		// 检查通道 ID 是否以测试前缀开头
		if len(ch.ID) >= len(testPrefix) && ch.ID[:len(testPrefix)] == testPrefix {
			fmt.Printf("  删除通道: %s (%s)\n", ch.ID, ch.Name)
			if err := cm.RemoveChannel(ch.ID); err != nil {
				return fmt.Errorf("删除通道 %s 失败: %w", ch.ID, err)
			}
			deletedCount++
		}
	}

	fmt.Printf("清理完成: 共删除 %d 个通道\n", deletedCount)
	return nil
}

// CleanupTDengineChannels 清理所有带有测试前缀的 TDengine 北上通道
func CleanupTDengineChannels(nbm *LightweightNBM, testPrefix string) error {
	fmt.Printf("开始清理 TDengine 北上通道（前缀: %s）...\n", testPrefix)

	configs := nbm.GetTDengineConfigs()
	deletedCount := 0

	for _, cfg := range configs {
		// 检查通道 ID 是否以测试前缀开头
		if len(cfg.ID) >= len(testPrefix) && cfg.ID[:len(testPrefix)] == testPrefix {
			fmt.Printf("  删除 TDengine 通道: %s (%s) - %d 设备\n",
				cfg.ID, cfg.Name, len(cfg.DeviceIds))
			if err := nbm.RemoveTDengineConfig(cfg.ID); err != nil {
				return fmt.Errorf("删除 TDengine 通道 %s 失败: %w", cfg.ID, err)
			}
			deletedCount++
		}
	}

	fmt.Printf("清理完成: 共删除 %d 个 TDengine 通道\n", deletedCount)
	return nil
}

// parseChannelConfig 解析默认通道配置 JSON 为 map[string]any
func parseChannelConfig() map[string]any {
	var config map[string]any
	if err := json.Unmarshal([]byte(DefaultChannelConfig), &config); err != nil {
		panic(fmt.Sprintf("解析通道配置失败: %v", err))
	}
	return config
}

// createNEPoints 生成符合新能源特征的测点模板
func createNEPoints(devID string, count int) []model.Point {
	var points []model.Point
	types := []struct {
		id, name, unit string
	}{
		{"pv_u", "直流电压", "V"},
		{"pv_i", "直流电流", "A"},
		{"ac_p", "有功功率", "kW"},
		{"ac_q", "无功功率", "kVar"},
		{"freq", "电网频率", "Hz"},
		{"temp", "机内温度", "℃"},
	}

	for i := 0; i < count; i++ {
		t := types[i%len(types)]
		// 使用全局序号确保唯一性（直接使用 i 作为序号）
		// float32 占用 2 个寄存器（4字节），地址步长为 2：40100, 40102, 40104...
		// 这样每个点位占用的寄存器范围不重叠，批量读取时设备可以正确返回数据
		address := 100 + i*2 // 从 40100 开始，每次增加 2
		points = append(points, model.Point{
			ID:           fmt.Sprintf("%s_%s_%02d", devID, t.id, i),
			Name:         fmt.Sprintf("%s_%d", t.name, i),
			Address:      fmt.Sprintf("4%04d", address), // 4xxxx 表示 Holding Registers
			DataType:     "float32",
			Unit:         t.unit,
			ReadWrite:    "R",
			RegisterType: model.RegHolding, // 保持寄存器（功能码 03）
		})
	}
	return points
}

// GenerateTDengineChannels 自动生成 TDengine 北上通道，按每组最多 200 台设备分配
// deviceIDs: 所有需要上报的设备 ID 列表
// testPrefix: 测试前缀，用于标识和清理
func GenerateTDengineChannels(nbm NorthboundManagerIface, deviceIDs []string, testPrefix string) error {
	if len(deviceIDs) == 0 {
		return fmt.Errorf("设备列表为空")
	}

	fmt.Printf("\n>>> 开始生成 TDengine 北上通道 <<<\n")
	fmt.Printf("总设备数: %d, 每组最多: %d 台\n", len(deviceIDs), MaxDevicesPerNorthboundChannel)

	// 计算需要的通道数量
	channelCount := (len(deviceIDs) + MaxDevicesPerNorthboundChannel - 1) / MaxDevicesPerNorthboundChannel
	fmt.Printf("需要创建 %d 个 TDengine 通道\n", channelCount)

	createdCount := 0
	for i := 0; i < channelCount; i++ {
		start := i * MaxDevicesPerNorthboundChannel
		end := start + MaxDevicesPerNorthboundChannel
		if end > len(deviceIDs) {
			end = len(deviceIDs)
		}

		groupDevices := deviceIDs[start:end]

		// 生成通道配置
		cfg := model.TDengineConfig{
			ID:              fmt.Sprintf("%s-td-%03d", testPrefix, i+1),
			Name:            fmt.Sprintf("%s-TDengine组-%d", testPrefix, i+1),
			Enable:          true,
			Host:            "192.168.10.128", // 参照示例记录
			Port:            6041,
			Username:        "root",
			Password:        "taosdata",
			Database:        "edge_data",
			SuperTable:      "tttt",
			TablePrefix:     fmt.Sprintf("t%d", i+1),
			AutoCreateTable: true,
			BatchSize:       100,
			FlushInterval:   "10s",
			MaxRetries:      0,
			DeviceIds:       make(model.DeviceIdList),
		}

		// 分配设备到该通道
		for _, devID := range groupDevices {
			cfg.DeviceIds[devID] = true
		}

		// 创建通道
		if err := nbm.AddTDengineConfig(cfg); err != nil {
			return fmt.Errorf("创建 TDengine 通道 %s 失败: %w", cfg.ID, err)
		}

		createdCount++
		fmt.Printf("  [✓] 通道 %d: ID=%s, 设备数=%d\n", i+1, cfg.ID, len(groupDevices))
	}

	fmt.Printf("\n>>> TDengine 通道生成完成: 共 %d 个通道 <<<\n", createdCount)
	return nil
}
