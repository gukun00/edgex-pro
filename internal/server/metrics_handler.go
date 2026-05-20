package server

import (
	"edge-gateway/internal/core/shadow"
	"edge-gateway/internal/model"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v2"
	"go.uber.org/zap"
)

// 使用 model 包中的全局 collector（在 init 中注入）

// getChannelMetrics 获取通道监控指标
func (s *Server) getChannelMetrics(c *fiber.Ctx) error {
	channelID := c.Params("channelId")
	if channelID == "" {
		return c.Status(400).JSON(fiber.Map{"error": "channel id is required"})
	}

	// 获取通道信息
	ch := s.cm.GetChannel(channelID)
	if ch == nil {
		return c.Status(404).JSON(fiber.Map{"error": "channel not found"})
	}

	// 获取指标数据
	metrics := model.GetGlobalMetricsCollector().GetChannelMetrics(channelID)

	// 补充连接时长和重连次数
	metrics.ConnectionSeconds = 0
	metrics.ReconnectCount = 0
	metrics.LocalAddr = ""
	metrics.RemoteAddr = ""

	// 从 driver 获取连接信息和详细指标
	driver := s.cm.GetDriver(channelID)
	if driver != nil {
		// 尝试获取连接指标（如果驱动支持）
		if driverWithMetrics, ok := driver.(interface{ GetConnectionMetrics() (int64, int64, string, string, time.Time) }); ok {
			connSec, reconCount, localAddr, remoteAddr, lastDisc := driverWithMetrics.GetConnectionMetrics()
			metrics.ConnectionSeconds = connSec
			metrics.ReconnectCount = reconCount
			metrics.LocalAddr = localAddr
			metrics.RemoteAddr = remoteAddr
			metrics.LastDisconnectTime = lastDisc
		}

		// 检查是否是 BACnet 驱动，获取详细指标
		if bacnetDriver, ok := driver.(interface{ GetMetrics() model.ChannelMetrics }); ok {
			bacnetMetrics := bacnetDriver.GetMetrics()
			// 覆盖基础指标
			metrics.QualityScore = bacnetMetrics.QualityScore
			metrics.Protocol = bacnetMetrics.Protocol
			metrics.SuccessRate = bacnetMetrics.SuccessRate
			metrics.TimeoutCount = bacnetMetrics.TimeoutCount
			metrics.CrcError = bacnetMetrics.CrcError
			metrics.CrcErrorRate = bacnetMetrics.CrcErrorRate
			metrics.RetryRate = bacnetMetrics.RetryRate
			metrics.ExceptionCode = bacnetMetrics.ExceptionCode
			metrics.AvgRtt = bacnetMetrics.AvgRtt
			metrics.MaxRtt = bacnetMetrics.MaxRtt
			metrics.MinRtt = bacnetMetrics.MinRtt
			metrics.TotalRequests = bacnetMetrics.TotalRequests
			metrics.SuccessCount = bacnetMetrics.SuccessCount
			metrics.FailureCount = bacnetMetrics.FailureCount
			metrics.PacketLoss = bacnetMetrics.PacketLoss
			metrics.Trend = bacnetMetrics.Trend
			metrics.RecentErrors = bacnetMetrics.RecentErrors
		}
	}

	// 更新时间戳
	metrics.Timestamp = time.Now()

	return c.JSON(metrics)
}

// getDeviceMetrics 获取设备监控指标
func (s *Server) getDeviceMetrics(c *fiber.Ctx) error {
	channelID := c.Params("channelId")
	deviceID := c.Params("deviceId")

	if channelID == "" || deviceID == "" {
		return c.Status(400).JSON(fiber.Map{"error": "channel id and device id are required"})
	}

	// 获取通道信息
	ch := s.cm.GetChannel(channelID)
	if ch == nil {
		return c.Status(404).JSON(fiber.Map{"error": "channel not found"})
	}

	// 查找设备
	var device *model.Device
	for i := range ch.Devices {
		if ch.Devices[i].ID == deviceID {
			device = &ch.Devices[i]
			break
		}
	}

	if device == nil {
		return c.Status(404).JSON(fiber.Map{"error": "device not found"})
	}

	// 获取设备指标
	metrics := model.GetGlobalMetricsCollector().GetDeviceMetrics(deviceID)

	// 补充设备基本信息
	metrics.State = 0
	if device.Enable {
		// TODO: 获取设备状态 - 状态管理器接口待完善
		// 暂时保持默认状态
	} else {
		metrics.State = 2 // 离线
	}

	// 更新时间戳
	metrics.Timestamp = time.Now()

	return c.JSON(metrics)
}

