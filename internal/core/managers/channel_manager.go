package managers

import (
	"context"
	"edge-gateway/internal/core/pipeline"
	"edge-gateway/internal/core/scheduler"
	drv "edge-gateway/internal/driver"
	"edge-gateway/internal/model"
	"edge-gateway/internal/sqlite"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
	"gopkg.in/yaml.v3"
)

// ==================== 通道重试配置常量 ====================
const (
	// ChannelRetryInitialInterval 通道重试初始间隔
	ChannelRetryInitialInterval = 5 * time.Second

	// ChannelRetryMaxInterval 通道重试最大间隔
	ChannelRetryMaxInterval = 5 * time.Minute

	// ChannelRetryCheckInterval 通道重试检查周期
	ChannelRetryCheckInterval = 5 * time.Second
)

// ==================== 数据库操作超时配置 ====================
const (
	// DBOperationTimeout 数据库操作默认超时时间
	DBOperationTimeout = 5 * time.Second

	// DBBatchOperationTimeout 数据库批量操作超时时间
	DBBatchOperationTimeout = 10 * time.Second
)

// ==================== 驱动操作超时配置 ====================
const (
	// DriverConnectTimeout 驱动连接默认超时时间
	DriverConnectTimeout = 5 * time.Second

	// DriverReadTimeout 驱动读取默认超时时间
	DriverReadTimeout = 5 * time.Second

	// DriverWriteTimeout 驱动写入默认超时时间
	DriverWriteTimeout = 5 * time.Second

	// DriverScanTimeout 驱动扫描默认超时时间
	DriverScanTimeout = 30 * time.Second

	// DriverObjectScanTimeout 驱动对象扫描超时时间（较长）
	DriverObjectScanTimeout = 60 * time.Second
)

// ==================== 设备离线快速检测配置 ====================
const (
	// OfflineDeviceQuickTimeout 离线设备快速检测超时时间
	OfflineDeviceQuickTimeout = 200 * time.Millisecond
)

type ChannelStatus struct {
	ID              string                `json:"id"`
	Name            string                `json:"name"`
	Protocol        string                `json:"protocol"`
	Status          string                `json:"status"`
	Enable          bool                  `json:"enable"`
	DeviceCount     int                   `json:"device_count"`
	OnlineCount     int                   `json:"online_count"`
	OfflineCount    int                   `json:"offline_count"`
	QualityScore    int                   `json:"qualityScore"`      // 质量评分
	SuccessRate     float64               `json:"successRate"`       // 成功率
	LastCollectTime string                `json:"last_collect_time"` // 最后采集时间
	Metrics         *model.ChannelMetrics `json:"metrics,omitempty"` // 详细指标
}

// ChannelRuntime 通道运行时状态，用于跟踪连接和重试信息
type ChannelRuntime struct {
	Connected     bool          `json:"connected"`       // 是否已连接
	FailCount     int           `json:"fail_count"`      // 连续失败次数
	LastFailTime  time.Time     `json:"last_fail_time"`  // 最后失败时间
	NextRetryTime time.Time     `json:"next_retry_time"` // 下次重试时间
	RetryInterval time.Duration `json:"retry_interval"`  // 重试间隔（指数退避）
}

// ChannelManager 管理所有采集通道及其下的设备
type ChannelManager struct {
	channels             map[string]*model.Channel  // channel.id -> channel
	drivers              map[string]drv.Driver      // channel.id -> driver
	driverMus            map[string]*sync.Mutex     // channel.id -> mutex for driver access
	channelRuntime       map[string]*ChannelRuntime // channel.id -> runtime state
	pipeline             *pipeline.DataPipeline
	stateManager         *CommunicationManageTemplate
	deviceAdapterManager *scheduler.DeviceAdapterManager
	protocolRegistry     *scheduler.ProtocolAdapterRegistry
	collectionScheduler  *scheduler.CollectionScheduler
	deviceCollector      *scheduler.DeviceCollector
	channelService       *sqlite.ChannelService
	mu                   sync.RWMutex
	ctx                  context.Context
	cancel               context.CancelFunc
	statusHandler        func(deviceID string, status int)
}

func NewChannelManager(pipeline *pipeline.DataPipeline) *ChannelManager {
	ctx, cancel := context.WithCancel(context.Background())
	deviceAdapterManager := scheduler.NewDeviceAdapterManager()
	protocolRegistry := scheduler.NewProtocolAdapterRegistry()
	collectionScheduler := scheduler.NewCollectionScheduler(deviceAdapterManager, protocolRegistry)
	deviceCollector := scheduler.NewDeviceCollector(deviceAdapterManager, collectionScheduler)

	channelService, err := sqlite.NewChannelService()
	if err != nil {
		log.Printf("警告: 初始化 SQLite 服务失败: %v，将使用内存存储", err)
	}
	cm := &ChannelManager{
		channels:             make(map[string]*model.Channel),
		drivers:              make(map[string]drv.Driver),
		driverMus:            make(map[string]*sync.Mutex),
		channelRuntime:       make(map[string]*ChannelRuntime),
		pipeline:             pipeline,
		stateManager:         NewCommunicationManageTemplate(),
		deviceAdapterManager: deviceAdapterManager,
		protocolRegistry:     protocolRegistry,
		collectionScheduler:  collectionScheduler,
		deviceCollector:      deviceCollector,
		channelService:       channelService,
		ctx:                  ctx,
		cancel:               cancel,
	}

	// Wire state manager events
	cm.stateManager.OnStateChange = func(deviceID string, oldState, newState NodeState) {
		cm.mu.RLock()
		handler := cm.statusHandler
		cm.mu.RUnlock()
		if handler != nil {
			handler(deviceID, int(newState))
		}

		// 记录设备状态变更日志，特别是降级和离线状态
		if newState == NodeStateUnstable || newState == NodeStateQuarantine {
			// 查找设备所属的通道
			var channelID string
			var channelName string
			cm.mu.RLock()
			for chID, ch := range cm.channels {
				for _, dev := range ch.Devices {
					if dev.ID == deviceID {
						channelID = chID
						channelName = ch.Name
						break
					}
				}
				if channelID != "" {
					break
				}
			}
			cm.mu.RUnlock()

			stateDesc := "Unstable"
			if newState == NodeStateQuarantine {
				stateDesc = "Quarantine"
			}

			logMsg := fmt.Sprintf("[Modbus] Device entered %s state", stateDesc)
			if channelID != "" {
				// 获取通道的重试信息
				cm.mu.RLock()
				rt := cm.channelRuntime[channelID]
				cm.mu.RUnlock()

				if rt != nil && !rt.Connected {
					nextRetryAt := rt.NextRetryTime.Format("2006-01-02 15:04:05")
					zap.L().Warn(logMsg,
						zap.String("device_id", deviceID),
						zap.String("channel_id", channelID),
						zap.String("channel_name", channelName),
						zap.String("previous_state", string(oldState)),
						zap.String("next_retry_at", nextRetryAt),
						zap.String("hint", "Channel will automatically retry connection based on exponential backoff policy"),
					)
				} else {
					zap.L().Warn(logMsg,
						zap.String("device_id", deviceID),
						zap.String("channel_id", channelID),
						zap.String("channel_name", channelName),
						zap.String("previous_state", string(oldState)),
						zap.String("hint", "Channel is connected, device may recover on next successful collection"),
					)
				}
			} else {
				zap.L().Warn(logMsg,
					zap.String("device_id", deviceID),
					zap.String("previous_state", string(oldState)),
				)
			}
		}
	}

	// Start the channel retry loop
	go cm.channelRetryLoop()

	return cm
}

func (cm *ChannelManager) SetStatusHandler(h func(deviceID string, status int)) {
	cm.mu.Lock()
	defer cm.mu.Unlock()
	cm.statusHandler = h
}

// onChannelConnectSuccess 处理通道连接成功
//
// 功能说明:
//   - 重置通道的失败计数和重试间隔
//   - 标记通道为已连接状态
//   - 清除下次重试时间
//
// 参数:
//   - channelID: 通道ID
//
// 调用时机:
//   - 驱动 Connect() 方法成功返回时
//   - 自动重连成功后
//
// 副作用:
//   - 更新 channelRuntime 中的 Connected、FailCount、RetryInterval、NextRetryTime 字段
//   - 记录 INFO 级别日志
func (cm *ChannelManager) onChannelConnectSuccess(channelID string) {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	rt := cm.channelRuntime[channelID]
	if rt == nil {
		// 初始化运行时状态
		rt = &ChannelRuntime{
			Connected:     true,
			FailCount:     0,
			RetryInterval: ChannelRetryInitialInterval,
		}
		cm.channelRuntime[channelID] = rt
	} else {
		rt.Connected = true
		rt.FailCount = 0
		rt.RetryInterval = ChannelRetryInitialInterval // 重置重试间隔
		rt.NextRetryTime = time.Time{}                 // 清除下次重试时间
	}

	zap.L().Info("Channel connected successfully", zap.String("channel_id", channelID))
}

// onChannelConnectFail 处理通道连接失败，实施指数退避策略
//
// 功能说明:
//   - 记录通道连接失败事件
//   - 增加失败计数
//   - 计算下次重试时间（基于指数退避算法）
//   - 更新重试间隔（翻倍增长，不超过最大值）
//
// 参数:
//   - channelID: 通道ID
//   - err: 连接失败的错误信息
//
// 退避算法:
//   - 初始间隔: ChannelRetryInitialInterval (5秒)
//   - 退避策略: 每次失败后间隔翻倍 (5s → 10s → 20s → 40s → ...)
//   - 最大间隔: ChannelRetryMaxInterval (5分钟)
//   - 计算公式: nextInterval = min(currentInterval * 2, maxInterval)
//
// 调用时机:
//   - 驱动 Connect() 方法返回错误时
//   - 自动重连尝试失败时
//
// 副作用:
//   - 更新 channelRuntime 中的 Connected、FailCount、LastFailTime、RetryInterval、NextRetryTime 字段
//   - 记录 WARN 级别日志，包含失败次数和下次重试时间
//
// 设计原则:
//   - 避免频繁重试造成资源浪费和网络拥塞
//   - 给予系统足够时间从临时故障中恢复
//   - 通过指数退避平衡响应速度和系统稳定性
func (cm *ChannelManager) onChannelConnectFail(channelID string, err error) {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	rt := cm.channelRuntime[channelID]
	if rt == nil {
		// 初始化运行时状态
		rt = &ChannelRuntime{
			Connected:     false,
			FailCount:     1,
			LastFailTime:  time.Now(),
			RetryInterval: ChannelRetryInitialInterval,
		}
		cm.channelRuntime[channelID] = rt
	} else {
		rt.Connected = false
		rt.FailCount++
		rt.LastFailTime = time.Now()

		// 指数退避：初始间隔，每次翻倍，最大间隔
		if rt.RetryInterval == 0 {
			rt.RetryInterval = ChannelRetryInitialInterval
		} else {
			// 计算下次重试时间,重试间隔翻倍，超过最大值则取最大值
			rt.RetryInterval = rt.RetryInterval * 2
			if rt.RetryInterval > ChannelRetryMaxInterval {
				rt.RetryInterval = ChannelRetryMaxInterval
			}
		}
	}

	rt.NextRetryTime = time.Now().Add(rt.RetryInterval)

	// 计算并格式化下次重连时间
	nextRetryIn := rt.RetryInterval
	nextRetryAt := rt.NextRetryTime.Format("2006-01-02 15:04:05")

	zap.L().Warn("Channel connect failed, scheduling retry",
		zap.String("channel_id", channelID),
		zap.Int("fail_count", rt.FailCount),
		zap.Duration("retry_in", nextRetryIn),
		zap.String("next_retry_at", nextRetryAt),
		zap.Error(err),
	)
}

// parseTime 解析时间字符串
func parseTime(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	t, _ := time.Parse(time.RFC3339, s)
	return t
}

