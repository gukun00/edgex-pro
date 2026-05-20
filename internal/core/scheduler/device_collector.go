package scheduler

import (
	"context"
	drv "edge-gateway/internal/driver"
	"edge-gateway/internal/model"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.uber.org/zap"
)

// DeviceCollector 负责设备的采集调度与执行
type DeviceCollector struct {
	deviceAdapterManager *DeviceAdapterManager
	collectionScheduler  *CollectionScheduler
}

// NewDeviceCollector 创建设备采集器
func NewDeviceCollector(deviceAdapterManager *DeviceAdapterManager, collectionScheduler *CollectionScheduler) *DeviceCollector {
	return &DeviceCollector{
		deviceAdapterManager: deviceAdapterManager,
		collectionScheduler:  collectionScheduler,
	}
}

// CollectContext 用于记录单次采集过程中的统计信息
type CollectContext struct {
	TotalCmd   int  // 总命令数
	SuccessCmd int  // 成功命令数
	FailCmd    int  // 失败命令数
	PanicOccur bool // 是否发生panic
}

// NodeState 定义设备节点的运行状态
type NodeState int

const (
	NodeStateOnline     NodeState = iota // 0 在线状态
	NodeStateUnstable                    // 1 不稳定状态
	NodeStateOffline                     // 2 离线状态
	NodeStateQuarantine                  // 3 隔离状态
)

// NodeRuntimeState 存储设备节点的运行时状态信息
type NodeRuntimeState struct {
	FailCount     int       // 连续失败次数
	SuccessCount  int       // 连续成功次数
	LastSuccess   time.Time // 最后一次成功时间
	LastFailTime  time.Time // 最后一次失败时间
	NextRetryTime time.Time // 下一次重试时间
	State         NodeState // 当前节点状态
}

// DeviceNodeTemplate 代表一个设备节点
type DeviceNodeTemplate struct {
	DeviceID string            // 设备ID
	Name     string            // 设备名称
	Runtime  *NodeRuntimeState // 运行时状态
}

// ShouldCollect 判断是否允许对指定节点进行本轮采集
type ShouldCollectFunc func(node *DeviceNodeTemplate) bool

// FinalizeCollect 完成采集后更新状态
type FinalizeCollectFunc func(node *DeviceNodeTemplate, ctx *CollectContext)

// DataPipelinePush 数据管道推送函数
type DataPipelinePush func(val model.Value)

// DriverMutexGetter 获取驱动互斥锁的函数
type DriverMutexGetter func(channelID string) interface{}

// ValidateDeviceIntervalResult 验证设备间隔的结果
type ValidateDeviceIntervalResult struct {
	Interval time.Duration
	Valid    bool
}

// ValidateDeviceInterval 验证设备采集间隔
func (dc *DeviceCollector) ValidateDeviceInterval(dev *model.Device) ValidateDeviceIntervalResult {
	// 检查设备是否为 nil
	if dev == nil {
		zap.L().Error("Device is nil in validateDeviceInterval")
		return ValidateDeviceIntervalResult{Interval: 0, Valid: false}
	}

	// 检查设备名称是否为空
	if dev.Name == "" {
		zap.L().Error("Device name is empty in validateDeviceInterval")
		return ValidateDeviceIntervalResult{Interval: 0, Valid: false}
	}

	// 检查设备采集间隔是否为正数
	if dev.Interval <= 0 {
		zap.L().Warn("Device interval must be positive", zap.String("device", dev.Name), zap.Duration("interval", time.Duration(dev.Interval)))
		return ValidateDeviceIntervalResult{Interval: 0, Valid: false}
	}

	// 转换为时间间隔
	interval := time.Duration(dev.Interval)

	// 确保 interval 至少为 1 纳秒
	if interval < time.Nanosecond {
		interval = time.Nanosecond
		zap.L().Warn("Device interval is too small, setting to 1ns", zap.String("device", dev.Name), zap.Duration("interval", interval))
	}

	return ValidateDeviceIntervalResult{Interval: interval, Valid: true}
}