// RecordChannelRequest 记录通道请求指标 (供 driver 调用)
func RecordChannelRequest(channelID string, success bool, duration time.Duration, errorType string) {
	if mc := model.GetGlobalMetricsCollector(); mc != nil {
		mc.RecordRequest(channelID, success, duration, errorType)
	}
}

// RecordChannelError 记录通道错误 (供 driver 调用)
func RecordChannelError(channelID string, errType, code, message string) {
	if mc := model.GetGlobalMetricsCollector(); mc != nil {
		mc.RecordError(channelID, errType, code, message)
	}
}

// RecordChannelReconnect 记录通道重连 (供 driver 调用)
func RecordChannelReconnect(channelID string) {
	if mc := model.GetGlobalMetricsCollector(); mc != nil {
		mc.RecordReconnect(channelID)
	}
}

// RecordChannelConnectionStart 记录通道连接开始 (供 driver 调用)
func RecordChannelConnectionStart(channelID string) {
	if mc := model.GetGlobalMetricsCollector(); mc != nil {
		mc.RecordConnectionStart(channelID)
	}
}

// UpdateDeviceMetrics 更新设备指标 (供 driver 调用)
func UpdateDeviceMetrics(deviceID string, update func(*model.DeviceMetrics)) {
	if mc := model.GetGlobalMetricsCollector(); mc != nil {
		mc.UpdateDeviceMetrics(deviceID, update)
	}
}

// getPointDebug 返回点位调试信息（原始字节 + 解析后值）
func (s *Server) getPointDebug(c *fiber.Ctx) error {
	pointID := c.Params("pointId")
	if pointID == "" {
		return c.Status(400).JSON(fiber.Map{"error": "point id is required"})
	}

	// Get device ID from query parameter, or auto-find it
	deviceID := c.Query("deviceId")
	
	// If deviceId not provided, try to find it by scanning all shadow devices
	sc := shadow.GetGlobalShadowCore()
	if sc != nil && deviceID == "" {
		allDevices := sc.GetAllShadowDevices()
		for _, dev := range allDevices {
			if _, exists := dev.Points[pointID]; exists {
				deviceID = dev.PhysicalDeviceID
				break
			}
		}
	}
	
	if deviceID == "" {
		return c.Status(404).JSON(fiber.Map{"error": "point not found in any device"})
	}

	// Try to get from Shadow Core first
	if sc != nil {
		shadowDeviceID := fmt.Sprintf("shadow-%s", deviceID)
		shadowDev, err := sc.GetShadowDevice(shadowDeviceID)
		if err == nil && shadowDev != nil {
			if point, exists := shadowDev.Points[pointID]; exists {
				// Convert ShadowPoint to PointMetrics for API compatibility
				resp := model.PointMetrics{
					PointID:        pointID,
					LastUpdateTime: point.Timestamp,
					Quality:        point.Quality,
					RawValue:       point.RawValue,
					ParsedValue:    point.Value,
					ErrorCount:     point.ErrorCount,
					LastError:      point.LastError,
					LastErrorTime:  point.LastErrorTime,
				}
				return c.JSON(resp)
			}
		}
	}

	// Fallback: try to get last stored value
	if s.storage != nil {
		if val, err := s.storage.GetLastValue(pointID); err == nil && val != nil {
			resp := model.PointMetrics{
				PointID:        pointID,
				LastUpdateTime: val.TS,
				Quality:        val.Quality,
				ParsedValue:    val.Value,
			}
			return c.JSON(resp)
		}
	}

	return c.Status(404).JSON(fiber.Map{"error": "debug info not found"})
}

// init 初始化
func init() {
	// 初始化全局指标收集器并注入到 model 包
	mc := model.NewMetricsCollector()
	model.SetGlobalMetricsCollector(mc)
	zap.L().Info("Metrics collector initialized")
}