func (cm *ChannelManager) GetChannelStats() []model.ChannelStatus {
	cm.mu.RLock()
	defer cm.mu.RUnlock()

	var stats []model.ChannelStatus
	for _, ch := range cm.channels {
		online := 0
		offline := 0
		lastCollectTime := ""

		for _, dev := range ch.Devices {
			node := cm.stateManager.GetNode(dev.ID)
			if node != nil && node.Runtime.State == NodeStateOnline {
				online++
				// 更新最后采集时间
				if node.Runtime.LastSuccess.After(time.Time{}) {
					if lastCollectTime == "" || node.Runtime.LastSuccess.After(parseTime(lastCollectTime)) {
						lastCollectTime = node.Runtime.LastSuccess.Format(time.RFC3339)
					}
				}
			} else {
				offline++
			}
		}

		status := "Running"
		if !ch.Enable {
			status = "Disabled"
		} else if offline > 0 && online == 0 {
			status = "Error"
		} else if offline > 0 {
			status = "Warning"
		}

		stats = append(stats, model.ChannelStatus{
			ID:              ch.ID,
			Name:            ch.Name,
			Protocol:        ch.Protocol,
			Status:          status,
			Enable:          ch.Enable,
			DeviceCount:     len(ch.Devices),
			OnlineCount:     online,
			OfflineCount:    offline,
			LastCollectTime: lastCollectTime,
		})
	}
	return stats
}

// AddChannel 添加一个采集通道
func (cm *ChannelManager) AddChannel(ch *model.Channel) error {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	if _, exists := cm.channels[ch.ID]; exists {
		return fmt.Errorf("channel %s already exists", ch.ID)
	}

	// 格式化所有设备配置
	for i := range ch.Devices {
		sanitizeDeviceConfig(ch.Devices[i].Config)
		if (ch.Protocol == "modbus-tcp" || ch.Protocol == "modbus-rtu" || ch.Protocol == "modbus-rtu-over-tcp") && ch.Devices[i].Config != nil {
			if _, ok := ch.Devices[i].Config["auto_points_range"]; ok && len(ch.Devices[i].Points) == 0 {
				// 只有在设备的 Points 字段为空时，才自动生成点位配置
				cm.autoGenerateModbusPointsFromConfig(&ch.Devices[i])
			}
		}
	}

	// 初始化驱动
	d, ok := drv.GetDriver(ch.Protocol)
	if !ok {
		return fmt.Errorf("driver for protocol %s not found", ch.Protocol)
	}

	err := d.Init(model.DriverConfig{
		ChannelID: ch.ID,
		Config:    ch.Config,
	})
	if err != nil {
		return fmt.Errorf("failed to init driver: %v", err)
	}

	// Persist to SQLite first (ensure data safety before updating cache)
	if cm.channelService != nil {
		// 先检查通道是否已存在
		existingCh, err := cm.channelService.GetChannelWithDevices(cm.ctx, ch.ID)
		if err == nil && existingCh != nil {
			// 通道已存在，使用 UpdateChannel
			zap.L().Debug("Channel already exists in database, updating",
				zap.String("channel", ch.Name),
				zap.String("channel_id", ch.ID))
			if err := cm.channelService.UpdateChannel(cm.ctx, ch); err != nil {
				zap.L().Error("Failed to update channel in database", zap.String("channel", ch.Name), zap.Error(err))
				return fmt.Errorf("failed to update channel: %w", err)
			}
		} else {
			// 通道不存在，创建新通道
			if err := cm.channelService.CreateChannel(cm.ctx, ch); err != nil {
				zap.L().Error("Failed to save channel to database", zap.String("channel", ch.Name), zap.Error(err))
				return fmt.Errorf("failed to persist channel: %w", err)
			}
		}
	}

	// Update memory cache after successful persistence
	cm.channels[ch.ID] = ch
	cm.drivers[ch.ID] = d
	cm.driverMus[ch.ID] = &sync.Mutex{}
	cm.stateManager.RegisterNode(ch.ID, ch.Name)

	// Register all devices in state manager
	for _, dev := range ch.Devices {
		cm.stateManager.RegisterNode(dev.ID, dev.Name)
	}

	zap.L().Info("Channel added", zap.String("channel", ch.Name), zap.String("protocol", ch.Protocol), zap.Int("device_count", len(ch.Devices)))
	return nil
}

// UpdateChannel 更新采集通道
func (cm *ChannelManager) UpdateChannel(ch *model.Channel) error {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	// 1. 验证通道是否存在
	oldCh, exists := cm.channels[ch.ID]
	if !exists {
		return fmt.Errorf("channel %s not found", ch.ID)
	}

	// 2. 记录更新前的状态（用于判断是否需要重启）
	wasRunning := oldCh.Enable

	// 3. 格式化所有设备配置
	for i := range ch.Devices {
		sanitizeDeviceConfig(ch.Devices[i].Config)
		// Modbus 协议自动生成点位
		if (ch.Protocol == "modbus-tcp" || ch.Protocol == "modbus-rtu" || ch.Protocol == "modbus-rtu-over-tcp") && ch.Devices[i].Config != nil {
			if _, ok := ch.Devices[i].Config["auto_points_range"]; ok && len(ch.Devices[i].Points) == 0 {
				cm.autoGenerateModbusPointsFromConfig(&ch.Devices[i])
			}
		}
	}

	// 4. 持久化到数据库（优先保证数据安全）
	if cm.channelService == nil {
		return fmt.Errorf("channel service not initialized, cannot persist channel config")
	}
	if err := cm.channelService.UpdateChannel(cm.ctx, ch); err != nil {
		zap.L().Error("Failed to update channel in database", zap.String("channel", ch.Name), zap.Error(err))
		return fmt.Errorf("failed to persist channel config: %w", err)
	}

	// 5. 停止旧的采集循环（如果正在运行）
	if wasRunning {
		cm.mu.Unlock() // 临时释放锁，避免死锁
		cm.stopChannelInternal(ch.ID)
		cm.mu.Lock()
	}

	// 6. 清理旧驱动（如果存在）
	if oldDriver, ok := cm.drivers[ch.ID]; ok {
		oldDriver.Disconnect()
		delete(cm.drivers, ch.ID)
	}

	// 7. 初始化新驱动
	d, ok := drv.GetDriver(ch.Protocol)
	if !ok {
		return fmt.Errorf("driver for protocol %s not found", ch.Protocol)
	}

	err := d.Init(model.DriverConfig{
		ChannelID: ch.ID,
		Protocol:  ch.Protocol,
		Config:    ch.Config,
	})
	if err != nil {
		return fmt.Errorf("failed to init driver: %v", err)
	}

	// 8. 更新内存缓存
	cm.channels[ch.ID] = ch
	cm.drivers[ch.ID] = d
	if _, ok := cm.driverMus[ch.ID]; !ok {
		cm.driverMus[ch.ID] = &sync.Mutex{}
	}

	// 9. 注册设备到状态管理器
	cm.stateManager.RegisterNode(ch.ID, ch.Name)
	for _, dev := range ch.Devices {
		cm.stateManager.RegisterNode(dev.ID, dev.Name)
	}

	// 10. 如果通道是启用状态，自动重新启动
	if ch.Enable {
		cm.mu.Unlock() // 释放锁，让 StartChannel 可以获取锁
		if err := cm.StartChannel(ch.ID); err != nil {
			zap.L().Warn("Failed to auto-restart channel after update",
				zap.String("channel", ch.Name),
				zap.Error(err))
			// 不返回错误，因为更新本身已经成功
		}
		cm.mu.Lock()
	}

	zap.L().Info("Channel updated successfully",
		zap.String("channel", ch.Name),
		zap.String("protocol", ch.Protocol),
		zap.Int("device_count", len(ch.Devices)),
		zap.Bool("auto_restarted", ch.Enable))
	return nil
}

// RemoveChannel 删除采集通道
func (cm *ChannelManager) RemoveChannel(channelID string) error {
	// 1. Stop channel
	cm.StopChannel(channelID)

	cm.mu.Lock()
	defer cm.mu.Unlock()

	if _, exists := cm.channels[channelID]; !exists {
		return fmt.Errorf("channel not found")
	}

	// Persist to SQLite first (ensure data safety before updating cache)
	if cm.channelService != nil {
		if err := cm.channelService.DeleteChannel(cm.ctx, channelID); err != nil {
			zap.L().Error("Failed to delete channel from database", zap.String("channel_id", channelID), zap.Error(err))
			return fmt.Errorf("failed to delete channel: %w", err)
		}
	}

	// Update memory cache after successful persistence
	delete(cm.channels, channelID)
	delete(cm.drivers, channelID)
	delete(cm.driverMus, channelID)
	delete(cm.channelRuntime, channelID) // 清理通道运行时状态

	zap.L().Info("Channel removed", zap.String("channel_id", channelID))
	return nil
}

// StartChannel 启动一个采集通道
func (cm *ChannelManager) StartChannel(channelID string) error {
	// 第一阶段：从数据库加载最新的通道、设备和点位数据
	var ch *model.Channel
	var d drv.Driver

	if cm.channelService != nil {
		// 从 SQLite 加载完整的通道数据（包含设备和点位）
		channels, err := cm.channelService.GetAllChannelsWithDevices(cm.ctx)
		if err != nil {
			zap.L().Error("从 SQLite 加载通道数据失败", zap.String("channel_id", channelID), zap.Error(err))
			return fmt.Errorf("failed to load channel from database: %w", err)
		}

		// 查找目标通道
		for _, c := range channels {
			if c.ID == channelID {
				ch = c
				break
			}
		}

		if ch == nil {
			return fmt.Errorf("channel %s not found in database", channelID)
		}

		// 验证通道是否启用
		if !ch.Enable {
			zap.L().Info("Channel is disabled in database, skipping connection", zap.String("channel", ch.Name))
			return nil
		}

		// 检查驱动是否存在，如果不存在则初始化
		cm.mu.RLock()
		driver, okDrv := cm.drivers[channelID]
		cm.mu.RUnlock()

		if !okDrv {
			// 驱动不存在，需要初始化
			driverInstance, driverExists := drv.GetDriver(ch.Protocol)
			if !driverExists {
				return fmt.Errorf("driver for protocol %s not found", ch.Protocol)
			}

			err = driverInstance.Init(model.DriverConfig{
				ChannelID: ch.ID,
				Protocol:  ch.Protocol,
				Config:    ch.Config,
			})
			if err != nil {
				return fmt.Errorf("failed to init driver: %w", err)
			}

			// 更新内存缓存
			cm.mu.Lock()
			cm.channels[ch.ID] = ch
			cm.drivers[ch.ID] = driverInstance
			cm.driverMus[ch.ID] = &sync.Mutex{}
			cm.mu.Unlock()

			d = driverInstance
		} else {
			// 驱动存在，更新内存中的通道数据（确保点位是最新的）
			cm.mu.Lock()
			cm.channels[ch.ID] = ch
			cm.mu.Unlock()

			d = driver
		}
	} else {
		// 降级：从内存中获取（兼容模式）
		cm.mu.RLock()
		var ok, okDrv bool
		ch, ok = cm.channels[channelID]
		d, okDrv = cm.drivers[channelID]
		cm.mu.RUnlock()

		if !ok || !okDrv {
			return fmt.Errorf("channel or driver not found")
		}

		if !ch.Enable {
			zap.L().Info("Channel is disabled, skipping connection", zap.String("channel", ch.Name))
			return nil
		}
	}

	// 第二阶段：连接驱动
	err := d.Connect(cm.ctx)
	if err != nil {
		zap.L().Error("Failed to connect driver for channel", zap.String("channel", ch.Name), zap.Error(err))
		cm.onChannelConnectFail(ch.ID, err)
		return err
	}
	cm.onChannelConnectSuccess(ch.ID)
	zap.L().Info("Driver connected for channel", zap.String("channel", ch.Name))

	// 第三阶段：为该通道下的每个设备启动采集循环
	for i := range ch.Devices {
		dev := &ch.Devices[i]
		if !dev.Enable {
			zap.L().Info("Device is disabled, skipping", zap.String("device", dev.Name), zap.String("channel", ch.Name))
			continue
		}

		// 验证设备是否有位配置
		if len(dev.Points) == 0 {
			zap.L().Warn("Device has no points configured, skipping", zap.String("device", dev.Name))
			continue
		}

		// 初始化 StopChan (在存储的设备对象上)
		dev.StopChan = make(chan struct{})

		// 复制设备以避免循环变量问题和切片重分配导致的指针失效
		devCopy := *dev

		// 检查设备采集间隔是否为正数
		if devCopy.Interval <= 0 {
			zap.L().Warn("Device interval must be positive, skipping start", zap.String("device", devCopy.Name), zap.Duration("interval", time.Duration(devCopy.Interval)))
			continue
		}

		// 确保设备节点已注册（如果不存在则创建）
		node := cm.stateManager.GetNode(devCopy.ID)
		if node == nil {
			// 节点不存在，注册新节点
			node = cm.stateManager.RegisterNode(devCopy.ID, devCopy.Name)
			zap.L().Info("Device node registered", zap.String("device", devCopy.Name), zap.String("device_id", devCopy.ID))
		}

		// 转换节点类型
		collectorNode := convertToSchedulerNode(node)

		// 在 goroutine 中启动设备采集循环
		go cm.deviceCollector.DeviceLoop(&devCopy, d, ch, collectorNode, &scheduler.DeviceLoopConfig{
			Ctx:      cm.ctx,
			StopChan: devCopy.StopChan,
			ShouldCollectFn: func(n *scheduler.DeviceNodeTemplate) bool {
				return cm.stateManager.ShouldCollect(convertToManagerNode(n))
			},
			FinalizeCollectFn: func(n *scheduler.DeviceNodeTemplate, ctx *scheduler.CollectContext) {
				cm.stateManager.FinalizeCollect(convertToManagerNode(n), convertToManagerCollectContext(ctx))
			},
			PipelinePushFn: cm.pipeline.Push,
			DriverMutexGetter: func(channelID string) interface{} {
				cm.mu.RLock()
				defer cm.mu.RUnlock()
				return cm.driverMus[channelID]
			},
		})
	}

	zap.L().Info("Channel started", zap.String("channel", ch.Name), zap.Int("device_count", len(ch.Devices)))
	return nil
}