// DeviceLoopConfig 设备循环配置
type DeviceLoopConfig struct {
	Ctx               context.Context
	StopChan          chan struct{}
	ShouldCollectFn   ShouldCollectFunc
	FinalizeCollectFn FinalizeCollectFunc
	PipelinePushFn    DataPipelinePush
	DriverMutexGetter DriverMutexGetter
}

// DeviceLoop 设备采集循环
func (dc *DeviceCollector) DeviceLoop(dev *model.Device, d drv.Driver, ch *model.Channel, node *DeviceNodeTemplate, config *DeviceLoopConfig) {
	// 验证设备间隔
	result := dc.ValidateDeviceInterval(dev)
	if !result.Valid {
		return
	}

	ticker := time.NewTicker(result.Interval)
	defer ticker.Stop()

	// 计算偏移量，避免多个设备同时采集
	var offset time.Duration
	for i := range ch.Devices {
		if ch.Devices[i].ID == dev.ID {
			offset = time.Duration(i) * 12 * time.Millisecond
			break
		}
	}

	for {
		// 在最外层添加 panic 恢复，确保单个设备的 panic 不会影响其他设备
		// 注意：这里 recover 是为了隔离故障，不是掩盖 bug
		// 真正的 bug 应该通过日志发现并修复
		shouldBreak := false
		func() {
			defer func() {
				if r := recover(); r != nil {
					// 记录详细的 panic 堆栈信息，便于定位和修复 bug
					zap.L().Error("Device collection panicked - this indicates a bug that should be fixed",
						zap.String("device", dev.Name),
						zap.String("channel", ch.ID),
						zap.Any("panic", r),
						zap.Stack("stack_trace"), // 添加堆栈跟踪
					)
					// 标记为失败，触发设备状态管理
					if config.FinalizeCollectFn != nil {
						collectCtx := &CollectContext{
							TotalCmd:   len(dev.Points),
							SuccessCmd: 0,
							FailCmd:    len(dev.Points),
							PanicOccur: true,
						}
						config.FinalizeCollectFn(node, collectCtx)
					}
					// 注意：这里不退出循环，因为：
					// 1. 单个设备故障不应影响同一通道下的其他设备
					// 2. 用户可以看到设备离线，但网关整体仍在运行
					// 3. 如果是临时性问题（如网络抖动），下一个周期可能恢复
					// 4. 真正的 bug 会通过日志被发现和修复
				}
			}()

			select {
			case <-config.Ctx.Done():
				zap.L().Info("Device loop stopped: context cancelled", zap.String("device", dev.Name))
				shouldBreak = true
				return
			case <-dev.StopChan:
				zap.L().Info("Device loop stopped: stop signal received", zap.String("device", dev.Name))
				shouldBreak = true
				return
			case <-ticker.C:
				time.Sleep(offset)
				if !config.ShouldCollectFn(node) {
					// 设备处于降级状态，记录下次重试时间
					nextRetryAt := node.Runtime.NextRetryTime.Format("2006-01-02 15:04:05")
					retryIn := time.Until(node.Runtime.NextRetryTime)
					zap.L().Debug("Device collection skipped (in degraded state, waiting for retry)",
						zap.String("device", dev.Name),
						zap.String("device_id", dev.ID),
						zap.Any("state", node.Runtime.State),
						zap.Int("fail_count", node.Runtime.FailCount),
						zap.String("next_retry_at", nextRetryAt),
						zap.Duration("retry_in", retryIn),
					)
					// 正常跳过，继续下一个周期
					return
				}

				// 执行采集，即使失败也不会退出循环
				dc.CollectDevice(dev, d, ch, node, config)
			}
		}()

		// 只有在明确需要退出时才 break（收到停止信号）
		if shouldBreak {
			break
		}
	}
}