// StopChannel 停止一个采集通道
func (cm *ChannelManager) StopChannel(channelID string) {
	cm.mu.RLock()
	ch, ok := cm.channels[channelID]
	d, okDrv := cm.drivers[channelID]
	cm.mu.RUnlock()

	if !ok || !okDrv {
		return
	}

	// 通知所有设备停止
	for _, device := range ch.Devices {
		select {
		case device.StopChan <- struct{}{}:
			zap.L().Info("Device stopping", zap.String("device", device.Name))
		default:
		}
	}

	// 断开驱动连接
	d.Disconnect()

	// 更新通道运行时状态
	cm.mu.Lock()
	if rt, exists := cm.channelRuntime[channelID]; exists {
		rt.Connected = false
	}
	cm.mu.Unlock()
}

// stopChannelInternal 内部停止方法（调用者必须持有锁）
// 用于 UpdateChannel 等需要原子操作的场景
func (cm *ChannelManager) stopChannelInternal(channelID string) {
	ch, ok := cm.channels[channelID]
	d, okDrv := cm.drivers[channelID]

	if !ok || !okDrv {
		return
	}

	// 通知所有设备停止
	for i := range ch.Devices {
		if ch.Devices[i].StopChan != nil {
			select {
			case ch.Devices[i].StopChan <- struct{}{}:
				zap.L().Info("Device stopping during update", zap.String("device", ch.Devices[i].Name))
			default:
			}
		}
	}

	// 断开驱动连接
	d.Disconnect()
	zap.L().Info("Driver disconnected during channel update", zap.String("channel", channelID))
}

// GetChannels 获取所有通道
func (cm *ChannelManager) GetChannels() []model.Channel {
	cm.mu.RLock()
	defer cm.mu.RUnlock()
	// 从sqlite中获取通道信息
	// 初始化服务

	var channels []*model.Channel
	var err error

	if cm.channelService != nil {
		channels, err = cm.channelService.GetAllChannelsWithDevices(cm.ctx)
		if err != nil {
			zap.L().Error("从 SQLite 获取通道列表失败", zap.Error(err))
		}
	}

	if channels == nil || len(channels) == 0 {
		channels = make([]*model.Channel, 0, len(cm.channels))
		for _, ch := range cm.channels {
			channels = append(channels, ch)
		}
	}

	result := make([]model.Channel, 0, len(channels))
	for _, ch := range channels {
		c := *ch

		if node := cm.stateManager.GetNode(c.ID); node != nil {
			c.NodeRuntime = &model.NodeRuntime{
				FailCount:     node.Runtime.FailCount,
				SuccessCount:  node.Runtime.SuccessCount,
				LastFailTime:  node.Runtime.LastFailTime,
				NextRetryTime: node.Runtime.NextRetryTime,
				State:         int(node.Runtime.State),
			}
		}

		for i := range c.Devices {
			if node := cm.stateManager.GetNode(c.Devices[i].ID); node != nil {
				c.Devices[i].State = int(node.Runtime.State)
				c.Devices[i].NodeRuntime = &model.NodeRuntime{
					FailCount:     node.Runtime.FailCount,
					SuccessCount:  node.Runtime.SuccessCount,
					LastFailTime:  node.Runtime.LastFailTime,
					NextRetryTime: node.Runtime.NextRetryTime,
					State:         int(node.Runtime.State),
				}
			}
			if mc := model.GetGlobalMetricsCollector(); mc != nil {
				metrics := mc.GetDeviceMetrics(c.Devices[i].ID)
				c.Devices[i].QualityScore = metrics.HealthScore
			}
		}

		result = append(result, c)
	}

	return result

	//// 获取所有通道（含设备）
	//ctx := context.Background()
	//channels, err := channelService.GetAllChannelsWithDevices(ctx)
	//if err != nil {
	//	log.Printf("获取通道列表失败: %v", err)
	//}
	//
	//channels := make([]model.Channel, 0, len(cm.channels))
	//for _, ch := range cm.channels {
	//	c := *ch
	//	if node := cm.stateManager.GetNode(c.ID); node != nil {
	//		c.NodeRuntime = &model.NodeRuntime{
	//			FailCount:     node.Runtime.FailCount,
	//			SuccessCount:  node.Runtime.SuccessCount,
	//			LastFailTime:  node.Runtime.LastFailTime,
	//			NextRetryTime: node.Runtime.NextRetryTime,
	//			State:         int(node.Runtime.State),
	//		}
	//	}
	//	// Also update Device Runtime
	//	for i := range c.Devices {
	//		if node := cm.stateManager.GetNode(c.Devices[i].ID); node != nil {
	//			c.Devices[i].State = int(node.Runtime.State)
	//		}
	//	}
	//
	//	channels = append(channels, c)
	//}
	//return channels
}

// GetStateManager 获取状态管理器
func (cm *ChannelManager) GetStateManager() interface{} {
	cm.mu.RLock()
	defer cm.mu.RUnlock()
	return cm.stateManager
}

// GetDriver 获取通道的驱动实例
func (cm *ChannelManager) GetDriver(channelID string) interface{} {
	cm.mu.RLock()
	defer cm.mu.RUnlock()
	return cm.drivers[channelID]
}

func (cm *ChannelManager) GetAllPoints() map[string]any {
	cm.mu.RLock()
	defer cm.mu.RUnlock()

	result := make(map[string]any)
	for channelID, ch := range cm.channels {
		channelData := make(map[string]interface{})
		for _, dev := range ch.Devices {
			channelData[dev.ID] = dev.Points
		}
		result[channelID] = channelData
	}

	return result
}

// GetChannel 获取指定通道
func (cm *ChannelManager) GetChannel(channelID string) *model.Channel {
	var channel *model.Channel
	var err error

	if cm.channelService != nil {
		channel, err = cm.channelService.GetChannelWithDevices(cm.ctx, channelID)
		if err != nil {
			zap.L().Warn("从 SQLite 获取通道失败", zap.String("channel_id", channelID), zap.Error(err))
		}
	}

	if channel == nil {
		cm.mu.RLock()
		defer cm.mu.RUnlock()

		if ch, ok := cm.channels[channelID]; ok {
			chCopy := *ch
			channel = &chCopy
		} else {
			return nil
		}
	}

	if node := cm.stateManager.GetNode(channel.ID); node != nil {
		channel.NodeRuntime = &model.NodeRuntime{
			FailCount:     node.Runtime.FailCount,
			SuccessCount:  node.Runtime.SuccessCount,
			LastFailTime:  node.Runtime.LastFailTime,
			NextRetryTime: node.Runtime.NextRetryTime,
			State:         int(node.Runtime.State),
		}
	}

	for i := range channel.Devices {
		if node := cm.stateManager.GetNode(channel.Devices[i].ID); node != nil {
			channel.Devices[i].State = int(node.Runtime.State)
			channel.Devices[i].NodeRuntime = &model.NodeRuntime{
				FailCount:     node.Runtime.FailCount,
				SuccessCount:  node.Runtime.SuccessCount,
				LastFailTime:  node.Runtime.LastFailTime,
				NextRetryTime: node.Runtime.NextRetryTime,
				State:         int(node.Runtime.State),
			}
		}
		if mc := model.GetGlobalMetricsCollector(); mc != nil {
			metrics := mc.GetDeviceMetrics(channel.Devices[i].ID)
			channel.Devices[i].QualityScore = metrics.HealthScore
		}
	}

	return channel
	//cm.mu.RLock()
	//defer cm.mu.RUnlock()
	//if ch, ok := cm.channels[channelID]; ok {
	//	c := *ch
	//	if node := cm.stateManager.GetNode(c.ID); node != nil {
	//		c.NodeRuntime = &model.NodeRuntime{
	//			FailCount:     node.Runtime.FailCount,
	//			SuccessCount:  node.Runtime.SuccessCount,
	//			LastFailTime:  node.Runtime.LastFailTime,
	//			NextRetryTime: node.Runtime.NextRetryTime,
	//			State:         int(node.Runtime.State),
	//		}
	//	}
	//	return &c
	//}
	//return nil
}

// GetChannelDevices 获取指定通道的所有设备
func (cm *ChannelManager) GetChannelDevices(channelID string) []model.Device {
	var devices []*model.Device
	var err error

	if cm.channelService != nil {
		devices, err = cm.channelService.GetDevicesByChannelID(cm.ctx, channelID)
		if err != nil {
			zap.L().Warn("从 SQLite 获取设备列表失败", zap.String("channel_id", channelID), zap.Error(err))
		}
	}

	if devices == nil || len(devices) == 0 {
		cm.mu.RLock()
		defer cm.mu.RUnlock()

		if ch, ok := cm.channels[channelID]; ok {
			devices = make([]*model.Device, len(ch.Devices))
			for i := range ch.Devices {
				devices[i] = &ch.Devices[i]
			}
		} else {
			return nil
		}
	}

	result := make([]model.Device, len(devices))
	for i, dev := range devices {
		result[i] = *dev

		if node := cm.stateManager.GetNode(dev.ID); node != nil {
			result[i].State = int(node.Runtime.State)
			result[i].NodeRuntime = &model.NodeRuntime{
				FailCount:     node.Runtime.FailCount,
				SuccessCount:  node.Runtime.SuccessCount,
				LastFailTime:  node.Runtime.LastFailTime,
				NextRetryTime: node.Runtime.NextRetryTime,
				State:         int(node.Runtime.State),
			}
		}

		if mc := model.GetGlobalMetricsCollector(); mc != nil {
			metrics := mc.GetDeviceMetrics(dev.ID)
			result[i].QualityScore = metrics.HealthScore
		}
	}

	return result
	//cm.mu.RLock()
	//defer cm.mu.RUnlock()
	//
	//if ch, ok := cm.channels[channelID]; ok {
	//	// Return a copy with state populated
	//	devices := make([]model.Device, len(ch.Devices))
	//	for i, dev := range ch.Devices {
	//		devices[i] = dev
	//		// Populate state
	//		if node := cm.stateManager.GetNode(dev.ID); node != nil {
	//			devices[i].State = int(node.Runtime.State)
	//			devices[i].NodeRuntime = &model.NodeRuntime{
	//				FailCount:     node.Runtime.FailCount,
	//				SuccessCount:  node.Runtime.SuccessCount,
	//				LastFailTime:  node.Runtime.LastFailTime,
	//				NextRetryTime: node.Runtime.NextRetryTime,
	//				State:         int(node.Runtime.State),
	//			}
	//		}
	//		if mc := model.GetGlobalMetricsCollector(); mc != nil {
	//			metrics := mc.GetDeviceMetrics(dev.ID)
	//			devices[i].QualityScore = metrics.HealthScore
	//		}
	//	}
	//	return devices
	//}
	//return nil
}

// GetDevice 获取指定通道下的指定设备
func (cm *ChannelManager) GetDevice(channelID, deviceID string) *model.Device {
	cm.mu.RLock()
	defer cm.mu.RUnlock()

	if ch, ok := cm.channels[channelID]; ok {
		for i, dev := range ch.Devices {
			if dev.ID == deviceID {
				// Return a copy with state populated
				d := ch.Devices[i]
				if node := cm.stateManager.GetNode(d.ID); node != nil {
					d.State = int(node.Runtime.State)
					d.NodeRuntime = &model.NodeRuntime{
						FailCount:     node.Runtime.FailCount,
						SuccessCount:  node.Runtime.SuccessCount,
						LastFailTime:  node.Runtime.LastFailTime,
						NextRetryTime: node.Runtime.NextRetryTime,
						State:         int(node.Runtime.State),
					}
				}
				if mc := model.GetGlobalMetricsCollector(); mc != nil {
					metrics := mc.GetDeviceMetrics(d.ID)
					d.QualityScore = metrics.HealthScore
				}
				return &d
			}
		}
	}
	return nil
}