// CollectDevice 从设备采集数据
func (dc *DeviceCollector) CollectDevice(dev *model.Device, d drv.Driver, ch *model.Channel, node *DeviceNodeTemplate, config *DeviceLoopConfig) {
	start := time.Now()
	defer func() {
		duration := time.Since(start)
		zap.L().Debug("Device collection cycle finished",
			zap.String("device", dev.Name),
			zap.Int("point_count", len(dev.Points)),
			zap.String("duration", fmt.Sprintf("%.3fs", duration.Seconds())),
			zap.Any("state", node.Runtime.State),
		)
		// Panic 恢复，防止单个采集周期崩溃导致整个循环退出
		if r := recover(); r != nil {
			zap.L().Error("Device collection panicked",
				zap.String("device", dev.Name),
				zap.Any("panic", r),
			)
			// 标记为失败，但不退出循环
			if config.FinalizeCollectFn != nil {
				collectCtx := &CollectContext{
					TotalCmd:   len(dev.Points),
					SuccessCmd: 0,
					FailCmd:    len(dev.Points),
					PanicOccur: true,
				}
				config.FinalizeCollectFn(node, collectCtx)
			}
		}
	}()

	zap.L().Info("PollStart", zap.String("device", dev.Name), zap.Time("ts", time.Now()))

	// 获取设备适配器
	adapter := dc.deviceAdapterManager.GetAdapter(dev.ID)

	// 优化采集参数
	params, err := adapter.OptimizeCollectionParams(dev.ID)
	if err != nil {
		zap.L().Warn("Failed to optimize collection parameters", zap.String("device", dev.Name), zap.Error(err))
	}

	// 根据优化参数设置超时
	timeout := 5 * time.Second
	if rtt, ok := params["rtt"].(int64); ok {
		timeout = time.Duration(rtt*3) * time.Microsecond
		if timeout < 1*time.Second {
			timeout = 1 * time.Second
		} else if timeout > 10*time.Second {
			timeout = 10 * time.Second
		}
	} else if node.Runtime.State != NodeStateOnline {
		// 离线设备需要更长的超时时间，以便重连机制能够完成多次重试
		// Connect() 使用指数退避重试（1s, 2s, 4s...），200ms 太短会导致重连被取消
		timeout = 10 * time.Second
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	// 获取驱动互斥锁
	mu := config.DriverMutexGetter(ch.ID)
	if mu != nil {
		if locker, ok := mu.(interface{ Lock() }); ok {
			locker.Lock()
			defer func() {
				if unlocker, ok := mu.(interface{ Unlock() }); ok {
					unlocker.Unlock()
				}
			}()
		}
	}

	// 设置从机 ID
	if slaveID, ok := dev.Config["slave_id"]; ok {
		if slaveIDUint, ok := slaveID.(float64); ok {
			d.SetSlaveID(uint8(slaveIDUint))
		} else if slaveIDInt, ok := slaveID.(int); ok {
			d.SetSlaveID(uint8(slaveIDInt))
		}
	}

	// 设置设备配置 (BACnet 等需要 IP/Port)
	configMap := make(map[string]any)
	for k, v := range dev.Config {
		configMap[k] = v
	}
	configMap["_internal_device_id"] = dev.ID

	if err := d.SetDeviceConfig(configMap); err != nil {
		zap.L().Error("Failed to set device config", zap.String("device", dev.Name), zap.Error(err))
	}

	// Ensure DeviceID is set on points for the driver
	for i := range dev.Points {
		dev.Points[i].DeviceID = dev.ID
	}

	// 优化批量读取
	batches := dc.collectionScheduler.OptimizeBatchRead(dev.ID, dev.Points)
	var allResults []model.Value

	// 批量读取数据
	for _, batch := range batches {
		batchStart := time.Now()
		batchResults, err := d.ReadPoints(ctx, batch)
		batchDuration := time.Since(batchStart)

		// 更新RTT（即使失败也要记录耗时）
		adapter.UpdateRTT(dev.ID, batchDuration.Microseconds())

		if err != nil {
			zap.L().Warn("Error reading batch from device (will retry in next cycle)",
				zap.String("device", dev.Name),
				zap.String("channel", ch.Name),
				zap.Int("batch_size", len(batch)),
				zap.Duration("duration", batchDuration),
				zap.Error(err))
			// 继续尝试下一个批次，不要因为一个批次失败就放弃
			continue
		}

		// 将map转换为slice
		for _, result := range batchResults {
			allResults = append(allResults, result)
		}
	}

	// 统计采集结果
	successCount := 0
	failCount := 0
	now := time.Now()

	// 调试日志：输出本次采集的所有点位ID
	zap.L().Info("[DEBUG] Device collection - all point IDs",
		zap.String("device", dev.Name),
		zap.Int("total_points", len(dev.Points)),
		zap.Any("point_ids", func() []string {
			ids := make([]string, len(dev.Points))
			for i, p := range dev.Points {
				ids[i] = p.ID
			}
			return ids
		}()))

	// 构建点位配置映射，用于快速获取点位信息
	pointMap := make(map[string]model.Point)
	for _, p := range dev.Points {
		pointMap[p.ID] = p
	}

	for _, result := range allResults {
		// 获取点位配置
		point := pointMap[result.PointID]

		// 构建 tag_info JSON（测点额外信息）
		tagInfoMap := map[string]interface{}{
			"data_type":     point.DataType,
			"read_write":    point.ReadWrite,
			"scale":         point.Scale,
			"offset":        point.Offset,
			"register_type": point.RegisterType.String(),
		}
		tagInfo := "{}"
		if infoBytes, err := json.Marshal(tagInfoMap); err == nil {
			tagInfo = string(infoBytes)
		}

		// 发送到管道
		val := model.Value{
			ChannelID: ch.ID,
			DeviceID:  dev.ID,
			PointID:   result.PointID,
			Value:     result.Value,
			Quality:   result.Quality,
			TS:        now,
			// TDengine专用字段
			TagName: point.Name, // 测点名称
			TagDesc: point.Name, // 测点描述（暂时使用Name，后续可扩展）
			TagUnit: point.Unit, // 测点单位
			TagInfo: tagInfo,    // 测点额外信息（JSON格式）
		}
		// 推入数据管道，驱动存储与 WebSocket 广播
		if result.PointID == "hr101" || result.PointID == "hr_101" {
			zap.L().Info("[DEBUG] About to push hr101 to pipeline",
				zap.String("device_id", dev.ID),
				zap.String("channel_id", ch.ID),
				zap.Any("value", result.Value),
				zap.String("quality", result.Quality))
		}
		config.PipelinePushFn(val)
		if result.PointID == "hr101" || result.PointID == "hr_101" {
			zap.L().Info("[DEBUG] Successfully pushed hr101 to pipeline")
		}

		// 统计成功/失败
		if result.Quality == "Good" {
			successCount++
		} else {
			failCount++
		}
	}

	// 使用 FinalizeCollect 进行状态裁决
	// 如果有点位但没有结果，视为失败
	if len(dev.Points) > 0 && len(allResults) == 0 {
		failCount = len(dev.Points) // 假设所有点位都失败
	}

	// Update Device Metrics
	if mc := model.GetGlobalMetricsCollector(); mc != nil {
		mc.UpdateDeviceMetrics(dev.ID, func(m *model.DeviceMetrics) {
			total := successCount + failCount
			if total > 0 {
				m.PointSuccessRate = float64(successCount) / float64(total)
			} else {
				m.PointSuccessRate = 0
			}
			m.AbnormalPoints = failCount
			if failCount == len(dev.Points) && len(dev.Points) > 0 {
				m.ConsecutiveFailures++
			} else {
				m.ConsecutiveFailures = 0
			}
			m.LastCollectTime = now
			m.State = int(node.Runtime.State)
		})
	}

	// 更新设备画像
	profile, err := adapter.GetDeviceProfile(dev.ID)
	if err == nil {
		total := successCount + failCount
		if total > 0 {
			profile.CollectionSuccessRate = float64(successCount) / float64(total)
		}
		profile.AbnormalPointCount = failCount
		if failCount == len(dev.Points) && len(dev.Points) > 0 {
			profile.ConsecutiveFailures++
		} else {
			profile.ConsecutiveFailures = 0
		}
		profile.LastUpdated = now
		adapter.UpdateDeviceProfile(profile)
	}

	collectCtx := &CollectContext{
		TotalCmd:   successCount + failCount,
		SuccessCmd: successCount,
		FailCmd:    failCount,
	}
	config.FinalizeCollectFn(node, collectCtx)
}

// ValidatePoint validates point configuration based on channel protocol
func (dc *DeviceCollector) ValidatePoint(ch *model.Channel, point *model.Point) error {
	switch ch.Protocol {
	case "modbus-tcp", "modbus-rtu", "modbus-rtu-over-tcp":
		return dc.validateModbusPoint(point)
	case "bacnet-ip":
		return dc.validateBACnetPoint(point)
	case "s7":
		return dc.validateS7Point(point)
	case "dlt645":
		return dc.validateDLT645Point(point)
	case "ethernet-ip":
		return dc.validateEtherNetIPPoint(point)
	case "mitsubishi-slmp":
		return dc.validateMitsubishiPoint(point)
	case "omron-fins":
		return dc.validateOmronFinsPoint(point)
	default:
		return nil
	}
}

func (dc *DeviceCollector) validateOmronFinsPoint(point *model.Point) error {
	if point.Address == "" {
		return fmt.Errorf("omron address cannot be empty")
	}
	// Basic regex for Omron FINS Address
	// Supports: D100, CIO1.2, W3.4, H4.15L, EM10.100
	re := regexp.MustCompile(`^(?i)(CIO|A|W|H|D|P|F|EM\d*)(\d+)(\.\d+)?([HL]|\.\d+[HL]?)?$`)
	if !re.MatchString(point.Address) {
		return fmt.Errorf("invalid omron address format: e.g. D100, W3.4, CIO1.2, EM10.100")
	}
	return nil
}

func (dc *DeviceCollector) validateMitsubishiPoint(point *model.Point) error {
	if point.Address == "" {
		return fmt.Errorf("mitsubishi address cannot be empty")
	}
	// Basic check for AREA ADDRESS
	re := regexp.MustCompile(`^([A-Z]+)([0-9]+)`)
	if !re.MatchString(strings.ToUpper(point.Address)) {
		return fmt.Errorf("invalid mitsubishi address format: e.g. D100, M0, X10")
	}
	return nil
}

func (dc *DeviceCollector) validateModbusPoint(point *model.Point) error {
	if _, err := strconv.Atoi(point.Address); err != nil {
		return fmt.Errorf("invalid modbus address '%s': must be an integer", point.Address)
	}
	switch point.DataType {
	case "int16", "uint16", "int32", "uint32", "float32", "float64", "bool":
		return nil
	default:
		return fmt.Errorf("invalid modbus datatype '%s'", point.DataType)
	}
}

func (dc *DeviceCollector) validateBACnetPoint(point *model.Point) error {
	parts := strings.Split(point.Address, ":")
	if len(parts) != 2 {
		return fmt.Errorf("invalid bacnet address '%s': format must be ObjectType:Instance", point.Address)
	}

	validTypes := map[string]bool{
		"AnalogInput": true, "AnalogOutput": true, "AnalogValue": true,
		"BinaryInput": true, "BinaryOutput": true, "BinaryValue": true,
		"MultiStateInput": true, "MultiStateOutput": true, "MultiStateValue": true,
	}
	if !validTypes[parts[0]] {
		return fmt.Errorf("invalid bacnet object type '%s'", parts[0])
	}

	if _, err := strconv.Atoi(parts[1]); err != nil {
		return fmt.Errorf("invalid bacnet instance '%s': must be an integer", parts[1])
	}
	return nil
}

func (dc *DeviceCollector) validateS7Point(point *model.Point) error {
	if point.Address == "" {
		return fmt.Errorf("s7 address cannot be empty")
	}
	return nil
}

func (dc *DeviceCollector) validateDLT645Point(point *model.Point) error {
	if point.Address == "" {
		return fmt.Errorf("dlt645 address cannot be empty")
	}
	// Basic format check: Address#DataID
	parts := strings.Split(point.Address, "#")
	if len(parts) != 2 {
		return fmt.Errorf("invalid dlt645 address format: must be Address#DataID")
	}
	return nil
}

func (dc *DeviceCollector) validateEtherNetIPPoint(point *model.Point) error {
	if point.Address == "" {
		return fmt.Errorf("ethernet/ip tag name cannot be empty")
	}
	return nil
}