// GetDevicePoints 获取指定设备的点位列表（仅返回点位定义）
func (cm *ChannelManager) GetDevicePoints(channelID, deviceID string) ([]model.Point, error) {
	cm.mu.RLock()
	defer cm.mu.RUnlock()

	ch, ok := cm.channels[channelID]
	if !ok {
		return nil, fmt.Errorf("channel %s not found", channelID)
	}

	for _, dev := range ch.Devices {
		if dev.ID == deviceID {
			return dev.Points, nil
		}
	}

	return nil, fmt.Errorf("device %s not found in channel %s", deviceID, channelID)
}

// GetDevicePointsWithData 获取指定设备的点位数据（执行实际读取）
// 如果未找到则降级到数据库查询并动态初始化驱动。函数会执行实际的点位读取操作，
// 并根据读取结果更新设备状态机的状态。
//
// 参数说明：
//   - channelID: 通道ID，用于定位所属的通信通道
//   - deviceID: 设备ID，用于定位具体的采集设备
//
// 返回值说明：
//   - []model.PointData: 点位数据列表，包含每个点位的最新读取值、质量状态和时间戳
//   - error: 错误信息，当通道不存在、驱动不可用或数据库查询失败时返回错误
//
// 处理流程：
//  1. 在内存缓存中查找通道、驱动和设备
//  2. 提取设备的 slave_id 配置（用于 Modbus 等协议）
//  3. 如果缓存未命中，从数据库加载设备和点位信息，并初始化驱动
//  4. 根据设备在线状态动态调整读取超时时间
//  5. 执行点位批量读取操作
//  6. 将读取结果转换为 PointData 格式，统计成功/失败数量
//  7. 更新设备状态机（FinalizeCollect）
//  8. 返回点位数据列表（即使部分点位读取失败也返回数据，质量标记为 Bad）
func (cm *ChannelManager) GetDevicePointsWithData(channelID, deviceID string) ([]model.PointData, error) {
	var d drv.Driver
	//var mu *sync.Mutex
	var foundDev *model.Device
	var slaveID uint8
	var node *DeviceNodeTemplate
	var points []model.Point

	// 第一阶段：从内存缓存中查找通道、驱动和设备信息（废弃）
	//cm.mu.RLock()
	//defer cm.mu.RUnlock()
	//
	//ch, ok := cm.channels[channelID]
	//d, okDrv := cm.drivers[channelID]
	//mu, okMu := cm.driverMus[channelID]
	//
	//if ok && okDrv {
	//	for i := range ch.Devices {
	//		if ch.Devices[i].ID == deviceID {
	//			foundDev = &ch.Devices[i]
	//			break
	//		}
	//	}
	//
	//	if foundDev != nil {
	//		slaveIDVal := foundDev.Config["slave_id"]
	//		if slaveIDVal != nil {
	//			switch val := slaveIDVal.(type) {
	//			case float64:
	//				slaveID = uint8(val)
	//			case int:
	//				slaveID = uint8(val)
	//			case int64:
	//				slaveID = uint8(val)
	//			case uint8:
	//				slaveID = val
	//			case string:
	//				if i, err := strconv.Atoi(val); err == nil {
	//					slaveID = uint8(i)
	//				}
	//			}
	//		}
	//		node = cm.stateManager.GetNode(deviceID)
	//	}
	//}

	//如果缓存未命中或设备无点位配置，从数据库加载并初始化驱动
	//if !ok || !okDrv {
	ctx, cancel := context.WithTimeout(context.Background(), DBOperationTimeout)
	defer cancel()

	var err error
	var channel *model.Channel

	// 从数据库加载通道、设备信息和点位信息
	channel, foundDev, points, err = cm.channelService.GetChannelDeviceWithPoints(ctx, channelID, deviceID)
	if err != nil {
		return nil, fmt.Errorf("failed to get device and points from database: %w", err)
	}

	driverInstance, driverExists := drv.GetDriver(channel.Protocol)
	if !driverExists {
		return nil, fmt.Errorf("driver for protocol %s not found", channel.Protocol)
	}

	err = driverInstance.Init(model.DriverConfig{
		ChannelID: channel.ID,
		Protocol:  channel.Protocol,
		Config:    channel.Config,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to init driver: %w", err)
	}

	d = driverInstance
	//mu = &sync.Mutex{}
	//okMu = false
	//}
	// 从设备配置中获取从机ID
	if slaveIDVal, exists := foundDev.Config["slave_id"]; exists {
		switch val := slaveIDVal.(type) {
		case float64:
			slaveID = uint8(val)
		case int:
			slaveID = uint8(val)
		case int64:
			slaveID = uint8(val)
		case uint8:
			slaveID = val
		case string:
			if i, err := strconv.Atoi(val); err == nil {
				slaveID = uint8(i)
			}
		}

	} else {
		points = foundDev.Points
	}

	if d == nil {
		return nil, fmt.Errorf("driver not available")
	}

	if len(points) == 0 {
		zap.L().Warn("No points found for device", zap.String("device_id", deviceID))
		return []model.PointData{}, nil
	}

	//// 第三阶段：加锁保护驱动访问，设置设备配置和从机ID
	//if okMu {
	//	mu.Lock()
	//	defer mu.Unlock()
	//} else {
	//	mu.Lock()
	//	defer mu.Unlock()
	//}

	if slaveID > 0 {
		d.SetSlaveID(slaveID)
	}

	configCopy := make(map[string]any)
	for k, v := range foundDev.Config {
		configCopy[k] = v
	}
	configCopy["_internal_device_id"] = deviceID
	d.SetDeviceConfig(configCopy)

	for i := range points {
		points[i].DeviceID = deviceID
	}

	// 第四阶段：根据设备在线状态动态调整读取超时时间
	timeout := DriverReadTimeout
	if node != nil && node.Runtime.State != NodeStateOnline {
		timeout = OfflineDeviceQuickTimeout
	}

	readCtx, readCancel := context.WithTimeout(context.Background(), timeout)
	defer readCancel()

	results, err := d.ReadPoints(readCtx, points)
	if err != nil {
		zap.L().Warn("Failed to read points for device", zap.String("device_id", deviceID), zap.Error(err))
	}

	// 第五阶段：将读取结果转换为 PointData 格式，构建结果映射表
	pointsData := make([]model.PointData, 0, len(points))
	now := time.Now()

	resultMap := make(map[string]model.Value)
	if results != nil {
		for _, result := range results {
			resultMap[result.PointID] = result
		}
	}

	// 第六阶段：遍历所有点位，填充读取值和质量状态，统计成功/失败数量
	successCount := 0
	failCount := 0
	for _, point := range points {
		pd := model.PointData{
			ID:           point.ID,
			Name:         point.Name,
			SlaveID:      slaveID,
			RegisterType: point.RegisterType.String(),
			FunctionCode: point.FunctionCode,
			Address:      point.Address,
			DataType:     point.DataType,
			Unit:         point.Unit,
			Timestamp:    now,
			Quality:      "Bad",
			Value:        0.0,
			ReadWrite:    point.ReadWrite,
		}

		if result, exists := resultMap[point.ID]; exists {
			pd.Value = result.Value
			pd.Quality = result.Quality
			if !result.TS.IsZero() {
				pd.Timestamp = result.TS
			}
			if pd.Quality == "Good" {
				successCount++
			} else {
				failCount++
			}
		} else {
			failCount++
		}

		pointsData = append(pointsData, pd)
	}

	// 第七阶段：更新设备状态机，根据采集结果修正设备在线状态
	if node != nil {
		collectCtx := &CollectContext{
			TotalCmd:   successCount + failCount,
			SuccessCmd: successCount,
			FailCmd:    failCount,
		}
		cm.stateManager.FinalizeCollect(node, collectCtx)
	}

	return pointsData, nil

	//cm.mu.RLock()
	//
	//// 1. 获取 Channel 和 Driver
	//ch, ok := cm.channels[channelID]
	//d, okDrv := cm.drivers[channelID]
	//mu, okMu := cm.driverMus[channelID]
	//
	//if !ok || !okDrv {
	//	cm.mu.RUnlock()
	//	return nil, fmt.Errorf("channel not found")
	//}
	//
	//// 2. 查找设备 (直接在 map/slice 中查找，避免 GetDevice 的锁开销和指针逃逸问题)
	//var foundDev *model.Device
	//for i := range ch.Devices {
	//	if ch.Devices[i].ID == deviceID {
	//		foundDev = &ch.Devices[i]
	//		break
	//	}
	//}
	//
	//if foundDev == nil {
	//	cm.mu.RUnlock()
	//	return nil, fmt.Errorf("device not found")
	//}
	//
	//// 3. 复制必要的数据 (避免持有锁进行 IO，也避免竞态条件)
	//pointsCopy := make([]model.Point, len(foundDev.Points))
	//copy(pointsCopy, foundDev.Points)
	//
	//slaveIDVal := foundDev.Config["slave_id"]
	//devID := foundDev.ID
	//// 提前复制 slave_id 值，避免释放锁后指针无效
	//slaveID := uint8(0)
	//if slaveIDVal != nil {
	//	switch val := slaveIDVal.(type) {
	//	case float64:
	//		slaveID = uint8(val)
	//	case int:
	//		slaveID = uint8(val)
	//	case int64:
	//		slaveID = uint8(val)
	//	case uint8:
	//		slaveID = val
	//	case string:
	//		if i, err := strconv.Atoi(val); err == nil {
	//			slaveID = uint8(i)
	//		}
	//	}
	//}
	//// 获取节点以便后续根据读取结果更新状态
	//node := cm.stateManager.GetNode(devID)
	//
	//cm.mu.RUnlock() // 释放 ChannelManager 锁
	//
	//// 4. 互斥锁保护驱动访问
	//if okMu {
	//	mu.Lock()
	//	defer mu.Unlock()
	//}
	//
	//// 设置从机 ID（如果是 Modbus）
	//if slaveIDVal != nil {
	//	if slaveIDUint, ok := slaveIDVal.(float64); ok {
	//		d.SetSlaveID(uint8(slaveIDUint))
	//	} else if slaveIDInt, ok := slaveIDVal.(int); ok {
	//		d.SetSlaveID(uint8(slaveIDInt))
	//	}
	//}
	//
	//// 设置设备配置 (BACnet 等需要 IP/Port)
	//// For BACnet, add _internal_device_id to map string device ID to BACnet instance ID
	//configCopy := make(map[string]any)
	//for k, v := range foundDev.Config {
	//	configCopy[k] = v
	//}
	//configCopy["_internal_device_id"] = devID
	//d.SetDeviceConfig(configCopy)
	//
	//// Ensure DeviceID is set on points for the driver
	//for i := range pointsCopy {
	//	pointsCopy[i].DeviceID = devID
	//}
	//
	//// 读取点位数据
	//timeout := 5 * time.Second
	//if node != nil && node.Runtime.State != NodeStateOnline {
	//	timeout = 200 * time.Millisecond
	//}
	//
	//ctx, cancel := context.WithTimeout(context.Background(), timeout)
	//defer cancel()
	//
	//results, err := d.ReadPoints(ctx, pointsCopy)
	//if err != nil {
	//	zap.L().Warn("Failed to read points for device", zap.String("device_id", deviceID), zap.Error(err))
	//	// Don't return error, return points with Bad quality so user can still manage them
	//}
	//
	//// 转换为 PointData 格式
	//points := make([]model.PointData, 0, len(pointsCopy))
	//now := time.Now()
	//
	//// 构建结果 map 以便快速查找
	//resultMap := make(map[string]model.Value)
	//if results != nil {
	//	for _, result := range results {
	//		resultMap[result.PointID] = result
	//	}
	//}
	//
	//// 按配置顺序返回点位数据
	//successCount := 0
	//failCount := 0
	//for _, point := range pointsCopy {
	//	pd := model.PointData{
	//		ID:           point.ID,
	//		Name:         point.Name,
	//		SlaveID:      slaveID,
	//		RegisterType: point.RegisterType.String(),
	//		FunctionCode: point.FunctionCode,
	//		Address:      point.Address,
	//		DataType:     point.DataType,
	//		Unit:         point.Unit,
	//		Timestamp:    now,
	//		Quality:      "Bad", // Default to Bad if read failed
	//		Value:        0.0,
	//		ReadWrite:    point.ReadWrite,
	//	}
	//
	//	// 从结果中获取实际读取的值
	//	if result, exists := resultMap[point.ID]; exists {
	//		pd.Value = result.Value
	//		pd.Quality = result.Quality
	//		if !result.TS.IsZero() {
	//			pd.Timestamp = result.TS
	//		}
	//		if pd.Quality == "Good" {
	//			successCount++
	//		} else {
	//			failCount++
	//		}
	//	} else {
	//		// 未返回视为失败一次
	//		failCount++
	//	}
	//
	//	points = append(points, pd)
	//}
	//
	//// 根据读点结果立即修正设备状态：一次成功即可恢复 Online
	//if node != nil {
	//	collectCtx := &CollectContext{
	//		TotalCmd:   successCount + failCount,
	//		SuccessCmd: successCount,
	//		FailCmd:    failCount,
	//	}
	//	cm.stateManager.FinalizeCollect(node, collectCtx)
	//}
	//
	//return points, nil
}

// WritePoint 写入指定通道下设备点位的值
func (cm *ChannelManager) WritePoint(channelID, deviceID, pointID string, value any) error {
	cm.mu.RLock()
	_, ok := cm.channels[channelID]
	d, okDrv := cm.drivers[channelID]
	mu, okMu := cm.driverMus[channelID]
	cm.mu.RUnlock()

	if !ok || !okDrv {
		return fmt.Errorf("channel not found")
	}

	dev := cm.GetDevice(channelID, deviceID)
	if dev == nil {
		return fmt.Errorf("device not found")
	}

	// 查找点位配置
	var targetPoint model.Point
	found := false
	for _, p := range dev.Points {
		if p.ID == pointID {
			targetPoint = p
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("point not found")
	}

	// Ensure DeviceID is set
	targetPoint.DeviceID = dev.ID

	// 互斥锁保护驱动访问
	if okMu {
		mu.Lock()
		defer mu.Unlock()
	}

	// 设置从机 ID（如果是 Modbus）
	if slaveID, ok := dev.Config["slave_id"]; ok {
		if slaveIDUint, ok := slaveID.(float64); ok {
			d.SetSlaveID(uint8(slaveIDUint))
		} else if slaveIDInt, ok := slaveID.(int); ok {
			d.SetSlaveID(uint8(slaveIDInt))
		}
	}

	// 设置设备配置
	// Inject _internal_device_id
	config := make(map[string]any)
	for k, v := range dev.Config {
		config[k] = v
	}
	config["_internal_device_id"] = dev.ID
	d.SetDeviceConfig(config)

	ctx, cancel := context.WithTimeout(context.Background(), DriverWriteTimeout)
	defer cancel()

	return d.WritePoint(ctx, targetPoint, value)
}

// ReadPoint 读取指定通道下设备点位的值
func (cm *ChannelManager) ReadPoint(channelID, deviceID, pointID string) (model.Value, error) {
	cm.mu.RLock()
	_, ok := cm.channels[channelID]
	d, okDrv := cm.drivers[channelID]
	mu, okMu := cm.driverMus[channelID]
	cm.mu.RUnlock()

	if !ok || !okDrv {
		return model.Value{}, fmt.Errorf("channel not found")
	}

	dev := cm.GetDevice(channelID, deviceID)
	if dev == nil {
		return model.Value{}, fmt.Errorf("device not found")
	}

	// 查找点位配置
	var targetPoint model.Point
	found := false
	for _, p := range dev.Points {
		if p.ID == pointID {
			targetPoint = p
			found = true
			break
		}
	}
	if !found {
		return model.Value{}, fmt.Errorf("point not found")
	}

	// Ensure DeviceID is set
	targetPoint.DeviceID = dev.ID

	// 互斥锁保护驱动访问
	if okMu {
		mu.Lock()
		defer mu.Unlock()
	}

	// 设置从机 ID（如果是 Modbus）
	if slaveID, ok := dev.Config["slave_id"]; ok {
		if slaveIDUint, ok := slaveID.(float64); ok {
			d.SetSlaveID(uint8(slaveIDUint))
		} else if slaveIDInt, ok := slaveID.(int); ok {
			d.SetSlaveID(uint8(slaveIDInt))
		}
	}

	// 设置设备配置
	// Inject _internal_device_id
	config := make(map[string]any)
	for k, v := range dev.Config {
		config[k] = v
	}
	config["_internal_device_id"] = dev.ID
	d.SetDeviceConfig(config)

	ctx, cancel := context.WithTimeout(context.Background(), DriverWriteTimeout)
	defer cancel()

	results, err := d.ReadPoints(ctx, []model.Point{targetPoint})
	if err != nil {
		return model.Value{}, err
	}

	// Try finding by Name (most common)
	if v, ok := results[targetPoint.Name]; ok {
		return v, nil
	}
	// Try finding by ID
	if v, ok := results[targetPoint.ID]; ok {
		return v, nil
	}
	// Fallback: if single result, return it
	if len(results) == 1 {
		for _, v := range results {
			return v, nil
		}
	}

	return model.Value{}, fmt.Errorf("point value not returned")
}

// Shutdown 关闭所有通道
func (cm *ChannelManager) Shutdown() {
	cm.cancel()
	cm.mu.Lock()
	defer cm.mu.Unlock()

	for _, ch := range cm.channels {
		for _, dev := range ch.Devices {
			select {
			case dev.StopChan <- struct{}{}:
			default:
			}
		}
	}

	for _, d := range cm.drivers {
		d.Disconnect()
	}
}

// ScanChannel 扫描通道下的设备
func (cm *ChannelManager) ScanChannel(channelID string, params map[string]any) (any, error) {
	cm.mu.RLock()
	d, okDrv := cm.drivers[channelID]
	mu, okMu := cm.driverMus[channelID]
	ch, okCh := cm.channels[channelID]
	cm.mu.RUnlock()

	if !okDrv {
		return nil, fmt.Errorf("channel driver not found")
	}

	// Cast to Scanner
	scanner, ok := d.(drv.Scanner)
	if !ok {
		return nil, fmt.Errorf("driver does not support scanning")
	}

	if params == nil {
		params = make(map[string]any)
	}

	// Inject existing device IDs for BACnet to mark duplicates
	if okCh && ch.Protocol == "bacnet-ip" {
		var existingIDs []int
		for _, dev := range ch.Devices {
			if v, ok := dev.Config["device_id"]; ok {
				if id, ok := v.(int); ok {
					existingIDs = append(existingIDs, id)
				} else if id, ok := v.(float64); ok {
					existingIDs = append(existingIDs, int(id))
				}
			}
		}
		params["existing_device_ids"] = existingIDs
	}

	if okMu {
		mu.Lock()
		defer mu.Unlock()
	}

	ctx, cancel := context.WithTimeout(context.Background(), DriverScanTimeout)
	defer cancel()

	return scanner.Scan(ctx, params)
}

// ScanDevice 扫描设备下的对象（点位）
func (cm *ChannelManager) ScanDevice(channelID, deviceID string, params map[string]any) (any, error) {
	cm.mu.RLock()
	d, okDrv := cm.drivers[channelID]
	mu, okMu := cm.driverMus[channelID]
	ch, okCh := cm.channels[channelID]
	cm.mu.RUnlock()

	if !okDrv || !okCh {
		return nil, fmt.Errorf("channel or driver not found")
	}

	// Cast to ObjectScanner
	scanner, ok := d.(drv.ObjectScanner)
	if !ok {
		return nil, fmt.Errorf("driver does not support object scanning")
	}

	// Find the device to extract configuration
	var targetDev *model.Device
	for _, dev := range ch.Devices {
		if dev.ID == deviceID {
			targetDev = &dev
			break
		}
	}
	if targetDev == nil {
		return nil, fmt.Errorf("device not found")
	}

	if params == nil {
		params = make(map[string]any)
	}

	// Inject protocol-specific device ID into params
	// For BACnet, we need "device_id" (int)
	if ch.Protocol == "bacnet-ip" {
		// 优先使用 instance_id，其次 device_id
		if v, ok := targetDev.Config["instance_id"]; ok {
			params["device_id"] = v
		} else if v, ok := targetDev.Config["device_id"]; ok {
			params["device_id"] = v
		}
		// Also pass IP if available (for unicast optimization)
		if v, ok := targetDev.Config["ip"]; ok {
			params["ip"] = v
		}
	} else if ch.Protocol == "opc-ua" {
		// For OPC UA, merge device config to ensure endpoint/security options are available
		for k, v := range targetDev.Config {
			if _, exists := params[k]; !exists {
				params[k] = v
			}
		}
	}

	if okMu {
		mu.Lock()
		defer mu.Unlock()
	}

	ctx, cancel := context.WithTimeout(context.Background(), DriverObjectScanTimeout) // 对象扫描需要更长的超时时间
	defer cancel()

	return scanner.ScanObjects(ctx, params)
}

// AddDevice 添加设备到通道
func (cm *ChannelManager) AddDevice(channelID string, dev *model.Device) error {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	ch, ok := cm.channels[channelID]
	if !ok {
		return fmt.Errorf("channel not found")
	}

	// 检查设备是否存在
	for _, d := range ch.Devices {
		if d.ID == dev.ID {
			return fmt.Errorf("device %s already exists", dev.ID)
		}
		// Check for duplicate BACnet Device Instance ID
		if ch.Protocol == "bacnet-ip" {
			newID, okNew := getDeviceID(dev.Config)
			oldID, okOld := getDeviceID(d.Config)
			if okNew && okOld && newID == oldID {
				return fmt.Errorf("BACnet device with Instance ID %d already exists", newID)
			}
		}
	}

	if (ch.Protocol == "modbus-tcp" || ch.Protocol == "modbus-rtu" || ch.Protocol == "modbus-rtu-over-tcp") && dev.Config != nil {
		if _, ok := dev.Config["auto_points_range"]; ok {
			cm.autoGenerateModbusPointsFromConfig(dev)
		}
	}

	// DL/T645 Auto-create points
	if ch.Protocol == "dlt645" && len(dev.Points) == 0 {
		// Try to get device address from config
		addrStr := ""
		if addr, ok := dev.Config["station_address"]; ok {
			addrStr = fmt.Sprintf("%v", addr)
		} else if addr, ok := dev.Config["address"]; ok {
			// Fallback if user used "address"
			addrStr = fmt.Sprintf("%v", addr)
		}

		if addrStr != "" {
			// Define default points
			defaultPoints := []model.Point{
				{
					Name:      "A 相电压",
					ID:        "a_phase_voltage",
					Address:   fmt.Sprintf("%s#02-01-01-00", addrStr),
					DataType:  "uint16",
					ReadWrite: "R",
					Scale:     0.1,
					Unit:      "V",
				},
				{
					Name:      "A 相电流",
					ID:        "a_phase_current",
					Address:   fmt.Sprintf("%s#02-02-01-00", addrStr),
					DataType:  "uint32",
					ReadWrite: "R",
					Scale:     0.001,
					Unit:      "A",
				},
				{
					Name:      "瞬时 A 相有功功率",
					ID:        "instant_a_active_power",
					Address:   fmt.Sprintf("%s#02-03-01-00", addrStr),
					DataType:  "uint32",
					ReadWrite: "R",
					Scale:     0.0001,
					Unit:      "kW",
				},
			}

			// Validate and append
			for _, p := range defaultPoints {
				p.DeviceID = dev.ID
				if err := cm.deviceCollector.ValidatePoint(ch, &p); err == nil {
					dev.Points = append(dev.Points, p)
				} else {
					zap.L().Warn("Failed to validate default DLT645 point", zap.String("point", p.Name), zap.Error(err))
				}
			}
		}
	}

	// 格式化配置（修正科学计数法等问题）
	sanitizeDeviceConfig(dev.Config)

	// 初始化运行时
	dev.StopChan = make(chan struct{})

	// 为新设备创建设备文件
	if dev.DeviceFile == "" {
		// 构建设备文件路径
		deviceFilePath := fmt.Sprintf("conf/devices/%s/%s.yaml", ch.Protocol, dev.ID)
		dev.DeviceFile = deviceFilePath

		// 确保设备文件目录存在
		deviceDir := filepath.Dir(deviceFilePath)
		if err := os.MkdirAll(deviceDir, 0755); err != nil {
			zap.L().Warn("Failed to create device directory", zap.String("dir", deviceDir), zap.Error(err))
		} else {
			// 保存设备配置到文件
			if err := saveDeviceToFile(deviceFilePath, dev, ch.Protocol); err != nil {
				zap.L().Warn("Failed to save device file", zap.String("file", deviceFilePath), zap.Error(err))
			} else {
				zap.L().Info("Device file created", zap.String("file", deviceFilePath))
			}
		}
	}

	// 添加到列表
	ch.Devices = append(ch.Devices, *dev)

	// 注册到状态管理器
	cm.stateManager.RegisterNode(dev.ID, dev.Name)

	// 如果通道已启用且驱动已就绪，启动设备采集
	if d, ok := cm.drivers[channelID]; ok && ch.Enable && dev.Enable {
		// 获取切片中最新的那个设备的指针
		newDev := &ch.Devices[len(ch.Devices)-1]
		if newDev.Interval > 0 {
			// 获取设备节点
			node := cm.stateManager.GetNode(newDev.ID)
			if node != nil {
				collectorNode := convertToSchedulerNode(node)
				go cm.deviceCollector.DeviceLoop(newDev, d, ch, collectorNode, &scheduler.DeviceLoopConfig{
					Ctx:      cm.ctx,
					StopChan: newDev.StopChan,
					ShouldCollectFn: func(n *scheduler.DeviceNodeTemplate) bool {
						return cm.stateManager.ShouldCollect(convertToManagerNode(n))
					},
					FinalizeCollectFn: func(n *scheduler.DeviceNodeTemplate, ctx *scheduler.CollectContext) {
						cm.stateManager.FinalizeCollect(convertToManagerNode(n), convertToManagerCollectContext(ctx))
					},
					PipelinePushFn: cm.pipeline.Push,
					DriverMutexGetter: func(channelID string) interface{} {
						cm.mu.RLock()
						defer cm.mu.RUnlock()
						return cm.driverMus[channelID]
					},
				})
				zap.L().Info("Device started", zap.String("device", dev.Name))
			} else {
				zap.L().Warn("Device node not found in state manager", zap.String("device", dev.Name))
			}
		} else {
			zap.L().Warn("Device interval must be positive, skipping start", zap.String("device", dev.Name), zap.Duration("interval", time.Duration(newDev.Interval)))
		}
	}

	return cm.saveChannels()
}

// saveDeviceToFile 保存设备配置到文件
func saveDeviceToFile(filePath string, dev *model.Device, protocol string) error {
	// 创建设备配置副本，只保存需要的字段
	deviceConfig := model.Device{
		ID:       dev.ID,
		Name:     dev.Name,
		Enable:   dev.Enable,
		Interval: dev.Interval,
		Config:   dev.Config,
		Storage:  dev.Storage,
		Points:   dev.Points,
	}

	// 序列化为 YAML
	data, err := yaml.Marshal(deviceConfig)
	if err != nil {
		return err
	}

	// 如果协议不是 Modbus，移除 Modbus 特有字段 (register_type, function_code)
	if !strings.HasPrefix(protocol, "modbus") {
		var rawMap map[string]interface{}
		if err := yaml.Unmarshal(data, &rawMap); err != nil {
			return err // Should not happen
		}

		if points, ok := rawMap["points"].([]interface{}); ok {
			for i := range points {
				if pMap, ok := points[i].(map[string]interface{}); ok {
					delete(pMap, "register_type")
					delete(pMap, "function_code")
				}
			}
			// 重新序列化
			data, err = yaml.Marshal(rawMap)
			if err != nil {
				return err
			}
		}
	}

	// 写入文件
	return os.WriteFile(filePath, data, 0644)
}

// AddPoint 添加点位到设备
func (cm *ChannelManager) AddPoint(channelID, deviceID string, point *model.Point) error {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	ch, ok := cm.channels[channelID]
	inMemory := ok // 标记是否在内存中

	if !ok {
		// 如果内存中没有，尝试从数据库加载
		if cm.channelService != nil {
			ctx, cancel := context.WithTimeout(context.Background(), DriverWriteTimeout)
			defer cancel()
			dbChannel, dbDevice, dbPoints, err := cm.channelService.GetChannelDeviceWithPoints(ctx, channelID, deviceID)
			if err != nil {
				return fmt.Errorf("channel not found in memory or database: %w", err)
			}
			// 构建临时通道对象用于验证和更新数据库
			ch = &model.Channel{
				ID:       dbChannel.ID,
				Name:     dbChannel.Name,
				Protocol: dbChannel.Protocol,
				Enable:   dbChannel.Enable,
				Config:   dbChannel.Config,
				Devices: []model.Device{
					{
						ID:     dbDevice.ID,
						Name:   dbDevice.Name,
						Points: dbPoints,
					},
				},
			}
		} else {
			return fmt.Errorf("channel not found")
		}
	}

	idx := -1
	for i, d := range ch.Devices {
		if d.ID == deviceID {
			idx = i
			break
		}
	}
	if idx == -1 {
		return fmt.Errorf("device not found")
	}

	dev := &ch.Devices[idx]

	// Check if point ID already exists
	for _, p := range dev.Points {
		if p.ID == point.ID {
			return fmt.Errorf("point %s already exists", point.ID)
		}
	}

	// Validate point based on protocol
	if err := cm.deviceCollector.ValidatePoint(ch, point); err != nil {
		return err
	}

	// Add point
	dev.Points = append(dev.Points, *point)

	// 预初始化点位指标（可选，让前端能立即看到点位）
	if mc := model.GetGlobalMetricsCollector(); mc != nil {
		mc.RecordPointDebug(channelID, point.ID, []byte{}, nil, "Unknown")
	}

	// 更新 SQLite 数据库
	if cm.channelService != nil {
		ctx, cancel := context.WithTimeout(context.Background(), DBOperationTimeout)
		defer cancel()
		if err := cm.channelService.CreatePoint(ctx, *point, deviceID, channelID); err != nil {
			zap.L().Warn("Failed to create point in database", zap.String("point_id", point.ID), zap.Error(err))
		} else {
			zap.L().Info("Point created in database", zap.String("point_id", point.ID))
		}
	}

	// 只有在内存中的通道才重启设备
	if inMemory {
		zap.L().Info("Restarting device to apply new point",
			zap.String("device_id", deviceID),
			zap.String("point_id", point.ID),
			zap.Int("total_points", len(dev.Points)))
		return cm.restartDeviceLocked(ch, idx)
	}
	zap.L().Info("Point added but device not in memory, skipping restart",
		zap.String("device_id", deviceID),
		zap.String("point_id", point.ID))
	return nil
}

// AddPoints 批量添加点位到设备（单次重启）
func (cm *ChannelManager) AddPoints(channelID, deviceID string, points []model.Point) error {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	ch, ok := cm.channels[channelID]
	inMemory := ok // 标记是否在内存中

	if !ok {
		// 如果内存中没有，尝试从数据库加载
		if cm.channelService != nil {
			ctx, cancel := context.WithTimeout(context.Background(), DriverWriteTimeout)
			defer cancel()
			dbChannel, dbDevice, dbPoints, err := cm.channelService.GetChannelDeviceWithPoints(ctx, channelID, deviceID)
			if err != nil {
				return fmt.Errorf("channel not found in memory or database: %w", err)
			}
			// 构建临时通道对象用于验证和更新数据库
			ch = &model.Channel{
				ID:       dbChannel.ID,
				Name:     dbChannel.Name,
				Protocol: dbChannel.Protocol,
				Enable:   dbChannel.Enable,
				Config:   dbChannel.Config,
				Devices: []model.Device{
					{
						ID:     dbDevice.ID,
						Name:   dbDevice.Name,
						Points: dbPoints,
					},
				},
			}
		} else {
			return fmt.Errorf("channel not found")
		}
	}

	idx := -1
	for i, d := range ch.Devices {
		if d.ID == deviceID {
			idx = i
			break
		}
	}
	if idx == -1 {
		return fmt.Errorf("device not found")
	}

	dev := &ch.Devices[idx]

	// 预检查：ID 冲突 & 校验
	for i := range points {
		// 填充缺省 ID
		if points[i].ID == "" {
			points[i].ID = points[i].Name
		}

		// ID 冲突检测
		for _, existing := range dev.Points {
			if existing.ID == points[i].ID {
				return fmt.Errorf("point %s already exists", points[i].ID)
			}
		}

		// 协议级校验
		if err := cm.deviceCollector.ValidatePoint(ch, &points[i]); err != nil {
			return err
		}
	}

	// 追加到设备点位列表
	dev.Points = append(dev.Points, points...)

	// 批量更新 SQLite 数据库
	if cm.channelService != nil {
		ctx, cancel := context.WithTimeout(context.Background(), DBBatchOperationTimeout)
		defer cancel()
		for _, point := range points {
			if err := cm.channelService.CreatePoint(ctx, point, deviceID, channelID); err != nil {
				zap.L().Warn("Failed to create point in database", zap.String("point_id", point.ID), zap.Error(err))
			} else {
				zap.L().Info("Point created in database", zap.String("point_id", point.ID))
			}
		}
	}

	// 只有在内存中的通道才重启设备
	if inMemory {
		return cm.restartDeviceLocked(ch, idx)
	}
	return nil
}

// UpdatePoint 更新设备点位
func (cm *ChannelManager) UpdatePoint(channelID, deviceID, pointID string, point *model.Point) error {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	ch, ok := cm.channels[channelID]
	if !ok {
		// 如果内存中没有，尝试从数据库加载
		if cm.channelService != nil {
			ctx, cancel := context.WithTimeout(context.Background(), DriverWriteTimeout)
			defer cancel()
			dbChannel, dbDevice, dbPoints, err := cm.channelService.GetChannelDeviceWithPoints(ctx, channelID, deviceID)
			if err != nil {
				return fmt.Errorf("channel not found in memory or database: %w", err)
			}
			// 构建临时通道对象用于验证和更新数据库
			ch = &model.Channel{
				ID:       dbChannel.ID,
				Name:     dbChannel.Name,
				Protocol: dbChannel.Protocol,
				Enable:   dbChannel.Enable,
				Config:   dbChannel.Config,
				Devices: []model.Device{
					{
						ID:     dbDevice.ID,
						Name:   dbDevice.Name,
						Points: dbPoints,
					},
				},
			}
		} else {
			return fmt.Errorf("channel not found")
		}
	}

	idx := -1
	for i, d := range ch.Devices {
		if d.ID == deviceID {
			idx = i
			break
		}
	}
	if idx == -1 {
		return fmt.Errorf("device not found")
	}

	dev := &ch.Devices[idx]

	// Validate point based on protocol
	if err := cm.deviceCollector.ValidatePoint(ch, point); err != nil {
		return err
	}

	// Find and update point
	pointIdx := -1
	for i, p := range dev.Points {
		if p.ID == point.ID {
			pointIdx = i
			break
		}
	}
	if pointIdx == -1 {
		return fmt.Errorf("point not found")
	}

	dev.Points[pointIdx] = *point

	// 更新 SQLite 数据库
	if cm.channelService != nil {
		ctx, cancel := context.WithTimeout(context.Background(), DriverWriteTimeout)
		defer cancel()
		if err := cm.channelService.UpdatePoint(ctx, *point, deviceID, channelID); err != nil {
			zap.L().Warn("Failed to update point in database", zap.String("point_id", point.ID), zap.Error(err))
		} else {
			zap.L().Info("Point updated in database", zap.String("point_id", point.ID))
		}
	}

	// Restart device to apply changes
	return cm.restartDeviceLocked(ch, idx)
}

// RemovePoint 删除设备点位
func (cm *ChannelManager) RemovePoint(channelID, deviceID, pointID string) error {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	ch, ok := cm.channels[channelID]
	if !ok {
		// 如果内存中没有，尝试从数据库加载
		if cm.channelService != nil {
			ctx, cancel := context.WithTimeout(context.Background(), DriverWriteTimeout)
			defer cancel()
			dbChannel, dbDevice, dbPoints, err := cm.channelService.GetChannelDeviceWithPoints(ctx, channelID, deviceID)
			if err != nil {
				return fmt.Errorf("channel not found in memory or database: %w", err)
			}
			// 构建临时通道对象用于更新数据库
			ch = &model.Channel{
				ID:       dbChannel.ID,
				Name:     dbChannel.Name,
				Protocol: dbChannel.Protocol,
				Enable:   dbChannel.Enable,
				Config:   dbChannel.Config,
				Devices: []model.Device{
					{
						ID:     dbDevice.ID,
						Name:   dbDevice.Name,
						Points: dbPoints,
					},
				},
			}
		} else {
			return fmt.Errorf("channel not found")
		}
	}

	idx := -1
	for i, d := range ch.Devices {
		if d.ID == deviceID {
			idx = i
			break
		}
	}
	if idx == -1 {
		return fmt.Errorf("device not found")
	}

	dev := &ch.Devices[idx]

	// Find and remove point
	pointIdx := -1
	for i, p := range dev.Points {
		if p.ID == pointID {
			pointIdx = i
			break
		}
	}
	if pointIdx == -1 {
		return fmt.Errorf("point not found")
	}

	dev.Points = append(dev.Points[:pointIdx], dev.Points[pointIdx+1:]...)

	// 更新 SQLite 数据库
	if cm.channelService != nil {
		ctx, cancel := context.WithTimeout(context.Background(), DriverWriteTimeout)
		defer cancel()
		if err := cm.channelService.DeletePoint(ctx, pointID, deviceID); err != nil {
			zap.L().Warn("Failed to delete point from database", zap.String("point_id", pointID), zap.Error(err))
		} else {
			zap.L().Info("Point deleted from database", zap.String("point_id", pointID))
		}
	}

	// Restart device to apply changes
	return cm.restartDeviceLocked(ch, idx)
}

// RemovePoints 批量删除设备点位
func (cm *ChannelManager) RemovePoints(channelID, deviceID string, pointIDs []string) error {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	ch, ok := cm.channels[channelID]
	if !ok {
		// 如果内存中没有，尝试从数据库加载
		if cm.channelService != nil {
			ctx, cancel := context.WithTimeout(context.Background(), DriverWriteTimeout)
			defer cancel()
			dbChannel, dbDevice, dbPoints, err := cm.channelService.GetChannelDeviceWithPoints(ctx, channelID, deviceID)
			if err != nil {
				return fmt.Errorf("channel not found in memory or database: %w", err)
			}
			// 构建临时通道对象用于更新数据库
			ch = &model.Channel{
				ID:       dbChannel.ID,
				Name:     dbChannel.Name,
				Protocol: dbChannel.Protocol,
				Enable:   dbChannel.Enable,
				Config:   dbChannel.Config,
				Devices: []model.Device{
					{
						ID:     dbDevice.ID,
						Name:   dbDevice.Name,
						Points: dbPoints,
					},
				},
			}
		} else {
			return fmt.Errorf("channel not found")
		}
	}

	idx := -1
	for i, d := range ch.Devices {
		if d.ID == deviceID {
			idx = i
			break
		}
	}
	if idx == -1 {
		return fmt.Errorf("device not found")
	}

	dev := &ch.Devices[idx]

	// Find and remove points
	newPoints := make([]model.Point, 0, len(dev.Points))
	idMap := make(map[string]bool)
	for _, id := range pointIDs {
		idMap[id] = true
	}

	removedCount := 0
	for _, p := range dev.Points {
		if !idMap[p.ID] {
			newPoints = append(newPoints, p)
		} else {
			removedCount++
		}
	}

	if removedCount == 0 {
		return fmt.Errorf("no points found to remove")
	}

	dev.Points = newPoints

	// 更新 SQLite 数据库
	if cm.channelService != nil {
		ctx, cancel := context.WithTimeout(context.Background(), DriverWriteTimeout)
		defer cancel()
		if err := cm.channelService.DeletePointsBatch(ctx, pointIDs, deviceID); err != nil {
			zap.L().Warn("Failed to delete points from database", zap.Int("count", len(pointIDs)), zap.Error(err))
		} else {
			zap.L().Info("Points deleted from database", zap.Int("count", len(pointIDs)))
		}
	}

	// Restart device to apply changes
	return cm.restartDeviceLocked(ch, idx)
}

// restartDeviceLocked 重启设备（需在持有锁的情况下调用）
func (cm *ChannelManager) restartDeviceLocked(ch *model.Channel, deviceIdx int) error {
	dev := &ch.Devices[deviceIdx]

	// Stop old device loop
	select {
	case dev.StopChan <- struct{}{}:
	default:
	}

	// Re-initialize runtime
	dev.StopChan = make(chan struct{})

	// Start new loop if enabled
	if d, ok := cm.drivers[ch.ID]; ok && ch.Enable && dev.Enable {
		// Use a copy for the goroutine to avoid race conditions if ch.Devices changes later
		// But here we want the *current* state of the device we just modified.
		// Since we are inside the lock, we can safely copy it.
		// However, cm.deviceLoop takes *model.Device.
		// We should pass the pointer to the element in the slice?
		// No, if the slice reallocates, the pointer becomes invalid.
		// Wait, cm.deviceLoop takes *model.Device.
		// In StartChannel: dev := device (copy), &dev passed.
		// In AddDevice: newDev := &ch.Devices[len...], passed. (This is risky if slice reallocates?)
		// Actually, ch.Devices is a slice. &ch.Devices[i] is a pointer to the backing array element.
		// If we append to ch.Devices later, the backing array might move, and the pointer becomes stale/invalid?
		// Yes. Passing &ch.Devices[i] to a long-running goroutine is DANGEROUS if the slice is modified (append/delete).
		//
		// Let's check StartChannel again.
		// for _, device := range ch.Devices { ... dev := device ... go cm.deviceLoop(&dev ...) }
		// It creates a LOCAL COPY `dev` and passes a pointer to THAT local copy.
		// This is safe because `dev` escapes to the heap.
		//
		// But AddDevice does: newDev := &ch.Devices[len-1]; go ...
		// This looks potentially UNSAFE if AddDevice is called again and triggers reallocation.
		// However, AddDevice holds the lock. But the goroutine runs outside? No, the goroutine runs concurrently.
		// If `deviceLoop` keeps using that pointer...
		// `deviceLoop` uses `dev` to read config.
		// If `dev` points to the slice element, and the slice moves... crash or garbage.
		//
		// FIX: We should always create a COPY of the device for the runner.
		//
		devCopy := *dev
		// Ensure Points slice is also copied?
		// The Points slice inside Device is a slice header. Copying Device copies the header.
		// The backing array of Points is shared. This is fine as long as we don't modify the backing array concurrently.
		// We only modify Points in AddPoint/RemovePoint which hold the lock.
		// The runner reads Points.
		// If we modify Points (append) in AddPoint, we might allocate a new backing array for the configuration.
		// The runner has the OLD slice header (pointing to old array).
		// This is actually fine! The runner will keep using the old points until we restart it.
		//
		// So, creating a copy of Device struct is the correct way.

		// 检查设备采集间隔是否为正数
		if devCopy.Interval <= 0 {
			zap.L().Warn("Device interval must be positive, skipping restart", zap.String("device", devCopy.Name), zap.Duration("interval", time.Duration(devCopy.Interval)))
			return nil
		}

		// 获取设备节点
		node := cm.stateManager.GetNode(devCopy.ID)
		if node != nil {
			collectorNode := convertToSchedulerNode(node)
			go cm.deviceCollector.DeviceLoop(&devCopy, d, ch, collectorNode, &scheduler.DeviceLoopConfig{
				Ctx:      cm.ctx,
				StopChan: devCopy.StopChan,
				ShouldCollectFn: func(n *scheduler.DeviceNodeTemplate) bool {
					return cm.stateManager.ShouldCollect(convertToManagerNode(n))
				},
				FinalizeCollectFn: func(n *scheduler.DeviceNodeTemplate, ctx *scheduler.CollectContext) {
					cm.stateManager.FinalizeCollect(convertToManagerNode(n), convertToManagerCollectContext(ctx))
				},
				PipelinePushFn: cm.pipeline.Push,
				DriverMutexGetter: func(channelID string) interface{} {
					cm.mu.RLock()
					defer cm.mu.RUnlock()
					return cm.driverMus[channelID]
				},
			})
			zap.L().Info("Device restarted with updated points", zap.String("device", dev.Name))
		} else {
			zap.L().Warn("Device node not found in state manager", zap.String("device", dev.Name))
		}
	}

	return cm.saveChannels()
}

// UpdateDevice 更新通道下的设备
func (cm *ChannelManager) UpdateDevice(channelID string, dev *model.Device) error {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	ch, ok := cm.channels[channelID]
	if !ok {
		return fmt.Errorf("channel not found")
	}

	// 查找设备索引
	idx := -1
	for i, d := range ch.Devices {
		if d.ID == dev.ID {
			idx = i
			break
		}
	}
	if idx == -1 {
		return fmt.Errorf("device not found")
	}

	// 停止旧设备
	oldDev := &ch.Devices[idx]
	select {
	case oldDev.StopChan <- struct{}{}:
	default:
	}

	// 格式化配置
	sanitizeDeviceConfig(dev.Config)

	// 初始化新设备运行时
	dev.StopChan = make(chan struct{})

	// 替换
	ch.Devices[idx] = *dev

	// 如果启用，重新启动
	if d, ok := cm.drivers[channelID]; ok && ch.Enable && dev.Enable {
		newDev := &ch.Devices[idx]
		if newDev.Interval > 0 {
			// 获取设备节点
			node := cm.stateManager.GetNode(newDev.ID)
			if node != nil {
				collectorNode := convertToSchedulerNode(node)
				go cm.deviceCollector.DeviceLoop(newDev, d, ch, collectorNode, &scheduler.DeviceLoopConfig{
					Ctx:      cm.ctx,
					StopChan: newDev.StopChan,
					ShouldCollectFn: func(n *scheduler.DeviceNodeTemplate) bool {
						return cm.stateManager.ShouldCollect(convertToManagerNode(n))
					},
					FinalizeCollectFn: func(n *scheduler.DeviceNodeTemplate, ctx *scheduler.CollectContext) {
						cm.stateManager.FinalizeCollect(convertToManagerNode(n), convertToManagerCollectContext(ctx))
					},
					PipelinePushFn: cm.pipeline.Push,
					DriverMutexGetter: func(channelID string) interface{} {
						cm.mu.RLock()
						defer cm.mu.RUnlock()
						return cm.driverMus[channelID]
					},
				})
				zap.L().Info("Device restarted", zap.String("device", dev.Name))
			} else {
				zap.L().Warn("Device node not found in state manager", zap.String("device", dev.Name))
			}
		} else {
			zap.L().Warn("Device interval must be positive, skipping restart", zap.String("device", dev.Name), zap.Duration("interval", time.Duration(newDev.Interval)))
		}
	}

	return cm.saveChannels()
}

// RemoveDevice 删除设备
func (cm *ChannelManager) RemoveDevice(channelID, deviceID string) error {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	ch, ok := cm.channels[channelID]
	if !ok {
		return fmt.Errorf("channel not found")
	}

	idx := -1
	for i, d := range ch.Devices {
		if d.ID == deviceID {
			idx = i
			break
		}
	}
	if idx == -1 {
		return fmt.Errorf("device not found")
	}

	// 停止设备
	oldDev := &ch.Devices[idx]
	select {
	case oldDev.StopChan <- struct{}{}:
	default:
	}

	// 从切片移除
	ch.Devices = append(ch.Devices[:idx], ch.Devices[idx+1:]...)

	return cm.saveChannels()
}

// RemoveDevices 批量删除设备
func (cm *ChannelManager) RemoveDevices(channelID string, deviceIDs []string) error {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	ch, ok := cm.channels[channelID]
	if !ok {
		return fmt.Errorf("channel not found")
	}

	toRemove := make(map[string]bool)
	for _, id := range deviceIDs {
		toRemove[id] = true
	}

	newDevices := make([]model.Device, 0)
	for _, d := range ch.Devices {
		if toRemove[d.ID] {
			// 停止
			select {
			case d.StopChan <- struct{}{}:
			default:
			}
		} else {
			newDevices = append(newDevices, d)
		}
	}
	ch.Devices = newDevices

	return cm.saveChannels()
}

// saveChannels 辅助方法：保存所有通道配置
// Deprecated: 已移除 YAML 支持，所有持久化通过 channelService 在各自方法中完成
func (cm *ChannelManager) saveChannels() error {
	// SQLite 持久化已在各方法内部完成（AddPoint, UpdatePoint, DeletePoint 等）
	// 此方法保留仅为兼容性，不再执行任何操作
	return nil
}

// getDeviceID Helper to extract device_id from config
func getDeviceID(config map[string]any) (int, bool) {
	if v, ok := config["device_id"]; ok {
		if val, ok := v.(int); ok {
			return val, true
		} else if val, ok := v.(float64); ok {
			return int(val), true
		}
	}
	return 0, false
}

// sanitizeDeviceConfig 修正配置中的数值类型（如去除科学计数法）
func sanitizeDeviceConfig(config map[string]any) {
	if config == nil {
		return
	}
	// 处理 device_id (防止 float64 科学计数法保存)
	if val, ok := config["device_id"]; ok {
		switch v := val.(type) {
		case float64:
			config["device_id"] = int(v)
		case float32:
			config["device_id"] = int(v)
		}
	}
	// 处理 network_number
	if val, ok := config["network_number"]; ok {
		switch v := val.(type) {
		case float64:
			config["network_number"] = int(v)
		case float32:
			config["network_number"] = int(v)
		}
	}
}

func (cm *ChannelManager) autoGenerateModbusPointsFromConfig(dev *model.Device) {
	rng := fmt.Sprintf("%v", dev.Config["auto_points_range"])
	parts := strings.Split(rng, "-")
	if len(parts) != 2 {
		return
	}
	start, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	end, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil {
		return
	}
	if end < start {
		start, end = end, start
	}
	dt := "int16"
	if v, ok := dev.Config["auto_points_datatype"]; ok {
		dt = fmt.Sprintf("%v", v)
	}
	rw := "RW"
	if v, ok := dev.Config["auto_points_readwrite"]; ok {
		rw = fmt.Sprintf("%v", v)
	}

	// 保留现有点位的配置
	existingPoints := make(map[string]model.Point)
	for _, p := range dev.Points {
		existingPoints[p.ID] = p
	}

	points := make([]model.Point, 0, end-start+1)
	for addr := start; addr <= end; addr++ {
		pointID := fmt.Sprintf("hr_%d", addr)

		// 检查是否已有点位配置
		if existingPoint, exists := existingPoints[pointID]; exists {
			// 保留现有配置
			points = append(points, existingPoint)
		} else {
			// 创建新点位，设置合理的默认值
			points = append(points, model.Point{
				Name:         fmt.Sprintf("HR %d", addr),
				ID:           pointID,
				Address:      strconv.Itoa(addr),
				DataType:     dt,
				ReadWrite:    rw,
				Scale:        1,
				Offset:       0,
				Unit:         "",
				RegisterType: model.RegHolding, // 默认 Holding Registers
				FunctionCode: 3,                // 默认功能码 3
			})
		}
	}
	dev.Points = points
}

// convertToSchedulerNode 将 managers.DeviceNodeTemplate 转换为 scheduler.DeviceNodeTemplate
func convertToSchedulerNode(node *DeviceNodeTemplate) *scheduler.DeviceNodeTemplate {
	if node == nil {
		return nil
	}
	return &scheduler.DeviceNodeTemplate{
		DeviceID: node.DeviceID,
		Name:     node.Name,
		Runtime: &scheduler.NodeRuntimeState{
			FailCount:     node.Runtime.FailCount,
			SuccessCount:  node.Runtime.SuccessCount,
			LastSuccess:   node.Runtime.LastSuccess,
			LastFailTime:  node.Runtime.LastFailTime,
			NextRetryTime: node.Runtime.NextRetryTime,
			State:         scheduler.NodeState(node.Runtime.State),
		},
	}
}

// convertToManagerNode 将 scheduler.DeviceNodeTemplate 转换为 managers.DeviceNodeTemplate
func convertToManagerNode(node *scheduler.DeviceNodeTemplate) *DeviceNodeTemplate {
	if node == nil {
		return nil
	}
	return &DeviceNodeTemplate{
		DeviceID: node.DeviceID,
		Name:     node.Name,
		Runtime: &NodeRuntimeState{
			FailCount:     node.Runtime.FailCount,
			SuccessCount:  node.Runtime.SuccessCount,
			LastSuccess:   node.Runtime.LastSuccess,
			LastFailTime:  node.Runtime.LastFailTime,
			NextRetryTime: node.Runtime.NextRetryTime,
			State:         NodeState(node.Runtime.State),
		},
	}
}

// convertToManagerCollectContext 将 scheduler.CollectContext 转换为 managers.CollectContext
func convertToManagerCollectContext(ctx *scheduler.CollectContext) *CollectContext {
	if ctx == nil {
		return nil
	}
	return &CollectContext{
		TotalCmd:   ctx.TotalCmd,
		SuccessCmd: ctx.SuccessCmd,
		FailCmd:    ctx.FailCmd,
		PanicOccur: ctx.PanicOccur,
	}
}

// channelRetryLoop 定期重试失败的通道连接
//
// 功能说明:
//   - 后台协程，定期检查所有未连接的通道
//   - 对到达重试时间的通道自动发起重连尝试
//   - 在系统关闭时优雅退出
//
// 工作流程:
//  1. 每 ChannelRetryCheckInterval (5秒) 检查一次所有通道，如果失败，重试时间翻倍（5s → 10s → 20s → 40s → ... → 5min）
//  2. 筛选出未连接且到达重试时间的通道
//  3. 验证通道是否启用
//  4. 在独立 goroutine 中并发执行重连操作
//  5. 根据重连结果更新通道状态
//
// 并发特性:
//   - 多个通道的重连操作并发执行，互不阻塞
//   - 使用 context 控制生命周期，支持优雅关闭
//   - 重连操作在独立 goroutine 中执行，避免阻塞检查循环
//
// 调用时机:
//   - NewChannelManager() 创建管理器时自动启动
//   - 作为后台服务持续运行直到系统关闭
//
// 注意事项:
//   - 该协程由 context 控制生命周期
//   - 系统关闭时会自动停止（通过 cm.ctx.Done()）
//   - 不会重试已禁用的通道
func (cm *ChannelManager) channelRetryLoop() {
	ticker := time.NewTicker(ChannelRetryCheckInterval) // 每固定间隔检查一次
	defer ticker.Stop()

	for {
		select {
		case <-cm.ctx.Done():
			zap.L().Info("Channel retry loop stopped")
			return
		case <-ticker.C:
			cm.checkAndRetryFailedChannels()
		}
	}
}

// checkAndRetryFailedChannels 检查并重试失败的通道
//
// 功能说明:
//   - 遍历所有未连接的通道
//   - 筛选出到达重试时间的通道
//   - 并发执行重连操作
//
// 工作流程:
//  1. 获取当前时间，用于判断是否到达重试时间
//  2. 遍历 channelRuntime map，筛选符合条件的通道：
//     - 未连接状态 (Connected == false)
//     - 已到达重试时间 (now >= NextRetryTime)
//     - 通道已启用 (Enable == true)
//     - 通道和驱动存在
//  3. 对每个符合条件的通道，在独立 goroutine 中执行重连
//  4. 根据重连结果调用 onChannelConnectSuccess 或 onChannelConnectFail
//  5. 重连成功后，自动重启该通道下的所有设备采集
//
// 并发安全:
//   - 使用读锁保护 channelRuntime、channels、drivers 的访问
//   - 重连操作在独立 goroutine 中执行，避免阻塞
//   - 状态更新通过 onChannelConnectSuccess/Fail 方法保证原子性
//
// 调用时机:
//   - 由 channelRetryLoop() 定期调用（每 ChannelRetryCheckInterval）
//
// 注意事项:
//   - 不重试已连接的通道
//   - 不重试未到达重试时间的通道
//   - 不重试已禁用的通道
//   - 清理不存在的通道运行时状态
func (cm *ChannelManager) checkAndRetryFailedChannels() {
	cm.mu.RLock()
	defer cm.mu.RUnlock()

	now := time.Now()

	for channelID, rt := range cm.channelRuntime {
		// 跳过已连接的通道
		if rt.Connected {
			continue
		}

		// 检查是否到达重试时间
		if now.Before(rt.NextRetryTime) {
			continue
		}

		// 获取通道和驱动
		ch, chOk := cm.channels[channelID]
		d, dOk := cm.drivers[channelID]

		if !chOk || !dOk {
			// 通道或驱动不存在，清理运行时状态
			delete(cm.channelRuntime, channelID)
			continue
		}

		// 检查通道是否启用
		if !ch.Enable {
			continue
		}

		zap.L().Info("Attempting to reconnect channel",
			zap.String("channel_id", channelID),
			zap.String("channel_name", ch.Name),
			zap.Int("fail_count", rt.FailCount))

		// 在单独的 goroutine 中尝试重连，避免阻塞检查循环
		go func(chID string, chName string, driver drv.Driver) {
			err := driver.Connect(cm.ctx)
			if err != nil {
				cm.onChannelConnectFail(chID, err)
				zap.L().Warn("Channel reconnection failed",
					zap.String("channel_id", chID),
					zap.String("channel_name", chName),
					zap.Error(err))
			} else {
				cm.onChannelConnectSuccess(chID)
				zap.L().Info("Channel reconnected successfully",
					zap.String("channel_id", chID),
					zap.String("channel_name", chName))

				// 重连成功后，重新启动设备采集
				cm.restartDevicesAfterReconnect(chID)
			}
		}(channelID, ch.Name, d)
	}
}

// restartDevicesAfterReconnect 在通道重连后重启设备采集
//
// 功能说明:
//   - 通道重连成功后，自动恢复该通道下所有设备的采集任务
//   - 为每个启用的设备重新启动 DeviceLoop
//
// 工作流程:
//  1. 获取通道和驱动实例
//  2. 遍历通道下的所有设备
//  3. 对每个符合条件的设备执行：
//     - 检查设备是否启用 (Enable == true)
//     - 检查设备是否配置了点位 (len(Points) > 0)
//     - 检查设备采集间隔是否为正数 (Interval > 0)
//     - 初始化 StopChan
//     - 确保设备节点已注册到状态管理器
//     - 启动 DeviceLoop 协程
//  4. 记录设备重启日志
//
// 参数:
//   - channelID: 通道ID
//
// 调用时机:
//   - checkAndRetryFailedChannels() 中重连成功后调用
//
// 并发安全:
//   - 使用读锁保护 channels 和 drivers 的访问
//   - 每个设备的 DeviceLoop 在独立 goroutine 中运行
//   - 设备副本传递给 goroutine，避免竞态条件
//
// 注意事项:
//   - 跳过未启用的设备
//   - 跳过没有配置点位的设备
//   - 跳过采集间隔非正数的设备
//   - 确保设备节点存在，不存在则自动注册
func (cm *ChannelManager) restartDevicesAfterReconnect(channelID string) {
	cm.mu.RLock()
	ch, chOk := cm.channels[channelID]
	d, dOk := cm.drivers[channelID]
	cm.mu.RUnlock()

	if !chOk || !dOk {
		return
	}

	// 为该通道下的每个设备启动采集循环
	for i := range ch.Devices {
		dev := &ch.Devices[i]
		if !dev.Enable {
			continue
		}

		if len(dev.Points) == 0 {
			zap.L().Warn("Device has no points configured, skipping", zap.String("device", dev.Name))
			continue
		}

		// 初始化 StopChan
		dev.StopChan = make(chan struct{})

		// 复制设备以避免循环变量问题
		devCopy := *dev

		// 检查设备采集间隔是否为正数
		if devCopy.Interval <= 0 {
			continue
		}

		// 确保设备节点已注册
		node := cm.stateManager.GetNode(devCopy.ID)
		if node == nil {
			node = cm.stateManager.RegisterNode(devCopy.ID, devCopy.Name)
		}

		// 转换节点类型
		collectorNode := convertToSchedulerNode(node)

		// 启动设备采集循环
		go cm.deviceCollector.DeviceLoop(&devCopy, d, ch, collectorNode, &scheduler.DeviceLoopConfig{
			Ctx:      cm.ctx,
			StopChan: devCopy.StopChan,
			ShouldCollectFn: func(n *scheduler.DeviceNodeTemplate) bool {
				return cm.stateManager.ShouldCollect(convertToManagerNode(n))
			},
			FinalizeCollectFn: func(n *scheduler.DeviceNodeTemplate, ctx *scheduler.CollectContext) {
				cm.stateManager.FinalizeCollect(convertToManagerNode(n), convertToManagerCollectContext(ctx))
			},
			PipelinePushFn: cm.pipeline.Push,
			DriverMutexGetter: func(chID string) interface{} {
				cm.mu.RLock()
				defer cm.mu.RUnlock()
				return cm.driverMus[chID]
			},
		})

		zap.L().Info("Device restarted after channel reconnection",
			zap.String("device", dev.Name),
			zap.String("channel", ch.Name))
	}
}
